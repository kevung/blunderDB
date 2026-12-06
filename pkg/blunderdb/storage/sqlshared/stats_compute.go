package sqlshared

// stats_compute.go — StatsStore.Compute: SQL passes, each filling one part of
// storage.StatsResult against the same WHERE clause.
//
// The order is not incidental: computeMWCPass reads the per-tournament,
// per-match, per-cube-action and top-blunder rows the passes before it
// collected, and back-fills their MWC. It must run last.

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"reflect"
	"runtime"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// statsQuery is what every pass needs and none of them changes: the tenant
// scope and the caller's filter, plus the WHERE clause and arguments derived
// from them once, in Compute.
type statsQuery struct {
	scope    string
	filter   storage.StatsFilter
	whereSQL string
	baseArgs []any
	// settings is the library's own reading of "error" and "blunder"
	// (ADR-0046), read once at the top of Compute and carried to every pass
	// so a single run cannot draw the line in two places.
	settings storage.LibrarySettings
	// join is the FROM fragment every pass reads: statsBaseJoin's shape over
	// the selection Compute materialised (see stats_selection.go).
	join string
}

// Compute runs each statistics pass in turn and returns the assembled result.
// The passes are in stats_compute.go, one per section; see the file header.
func (s *StatsStore) Compute(ctx context.Context, scope string, filter storage.StatsFilter) (*storage.StatsResult, error) {
	return s.run(ctx, scope, filter, (*StatsStore).computeFromCells, []statsPass{
		(*StatsStore).computeTotals,
		(*StatsStore).computePRInterval,
		(*StatsStore).computePRByDecisionType,
		(*StatsStore).computeSnowieGlobal,
		(*StatsStore).computePerTournament,
		(*StatsStore).computePerMatch,
		(*StatsStore).computeCubeActionBreakdown,
		(*StatsStore).computeCubeDirections,
		(*StatsStore).computeErrorHistogram,
		(*StatsStore).computeTopBlunders,
		(*StatsStore).computeRollingPR,
		(*StatsStore).computeMWCPass,
		// The breakdowns, last: each reuses the same counted
		// predicate and error column as the passes above, so none of them can
		// disagree with the global figures they slice.
		(*StatsStore).computePerPhase,
		(*StatsStore).computePerGameType,
		(*StatsStore).computePerScore,
		(*StatsStore).computePerTag,
	})
}

// PerGameType — see storage.StatsStore. It goes down Compute's road, cells
// or direct passes, and runs only the per-plan breakdown at its end.
func (s *StatsStore) PerGameType(ctx context.Context, scope string, filter storage.StatsFilter) ([]storage.GameTypeStats, error) {
	r, err := s.run(ctx, scope, filter, (*StatsStore).perGameTypeFromCells, []statsPass{(*StatsStore).computePerGameType})
	if err != nil {
		return nil, err
	}
	return r.PerGameType, nil
}

// statsPass fills one part of the result from the decisions directly.
type statsPass func(*StatsStore, context.Context, statsQuery, *storage.StatsResult) error

// run settles once how a filter is answered — from match_stats and its cells,
// or by the direct passes over the decisions — and answers it with fromCells
// or with direct, in one read transaction. Compute and the readers of one of
// its parts share it, so a part read alone cannot take another road than the
// Stats tab and come back with another figure.
func (s *StatsStore) run(ctx context.Context, scope string, filter storage.StatsFilter,
	fromCells func(*StatsStore, context.Context, statsQuery, *storage.StatsResult) error, direct []statsPass,
) (*storage.StatsResult, error) {
	filter, err := s.withPlayerAliases(ctx, scope, filter)
	if err != nil {
		return nil, fmt.Errorf("Compute aliases: %w", err)
	}
	settings, err := librarySettings(ctx, s.DB, scope)
	if err != nil {
		return nil, fmt.Errorf("stats settings: %w", err)
	}
	whereSQL, baseArgs := s.buildStatsWhereClause(scope, filter)
	q := statsQuery{scope: scope, filter: filter, whereSQL: whereSQL, baseArgs: baseArgs, settings: settings}

	result := &storage.StatsResult{PRRolling: make(map[int]float64)}

	// Every figure comes from match_stats and its cells when the filter
	// allows it (stats_from_cells.go): sums over a few rows per match instead
	// of passes over every decision. The tables are filled before the read
	// transaction opens, since that is a write. A read-only connection
	// reads them when a writer has filled them for every match. A provenance
	// filter copies its selection and runs the direct passes over it; a
	// read-only connection that can neither use the tables nor create the
	// copy reads every decision directly, to the same figures.
	readOnly := RefusesWrites(ctx, s.DB)
	useTable := false
	if fromMatchStats(filter) && !readOnly {
		if useTable, err = s.matchStatsReadable(ctx, scope); err != nil {
			return nil, err
		}
	}

	// One transaction pins one connection, which the session-local selection
	// tables need, and gives every pass the same snapshot.
	err = transactRead(ctx, s.DB, func(tx Execer) error {
		ts := &StatsStore{DB: tx}
		q.join = statsBaseJoin(s.DB)
		// A reader asks within the snapshot it then reads.
		if fromMatchStats(filter) && readOnly {
			var err error
			if useTable, err = ts.matchStatsReadable(ctx, scope); err != nil {
				return err
			}
		}
		if useTable {
			return fromCells(ts, ctx, q, result)
		}
		if !readOnly {
			join, err := ts.materializeSelection(ctx, scope, filter)
			if err != nil {
				return err
			}
			defer ts.dropSelection(ctx)
			q.join = join
			ts = &StatsStore{DB: selectionExecer{tx}}
			// Over the copy, the analysis predicates read its own columns
			// (selectionExecer.AnalysisHolds).
			q.whereSQL, q.baseArgs = ts.buildStatsWhereClause(scope, filter)
		}

		for _, pass := range direct {
			start := time.Now()
			if err := pass(ts, ctx, q, result); err != nil {
				return err
			}
			// Which pass a slow Stats panel waits on, without a profiler.
			slog.Debug("stats pass", "pass", runtime.FuncForPC(reflect.ValueOf(pass).Pointer()).Name(), "elapsed", time.Since(start))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// computeTotals counts the rows the filter selects: positions, matches, tournaments and
// decisions.
func (s *StatsStore) computeTotals(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	row := s.DB.QueryRow(ctx,
		`SELECT COUNT(DISTINCT p.id), COUNT(DISTINCT m.id), COUNT(DISTINCT m.tournament_id), COUNT(*) `+
			q.join+q.whereSQL,
		q.baseArgs...,
	)
	if err := row.Scan(
		&result.Totals.NumPositions,
		&result.Totals.NumMatches,
		&result.Totals.NumTournaments,
		&result.Totals.NumDecisions,
	); err != nil {
		return fmt.Errorf("totals query: %w", err)
	}
	return nil
}

// computePRByDecisionType fills PRChecker, PRCube and PRGlobal from one grouped pass.
func (s *StatsStore) computePRByDecisionType(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	d := s.DB
	rows, err := s.DB.Query(ctx,
		`SELECT p.decision_type, `+d.Bigint(`SUM(`+statsErrExpr+`)`)+`, COUNT(*) `+
			q.join+q.whereSQL+
			` GROUP BY p.decision_type`,
		q.baseArgs...,
	)
	if err != nil {
		return fmt.Errorf("PR by decision_type query: %w", err)
	}
	var totalErrSum int64
	var totalErrCount int
	var scanErr error
	func() {
		defer rows.Close()
		for rows.Next() {
			var dt int
			var sumErr int64
			var cnt int
			if err2 := rows.Scan(&dt, &sumErr, &cnt); err2 != nil {
				scanErr = err2
				return
			}
			totalErrSum += sumErr
			totalErrCount += cnt
			switch dt {
			case 0:
				result.PRChecker = pr(sumErr, cnt)
			case 1:
				result.PRCube = pr(sumErr, cnt)
			}
		}
	}()
	if scanErr != nil {
		return fmt.Errorf("PR by decision_type scan: %w", scanErr)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("PR by decision_type rows: %w", err)
	}
	result.PRGlobal = pr(totalErrSum, totalErrCount)
	return nil
}

// computeSnowieGlobal fills SnowieGlobal.
//
// The Snowie rate divides ONE player's errors by BOTH players' checker moves
// (gnuBG formatgs.c:415-424, anTotalMoves[0] + anTotalMoves[1]), so numerator
// and denominator cannot share a WHERE clause: the player filter must narrow
// the errors to the decisions that player took, and must NOT narrow the move
// count to that player's own seat — it only restricts the matches counted.
func (s *StatsStore) computeSnowieGlobal(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	d := s.DB
	{
		snowieFilter := q.filter
		snowieFilter.DecisionType = -1 // count all decision types
		numWhere, numArgs := s.buildBaseWhereClause(q.scope, snowieFilter)
		var snowieSumErr int64
		if err := s.DB.QueryRow(ctx,
			`SELECT `+d.Bigint(`COALESCE(SUM(`+statsErrExpr+`),0)`)+` `+q.join+numWhere,
			numArgs...,
		).Scan(&snowieSumErr); err != nil {
			return fmt.Errorf("snowie ER (global) numerator: %w", err)
		}

		denWhere, denArgs := s.buildBaseWhereClauseSeat(q.scope, snowieFilter, false)
		var snowieCheckerCnt int
		if err := s.DB.QueryRow(ctx,
			`SELECT `+d.Bigint(`COALESCE(SUM(CASE WHEN p.decision_type=0 THEN 1 ELSE 0 END),0)`)+` `+
				q.join+denWhere,
			denArgs...,
		).Scan(&snowieCheckerCnt); err != nil {
			return fmt.Errorf("snowie ER (global) denominator: %w", err)
		}

		result.SnowieGlobal = snowieER(snowieSumErr, snowieCheckerCnt)
	}
	return nil
}

// computePerTournament fills PerTournament, one row per tournament in the
// chronological order of its effective date (undated last).
//
// The GROUP BY names every tournament column the effective date and the
// order read: PostgreSQL requires it, SQLite accepts it.
func (s *StatsStore) computePerTournament(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	d := s.DB
	var scanErr error
	eff := TournamentEffectiveDate
	agg, aggArgs := tournamentMatchAgg(d, q.scope, "")
	rows, err := s.DB.Query(ctx,
		`SELECT m.tournament_id, COALESCE(t.name,''), `+eff+`, `+d.Bigint(`SUM(`+statsErrExpr+`)`)+`, COUNT(*) `+
			q.join+agg+q.whereSQL+
			` AND m.tournament_id IS NOT NULL`+
			` GROUP BY m.tournament_id, t.id, t.name, t.date, t.created_at, tma.first_day`+tournamentChronology(eff),
		append(aggArgs, q.baseArgs...)...,
	)
	if err != nil {
		return fmt.Errorf("PR per tournament query: %w", err)
	}
	func() {
		defer rows.Close()
		for rows.Next() {
			var ts storage.TournamentStats
			var sumErr int64
			var cnt int
			if err2 := rows.Scan(&ts.ID, &ts.Name, &ts.Date, &sumErr, &cnt); err2 != nil {
				scanErr = err2
				return
			}
			ts.NumDecisions = cnt
			ts.PR = pr(sumErr, cnt)
			result.PerTournament = append(result.PerTournament, ts)
		}
	}()
	if scanErr != nil {
		return fmt.Errorf("PR per tournament scan: %w", scanErr)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("PR per tournament rows: %w", err)
	}
	return nil
}

// computePerMatch fills PerMatch by grouping the decisions directly: the
// path of a provenance filter, which match_stats cannot apply.
func (s *StatsStore) computePerMatch(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	d := s.DB
	var scanErr error
	rows, err := s.DB.Query(ctx,
		`SELECT m.id, `+d.DateText("m.match_date")+`, `+d.Bigint(`SUM(`+statsErrExpr+`)`)+`, COUNT(*) `+
			q.join+q.whereSQL+
			` GROUP BY m.id, m.match_date ORDER BY m.match_date, m.id`,
		q.baseArgs...,
	)
	if err != nil {
		return fmt.Errorf("PR per match query: %w", err)
	}
	func() {
		defer rows.Close()
		for rows.Next() {
			var ms storage.MatchStats
			var sumErr int64
			var cnt int
			if err2 := rows.Scan(&ms.ID, &ms.Date, &sumErr, &cnt); err2 != nil {
				scanErr = err2
				return
			}
			ms.NumDecisions = cnt
			ms.PR = pr(sumErr, cnt)
			result.PerMatch = append(result.PerMatch, ms)
		}
	}()
	if scanErr != nil {
		return fmt.Errorf("PR per match scan: %w", scanErr)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("PR per match rows: %w", err)
	}
	return nil
}

// computeCubeActionBreakdown fills CubeActionBreakdown.
func (s *StatsStore) computeCubeActionBreakdown(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	d := s.DB
	cubeWhere := q.whereSQL + " AND p.decision_type = 1"
	rows, err := s.DB.Query(ctx,
		`SELECT `+ActionLabelOrEmptyFor(s.DB, "a.best_cube_action")+`, `+d.Bigint(`SUM(`+statsErrExpr+`)`)+`, COUNT(*),`+
			` `+d.Bigint(`SUM(CASE WHEN `+statsErrExpr+` >= ? THEN 1 ELSE 0 END)`)+` `+
			q.join+cubeWhere+
			// The label (column 1) is grouped as well as the code: its
			// registered-label lookup reads the row's tenant.
			` GROUP BY a.best_cube_action, 1`,
		append([]any{q.settings.BlunderThresholdMP}, q.baseArgs...)...,
	)
	if err != nil {
		return fmt.Errorf("cube action breakdown query: %w", err)
	}
	var scanErr error
	func() {
		defer rows.Close()
		for rows.Next() {
			var cs storage.CubeActionStats
			var sumErr int64
			if err2 := rows.Scan(&cs.Action, &sumErr, &cs.NumDecisions, &cs.BlunderCount); err2 != nil {
				scanErr = err2
				return
			}
			cs.PR = pr(sumErr, cs.NumDecisions)
			result.CubeActionBreakdown = append(result.CubeActionBreakdown, cs)
		}
	}()
	if scanErr != nil {
		return fmt.Errorf("cube action breakdown scan: %w", scanErr)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("cube action breakdown rows: %w", err)
	}
	return nil
}

// computeCubeDirections fills CubeDirections: the same scope as the breakdown above, crossed with
// the action actually played. The labels are interpreted in Go
// (storage.TallyCubeDirections), never in SQL: their spellings vary by
// importer and the recognition is stated in exactly one place.
func (s *StatsStore) computeCubeDirections(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	d := s.DB
	{
		cubeWhere := q.whereSQL + " AND p.decision_type = 1"
		rows, err := s.DB.Query(ctx,
			`SELECT `+ActionLabelOrEmptyFor(s.DB, "a.best_cube_action")+`, `+ActionLabelOrEmptyFor(s.DB, "mv.cube_action")+`, COUNT(*),`+
				` `+d.Bigint(`COALESCE(SUM(`+statsErrExpr+`),0)`)+` `+
				q.join+cubeWhere+
				` GROUP BY a.best_cube_action, mv.cube_action, 1, 2`,
			q.baseArgs...,
		)
		if err != nil {
			return fmt.Errorf("cube direction query: %w", err)
		}
		var cells []storage.CubeDirectionRow
		var scanErr error
		func() {
			defer rows.Close()
			for rows.Next() {
				var c storage.CubeDirectionRow
				if err2 := rows.Scan(&c.Best, &c.Played, &c.Count, &c.ErrorMP); err2 != nil {
					scanErr = err2
					return
				}
				cells = append(cells, c)
			}
		}()
		if scanErr != nil {
			return fmt.Errorf("cube direction scan: %w", scanErr)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("cube direction rows: %w", err)
		}
		result.CubeDirections = storage.TallyCubeDirections(cells)
	}
	return nil
}

// computeErrorHistogram fills ErrorHistogram.
func (s *StatsStore) computeErrorHistogram(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	var scanErr error
	histogramSQL := `SELECT
		CASE
			WHEN (` + statsErrExpr + `) < 5   THEN 0
			WHEN (` + statsErrExpr + `) < 10  THEN 5
			WHEN (` + statsErrExpr + `) < 25  THEN 10
			WHEN (` + statsErrExpr + `) < 50  THEN 25
			WHEN (` + statsErrExpr + `) < 100 THEN 50
			ELSE 100
		END as bucket,
		COUNT(*) ` +
		q.join + q.whereSQL +
		` GROUP BY bucket ORDER BY bucket`

	rows, err := s.DB.Query(ctx, histogramSQL, q.baseArgs...)
	if err != nil {
		return fmt.Errorf("error histogram query: %w", err)
	}
	bucketMaxMap := map[int]int{0: 5, 5: 10, 10: 25, 25: 50, 50: 100, 100: -1}
	func() {
		defer rows.Close()
		for rows.Next() {
			var bucketMin, cnt int
			if err2 := rows.Scan(&bucketMin, &cnt); err2 != nil {
				scanErr = err2
				return
			}
			result.ErrorHistogram = append(result.ErrorHistogram, storage.ErrorBucket{
				MinMP: bucketMin,
				MaxMP: bucketMaxMap[bucketMin],
				Count: cnt,
			})
		}
	}()
	if scanErr != nil {
		return fmt.Errorf("error histogram scan: %w", scanErr)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("error histogram rows: %w", err)
	}
	return nil
}

// computeTopBlunders fills TopBlunders.
func (s *StatsStore) computeTopBlunders(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	d := s.DB
	var scanErr error
	rows, err := s.DB.Query(ctx,
		`SELECT p.id, m.id, COALESCE(m.tournament_id, 0), (`+statsErrExpr+`) as emg,`+
			` p.decision_type,`+
			` `+d.DateText("m.match_date")+` as match_date,`+
			` COALESCE(m.player1_name, '') || ' vs ' || COALESCE(m.player2_name, '') as player_names,`+
			` COALESCE(mv.checker_move, '') `+
			q.join+q.whereSQL+
			` ORDER BY emg DESC LIMIT 10`,
		q.baseArgs...,
	)
	if err != nil {
		return fmt.Errorf("top blunders query: %w", err)
	}
	func() {
		defer rows.Close()
		for rows.Next() {
			var be storage.BlunderEntry
			if err2 := rows.Scan(&be.PositionID, &be.MatchID, &be.TournamentID, &be.ErrorMP,
				&be.DecisionType, &be.MatchDate, &be.PlayerNames, &be.PlayedMove); err2 != nil {
				scanErr = err2
				return
			}
			result.TopBlunders = append(result.TopBlunders, be)
		}
	}()
	if scanErr != nil {
		return fmt.Errorf("top blunders scan: %w", scanErr)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("top blunders rows: %w", err)
	}
	return nil
}

// computeRollingPR fills PRRolling.
func (s *StatsStore) computeRollingPR(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	var scanErr error
	rollingNs := []int{5, 10, 50, 100, 250, 500, 1000}
	maxN := rollingNs[len(rollingNs)-1]

	recentRows, err := s.DB.Query(ctx,
		`SELECT (`+statsErrExpr+`) as err `+
			q.join+q.whereSQL+
			` ORDER BY m.match_date DESC, g.game_number DESC, mv.move_number DESC, mv.id DESC LIMIT ?`,
		append(q.baseArgs, maxN)...,
	)
	if err != nil {
		return fmt.Errorf("rolling PR query: %w", err)
	}
	var recentErrors []int64
	func() {
		defer recentRows.Close()
		for recentRows.Next() {
			var e int64
			if err2 := recentRows.Scan(&e); err2 != nil {
				scanErr = err2
				return
			}
			recentErrors = append(recentErrors, e)
		}
	}()
	if scanErr != nil {
		return fmt.Errorf("rolling PR scan: %w", scanErr)
	}
	if err := recentRows.Err(); err != nil {
		return fmt.Errorf("rolling PR rows: %w", err)
	}

	var cumSum int64
	for i, e := range recentErrors {
		cumSum += e
		n := i + 1
		for _, threshold := range rollingNs {
			if n == threshold {
				result.PRRolling[threshold] = pr(cumSum, n)
			}
		}
	}
	return nil
}

// computeMWCPass fills every MWC field, and back-fills the MWC of the per-tournament,
// per-match, per-cube-action and top-blunder rows the passes above collected.
//
// It streams per-row data in most-recent-first order and aggregates the MWC
// losses in Go: one supplementary SQL pass, O(n_decisions). It must therefore
// run last.
func (s *StatsStore) computeMWCPass(ctx context.Context, q statsQuery, result *storage.StatsResult) error {
	// Stream per-row data in most-recent-first order and aggregate MWC losses in
	// Go. One supplementary SQL pass; O(n_decisions).
	{
		mwcPassSQL := `SELECT ` + statsErrExpr + ` as err,` +
			` COALESCE(p.score_1, 0), COALESCE(p.score_2, 0), mv.player,` +
			` ` + cubeMultiplierExpr + `, COALESCE(p.match_length, m.match_length, 0),` +
			` COALESCE(m.tournament_id, 0), m.id,` +
			` ` + ActionLabelOrEmptyFor(s.DB, "a.best_cube_action") + `, p.decision_type, p.id,` +
			` ` + seatExpr + `, COALESCE(m.match_length, 0) ` +
			q.join + q.whereSQL +
			` ORDER BY m.match_date DESC, g.game_number DESC, mv.move_number DESC, mv.id DESC`

		mwcRows, mwcErr := s.DB.Query(ctx, mwcPassSQL, q.baseArgs...)
		if mwcErr != nil {
			return fmt.Errorf("MWC pass query: %w", mwcErr)
		}

		mwcByTournament := make(map[int64]float64)
		mwcByMatch := make(map[int64]float64)
		units := eloUnits{}
		mwcByCubeAction := make(map[string]float64)
		// Only the top blunders' losses are read back: keeping every
		// decision's would hold the whole selection in memory.
		blunderMWC := make(map[int64]float64, len(result.TopBlunders))
		for _, be := range result.TopBlunders {
			blunderMWC[be.PositionID] = math.NaN()
		}

		var mwcGlobal, mwcChecker, mwcCube float64
		var mwcAvailable bool
		var rowIdx int
		var mwcRollingCum float64
		mwcRollingThresholds := []int{5, 10, 50, 100, 250, 500, 1000}
		mwcRollingMap := make(map[int]float64)

		var scanErr error
		func() {
			defer mwcRows.Close()
			for mwcRows.Next() {
				var errMP int64
				var awayScore0, awayScore1, rawPlayer, cubeValue, matchLength int
				var tournamentID, matchID int64
				var cubeAction string
				var dt int
				var posID int64
				var seat, matchN int
				if err2 := mwcRows.Scan(&errMP, &awayScore0, &awayScore1, &rawPlayer, &cubeValue, &matchLength,
					&tournamentID, &matchID, &cubeAction, &dt, &posID, &seat, &matchN); err2 != nil {
					scanErr = err2
					return
				}

				rowIdx++

				mwcLoss := decisionMWCLoss(errMP, awayScore0, awayScore1, cubeValue, matchLength)

				if !math.IsNaN(mwcLoss) {
					mwcAvailable = true
					mwcGlobal += mwcLoss
					if dt == 0 {
						mwcChecker += mwcLoss
					} else {
						mwcCube += mwcLoss
					}
					if tournamentID != 0 {
						mwcByTournament[tournamentID] += mwcLoss
					}
					mwcByMatch[matchID] += mwcLoss
					units.add(matchID, tournamentID, seat, matchN, dt, mwcLoss)
					if dt == 1 {
						mwcByCubeAction[cubeAction] += mwcLoss
					}
					if _, top := blunderMWC[posID]; top {
						blunderMWC[posID] = mwcLoss
					}
					mwcRollingCum += mwcLoss
				}

				for _, threshold := range mwcRollingThresholds {
					if rowIdx == threshold {
						mwcRollingMap[threshold] = mwcRollingCum
					}
				}
			}
		}()
		if scanErr != nil {
			return fmt.Errorf("MWC pass scan: %w", scanErr)
		}
		if err := mwcRows.Err(); err != nil {
			return fmt.Errorf("MWC pass rows: %w", err)
		}

		result.MWCGlobal = mwcGlobal
		result.MWCChecker = mwcChecker
		result.MWCCube = mwcCube
		result.MWCAvailable = mwcAvailable
		result.MWCRolling = mwcRollingMap
		units.fill(result)

		for i, ts := range result.PerTournament {
			result.PerTournament[i].MWC = mwcByTournament[ts.ID]
		}
		for i, ms := range result.PerMatch {
			result.PerMatch[i].MWC = mwcByMatch[ms.ID]
		}
		for i, cs := range result.CubeActionBreakdown {
			result.CubeActionBreakdown[i].MWC = mwcByCubeAction[cs.Action]
		}
		for i, be := range result.TopBlunders {
			if loss := blunderMWC[be.PositionID]; !math.IsNaN(loss) {
				result.TopBlunders[i].MWCLoss = loss
			}
		}
	}
	return nil
}
