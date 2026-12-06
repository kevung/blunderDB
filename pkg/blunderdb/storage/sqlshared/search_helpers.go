package sqlshared

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/searchfilter"
)

// This file holds the search-filter predicates that need database access; the
// pure parsers and in-memory predicates live in storage/searchfilter.
//
// Every predicate that touches the database returns an error alongside its
// bool: a query failure must surface as a search failure, never as a silent
// "does not match".

// getMatchIDsForTournament returns all match IDs belonging to a tournament.
// A scan failure is propagated, not skipped: a dropped row would silently
// shrink the tournament filter.
func getMatchIDsForTournament(ctx context.Context, db Execer, tournamentID int64) ([]int64, error) {
	rows, err := db.Query(ctx, `SELECT id FROM match WHERE tournament_id = ?`, tournamentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// forEachIDBatch runs `prefix (?,?,…) suffix` over ids in chunks that stay
// under SQLite's bound-variable limit (32766 by default — a real search
// narrows to tens of thousands of candidates), handing every row to scan.
func forEachIDBatch(ctx context.Context, db Execer, ids []int64, prefix, suffix string, scan func(Rows) error) error {
	const chunk = 900
	for start := 0; start < len(ids); start += chunk {
		end := start + chunk
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
		args := make([]any, len(batch))
		for i, id := range batch {
			args[i] = id
		}
		if err := func() error {
			rows, err := db.Query(ctx, prefix+"("+placeholders+")"+suffix, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				if err := scan(rows); err != nil {
					return err
				}
			}
			return rows.Err()
		}(); err != nil {
			return err
		}
	}
	return nil
}

// loadCommentTexts returns the concatenated comment text of every id in
// positionIDs, keyed by position id, in one batched query. A position with no
// comment text is absent. Several comments are joined in id order, so the
// "Search Text" filter can match any one of them.
func loadCommentTexts(ctx context.Context, db Execer, positionIDs []int64) (map[int64]string, error) {
	parts := make(map[int64][]string)
	err := forEachIDBatch(ctx, db, positionIDs,
		`SELECT position_id, text FROM comment WHERE position_id IN `,
		` AND text != '' ORDER BY position_id ASC, id ASC`,
		func(rows Rows) error {
			var id int64
			var text string
			if err := rows.Scan(&id, &text); err != nil {
				return err
			}
			parts[id] = append(parts[id], text)
			return nil
		})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(parts))
	for id, ps := range parts {
		out[id] = strings.Join(ps, "\n\n")
	}
	return out, nil
}

// player1Moves is one position's distinct player-1 plays: the batched
// counterpart of getPlayer1MovesForPosition's two return values.
type player1Moves struct {
	checkerMoves []string
	cubeActions  []string
	// plays counts the distinct (checker move, cube action) pairs as stored,
	// before normalisation: exactly what position.multi_played tells apart, so a row
	// the SQL let through as multi-played is one the Go phase re-scores.
	plays int
}

// loadPlayer1Moves returns, for every id in positionIDs, player-1's distinct
// checker moves and cube actions recorded in the move table, in one batched
// query. A position deduplicated across matches can carry several plays; each
// list is sorted so results do not depend on map iteration order.
func loadPlayer1Moves(ctx context.Context, db Execer, positionIDs []int64) (map[int64]player1Moves, error) {
	return loadPlayer1MovesWhere(ctx, db, positionIDs, "")
}

// loadPlayer1MovesWhere is loadPlayer1Moves restricted to the moves satisfying
// cond, a condition on the columns of move: the plays of the rows a time
// filter keeps, so that an error filter beside it judges those very plays.
func loadPlayer1MovesWhere(ctx context.Context, db Execer, positionIDs []int64, cond string) (map[int64]player1Moves, error) {
	suffix := ""
	if cond != "" {
		suffix = " AND (" + cond + ")"
	}
	checkerSets := make(map[int64]map[string]bool)
	cubeSets := make(map[int64]map[string]bool)
	playSets := make(map[int64]map[string]bool)
	err := forEachIDBatch(ctx, db, positionIDs,
		`SELECT position_id, checker_move, `+ActionLabelFor(db, "move.cube_action")+` FROM move WHERE player = 1 AND position_id IN `,
		suffix,
		func(rows Rows) error {
			var id int64
			var cm, ca *string
			if err := rows.Scan(&id, &cm, &ca); err != nil {
				return err
			}
			if playSets[id] == nil {
				playSets[id] = make(map[string]bool)
			}
			playSets[id][derefOrEmpty(cm)+"\x00"+derefOrEmpty(ca)] = true
			if cm != nil && *cm != "" {
				if checkerSets[id] == nil {
					checkerSets[id] = make(map[string]bool)
				}
				checkerSets[id][engine.NormalizeMove(*cm)] = true
			}
			if ca != nil && *ca != "" {
				if cubeSets[id] == nil {
					cubeSets[id] = make(map[string]bool)
				}
				cubeSets[id][*ca] = true
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]player1Moves, len(playSets))
	for id, set := range playSets {
		out[id] = player1Moves{plays: len(set)}
	}
	for id, set := range checkerSets {
		m := out[id]
		m.checkerMoves = sortedKeys(set)
		out[id] = m
	}
	for id, set := range cubeSets {
		m := out[id]
		m.cubeActions = sortedKeys(set)
		out[id] = m
	}
	return out, nil
}

func derefOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func sortedKeys(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// decisionTimeBounds is the `tm` filter as a condition on the duration columns
// of the move table under alias (seconds in the filter, milliseconds in the
// table), "" when the filter carries no readable bound. Either duration may
// satisfy it; a NULL one compares as NULL and never does. The bounds are
// numbers computed here, so they are written into the text.
func decisionTimeBounds(filter, alias string) string {
	lo, hi, hasLo, hasHi := searchfilter.ParseFloatFilterExpr(filter, "tm")
	if !hasLo && !hasHi {
		return ""
	}
	var ranges []string
	for _, col := range []string{alias + ".decision_ms", alias + ".cube_decision_ms"} {
		var parts []string
		if hasLo {
			parts = append(parts, fmt.Sprintf("%s >= %d", col, int64(math.Round(lo*1000))))
		}
		if hasHi {
			parts = append(parts, fmt.Sprintf("%s <= %d", col, int64(math.Round(hi*1000))))
		}
		ranges = append(ranges, "("+strings.Join(parts, " AND ")+")")
	}
	return strings.Join(ranges, " OR ")
}

// decisionTimeSQL is the `tm` filter as a per-row test: player 1 has a
// recorded play on the position whose decision took a time inside the bounds.
func decisionTimeSQL(db Execer, scope, filter string) (string, []any) {
	cond := decisionTimeBounds(filter, "mt")
	if cond == "" {
		return "", nil
	}
	tenant, args := db.TenantFilter("mt", scope)
	return `EXISTS (SELECT 1 FROM move mt WHERE mt.position_id = p.id AND ` + tenant +
		` AND mt.player = 1 AND (` + cond + `))`, args
}

// multiPlayedPlayer1Positions lists the positions player 1 recorded more
// than one distinct play on (checker move or cube action) — positions
// deduplicated across matches and played differently each time — as a set:
// the status bar's blunder count needs the whole set, not a per-row test.
// It reads position.multi_played, which triggers on move keep true on every
// write (MultiPlayedSQL is its definition).
func multiPlayedPlayer1Positions(ctx context.Context, db Execer, scope string) (map[int64]bool, error) {
	tenant, args := db.TenantFilter("p", scope)
	rows, err := db.Query(ctx,
		`SELECT p.id FROM position p WHERE `+tenant+` AND `+db.Bool("p.multi_played", true),
		args...)
	if err != nil {
		return nil, errf(db, "multi-played positions", err)
	}
	defer rows.Close()
	ids := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, errf(db, "multi-played positions scan", err)
		}
		ids[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, errf(db, "multi-played positions rows", err)
	}
	return ids, nil
}

// loadAnalyses is loadAnalysis for many positions in one batched query per
// chunk of ids: a position absent from the map has no analysis, or one that
// does not decode. Position ids are unique across tenants, as for comments.
func loadAnalyses(ctx context.Context, db Execer, positionIDs []int64) (map[int64]*domain.PositionAnalysis, error) {
	out := make(map[int64]*domain.PositionAnalysis, len(positionIDs))
	err := forEachIDBatch(ctx, db, positionIDs, `SELECT position_id, data FROM analysis WHERE position_id IN `, ``,
		func(rows Rows) error {
			var id int64
			var data []byte
			if err := rows.Scan(&id, &data); err != nil {
				return err
			}
			if a, err := engine.DecodeAnalysisFromStorage(data); err == nil {
				out[id] = &a
			}
			return nil
		})
	return out, err
}

// loadAnalysis returns a position's decoded analysis, or nil when it has none
// or the blob does not decode — the same answer the search scan gives a row
// it could not decode.
func loadAnalysis(ctx context.Context, db Execer, scope string, positionID int64) *domain.PositionAnalysis {
	var data []byte
	tenant, args := db.TenantFilter("", scope)
	if err := db.QueryRow(ctx, `SELECT data FROM analysis WHERE `+tenant+` AND position_id = ?`, append(args, positionID)...).Scan(&data); err != nil {
		return nil
	}
	a, err := engine.DecodeAnalysisFromStorage(data)
	if err != nil {
		return nil
	}
	return &a
}

// matchesSearchTextPreloaded reports whether comment (the position's
// concatenated comment text, from loadCommentTexts) matches a "t"-filter.
func matchesSearchTextPreloaded(comment, searchText string) bool {
	keywords := searchfilter.ParseSearchTextKeywords(searchText)
	if len(keywords) == 0 {
		return false
	}
	comment = strings.ToLower(comment)
	for _, kw := range keywords {
		if strings.Contains(comment, kw) {
			return true
		}
	}
	return false
}

// isPlayer1TakePassCubeActionPreloaded reports whether player-1's recorded
// cube action for a position (moves, from loadPlayer1Moves) was a take or
// pass.
func isPlayer1TakePassCubeActionPreloaded(moves player1Moves) bool {
	for _, action := range moves.cubeActions {
		if engine.IsResponseCubeAction(action) {
			return true
		}
	}
	return false
}

// matchesMoveErrorFilterPreloaded filters positions by the equity error of
// player-1's played move (millipoints): E>x, E<x, Ex,y. analysis is the
// position's already-decoded analysis (the caller decoded it once from
// a.data — see search.go) and moves its preloaded plays (loadPlayer1Moves);
// neither is fetched here, so this predicate makes no query of its own.
//
// A position played several times by player 1 is scored by the LARGEST error:
// "E>100" asks "did I ever blunder here?", independent of row order (stated
// in doc/source/cmd_mode.rst next to the E filter).
func matchesMoveErrorFilterPreloaded(analysis *domain.PositionAnalysis, pos *domain.Position, moves player1Moves, filter string) bool {
	if analysis == nil {
		return false
	}
	moveError, found := player1MaxMoveError(analysis, pos, moves.checkerMoves, moves.cubeActions)
	if !found {
		return false
	}
	return searchfilter.MatchesMoveError(math.Round(moveError*1000), filter)
}

// player1MaxMoveError returns the largest absolute equity error among the
// plays player 1 recorded on a position, as scored by its analysis: a checker
// move is looked up among the analysed candidates (the best move costs 0), a
// cube action goes through engine.CubeActionError. A play the analysis does
// not score (a move absent from the candidate list, an unknown cube label) is
// skipped; found is false when no play was scored at all. pos, the position
// played from, may be nil (checkerPlayError).
func player1MaxMoveError(analysis *domain.PositionAnalysis, pos *domain.Position, checkerMoves, cubeActions []string) (maxError float64, found bool) {
	switch {
	case analysis.AnalysisType == "CheckerMove" && analysis.CheckerAnalysis != nil && len(analysis.CheckerAnalysis.Moves) > 0:
		for _, played := range checkerMoves {
			if e, ok := checkerPlayError(analysis, pos, played); ok {
				maxError = math.Max(maxError, e)
				found = true
			}
		}
	case analysis.AnalysisType == "DoublingCube" && analysis.DoublingCubeAnalysis != nil:
		for _, played := range cubeActions {
			if e, ok := engine.CubeActionError(analysis.DoublingCubeAnalysis, played); ok {
				maxError = math.Max(maxError, math.Abs(e))
				found = true
			}
		}
	}
	return maxError, found
}

// matchesZoneAndBlotFilters is the group of board-shape predicates that need
// nothing but the position and the filters: checkers in a zone, and blots in
// the outfield or in the home board, for each player.
// (Split out to keep applyGoFilters under gocognit's ceiling.)
func matchesZoneAndBlotFilters(pos domain.Position, f domain.SearchFilters) bool {
	switch {
	case f.Player1CheckerInZoneFilter != "" && !pos.MatchesPlayer1CheckerInZone(f.Player1CheckerInZoneFilter):
		return false
	case f.Player2CheckerInZoneFilter != "" && !pos.MatchesPlayer2CheckerInZone(f.Player2CheckerInZoneFilter):
		return false
	case f.Player1OutfieldBlotFilter != "" && !pos.MatchesPlayer1OutfieldBlot(f.Player1OutfieldBlotFilter):
		return false
	case f.Player2OutfieldBlotFilter != "" && !pos.MatchesPlayer2OutfieldBlot(f.Player2OutfieldBlotFilter):
		return false
	case f.Player1JanBlotFilter != "" && !pos.MatchesPlayer1JanBlot(f.Player1JanBlotFilter):
		return false
	case f.Player2JanBlotFilter != "" && !pos.MatchesPlayer2JanBlot(f.Player2JanBlotFilter):
		return false
	}
	return true
}

// matchesCommentFilters is the pair of predicates read off a position's
// comment text: the free-text search and the tag search.
//
// One text, two rules, and the difference is the point. SearchText is a
// SUBSTRING search — `t"#prime"` matches "#priming" — while the tag filter
// extracts the text's tags and compares them whole, so `#prime` does not.
// wantedTags is already normalised (domain.ParseTagFilter) by the caller,
// once for the whole scan.
func matchesCommentFilters(comment, searchText string, wantedTags []string) bool {
	if searchText != "" && !matchesSearchTextPreloaded(comment, searchText) {
		return false
	}
	return domain.MatchesAllTags(comment, wantedTags)
}

// appendAwayClauses writes the away and Crawford filters. The Crawford state
// belongs to the game, so a position and its mirror share it: SQL in every
// search. `aw` bounds score_1 and `AW` score_2 (positions are stored with the
// player on roll as player 1). Mirror search decides them in Go on the
// mirrored board, where the two swap; SQL then only narrows the scan to the
// rows one orientation or the other can satisfy. AwayStoredRange has already
// folded the Crawford sentinels and shut money play out, so the stored
// columns are compared as they are.
func appendAwayClauses(f domain.SearchFilters, where *strings.Builder, args *[]any) {
	switch f.CrawfordFilter {
	case "":
	case domain.CrawfordGame:
		where.WriteString(" AND (p.score_1 = ? OR p.score_2 = ?)")
		*args = append(*args, domain.Crawford, domain.Crawford)
	case domain.CrawfordAfter:
		where.WriteString(" AND (p.score_1 = ? OR p.score_2 = ?)")
		*args = append(*args, domain.PostCrawford, domain.PostCrawford)
	default:
		where.WriteString(" AND 0=1")
	}
	if f.AwayFilter == "" && f.OpponentAwayFilter == "" {
		return
	}
	cond, condArgs, none := awayCondition(f, "p.score_1", "p.score_2")
	if none {
		where.WriteString(" AND 0=1")
		return
	}
	if !f.MirrorFilter {
		where.WriteString(cond)
		*args = append(*args, condArgs...)
		return
	}
	mCond, mArgs, _ := awayCondition(f, "p.score_2", "p.score_1")
	where.WriteString(" AND ((1=1" + cond + ") OR (1=1" + mCond + "))")
	*args = append(*args, condArgs...)
	*args = append(*args, mArgs...)
}

// awayCondition renders `aw` on col and `AW` on oppCol as " AND …" clauses;
// none reports a token that admits nothing.
func awayCondition(f domain.SearchFilters, col, oppCol string) (cond string, args []any, none bool) {
	var b strings.Builder
	for _, side := range []struct{ tok, prefix, col string }{
		{f.AwayFilter, "aw", col},
		{f.OpponentAwayFilter, "AW", oppCol},
	} {
		if side.tok == "" {
			continue
		}
		lo, hi, hasHi, n := domain.AwayStoredRange(side.tok, side.prefix)
		if n {
			return "", nil, true
		}
		searchfilter.AppendIntRangeSQL(side.col, lo, hi, true, hasHi, &b, &args)
	}
	return b.String(), args, false
}

// matchesAwayFilters is appendAwayClauses' away bounds read on a board, for
// the mirror search that tries each orientation in Go.
func matchesAwayFilters(pos domain.Position, f domain.SearchFilters) bool {
	if f.AwayFilter != "" && !domain.AwayAdmits(f.AwayFilter, "aw", pos.Score[0]) {
		return false
	}
	if f.OpponentAwayFilter != "" && !domain.AwayAdmits(f.OpponentAwayFilter, "AW", pos.Score[1]) {
		return false
	}
	return true
}
