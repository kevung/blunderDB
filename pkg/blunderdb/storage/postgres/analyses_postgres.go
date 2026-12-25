package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"log/slog"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

type analysisStore struct{ db execer }

var _ storage.AnalysisStore = (*analysisStore)(nil)

// repairPageSize bounds how many analysis rows RepairDenormalisedColumns
// holds in memory at once (id keyset pagination), as sqlite.repairPageSize.
const repairPageSize = 500

const analysisInsertSQL = `INSERT INTO analysis (
	tenant_id, position_id, data,
	best_cube_action, cube_error, best_move_equity_error,
	player1_win_rate, player1_gammon_rate, player1_backgammon_rate,
	player2_win_rate, player2_gammon_rate, player2_backgammon_rate,
	is_forced, is_close_cube,
	analysis_engine, analysis_depth, creation_date, best_move
) VALUES ($1,$2,$3, $4,$5,$6, $7,$8,$9, $10,$11,$12, $13,$14,
	$15,$16,$17::timestamp AT TIME ZONE 'UTC', $18)`

// analysisBestMoveSQL writes best_move again after an upsert that rewrote
// data with the same best play, which the analysis_best_move_stale trigger
// (077) has set NULL. It does not touch data, so the trigger stays silent, and
// in the upsert's transaction the journal collapses it into the same entry.
const analysisBestMoveSQL = `UPDATE analysis a SET best_move = v.m
  FROM unnest($2::bigint[], $3::text[]) AS v(pid, m)
 WHERE a.tenant_id = $1 AND a.position_id = v.pid AND a.best_move IS NULL`

// analysisUpsertSQL is analysisInsertSQL with the conflict resolved in the
// same statement, so concurrent saves cannot insert two rows. Save checks the
// position is the tenant's first (requireOwned), so a foreign position with or
// without an analysis gets the same ErrNotFound.
// met_id follows the SQLite upsert: dropped unless the verdict is gammonNet's.
const analysisUpsertSQL = analysisInsertSQL + `
ON CONFLICT (tenant_id, position_id) DO UPDATE SET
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
	met_id=CASE WHEN excluded.analysis_engine LIKE 'gammonNet%' THEN analysis.met_id END
WHERE analysis.tenant_id = excluded.tenant_id`

// Save stores (or replaces) the analysis for positionID. The analysis JSON is
// compressed (zstd, see engine.CompressAnalysisData) into the BYTEA data column and the denormalised scalar
// columns are derived. Higher-level merge logic (combining XG and GnuBG
// analyses) stays in the caller, which loads, merges, then calls Save.
func (s *analysisStore) Save(ctx context.Context, scope string, positionID int64, a *domain.PositionAnalysis) error {
	tenant := tenantID(scope)
	if err := dateWritten(ctx, s.db, a); err != nil {
		return err
	}
	c, err := s.prepare(ctx, tenant, positionID, a, nil)
	if err != nil {
		return err
	}
	return s.write(ctx, tenant, positionID, a, c)
}

// Merge — see storage.AnalysisStore.
func (s *analysisStore) Merge(ctx context.Context, scope string, positionID int64, played *storage.PlayedActions, merge func(*domain.PositionAnalysis) *domain.PositionAnalysis) (bool, error) {
	// Read, merge and write run in one transaction so the row lock taken by
	// the read holds until the write: inside a caller's transaction this is a
	// savepoint and the caller's lock scope applies.
	var changed bool
	if storage.IsFreshPosition(ctx, positionID) {
		return s.merge(ctx, scope, positionID, played, merge)
	}
	err := withTx(ctx, s.db, func(tx execer) error {
		var err error
		changed, err = (&analysisStore{db: tx}).merge(ctx, scope, positionID, played, merge)
		return err
	})
	return changed, err
}

func (s *analysisStore) merge(ctx context.Context, scope string, positionID int64, played *storage.PlayedActions, merge func(*domain.PositionAnalysis) *domain.PositionAnalysis) (bool, error) {
	tenant := tenantID(scope)
	var (
		data               []byte
		stored             storedPlayedColumns
		levels, cubelessAt *string
	)
	load := func() error {
		return s.db.QueryRow(ctx,
			`SELECT data, `+sqlshared.TenantActionLabelOrEmptySQL("analysis.best_cube_action")+`, COALESCE(cube_error,0), COALESCE(best_move_equity_error,0),
			        best_move_equity_error IS NULL, COALESCE(is_forced,FALSE), COALESCE(is_close_cube,FALSE), `+deferredUpgradesSQL+`
			 FROM analysis WHERE position_id = $1 AND tenant_id = $2
			 FOR UPDATE`, positionID, tenant).
			Scan(&data, &stored.bestCube, &stored.cubeErr, &stored.bestMoveErr, &stored.bestMoveUnscored, &stored.forced, &stored.closeCube, &levels, &cubelessAt)
	}
	fresh := storage.IsFreshPosition(ctx, positionID)
	err := pgx.ErrNoRows // a position created in this transaction has no analysis yet
	if !fresh {
		err = load()
	}
	if errors.Is(err, pgx.ErrNoRows) && !fresh {
		// FOR UPDATE locks nothing when there is no row, and two writers would
		// both insert, the second over the first. The analysis guard — the one
		// a rollout's guarded transaction holds — serialises them; the row is
		// read again under it, since the writer we waited for may have made it.
		if _, err := s.db.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`,
			guardKey(storage.AnalysisGuardKey(scope, positionID))); err != nil {
			return false, fmt.Errorf("postgres: guard analysis for position %d: %w", positionID, lockTableFull(err))
		}
		err = load()
	}
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("postgres: load analysis for position %d: %w", positionID, err)
	}
	var existing *domain.PositionAnalysis
	var oldKey []byte
	if found {
		a, err := engine.DecodeAnalysisFromStorage(data)
		if err != nil {
			return false, fmt.Errorf("postgres: decode analysis for position %d: %w: %w", positionID, storage.ErrUndecodableAnalysis, err)
		}
		upgrades, err := newDeferredUpgrades(levels, cubelessAt)
		if err != nil {
			return false, err
		}
		if err := upgrades.apply(ctx, s.db, scope, map[int64]*domain.PositionAnalysis{positionID: &a}); err != nil {
			return false, err
		}
		// The key is taken before merge runs: merge may share and mutate
		// existing's slices.
		if oldKey, err = engine.AnalysisContentKey(&a); err != nil {
			return false, fmt.Errorf("postgres: key analysis for position %d: %w", positionID, err)
		}
		existing = &a
	}
	merged := merge(existing)
	if merged == nil {
		return false, nil
	}
	if err := dateWritten(ctx, s.db, merged); err != nil {
		return false, err
	}
	c, err := s.prepare(ctx, tenant, positionID, merged, played)
	if err != nil {
		return false, err
	}
	if found && stored.equal(c) {
		newKey, err := engine.AnalysisContentKey(merged)
		if err != nil {
			return false, fmt.Errorf("postgres: key analysis for position %d: %w", positionID, err)
		}
		if bytes.Equal(oldKey, newKey) {
			return false, nil
		}
	}
	return true, s.write(ctx, tenant, positionID, merged, c)
}

// storedPlayedColumns are the stored columns that depend on the played
// actions as well as on the blob — the ones RepairDenormalisedColumns checks.
type storedPlayedColumns struct {
	bestCube             string
	cubeErr, bestMoveErr int64
	bestMoveUnscored     bool // best_move_equity_error is NULL
	forced, closeCube    bool
}

func (p storedPlayedColumns) equal(c engine.AnalysisColumns) bool {
	return c.BestCubeAction == p.bestCube && c.CubeError == p.cubeErr &&
		c.BestMoveEquityError == p.bestMoveErr && c.BestMoveUnscored == p.bestMoveUnscored &&
		(c.IsForced == 1) == p.forced && (c.IsCloseCube == 1) == p.closeCube
}

// prepare stamps a with its position, rounds it for storage and derives its
// scalar columns. The played actions come from the analysis when it states
// them, and from the match when it does not — see engine.PlayedActionsFor:
// from played when the caller knows the decision, else from the move table.
// The lookup is skipped when the blob or played already answers, so an import
// pays nothing for it.
func (s *analysisStore) prepare(ctx context.Context, tenant, positionID int64, a *domain.PositionAnalysis, played *storage.PlayedActions) (engine.AnalysisColumns, error) {
	a.PositionID = int(positionID)
	playedMove, playedCubeAction := engine.PlayedActionsFor(a.PlayedMoves, a.PlayedCubeActions, nil, nil)
	switch {
	case playedMove != "" && playedCubeAction != "":
	case played != nil:
		playedMove, playedCubeAction = engine.PlayedActionsFor(
			[]string{playedMove}, []string{playedCubeAction}, []string{played.CheckerMove}, []string{played.CubeAction})
	default:
		mvMove, mvCube, err := s.playedActionsFromMatch(ctx, tenant, positionID)
		if err != nil {
			return engine.AnalysisColumns{}, err
		}
		playedMove, playedCubeAction = engine.PlayedActionsFor(
			[]string{playedMove}, []string{playedCubeAction}, []string{mvMove}, []string{mvCube})
	}
	pos, err := s.positionOf(ctx, tenant, positionID, a, played)
	if err != nil {
		return engine.AnalysisColumns{}, err
	}
	engine.RoundAnalysisForStorage(a)
	return engine.PopulateAnalysisColumns(a, playedMove, playedCubeAction, pos), nil
}

// positionOf reads the position a checker analysis is for, nil when it is
// gone or has no dice; a cube-only analysis needs none, and a caller holding the position
// (storage.PlayedActions) spares the read.
func (s *analysisStore) positionOf(ctx context.Context, tenant, positionID int64, a *domain.PositionAnalysis, played *storage.PlayedActions) (*domain.Position, error) {
	if ca := a.ColumnSource().CheckerAnalysis; ca == nil || len(ca.Moves) == 0 {
		return nil, nil
	}
	if played != nil && played.Position != nil {
		return played.Position, nil
	}
	var state []byte
	var por, d1, d2, dt *int64
	err := s.db.QueryRow(ctx, `SELECT `+sqlshared.PlayPositionColumns+` FROM position p WHERE p.id = $1 AND p.tenant_id = $2`,
		positionID, tenant).Scan(&state, &por, &d1, &d2, &dt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: read position %d to replay its plays: %w", positionID, err)
	}
	return sqlshared.PlayPosition(state, por, d1, d2, dt), nil
}

// write encodes a prepared analysis into the BYTEA data column and upserts
// it with its columns.
func (s *analysisStore) write(ctx context.Context, tenant, positionID int64, a *domain.PositionAnalysis, c engine.AnalysisColumns) error {
	data, err := engine.EncodeAnalysisForStorage(a)
	if err != nil {
		return fmt.Errorf("postgres: encode analysis: %w", err)
	}

	// The analysis row and the position flag it implies are one write.
	body := func(tx execer) error {
		fresh := storage.IsFreshPosition(ctx, positionID)
		if !fresh {
			if err := requireOwned(ctx, tx, tenant, "position", positionID); err != nil {
				return fmt.Errorf("postgres: save analysis for position %d: %w", positionID, err)
			}
			if err := invalidateMatchStatsOnAnalysis(ctx, tx, tenant, positionID, c); err != nil {
				return err
			}
		}
		if err := sqlshared.RaiseReaderFloorForAnalysis(ctx, shared{tx}, a); err != nil {
			return err
		}
		bestCube, err := actionCode(ctx, tx, tenant, c.BestCubeAction)
		if err != nil {
			return fmt.Errorf("postgres: save analysis: %w", err)
		}
		tag, err := tx.Exec(ctx, analysisUpsertSQL,
			tenant, positionID, data,
			bestCube, c.CubeError, c.BestMoveErrorArg(),
			c.Player1WinRate, c.Player1GammonRate, c.Player1BackgammonRate,
			c.Player2WinRate, c.Player2GammonRate, c.Player2BackgammonRate,
			c.IsForced != 0, c.IsCloseCube != 0,
			c.AnalysisEngine, c.AnalysisDepth, nullableUnix(c.CreationDate), c.BestMove)
		if isForeignKeyViolation(err, "analysis_position_tenant_fkey") {
			// The position was deleted after the ownership check: the same
			// refusal requireOwned gives, without the driver's text.
			return fmt.Errorf("postgres: save analysis for position %d: postgres: position: %w", positionID, storage.ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("postgres: save analysis: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("postgres: save analysis for position %d: %w", positionID, storage.ErrNotFound)
		}
		if !fresh {
			if _, err := tx.Exec(ctx, analysisBestMoveSQL, tenant, []int64{positionID}, []string{c.BestMove}); err != nil {
				return fmt.Errorf("postgres: save analysis best move: %w", err)
			}
		}
		// The moves played here are scored against the analysis just written.
		if !fresh {
			if _, err := sqlshared.RescorePlayedDecisions(ctx, binder{tx}.shared(), scopeOfTenant(tenant), map[int64]*domain.PositionAnalysis{positionID: a}); err != nil {
				return err
			}
		}

		// Flag the position as a take/pass cube response if any played cube action is
		// a response (only ever set to TRUE; OR semantics for a deduped position).
		for _, action := range a.PlayedCubeActions {
			if engine.IsResponseCubeAction(action) {
				if _, err := tx.Exec(ctx,
					`UPDATE position SET is_cube_response = TRUE WHERE id = $1 AND tenant_id = $2`,
					positionID, tenant); err != nil {
					return fmt.Errorf("postgres: flag cube response: %w", err)
				}
				break
			}
		}
		return nil
	}
	// A position created by this very transaction has no reader and no row to
	// protect: the savepoint would cost two round trips to guard nothing.
	if storage.IsFreshPosition(ctx, positionID) {
		return body(s.db)
	}
	return withTx(ctx, s.db, body)
}

// Load returns the decoded analysis for positionID, or ErrNotFound. The
// compressed payload is transparently decompressed.
func (s *analysisStore) Load(ctx context.Context, scope string, positionID int64) (*domain.PositionAnalysis, error) {
	var data []byte
	var levels, cubelessAt *string
	err := s.db.QueryRow(ctx,
		`SELECT data, `+deferredUpgradesSQL+` FROM analysis WHERE position_id = $1 AND tenant_id = $2`,
		positionID, tenantID(scope)).Scan(&data, &levels, &cubelessAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("postgres: load analysis for position %d: %w", positionID, storage.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: load analysis for position %d: %w", positionID, err)
	}
	a, err := engine.DecodeAnalysisFromStorage(data)
	if err != nil {
		return nil, fmt.Errorf("postgres: decode analysis for position %d: %w", positionID, err)
	}
	upgrades, err := newDeferredUpgrades(levels, cubelessAt)
	if err != nil {
		return nil, err
	}
	return &a, upgrades.apply(ctx, s.db, scope, map[int64]*domain.PositionAnalysis{positionID: &a})
}

// Delete removes the analysis for positionID.
// The matches reaching the position lose their match_stats rows in the same
// transaction: their counted decisions change with it, and a Compute running
// between two separate statements could refill a row from the analysis about
// to disappear.
func (s *analysisStore) Delete(ctx context.Context, scope string, positionID int64) error {
	return withTx(ctx, s.db, func(tx execer) error {
		if _, err := tx.Exec(ctx, `DELETE FROM match_stats WHERE tenant_id = $1 AND match_id IN
			(SELECT g.match_id FROM move mv JOIN game g ON g.id = mv.game_id
			  WHERE mv.position_id = $2 AND mv.tenant_id = $1)`, tenantID(scope), positionID); err != nil {
			return fmt.Errorf("postgres: invalidate match stats of position %d: %w", positionID, err)
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM analysis WHERE position_id = $1 AND tenant_id = $2`,
			positionID, tenantID(scope)); err != nil {
			return fmt.Errorf("postgres: delete analysis for position %d: %w", positionID, err)
		}
		_, err := sqlshared.RescorePlayedDecisions(ctx, binder{tx}.shared(), scope, map[int64]*domain.PositionAnalysis{positionID: nil})
		return err
	})
}

// playedActionsFromMatch reads the earliest recorded checker move and cube
// action for a position from the `move` table — the actions an analysis
// computed here cannot know. Earliest by move id, so the answer is
// stable across runs when a deduplicated position was played more than once.
// Scoped by tenant like every other read here: RLS is a backstop, not the
// only fence.
func (s *analysisStore) playedActionsFromMatch(ctx context.Context, tenant int64, positionID int64) (checkerMove, cubeAction string, err error) {
	var mv, ca *string
	err = s.db.QueryRow(ctx, playedActionsSQL, positionID, tenant).Scan(&mv, &ca)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("postgres: read played actions for position %d: %w", positionID, err)
	}
	return deref(mv), deref(ca), nil
}

// playedActionsSQL is one row of two scalar subqueries rather than a join: a
// position may have several move rows, and each column wants the earliest
// NON-EMPTY one of its own — a cube action and a checker move are recorded on
// different rows.
var playedActionsSQL = `SELECT
	(SELECT mv.checker_move FROM move mv WHERE mv.position_id = $1 AND mv.tenant_id = $2 AND COALESCE(mv.checker_move, '') <> '' ORDER BY mv.id LIMIT 1),
	(SELECT ` + sqlshared.TenantActionLabelSQL("mv.cube_action") + ` FROM move mv WHERE mv.position_id = $1 AND mv.tenant_id = $2 AND ` + sqlshared.ActionNotEmptySQL("mv.cube_action") + ` ORDER BY mv.id LIMIT 1)`

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// LoadMany — see storage.AnalysisStore. ids is walked in loadByIDsChunk-sized
// rounds, each its own `= ANY($1)` query, exactly as positionStore.LoadByIDs
// walks its own (a cancelled context is noticed between rounds); the payloads
// are then decoded in parallel
// (engine.DecodeAnalysesConcurrently).
func (s *analysisStore) LoadMany(ctx context.Context, scope string, ids []int64) (map[int64]*domain.PositionAnalysis, error) {
	raw := make(map[int64][]byte, len(ids))
	var levels, cubelessAt *string
	for start := 0; start < len(ids); start += loadByIDsChunk {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		batch := ids[start:min(start+loadByIDsChunk, len(ids))]
		if err := func() error {
			rows, err := s.db.Query(ctx,
				`SELECT position_id, data, `+deferredUpgradesSQL+` FROM analysis WHERE position_id = ANY($1) AND tenant_id = $2`,
				batch, tenantID(scope))
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id int64
				var data []byte
				if err := rows.Scan(&id, &data, &levels, &cubelessAt); err != nil {
					return err
				}
				raw[id] = data
			}
			return rows.Err()
		}(); err != nil {
			return nil, fmt.Errorf("postgres: load analyses: %w", err)
		}
	}
	decoded, failed := engine.DecodeAnalysesConcurrently(raw)
	for id, err := range failed {
		slog.Warn("decoding stored analysis", "positionID", id, "err", err)
	}
	upgrades, err := newDeferredUpgrades(levels, cubelessAt)
	if err != nil {
		return nil, err
	}
	return decoded, upgrades.apply(ctx, s.db, scope, decoded)
}

// RepairDenormalisedColumns — see storage.AnalysisStore. Scoped to the tenant,
// unlike the SQLite backend (one database, one library): a repair must never
// reach beyond the tenant it was asked for.
//
// Rows are read, decoded and rewritten a page at a time (repairPageSize),
// never loaded whole.
func (s *analysisStore) RepairDenormalisedColumns(ctx context.Context, scope string) (int, error) {
	tid := tenantID(scope)
	repaired, err := repairDenormalisedColumns(ctx, s.db, &tid)
	if err != nil || repaired.stats == 0 {
		return repaired.rows, err
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM match_stats WHERE tenant_id = $1`, tid); err != nil {
		return repaired.rows, fmt.Errorf("postgres: repair: invalidate match stats: %w", err)
	}
	return repaired.rows, nil
}

// repairCount counts the rows a repair wrote, and those of them that changed
// a column match_stats summarises.
type repairCount struct{ rows, stats int }

// repairDenormalisedColumns recomputes the analysis columns of tenant's rows,
// every tenant's when tenant is nil, and rescores the moves of their
// positions (sqlshared.RescorePlayedDecisions). It returns how many rows of
// either kind changed; the caller invalidates match_stats when repairCount.stats
// says one of them changed a column they summarise.
func repairDenormalisedColumns(ctx context.Context, db execer, tenant *int64) (repairCount, error) {
	n, _, err := repairDenormalisedPages(ctx, db, tenant, 0, 0)
	return n, err
}

// repairDenormalisedPages is repairDenormalisedColumns over the analyses past
// id after, at most maxPages pages of repairPageSize (0: all of them). It
// returns the id it stopped at: equal to after when nothing was left.
func repairDenormalisedPages(ctx context.Context, db execer, tenant *int64, after int64, maxPages int) (repairCount, int64, error) {
	type row struct {
		id, tenant, posID    int64
		data                 []byte
		bestCube             string
		cubeErr, bestMoveErr int64
		bestMoveUnscored     bool
		forced, closeCub     bool
		bestMove             *string
		// The position's columns its legal plays depend on.
		state           []byte
		por, d1, d2, dt *int64
		// The match's own record of what was played, joined in here rather
		// than looked up row by row: a repair walks every analysis in the
		// tenant.
		mvMove, mvCube *string
	}
	var repaired repairCount
	lastID := after
	for pages := 0; maxPages == 0 || pages < maxPages; pages++ {
		var page []row
		if err := func() error {
			rows, err := db.Query(ctx,
				`SELECT a.id, a.tenant_id, a.position_id, a.data, `+sqlshared.TenantActionLabelOrEmptySQL("a.best_cube_action")+`, COALESCE(a.cube_error,0),
				        COALESCE(a.best_move_equity_error,0), a.best_move_equity_error IS NULL, a.is_forced, a.is_close_cube, a.best_move,
				        (SELECT mv.checker_move FROM move mv WHERE mv.position_id = a.position_id AND mv.tenant_id = a.tenant_id AND COALESCE(mv.checker_move, '') <> '' ORDER BY mv.id LIMIT 1),
				        (SELECT `+sqlshared.TenantActionLabelSQL("mv.cube_action")+` FROM move mv WHERE mv.position_id = a.position_id AND mv.tenant_id = a.tenant_id AND `+sqlshared.ActionNotEmptySQL("mv.cube_action")+` ORDER BY mv.id LIMIT 1),
				        `+sqlshared.PlayPositionColumns+`
				 FROM analysis a LEFT JOIN position p ON p.id = a.position_id AND p.tenant_id = a.tenant_id
				 WHERE ($1::bigint IS NULL OR a.tenant_id = $1) AND a.id > $2 ORDER BY a.id LIMIT $3`,
				tenant, lastID, repairPageSize)
			if err != nil {
				return fmt.Errorf("postgres: repair: read analyses: %w", err)
			}
			defer rows.Close()
			for rows.Next() {
				var r row
				if err := rows.Scan(&r.id, &r.tenant, &r.posID, &r.data, &r.bestCube, &r.cubeErr, &r.bestMoveErr, &r.bestMoveUnscored, &r.forced, &r.closeCub, &r.bestMove, &r.mvMove, &r.mvCube, &r.state, &r.por, &r.d1, &r.d2, &r.dt); err != nil {
					return fmt.Errorf("postgres: repair: scan: %w", err)
				}
				page = append(page, r)
			}
			return rows.Err()
		}(); err != nil {
			return repaired, lastID, err
		}
		if len(page) == 0 {
			return repaired, lastID, nil
		}
		lastID = page[len(page)-1].id

		// The moves of the page's positions, scored once the page is done,
		// tenant by tenant: a repair of every tenant walks them all.
		analyses := map[int64]map[int64]*domain.PositionAnalysis{}
		for _, r := range page {
			a, err := engine.DecodeAnalysisFromStorage(r.data)
			if err != nil {
				continue // blob illisible : on laisse en place plutôt que de l'écraser
			}
			playedMove, playedCubeAction := engine.PlayedActionsFor(
				a.PlayedMoves, a.PlayedCubeActions,
				[]string{deref(r.mvMove)}, []string{deref(r.mvCube)})
			c := engine.PopulateAnalysisColumns(&a, playedMove, playedCubeAction,
				sqlshared.PlayPosition(r.state, r.por, r.d1, r.d2, r.dt))
			if analyses[r.tenant] == nil {
				analyses[r.tenant] = map[int64]*domain.PositionAnalysis{}
			}
			analyses[r.tenant][r.posID] = &a
			stored := storedPlayedColumns{bestCube: r.bestCube, cubeErr: r.cubeErr, bestMoveErr: r.bestMoveErr,
				bestMoveUnscored: r.bestMoveUnscored, forced: r.forced, closeCube: r.closeCub}
			// A NULL best move is not derived yet: runBestMoveBackfill owes it,
			// not this pass, whose writes the journal reports.
			statsStale := !stored.equal(c)
			if !statsStale && (r.bestMove == nil || *r.bestMove == c.BestMove) {
				continue
			}
			bestCube, err := actionCode(ctx, db, r.tenant, c.BestCubeAction)
			if err != nil {
				return repaired, lastID, fmt.Errorf("postgres: repair: update %d: %w", r.id, err)
			}
			if _, err := db.Exec(ctx,
				`UPDATE analysis SET best_cube_action=$1, cube_error=$2, best_move_equity_error=$3,
				 is_forced=$4, is_close_cube=$5, best_move=$8 WHERE id=$6 AND tenant_id=$7`,
				bestCube, c.CubeError, c.BestMoveErrorArg(),
				c.IsForced == 1, c.IsCloseCube == 1, r.id, r.tenant, c.BestMove); err != nil {
				return repaired, lastID, fmt.Errorf("postgres: repair: update %d: %w", r.id, err)
			}
			// match_stats summarises no best_move: a row stale in it alone
			// is written and counted, but does not invalidate them.
			repaired.rows++
			if statsStale {
				repaired.stats++
			}
		}
		for tenant, of := range analyses {
			n, err := sqlshared.RescorePlayedDecisions(ctx, binder{db}.shared(), scopeOfTenant(tenant), of)
			if err != nil {
				return repaired, lastID, fmt.Errorf("postgres: repair: %w", err)
			}
			repaired.rows += n
			repaired.stats += n
		}
	}
	return repaired, lastID, nil
}

// WithoutAnalysis streams the positions of a tenant carrying no analysis at
// all, by ascending id. See the contract's doc comment for why this exists
// rather than a Load per position.
func (s *analysisStore) WithoutAnalysis(ctx context.Context, scope string, opts storage.ListOpts) iter.Seq2[*domain.Position, error] {
	return func(yield func(*domain.Position, error) bool) {
		query := `SELECT ` + qualifiedPositionCols("p") + `
			 FROM position p LEFT JOIN analysis a
			   ON a.position_id = p.id AND a.tenant_id = p.tenant_id
			 WHERE p.tenant_id = $1 AND (a.position_id IS NULL OR ` + sqlshared.NoEvaluationSQL("a") + `)
			 ORDER BY p.id` + opts.SQL("")
		rows, err := s.db.Query(ctx, query, tenantID(scope))
		if err != nil {
			yield(nil, fmt.Errorf("postgres: list positions without analysis: %w", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanPosition(rows)
			if err != nil {
				yield(nil, fmt.Errorf("postgres: list positions without analysis: %w", err))
				return
			}
			if !yield(&p, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: list positions without analysis: %w", err))
		}
	}
}

// WithoutAnalysisIDs is WithoutAnalysis's predicate over the ids alone.
func (s *analysisStore) WithoutAnalysisIDs(ctx context.Context, scope string) ([]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT p.id
		 FROM position p LEFT JOIN analysis a
		   ON a.position_id = p.id AND a.tenant_id = p.tenant_id
		 WHERE p.tenant_id = $1 AND (a.position_id IS NULL OR `+sqlshared.NoEvaluationSQL("a")+`)
		 ORDER BY p.id`, tenantID(scope))
	if err != nil {
		return nil, fmt.Errorf("postgres: list ids without analysis: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("postgres: list ids without analysis: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// WithoutAnalysisIDsInMatch — see storage.AnalysisStore. DISTINCT because
// several moves of one match can reach one position.
func (s *analysisStore) WithoutAnalysisIDsInMatch(ctx context.Context, scope string, matchID int64) ([]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT DISTINCT p.id
		 FROM position p
		 JOIN move mv ON mv.position_id = p.id AND mv.tenant_id = p.tenant_id
		 JOIN game g ON g.id = mv.game_id AND g.tenant_id = mv.tenant_id
		 WHERE p.tenant_id = $1 AND g.match_id = $2
		   AND NOT EXISTS (SELECT 1 FROM analysis a
		                    WHERE a.position_id = p.id AND a.tenant_id = p.tenant_id
		                      AND NOT (`+sqlshared.NoEvaluationSQL("a")+`))
		 ORDER BY p.id`, tenantID(scope), matchID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list match ids without analysis: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("postgres: list match ids without analysis: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CountWithoutAnalysis is WithoutAnalysisIDs's predicate as a COUNT.
func (s *analysisStore) CountWithoutAnalysis(ctx context.Context, scope string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT COUNT(*)
		 FROM position p LEFT JOIN analysis a
		   ON a.position_id = p.id AND a.tenant_id = p.tenant_id
		 WHERE p.tenant_id = $1 AND (a.position_id IS NULL OR `+sqlshared.NoEvaluationSQL("a")+`)`, tenantID(scope)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: count positions without analysis: %w", err)
	}
	return n, nil
}

// CountPositionsWithAnalysisRow — see storage.AnalysisStore.
func (s *analysisStore) CountPositionsWithAnalysisRow(ctx context.Context, scope string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT COUNT(DISTINCT position_id) FROM analysis WHERE tenant_id = $1`, tenantID(scope)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: count positions with an analysis row: %w", err)
	}
	return n, nil
}

// invalidateMatchStatsOnAnalysis drops the match_stats rows of every match
// reaching positionID when the analysis about to be written changes a column
// those rows summarise (or the position had no analysis). An unchanged
// rewrite costs one indexed read and invalidates nothing.
func invalidateMatchStatsOnAnalysis(ctx context.Context, tx execer, tenant, positionID int64, c engine.AnalysisColumns) error {
	var cubeErr, moveErr, depth, metID *int64
	var forced, closeCube *bool
	var eng, bestCube *string
	err := tx.QueryRow(ctx, `SELECT a.cube_error, a.best_move_equity_error, a.is_forced, a.is_close_cube,
		a.analysis_engine, a.analysis_depth, `+sqlshared.TenantActionLabelSQL("a.best_cube_action")+`, a.met_id
		FROM analysis a WHERE a.position_id = $1 AND a.tenant_id = $2`, positionID, tenant).
		Scan(&cubeErr, &moveErr, &forced, &closeCube, &eng, &depth, &bestCube, &metID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("postgres: read analysis columns: %w", err)
	}
	deref := func(p *int64) int64 {
		if p == nil {
			return 0
		}
		return *p
	}
	derefS := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	if err == nil && cubeErr != nil && *cubeErr == c.CubeError && (moveErr == nil) == c.BestMoveUnscored && (moveErr == nil || *moveErr == c.BestMoveEquityError) &&
		forced != nil && *forced == (c.IsForced != 0) && closeCube != nil && *closeCube == (c.IsCloseCube != 0) &&
		eng != nil && *eng == c.AnalysisEngine && deref(depth) == c.AnalysisDepth &&
		derefS(bestCube) == c.BestCubeAction && !sqlshared.UpsertDropsMET(metID != nil, c.AnalysisEngine) {
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM match_stats WHERE tenant_id = $1 AND match_id IN
		(SELECT g.match_id FROM move mv JOIN game g ON g.id = mv.game_id
		  WHERE mv.position_id = $2 AND mv.tenant_id = $1)`, tenant, positionID); err != nil {
		return fmt.Errorf("postgres: invalidate match stats: %w", err)
	}
	return nil
}

// withEngineBatch is how many candidate rows WithEngine reads and decodes per
// round trip.
const withEngineBatch = 1000

// WithEngine — see storage.AnalysisStore.
func (s *analysisStore) WithEngine(ctx context.Context, scope string, enginePrefixes ...string) iter.Seq2[storage.AnalysisRecord, error] {
	return func(yield func(storage.AnalysisRecord, error) bool) {
		var last int64
		for {
			raw, ids, upgrades, err := s.engineBatch(ctx, scope, last, enginePrefixes)
			if err != nil {
				yield(storage.AnalysisRecord{}, fmt.Errorf("postgres: analyses by engine: %w", err))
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
			if err := upgrades.apply(ctx, s.db, scope, decoded); err != nil {
				yield(storage.AnalysisRecord{}, err)
				return
			}
			for _, id := range ids {
				if a, ok := decoded[id]; ok && !yield(storage.AnalysisRecord{PositionID: id, Analysis: a}, nil) {
					return
				}
			}
		}
	}
}

func (s *analysisStore) engineBatch(ctx context.Context, scope string, last int64, enginePrefixes []string) (map[int64][]byte, []int64, deferredUpgrades, error) {
	args := []any{tenantID(scope), last, withEngineBatch}
	engines := ""
	for _, p := range enginePrefixes {
		args = append(args, len(p), p)
		engines += fmt.Sprintf(` OR left(analysis_engine, $%d) = $%d`, len(args)-1, len(args))
	}
	rows, err := s.db.Query(ctx,
		`SELECT position_id, data, `+deferredUpgradesSQL+` FROM analysis
		 WHERE tenant_id = $1 AND position_id > $2
		   AND (analysis_engine IS NULL`+engines+`)
		 ORDER BY position_id LIMIT $3`,
		args...)
	if err != nil {
		return nil, nil, deferredUpgrades{}, err
	}
	defer rows.Close()
	raw := make(map[int64][]byte, withEngineBatch)
	var ids []int64
	var levels, cubelessAt *string
	for rows.Next() {
		var id int64
		var data []byte
		if err := rows.Scan(&id, &data, &levels, &cubelessAt); err != nil {
			return nil, nil, deferredUpgrades{}, err
		}
		raw[id] = data
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, deferredUpgrades{}, err
	}
	upgrades, err := newDeferredUpgrades(levels, cubelessAt)
	return raw, ids, upgrades, err
}

// ReencodeAnalyses — see storage.AnalysisStore.
func (s *analysisStore) ReencodeAnalyses(ctx context.Context, scope string, after int64, limit int) (int64, int, error) {
	return sqlshared.ReencodeAnalyses(ctx, binder{s.db}.shared(), scope, after, limit)
}

// SaveMany — see storage.AnalysisStore. A position not named fresh is saved
// as Save saves it. The fresh ones go by chunks of saveManyChunk: one read of
// their plays, one pipeline of upserts, one update of the cube-response
// flags. Nothing reaches a fresh position yet, so the played actions are the
// analysis's own, as Save would find them, and the ownership check, the stats
// invalidation and the rescoring Save does have nothing to act on.
func (s *analysisStore) SaveMany(ctx context.Context, scope string, analyses map[int64]*domain.PositionAnalysis) error {
	bt, ok := s.db.(batcher)
	if !ok {
		return storage.SaveAnalysesEach(ctx, s, scope, analyses)
	}
	var fresh []int64
	for _, id := range slices.Sorted(maps.Keys(analyses)) {
		if storage.IsFreshPosition(ctx, id) {
			fresh = append(fresh, id)
			continue
		}
		if err := s.Save(ctx, scope, id, analyses[id]); err != nil {
			return err
		}
	}
	tenant := tenantID(scope)
	codes := map[string]int64{}
	for start := 0; start < len(fresh); start += saveManyChunk {
		chunk := fresh[start:min(start+saveManyChunk, len(fresh))]
		written := make([]*domain.PositionAnalysis, len(chunk))
		for i, id := range chunk {
			written[i] = analyses[id]
		}
		if err := dateWritten(ctx, s.db, written...); err != nil {
			return err
		}
		plays, err := s.playPositions(ctx, tenant, chunk)
		if err != nil {
			return err
		}
		b := &pgx.Batch{}
		var responses []int64
		moves := make([]string, 0, len(chunk))
		for _, id := range chunk {
			a := analyses[id]
			c, err := s.prepare(ctx, tenant, id, a, &storage.PlayedActions{Position: plays[id]})
			if err != nil {
				return err
			}
			data, err := engine.EncodeAnalysisForStorage(a)
			if err != nil {
				return fmt.Errorf("postgres: encode analysis: %w", err)
			}
			// Raised before the batch that writes the blob: a floor raised
			// for a write that then fails only refuses older readers sooner.
			if err := sqlshared.RaiseReaderFloorForAnalysis(ctx, shared{s.db}, a); err != nil {
				return err
			}
			bestCube, known := codes[c.BestCubeAction]
			if !known {
				if bestCube, err = actionCode(ctx, s.db, tenant, c.BestCubeAction); err != nil {
					return fmt.Errorf("postgres: save analysis: %w", err)
				}
				codes[c.BestCubeAction] = bestCube
			}
			b.Queue(analysisUpsertSQL,
				tenant, id, data,
				bestCube, c.CubeError, c.BestMoveErrorArg(),
				c.Player1WinRate, c.Player1GammonRate, c.Player1BackgammonRate,
				c.Player2WinRate, c.Player2GammonRate, c.Player2BackgammonRate,
				c.IsForced != 0, c.IsCloseCube != 0,
				c.AnalysisEngine, c.AnalysisDepth, nullableUnix(c.CreationDate), c.BestMove)
			moves = append(moves, c.BestMove)
			if slices.ContainsFunc(a.PlayedCubeActions, engine.IsResponseCubeAction) {
				responses = append(responses, id)
			}
		}
		b.Queue(analysisBestMoveSQL, tenant, chunk, moves)
		res := bt.SendBatch(ctx, b)
		for _, id := range chunk {
			tag, err := res.Exec()
			if err != nil {
				_ = res.Close()
				return fmt.Errorf("postgres: save analysis: %w", referenced(err))
			}
			if tag.RowsAffected() == 0 {
				_ = res.Close()
				return fmt.Errorf("postgres: save analysis for position %d: %w", id, storage.ErrNotFound)
			}
		}
		if _, err := res.Exec(); err != nil {
			_ = res.Close()
			return fmt.Errorf("postgres: save analysis best move: %w", err)
		}
		if err := res.Close(); err != nil {
			return fmt.Errorf("postgres: save analysis: %w", referenced(err))
		}
		if len(responses) > 0 {
			if _, err := s.db.Exec(ctx,
				`UPDATE position SET is_cube_response = TRUE WHERE tenant_id = $1 AND id = ANY($2)`,
				tenant, responses); err != nil {
				return fmt.Errorf("postgres: flag cube response: %w", err)
			}
		}
	}
	return nil
}

// analysisBulkTypes are the columns of analysisInsertSQL, in order.
var analysisBulkTypes = []string{
	bulkBigint, bulkBigint, bulkBytea,
	bulkInt, bulkBigint, bulkBigint,
	bulkBigint, bulkBigint, bulkBigint,
	bulkBigint, bulkBigint, bulkBigint,
	bulkBool, bulkBool,
	bulkText, bulkInt, bulkTime, bulkText,
}

var analysisBulkInsertSQL = insertHead(analysisInsertSQL) + " " + unnestSelect(analysisBulkTypes)

// SaveFresh — see storage.AnalysisStore. A chunk is one statement, and one
// more for the cube-response flags.
func (s *analysisStore) SaveFresh(ctx context.Context, scope string, items []storage.FreshAnalysis) error {
	tenant := tenantID(scope)
	for start := 0; start < len(items); start += saveManyChunk {
		chunk := items[start:min(start+saveManyChunk, len(items))]
		rows := make([][]any, len(chunk))
		written := make([]*domain.PositionAnalysis, len(chunk))
		for i, it := range chunk {
			written[i] = it.Analysis
		}
		if err := dateWritten(ctx, s.db, written...); err != nil {
			return err
		}
		var responses []int64
		for i, it := range chunk {
			c, err := s.prepare(ctx, tenant, it.PositionID, it.Analysis, it.Played)
			if err != nil {
				return err
			}
			data, err := engine.EncodeAnalysisForStorage(it.Analysis)
			if err != nil {
				return fmt.Errorf("postgres: encode analysis: %w", err)
			}
			if err := sqlshared.RaiseReaderFloorForAnalysis(ctx, shared{s.db}, it.Analysis); err != nil {
				return err
			}
			bestCube, err := actionCode(ctx, s.db, tenant, c.BestCubeAction)
			if err != nil {
				return fmt.Errorf("postgres: save analysis: %w", err)
			}
			rows[i] = []any{
				tenant, it.PositionID, data,
				bestCube, c.CubeError, c.BestMoveErrorArg(),
				c.Player1WinRate, c.Player1GammonRate, c.Player1BackgammonRate,
				c.Player2WinRate, c.Player2GammonRate, c.Player2BackgammonRate,
				c.IsForced != 0, c.IsCloseCube != 0,
				c.AnalysisEngine, c.AnalysisDepth, nullableUnix(c.CreationDate), c.BestMove,
			}
			if slices.ContainsFunc(it.Analysis.PlayedCubeActions, engine.IsResponseCubeAction) {
				responses = append(responses, it.PositionID)
			}
		}
		q, args, err := bulkStatement(ctx, s.db, analysisBulkInsertSQL, analysisBulkTypes, rows)
		if err != nil {
			return err
		}
		if _, err := s.db.Exec(ctx, q, args...); err != nil {
			return fmt.Errorf("postgres: save analysis: %w", referenced(err))
		}
		if err := analyzeFirstOfTenant(ctx, s.db, "analysis", "position_id", tenant, chunk[0].PositionID); err != nil {
			return err
		}
		if len(responses) > 0 {
			if _, err := s.db.Exec(ctx,
				`UPDATE position SET is_cube_response = TRUE WHERE tenant_id = $1 AND id = ANY($2)`,
				tenant, responses); err != nil {
				return fmt.Errorf("postgres: flag cube response: %w", err)
			}
		}
	}
	return nil
}

// playPositions is positionOf for several positions in one read: what of
// each stored position its checker plays depend on, nil (or absent) when it
// has none.
func (s *analysisStore) playPositions(ctx context.Context, tenant int64, ids []int64) (map[int64]*domain.Position, error) {
	rows, err := s.db.Query(ctx, `SELECT p.id, `+sqlshared.PlayPositionColumns+` FROM position p
		WHERE p.tenant_id = $1 AND p.id = ANY($2)`, tenant, ids)
	if err != nil {
		return nil, fmt.Errorf("postgres: read positions to replay their plays: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]*domain.Position, len(ids))
	for rows.Next() {
		var id int64
		var state []byte
		var por, d1, d2, dt *int64
		if err := rows.Scan(&id, &state, &por, &d1, &d2, &dt); err != nil {
			return nil, fmt.Errorf("postgres: read positions to replay their plays: %w", err)
		}
		out[id] = sqlshared.PlayPosition(state, por, d1, d2, dt)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: read positions to replay their plays: %w", err)
	}
	return out, nil
}

// lockTableFull names what an exhausted lock table (SQLSTATE 53200) means here.
// Each position already stored without an analysis holds one advisory lock until
// the transaction ends, and the lock table holds max_locks_per_transaction x
// (max_connections + prepared transactions) entries, 6,400 at the defaults: past
// that, the whole import rolls back and other sessions may fail with it. The
// transaction cannot be split without losing its all-or-nothing, so the limit is
// stated and documented (mode_headless) rather than hidden.
func lockTableFull(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "53200" {
		return fmt.Errorf("%w: the import analyses more already-stored positions than the PostgreSQL lock table holds (about max_locks_per_transaction x max_connections, 6400 by default): raise max_locks_per_transaction or import in smaller files", err)
	}
	return err
}
