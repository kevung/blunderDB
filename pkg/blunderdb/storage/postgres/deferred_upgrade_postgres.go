package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// deferredUpgrades dates the migrations whose repair of the stored analyses is
// not over: zero for one that is. A deferred pass can take an hour, during
// which the service reads and merges rows it has not reached. So a row older
// than the migration is upgraded as it is read, and whatever is written meanwhile
// is dated past it (dateWritten): the pass tells by that date, and by nothing
// else, what it still owes a name or an equity.
type deferredUpgrades struct{ levels, cubeless time.Time }

// deferredUpgradesSQL is the two dates as columns, NULL once the pass is over:
// they come with the row, at no round trip.
var deferredUpgradesSQL = pendingSinceSQL(xgLevelsSinceKey, xgLevelsRepair.pendingKey) + `, ` +
	pendingSinceSQL(cubelessSinceKey, cubelessRepair.pendingKey)

func pendingSinceSQL(since, pending string) string {
	return `(SELECT s.value FROM metadata s WHERE s.key = '` + since + `'
		AND EXISTS (SELECT 1 FROM metadata p WHERE p.key = '` + pending + `'))`
}

func newDeferredUpgrades(levels, cubeless *string) (u deferredUpgrades, err error) {
	for _, d := range []struct {
		raw *string
		at  *time.Time
	}{{levels, &u.levels}, {cubeless, &u.cubeless}} {
		if d.raw == nil {
			continue
		}
		if *d.at, err = time.Parse(time.RFC3339, *d.raw); err != nil {
			return deferredUpgrades{}, fmt.Errorf("postgres: date of a deferred repair: %w", err)
		}
	}
	return u, nil
}

// apply upgrades in place the analyses of held, by position, the passes still
// owe something.
func (u deferredUpgrades) apply(ctx context.Context, db execer, scope string, held map[int64]*domain.PositionAnalysis) error {
	var owed []int64
	for id, a := range held {
		if a.LastModifiedDate.Before(u.levels) || a.LastModifiedDate.Before(u.cubeless) {
			owed = append(owed, id)
		}
	}
	if len(owed) == 0 {
		return nil
	}
	tables, err := sqlshared.CubelessTables(ctx, binder{db}.shared(), scope)
	if err != nil {
		return err
	}
	rows, err := db.Query(ctx, `SELECT a.position_id, COALESCE(a.analysis_engine, ''), COALESCE(a.met_id, 0), COALESCE(p.individually_imported, FALSE),
			COALESCE(p.decision_type, 0), COALESCE(p.player_on_roll, 0), COALESCE(p.cube_value, 0), COALESCE(p.cube_owner, -1),
			COALESCE(p.score_1, -1), COALESCE(p.score_2, -1)
		FROM analysis a JOIN position p ON p.id = a.position_id AND p.tenant_id = a.tenant_id
		WHERE a.position_id = ANY($1) AND a.tenant_id = $2`, owed, tenantID(scope))
	if err != nil {
		return fmt.Errorf("postgres: read positions to upgrade their analyses: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, met int64
		var label string
		var pos domain.Position
		if err := rows.Scan(&id, &label, &met, &pos.IndividuallyImported, &pos.DecisionType, &pos.PlayerOnRoll,
			&pos.Cube.Value, &pos.Cube.Owner, &pos.Score[0], &pos.Score[1]); err != nil {
			return fmt.Errorf("postgres: read positions to upgrade their analyses: %w", err)
		}
		a := held[id]
		if a.LastModifiedDate.Before(u.levels) {
			engine.NameXGLevels(a, pos.IndividuallyImported)
		}
		if a.LastModifiedDate.Before(u.cubeless) {
			cubeless.Repair(a, tables.Row(&pos, met, label))
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("postgres: read positions to upgrade their analyses: %w", err)
	}
	return nil
}

// dateWritten dates the analyses about to be written no earlier than the
// migrations whose pass is still to come: one brought in as it stood, older
// than they are, is right already, and the pass must not take it for its own.
func dateWritten(ctx context.Context, db execer, analyses ...*domain.PositionAnalysis) error {
	const recent = time.Minute // written now: later than any migration
	old := false
	for _, a := range analyses {
		old = old || time.Since(a.LastModifiedDate) > recent
	}
	if !old {
		return nil
	}
	var levels, cubelessAt *string
	if err := db.QueryRow(ctx, `SELECT `+deferredUpgradesSQL).Scan(&levels, &cubelessAt); err != nil {
		return fmt.Errorf("postgres: probe the deferred repairs: %w", err)
	}
	u, err := newDeferredUpgrades(levels, cubelessAt)
	if err != nil {
		return err
	}
	for _, a := range analyses {
		for _, at := range []time.Time{u.levels, u.cubeless} {
			if a.LastModifiedDate.Before(at) {
				a.LastModifiedDate = at
			}
		}
	}
	return nil
}
