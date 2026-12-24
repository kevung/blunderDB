package sqlshared

import (
	"context"
	"errors"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// checkerRescorePageSize is how many analyses one page of a checkerRescore
// reads: every one is decoded, few are written.
const checkerRescorePageSize = 2000

// checkerRescore is one pass that scores stored checker plays again after the
// rule scoring them changed: which analyses it reads, and what it asks of the
// library before writing.
type checkerRescore struct {
	// where narrows the analyses in SQL, a condition on the analysis alias a;
	// nil reads every one.
	where func(d Dialect) string
	// keep narrows them once decoded; nil keeps every one.
	keep func(a *domain.PositionAnalysis) bool
	// before runs ahead of the first write of a page; nil for nothing.
	before func(ctx context.Context, db Execer) error
}

// checkerSourcesRescore reads the analyses that keep several sources
// (AllCheckerAnalyses), which only the decoded blob tells.
var checkerSourcesRescore = checkerRescore{
	keep: func(a *domain.PositionAnalysis) bool { return len(a.AllCheckerAnalyses) > 0 },
	// A binary older than the rule would score these plays across engines
	// again, and nothing would score them back.
	before: func(ctx context.Context, db Execer) error {
		return RaiseReaderFloorTo(ctx, db, domain.CheckerScoringReaderVersion)
	},
}

// RescoreCheckerSourcesPage rescores, among scope's analyses of checker
// positions past id after (at most checkerRescorePageSize of them), those
// that keep several sources (AllCheckerAnalyses): the only ones whose error
// the merged view and the reference source can disagree on (ADR-0124).
//
// The blob cannot be filtered in SQL (it is compressed): each page is
// decoded, and a position one source analysed is left as it is.
func RescoreCheckerSourcesPage(ctx context.Context, db Execer, scope string, after int64) (changed int, last int64, err error) {
	return checkerSourcesRescore.page(ctx, db, scope, after)
}

// page rescores the pass's analyses of checker positions past id after, at
// most checkerRescorePageSize of them. It rewrites their
// best_move_equity_error and the moves played there (RescorePlayedDecisions, which drops the match_stats of the matches whose
// moves changed). It returns how many rows changed and the last analysis id
// read, equal to after when none was left. Only changed rows are written, so
// a second run changes nothing.
//
// The page is read without a lock: an analysis rewritten after it was read
// scored its plays itself, so every write, and the check of an unchanged row,
// names the blob read and holds the row until the page commits. A row that
// moved is left out, its moves too.
func (p checkerRescore) page(ctx context.Context, db Execer, scope string, after int64) (changed int, last int64, err error) {
	tenant, targs := db.TenantFilter("a", scope)
	where := ""
	if p.where != nil {
		where = " AND " + p.where(db)
	}
	rows, err := db.Query(ctx, `SELECT a.id, a.position_id, a.data, a.best_move_equity_error,
			(SELECT mv.checker_move FROM move mv WHERE mv.position_id = a.position_id`+andSameTenant(db, "mv", "a")+`
			   AND COALESCE(mv.checker_move, '') <> '' ORDER BY mv.id LIMIT 1),
			`+PlayPositionColumns+`
		FROM analysis a JOIN position p ON p.id = a.position_id`+andSameTenant(db, "p", "a")+`
		WHERE `+tenant+` AND a.id > ? AND COALESCE(p.decision_type, 0) = 0`+where+`
		ORDER BY a.id LIMIT ?`, append(append([]any{}, targs...), after, checkerRescorePageSize)...)
	if err != nil {
		return 0, after, errf(db, "read analyses to rescore", err)
	}
	type held struct {
		id, posID int64
		data      []byte
		cols      engine.AnalysisColumns
		stored    *int64
	}
	last = after
	var keep []held
	analyses := map[int64]*domain.PositionAnalysis{}
	for rows.Next() {
		var id, posID int64
		var data []byte
		var stored *int64
		var mvMove *string
		var state []byte
		var por, d1, d2, dt *int64
		if err := rows.Scan(&id, &posID, &data, &stored, &mvMove, &state, &por, &d1, &d2, &dt); err != nil {
			rows.Close()
			return 0, after, errf(db, "read analyses to rescore", err)
		}
		last = id
		a, err := engine.DecodeAnalysisFromStorage(data)
		if err != nil || (p.keep != nil && !p.keep(&a)) {
			continue
		}
		var played string
		if mvMove != nil {
			played = *mvMove
		}
		move, cube := engine.PlayedActionsFor(a.PlayedMoves, a.PlayedCubeActions, []string{played}, nil)
		keep = append(keep, held{id, posID, data, engine.PopulateAnalysisColumns(&a, move, cube, PlayPosition(state, por, d1, d2, dt)), stored})
		analyses[posID] = &a
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, after, errf(db, "read analyses to rescore", err)
	}
	if len(keep) == 0 {
		return 0, last, nil
	}
	if p.before != nil {
		if err := p.before(ctx, db); err != nil {
			return 0, after, err
		}
	}
	updTenant, updArgs := db.TenantFilter("", scope)
	err = db.Transact(ctx, func(tx Execer) error {
		// The column is derived from the blob, which travels: rewriting it is
		// no change of the position, so the journal is told it is applying
		// (PostgreSQL's caller binds blunderdb.applying_at itself).
		journal, err := sqliteJournalApplying(ctx, tx)
		if err != nil {
			return err
		}
		held := make(map[int64]*domain.PositionAnalysis, len(keep))
		for _, h := range keep {
			var want *int64
			if !h.cols.BestMoveUnscored {
				v := h.cols.BestMoveEquityError
				want = &v
			}
			if equalErr(want, h.stored) {
				var one int
				switch err := tx.QueryRow(ctx, `SELECT 1 FROM analysis WHERE `+updTenant+` AND id = ? AND data = ?`+tx.ForUpdate(),
					append(append([]any{}, updArgs...), h.id, h.data)...).Scan(&one); {
				case errors.Is(err, ErrNoRows):
					continue
				case err != nil:
					return err
				}
			} else {
				n, err := tx.Exec(ctx, `UPDATE analysis SET best_move_equity_error = ? WHERE `+updTenant+` AND id = ? AND data = ?`,
					append(append([]any{h.cols.BestMoveErrorArg()}, updArgs...), h.id, h.data)...)
				if err != nil {
					return err
				}
				if n == 0 {
					continue
				}
				changed++
			}
			held[h.posID] = analyses[h.posID]
		}
		n, err := RescorePlayedDecisions(ctx, tx, scope, held)
		changed += n
		if err != nil {
			return err
		}
		if journal {
			_, err = tx.Exec(ctx, `DELETE FROM change_log_applying`)
		}
		return err
	})
	if err != nil {
		return 0, after, errf(db, "rescore analyses", err)
	}
	return changed, last, nil
}

// RescoreCheckerSources runs RescoreCheckerSourcesPage over every analysis
// of scope.
func RescoreCheckerSources(ctx context.Context, db Execer, scope string) (int, error) {
	return checkerSourcesRescore.all(ctx, db, scope)
}

// all runs page over every analysis of scope.
func (p checkerRescore) all(ctx context.Context, db Execer, scope string) (int, error) {
	changed := 0
	var after int64
	for {
		n, last, err := p.page(ctx, db, scope, after)
		changed += n
		if err != nil || last == after {
			return changed, err
		}
		after = last
	}
}

// sqliteJournalApplying tells SQLite's journal triggers, inside tx, that the
// writes to come apply no change of their own (change_log_applying); it
// reports whether it did, so the caller empties the table before commit. A
// library without the journal, and PostgreSQL, need nothing.
func sqliteJournalApplying(ctx context.Context, tx Execer) (bool, error) {
	if tx.Name() != "sqlite" {
		return false, nil
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'change_log_applying'`).Scan(&n); err != nil || n == 0 {
		return false, err
	}
	_, err := tx.Exec(ctx, `INSERT INTO change_log_applying (at) VALUES (?)`, time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
	return err == nil, err
}
