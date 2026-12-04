package sqlshared

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// StatsStore implements storage.StatsStore, written once for both backends
// with the dialect differences woven in:
//   - tenant scoping: every query is confined to the scope's tenant through
//     Dialect.TenantFilter on the position root (joins are by global primary
//     key, so scoping the root confines the whole join graph) — a no-op
//     predicate on SQLite, whose schema has no tenant column;
//   - types: is_forced / is_close_cube are INTEGER 0/1 on SQLite and BOOLEAN
//     on PostgreSQL (Dialect.Bool), match_date is TEXT vs TIMESTAMPTZ
//     (Dialect.TimestampArg / DateText);
//   - SUM() over BIGINT yields NUMERIC in PostgreSQL, so the running totals
//     go through Dialect.Bigint before scanning into int64.
//
// DateRange is not implemented here: its predicate on match_date (a text
// sentinel on SQLite, a plain IS NOT NULL on PostgreSQL) has no shared form,
// so each backend keeps its own on top of this store.
type StatsStore struct{ DB Execer }

// statsErrExpr is the error of a decision as played in its match: the move's
// own column (played_decisions.go), never the position's, which scores one
// play for every match that reached the position.
const statsErrExpr = "mv.decision_error_mp"

// positionErrExpr is the error the position's analysis columns score, for the
// searches over positions that join no move; they settle a position played
// several ways in Go (position.multi_played).
const positionErrExpr = "CASE WHEN p.decision_type = 1 THEN a.cube_error ELSE a.best_move_equity_error END"

// The Error and Blunder thresholds are the library's settings
// (storage.LibrarySettings, ADR-0046, defaults 50 and 100), read once per
// entry point and carried down. Comparisons are inclusive: a cost of exactly
// the threshold is on the wrong side of the line.

// countedExpr renders the SQL predicate selecting the decisions that count
// toward PR and decision tallies, as XG counts them:
//   - Checker: unforced plays (a.is_forced is false, engine.IsForcedChecker)
//     whose cost is known — a played move none of the candidates names has a
//     NULL error and is left out, as XG leaves out a play it never analysed.
//   - Cube: every double offered, take and pass (the move's own cube action,
//     not the analysis's: a deduplicated position may have been doubled in
//     one match and not in another, see activeCubeActionCodes), and a
//     no-double flagged close (mv.is_close_cube, engine.ComputeIsCloseCube
//     against the move's action).
//
// A function of the dialect because the two flags are INTEGER 0/1 on SQLite,
// BOOLEAN on PostgreSQL, and SQLite reads is_forced apart (Dialect.AnalysisHolds).
func countedExpr(d Dialect) string {
	return "((p.decision_type = 0 AND " + d.AnalysisHolds("a", "p", func(a string) string { return d.Bool(a+".is_forced", false) }) + " AND mv.decision_error_mp IS NOT NULL) OR (p.decision_type = 1 AND (mv.cube_action IN (" + activeCubeActionCodes + ") OR mv.is_close_cube = 1)))"
}

// activeCubeActionCodes lists the codes of the fixed labels that name a
// double, a take or a pass (engine.CanonicalCubeAction) — a beaver accepts the
// cube, so it counts as a take. The test is on meaning, not on the spellings of
// a no-double: a label that is none of these, a degenerate one an importer
// writes for a code it cannot map ("Unknown(D=…,T=…)") among them, would
// otherwise pass for a real cube action and enter the PR denominator. A
// registered label (outside the fixed list) carries no meaning SQL can read
// and is left out the same way: the only labels an importer writes outside
// the fixed list are these degenerate ones.
var activeCubeActionCodes = func() string {
	var codes []string
	for code, label := range domain.ActionLabels() {
		if isActiveCubeLabel(label) {
			codes = append(codes, strconv.Itoa(code))
		}
	}
	return strings.Join(codes, ", ")
}()

func isActiveCubeLabel(label string) bool {
	switch engine.CanonicalCubeAction(label) {
	case engine.CubeDouble, engine.CubeTake, engine.CubePass:
		return true
	}
	return strings.Contains(strings.ToLower(label), "beaver")
}

// UnscoredPlaySQL is true for a checker move whose position's analysis cannot
// score the play made there: a NULL error, the played move naming no
// candidate (engine.AnalysisColumns.BestMoveUnscored). Such a play is left out
// of every count, as an unanalysed one is left out of the analysed counts;
// pos and mv are the position's and the move's aliases.
func UnscoredPlaySQL(d Dialect, pos, mv string) string {
	return "(" + mv + ".decision_error_mp IS NULL AND EXISTS (SELECT 1 FROM analysis ua WHERE ua.position_id = " + pos + ".id" +
		andSameTenant(d, "ua", pos) + "))"
}

// cubeMultiplierExpr is the cube value (1, 2, 4, …) a decision's equity is
// normalised to, the one its MWC loss is converted at. A take or a pass is
// stored on the position after the double (the cube already turned, held by
// no one), but its equities, like the doubler's, are counted in units of the
// cube before the double: XG converts both sides of a double at that value,
// and a response converted at the doubled cube costs twice the MWC it should.
// A take an .xg file without its raw cube segment left on the doubler's own
// row stands at the cube before the double already, an owned one: only the
// turned cube held by no one steps down.
// The CAST keeps the shift an integer operation on PostgreSQL, where
// cube_value is BIGINT and `1 << bigint` is not defined; SQLite accepts it as
// written.
var cubeMultiplierExpr = "(1 << CAST(CASE WHEN " + ActionCodeOrEmptySQL("mv.cube_action") + " IN (" +
	fmt.Sprint(fixedActionCode("Take")) + ", " + fmt.Sprint(fixedActionCode("Pass")) +
	") AND COALESCE(p.cube_value, 0) > 0 AND p.cube_owner = -1 THEN p.cube_value - 1 ELSE COALESCE(p.cube_value, 0) END AS INTEGER))"

// statsBaseJoin is the FROM + JOIN fragment shared by all stats queries.
// Each edge also names the tenant (Dialect.SameTenant): the keys of position,
// move and analysis lead with tenant_id, and without it a PostgreSQL library
// read outside row-level security walks every tenant's index entries per row.
func statsBaseJoin(d Dialect) string {
	return `FROM position p
JOIN analysis a ON a.position_id = p.id` + andSameTenant(d, "a", "p") + `
JOIN move mv ON mv.position_id = p.id` + andSameTenant(d, "mv", "p") + `
JOIN game g ON g.id = mv.game_id` + andSameTenant(d, "g", "mv") + `
JOIN match m ON m.id = g.match_id` + andSameTenant(d, "m", "g") + `
LEFT JOIN tournament t ON t.id = m.tournament_id` + andSameTenant(d, "t", "m")
}

// matchScopedJoin is statsBaseJoin written from the games of named matches
// outward, for withJoinOrderPlan.
func matchScopedJoin(d Dialect) string {
	return `FROM game g
JOIN move mv ON mv.game_id = g.id` + andSameTenant(d, "mv", "g") + `
JOIN position p ON p.id = mv.position_id` + andSameTenant(d, "p", "mv") + `
JOIN analysis a ON a.position_id = p.id` + andSameTenant(d, "a", "p") + `
JOIN match m ON m.id = g.match_id` + andSameTenant(d, "m", "g") + `
LEFT JOIN tournament t ON t.id = m.tournament_id` + andSameTenant(d, "t", "m")
}

// andSameTenant is Dialect.SameTenant as a conjunct to append to a join
// condition, or nothing on a dialect without tenants.
func andSameTenant(d Dialect, left, right string) string {
	if p := d.SameTenant(left, right); p != "" {
		return " AND " + p
	}
	return ""
}

// joinOrderPinner is implemented by an Execer whose planner can be told to
// follow the join order as written and reach each next table through its index.
type joinOrderPinner interface {
	PinJoinOrder(ctx context.Context) (unpin func() error, err error)
}

// withJoinOrderPlan runs fn, whose queries start from matches they name, under
// that plan. Its cost then follows the matches named, whatever the statistics:
// left to itself, a planner that believes a growing library holds few rows may
// start from all of a tenant's positions (seen at 1.4 s where 2 ms are enough),
// and the choice changes from one autovacuum to the next.
func withJoinOrderPlan(ctx context.Context, db Execer, fn func() error) error {
	p, ok := db.(joinOrderPinner)
	if !ok {
		return fn()
	}
	unpin, err := p.PinJoinOrder(ctx)
	if err != nil {
		return err
	}
	if err := fn(); err != nil {
		// The enclosing transaction is lost, and the settings with it.
		return err
	}
	return unpin()
}

// pr computes the Performance Rating from a sum of errors (millipoints stored
// units) and the number of decisions. Formula: 500 × sumErrMP / 1000 / nDecisions.
func pr(sumErrMP int64, nDecisions int) float64 {
	if nDecisions == 0 {
		return 0
	}
	return 500 * float64(sumErrMP) / 1000 / float64(nDecisions)
}

// snowieER computes the Snowie Error Rate from a sum of errors (millipoints
// stored units) and the total checker move count for both players combined.
func snowieER(sumErrMP int64, nMovesBoth int) float64 {
	if nMovesBoth == 0 {
		return 0
	}
	return 500 * float64(sumErrMP) / 1000 / float64(nMovesBoth)
}

// playerFilterClause renders the player filter two ways. With seatAware, a row
// is kept only when one of the named players IS the one who took the decision —
// what every per-player figure needs. Without it, a row is kept as soon as one
// of them played in the match, whichever side moved: the Snowie denominator
// counts both players' moves (see Compute).
//
// The seat-aware form repeats the match-level form before its own: that term
// reads the match alone, so the planner starts from the player's matches.
// Without it, SQLite may walk every game of the library and test the player
// last (seen at 38 s where 1 s is enough, once an error threshold is added).
func playerFilterClause(names []string, seatAware bool) (clause string, args []any) {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(names)), ",")
	clause = "(m.player1_name IN (" + ph + ") OR m.player2_name IN (" + ph + "))"
	binds := 2
	if seatAware {
		clause = "(" + clause + " AND ((m.player1_name IN (" + ph + ") AND mv.player = 1) OR (m.player2_name IN (" + ph + ") AND mv.player = -1)))"
		binds = 4
	}
	for range binds {
		for _, n := range names {
			args = append(args, n)
		}
	}
	return clause, args
}

// buildBaseWhereClause constructs the base WHERE clause for the given filter,
// scoped to the tenant, without the countedExpr predicate. The tenant
// predicate is the first clause and its arguments the first args, so the '?'
// placeholders line up once rebound.
func (s *StatsStore) buildBaseWhereClause(scope string, filter storage.StatsFilter) (whereSQL string, args []any) {
	return s.buildBaseWhereClauseSeat(scope, filter, true)
}

// buildBaseWhereClauseSeat is buildBaseWhereClause with control over how the
// player filter is rendered (see playerFilterClause).
func (s *StatsStore) buildBaseWhereClauseSeat(scope string, filter storage.StatsFilter, seatAware bool) (whereSQL string, args []any) {
	tenant, args := s.DB.TenantFilter("p", scope)
	clauses := []string{tenant}

	if names := storage.PlayerNameSet(filter); len(names) > 0 {
		clause, pArgs := playerFilterClause(names, seatAware)
		clauses = append(clauses, clause)
		args = append(args, pArgs...)
	}

	if len(filter.TournamentIDs) > 0 {
		placeholders := strings.Repeat("?,", len(filter.TournamentIDs))
		placeholders = placeholders[:len(placeholders)-1]
		clauses = append(clauses, "m.tournament_id IN ("+placeholders+")")
		for _, id := range filter.TournamentIDs {
			args = append(args, id)
		}
	}

	clauses, args = appendDateClauses(s.DB, clauses, args, filter)

	if c, a := opponentClause(filter); c != "" {
		clauses, args = append(clauses, c), append(args, a...)
	}

	if filter.DecisionType >= 0 {
		clauses = append(clauses, "p.decision_type = ?")
		args = append(args, filter.DecisionType)
	}

	if len(filter.MatchLength) > 0 {
		placeholders := strings.Repeat("?,", len(filter.MatchLength))
		placeholders = placeholders[:len(placeholders)-1]
		clauses = append(clauses, "m.match_length IN ("+placeholders+")")
		for _, ml := range filter.MatchLength {
			args = append(args, ml)
		}
	}

	if filter.AnalysisEngine != "" {
		clauses = append(clauses, "a.analysis_engine = ?")
		args = append(args, filter.AnalysisEngine)
	}
	if filter.MinAnalysisDepth > 0 {
		clauses = append(clauses, "COALESCE(a.analysis_depth, 0) >= ?")
		args = append(args, filter.MinAnalysisDepth)
	}

	metClause, metArgs := metComparableDecision(s.DB, scope)
	clauses = append(clauses, metClause)
	args = append(args, metArgs...)

	// "Analysed" reads the analysis's rowid, not its position_id: on SQLite
	// the latter makes the planner fetch the analysis row of every decision
	// (about 30 s for one player's 100 000 decisions of a
	// 10-million-decision library, against 2 s through the index).
	clauses = append(clauses, "a.id IS NOT NULL")
	clauses = append(clauses, "("+statsErrExpr+") IS NOT NULL")

	whereSQL = " WHERE " + strings.Join(clauses, " AND ")
	return whereSQL, args
}

// appendDateClauses adds the filter's match_date bounds. The bound strings are
// compared as text on SQLite and cast to timestamptz on PostgreSQL
// (Dialect.TimestampArg). A day DateTo is half-open on the next day, so a
// match timed on the last day still counts (ADR-0071).
func appendDateClauses(d Dialect, clauses []string, args []any, filter storage.StatsFilter) ([]string, []any) {
	ts := d.TimestampArg()
	if filter.DateFrom != "" {
		clauses = append(clauses, "m.match_date >= "+ts)
		args = append(args, filter.DateFrom)
	}
	if filter.DateTo != "" {
		if day, err := time.Parse(time.DateOnly, filter.DateTo); err == nil {
			clauses = append(clauses, "m.match_date < "+ts)
			args = append(args, day.AddDate(0, 0, 1).Format(time.DateOnly))
		} else {
			clauses = append(clauses, "m.match_date <= "+ts)
			args = append(args, filter.DateTo)
		}
	}
	return clauses, args
}

// buildStatsWhereClause wraps buildBaseWhereClause and appends the
// countedExpr predicate (XG/gnuBG semantics).
func (s *StatsStore) buildStatsWhereClause(scope string, filter storage.StatsFilter) (whereSQL string, args []any) {
	whereSQL, args = s.buildBaseWhereClause(scope, filter)
	whereSQL += " AND " + countedExpr(s.DB)
	return whereSQL, args
}

// buildSelectionWhereClause produces the extra WHERE fragment and optional
// ORDER BY / LIMIT fragment for a given SelectionSpec.
func buildSelectionWhereClause(d Dialect, sel storage.SelectionSpec) (whereAdd string, orderLimit string, args []any) {
	switch sel.Kind {
	case "checker":
		whereAdd = " AND p.decision_type = 0"
		if sel.OnlyWithError {
			whereAdd += " AND (" + statsErrExpr + ") > 0"
		}
	case "cube":
		whereAdd = " AND p.decision_type = 1"
		if sel.OnlyWithError {
			whereAdd += " AND (" + statsErrExpr + ") > 0"
		}
	case "cube_action":
		whereAdd = " AND p.decision_type = 1 AND " + ActionLabelFor(d, "a.best_cube_action") + " = ?"
		args = append(args, sel.CubeAction)
		if sel.OnlyWithError {
			whereAdd += " AND (" + statsErrExpr + ") > 0"
		}
	case "error_bucket":
		whereAdd = " AND (" + statsErrExpr + ") >= ?"
		args = append(args, sel.BucketMinMP)
		if sel.BucketMaxMP != -1 {
			whereAdd += " AND (" + statsErrExpr + ") < ?"
			args = append(args, sel.BucketMaxMP)
		}
	case "tournament":
		whereAdd = " AND m.tournament_id = ?"
		args = append(args, sel.TournamentID)
	case "match":
		whereAdd = " AND m.id = ?"
		args = append(args, sel.MatchID)
	case "last_n":
		orderLimit = "ORDER BY m.match_date DESC, g.game_number DESC, mv.move_number DESC, mv.id DESC LIMIT ?"
		args = append(args, sel.LastN)
	case "position":
		whereAdd = " AND p.id = ?"
		args = append(args, sel.PositionID)
	case "top_blunders":
		limit := 10
		if sel.LastN > 0 {
			limit = sel.LastN
		}
		orderLimit = "ORDER BY (" + statsErrExpr + ") DESC LIMIT ?"
		args = append(args, limit)
		// "all" → no extra clauses
	}
	return whereAdd, orderLimit, args
}

// scanCubeDirectionIDs keeps the ids whose (ruling, action) pair falls in cell.
// An empty cell name keeps nothing: a drill-down that names no cell is a caller
// bug, and returning "everything" would look like a working feature.
func scanCubeDirectionIDs(rows Rows, cell string) ([]int64, error) {
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		var best, played string
		if err := rows.Scan(&id, &best, &played); err != nil {
			return nil, fmt.Errorf("scan cube direction row: %w", err)
		}
		if cell != "" && storage.ClassifyCubeDirection(best, played) == cell {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

func scanPositionIDs(rows Rows) ([]int64, error) {
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan position id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// PositionIDsBySelection resolves a user selection made in the Stats panel into
// a deduplicated list of position IDs, scoped to the tenant. The StatsFilter is
// always applied so the IDs correspond exactly to what is displayed in the
// panel.
func (s *StatsStore) PositionIDsBySelection(ctx context.Context, scope string, filter storage.StatsFilter, sel storage.SelectionSpec) ([]int64, error) {
	filter, err := s.withPlayerAliases(ctx, scope, filter)
	if err != nil {
		return nil, fmt.Errorf("PositionIDsBySelection aliases: %w", err)
	}
	switch sel.Kind {
	case "breakdown":
		return s.breakdownSelectionIDs(ctx, scope, filter, sel)
	case "bias":
		cube, checker, err := s.biasRows(ctx, scope, filter)
		if err != nil {
			return nil, err
		}
		return storage.BiasPositionIDs(cube, checker, sel.Bias, sel.BiasScore, sel.BiasSide), nil
	case "family_window":
		positions, err := s.studyEffectPositions(ctx, scope, filter)
		if err != nil {
			return nil, err
		}
		return storage.StudyEffectWindowIDs(positions, sel.GameType, sel.FamilyKind, sel.StudiedOn, sel.Window), nil
	case "time_band":
		return s.timeBandIDs(ctx, scope, sel.Player, sel.TimeBucket, sel.MatchIDs)
	}
	// The blunder threshold is the library's, read where the Players table
	// reads it, so the drill-down lists what its Blunders column counts.
	if sel.Kind == "blunders" {
		settings, err := librarySettings(ctx, s.DB, scope)
		if err != nil {
			return nil, fmt.Errorf("PositionIDsBySelection (blunders): %w", err)
		}
		sel = storage.SelectionSpec{Kind: "error_bucket", BucketMinMP: settings.BlunderThresholdMP, BucketMaxMP: -1}
	}
	whereSQL, baseArgs := s.buildStatsWhereClause(scope, filter)

	// A cube-direction cell is decided by reading two free-form labels, stated
	// once in Go (storage.ClassifyCubeDirection), so it is filtered here.
	if sel.Kind == "cube_direction" {
		rows, err := s.DB.Query(ctx,
			"SELECT DISTINCT p.id, "+ActionLabelOrEmptyFor(s.DB, "a.best_cube_action")+", "+ActionLabelOrEmptyFor(s.DB, "mv.cube_action")+" "+
				statsBaseJoin(s.DB)+whereSQL+" AND p.decision_type = 1", baseArgs...)
		if err != nil {
			return nil, fmt.Errorf("PositionIDsBySelection (cube_direction): %w", err)
		}
		return scanCubeDirectionIDs(rows, sel.CubeCell)
	}

	whereAdd, orderLimit, selArgs := buildSelectionWhereClause(s.DB, sel)

	query := "SELECT DISTINCT p.id " + statsBaseJoin(s.DB) + whereSQL + whereAdd
	if orderLimit != "" {
		query += " " + orderLimit
	}

	allArgs := append(append([]any{}, baseArgs...), selArgs...)
	rows, err := s.DB.Query(ctx, query, allArgs...)
	if err != nil {
		return nil, fmt.Errorf("PositionIDsBySelection (%s): %w", sel.Kind, err)
	}
	return scanPositionIDs(rows)
}

// TournamentIDs — see storage.StatsStore.
func (s *StatsStore) TournamentIDs(ctx context.Context, scope string, filter storage.StatsFilter) ([]int64, error) {
	return s.countedIDs(ctx, scope, filter, "m.tournament_id",
		" AND m.tournament_id IS NOT NULL GROUP BY m.tournament_id ORDER BY m.tournament_id")
}

// countedIDs lists col over the decisions Compute's totals count, read where
// Compute reads them: the phase cells when match_stats serves the filter, as
// totalsFromCells does, else the decisions themselves, as computeTotals does.
// Both keep a decision by the table of its own analysis, never by its match's.
func (s *StatsStore) countedIDs(ctx context.Context, scope string, filter storage.StatsFilter, col, tail string) ([]int64, error) {
	filter, err := s.withPlayerAliases(ctx, scope, filter)
	if err != nil {
		return nil, fmt.Errorf("counted ids aliases: %w", err)
	}
	useCells := false
	if fromMatchStats(filter) {
		if useCells, err = s.matchStatsReadable(ctx, scope); err != nil {
			return nil, err
		}
	}
	var query string
	var args []any
	if useCells {
		where, whereArgs := s.cellsWhere(scope, filter)
		query = "SELECT " + col + cellsJoin + cellKind(where, cellPhase) + tail
		args = whereArgs
	} else {
		where, whereArgs := s.buildStatsWhereClause(scope, filter)
		query = "SELECT " + col + " " + statsBaseJoin(s.DB) + where + tail
		args = whereArgs
	}
	rows, err := s.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("counted ids (%s): %w", col, err)
	}
	ids, err := scanPositionIDs(rows)
	if ids == nil && err == nil {
		ids = []int64{}
	}
	return ids, err
}

// PositionIDsByTournament returns all position IDs belonging to the given
// tournament for the tenant, regardless of any stats filter.
func (s *StatsStore) PositionIDsByTournament(ctx context.Context, scope string, tournamentID int64) ([]int64, error) {
	tenant, args := s.DB.TenantFilter("p", scope)
	query := "SELECT DISTINCT p.id " + statsBaseJoin(s.DB) +
		" WHERE " + tenant + " AND m.tournament_id = ? AND a.id IS NOT NULL AND (" + statsErrExpr + ") IS NOT NULL"
	rows, err := s.DB.Query(ctx, query, append(args, tournamentID)...)
	if err != nil {
		return nil, fmt.Errorf("PositionIDsByTournament: %w", err)
	}
	return scanPositionIDs(rows)
}

// PositionIDsByMatch returns all position IDs belonging to the given match for
// the tenant, regardless of any stats filter.
func (s *StatsStore) PositionIDsByMatch(ctx context.Context, scope string, matchID int64) ([]int64, error) {
	tenant, args := s.DB.TenantFilter("p", scope)
	query := "SELECT DISTINCT p.id " + statsBaseJoin(s.DB) +
		" WHERE " + tenant + " AND m.id = ? AND a.id IS NOT NULL AND (" + statsErrExpr + ") IS NOT NULL"
	rows, err := s.DB.Query(ctx, query, append(args, matchID)...)
	if err != nil {
		return nil, fmt.Errorf("PositionIDsByMatch: %w", err)
	}
	return scanPositionIDs(rows)
}

// AnalysisEngines returns the distinct, non-empty analysis_engine labels of
// the tenant's positions, sorted.
func (s *StatsStore) AnalysisEngines(ctx context.Context, scope string) ([]string, error) {
	tenant, targs := s.DB.TenantFilter("p", scope)
	rows, err := s.DB.Query(ctx, `
		SELECT DISTINCT a.analysis_engine
		FROM analysis a JOIN position p ON p.id = a.position_id`+andSameTenant(s.DB, "p", "a")+`
		WHERE `+tenant+` AND a.analysis_engine IS NOT NULL AND a.analysis_engine != ''
		ORDER BY a.analysis_engine`, targs...)
	if err != nil {
		return nil, fmt.Errorf("AnalysisEngines: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, fmt.Errorf("AnalysisEngines scan: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("AnalysisEngines rows: %w", err)
	}
	return out, nil
}

// PlayerNames returns all player names found in the tenant's matches, ranked
// by the total number of matches (player1 + player2 appearances) descending;
// ties break alphabetically.
func (s *StatsStore) PlayerNames(ctx context.Context, scope string) ([]storage.PlayerFrequency, error) {
	tenant, targs := s.DB.TenantFilter("", scope)
	rows, err := s.DB.Query(ctx, `
		SELECT name, COUNT(*) AS cnt
		FROM (
			SELECT player1_name AS name FROM match WHERE `+tenant+` AND player1_name != ''
			UNION ALL
			SELECT player2_name AS name FROM match WHERE `+tenant+` AND player2_name != ''
		) AS names
		GROUP BY name
		ORDER BY cnt DESC, name ASC
	`, append(append([]any{}, targs...), targs...)...)
	if err != nil {
		return nil, fmt.Errorf("PlayerNames: %w", err)
	}
	defer rows.Close()

	var raw []storage.PlayerFrequency
	for rows.Next() {
		var pf storage.PlayerFrequency
		if err := rows.Scan(&pf.Name, &pf.Count); err != nil {
			return nil, fmt.Errorf("PlayerNames scan: %w", err)
		}
		raw = append(raw, pf)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("PlayerNames rows: %w", err)
	}
	rows.Close()
	aliases, err := aliasMap(ctx, s.DB, scope, storage.AliasPlayer)
	if err != nil {
		return nil, fmt.Errorf("PlayerNames aliases: %w", err)
	}
	return mergePlayerFrequencies(raw, aliases), nil
}

// MatchTextValues returns the distinct non-empty values of the event or
// location column of the tenant's matches, most frequent first, ties
// alphabetical. Event aliases fold into their canonical name.
func (s *StatsStore) MatchTextValues(ctx context.Context, scope string, field storage.MatchTextField) ([]storage.PlayerFrequency, error) {
	// The column name is spliced into the SQL: only the closed set below.
	if !field.Valid() {
		return nil, fmt.Errorf("MatchTextValues: field %q: %w", field, storage.ErrInvalid)
	}
	tenant, targs := s.DB.TenantFilter("", scope)
	col := string(field)
	rows, err := s.DB.Query(ctx, `
		SELECT `+col+` AS name, COUNT(*) AS cnt
		FROM match
		WHERE `+tenant+` AND `+col+` IS NOT NULL AND `+col+` != ''
		GROUP BY `+col+`
		ORDER BY cnt DESC, name ASC
	`, targs...)
	if err != nil {
		return nil, fmt.Errorf("MatchTextValues: %w", err)
	}
	defer rows.Close()

	var raw []storage.PlayerFrequency
	for rows.Next() {
		var pf storage.PlayerFrequency
		if err := rows.Scan(&pf.Name, &pf.Count); err != nil {
			return nil, fmt.Errorf("MatchTextValues scan: %w", err)
		}
		raw = append(raw, pf)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("MatchTextValues rows: %w", err)
	}
	rows.Close()
	if field != storage.MatchEvent {
		return raw, nil
	}
	aliases, err := aliasMap(ctx, s.DB, scope, storage.AliasEvent)
	if err != nil {
		return nil, fmt.Errorf("MatchTextValues aliases: %w", err)
	}
	return mergePlayerFrequencies(raw, aliases), nil
}

// mergePlayerFrequencies folds every alias into its canonical name and
// re-ranks: count descending, then name.
func mergePlayerFrequencies(raw []storage.PlayerFrequency, aliases storage.AliasMap) []storage.PlayerFrequency {
	if len(aliases) == 0 {
		return raw
	}
	idx := map[string]int{}
	var out []storage.PlayerFrequency
	for _, pf := range raw {
		name := aliases.Canonical(pf.Name)
		if i, ok := idx[name]; ok {
			out[i].Count += pf.Count
			continue
		}
		idx[name] = len(out)
		out = append(out, storage.PlayerFrequency{Name: name, Count: pf.Count})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// withPlayerAliases widens the filter's player to every spelling the alias
// table gives the same person, so a stats request names the person and not
// one of their spellings.
func (s *StatsStore) withPlayerAliases(ctx context.Context, scope string, filter storage.StatsFilter) (storage.StatsFilter, error) {
	names, opp := storage.PlayerNameSet(filter), storage.OpponentNameSet(filter)
	if len(names) == 0 && len(opp) == 0 {
		return filter, nil
	}
	aliases, err := aliasMap(ctx, s.DB, scope, storage.AliasPlayer)
	if err != nil || len(aliases) == 0 {
		return filter, err
	}
	if len(names) > 0 {
		group := aliases.Group(names...)
		filter.PlayerName = group[0]
		filter.PlayerAliases = group[1:]
	}
	if len(opp) > 0 {
		group := aliases.Group(opp...)
		filter.OpponentName = group[0]
		filter.OpponentAliases = group[1:]
	}
	return filter, nil
}

// opponentClause renders the opponent filter on alias m: the match was played
// against one of the opponent's spellings, in the seat opposite the filter's
// player when it names one. Empty when the filter names no opponent.
func opponentClause(filter storage.StatsFilter) (string, []any) {
	opp := storage.OpponentNameSet(filter)
	if len(opp) == 0 {
		return "", nil
	}
	ph := Placeholders(len(opp))
	var args []any
	add := func() {
		for _, n := range opp {
			args = append(args, n)
		}
	}
	players := storage.PlayerNameSet(filter)
	if len(players) == 0 {
		add()
		add()
		return "(m.player1_name IN (" + ph + ") OR m.player2_name IN (" + ph + "))", args
	}
	pph := Placeholders(len(players))
	addPlayers := func() {
		for _, n := range players {
			args = append(args, n)
		}
	}
	addPlayers()
	add()
	addPlayers()
	add()
	return "((m.player1_name IN (" + pph + ") AND m.player2_name IN (" + ph + ")) OR (m.player2_name IN (" + pph + ") AND m.player1_name IN (" + ph + ")))", args
}

// MatchDetail computes per-player statistics for the given match, scoped to
// the tenant.
func (s *StatsStore) MatchDetail(ctx context.Context, scope string, matchID int64) (*storage.MatchDetailStats, error) {
	settings, err := librarySettings(ctx, s.DB, scope)
	if err != nil {
		return nil, fmt.Errorf("MatchDetail settings: %w", err)
	}
	tenant, targs := s.DB.TenantFilter("p", scope)
	query := `SELECT mv.player, p.decision_type, ` + ActionLabelOrEmptyFor(s.DB, "mv.cube_action") + `,
		(` + statsErrExpr + `) as err_mp,
		COALESCE(p.score_1, 0), COALESCE(p.score_2, 0),
		` + cubeMultiplierExpr + `,
		COALESCE(p.match_length, m.match_length, 0), mv.game_id, COALESCE(m.match_length, 0) ` +
		statsBaseJoin(s.DB) +
		` WHERE ` + tenant + ` AND m.id = ? AND a.id IS NOT NULL AND (` + statsErrExpr + `) IS NOT NULL AND ` + countedExpr(s.DB) +
		// The losses are summed in floating point, which is not associative:
		// a fixed order keeps the same match giving the same figures to the
		// last bit, whatever plan or heap order the backend picks.
		` ORDER BY mv.id`

	rows, err := s.DB.Query(ctx, query, append(append([]any{}, targs...), matchID)...)
	if err != nil {
		return nil, fmt.Errorf("MatchDetail query: %w", err)
	}
	defer rows.Close()

	type playerAcc struct {
		totalSumErr   int64
		totalCnt      int
		totalErrors   int
		totalBlunders int
		totalMWC      float64

		checkerSumErr   int64
		checkerCnt      int
		checkerErrors   int
		checkerBlunders int
		checkerMWC      float64

		doubleSumErr   int64
		doubleCnt      int
		doubleErrors   int
		doubleBlunders int
		doubleMWC      float64

		takeSumErr   int64
		takeCnt      int
		takeErrors   int
		takeBlunders int
		takeMWC      float64
	}

	var p1, p2 playerAcc
	games := newGameLosses()
	var matchN int

	for rows.Next() {
		var rawPlayer, decisionType int
		var cubeAction string
		var errMP, gameID int64
		var awayScore0, awayScore1, cubeValue, matchLength int
		if err := rows.Scan(&rawPlayer, &decisionType, &cubeAction, &errMP,
			&awayScore0, &awayScore1, &cubeValue, &matchLength, &gameID, &matchN); err != nil {
			return nil, fmt.Errorf("MatchDetail scan: %w", err)
		}

		fMove := 0
		if rawPlayer == -1 {
			fMove = 1
		}
		// The conversion the badges, the cells and the per-decision losses
		// share, so the detail's MWC loss is theirs to the last digit.
		mwcLoss := decisionMWCLoss(errMP, awayScore0, awayScore1, cubeValue, matchLength)
		games.add(fMove, gameID, mwcLoss)
		if math.IsNaN(mwcLoss) {
			mwcLoss = 0
		}

		isError := errMP >= int64(settings.ErrorThresholdMP)
		isBlunder := errMP >= int64(settings.BlunderThresholdMP)
		isTake := cubeAction == "Take" || cubeAction == "Pass"

		acc := &p1
		if rawPlayer == -1 {
			acc = &p2
		}

		acc.totalSumErr += errMP
		acc.totalCnt++
		acc.totalMWC += mwcLoss
		if isError {
			acc.totalErrors++
		}
		if isBlunder {
			acc.totalBlunders++
		}

		if decisionType == 0 {
			acc.checkerSumErr += errMP
			acc.checkerCnt++
			acc.checkerMWC += mwcLoss
			if isError {
				acc.checkerErrors++
			}
			if isBlunder {
				acc.checkerBlunders++
			}
		} else {
			if isTake {
				acc.takeSumErr += errMP
				acc.takeCnt++
				acc.takeMWC += mwcLoss
				if isError {
					acc.takeErrors++
				}
				if isBlunder {
					acc.takeBlunders++
				}
			} else {
				acc.doubleSumErr += errMP
				acc.doubleCnt++
				acc.doubleMWC += mwcLoss
				if isError {
					acc.doubleErrors++
				}
				if isBlunder {
					acc.doubleBlunders++
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("MatchDetail scan: %w", err)
	}

	// ── Snowie ER pass ────────────────────────────────────────────────────────
	// Second query without countedExpr: sum all equity errors per player, count
	// checker positions (decision_type=0, forced included) for both players.
	// Denominator = anTotalMoves[P1] + anTotalMoves[P2] (gnuBG formatgs.c).
	var snowieP1SumErr, snowieP2SumErr int64
	var snowieP1Checker, snowieP2Checker int
	{
		snowieRows, snowieErr := s.DB.Query(ctx,
			`SELECT mv.player, p.decision_type, (`+statsErrExpr+`) as err_mp `+
				statsBaseJoin(s.DB)+
				` WHERE `+tenant+` AND m.id = ? AND a.id IS NOT NULL AND (`+statsErrExpr+`) IS NOT NULL`,
			append(append([]any{}, targs...), matchID)...)
		if snowieErr != nil {
			return nil, fmt.Errorf("MatchDetail snowie query: %w", snowieErr)
		}
		var scanErr error
		func() {
			defer snowieRows.Close()
			for snowieRows.Next() {
				var rawPlayer, decisionType int
				var errMP int64
				if err2 := snowieRows.Scan(&rawPlayer, &decisionType, &errMP); err2 != nil {
					scanErr = err2
					return
				}
				if rawPlayer == 1 {
					snowieP1SumErr += errMP
					if decisionType == 0 {
						snowieP1Checker++
					}
				} else {
					snowieP2SumErr += errMP
					if decisionType == 0 {
						snowieP2Checker++
					}
				}
			}
		}()
		if scanErr != nil {
			return nil, fmt.Errorf("MatchDetail snowie scan: %w", scanErr)
		}
		if err := snowieRows.Err(); err != nil {
			return nil, fmt.Errorf("MatchDetail snowie rows: %w", err)
		}
	}
	snowieDenom := snowieP1Checker + snowieP2Checker

	buildStats := func(a *playerAcc) storage.MatchPlayerDetailStats {
		cubeCnt := a.doubleCnt + a.takeCnt
		cubeSumErr := a.doubleSumErr + a.takeSumErr
		return storage.MatchPlayerDetailStats{
			TotalDecisions:   a.totalCnt,
			TotalErrors:      a.totalErrors,
			TotalBlunders:    a.totalBlunders,
			TotalEquityError: float64(a.totalSumErr) / 1000,
			PR:               pr(a.totalSumErr, a.totalCnt),
			MWCLoss:          a.totalMWC,

			CheckerDecisions:   a.checkerCnt,
			CheckerErrors:      a.checkerErrors,
			CheckerBlunders:    a.checkerBlunders,
			CheckerEquityError: float64(a.checkerSumErr) / 1000,
			PRChecker:          pr(a.checkerSumErr, a.checkerCnt),
			CheckerMWCLoss:     a.checkerMWC,

			DoubleDecisions:   a.doubleCnt,
			DoubleErrors:      a.doubleErrors,
			DoubleBlunders:    a.doubleBlunders,
			DoubleEquityError: float64(a.doubleSumErr) / 1000,
			DoubleMWCLoss:     a.doubleMWC,

			TakeDecisions:   a.takeCnt,
			TakeErrors:      a.takeErrors,
			TakeBlunders:    a.takeBlunders,
			TakeEquityError: float64(a.takeSumErr) / 1000,
			TakeMWCLoss:     a.takeMWC,

			PRCube:      pr(cubeSumErr, cubeCnt),
			CubeMWCLoss: a.doubleMWC + a.takeMWC,
		}
	}

	stats := &storage.MatchDetailStats{
		MatchID: matchID,
		Player1: buildStats(&p1),
		Player2: buildStats(&p2),
	}
	stats.Player1.SnowieER = snowieER(snowieP1SumErr, snowieDenom)
	stats.Player1.MWC7 = games.elo(0, matchN)
	stats.Player2.MWC7 = games.elo(1, matchN)
	stats.Player2.SnowieER = snowieER(snowieP2SumErr, snowieDenom)
	return stats, nil
}

// MatchBadges computes the per-player PR and total MWC loss for every match
// in the tenant, keyed by match id. It is the list-row projection of
// MatchDetail; both share statsBaseJoin + countedExpr so a match's badge PR
// equals its detail PR.
func (s *StatsStore) MatchBadges(ctx context.Context, scope string, matchIDs []int64) (map[int64]storage.MatchBadge, error) {
	return inReadSnapshot(ctx, s, func(s *StatsStore) (map[int64]storage.MatchBadge, error) {
		readable, err := s.matchStatsReadableFor(ctx, scope, matchIDs)
		if err != nil && LockContention(s.DB, err) {
			// Another writer (a background fill, an import) holds the file:
			// the page reads its badges from the decisions rather than
			// coming back without them; a later read fills the table.
			return s.matchBadgesDirect(ctx, scope, matchIDs)
		}
		if err != nil {
			return nil, err
		}
		if readable {
			return s.matchBadgesFromTable(ctx, scope, matchIDs)
		}
		return s.matchBadgesDirect(ctx, scope, matchIDs)
	})
}

// matchBadgesDirect is MatchBadges over the decisions: the path of a reader
// that cannot fill match_stats.
func (s *StatsStore) matchBadgesDirect(ctx context.Context, scope string, matchIDs []int64) (map[int64]storage.MatchBadge, error) {
	tenant, args := s.DB.TenantFilter("p", scope)
	query := `SELECT g.match_id, ` + statsErrExpr + ` as err_mp,
		COALESCE(p.score_1, 0), COALESCE(p.score_2, 0), mv.player,
		` + cubeMultiplierExpr + `, COALESCE(p.match_length, m.match_length, 0), mv.game_id, COALESCE(m.match_length, 0) ` +
		statsBaseJoin(s.DB) +
		` WHERE ` + tenant + ` AND a.id IS NOT NULL AND (` + statsErrExpr + `) IS NOT NULL AND ` + countedExpr(s.DB)
	if len(matchIDs) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(matchIDs)), ",")
		query += ` AND g.match_id IN (` + ph + `)`
		for _, id := range matchIDs {
			args = append(args, id)
		}
	}

	rows, err := s.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("MatchBadges query: %w", err)
	}
	defer rows.Close()

	type playerAcc struct {
		sumErr int64
		cnt    int
		mwc    float64
	}
	type matchAcc struct {
		p1, p2 playerAcc
		games  *gameLosses
		length int
	}
	acc := make(map[int64]*matchAcc)
	for rows.Next() {
		var matchID, errMP, gameID int64
		var awayScore0, awayScore1, rawPlayer, cubeValue, matchLength, matchN int
		if err := rows.Scan(&matchID, &errMP, &awayScore0, &awayScore1, &rawPlayer, &cubeValue, &matchLength, &gameID, &matchN); err != nil {
			return nil, fmt.Errorf("MatchBadges scan: %w", err)
		}
		a := acc[matchID]
		if a == nil {
			a = &matchAcc{games: newGameLosses(), length: matchN}
			acc[matchID] = a
		}
		mwcLoss := decisionMWCLoss(errMP, awayScore0, awayScore1, cubeValue, matchLength)
		pa, seat := &a.p1, 0
		if rawPlayer != 1 { // player2 on roll (rawPlayer == -1)
			pa, seat = &a.p2, 1
		}
		a.games.add(seat, gameID, mwcLoss)
		pa.sumErr += errMP
		pa.cnt++
		if !math.IsNaN(mwcLoss) {
			pa.mwc += mwcLoss
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make(map[int64]storage.MatchBadge, len(acc))
	for matchID, a := range acc {
		out[matchID] = storage.MatchBadge{
			PR:       pr(a.p1.sumErr, a.p1.cnt),
			MWCLoss:  a.p1.mwc,
			PR2:      pr(a.p2.sumErr, a.p2.cnt),
			MWCLoss2: a.p2.mwc,

			MWC7:   a.games.elo(0, a.length),
			MWC7P2: a.games.elo(1, a.length),
		}
	}
	return out, nil
}

// TournamentBadges computes each tournament's reference-player PR and total MWC
// loss for the tenant, keyed by tournament id. See storage.TournamentBadge for
// why the badge is the reference player's own PR rather than a both-players
// pool.
func (s *StatsStore) TournamentBadges(ctx context.Context, scope string) (map[int64]storage.TournamentBadge, error) {
	return inReadSnapshot(ctx, s, func(s *StatsStore) (map[int64]storage.TournamentBadge, error) {
		readable, err := s.matchStatsReadable(ctx, scope)
		if err != nil {
			return nil, err
		}
		// Read before the decisions' cursor opens: a cursor still open on
		// the connection would hold it across these queries.
		main, aliases, err := mainPlayer(ctx, s.DB, scope)
		if err != nil {
			return nil, fmt.Errorf("TournamentBadges main player: %w", err)
		}
		if readable {
			return s.tournamentBadgesFromTable(ctx, scope, main, aliases)
		}
		return s.tournamentBadgesDirect(ctx, scope, main, aliases)
	})
}

// tournamentBadgesDirect is TournamentBadges over the decisions: the path of
// a reader that cannot fill match_stats.
func (s *StatsStore) tournamentBadgesDirect(ctx context.Context, scope, main string, aliases storage.AliasMap) (map[int64]storage.TournamentBadge, error) {
	tenant, targs := s.DB.TenantFilter("p", scope)
	query := `SELECT m.tournament_id, ` + statsErrExpr + ` as err_mp,
		COALESCE(p.score_1, 0), COALESCE(p.score_2, 0), mv.player,
		` + cubeMultiplierExpr + `, COALESCE(p.match_length, m.match_length, 0),
		COALESCE(CASE WHEN mv.player = 1 THEN m.player1_name ELSE m.player2_name END, ''),
		g.match_id ` +
		statsBaseJoin(s.DB) +
		` WHERE ` + tenant + ` AND a.id IS NOT NULL AND (` + statsErrExpr + `) IS NOT NULL
		AND m.tournament_id IS NOT NULL AND ` + countedExpr(s.DB)

	rows, err := s.DB.Query(ctx, query, targs...)
	if err != nil {
		return nil, fmt.Errorf("TournamentBadges query: %w", err)
	}
	defer rows.Close()

	// Accumulate per (tournament, player). The badge reports the reference
	// player's own PR, not a both-players pool — see storage.TournamentBadge.
	acc := make(map[int64]map[string]*storage.TournamentPlayerAcc)
	for rows.Next() {
		var tournamentID, errMP, matchID int64
		var awayScore0, awayScore1, rawPlayer, cubeValue, matchLength int
		var moverName string
		if err := rows.Scan(&tournamentID, &errMP, &awayScore0, &awayScore1, &rawPlayer, &cubeValue, &matchLength, &moverName, &matchID); err != nil {
			return nil, fmt.Errorf("TournamentBadges scan: %w", err)
		}
		byPlayer := acc[tournamentID]
		if byPlayer == nil {
			byPlayer = make(map[string]*storage.TournamentPlayerAcc)
			acc[tournamentID] = byPlayer
		}
		a := byPlayer[moverName]
		if a == nil {
			a = &storage.TournamentPlayerAcc{Matches: make(map[int64]struct{}),
				MatchMWC: make(map[int64]float64), MatchLength: make(map[int64]int)}
			byPlayer[moverName] = a
		}
		a.SumErr += errMP
		a.Cnt++
		a.Matches[matchID] = struct{}{}
		if mwcLoss := decisionMWCLoss(errMP, awayScore0, awayScore1, cubeValue, matchLength); !math.IsNaN(mwcLoss) {
			a.MWC += mwcLoss
			a.MatchMWC[matchID] += mwcLoss
			a.MatchLength[matchID] = matchLength
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make(map[int64]storage.TournamentBadge, len(acc))
	for tournamentID, byPlayer := range acc {
		out[tournamentID] = storage.PickReferencePlayer(byPlayer, main, aliases)
	}
	return out, nil
}

// mainPlayer returns the scope's Main player under their canonical name, ""
// when none is designated, with the player aliases that recognise them.
func mainPlayer(ctx context.Context, db Execer, scope string) (string, storage.AliasMap, error) {
	name, err := (&LibrarySettingsStore{DB: db}).MainPlayer(ctx, scope)
	if err != nil || name == "" {
		return "", nil, err
	}
	aliases, err := aliasMap(ctx, db, scope, storage.AliasPlayer)
	if err != nil {
		return "", nil, err
	}
	return aliases.Canonical(name), aliases, nil
}

// playerTableFilter strips the player selection and decision type, which the
// players table ignores by design (see storage.StatsStore.PlayerTable).
func playerTableFilter(filter storage.StatsFilter) storage.StatsFilter {
	f := filter
	f.PlayerName = ""
	f.PlayerAliases = nil
	f.DecisionType = -1
	return f
}

// moverNameExpr names the player who took the decision, whichever seat they sat
// in. It is the players table's GROUP BY key.
const moverNameExpr = "CASE WHEN mv.player = 1 THEN m.player1_name ELSE m.player2_name END"

// buildMatchWhereClause renders the filter's match-level predicates (dates,
// tournaments, match length) against the match table alone, scoped to the
// tenant, for the queries that count matches and games rather than decisions.
func (s *StatsStore) buildMatchWhereClause(scope string, filter storage.StatsFilter) (whereSQL string, args []any) {
	clauses, args := s.matchClauses(scope, filter)
	metClause, metArgs := metComparableMatch(s.DB, scope)
	clauses = append(clauses, metClause)
	args = append(args, metArgs...)
	return " WHERE " + strings.Join(clauses, " AND "), args
}

// matchClauses are the match-level predicates of filter on alias m — tenant,
// tournaments, dates, lengths — without the MET predicate, which each reader
// states at its own grain.
func (s *StatsStore) matchClauses(scope string, filter storage.StatsFilter) (clauses []string, args []any) {
	tenant, targs := s.DB.TenantFilter("m", scope)
	clauses, args = []string{tenant}, targs

	if len(filter.TournamentIDs) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(filter.TournamentIDs)), ",")
		clauses = append(clauses, "m.tournament_id IN ("+ph+")")
		for _, id := range filter.TournamentIDs {
			args = append(args, id)
		}
	}

	clauses, args = appendDateClauses(s.DB, clauses, args, filter)

	if c, a := opponentClause(filter); c != "" {
		clauses, args = append(clauses, c), append(args, a...)
	}

	if len(filter.MatchLength) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(filter.MatchLength)), ",")
		clauses = append(clauses, "m.match_length IN ("+ph+")")
		for _, ml := range filter.MatchLength {
			args = append(args, ml)
		}
	}

	return clauses, args
}

// PlayerTable computes one row per player over the matches the filter retains,
// scoped to the tenant. See the StatsStore contract for what the filter honours
// and how rows are ordered; the arithmetic that turns these queries into rows
// lives in storage.BuildPlayerRows.
func (s *StatsStore) PlayerTable(ctx context.Context, scope string, filter storage.StatsFilter) ([]storage.PlayerRow, error) {
	return inReadSnapshot(ctx, s, func(s *StatsStore) ([]storage.PlayerRow, error) {
		return s.playerTable(ctx, scope, filter)
	})
}

func (s *StatsStore) playerTable(ctx context.Context, scope string, filter storage.StatsFilter) ([]storage.PlayerRow, error) {
	d := s.DB
	settings, err := librarySettings(ctx, s.DB, scope)
	if err != nil {
		return nil, fmt.Errorf("PlayerTable settings: %w", err)
	}
	f := playerTableFilter(filter)
	matchWhere, matchArgs := s.buildMatchWhereClause(scope, f)

	var decisions []storage.PlayerDecisionStat
	var snowieErr map[string]int64
	var luck map[string]storage.PlayerLuckAcc
	// The Snowie denominator per match: every checker decision with a
	// position, both seats, but an unscored play (UnscoredPlaySQL).
	checkerMoves := `COALESCE((SELECT COUNT(*) FROM move mv2
		                  JOIN position p2 ON p2.id = mv2.position_id` + andSameTenant(d, "p2", "mv2") + `
		                  JOIN game g2 ON g2.id = mv2.game_id` + andSameTenant(d, "g2", "mv2") + `
		                  WHERE g2.match_id = m.id` + andSameTenant(d, "g2", "m") + ` AND p2.decision_type = 0 AND NOT ` + UnscoredPlaySQL(d, "p2", "mv2") + `), 0)`
	// A reader that cannot write takes the direct path, as Compute does,
	// unless the table already holds every match.
	readable := false
	if fromMatchStats(f) {
		if readable, err = s.matchStatsReadable(ctx, scope); err != nil {
			return nil, err
		}
	}
	if readable {
		decisions, snowieErr, luck, err = s.playerSumsFromTable(ctx, scope, f)
		checkerMoves = `COALESCE((SELECT SUM(ms.checker_moves) FROM match_stats ms WHERE ms.match_id = m.id` + andSameTenant(s.DB, "ms", "m") + `), 0)`
	} else {
		decisions, snowieErr, luck, err = s.playerSumsDirect(ctx, scope, f, settings)
	}
	if err != nil {
		return nil, err
	}

	// ── Matches: participation, outcome, and the Snowie denominator ───────────
	var matches []storage.MatchOutcomeRow
	rows, err := s.DB.Query(ctx,
		`SELECT COALESCE(m.player1_name,''), COALESCE(m.player2_name,''), COALESCE(m.match_length,0),
		        `+d.Bigint(`COALESCE((SELECT SUM(g.points_won) FROM game g
		                  WHERE g.match_id = m.id AND g.winner = 1), 0)`)+`,
		        `+d.Bigint(`COALESCE((SELECT SUM(g.points_won) FROM game g
		                  WHERE g.match_id = m.id AND g.winner = -1), 0)`)+`,
		        `+checkerMoves+`
		 FROM match m`+matchWhere,
		matchArgs...)
	if err != nil {
		return nil, fmt.Errorf("PlayerTable matches: %w", err)
	}
	var matchesScanErr error
	func() {
		defer rows.Close()
		for rows.Next() {
			var m storage.MatchOutcomeRow
			if err := rows.Scan(&m.Player1, &m.Player2, &m.MatchLength,
				&m.Points1, &m.Points2, &m.CheckerMoves); err != nil {
				matchesScanErr = err
				return
			}
			matches = append(matches, m)
		}
	}()
	if matchesScanErr != nil {
		return nil, fmt.Errorf("PlayerTable matches scan: %w", matchesScanErr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("PlayerTable matches rows: %w", err)
	}

	aliases, err := aliasMap(ctx, s.DB, scope, storage.AliasPlayer)
	if err != nil {
		return nil, fmt.Errorf("PlayerTable aliases: %w", err)
	}
	decisions, matches, snowieErr, luck = canonicalPlayerInputs(aliases, decisions, matches, snowieErr, luck)
	out := storage.BuildPlayerRows(decisions, matches, snowieErr, luck)
	var mwc7 map[string]domain.MWC7
	if readable {
		mwc7, err = s.playerMWC7FromTable(ctx, scope, f, aliases)
	} else {
		mwc7, err = s.playerMWC7(ctx, scope, f, aliases)
	}
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].MWC7 = mwc7[out[i].Name]
	}
	return out, nil
}

// playerSumsDirect aggregates the players table's per-player sums from the
// decisions themselves: the path of a filter match_stats cannot apply.
func (s *StatsStore) playerSumsDirect(ctx context.Context, scope string, f storage.StatsFilter, settings storage.LibrarySettings) (decisions []storage.PlayerDecisionStat, snowieErr map[string]int64, luck map[string]storage.PlayerLuckAcc, err error) {
	d := s.DB
	statsWhere, statsArgs := s.playerStatsWhereClause(scope, f)
	baseWhere, baseArgs := s.buildBaseWhereClause(scope, f)
	baseWhere, baseArgs = s.withMatchMET(scope, baseWhere, baseArgs)
	matchWhere, matchArgs := s.buildMatchWhereClause(scope, f)

	// ── Counted decisions, per player and decision type ───────────────────────
	rows, err := s.DB.Query(ctx,
		`SELECT `+moverNameExpr+` AS pname, p.decision_type,`+
			` `+d.Bigint(`COALESCE(SUM(`+statsErrExpr+`),0)`)+`, COUNT(*),`+
			` `+d.Bigint(`COALESCE(SUM(CASE WHEN (`+statsErrExpr+`) >= ? THEN 1 ELSE 0 END),0)`)+`,`+
			` `+d.Bigint(`COALESCE(SUM(CASE WHEN (`+statsErrExpr+`) >= ? THEN 1 ELSE 0 END),0)`)+` `+
			statsBaseJoin(s.DB)+statsWhere+
			` GROUP BY pname, p.decision_type`,
		append([]any{settings.ErrorThresholdMP, settings.BlunderThresholdMP}, statsArgs...)...)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("PlayerTable decisions: %w", err)
	}
	var scanErr error
	func() {
		defer rows.Close()
		for rows.Next() {
			var d storage.PlayerDecisionStat
			if err := rows.Scan(&d.Name, &d.DecisionType, &d.SumErrMP, &d.Count, &d.Errors, &d.Blunders); err != nil {
				scanErr = err
				return
			}
			decisions = append(decisions, d)
		}
	}()
	if scanErr != nil {
		return nil, nil, nil, fmt.Errorf("PlayerTable decisions scan: %w", scanErr)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("PlayerTable decisions rows: %w", err)
	}

	// ── Snowie numerator: every error, counted or not ─────────────────────────
	snowieErr = map[string]int64{}
	rows, err = s.DB.Query(ctx,
		`SELECT `+moverNameExpr+` AS pname, `+d.Bigint(`COALESCE(SUM(`+statsErrExpr+`),0)`)+` `+
			statsBaseJoin(s.DB)+baseWhere+` GROUP BY pname`,
		baseArgs...)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("PlayerTable snowie: %w", err)
	}
	var snowieScanErr error
	func() {
		defer rows.Close()
		for rows.Next() {
			var name string
			var sum int64
			if err := rows.Scan(&name, &sum); err != nil {
				snowieScanErr = err
				return
			}
			snowieErr[name] = sum
		}
	}()
	if snowieScanErr != nil {
		return nil, nil, nil, fmt.Errorf("PlayerTable snowie scan: %w", snowieScanErr)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("PlayerTable snowie rows: %w", err)
	}

	// ── Luck, over the rolls that carry it ────────────────────────────────────
	// COUNT(mv.luck_mp) skips NULLs, so the denominator is the number of rolls
	// actually measured — never the number played (ADR-0010).
	luck = map[string]storage.PlayerLuckAcc{}
	rows, err = s.DB.Query(ctx,
		`SELECT `+moverNameExpr+` AS pname, `+d.Bigint(`COALESCE(SUM(mv.luck_mp),0)`)+`, COUNT(mv.luck_mp)
		 FROM move mv
		 JOIN game g ON g.id = mv.game_id
		 JOIN match m ON m.id = g.match_id`+matchWhere+
			` AND mv.luck_mp IS NOT NULL GROUP BY pname`,
		matchArgs...)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("PlayerTable luck: %w", err)
	}
	var luckScanErr error
	func() {
		defer rows.Close()
		for rows.Next() {
			var name string
			var acc storage.PlayerLuckAcc
			if err := rows.Scan(&name, &acc.SumMP, &acc.Rolls); err != nil {
				luckScanErr = err
				return
			}
			luck[name] = acc
		}
	}()
	if luckScanErr != nil {
		return nil, nil, nil, fmt.Errorf("PlayerTable luck scan: %w", luckScanErr)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("PlayerTable luck rows: %w", err)
	}

	return decisions, snowieErr, luck, nil
}

// playerStatsWhereClause is buildStatsWhereClause for the players table,
// whose PR and MWC7 are per-match aggregates: a match counts only when every
// analysis of it carries the current table (ADR-0068 §4), as match_stats
// reads it.
func (s *StatsStore) playerStatsWhereClause(scope string, f storage.StatsFilter) (string, []any) {
	where, args := s.buildStatsWhereClause(scope, f)
	return s.withMatchMET(scope, where, args)
}

// withMatchMET appends the per-match MET predicate (metComparableMatch) to a
// decision WHERE clause over alias m.
func (s *StatsStore) withMatchMET(scope, where string, args []any) (string, []any) {
	clause, a := metComparableMatch(s.DB, scope)
	return where + " AND " + clause, append(args, a...)
}

// canonicalPlayerInputs renames every alias to its canonical name in the
// players table's raw sums, so one person signing two ways is one row. The
// sums merge before any rate is taken: a PR is never averaged.
func canonicalPlayerInputs(aliases storage.AliasMap, decisions []storage.PlayerDecisionStat, matches []storage.MatchOutcomeRow,
	snowieErr map[string]int64, luck map[string]storage.PlayerLuckAcc,
) ([]storage.PlayerDecisionStat, []storage.MatchOutcomeRow, map[string]int64, map[string]storage.PlayerLuckAcc) {
	if len(aliases) == 0 {
		return decisions, matches, snowieErr, luck
	}
	type key struct {
		name string
		dt   int
	}
	idx := map[key]int{}
	var dec []storage.PlayerDecisionStat
	for _, d := range decisions {
		d.Name = aliases.Canonical(d.Name)
		k := key{d.Name, int(d.DecisionType)}
		if i, ok := idx[k]; ok {
			dec[i].SumErrMP += d.SumErrMP
			dec[i].Count += d.Count
			dec[i].Errors += d.Errors
			dec[i].Blunders += d.Blunders
			continue
		}
		idx[k] = len(dec)
		dec = append(dec, d)
	}
	for i := range matches {
		matches[i].Player1 = aliases.Canonical(matches[i].Player1)
		matches[i].Player2 = aliases.Canonical(matches[i].Player2)
	}
	sn := make(map[string]int64, len(snowieErr))
	for n, v := range snowieErr {
		sn[aliases.Canonical(n)] += v
	}
	lk := make(map[string]storage.PlayerLuckAcc, len(luck))
	for n, v := range luck {
		c := aliases.Canonical(n)
		acc := lk[c]
		acc.SumMP += v.SumMP
		acc.Rolls += v.Rolls
		lk[c] = acc
	}
	return dec, matches, sn, lk
}
