package sqlshared

import (
	"context"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// xgLevelsPageSize is how many analyses one page of RepairXGLevelsPage reads:
// every one is decoded, a level under a wrong name showing in the blob alone.
const xgLevelsPageSize = 2000

// XGLevelsImportFloorKey holds the id of the last import journal line written
// before XG's levels were read right: an .xg file journaled up to it is
// decoded again when it is imported again (KnownFile), since the file alone
// tells what a wrong name hid.
const XGLevelsImportFloorKey = "xg_levels_import_floor"

// RepairXGLevelsPage renames, among scope's analyses past id after (at most
// xgLevelsPageSize of them), the XG levels importers misnamed
// (engine.NameXGLevels), and stores again the depth rank of the analyses
// whose rank moved. It returns how many analyses changed and the last id
// read, equal to after when none was left.
//
// The position's individual mark is what a paste leaves: a position that
// carries it keeps its "XG Roller". So does an analysis written since, when
// since is not zero: the levels were read right by then.
//
// The page is read without a lock, so each write names the blob read; a row
// rewritten in between is left out. The rename changes no equity, and every
// library makes it for itself: the journal is told nothing.
func RepairXGLevelsPage(ctx context.Context, db Execer, scope string, after int64, since time.Time) (changed int, last int64, err error) {
	tenant, targs := db.TenantFilter("a", scope)
	rows, err := db.Query(ctx, `SELECT a.id, a.position_id, a.data, COALESCE(a.analysis_depth, -1), COALESCE(p.decision_type, 0),
			CASE WHEN `+db.Bool("p.individually_imported", true)+` THEN 1 ELSE 0 END,
			(SELECT mv.checker_move FROM move mv WHERE mv.position_id = a.position_id`+andSameTenant(db, "mv", "a")+`
			   AND COALESCE(mv.checker_move, '') <> '' ORDER BY mv.id LIMIT 1),
			`+PlayPositionColumns+`
		FROM analysis a JOIN position p ON p.id = a.position_id`+andSameTenant(db, "p", "a")+`
		WHERE `+tenant+` AND a.id > ? ORDER BY a.id LIMIT ?`, append(append([]any{}, targs...), after, xgLevelsPageSize)...)
	if err != nil {
		return 0, after, errf(db, "read analyses to name their XG levels", err)
	}
	type row struct {
		id, posID       int64
		depth           int64
		decision        int
		pasted          int
		played          *string
		state           []byte
		por, d1, d2, dt *int64
	}
	last = after
	var page []row
	blobs := map[int64][]byte{}
	for rows.Next() {
		var r row
		var data []byte
		if err := rows.Scan(&r.id, &r.posID, &data, &r.depth, &r.decision, &r.pasted, &r.played, &r.state, &r.por, &r.d1, &r.d2, &r.dt); err != nil {
			rows.Close()
			return 0, after, errf(db, "read analyses to name their XG levels", err)
		}
		last = r.id
		blobs[r.id] = data
		page = append(page, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, after, errf(db, "read analyses to name their XG levels", err)
	}

	type rewrite struct {
		row
		a    *domain.PositionAnalysis
		cols engine.AnalysisColumns
		blob []byte // nil when the rank alone moved
	}
	var todo []rewrite
	decoded, _ := engine.DecodeAnalysesConcurrently(blobs)
	for _, r := range page {
		a := decoded[r.id]
		if a == nil {
			continue
		}
		w := rewrite{row: r, a: a}
		if engine.NameXGLevels(a, r.pasted != 0 || !since.IsZero() && !a.LastModifiedDate.Before(since)) {
			if w.blob, err = engine.EncodeAnalysisForStorage(a); err != nil {
				return 0, after, errf(db, "encode an analysis", err)
			}
		} else if _, depth, _ := engine.AnalysisProvenance(a); depth == r.depth {
			continue
		}
		var played string
		if r.played != nil {
			played = *r.played
		}
		move, cube := engine.PlayedActionsFor(a.PlayedMoves, a.PlayedCubeActions, []string{played}, nil)
		w.cols = engine.PopulateAnalysisColumns(a, move, cube, PlayPosition(r.state, r.por, r.d1, r.d2, r.dt))
		todo = append(todo, w)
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
		var written []int64
		plays := map[int64]*domain.PositionAnalysis{}
		for _, w := range todo {
			set, args := `analysis_depth = ?`, []any{w.cols.AnalysisDepth}
			if w.blob != nil {
				if err := RaiseReaderFloorForAnalysis(ctx, tx, w.a); err != nil {
					return err
				}
				set += `, data = ?, analysis_engine = ?, player1_win_rate = ?, player1_gammon_rate = ?, player1_backgammon_rate = ?,
					player2_win_rate = ?, player2_gammon_rate = ?, player2_backgammon_rate = ?`
				args = append(args, w.blob, w.cols.AnalysisEngine, w.cols.Player1WinRate, w.cols.Player1GammonRate, w.cols.Player1BackgammonRate,
					w.cols.Player2WinRate, w.cols.Player2GammonRate, w.cols.Player2BackgammonRate)
				if w.decision == 0 {
					set += `, best_move_equity_error = ?`
					args = append(args, w.cols.BestMoveErrorArg())
				}
			}
			n, err := tx.Exec(ctx, `UPDATE analysis SET `+set+` WHERE `+updTenant+` AND id = ? AND data = ?`,
				append(append(args, updArgs...), w.id, blobs[w.id])...)
			if err != nil {
				return err
			}
			if n == 0 {
				continue
			}
			changed++
			written = append(written, w.posID)
			if w.blob != nil {
				// A trigger empties the column when the blob changes under it.
				if err := WriteBestMove(ctx, tx, scope, w.posID, w.cols.BestMove); err != nil {
					return err
				}
				if w.decision == 0 {
					plays[w.posID] = w.a
				}
			}
		}
		if _, err := RescorePlayedDecisions(ctx, tx, scope, plays); err != nil {
			return err
		}
		if err := InvalidateMatchStatsOfPositions(ctx, tx, scope, written); err != nil {
			return err
		}
		if journal {
			_, err = tx.Exec(ctx, `DELETE FROM change_log_applying`)
		}
		return err
	})
	if err != nil {
		return 0, after, errf(db, "name the XG levels", err)
	}
	return changed, last, nil
}
