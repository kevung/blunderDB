package sqlshared

import (
	"context"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
)

// cubelessPageSize is how many analyses one page of RepairCubelessPage reads:
// every one is decoded, the cube analyses showing in the blob alone.
const cubelessPageSize = 2000

// CubelessImportFloorKey holds the id of the last import journal line written
// before the cubeless equity of a double was read right: an .xg or .bgf file
// journaled up to it is decoded again when it is imported again (KnownFile).
const CubelessImportFloorKey = "cubeless_import_floor"

// RepairCubelessPage writes again, among scope's analyses past id after (at
// most cubelessPageSize of them), the cubeless equities cubeless.Repair proves
// wrong. It returns how many analyses changed and the last id read, equal to
// after when none was left. An analysis written since, when since is not zero,
// was written right: only what is wrong on its face is written there
// (cubeless.Row.AgeUnknown).
//
// The page is read without a lock, so each write names the blob read; a row
// rewritten in between is left out. No column is derived from these equities,
// and every library repairs its own: the journal is told nothing.
func RepairCubelessPage(ctx context.Context, db Execer, scope string, after int64, since time.Time) (changed int, last int64, err error) {
	const what = "read analyses to repair their cubeless equities"
	tables, err := CubelessTables(ctx, db, scope)
	if err != nil {
		return 0, after, err
	}
	tenant, targs := db.TenantFilter("a", scope)
	rows, err := db.Query(ctx, `SELECT a.id, a.position_id, a.data, COALESCE(a.analysis_engine, ''), COALESCE(a.met_id, 0),
			COALESCE(p.decision_type, 0), COALESCE(p.player_on_roll, 0), COALESCE(p.cube_value, 0), COALESCE(p.cube_owner, -1),
			COALESCE(p.score_1, -1), COALESCE(p.score_2, -1),
			CASE WHEN `+db.Bool("p.individually_imported", true)+` THEN 1 ELSE 0 END
		FROM analysis a JOIN position p ON p.id = a.position_id`+andSameTenant(db, "p", "a")+`
		WHERE `+tenant+` AND a.id > ? ORDER BY a.id LIMIT ?`, append(append([]any{}, targs...), after, cubelessPageSize)...)
	if err != nil {
		return 0, after, errf(db, what, err)
	}
	type row struct {
		id, posID, met int64
		engine         string
		pos            domain.Position
	}
	last = after
	var page []row
	blobs := map[int64][]byte{}
	for rows.Next() {
		var r row
		var data []byte
		var individual int
		if err := rows.Scan(&r.id, &r.posID, &data, &r.engine, &r.met, &r.pos.DecisionType, &r.pos.PlayerOnRoll,
			&r.pos.Cube.Value, &r.pos.Cube.Owner, &r.pos.Score[0], &r.pos.Score[1], &individual); err != nil {
			rows.Close()
			return 0, after, errf(db, what, err)
		}
		r.pos.IndividuallyImported = individual != 0
		last = r.id
		blobs[r.id] = data
		page = append(page, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, after, errf(db, what, err)
	}

	type rewrite struct {
		row
		a    *domain.PositionAnalysis
		blob []byte
	}
	var todo []rewrite
	decoded, _ := engine.DecodeAnalysesConcurrently(blobs)
	for _, r := range page {
		a := decoded[r.id]
		if a == nil {
			continue
		}
		row := tables.Row(&r.pos, r.met, r.engine)
		row.AgeUnknown = !since.IsZero() && !a.LastModifiedDate.Before(since)
		if !cubeless.Repair(a, row) {
			continue
		}
		blob, err := engine.EncodeAnalysisForStorage(a)
		if err != nil {
			return 0, after, errf(db, "encode an analysis", err)
		}
		todo = append(todo, rewrite{r, a, blob})
	}
	if len(todo) == 0 {
		return 0, last, nil
	}

	updTenant, updArgs := db.TenantFilter("", scope)
	err = db.Transact(ctx, func(tx Execer) error {
		journal, err := sqliteJournalApplying(ctx, tx)
		if err != nil {
			return err
		}
		// Every row written holds a cube analysis: one raise answers for all.
		if err := RaiseReaderFloorForAnalysis(ctx, tx, todo[0].a); err != nil {
			return err
		}
		for _, w := range todo {
			n, err := tx.Exec(ctx, `UPDATE analysis SET data = ? WHERE `+updTenant+` AND id = ? AND data = ?`,
				append(append([]any{w.blob}, updArgs...), w.id, blobs[w.id])...)
			if err != nil {
				return err
			}
			if n == 0 {
				continue
			}
			changed++
			// A trigger empties the column when the blob changes under it.
			if err := WriteBestMove(ctx, tx, scope, w.posID, engine.BestMove(w.a)); err != nil {
				return err
			}
		}
		if journal {
			_, err = tx.Exec(ctx, `DELETE FROM change_log_applying`)
		}
		return err
	})
	if err != nil {
		return 0, after, errf(db, "repair the cubeless equities", err)
	}
	return changed, last, nil
}

// CubelessTables reads the match equity tables of scope, by id.
func CubelessTables(ctx context.Context, db Execer, scope string) (cubeless.Tables, error) {
	tenant, targs := db.TenantFilter("", scope)
	rows, err := db.Query(ctx, `SELECT id, source FROM match_equity_table WHERE `+tenant, targs...)
	if err != nil {
		return nil, errf(db, "read the match equity tables", err)
	}
	defer rows.Close()
	out := cubeless.Tables{}
	for rows.Next() {
		var id int64
		var source string
		if err := rows.Scan(&id, &source); err != nil {
			return nil, errf(db, "read the match equity tables", err)
		}
		out.Add(id, source)
	}
	if err := rows.Err(); err != nil {
		return nil, errf(db, "read the match equity tables", err)
	}
	return out, nil
}
