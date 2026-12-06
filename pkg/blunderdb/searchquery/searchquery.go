// Package searchquery is the Go side of blunderDB's search grammar: the one
// that turns `s cube p>30 E>0.05` into a domain.SearchFilters, and back.
//
// It makes every token form of the command bar reachable from the CLI and
// `/v1`. It is the second reader of one grammar, not a second grammar.
// [Parse] is a line-for-line port of `parseSearchTokens` in
// frontend/src/services/searchFilterService.js, and both are held to
// testdata/search_query_corpus.json — the same arrangement testdata/
// xgid_corpus.json imposes on the two XGID decoders. A case added on either
// side fails the other until both agree.
//
// # What the fields hold
//
// Deliberately, the string filters keep the token whole — SearchText is
// `t"blunder"`, not `blunder`; MovePatternFilter is `m"13/11"`. That is the
// shape the storage backends already parse (searchfilter.ParseSearchTextKeywords,
// searchfilter.AnalysisMatchesMovePattern, searchfilter.PlayerSpec), and the
// shape the frontend has always sent. Format is the exact inverse, so
// Parse(Format(f)) == f for every filter this grammar can express.
//
// # Why the frontend still has its own parser
//
// Not a Wails binding: the command bar parses on every keystroke for
// autocompletion, and the frontend's vitest/Playwright suites run with no Go
// process. Not generated from the corpus either: the corpus states what the
// grammar must do on its cases, not on everything else. Two hand-written
// implementations, kept honest by the corpus.
//
// # What it cannot express
//
// Four fields of domain.SearchFilters have no token, by nature rather than by
// omission, and searchquery_parity_test.go pins the list:
//
//   - Filter and ExcludeFilter are board positions — the checkers themselves,
//     which the user draws rather than types.
//   - RestrictToPositionIDs is an internal narrowing (search inside a result
//     set), not a user-facing filter.
//   - Sort is set by the caller, not by the query text; adding a token here
//     alone would fork the grammar the corpus exists to keep single.
package searchquery

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/reach"
)

// DiagKind classifies what [Parse] wants to say about a token.
type DiagKind string

const (
	// DiagUnknown marks a token no rule claimed. The token is ignored — a
	// search is a filter, and an unreadable filter that silently narrows
	// nothing is friendlier than a refused query — but the caller can surface
	// it, and `blunderdb search --query` does.
	DiagUnknown DiagKind = "unknown"
	// DiagNoEffect marks a token that is understood but cannot act here: `x`
	// switches on the exclusion structure, and the structure itself is a board
	// the GUI holds, so a text query carries the switch and nothing to switch on.
	DiagNoEffect DiagKind = "no-effect"
	// DiagRefused marks a token that is understood and must not run: a form
	// the grammar no longer serves. Unlike an unknown token it is never
	// skipped, for running the query without it would answer another one.
	DiagRefused DiagKind = "refused"
)

// ErrRefused is what a query carrying a refused form amounts to.
var ErrRefused = errors.New("refused query")

// ErrLikeUnranked refuses `like` anywhere but a ranked search: the relation
// orders its answer by a distance, and every other reader — a count, an
// unordered search, a living collection — would have to ignore the token and
// select the whole library.
//
// Each refusal of `like` heads its text with a code (like-unranked,
// like-starred; reach.ErrOrder's like-order) that the GUI reads to word it in
// the user's language: the English sentence after it may change, the code not.
var ErrLikeUnranked = fmt.Errorf("%w: like-unranked: `like` is served only by a ranked search (`s like…`); a count, an unordered search or a living collection cannot carry it", ErrRefused)

// ErrLikeStarred is the refusal of a starred `like` (`like*`, `like42<1*`).
var ErrLikeStarred = fmt.Errorf("%w: like-starred", ErrRefused)

// ParseChecked is Parse for a query a command carries rather than a person
// types: an unknown token or a refused one is an error, never a filter that
// quietly drops it and widens the result.
func ParseChecked(command string) (domain.SearchFilters, []Diag, error) {
	filters, diags := Parse(command)
	var unknown []string
	for _, d := range diags {
		if d.Kind == DiagUnknown {
			unknown = append(unknown, d.Token)
		}
	}
	if len(unknown) > 0 {
		return filters, diags, fmt.Errorf("unknown token(s) in the query: %s", strings.Join(unknown, ", "))
	}
	return filters, diags, Refusal(diags)
}

// Refusal is the error a query's diagnostics amount to, or nil: every refused
// token, named with what it would have had to mean.
func Refusal(diags []Diag) error {
	var msgs []string
	head := ErrRefused
	for _, d := range diags {
		if d.Kind == DiagRefused {
			msgs = append(msgs, d.String())
			if likeWidenedRe.MatchString(d.Token) {
				head = ErrLikeStarred
			}
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", head, strings.Join(msgs, "; "))
}

// A Diag reports one token [Parse] could not turn into a filter.
type Diag struct {
	Kind    DiagKind
	Token   string
	Message string
}

func (d Diag) String() string { return fmt.Sprintf("%s: %s", d.Token, d.Message) }

// Quoted filter values — pl"…" and pl!"…" (player), op"…" (opponent), tn"…"
// (tournament name), m"…" (move pattern) and t"…" (comment text) — may contain spaces, so they are lifted out of the command before it
// is split. Without that, `t"big win"` tears into `t"big` and `win"`, and the
// loose `win"` is then read as a win-rate filter: the query silently returns
// the wrong rows. Both quote styles are accepted, as in the JS.
var (
	quotedRe   = regexp.MustCompile(`(?:pl!?|op|tn|au|m|t)["'][^"']*["']`)
	exceptDice = regexp.MustCompile(`^xD[1-6][1-6]$`)
	maRe       = regexp.MustCompile(`^ma\d[^;]*$`)
	tnRe       = regexp.MustCompile(`^tn\d[^;]*$`)
	idRe       = regexp.MustCompile(`^id\d[^;]*$`)
	// Closed vocabularies, so the token names its value rather than quoting it:
	// `ph:race`, `co:user`. Repeatable, and joined the way the storage layer
	// expects — the same shape as the id lists above.
	phaseRe  = regexp.MustCompile(`^ph:[a-z]+$`)
	originRe = regexp.MustCompile(`^co:[a-z]+$`)
	typeRe   = regexp.MustCompile(`^gt:[a-z-]+$`)
	// `like`, `like42`, `like<1`, `like42<2` — the one token that RANKS.
	// Matched by shape rather than by prefix, for the reason `n` is: a prefix
	// rule would claim any word starting with "like" and turn a typo into a
	// silent reordering of the result.
	likeRe = regexp.MustCompile(`^like(\d+)?(?:<(\d+))?$`)
	// The widened form a starred `like` once had, still written in saved
	// searches. It is recognised so it can be refused: unknown, it would be
	// skipped and the search would run unranked over the whole library.
	likeWidenedRe = regexp.MustCompile(`^like(\d+)?(?:<(\d+))?\*$`)
	// n>3, n<10, n3,5 or a bare n4 ("exactly four").
	encounterRe = regexp.MustCompile(`^n(?:[<>]\d+|\d+(?:,\d+)?)$`)
	// A tag names itself: `#prime`. No letter prefix, so nothing else can
	// claim it and it needs no place in the precedence above. The
	// pattern is domain.tagPattern anchored — one '#', then anything that is
	// neither whitespace nor another '#', nor the ';' a list is joined with.
	tagRe     = regexp.MustCompile(`^#[^\s#;]+$`)
	moveErrRe = regexp.MustCompile(`^E\d`)
	// `tm>30`, `tm<5`, `tm5,20`: the time the player took over the decision, in
	// seconds, in the grammar of `E`. Matched by shape: `tm` starts like `tn`
	// and `t"…"`, and a typo must not become a silent filter.
	// `mg>100`, `mg<20`, `mg20,60`: the margin between the best choice and
	// the next, in millipoints, in the grammar of `pr`. Matched by shape: `m`
	// opens a quoted move pattern, and a typo must not become a silent filter.
	marginRe       = regexp.MustCompile(`^mg(?:[<>]\d+(?:\.\d+)?|\d+(?:\.\d+)?,\d+(?:\.\d+)?)$`)
	decisionTimeRe = regexp.MustCompile(`^tm(?:[<>]\d+(?:\.\d+)?|\d+(?:\.\d+)?(?:,\d+(?:\.\d+)?)?)$`)
	// Match-level tokens. `ml:7`, `ml:5,9`, `ml>5`, `ml<9`: the length of the
	// match. `md:YYYY-MM..YYYY-MM`, `md:YYYY`, `md>YYYY-MM`, `md<YYYY-MM`: its
	// date, each bound a year, a month or a day. `pr>8`, `pr<5`, `pr4,9`: the
	// PR of the match for the player who took the decision. `rd:3`: the round.
	// `aw:4`, `aw:2,5`, `aw<5`, `aw>3`: how many points the player still needs,
	// in the grammar of `ml`; `AW` the same for the opponent. All matched by
	// shape: `md`, `ml`, `pr` and `rd` start like tokens that take a bare
	// prefix, and a typo must not become a silent filter.
	matchLenRe  = regexp.MustCompile(`^ml(?::\d+(?:,\d+)?|[<>]\d+)$`)
	awayRe      = regexp.MustCompile(`^aw(?::\d+(?:,\d+)?|[<>]\d+)$`)
	oppAwayRe   = regexp.MustCompile(`^AW(?::\d+(?:,\d+)?|[<>]\d+)$`)
	matchDateRe = regexp.MustCompile(`^md(?::` + dateBound + `(?:\.\.` + dateBound + `)?|[<>]` + dateBound + `)$`)
	prRe        = regexp.MustCompile(`^pr(?:[<>]\d+(?:\.\d+)?|\d+(?:\.\d+)?,\d+(?:\.\d+)?)$`)
	roundRe     = regexp.MustCompile(`^rd:[^\s"';]+$`)
	// `ad:xg`, `ad:3ply`, `ad:3ply+`, `ad:book`, `ad:rollout`: who analysed the
	// position and how deep. Any case, kept lower-case.
	provenanceRe = regexp.MustCompile(`^(?i:ad:(?:[a-z][a-z0-9]*|\d+ply\+?))$`)
)

// crawfordState reads the `cr` (the Crawford game) and `pcr` (the games after
// it) tokens. Both at once is contradictory rather than ambiguous: nothing
// matches, the honest answer.
func crawfordState(crawford, after bool) string {
	switch {
	case crawford && after:
		return domain.CrawfordNone
	case crawford:
		return domain.CrawfordGame
	case after:
		return domain.CrawfordAfter
	}
	return ""
}

// parseMatchLevel claims the match-level tokens, each matched by its shape,
// so none can take a token another rule wants.
func parseMatchLevel(f *domain.SearchFilters, first func(func(string) bool) string) {
	shaped := func(re *regexp.Regexp) string { return first(re.MatchString) }
	f.PlayerPRFilter = shaped(prRe)
	f.MatchLengthFilter = shaped(matchLenRe)
	f.AwayFilter = shaped(awayRe)
	f.OpponentAwayFilter = shaped(oppAwayRe)
	f.MatchDateFilter = shaped(matchDateRe)
}

// dateBound is a year, a month or a day: YYYY, YYYY-MM, YYYY-MM-DD (`/` as the
// separator is read too).
const dateBound = `\d{4}(?:[-/]\d{2}(?:[-/]\d{2})?)?`

// quotedTag reports whether tok is a tag whose quote characters are plain
// apostrophes: no double quote, and nothing that, lower-cased as a tag is,
// would open a quoted value (`#M”` is the tag `#m”`, not a move pattern).
func quotedTag(tok string) bool {
	return tagRe.MatchString(tok) && !strings.Contains(tok, `"`)
}

// StripQuoted blanks out the quoted regions of a command so a whitespace split
// cannot tear a multi-word value apart. Exported because the same treatment is
// needed by anything that wants the command's bare tokens.
func StripQuoted(s string) string { return quotedRe.ReplaceAllString(s, " ") }

// Tokenize splits a search command into its filter tokens, dropping the leading
// verb (`s` or `ss`) and the quoted regions. A command that is only the verb
// yields no tokens.
func Tokenize(command string) []string {
	cmd := strings.TrimSpace(command)
	switch cmd {
	case "", "s", "ss":
		return nil
	}
	if rest, ok := strings.CutPrefix(cmd, "ss "); ok {
		cmd = rest
	} else if rest, ok := strings.CutPrefix(cmd, "s "); ok {
		cmd = rest
	}
	return strings.Fields(StripQuoted(cmd))
}

// Living resolves the saved query of a LIVING collection through the same
// parser the command bar runs, so a saved filter can never mean something a
// typed query would not. living is false for a hand-made list (blank query).
// A query that has become unreadable — a token removed by a later version —
// is an error rather than the whole library: silently widening is the one
// failure a saved filter must not have. So is a refused form, and `like`: a
// collection is a set, and the relation is only served as a ranking.
func Living(collectionID int64, query string) (filters domain.SearchFilters, living bool, err error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return domain.SearchFilters{}, false, nil
	}
	filters, diags := Parse(query)
	for _, diag := range diags {
		if diag.Kind == DiagUnknown {
			return domain.SearchFilters{}, false, fmt.Errorf("collection %d: its filter carries a token this version does not know: %s", collectionID, diag.Token)
		}
	}
	if err := Refusal(diags); err != nil {
		return domain.SearchFilters{}, false, fmt.Errorf("collection %d: %w", collectionID, err)
	}
	if filters.LikeFilter {
		return domain.SearchFilters{}, false, fmt.Errorf("collection %d: %w", collectionID, ErrLikeUnranked)
	}
	return filters, true, nil
}

// Parse reads a search command — `s cube p>30`, `ss t"blunder"`, or the bare
// token list — into the filters it denotes, plus a diagnostic per token no rule
// claimed. It never fails: an unreadable token is reported and skipped.
//
// It is a port of parseSearchTokens (searchFilterService.js) and is held to the
// same corpus; see the package doc.
func Parse(command string) (domain.SearchFilters, []Diag) {
	tokens := Tokenize(command)
	// A token still holding a quote is the debris of an unterminated or
	// stray quoted value. No rule claims it, for Format could not write it
	// back without it opening a quoted value of its own. A tag is the
	// exception: its apostrophe (`#don't`) is part of the word, and a comment
	// can carry it. The caller still hears of the dropped token as DiagUnknown;
	// the JS reader reports none, the command bar having nowhere to show it.
	ruleTokens := make([]string, len(tokens))
	var quotedTags []int
	for i, tok := range tokens {
		switch {
		case !strings.ContainsAny(tok, `"'`):
			ruleTokens[i] = tok
		case quotedTag(tok):
			ruleTokens[i] = tok
			quotedTags = append(quotedTags, i)
		}
	}
	// Format writes the tags last and lower-cased, side by side: if that run
	// would open a quoted value, none of them is kept.
	var run []string
	for _, i := range quotedTags {
		run = append(run, tokens[i])
	}
	if quotedRe.MatchString(strings.ToLower(strings.Join(run, " "))) {
		for _, i := range quotedTags {
			ruleTokens[i] = ""
		}
	}
	var f domain.SearchFilters
	claimed := make([]bool, len(tokens))

	has := func(want string) bool {
		found := false
		for i, tok := range ruleTokens {
			if tok == want {
				claimed[i] = true
				found = true
			}
		}
		return found
	}
	// first returns the first token satisfying pred, marking it claimed. The
	// JS uses Array.prototype.find, so a repeated numeric filter keeps its
	// first occurrence; repeating one is a user error either way.
	first := func(pred func(string) bool) string {
		for i, tok := range ruleTokens {
			if pred(tok) {
				claimed[i] = true
				return tok
			}
		}
		return ""
	}
	all := func(pred func(string) bool) []string {
		var out []string
		for i, tok := range ruleTokens {
			if pred(tok) {
				claimed[i] = true
				out = append(out, tok)
			}
		}
		return out
	}
	prefix := func(p string) func(string) bool {
		return func(s string) bool { return strings.HasPrefix(s, p) }
	}

	// Board-level toggles. `cube`/`score` keep their historical abbreviations.
	f.IncludeCube = has("cube") || has("cu") || has("c") || has("cub")
	f.IncludeScore = has("score") || has("sco") || has("sc") || has("s")
	f.NoContactFilter = has("nc")
	f.DecisionTypeFilter = has("d")
	// `dr` (a take/pass response) and `dd` (double or no double) narrow the
	// cube decisions; the command bar writes them after `d`. Asking for both
	// reads as the response, as the frontend does.
	dResponse, dDouble := has("dr"), has("dd")
	switch {
	case dResponse:
		f.CubeResponseFilter = "takepass"
	case dDouble:
		f.CubeResponseFilter = "double"
	}
	// `D` matches the board's dice, `D1` only the first die.
	dBoth, dFirst := has("D"), has("D1")
	f.DiceRollFilter = dBoth || dFirst
	f.DiceRollMode = "both"
	if dFirst {
		f.DiceRollMode = "first"
	}
	f.MirrorFilter = has("M")
	f.IndividuallyImportedFilter = has("i")
	f.FlaggedFilter = has("fl")
	f.CrawfordFilter = crawfordState(has("cr"), has("pcr"))
	// Comment presence. Asking for both is contradictory rather than ambiguous;
	// "none" wins and the search comes back empty, which is the honest answer.
	switch {
	case has("xco"):
		f.CommentFilter = "none"
	case has("co"):
		f.CommentFilter = "has"
	}

	// `xD65` excludes the 6-5 roll (order-insensitive) and repeats; the values
	// travel to the backend as one ";"-separated string.
	var excluded []string
	for _, tok := range all(func(s string) bool { return exceptDice.MatchString(s) }) {
		excluded = append(excluded, tok[2:])
	}
	f.ExceptDiceFilter = strings.Join(excluded, ";")

	// Closed vocabularies, claimed BEFORE the numeric ranges: `ph:race` starts
	// with `p` and would otherwise be swallowed by the pip-count filter, the
	// way `pl"…"` once was.
	f.RoundFilter = joinValues(all(func(s string) bool { return roundRe.MatchString(s) }), 3)
	f.AnalysisProvenanceFilter = strings.ToLower(joinValues(all(func(s string) bool { return provenanceRe.MatchString(s) }), 3))
	f.GamePhaseFilter = joinValues(all(func(s string) bool { return phaseRe.MatchString(s) }), 3)
	f.CommentOriginFilter = joinValues(all(func(s string) bool { return originRe.MatchString(s) }), 3)
	f.GameTypeFilter = joinValues(all(func(s string) bool { return typeRe.MatchString(s) }), 3)
	// Tags keep their '#' (prefix length 0): it is what makes a tag legible
	// as a tag everywhere it is shown, and what the stored filter carries.
	// Several tags are several tokens, and they narrow together — see
	// domain.SearchFilters.TagFilter for why this one is AND where the two
	// above are OR.
	// Lower-cased here, as the frontend's own parser does and as
	// domain.ExtractTags does when it reads a comment: "#Prime" and "#prime"
	// are one tag, and a filter that kept the user's capitals would silently
	// match nothing.
	f.TagFilter = strings.ToLower(joinValues(all(func(s string) bool { return tagRe.MatchString(s) }), 0))

	// Numeric ranges. Each reads `x>n`, `x<n` or `xa,b`; the six count filters
	// below additionally accept a bare `x5`, which means exactly five.
	f.PipCountFilter = first(func(s string) bool {
		return strings.HasPrefix(s, "p") && !strings.HasPrefix(s, "pl") && !strings.HasPrefix(s, "ph") && !strings.HasPrefix(s, "pr") && s != "pcr"
	})
	parseMatchLevel(&f, first)
	f.WinRateFilter = first(prefix("w"))
	// `gt:holding` starts with `g` too, and `first` does not skip a claimed
	// token: without the exclusion a type search would also carry a
	// gammon-rate filter `gt:holding`, as `ph:`/`p` would.
	f.GammonRateFilter = first(func(s string) bool {
		return strings.HasPrefix(s, "g") && !strings.HasPrefix(s, "gt:")
	})
	f.BackgammonRateFilter = first(func(s string) bool {
		return strings.HasPrefix(s, "b") && !strings.HasPrefix(s, "bo") && !strings.HasPrefix(s, "bj")
	})
	f.Player2WinRateFilter = first(prefix("W"))
	f.Player2GammonRateFilter = first(prefix("G"))
	f.Player2BackgammonRateFilter = first(func(s string) bool {
		return strings.HasPrefix(s, "B") && !strings.HasPrefix(s, "BO") && !strings.HasPrefix(s, "BJ")
	})
	f.Player1CheckerOffFilter = exact(first(prefix("o")))
	f.Player2CheckerOffFilter = exact(first(prefix("O")))
	f.Player1BackCheckerFilter = exact(first(prefix("k")))
	f.Player2BackCheckerFilter = exact(first(prefix("K")))
	f.Player1CheckerInZoneFilter = exact(first(prefix("z")))
	f.Player2CheckerInZoneFilter = exact(first(prefix("Z")))
	f.Player1AbsolutePipCountFilter = first(prefix("P"))
	// `n` is matched by SHAPE, not by prefix: `nc` (no contact) starts with the
	// same letter, and so does any word a user mistypes. A prefix rule would
	// claim `nonsense` and turn a typo into a silent filter.
	f.EncounterFilter = exact(first(func(s string) bool { return encounterRe.MatchString(s) }))
	// `like` ranks; it is claimed here, among the shape-matched tokens, and
	// BEFORE the prefix rules below would have had a chance at it.
	if tok := first(func(s string) bool { return likeRe.MatchString(s) }); tok != "" {
		m := likeRe.FindStringSubmatch(tok)
		f.LikeFilter = true
		if m[1] != "" {
			id, _ := strconv.ParseInt(m[1], 10, 64)
			f.LikeTargetID = id
		}
		if m[2] != "" {
			f.LikeMaxDistance, _ = strconv.Atoi(m[2])
		}
	}
	var refused []Diag
	for _, tok := range all(func(s string) bool { return likeWidenedRe.MatchString(s) }) {
		refused = append(refused, Diag{
			Kind:  DiagRefused,
			Token: tok,
			Message: fmt.Sprintf("the starred `like` is no longer served: the neighbours are counted in plays, "+
				"with no wider class; write `like` or `like<n>`, n at most %d", reach.MaxOrder),
		})
	}
	f.EquityFilter = first(prefix("e"))
	f.DateFilter = first(prefix("T"))
	f.Player1OutfieldBlotFilter = first(prefix("bo"))
	f.Player2OutfieldBlotFilter = first(prefix("BO"))
	f.Player1JanBlotFilter = first(prefix("bj"))
	f.Player2JanBlotFilter = first(prefix("BJ"))
	f.MoveErrorFilter = first(func(s string) bool {
		return strings.HasPrefix(s, "E>") || strings.HasPrefix(s, "E<") || moveErrRe.MatchString(s)
	})

	f.DecisionTimeFilter = first(decisionTimeRe.MatchString)
	f.MarginFilter = first(marginRe.MatchString)

	// Repeatable id lists, joined the way the storage layer expects.
	f.MatchIDsFilter = joinValues(all(func(s string) bool { return maRe.MatchString(s) }), 2)
	f.TournamentIDsFilter = joinValues(all(func(s string) bool { return tnRe.MatchString(s) }), 2)
	f.PositionIDsFilter = joinValues(all(func(s string) bool { return idRe.MatchString(s) }), 2)

	// Quoted values are read off the raw command, not the split tokens, so a
	// name or a comment with spaces survives. The token is kept whole, wrapper
	// included: that is what the storage layer unwraps.
	raw := strings.TrimSpace(command)
	// One left-to-right scan, the first value of each kind: a value that
	// opens inside another one (`m"t'x"`) belongs to the outer one only.
	for _, q := range quotedRe.FindAllString(raw, -1) {
		switch {
		case strings.HasPrefix(q, "pl"):
			if f.PlayerFilter == "" {
				f.PlayerFilter = q
			}
		case strings.HasPrefix(q, "op"):
			if f.OpponentFilter == "" {
				f.OpponentFilter = q
			}
		case strings.HasPrefix(q, "tn"):
			if f.TournamentNameFilter == "" {
				f.TournamentNameFilter = q
			}
		case strings.HasPrefix(q, "au"):
			if f.CommentAuthorFilter == "" {
				f.CommentAuthorFilter = q
			}
		case strings.HasPrefix(q, "m"):
			if f.MovePatternFilter == "" {
				f.MovePatternFilter = q
			}
		default:
			if f.SearchText == "" {
				f.SearchText = q
			}
		}
	}

	diags := refused
	for i, tok := range tokens {
		if claimed[i] {
			continue
		}
		if tok == "x" {
			diags = append(diags, Diag{
				Kind:  DiagNoEffect,
				Token: tok,
				Message: "the exclusion structure is a board, not a token: `x` only switches on " +
					"a pattern the interface holds, so a text query has nothing to exclude",
			})
			continue
		}
		diags = append(diags, Diag{Kind: DiagUnknown, Token: tok, Message: "unknown filter token"})
	}
	return f, diags
}

// exact expands the bare form of a count filter (`o5`) into the range the
// backend compares against (`o5,5`). A token that already carries a bound or a
// range is left alone, and so is the empty string.
func exact(tok string) string {
	if tok == "" || strings.ContainsAny(tok, ",<>") {
		return tok
	}
	return tok + "," + tok[1:]
}

// joinValues strips the prefix of each token and joins the values with ";",
// which is how the storage layer reads an id list.
func joinValues(tokens []string, prefixLen int) string {
	if len(tokens) == 0 {
		return ""
	}
	values := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		values = append(values, tok[prefixLen:])
	}
	return strings.Join(values, ";")
}

// Format renders filters back into a search command. It is the inverse of
// [Parse] over everything the grammar can express (see the package doc for the
// four fields it cannot), so Parse(Format(f)) == f — the property
// searchquery_roundtrip_test.go checks against generated filter sets.
//
// The token order is fixed rather than incidental: flags first, then the
// numeric ranges in the order the search panel lists them, then the quoted
// values and the id lists. Two equal filter sets therefore format identically,
// which is what lets a saved search be compared, deduplicated, and diffed.
func Format(f domain.SearchFilters) string {
	parts := []string{"s"}
	add := func(tok string) {
		if tok != "" {
			parts = append(parts, tok)
		}
	}
	flag := func(on bool, tok string) {
		if on {
			parts = append(parts, tok)
		}
	}

	flag(f.IncludeCube, "cube")
	flag(f.IncludeScore, "score")
	flag(f.DecisionTypeFilter, "d")
	switch f.CubeResponseFilter {
	case "takepass":
		add("dr")
	case "double":
		add("dd")
	}
	if f.DiceRollFilter {
		if f.DiceRollMode == "first" {
			add("D1")
		} else {
			add("D")
		}
	}
	for _, roll := range strings.Split(f.ExceptDiceFilter, ";") {
		if roll != "" {
			add("xD" + roll)
		}
	}
	flag(f.NoContactFilter, "nc")
	if f.LikeFilter {
		tok := "like"
		if f.LikeTargetID > 0 {
			tok += strconv.FormatInt(f.LikeTargetID, 10)
		}
		if f.LikeMaxDistance > 0 {
			tok += "<" + strconv.Itoa(f.LikeMaxDistance)
		}
		add(tok)
	}
	flag(f.MirrorFilter, "M")
	flag(f.IndividuallyImportedFilter, "i")
	flag(f.FlaggedFilter, "fl")
	switch f.CommentFilter {
	case "has":
		add("co")
	case "none":
		add("xco")
	}
	switch f.CrawfordFilter {
	case domain.CrawfordGame:
		add("cr")
	case domain.CrawfordAfter:
		add("pcr")
	case domain.CrawfordNone:
		add("cr")
		add("pcr")
	}

	add(f.PipCountFilter)
	add(f.Player1AbsolutePipCountFilter)
	add(f.WinRateFilter)
	add(f.GammonRateFilter)
	add(f.BackgammonRateFilter)
	add(f.Player2WinRateFilter)
	add(f.Player2GammonRateFilter)
	add(f.Player2BackgammonRateFilter)
	add(f.Player1CheckerOffFilter)
	add(f.Player2CheckerOffFilter)
	add(f.Player1BackCheckerFilter)
	add(f.Player2BackCheckerFilter)
	add(f.Player1CheckerInZoneFilter)
	add(f.Player2CheckerInZoneFilter)
	add(f.Player1OutfieldBlotFilter)
	add(f.Player2OutfieldBlotFilter)
	add(f.Player1JanBlotFilter)
	add(f.Player2JanBlotFilter)
	add(f.EquityFilter)
	add(f.MoveErrorFilter)
	add(f.MarginFilter)
	add(f.DecisionTimeFilter)
	add(f.DateFilter)
	add(f.PlayerPRFilter)
	add(f.MatchLengthFilter)
	add(f.AwayFilter)
	add(f.OpponentAwayFilter)
	add(f.MatchDateFilter)

	add(f.SearchText)
	add(f.MovePatternFilter)
	add(f.EncounterFilter)
	add(f.PlayerFilter)
	add(f.OpponentFilter)
	add(f.TournamentNameFilter)
	add(f.CommentAuthorFilter)

	addList(&parts, "ma", f.MatchIDsFilter)
	addList(&parts, "tn", f.TournamentIDsFilter)
	addList(&parts, "id", f.PositionIDsFilter)
	addList(&parts, "ph:", f.GamePhaseFilter)
	addList(&parts, "co:", f.CommentOriginFilter)
	addList(&parts, "gt:", f.GameTypeFilter)
	addList(&parts, "rd:", f.RoundFilter)
	addList(&parts, "ad:", f.AnalysisProvenanceFilter)
	addList(&parts, "", f.TagFilter)

	return strings.Join(parts, " ")
}

// addList renders a ";"-separated id list back as one token per id, the form
// Parse reads. A list joined into a single token (`ma1;2`) is no token of the
// grammar: ";" is the separator Parse joins values with, so a value never
// holds one. The per-id form is what the interface produces and the corpus pins.
func addList(parts *[]string, prefix, list string) {
	for _, v := range strings.Split(list, ";") {
		if v != "" {
			*parts = append(*parts, prefix+v)
		}
	}
}

// FieldTokens maps each domain.SearchFilters field this grammar can express to
// the token prefix that expresses it. searchquery_parity_test.go walks
// domain.SearchFilters by reflection and fails when a field appears here
// neither as a token nor in the unrepresentable list — so a new filter field
// cannot be added to the domain without deciding, in writing, how a user is
// meant to ask for it.
var FieldTokens = map[string]string{
	"IncludeCube":                   "cube",
	"IncludeScore":                  "score",
	"DecisionTypeFilter":            "d",
	"DiceRollFilter":                "D",
	"DiceRollMode":                  "D1",
	"ExceptDiceFilter":              "xD",
	"NoContactFilter":               "nc",
	"MirrorFilter":                  "M",
	"IndividuallyImportedFilter":    "i",
	"FlaggedFilter":                 "fl",
	"CommentFilter":                 "co",
	"CommentOriginFilter":           "co:",
	"GamePhaseFilter":               "ph:",
	"GameTypeFilter":                "gt:",
	"EncounterFilter":               "n",
	"LikeFilter":                    "like",
	"LikeTargetID":                  "like",
	"LikeMaxDistance":               "like<",
	"TagFilter":                     "#",
	"PipCountFilter":                "p",
	"Player1AbsolutePipCountFilter": "P",
	"WinRateFilter":                 "w",
	"GammonRateFilter":              "g",
	"BackgammonRateFilter":          "b",
	"Player2WinRateFilter":          "W",
	"Player2GammonRateFilter":       "G",
	"Player2BackgammonRateFilter":   "B",
	"Player1CheckerOffFilter":       "o",
	"Player2CheckerOffFilter":       "O",
	"Player1BackCheckerFilter":      "k",
	"Player2BackCheckerFilter":      "K",
	"Player1CheckerInZoneFilter":    "z",
	"Player2CheckerInZoneFilter":    "Z",
	"Player1OutfieldBlotFilter":     "bo",
	"Player2OutfieldBlotFilter":     "BO",
	"Player1JanBlotFilter":          "bj",
	"Player2JanBlotFilter":          "BJ",
	"EquityFilter":                  "e",
	"MarginFilter":                  "mg",
	"MoveErrorFilter":               "E",
	"DecisionTimeFilter":            "tm",
	"DateFilter":                    "T",
	"SearchText":                    `t"…"`,
	"MovePatternFilter":             `m"…"`,
	"PlayerFilter":                  `pl"…"`,
	"OpponentFilter":                `op"…"`,
	"TournamentNameFilter":          `tn"…"`,
	"CommentAuthorFilter":           `au"…"`,
	"RoundFilter":                   "rd:",
	"MatchLengthFilter":             "ml",
	"AwayFilter":                    "aw",
	"OpponentAwayFilter":            "AW",
	"CrawfordFilter":                "cr",
	"MatchDateFilter":               "md",
	"PlayerPRFilter":                "pr",
	"AnalysisProvenanceFilter":      "ad:",
	"MatchIDsFilter":                "ma",
	"TournamentIDsFilter":           "tn",
	"PositionIDsFilter":             "id",
	"CubeResponseFilter":            "dr",
}

// Unrepresentable lists the domain.SearchFilters fields no token can carry, and
// why. See the package doc.
var Unrepresentable = map[string]string{
	"Filter":                "a board position: the checkers are drawn, not typed",
	"LikeTargetBoard":       "a board position: what a bare `like` ranks against in edit mode is drawn, not typed",
	"ExcludeFilter":         "a board position: the exclusion structure is drawn, not typed",
	"RestrictToPositionIDs": "an internal narrowing (search within a result set), not a user filter",
	"ExcludePositionIDs":    "an internal narrowing (rows a caller hides), not a user filter",
	"Sort":                  "set by the caller; a Go-only token would fork the grammar",
}

// NamesRows says a command-bar query selects by row id (like<n>, id<n>,
// ma<n>, tn<n>): ids are a library's own, and name other rows, or none, in
// another.
func NamesRows(command string) bool {
	f, _ := Parse(command)
	return f.LikeTargetID != 0 || f.PositionIDsFilter != "" || f.MatchIDsFilter != "" || f.TournamentIDsFilter != ""
}
