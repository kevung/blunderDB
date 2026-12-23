package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"strings"

	"log/slog"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

type analysisStore struct {
	db    execer
	stmts *poolStmts
}

var _ storage.AnalysisStore = (*analysisStore)(nil)

const analysisInsertSQL = `INSERT INTO analysis (
	position_id, data,
	best_cube_action, cube_error, best_move_equity_error,
	player1_win_rate, player1_gammon_rate, player1_backgammon_rate,
	player2_win_rate, player2_gammon_rate, player2_backgammon_rate,
	is_forced, is_close_cube,
	analysis_engine, analysis_depth, creation_date, best_move
) VALUES (?,?, ?,?,?, ?,?,?, ?,?,?, ?,?, ?,?,?, ?)`

// analysisUpsertSQL is analysisInsertSQL with the conflict resolved in the
// same statement, so concurrent saves cannot insert two rows. The target is
// the UNIQUE index idx_analysis_position. met_id names the table a gammonNet
// verdict was valued with (ADR-0068): a replacement whose verdict comes from
// another engine (XG, GNUbg, a rollout) drops it, and a gammonNet one keeps
// it until its writer tags it in the same transaction.
const analysisUpsertSQL = analysisInsertSQL + `
ON CONFLICT(position_id) DO UPDATE SET
	data=excluded.data,
	best_cube_action=excluded.best_cube_action,
	cube_error=excluded.cube_error,
	best_move_equity_error=excluded.best_move_equity_error,
	player1_win_rate=excluded.player1_win_rate,
	player1_gammon_rate=excluded.player1_gammon_rate,
	player1_backgammon_rate=excluded.player1_backgammon_rate,
	player2_win_rate=excluded.player2_win_rate,
	player2_gammon_rate=excluded.player2_gammon_rate,
	player2_backgammon_rate=excluded.player2_backgammon_rate,
	is_forced=excluded.is_forced,
	is_close_cube=excluded.is_close_cube,
	analysis_engine=excluded.analysis_engine,
	analysis_depth=excluded.analysis_depth,
	creation_date=excluded.creation_date,
	best_move=excluded.best_move,
	met_id=CASE WHEN excluded.analysis_engine LIKE 'gammonNet%' THEN analysis.met_id END`

// Save stores (or replaces) the analysis for positionID. The analysis JSON is
// compressed (zstd, see engine.CompressAnalysisData) and the denormalised scalar columns are derived. Higher-level
// merge logic (combining XG and GnuBG analyses) stays in the Database wrapper,
// which loads, merges, then calls Save.
func (s *analysisStore) Save(ctx context.Context, scope string, positionID int64, a *domain.PositionAnalysis) error {
	c, err := s.prepare(ctx, positionID, a, nil)
	if err != nil {
		return err
	}
	return s.write(ctx, positionID, a, c, nil, nil)
}

var analysisMergeSelectSQL = `SELECT data, ` + sqlshared.ActionLabelSQL("best_cube_action") + `, cube_error, best_move_equity_error, is_forced, is_close_cube,
	analysis_engine, analysis_depth, met_id, best_move
	FROM analysis WHERE position_id = ?`

const cubeResponseSQL = `UPDATE position SET is_cube_response = 1 WHERE id = ?`

// Merge — see storage.AnalysisStore.
//
// The read, the merge and the write share one transaction (BEGIN IMMEDIATE
// when the caller holds none): a writer committing between a read outside it
// and the write would see its merge overwritten.
func (s *analysisStore) Merge(ctx context.Context, scope string, positionID int64, played *storage.PlayedActions, merge func(*domain.PositionAnalysis) *domain.PositionAnalysis) (bool, error) {
	wrote := false
	err := withTx(ctx, s.db, func(tx execer) error {
		var err error
		wrote, err = (&analysisStore{db: tx}).mergeIn(ctx, positionID, played, merge)
		return err
	})
	return wrote, err
}

// mergeIn is Merge's body, run on the store of the transaction Merge holds.
func (s *analysisStore) mergeIn(ctx context.Context, positionID int64, played *storage.PlayedActions, merge func(*domain.PositionAnalysis) *domain.PositionAnalysis) (bool, error) {
	var (
		data      []byte
		stored    storedPlayedColumns
		storedEng sql.NullString
		storedDep sql.NullInt64
		storedMET sql.NullInt64
		storedBM  sql.NullString
	)
	err := s.db.QueryRowContext(ctx, analysisMergeSelectSQL, positionID).
		Scan(&data, &stored.bestCube, &stored.cubeErr, &stored.bestMoveErr, &stored.forced, &stored.closeCube, &storedEng, &storedDep, &storedMET, &storedBM)
	found := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("sqlite: load analysis for position %d: %w", positionID, err)
	}
	var existing *domain.PositionAnalysis
	var oldKey []byte
	if found {
		a, err := engine.DecodeAnalysisFromStorage(data)
		if err != nil {
			return false, fmt.Errorf("sqlite: decode analysis for position %d: %w: %w", positionID, storage.ErrUndecodableAnalysis, err)
		}
		// The key is taken before merge runs: merge may share and mutate
		// existing's slices.
		if oldKey, err = engine.AnalysisContentKey(&a); err != nil {
			return false, fmt.Errorf("sqlite: key analysis for position %d: %w", positionID, err)
		}
		existing = &a
	}
	merged := merge(existing)
	if merged == nil {
		return false, nil
	}
	c, err := s.prepare(ctx, positionID, merged, played)
	if err != nil {
		return false, err
	}
	if found && stored.equal(c) {
		newKey, err := engine.AnalysisContentKey(merged)
		if err != nil {
			return false, fmt.Errorf("sqlite: key analysis for position %d: %w", positionID, err)
		}
		if bytes.Equal(oldKey, newKey) {
			return false, nil
		}
	}
	// The columns just read decide the match_stats invalidation: the import
	// path pays no second read for it.
	statsChanged := !found || statsColumnsDiffer(stored, storedEng, storedDep, storedMET, c)
	// analysis_best_move_stale fires only on a stored row whose best move
	// the upsert keeps.
	rewrite := found && storedBM.Valid && storedBM.String == c.BestMove
	return true, s.write(ctx, positionID, merged, c, &statsChanged, &rewrite)
}

// storedPlayedColumns are the stored columns that depend on the played
// actions as well as on the blob — the ones RepairDenormalisedColumns checks.
type storedPlayedColumns struct {
	bestCube                                sql.NullString
	cubeErr, bestMoveErr, forced, closeCube sql.NullInt64
}

func (p storedPlayedColumns) equal(c engine.AnalysisColumns) bool {
	// A NULL cube_error is a row written with its blob alone (every store
	// write sets it), not a cube error of 0.
	return c.BestCubeAction == p.bestCube.String &&
		p.cubeErr.Valid && c.CubeError == p.cubeErr.Int64 &&
		c.BestMoveUnscored == !p.bestMoveErr.Valid &&
		c.BestMoveEquityError == p.bestMoveErr.Int64 &&
		c.IsForced == p.forced.Int64 &&
		c.IsCloseCube == p.closeCube.Int64
}

// prepare stamps a with its position, rounds it for storage and derives its
// scalar columns. The played actions come from the analysis when it states
// them, and from the match when it does not — see engine.PlayedActionsFor:
// from played when the caller knows the decision, else from the move table.
// The lookup is skipped when the blob or played already answers, so an import
// pays nothing for it.
func (s *analysisStore) prepare(ctx context.Context, positionID int64, a *domain.PositionAnalysis, played *storage.PlayedActions) (engine.AnalysisColumns, error) {
	a.PositionID = int(positionID)
	playedMove, playedCubeAction := engine.PlayedActionsFor(a.PlayedMoves, a.PlayedCubeActions, nil, nil)
	switch {
	case playedMove != "" && playedCubeAction != "":
	case played != nil:
		playedMove, playedCubeAction = engine.PlayedActionsFor(
			[]string{playedMove}, []string{playedCubeAction}, []string{played.CheckerMove}, []string{played.CubeAction})
	default:
		mvMove, mvCube, err := s.playedActionsFromMatch(ctx, positionID)
		if err != nil {
			return engine.AnalysisColumns{}, err
		}
		playedMove, playedCubeAction = engine.PlayedActionsFor(
			[]string{playedMove}, []string{playedCubeAction}, []string{mvMove}, []string{mvCube})
	}
	pos, err := positionOf(ctx, s.db, positionID, a, played)
	if err != nil {
		return engine.AnalysisColumns{}, err
	}
	engine.RoundAnalysisForStorage(a)
	return engine.PopulateAnalysisColumns(a, playedMove, playedCubeAction, pos), nil
}

// playPositionSQL reads the columns positionOf rebuilds a position from.
const playPositionSQL = `SELECT ` + sqlshared.PlayPositionColumns + ` FROM position p WHERE p.id = ?`

// positionOf reads the position a checker analysis is for, nil when it is
// gone or has no dice; a cube-only analysis needs none, and a caller holding the position
// (storage.PlayedActions) spares the read.
func positionOf(ctx context.Context, q execer, positionID int64, a *domain.PositionAnalysis, played *storage.PlayedActions) (*domain.Position, error) {
	if ca := a.ColumnSource().CheckerAnalysis; ca == nil || len(ca.Moves) == 0 {
		return nil, nil
	}
	if played != nil && played.Position != nil {
		return played.Position, nil
	}
	var state []byte
	var por, d1, d2, dt *int64
	err := q.QueryRowContext(ctx, playPositionSQL, positionID).Scan(&state, &por, &d1, &d2, &dt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: read position %d to replay its plays: %w", positionID, err)
	}
	return sqlshared.PlayPosition(state, por, d1, d2, dt), nil
}

// write encodes a prepared analysis and upserts it with its columns.
//
// statsChanged says whether the write changes a column match_stats
// summarises, and rewriteBestMove whether best_move must be written again
// after the upsert; nil when the caller has not read the stored row.
func (s *analysisStore) write(ctx context.Context, positionID int64, a *domain.PositionAnalysis, c engine.AnalysisColumns, statsChanged, rewriteBestMove *bool) error {
	data, err := engine.EncodeAnalysisForStorage(a)
	if err != nil {
		return fmt.Errorf("sqlite: encode analysis: %w", err)
	}

	// The analysis row and the position flag it implies are one write: a
	// caller that already holds a transaction writes inside it, a caller that
	// does not gets one of its own (withTx).
	return withTx(ctx, s.db, func(tx execer) error {
		if err := sqlshared.RaiseReaderFloorForAnalysis(ctx, binder{db: tx}.shared(), a); err != nil {
			return err
		}
		if statsChanged == nil {
			changed, err := analysisStatsColumnsChange(ctx, tx, positionID, c)
			if err != nil {
				return err
			}
			statsChanged = &changed
		}
		if *statsChanged {
			if _, err := tx.ExecContext(ctx, invalidateMatchStatsOfPositionSQL, positionID); err != nil {
				return fmt.Errorf("sqlite: invalidate match stats: %w", err)
			}
		}
		bestCube, err := actionCode(ctx, tx, c.BestCubeAction)
		if err != nil {
			return fmt.Errorf("sqlite: save analysis: %w", err)
		}
		if _, err := tx.ExecContext(ctx, analysisUpsertSQL,
			positionID, data,
			bestCube, c.CubeError, c.BestMoveErrorArg(),
			c.Player1WinRate, c.Player1GammonRate, c.Player1BackgammonRate,
			c.Player2WinRate, c.Player2GammonRate, c.Player2BackgammonRate,
			c.IsForced, c.IsCloseCube,
			c.AnalysisEngine, c.AnalysisDepth, nullableUnix(c.CreationDate), c.BestMove); err != nil {
			return fmt.Errorf("sqlite: save analysis: %w", referenced(err))
		}
		// An upsert that kept the best play had it cleared by
		// analysis_best_move_stale: it is written again. A fresh position had
		// no analysis to update, so the trigger did not fire.
		if rewriteBestMove != nil && *rewriteBestMove || rewriteBestMove == nil && !storage.IsFreshPosition(ctx, positionID) {
			if _, err := tx.ExecContext(ctx, `UPDATE analysis SET best_move = ? WHERE position_id = ? AND best_move IS NULL`,
				c.BestMove, positionID); err != nil {
				return fmt.Errorf("sqlite: save analysis best move: %w", err)
			}
		}
		// The moves played here are scored against the analysis just written.
		if _, err := sqlshared.RescorePlayedDecisions(ctx, binder{db: tx}.shared(), "", map[int64]*domain.PositionAnalysis{positionID: a}); err != nil {
			return err
		}

		// Flag the position as a take/pass cube response if any played cube action is
		// a response (only ever set to 1; OR semantics for a deduped position).
		for _, action := range a.PlayedCubeActions {
			if engine.IsResponseCubeAction(action) {
				if _, err := tx.ExecContext(ctx, cubeResponseSQL, positionID); err != nil {
					return fmt.Errorf("sqlite: flag cube response: %w", err)
				}
				break
			}
		}
		return nil
	})
}

// Load returns the decoded analysis for positionID, or ErrNotFound. The
// compressed payload is transparently decompressed.
func (s *analysisStore) Load(ctx context.Context, scope string, positionID int64) (*domain.PositionAnalysis, error) {
	var data []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT data FROM analysis WHERE position_id = ?`, positionID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("sqlite: load analysis for position %d: %w", positionID, storage.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: load analysis for position %d: %w", positionID, err)
	}
	a, err := engine.DecodeAnalysisFromStorage(data)
	if err != nil {
		return nil, fmt.Errorf("sqlite: decode analysis for position %d: %w", positionID, err)
	}
	return &a, nil
}

// LoadMany — see storage.AnalysisStore. The payloads are read in one
// statement per batch and decoded in parallel (engine.DecodeAnalysesConcurrently).
func (s *analysisStore) LoadMany(ctx context.Context, scope string, ids []int64) (map[int64]*domain.PositionAnalysis, error) {
	raw := make(map[int64][]byte, len(ids))
	err := forEachIn(ctx, s.db, ids, `SELECT position_id, data FROM analysis WHERE position_id IN `, ``, func(rows *sql.Rows) error {
		var id int64
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			return err
		}
		raw[id] = data
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: load analyses: %w", err)
	}
	decoded, failed := engine.DecodeAnalysesConcurrently(raw)
	for id, err := range failed {
		slog.Warn("decoding stored analysis", "positionID", id, "err", err)
	}
	return decoded, nil
}

// SaveExportedAnalysis writes a's analysis row for positionID inside an
// export's transaction, encoded as Save encodes it (engine.
// EncodeAnalysisForStorage) and with the denormalised columns derived as
// Save would. Every blunderDB that accepts an exported file's schema reads
// that encoding: the releases that knew only plain-JSON analyses also read
// position.state as full Position JSON, which an export no longer writes.
// The row must not exist yet (an export writes each position once).
//
// It returns the basis the moves played from the position are scored by
// (sqlshared.PlayedDecisionBasis), built from a rather than read back, so
// that the exporter, which writes those moves next, need not decode the
// analysis once per move (CreateScoredMove).
func SaveExportedAnalysis(ctx context.Context, tx *sql.Tx, positionID int64, a *domain.PositionAnalysis) (*sqlshared.PlayedDecisionBasis, error) {
	a.PositionID = int(positionID)
	engine.RoundAnalysisForStorage(a)
	data, err := engine.EncodeAnalysisForStorage(a)
	if err != nil {
		return nil, fmt.Errorf("sqlite: encode analysis: %w", err)
	}
	if err := sqlshared.RaiseReaderFloorForAnalysis(ctx, binder{db: tx}.shared(), a); err != nil {
		return nil, err
	}
	var decisionType int
	var state []byte
	var por, d1, d2, dt *int64
	err = tx.QueryRowContext(ctx, playDecisionPositionSQL, positionID).Scan(&decisionType, &state, &por, &d1, &d2, &dt)
	found := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("sqlite: save analysis: read position %d: %w", positionID, err)
	}
	played := sqlshared.PlayPosition(state, por, d1, d2, dt)
	// The columns take the position only where positionOf would read it.
	var pos *domain.Position
	if ca := a.ColumnSource().CheckerAnalysis; ca != nil && len(ca.Moves) > 0 {
		pos = played
	}
	c := engine.PopulateAnalysisColumns(a, firstOf(a.PlayedMoves), firstOf(a.PlayedCubeActions), pos)
	bestCube, err := actionCode(ctx, tx, c.BestCubeAction)
	if err != nil {
		return nil, fmt.Errorf("sqlite: save analysis: %w", err)
	}
	if _, err := tx.ExecContext(ctx, analysisInsertSQL,
		positionID, data,
		bestCube, c.CubeError, c.BestMoveErrorArg(),
		c.Player1WinRate, c.Player1GammonRate, c.Player1BackgammonRate,
		c.Player2WinRate, c.Player2GammonRate, c.Player2BackgammonRate,
		c.IsForced, c.IsCloseCube,
		c.AnalysisEngine, c.AnalysisDepth, nullableUnix(c.CreationDate), c.BestMove); err != nil {
		return nil, fmt.Errorf("sqlite: save analysis: %w", err)
	}
	if !found {
		return nil, nil // PlayedDecisionAnalysisSQL joins the position: no row, no score
	}
	return sqlshared.NewPlayedDecisionBasis(decisionType, a, played), nil
}

// playDecisionPositionSQL reads what of a position its moves are scored by,
// the position side of PlayedDecisionAnalysisSQL.
const playDecisionPositionSQL = `SELECT COALESCE(p.decision_type, 0), ` + sqlshared.PlayPositionColumns + ` FROM position p WHERE p.id = ?`

// Delete removes the analysis for positionID.
// The matches reaching the position lose their match_stats rows with it:
// their counted decisions just changed.
func (s *analysisStore) Delete(ctx context.Context, scope string, positionID int64) error {
	return withTx(ctx, s.db, func(tx execer) error {
		if _, err := tx.ExecContext(ctx, invalidateMatchStatsOfPositionSQL, positionID); err != nil {
			return fmt.Errorf("sqlite: invalidate match stats of position %d: %w", positionID, err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM analysis WHERE position_id = ?`, positionID); err != nil {
			return fmt.Errorf("sqlite: delete analysis for position %d: %w", positionID, err)
		}
		_, err := sqlshared.RescorePlayedDecisions(ctx, binder{db: tx}.shared(), scope, map[int64]*domain.PositionAnalysis{positionID: nil})
		return err
	})
}

func firstOf(s []string) string {
	if len(s) > 0 {
		return s[0]
	}
	return ""
}

// playedActionsFromMatch reads the earliest recorded checker move and cube
// action for a position from the `move` table — the actions an analysis
// computed here cannot know. Earliest by move id, so the answer is
// stable across runs when a deduplicated position was played more than once.
func (s *analysisStore) playedActionsFromMatch(ctx context.Context, positionID int64) (checkerMove, cubeAction string, err error) {
	var mv, ca sql.NullString
	err = s.db.QueryRowContext(ctx, playedActionsSQL, positionID, positionID).Scan(&mv, &ca)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("sqlite: read played actions for position %d: %w", positionID, err)
	}
	return mv.String, ca.String, nil
}

// playedActionsSQL is one row of two scalar subqueries rather than a join: a
// position may have several move rows, and each column wants the earliest
// NON-EMPTY one of its own — a cube action and a checker move are recorded on
// different rows.
var playedActionsSQL = `SELECT
	(SELECT mv.checker_move FROM move mv WHERE mv.position_id = ? AND COALESCE(mv.checker_move, '') <> '' ORDER BY mv.id LIMIT 1),
	(SELECT ` + sqlshared.ActionLabelSQL("mv.cube_action") + ` FROM move mv WHERE mv.position_id = ? AND ` + sqlshared.ActionNotEmptySQL("mv.cube_action") + ` ORDER BY mv.id LIMIT 1)`

// invalidateAllMatchStats drops every match_stats row, when the table is
// there: a library being migrated from before it has none to invalidate.
func invalidateAllMatchStats(ctx context.Context, q execer) error {
	var present int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'match_stats'`).Scan(&present); err != nil {
		return err
	}
	if present == 0 {
		return nil
	}
	_, err := q.ExecContext(ctx, `DELETE FROM match_stats`)
	return err
}

// repairPageSize bounds how many analysis rows RepairDenormalisedColumns
// holds in memory at once (id keyset pagination, both backends): a real
// database holds tens of thousands of rows at ~600 bytes of compressed blob
// each, and the point of a repair is to run on the biggest ones.
const repairPageSize = 500

// RepairDenormalisedColumns — see storage.AnalysisStore.
//
// Rows are read, decoded and rewritten a page at a time (repairPageSize),
// never loaded whole. Only rows whose columns actually change are written, so
// a second run reports 0: the count answers "was anything wrong?".
func (s *analysisStore) RepairDenormalisedColumns(ctx context.Context, _ string) (int, error) {
	return s.RepairDenormalisedFrom(ctx, 0, nil)
}

// RepairDenormalisedFrom is RepairDenormalisedColumns over the analyses past
// the id after. done, when non-nil, runs once each page is written, with the
// id of its last analysis and the running count; an error from it stops the
// pass there. A caller that records that id resumes an interrupted pass
// without reading again the pages it finished.
func (s *analysisStore) RepairDenormalisedFrom(ctx context.Context, after int64, done func(lastID int64, repaired int) error) (int, error) {
	type row struct {
		id, posID                              int64
		data                                   []byte
		bestCube                               sql.NullString
		cubeErr, bestMoveErr, forced, closeCub sql.NullInt64
		// label holds the columns the blob describes itself with. A row
		// written with its blob alone has them NULL; one whose blob was
		// replaced without them keeps those of the former blob. Either way
		// they are compared with what the blob derives, not tested for NULL.
		label storedLabelColumns
		// The match's own record of what was played, joined in here rather
		// than looked up row by row: a repair walks every analysis.
		mvMove, mvCube sql.NullString
		// The position's columns its legal plays depend on.
		state           []byte
		por, d1, d2, dt *int64
	}
	repaired := 0
	lastID := after
	for {
		var page []row
		if err := func() error {
			rows, err := s.db.QueryContext(ctx,
				`SELECT a.id, a.position_id, a.data, `+sqlshared.ActionLabelSQL("a.best_cube_action")+`, a.cube_error, a.best_move_equity_error, a.is_forced, a.is_close_cube,
				        a.player1_win_rate, a.player1_gammon_rate, a.player1_backgammon_rate,
				        a.player2_win_rate, a.player2_gammon_rate, a.player2_backgammon_rate,
				        a.analysis_engine, a.analysis_depth, a.creation_date, a.best_move,
				        (SELECT mv.checker_move FROM move mv WHERE mv.position_id = a.position_id AND COALESCE(mv.checker_move, '') <> '' ORDER BY mv.id LIMIT 1),
				        (SELECT `+sqlshared.ActionLabelSQL("mv.cube_action")+` FROM move mv WHERE mv.position_id = a.position_id AND `+sqlshared.ActionNotEmptySQL("mv.cube_action")+` ORDER BY mv.id LIMIT 1),
				        `+sqlshared.PlayPositionColumns+`
				 FROM analysis a LEFT JOIN position p ON p.id = a.position_id
				 WHERE a.id > ? ORDER BY a.id LIMIT ?`, lastID, repairPageSize)
			if err != nil {
				return fmt.Errorf("sqlite: repair: read analyses: %w", err)
			}
			defer rows.Close()
			for rows.Next() {
				var r row
				if err := rows.Scan(&r.id, &r.posID, &r.data, &r.bestCube, &r.cubeErr, &r.bestMoveErr, &r.forced, &r.closeCub, &r.label.rates[0], &r.label.rates[1], &r.label.rates[2], &r.label.rates[3], &r.label.rates[4], &r.label.rates[5], &r.label.engine, &r.label.depth, &r.label.created, &r.label.bestMove, &r.mvMove, &r.mvCube, &r.state, &r.por, &r.d1, &r.d2, &r.dt); err != nil {
					return fmt.Errorf("sqlite: repair: scan: %w", err)
				}
				page = append(page, r)
			}
			return rows.Err()
		}(); err != nil {
			return repaired, err
		}
		if len(page) == 0 {
			// A repaired column is one match_stats summarises.
			if repaired > 0 {
				if err := invalidateAllMatchStats(ctx, s.db); err != nil {
					return repaired, fmt.Errorf("sqlite: repair: invalidate match stats: %w", err)
				}
			}
			return repaired, nil
		}
		lastID = page[len(page)-1].id

		// The moves of the page's positions, scored once the page is done.
		analyses := make(map[int64]*domain.PositionAnalysis, len(page))
		for _, r := range page {
			a, err := engine.DecodeAnalysisFromStorage(r.data)
			if err != nil {
				// An unreadable blob is LEFT ALONE, never zeroed: the columns we have
				// may be wrong, but blanking them would lose the only information
				// left about that position.
				continue
			}
			playedMove, playedCubeAction := engine.PlayedActionsFor(
				a.PlayedMoves, a.PlayedCubeActions,
				[]string{r.mvMove.String}, []string{r.mvCube.String})
			c := engine.PopulateAnalysisColumns(&a, playedMove, playedCubeAction,
				sqlshared.PlayPosition(r.state, r.por, r.d1, r.d2, r.dt))
			analyses[r.posID] = &a
			stored := storedPlayedColumns{bestCube: r.bestCube, cubeErr: r.cubeErr, bestMoveErr: r.bestMoveErr, forced: r.forced, closeCube: r.closeCub}
			labelled, err := s.repairLabel(ctx, r.id, r.posID, !r.label.equal(c), &a, c)
			if err != nil {
				return repaired, err
			}
			if labelled {
				repaired++
			}
			if stored.equal(c) {
				continue
			}
			bestCube, err := actionCode(ctx, s.db, c.BestCubeAction)
			if err != nil {
				return repaired, fmt.Errorf("sqlite: repair: update %d: %w", r.id, err)
			}
			if _, err := s.stmts.exec(ctx, s.db,
				`UPDATE analysis SET best_cube_action=?, cube_error=?, best_move_equity_error=?,
				 is_forced=?, is_close_cube=? WHERE id=?`,
				bestCube, c.CubeError, c.BestMoveErrorArg(), c.IsForced, c.IsCloseCube, r.id); err != nil {
				return repaired, fmt.Errorf("sqlite: repair: update %d: %w", r.id, err)
			}
			if !labelled {
				repaired++
			}
		}
		n, err := sqlshared.RescorePlayedDecisions(ctx, binder{db: s.db}.shared(), "", analyses)
		if err != nil {
			return repaired, fmt.Errorf("sqlite: repair: %w", err)
		}
		repaired += n
		if done != nil {
			if err := done(lastID, repaired); err != nil {
				return repaired, err
			}
		}
	}
}

// storedLabelColumns are the stored columns an analysis describes itself with:
// rates, engine, depth, date.
type storedLabelColumns struct {
	rates          [6]sql.NullInt64
	engine         sql.NullString
	depth, created sql.NullInt64
	bestMove       sql.NullString
}

func (l storedLabelColumns) equal(c engine.AnalysisColumns) bool {
	want := [6]int64{c.Player1WinRate, c.Player1GammonRate, c.Player1BackgammonRate,
		c.Player2WinRate, c.Player2GammonRate, c.Player2BackgammonRate}
	for i, r := range l.rates {
		if !r.Valid || r.Int64 != want[i] {
			return false
		}
	}
	// nullableUnix stores an unset date as NULL.
	createdEqual := !l.created.Valid && c.CreationDate == 0 || l.created.Valid && l.created.Int64 == c.CreationDate
	return l.engine.Valid && l.engine.String == c.AnalysisEngine &&
		l.depth.Valid && l.depth.Int64 == c.AnalysisDepth && createdEqual &&
		// NULL is "not derived yet", which BackfillBestMove owes, not a repair.
		(!l.bestMove.Valid || l.bestMove.String == c.BestMove)
}

// repairLabel rewrites the columns an analysis describes itself with (rates,
// engine, depth, date, best move) for a row where they differ from its blob, and raises the position's
// cube-response flag its played actions imply for any row. It reports whether
// it wrote.
func (s *analysisStore) repairLabel(ctx context.Context, id, positionID int64, stale bool, a *domain.PositionAnalysis, c engine.AnalysisColumns) (bool, error) {
	wrote := false
	for _, action := range a.PlayedCubeActions {
		if engine.IsResponseCubeAction(action) {
			res, err := s.db.ExecContext(ctx, `UPDATE position SET is_cube_response = 1 WHERE id = ? AND is_cube_response = 0`, positionID)
			if err != nil {
				return false, fmt.Errorf("sqlite: repair: flag cube response: %w", err)
			}
			n, _ := res.RowsAffected()
			wrote = n > 0
			break
		}
	}
	if !stale {
		return wrote, nil
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE analysis SET player1_win_rate=?, player1_gammon_rate=?, player1_backgammon_rate=?,
		 player2_win_rate=?, player2_gammon_rate=?, player2_backgammon_rate=?,
		 analysis_engine=?, analysis_depth=?, creation_date=?, best_move=? WHERE id=?`,
		c.Player1WinRate, c.Player1GammonRate, c.Player1BackgammonRate,
		c.Player2WinRate, c.Player2GammonRate, c.Player2BackgammonRate,
		c.AnalysisEngine, c.AnalysisDepth, nullableUnix(c.CreationDate), c.BestMove, id); err != nil {
		return false, fmt.Errorf("sqlite: repair: label %d: %w", id, err)
	}
	return true, nil
}

// WithoutAnalysis streams the positions carrying no analysis at all, by
// ascending id. See the contract's doc comment for why this exists rather than
// a Load per position.
//
// LEFT JOIN … IS NULL rather than NOT EXISTS: the two are equivalent here and
// SQLite plans them the same way, but the join says in one line what the sweep
// is looking for.
func (s *analysisStore) WithoutAnalysis(ctx context.Context, _ string, opts storage.ListOpts) iter.Seq2[*domain.Position, error] {
	return func(yield func(*domain.Position, error) bool) {
		query := `SELECT ` + qualify(positionCols, "p") + `
			 FROM position p LEFT JOIN analysis a ON a.position_id = p.id
			 WHERE (a.position_id IS NULL OR ` + sqlshared.NoEvaluationSQL("a") + `)
			 ORDER BY p.id` + opts.SQL("LIMIT -1")
		rows, err := s.db.QueryContext(ctx, query)
		if err != nil {
			yield(nil, fmt.Errorf("sqlite: list positions without analysis: %w", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanPosition(rows)
			if err != nil {
				yield(nil, fmt.Errorf("sqlite: list positions without analysis: %w", err))
				return
			}
			if !yield(&p, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("sqlite: list positions without analysis: %w", err))
		}
	}
}

// WithoutAnalysisIDs is WithoutAnalysis's predicate over the ids alone.
func (s *analysisStore) WithoutAnalysisIDs(ctx context.Context, _ string) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.id
		 FROM position p LEFT JOIN analysis a ON a.position_id = p.id
		 WHERE (a.position_id IS NULL OR `+sqlshared.NoEvaluationSQL("a")+`)
		 ORDER BY p.id`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list ids without analysis: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("sqlite: list ids without analysis: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// WithoutAnalysisIDsInMatch — see storage.AnalysisStore. DISTINCT because
// several moves of one match can reach one position.
func (s *analysisStore) WithoutAnalysisIDsInMatch(ctx context.Context, _ string, matchID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT p.id
		 FROM position p
		 JOIN move mv ON mv.position_id = p.id
		 JOIN game g ON g.id = mv.game_id
		 WHERE g.match_id = ?
		   AND NOT EXISTS (SELECT 1 FROM analysis a WHERE a.position_id = p.id AND NOT (`+sqlshared.NoEvaluationSQL("a")+`))
		 ORDER BY p.id`, matchID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list match ids without analysis: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("sqlite: list match ids without analysis: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CountWithoutAnalysis is WithoutAnalysisIDs's predicate as a COUNT.
func (s *analysisStore) CountWithoutAnalysis(ctx context.Context, _ string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*)
		 FROM position p LEFT JOIN analysis a ON a.position_id = p.id
		 WHERE (a.position_id IS NULL OR `+sqlshared.NoEvaluationSQL("a")+`)`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("sqlite: count positions without analysis: %w", err)
	}
	return n, nil
}

// CountPositionsWithAnalysisRow — see storage.AnalysisStore.
func (s *analysisStore) CountPositionsWithAnalysisRow(ctx context.Context, _ string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT position_id) FROM analysis`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("sqlite: count positions with an analysis row: %w", err)
	}
	return n, nil
}

// invalidateMatchStatsOfPositionSQL drops the match_stats rows of every
// match reaching one position: an analysis write that changes a column
// those rows summarise (or gives the position its first analysis) makes
// them stale.
const invalidateMatchStatsOfPositionSQL = sqlshared.InvalidateMatchStatsOfPositionsSQL + "(?)" + sqlshared.InvalidateMatchStatsOfPositionsSuffix

// analysisStatsColumnsChange reports whether writing c over positionID's
// stored analysis changes a column match_stats summarises.
func analysisStatsColumnsChange(ctx context.Context, tx execer, positionID int64, c engine.AnalysisColumns) (bool, error) {
	var stored storedPlayedColumns
	var depth, met sql.NullInt64
	var eng sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT `+sqlshared.ActionLabelSQL("best_cube_action")+`, cube_error, best_move_equity_error,
		is_forced, is_close_cube, analysis_engine, analysis_depth, met_id FROM analysis WHERE position_id = ?`, positionID).
		Scan(&stored.bestCube, &stored.cubeErr, &stored.bestMoveErr, &stored.forced, &stored.closeCube, &eng, &depth, &met)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("sqlite: read analysis columns: %w", err)
	}
	return statsColumnsDiffer(stored, eng, depth, met, c), nil
}

// statsColumnsDiffer reports whether writing c over a stored analysis changes
// a column the match_stats rows or their cells summarise: the error columns,
// the counted flags, engine and depth, the best cube action (a cube cell's
// key) and met_id, which the upsert clears for a verdict not gammonNet's.
func statsColumnsDiffer(stored storedPlayedColumns, eng sql.NullString, depth, met sql.NullInt64, c engine.AnalysisColumns) bool {
	return !stored.cubeErr.Valid || !stored.equal(c) ||
		eng.String != c.AnalysisEngine || depth.Int64 != c.AnalysisDepth ||
		sqlshared.UpsertDropsMET(met.Valid, c.AnalysisEngine)
}

// withEngineBatch is how many candidate rows WithEngine reads and decodes per
// round trip.
const withEngineBatch = 1000

// WithEngine — see storage.AnalysisStore.
func (s *analysisStore) WithEngine(ctx context.Context, _ string, enginePrefixes ...string) iter.Seq2[storage.AnalysisRecord, error] {
	return func(yield func(storage.AnalysisRecord, error) bool) {
		var last int64
		for {
			raw, ids, err := s.engineBatch(ctx, last, enginePrefixes)
			if err != nil {
				yield(storage.AnalysisRecord{}, fmt.Errorf("sqlite: analyses by engine: %w", err))
				return
			}
			if len(ids) == 0 {
				return
			}
			last = ids[len(ids)-1]
			decoded, failed := engine.DecodeAnalysesConcurrently(raw)
			for id, err := range failed {
				slog.Warn("decoding stored analysis", "positionID", id, "err", err)
			}
			for _, id := range ids {
				if a, ok := decoded[id]; ok && !yield(storage.AnalysisRecord{PositionID: id, Analysis: a}, nil) {
					return
				}
			}
		}
	}
}

// engineBatch reads the next withEngineBatch candidates past last, closing its
// cursor before returning.
func (s *analysisStore) engineBatch(ctx context.Context, last int64, enginePrefixes []string) (map[int64][]byte, []int64, error) {
	args := []any{last}
	for _, p := range enginePrefixes {
		args = append(args, len(p), p)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT position_id, data FROM analysis
		 WHERE position_id > ? AND (analysis_engine IS NULL`+
			strings.Repeat(` OR substr(analysis_engine, 1, ?) = ?`, len(enginePrefixes))+`)
		 ORDER BY position_id LIMIT ?`,
		append(args, withEngineBatch)...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	raw := make(map[int64][]byte, withEngineBatch)
	var ids []int64
	for rows.Next() {
		var id int64
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			return nil, nil, err
		}
		raw[id] = data
		ids = append(ids, id)
	}
	return raw, ids, rows.Err()
}

// ReencodeAnalyses — see storage.AnalysisStore.
func (s *analysisStore) ReencodeAnalyses(ctx context.Context, scope string, after int64, limit int) (int64, int, error) {
	return sqlshared.ReencodeAnalyses(ctx, binder{db: s.db}.shared(), scope, after, limit)
}

// SaveFresh — see storage.AnalysisStore. A local database pays no round trip.
func (s *analysisStore) SaveFresh(ctx context.Context, scope string, items []storage.FreshAnalysis) error {
	return storage.SaveFreshEach(ctx, s, scope, items)
}

// SaveMany — see storage.AnalysisStore. A local database pays no round trip:
// the loop is the batch.
func (s *analysisStore) SaveMany(ctx context.Context, scope string, analyses map[int64]*domain.PositionAnalysis) error {
	return storage.SaveAnalysesEach(ctx, s, scope, analyses)
}
