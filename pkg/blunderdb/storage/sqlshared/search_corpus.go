package sqlshared

import (
	"context"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/searchfilter"
)

// likeEscape is the ESCAPE clause every name comparison carries: the name is
// literal and only `*` is a wildcard (searchfilter.NameLikePattern).
const likeEscape = ` ESCAPE '\'`

// appendCorpusClauses writes the filters that name something about the match a
// position was met in, or about the verdict stored for it: the match's length
// and date, who played it and at what seat, its tournament and round, the
// player's PR, the engine and depth of the analysis, the kind of cube decision.
// They are properties of stored rows, not of the board, so — like the identity
// clauses — they stay in SQL even in mirror search.
func (s *SearchStore) appendCorpusClauses(ctx context.Context, scope string, f domain.SearchFilters, prMissing *prOfMissing, aliases storage.AliasMap, where *strings.Builder, args *[]any) error {
	if err := s.appendMatchLevelClause(ctx, scope, f, prMissing, aliases, where, args); err != nil {
		return err
	}

	if f.MatchDateFilter != "" {
		from, until, ok := searchfilter.ParseMatchDate(f.MatchDateFilter)
		if !ok {
			where.WriteString(" AND 0=1")
		}
		// Half-open on the day after the last bound, so a time of day on the
		// last day still counts. A day bound is midnight UTC (ADR-0071).
		for _, b := range []struct{ day, op string }{{from, " >= "}, {until, " < "}} {
			if b.day == "" {
				continue
			}
			t, err := time.Parse(time.DateOnly, b.day)
			if err != nil {
				where.WriteString(" AND 0=1")
				continue
			}
			ph, arg := s.DB.InstantArg(t)
			where.WriteString(" AND p.match_date" + b.op + ph)
			*args = append(*args, arg)
		}
	}

	s.appendProvenanceClause(scope, f, where, args)

	// A cube response filter names a kind of cube decision by itself. When the
	// board's own cube decision type is on, buildWhere has already written it.
	if f.CubeResponseFilter != "" && !(f.DecisionTypeFilter && f.Filter.DecisionType == domain.CubeAction && !f.MirrorFilter) {
		where.WriteString(" AND p.decision_type = ? AND " + s.DB.Bool("p.is_cube_response", f.CubeResponseFilter == "takepass"))
		*args = append(*args, domain.CubeAction)
	}
	return nil
}

// appendMatchLevelClause writes ONE subquery over the moves that reach a
// position, so every condition about the match — the two players and the seat
// of the one who decided, the tournament, the round, the PR — holds of the same
// match and the same move. Separate subqueries would let `pl"A" op"B"` be
// satisfied by A's match against C and a match of B against D.
func (s *SearchStore) appendMatchLevelClause(ctx context.Context, scope string, f domain.SearchFilters, prMissing *prOfMissing, aliases storage.AliasMap, where *strings.Builder, args *[]any) error {
	player, seatOnly := searchfilter.PlayerSpec(f.PlayerFilter)
	opponent := ""
	if f.OpponentFilter != "" {
		opponent = searchfilter.QuotedName(f.OpponentFilter, "op")
	}
	tournament := ""
	if f.TournamentNameFilter != "" {
		tournament = searchfilter.QuotedName(f.TournamentNameFilter, "tn")
	}
	rounds := domain.SplitFilterList(f.RoundFilter)
	if player == "" && opponent == "" && tournament == "" && len(rounds) == 0 && f.PlayerPRFilter == "" && f.MatchLengthFilter == "" {
		return nil
	}

	var cond strings.Builder
	var condArgs []any
	who, whoArgs := s.playerSeatCond(player, opponent, seatOnly, aliases)
	cond.WriteString(who)
	condArgs = append(condArgs, whoArgs...)

	like := s.DB.ILike()
	name := func(col string) string { return col + " " + like + " ?" + likeEscape }
	pat := searchfilter.NameLikePattern

	if tournament != "" {
		tTenant, tArgs := s.DB.TenantFilter("t", scope)
		cond.WriteString(" AND mt.tournament_id IN (SELECT t.id FROM tournament t WHERE " + tTenant + " AND " + name("t.name") + ")")
		condArgs = append(condArgs, tArgs...)
		condArgs = append(condArgs, pat(tournament))
	}

	if len(rounds) > 0 {
		parts := make([]string, len(rounds))
		for i, r := range rounds {
			parts[i] = name("mt.round")
			condArgs = append(condArgs, pat(r))
		}
		cond.WriteString(" AND (" + strings.Join(parts, " OR ") + ")")
	}

	if f.MatchLengthFilter != "" {
		// `ml:7` reads like the other counts once its colon is dropped. The
		// length is the match's: position.match_length is never written.
		expr := strings.Replace(f.MatchLengthFilter, "ml:", "ml", 1)
		lo, hi, hasLo, hasHi := searchfilter.ParseIntFilterExpr(expr, "ml")
		if !hasLo && !hasHi {
			cond.WriteString(" AND 0=1")
		}
		searchfilter.AppendIntRangeSQL("mt.match_length", lo, hi, hasLo, hasHi, &cond, &condArgs)
		// A side never stands farther away than the match is long: an away bound past
		// the longest match admitted keeps nothing, which no index of either side
		// tells without reading every position of one of them.
		if hasHi && awayBeyond(f, hi) {
			where.WriteString(" AND 0=1")
			return nil
		}
	}

	if f.PlayerPRFilter != "" {
		lo, hi, hasLo, hasHi := searchfilter.ParseFloatFilterExpr(f.PlayerPRFilter, "pr")
		if !hasLo && !hasHi {
			cond.WriteString(" AND 0=1")
		} else {
			// PR is stored per match and per seat; the seat is the one of the
			// move's player. A NULL PR fails every comparison, so it drops out.
			msTenant, msArgs := s.DB.TenantFilter("ms", scope)
			cond.WriteString(" AND (EXISTS (SELECT 1 FROM match_stats ms WHERE " + msTenant +
				" AND ms.match_id = mt.id AND ms.seat = (CASE WHEN mv.player = 1 THEN 1 ELSE 2 END)")
			condArgs = append(condArgs, msArgs...)
			switch {
			case hasLo && hasHi && lo == hi:
				cond.WriteString(" AND ms.pr = ?")
				condArgs = append(condArgs, lo)
			case hasLo && hasHi:
				cond.WriteString(" AND ms.pr BETWEEN ? AND ?")
				condArgs = append(condArgs, math.Min(lo, hi), math.Max(lo, hi))
			case hasLo:
				cond.WriteString(" AND ms.pr >= ?")
				condArgs = append(condArgs, lo)
			default:
				cond.WriteString(" AND ms.pr <= ?")
				condArgs = append(condArgs, hi)
			}
			cond.WriteString(")")
			// Matches the table lacks, measured on the fly by a reader that
			// could not fill it (prOfMissingMatches).
			if prMissing != nil {
				for _, side := range []struct {
					seat string
					ids  []int64
				}{{"mv.player = 1", prMissing.seat1}, {"mv.player <> 1", prMissing.seat2}} {
					if len(side.ids) > 0 {
						cond.WriteString(" OR (" + side.seat + " AND mt.id IN (" + Placeholders(len(side.ids)) + "))")
						condArgs = append(condArgs, int64Args(side.ids)...)
					}
				}
			}
			cond.WriteString(")")
		}
	}

	// The match-level side is read from its games; the away filters, said of the
	// game, keep the moves read to the games that can hold a position they admit.
	awayGames, awayArgs := awayGameCond(f)
	cond.WriteString(awayGames)
	condArgs = append(condArgs, awayArgs...)

	mtTenant, mtArgs := s.DB.TenantFilter("mt", scope)
	joined := " FROM move mv" +
		" JOIN game g ON mv.game_id = g.id" +
		" JOIN match mt ON g.match_id = mt.id" +
		" WHERE " + mtTenant + cond.String()
	sub := "SELECT mv.position_id" + joined
	subArgs := append(append([]any{}, mtArgs...), condArgs...)
	probe, _ := ctx.Value(matchProbeKey{}).(*matchProbe)
	check := " AND EXISTS (SELECT 1" + joined + " AND mv.position_id = p.id LIMIT 1 OFFSET 0)"
	if strings.Contains(cond.String(), "mv.") || narrowLimit.Load() < 0 {
		return s.narrowToIDs(ctx, sub, subArgs, where, args, func() {
			clause := " AND p.id IN (" + sub + ")"
			probe.restOf(clause, len(*args), len(subArgs), check, subArgs)
			where.WriteString(clause)
			*args = append(*args, subArgs...)
		})
	}
	// Heavy, the filter is checked position by position in the walk in id order, through the
	// moves of each position: the predicate itself, never the list of games, which as a
	// constant costs the backend tens of MB to plan and as a parameter a linear search per
	// move. Whether it is heavy is known from the games, read only up to where the walk wins.
	readLimit := matchSortLimit/movesPerGame + 1
	if narrowLimit.Load() == 0 {
		// Always walked: only whether no game matches is needed.
		readLimit = 1
	}
	games, err := s.readIDList(ctx, `SELECT g.id FROM game g JOIN match mt ON g.match_id = mt.id WHERE `+mtTenant+cond.String(), subArgs, readLimit)
	if err != nil {
		return err
	}
	if len(games) == 0 {
		where.WriteString(" AND 0=1")
		return nil
	}
	if narrowLimit.Load() == 0 || len(games)*movesPerGame > matchSortLimit {
		probe.restOf(check, len(*args), len(subArgs), check, subArgs)
		where.WriteString(check)
		*args = append(*args, subArgs...)
		return nil
	}
	listGames, listArgs := s.DB.IDsIn("game_id", games)
	sub = "SELECT position_id FROM move WHERE " + listGames
	// Too long for a list but not common enough to trust the walk, grouped at the end of the
	// tenant it would cross everything: the moves are read from the index and sorted once,
	// OFFSET keeping the planner from probing them position by position.
	sorted := func() {
		clause := " AND p.id IN (" + sub + " LIMIT 2147483647 OFFSET 0)"
		if probe != nil {
			probe.offer(s, clause, len(*args), len(listArgs), games)
		}
		probe.restOf(clause, len(*args), len(listArgs), check, subArgs)
		where.WriteString(clause)
		*args = append(*args, listArgs...)
	}
	return s.narrowWithin(ctx, int(matchListLimit.Load()), sub, listArgs, where, args, sorted)
}

// matchProbe is the other writing of a match-level filter whose moves are
// read and sorted for the query: a check of each position against its own
// moves. It costs nothing to prepare and stops with the window, where the
// sorted moves are read whole by every statement; but it walks the tenant in
// id order, to its end when another filter of the search is rare. So it is
// only asked of a bounded walk (probeMatchWalk), and the sorted moves answer
// when that walk comes short.
type matchProbe struct {
	// sorted is the clause as the search writes it, its n arguments at
	// index at of the search's.
	sorted string
	at, n  int
	// check is the clause of the walk. It binds nothing.
	check string
	// clause is the match-level clause as written, whatever its form but a
	// list, its cn arguments at index cat; restCheck is the same filter as a
	// check of one position, binding restArgs.
	clause    string
	cat, cn   int
	restCheck string
	restArgs  []any
}

func (m *matchProbe) restOf(clause string, at, n int, check string, checkArgs []any) {
	if m == nil {
		return
	}
	m.clause, m.cat, m.cn = clause, at, n
	m.restCheck, m.restArgs = check, append([]any{}, checkArgs...)
}

// rest returns the search's clause and arguments without the match-level
// clause, and the check that puts it back position by position; nil when the
// search writes no such clause.
func (m *matchProbe) rest(where string, args []any) *matchRest {
	if m.clause == "" || !strings.Contains(where, m.clause) {
		return nil
	}
	return &matchRest{
		where:     strings.Replace(where, m.clause, "", 1),
		args:      append(append([]any{}, args[:m.cat]...), args[m.cat+m.cn:]...),
		check:     m.restCheck,
		checkArgs: m.restArgs,
	}
}

// matchRest is a search's WHERE clause without its match-level filter, for
// probeMatchRest.
type matchRest struct {
	where     string
	args      []any
	check     string
	checkArgs []any
}

type matchProbeKey struct{}

// idListInliner is implemented by an Execer that writes a list of ids in the
// statement as one constant, which its planner hashes: bound as a parameter,
// the list is searched from end to end for every move checked.
type idListInliner interface {
	InlineIDs(expr string, ids []string) string
}

func (m *matchProbe) offer(s *SearchStore, sorted string, at, n int, games []string) {
	in, ok := s.DB.(idListInliner)
	if !ok || !matchProbes.Load() {
		return
	}
	m.sorted, m.at, m.n = sorted, at, n
	// LIMIT keeps the check a read of one position's moves: without it the planner may turn it
	// into a join, and read the moves of every game for the rows of a bounded walk.
	m.check = " AND EXISTS (SELECT 1 FROM move mv WHERE mv.position_id = p.id AND " + in.InlineIDs("mv.game_id", games) + " LIMIT 1 OFFSET 0)"
}

// walked returns the search's clause and arguments with the check in place of
// the sorted moves, nil when the search sorts none.
func (m *matchProbe) walked(where string, args []any) *matchWalk {
	if m.sorted == "" {
		return nil
	}
	return &matchWalk{
		where: strings.Replace(where, m.sorted, m.check, 1),
		args:  append(append([]any{}, args[:m.at]...), args[m.at+m.n:]...),
		check: m.check,
	}
}

// matchWalk is a search's WHERE clause written for a bounded walk.
type matchWalk struct {
	where string
	args  []any
	check string
}

// matchProbes: atomic so a test can turn the checks off (SetMatchProbes)
// while other searches run.
var matchProbes atomic.Bool

func init() {
	matchProbes.Store(true)
	matchListLimit.Store(30000)
}

// SetMatchProbes turns the walk of a match-level filter on or off and returns
// a func restoring the previous state. For tests only: both ways of reading
// the filter are compared.
func SetMatchProbes(on bool) (restore func()) {
	old := matchProbes.Swap(on)
	return func() { matchProbes.Store(old) }
}

// SetMatchListLimit sets matchListLimit and returns a func restoring the
// previous one. For tests only: a single match then has too many moves for a
// list.
func SetMatchListLimit(n int) (restore func()) {
	old := matchListLimit.Swap(int64(n))
	return func() { matchListLimit.Store(old) }
}

// matchListLimit is how many moves a match-level filter may name by literal list.
// Atomic so a test can move it (SetMatchListLimit) while other searches run.
var matchListLimit atomic.Int64

// matchSortLimit is how many it may read and sort for one query, about 200 ms: above it the
// filter is taken as common and the walk as meeting it soon. movesPerGame is a mean of real
// matches, for an estimate.
const (
	matchSortLimit = 1000000
	movesPerGame   = 55
)

// playerSeatCond writes the " AND (...)" condition on the two players of the
// match a move belongs to (mt) and, with a seat, on who took the decision (mv).
// It is shared by the match-level clause and by the encounter count, so that
// `n>3 pl"A"` counts the occasions A met the position, not everyone's.
func (s *SearchStore) playerSeatCond(player, opponent string, seatOnly bool, aliases storage.AliasMap) (string, []any) {
	if player == "" && opponent == "" {
		return "", nil
	}
	like := s.DB.ILike()
	name := func(col string) string { return col + " " + like + " ?" + likeEscape }
	pat := searchfilter.NameLikePattern
	var cond strings.Builder
	var condArgs []any

	// person writes "col matches one of who's spellings": an aliased player is
	// every name the alias table gives them.
	person := func(col, who string) (string, []any) {
		group := aliases.Group(who)
		if len(group) == 0 {
			group = []string{who}
		}
		parts := make([]string, len(group))
		vals := make([]any, len(group))
		for i, n := range group {
			parts[i] = name(col)
			vals[i] = pat(n)
		}
		return "(" + strings.Join(parts, " OR ") + ")", vals
	}

	// Who sat where. a is the named player, b the opponent; the seat of the
	// player who took the decision is move.player (1 = player1, -1 = player2).
	switch {
	case player != "" && opponent != "":
		p1, a1 := person("mt.player1_name", player)
		o2, b2 := person("mt.player2_name", opponent)
		p2, a2 := person("mt.player2_name", player)
		o1, b1 := person("mt.player1_name", opponent)
		seat1 := "(" + p1 + " AND " + o2 + ")"
		seat2 := "(" + p2 + " AND " + o1 + ")"
		if seatOnly {
			seat1 = "(mv.player = 1 AND " + seat1 + ")"
			seat2 = "(mv.player = -1 AND " + seat2 + ")"
		}
		cond.WriteString(" AND (" + seat1 + " OR " + seat2 + ")")
		condArgs = append(condArgs, a1...)
		condArgs = append(condArgs, b2...)
		condArgs = append(condArgs, a2...)
		condArgs = append(condArgs, b1...)
	case player != "" && seatOnly:
		p1, a1 := person("mt.player1_name", player)
		p2, a2 := person("mt.player2_name", player)
		cond.WriteString(" AND ((mv.player = 1 AND " + p1 + ") OR (mv.player = -1 AND " + p2 + "))")
		condArgs = append(condArgs, a1...)
		condArgs = append(condArgs, a2...)
	case player != "" || opponent != "":
		who := player
		if who == "" {
			who = opponent
		}
		p1, a1 := person("mt.player1_name", who)
		p2, a2 := person("mt.player2_name", who)
		cond.WriteString(" AND (" + p1 + " OR " + p2 + ")")
		condArgs = append(condArgs, a1...)
		condArgs = append(condArgs, a2...)
	}
	return cond.String(), condArgs
}

// EncounterCountSQL returns the expression counting how many times the
// position p was met: the move rows that reach it, each one an occurrence.
// With a player or opponent filter only the occasions that player decided (or
// met that opponent) count.
func (s *SearchStore) encounterCountSQL(scope string, f domain.SearchFilters, aliases storage.AliasMap) (string, []any) {
	player, seatOnly := searchfilter.PlayerSpec(f.PlayerFilter)
	opponent := ""
	if f.OpponentFilter != "" {
		opponent = searchfilter.QuotedName(f.OpponentFilter, "op")
	}
	who, whoArgs := s.playerSeatCond(player, opponent, seatOnly, aliases)
	if who == "" {
		return "(SELECT COUNT(*) FROM move mv WHERE mv.position_id = p.id)", nil
	}
	mtTenant, mtArgs := s.DB.TenantFilter("mt", scope)
	return "(SELECT COUNT(*) FROM move mv JOIN game g ON mv.game_id = g.id JOIN match mt ON g.match_id = mt.id" +
		" WHERE mv.position_id = p.id AND " + mtTenant + who + ")", append(mtArgs, whoArgs...)
}

// appendProvenanceClause writes the `ad:` filter on the analysis row's
// engine and depth columns. The values are engines (a prefix of the engine
// label, so `gammonnet` finds "gammonNet v1.2.1") and depths (the rank of
// domain.AnalysisDepthRank: `3ply` is 3, `3ply+` at least 3, `book` the
// opening book, `rollout` every XG Roller and rollout). One engine and one depth must hold, each among its
// own alternatives.
func (s *SearchStore) appendProvenanceClause(scope string, f domain.SearchFilters, where *strings.Builder, args *[]any) {
	values := domain.SplitFilterList(f.AnalysisProvenanceFilter)
	if len(values) == 0 {
		return
	}
	var engines, depths []string
	var engineArgs, depthArgs []any
	for _, v := range values {
		v = strings.ToLower(v)
		switch {
		case v == "book":
			depths = append(depths, "a.analysis_depth = ?")
			depthArgs = append(depthArgs, domain.DepthRankBook)
		case v == "rollout":
			depths = append(depths, "a.analysis_depth >= ?")
			depthArgs = append(depthArgs, domain.DepthRankXGRoller)
		case strings.HasSuffix(v, "ply") || strings.HasSuffix(v, "ply+"):
			n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(v, "+"), "ply"))
			if err != nil {
				depths = append(depths, "0=1")
				continue
			}
			op := "="
			if strings.HasSuffix(v, "+") {
				op = ">="
			}
			depths = append(depths, "a.analysis_depth "+op+" ?")
			depthArgs = append(depthArgs, n)
		default:
			engines = append(engines, "a.analysis_engine "+s.DB.ILike()+" ?"+likeEscape)
			engineArgs = append(engineArgs, searchfilter.NameLikePattern(v)+"%")
		}
	}
	aTenant, aArgs := s.DB.TenantFilter("a", scope)
	where.WriteString(" AND EXISTS (SELECT 1 FROM analysis a WHERE " + aTenant + " AND a.position_id = p.id")
	*args = append(*args, aArgs...)
	if len(engines) > 0 {
		where.WriteString(" AND (" + strings.Join(engines, " OR ") + ")")
		*args = append(*args, engineArgs...)
	}
	if len(depths) > 0 {
		where.WriteString(" AND (" + strings.Join(depths, " OR ") + ")")
		*args = append(*args, depthArgs...)
	}
	where.WriteString(")")
}

// prOfMissing lists, per seat, the matches absent from match_stats whose PR
// satisfies the `pr` filter.
type prOfMissing struct{ seat1, seat2 []int64 }

// prOfMissingMatches makes match_stats complete before the `pr` filter reads
// it. A connection that cannot write measures the missing matches instead,
// from their decisions, and returns those that pass; nil means the table
// answers alone.
func (s *SearchStore) prOfMissingMatches(ctx context.Context, scope, filter string) (*prOfMissing, error) {
	st := &StatsStore{DB: s.DB}
	if !RefusesWrites(ctx, s.DB) {
		_, err := st.FillMatchStats(ctx, scope, nil)
		return nil, err
	}
	ids, err := st.MissingMatchStats(ctx, scope)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	lo, hi, hasLo, hasHi := searchfilter.ParseFloatFilterExpr(filter, "pr")
	if !hasLo && !hasHi {
		return nil, nil
	}
	settings, err := librarySettings(ctx, s.DB, scope)
	if err != nil {
		return nil, err
	}
	rows, err := st.computeMatchStatsRows(ctx, s.DB, scope, ids, settings)
	if err != nil {
		return nil, err
	}
	out := &prOfMissing{}
	for _, r := range rows {
		// The table stores NULL for a seat without decisions, which no
		// comparison accepts.
		if r.Decisions == 0 {
			continue
		}
		var ok bool
		switch {
		case hasLo && hasHi && lo == hi:
			ok = r.PR == lo
		case hasLo && hasHi:
			ok = r.PR >= math.Min(lo, hi) && r.PR <= math.Max(lo, hi)
		case hasLo:
			ok = r.PR >= lo
		default:
			ok = r.PR <= hi
		}
		if !ok {
			continue
		}
		if r.Seat == 1 {
			out.seat1 = append(out.seat1, r.MatchID)
		} else {
			out.seat2 = append(out.seat2, r.MatchID)
		}
	}
	return out, nil
}

// awayBeyond tells that an away filter of f asks for a side farther away than
// length points: no position of a match that long has it.
func awayBeyond(f domain.SearchFilters, length int) bool {
	for _, side := range []struct{ tok, prefix string }{{f.AwayFilter, "aw"}, {f.OpponentAwayFilter, "AW"}} {
		if side.tok == "" {
			continue
		}
		if lo, _, _, none := domain.AwayStoredRange(side.tok, side.prefix); !none && lo > length {
			return true
		}
	}
	return false
}

// awayGameCond renders the away filters of f on the score a game starts on,
// " AND (…)" or "" without them. A game's score holds for every move of it, and
// a position played in a game carries the game's two distances to victory, the
// player on roll's first: its stored scores are the distances to the length of
// the match from the game's initial scores, one way or the other, a distance of
// one stored as either Crawford sentinel. So a game whose two distances meet the
// filters neither way holds no position they admit, and its moves need not be
// read. The filters stay on the position: the condition only narrows the games.
// An edit in place keeps that true: GuardPlayedScore.
// A game whose score or length is unknown, or whose score is past its
// length, is kept.
func awayGameCond(f domain.SearchFilters) (string, []any) {
	if f.AwayFilter == "" && f.OpponentAwayFilter == "" {
		return "", nil
	}
	type bounds struct {
		lo, hi int
		hasHi  bool
	}
	var sides [2]*bounds
	for i, side := range []struct{ tok, prefix string }{{f.AwayFilter, "aw"}, {f.OpponentAwayFilter, "AW"}} {
		if side.tok == "" {
			continue
		}
		lo, hi, hasLo, hasHi, ok := domain.AwayFilterBounds(side.tok, side.prefix)
		if !ok {
			// A malformed token admits nothing; appendAwayClauses says so.
			return "", nil
		}
		// Both sentinels are one point away, and no side is nearer.
		if !hasLo || lo < 1 {
			lo = 1
		}
		sides[i] = &bounds{lo, hi, hasHi}
	}
	distance := func(seat string) string { return "(mt.match_length - g.initial_score_" + seat + ")" }
	var b strings.Builder
	var args []any
	b.WriteString(" AND (g.initial_score_1 IS NULL OR g.initial_score_2 IS NULL OR mt.match_length IS NULL")
	// A score at or past the length gives no distance: the importer stored
	// whatever the file said, so the game is kept and the position decides.
	b.WriteString(" OR (mt.match_length > 0 AND (g.initial_score_1 >= mt.match_length OR g.initial_score_2 >= mt.match_length))")
	for _, seats := range [2][2]string{{"1", "2"}, {"2", "1"}} {
		b.WriteString(" OR (1=1")
		for i, side := range sides {
			if side != nil {
				searchfilter.AppendIntRangeSQL(distance(seats[i]), side.lo, side.hi, true, side.hasHi, &b, &args)
			}
		}
		b.WriteString(")")
	}
	b.WriteString(")")
	return b.String(), args
}
