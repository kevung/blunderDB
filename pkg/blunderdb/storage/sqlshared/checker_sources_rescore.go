package sqlshared

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// checkerSourcesPageSize is how many analyses one page of
// RescoreCheckerSourcesPage reads: every one is decoded, few are written.
const checkerSourcesPageSize = 2000

// RescoreCheckerSourcesPage rescores, among scope's analyses of checker
// positions past id after (at most checkerSourcesPageSize of them), those
// that keep several sources (AllCheckerAnalyses): the only ones whose error
// the merged view and the reference source can disagree on (ADR-0124). It
// rewrites their best_move_equity_error and the moves played there
// (RescorePlayedDecisions, which drops the match_stats of the matches whose
// moves changed). It returns how many rows changed and the last analysis id
// read, equal to after when none was left. Only changed rows are written, so
// a second run changes nothing.
//
// The blob cannot be filtered in SQL (it is compressed): each page is
// decoded, and a position one source analysed is left as it is.
func RescoreCheckerSourcesPage(ctx context.Context, db Execer, scope string, after int64) (changed int, last int64, err error) {
	tenant, targs := db.TenantFilter("a", scope)
	rows, err := db.Query(ctx, `SELECT a.id, a.position_id, a.data, a.best_move_equity_error,
			(SELECT mv.checker_move FROM move mv WHERE mv.position_id = a.position_id`+andSameTenant(db, "mv", "a")+`
			   AND COALESCE(mv.checker_move, '') <> '' ORDER BY mv.id LIMIT 1),
			`+PlayPositionColumns+`
		FROM analysis a JOIN position p ON p.id = a.position_id`+andSameTenant(db, "p", "a")+`
		WHERE `+tenant+` AND a.id > ? AND COALESCE(p.decision_type, 0) = 0
		ORDER BY a.id LIMIT ?`, append(append([]any{}, targs...), after, checkerSourcesPageSize)...)
	if err != nil {
		return 0, after, errf(db, "read analyses with checker sources", err)
	}
	type held struct {
		id     int64
		cols   engine.AnalysisColumns
		stored *int64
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
			return 0, after, errf(db, "read analyses with checker sources", err)
		}
		last = id
		a, err := engine.DecodeAnalysisFromStorage(data)
		if err != nil || len(a.AllCheckerAnalyses) == 0 {
			continue
		}
		var played string
		if mvMove != nil {
			played = *mvMove
		}
		move, cube := engine.PlayedActionsFor(a.PlayedMoves, a.PlayedCubeActions, []string{played}, nil)
		keep = append(keep, held{id, engine.PopulateAnalysisColumns(&a, move, cube, PlayPosition(state, por, d1, d2, dt)), stored})
		analyses[posID] = &a
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, after, errf(db, "read analyses with checker sources", err)
	}
	updTenant, updArgs := db.TenantFilter("", scope)
	for _, h := range keep {
		var want *int64
		if !h.cols.BestMoveUnscored {
			v := h.cols.BestMoveEquityError
			want = &v
		}
		if equalErr(want, h.stored) {
			continue
		}
		if _, err := db.Exec(ctx, `UPDATE analysis SET best_move_equity_error = ? WHERE `+updTenant+` AND id = ?`,
			append(append([]any{h.cols.BestMoveErrorArg()}, updArgs...), h.id)...); err != nil {
			return changed, after, errf(db, "rescore analysis with checker sources", err)
		}
		changed++
	}
	n, err := RescorePlayedDecisions(ctx, db, scope, analyses)
	changed += n
	if err != nil {
		return changed, after, err
	}
	return changed, last, nil
}

// RescoreCheckerSources runs RescoreCheckerSourcesPage over every analysis
// of scope.
func RescoreCheckerSources(ctx context.Context, db Execer, scope string) (int, error) {
	changed := 0
	var after int64
	for {
		n, last, err := RescoreCheckerSourcesPage(ctx, db, scope, after)
		changed += n
		if err != nil || last == after {
			return changed, err
		}
		after = last
	}
}
