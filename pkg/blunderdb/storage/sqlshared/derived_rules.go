package sqlshared

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// GameTypeRulesKey is the metadata key naming the classifier version
// (engine.GameTypeRulesVersion) the stored game_type column agrees with. It is
// a cache derived from the file's own rows, rewritten whenever the rows are
// relabelled: it says nothing about who opened the file, and it is never
// exported (it is not in issuance.CarriedMetadataKeys).
const GameTypeRulesKey = "game_type_rules"

// GameTypeLot is how many positions one lot of ReclassifyGameTypeLot reads: a
// write transaction short enough that an import or a reader waiting on the
// file is not held for long.
const GameTypeLot = 5000

// GameTypesStale reports whether the stored plans of play were written by
// other rules than this binary's. A file that never recorded its rules is
// stale: its rows may predate any version.
func GameTypesStale(ctx context.Context, db Execer) (bool, error) {
	var stored string
	if err := db.QueryRow(ctx,
		`SELECT COALESCE(MAX(value), '') FROM metadata WHERE key = ?`, GameTypeRulesKey).Scan(&stored); err != nil {
		return false, errf(db, "read the plan-of-play rules", err)
	}
	return stored != engine.GameTypeRulesVersion, nil
}

// CountPositions is the total a relabelling pass reports its progress against.
func CountPositions(ctx context.Context, db Execer) (int, error) {
	var n int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM position`).Scan(&n); err != nil {
		return 0, errf(db, "count the positions", err)
	}
	return n, nil
}

// GameTypeLabels is the phase and plan of play this binary's rules give a
// stored row, from its state and its player on roll (NULL reads as 0). Every
// relabelling pass, whatever its backend, labels a row through it.
func GameTypeLabels(state string, onRoll *int64) (phase, gameType int) {
	side := 0
	if onRoll != nil {
		side = int(*onRoll)
	}
	return int(PhaseOfState(state)), int(TypeOfState(state, side))
}

// ReclassifyGameTypeLot relabels the phase and plan of play of up to
// GameTypeLot positions with an id above after, in one transaction, and
// returns the last id read (0 once no row is left) and how many rows changed.
// Every tenant's rows are read: a label depends on its row alone, so the
// caller must be able to see them all.
//
// A lot that changes rows drops every match statistic in the same
// transaction, since the plan of play is one of their dimensions: a pass
// interrupted after it leaves no statistic computed under the older plans,
// and the pass that resumes it finds nothing left to change.
func ReclassifyGameTypeLot(ctx context.Context, db Execer, after int64) (last int64, changed int, err error) {
	type todoRow struct {
		id    int64
		phase int
		gt    int
	}
	var todo []todoRow
	err = func() error {
		rows, err := db.Query(ctx,
			`SELECT id, state, player_on_roll, game_phase, game_type FROM position WHERE id > ? ORDER BY id LIMIT ?`,
			after, GameTypeLot)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var state []byte
			var onRoll, storedPhase, storedType *int64
			if err := rows.Scan(&id, &state, &onRoll, &storedPhase, &storedType); err != nil {
				return err
			}
			last = id
			phase, gt := GameTypeLabels(string(state), onRoll)
			if phase != derefInt64(storedPhase) || gt != derefInt64(storedType) {
				todo = append(todo, todoRow{id, phase, gt})
			}
		}
		return rows.Err()
	}()
	if err != nil {
		return 0, 0, errf(db, "classify the stored positions", err)
	}
	if len(todo) == 0 {
		return last, 0, nil
	}
	err = db.Transact(ctx, func(tx Execer) error {
		for _, r := range todo {
			if _, err := tx.Exec(ctx,
				`UPDATE position SET game_phase = ?, game_type = ? WHERE id = ?`, r.phase, r.gt, r.id); err != nil {
				return fmt.Errorf("position %d: %w", r.id, err)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM match_stats`); err != nil {
			return fmt.Errorf("invalidate match stats: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, 0, errf(db, "classify the stored positions", err)
	}
	return last, len(todo), nil
}

// FinishGameTypeRules records that every row now carries this binary's
// labels. The statistics they invalidated were dropped by the lots that
// changed them (ReclassifyGameTypeLot).
func FinishGameTypeRules(ctx context.Context, db Execer) error {
	return recordGameTypeRules(ctx, db)
}

// recordGameTypeRules writes this binary's rules as the ones the stored
// labels agree with.
func recordGameTypeRules(ctx context.Context, tx Execer) error {
	if _, err := tx.Exec(ctx,
		`INSERT INTO metadata (key, value) VALUES (?, ?)
		 ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		GameTypeRulesKey, engine.GameTypeRulesVersion); err != nil {
		return errf(tx, "record the plan-of-play rules", err)
	}
	return nil
}

// ReclassifyStaleGameTypes relabels every position when the stored plans of
// play are stale, lot by lot, reporting the positions read out of the total,
// and returns how many rows changed. Nothing is read beyond one probe when the
// labels are current. An interrupted pass starts over at the next call; the
// rows already relabelled are only read again.
func ReclassifyStaleGameTypes(ctx context.Context, db Execer, progress func(done, total int)) (int, error) {
	stale, err := GameTypesStale(ctx, db)
	if err != nil || !stale {
		return 0, err
	}
	total, err := CountPositions(ctx, db)
	if err != nil {
		return 0, err
	}
	var after int64
	done, changed := 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return changed, err
		}
		last, n, err := ReclassifyGameTypeLot(ctx, db, after)
		if err != nil {
			return changed, err
		}
		if last == 0 {
			break
		}
		changed += n
		done = min(done+GameTypeLot, total)
		if progress != nil {
			progress(done, total)
		}
		after = last
	}
	return changed, FinishGameTypeRules(ctx, db)
}
