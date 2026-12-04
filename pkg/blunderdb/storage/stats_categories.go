package storage

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Categories place every counted decision by criteria read on the board, not
// guessed: the structure (a partition in a fixed order: opening, a checker on
// the bar, the anchors held and suffered, race and bear-off) and the pip gap.
// Those two are exact by construction. A theme (engine.ExplainChecker, or the
// direction of a cube error) and a plan of play are rules: each carries the
// precision measured on judged positions, and a family whose rule is too
// often wrong is hidden by default rather than ranked.
//
// A family is a structure crossed with a decision kind and a theme. Its PR is
// its errors over the decisions of its structure; its contribution is the
// same errors over all the filter's decisions, so the contributions sum to the
// filter's PR. Its excess compares it to the library at the player's own
// level: the library's PR in the same category scaled by the player's PR over
// the library's, so that a strong player still sees where he is relatively
// weak.

const (
	// CategoryMinPrecision hides a family whose theme is right less often.
	CategoryMinPrecision = 0.85
	// CategoryRollingMatches is the window of the rolling PR.
	CategoryRollingMatches = 10
	// CategoryTrendMatches is the window the trend's slope is fitted on.
	CategoryTrendMatches = 30
)

// Structure tokens, in the order the partition tests them.
const (
	StructureOpening = "opening"
	StructureBarSelf = "bar_self"
	StructureBarOpp  = "bar_opp"
	StructureRace    = "race"
	StructureBearoff = "bearoff"
)

// CategoryStructures lists every structure in display order; the anchor
// structures are "h<held>s<suffered>", held capped at 2, suffered at 1.
var CategoryStructures = []string{StructureOpening, StructureBarSelf, StructureBarOpp,
	"h0s0", "h0s1", "h1s0", "h1s1", "h2s0", "h2s1", StructureRace, StructureBearoff}

// CategoryPipBands lists the pip-gap bands from far ahead to far behind.
var CategoryPipBands = []string{"ahead20", "ahead6", "even", "behind6", "behind20"}

// Group axes.
const (
	CategoryAxisFamily    = "fam"
	CategoryAxisStructure = "st"
	CategoryAxisPhase     = "phase"
	CategoryAxisPip       = "pip"
	CategoryAxisCell      = "cell"
	CategoryAxisTheme     = "theme"
)

// Reasons a group is hidden by default.
const (
	CategoryHiddenPrecision = "precision"
	CategoryHiddenErrors    = "errors"
)

// OrientForRoller returns the board seen by the side on roll, which then
// plays Black: its bar is point 25, its home board points 1 to 6.
func OrientForRoller(b domain.Board, onRoll int) domain.Board {
	if onRoll != domain.White {
		return b
	}
	var out domain.Board
	for i := 0; i <= 25; i++ {
		pt := b.Points[25-i]
		switch pt.Color {
		case domain.Black:
			out.Points[i] = domain.Point{Checkers: pt.Checkers, Color: domain.White}
		case domain.White:
			out.Points[i] = domain.Point{Checkers: pt.Checkers, Color: domain.Black}
		default:
			out.Points[i] = domain.Point{Color: domain.None}
		}
	}
	out.Bearoff = [2]int{b.Bearoff[1], b.Bearoff[0]}
	return out
}

// RollerPipGap is the roller's pip count minus the opponent's on a board
// oriented by OrientForRoller: positive when the roller is behind.
func RollerPipGap(b *domain.Board) int {
	self := b.Points[25].Checkers * 25
	opp := b.Points[0].Checkers * 25
	for i := 1; i <= 24; i++ {
		switch b.Points[i].Color {
		case domain.Black:
			self += b.Points[i].Checkers * i
		case domain.White:
			opp += b.Points[i].Checkers * (25 - i)
		}
	}
	return self - opp
}

// CategoryPipBand bands a pip gap (RollerPipGap) in absolute pips.
func CategoryPipBand(gap int) string {
	switch {
	case gap <= -20:
		return "ahead20"
	case gap <= -6:
		return "ahead6"
	case gap <= 5:
		return "even"
	case gap <= 19:
		return "behind6"
	default:
		return "behind20"
	}
}

// CategoryStructure places an oriented board in the partition: opening first,
// then race and bear-off, then a checker on the bar (the roller's before the
// opponent's), then the anchors.
func CategoryStructure(b *domain.Board, phase domain.GamePhase) string {
	switch {
	case phase == domain.PhaseOpening:
		return StructureOpening
	case phase == domain.PhaseRace:
		return StructureRace
	case phase == domain.PhaseBearoff:
		return StructureBearoff
	case b.Points[25].Checkers > 0:
		return StructureBarSelf
	case b.Points[0].Checkers > 0:
		return StructureBarOpp
	}
	held := min(countAnchors(b, domain.Black, 19, 24), 2)
	suffered := min(countAnchors(b, domain.White, 1, 6), 1)
	return "h" + string(rune('0'+held)) + "s" + string(rune('0'+suffered))
}

func countAnchors(b *domain.Board, color, from, to int) int {
	n := 0
	for i := from; i <= to; i++ {
		if b.Points[i].Color == color && b.Points[i].Checkers >= 2 {
			n++
		}
	}
	return n
}

// CategoryPhaseToken names a game phase.
func CategoryPhaseToken(p domain.GamePhase) string {
	switch p {
	case domain.PhaseOpening:
		return "opening"
	case domain.PhaseMiddlegame:
		return "middlegame"
	case domain.PhaseRace:
		return "race"
	case domain.PhaseBearoff:
		return "bearoff"
	}
	return "unknown"
}

// CategoryPrecision is how often a rule names its category rightly, measured
// on judged positions; a doubtful verdict counts as right and is reported
// apart. Exact marks a criterion read on the board, right by construction.
type CategoryPrecision struct {
	Exact     bool    `json:"Exact"`
	Precision float64 `json:"Precision"`
	Doubtful  float64 `json:"Doubtful"`
	Judged    int     `json:"Judged"`
}

var exactPrecision = CategoryPrecision{Exact: true, Precision: 1}

func judged(right, wrong, doubtful int) CategoryPrecision {
	n := right + wrong + doubtful
	return CategoryPrecision{Precision: float64(right+doubtful) / float64(n), Doubtful: float64(doubtful) / float64(n), Judged: n}
}

// themePrecisions are the checker themes judged on 15 positions each
// (tasks/stats-plans-de-jeu/AUDIT.md §2): right, wrong, doubtful.
var themePrecisions = map[string]CategoryPrecision{
	"gammon":  judged(9, 3, 3),
	"blots":   judged(12, 0, 3),
	"point":   judged(14, 0, 1),
	"passive": judged(11, 0, 4),
}

// planPrecisions are the plans of play judged after the rules of AUDIT.md §6.
// Holding and mutual holding carry the positions other plans poured into
// them: their precision is the weighted estimate, not the sample's ratio.
var planPrecisions = map[string]CategoryPrecision{
	"race":          judged(15, 0, 0),
	"bearin":        judged(15, 0, 0),
	"holding":       {Precision: 0.93, Doubtful: 7.0 / 24, Judged: 24},
	"mutualholding": {Precision: 0.87, Doubtful: 3.0 / 15, Judged: 15},
	"backgame":      judged(12, 2, 1),
	"crunch":        judged(9, 0, 0),
}

// ThemePrecision is the measured precision of a theme. A cube direction is
// read from the two labels, exact; so is the absence of a theme, which claims
// nothing.
func ThemePrecision(kind, theme string) CategoryPrecision {
	if kind == "checker" {
		if p, ok := themePrecisions[theme]; ok {
			return p
		}
	}
	return exactPrecision
}

// CategoryRow is one counted decision, as a backend hands it to
// BuildCategoryStats. Theme is set on an error only (RecurringThemeNone when
// no rule names it).
type CategoryRow struct {
	PositionID int64
	MatchID    int64
	Day        string
	Structure  string
	PipBand    string
	Phase      string
	Kind       string
	GameType   string
	ErrorMP    int64
	IsError    bool
	Theme      string
}

// CategoryKeys are the groups a decision belongs to; an error also joins its
// theme and its family. A family names its structure, its decision kind and
// its theme: "fam:h1s0|checker:blots".
func CategoryKeys(r CategoryRow) []string {
	keys := []string{"all", "st:" + r.Structure, "phase:" + r.Phase, "pip:" + r.PipBand,
		"cell:" + r.Structure + "|" + r.PipBand}
	if r.IsError {
		keys = append(keys, "theme:"+r.Kind+":"+r.Theme, "fam:"+r.Structure+"|"+r.Kind+":"+r.Theme)
	}
	return keys
}

// CategoryAgg sums the decisions of one group.
type CategoryAgg struct {
	Decisions  int     `json:"n"`
	Errors     int     `json:"e"`
	SumErrorMP int64   `json:"s"`
	SumSqMP    float64 `json:"q"`
}

func (a *CategoryAgg) add(r CategoryRow) {
	a.Decisions++
	a.SumErrorMP += r.ErrorMP
	a.SumSqMP += float64(r.ErrorMP) * float64(r.ErrorMP)
	if r.IsError {
		a.Errors++
	}
}

// CategoryAccumulator folds rows into one CategoryAgg per key as they come,
// so that a library's millions of decisions are never held at once.
type CategoryAccumulator struct{ acc map[string]*CategoryAgg }

// NewCategoryAccumulator returns an empty accumulator.
func NewCategoryAccumulator() *CategoryAccumulator {
	return &CategoryAccumulator{acc: map[string]*CategoryAgg{}}
}

// Add folds one row.
func (c *CategoryAccumulator) Add(r CategoryRow) {
	for _, k := range CategoryKeys(r) {
		a := c.acc[k]
		if a == nil {
			a = &CategoryAgg{}
			c.acc[k] = a
		}
		a.add(r)
	}
}

// Merge folds o's sums into c.
func (c *CategoryAccumulator) Merge(o *CategoryAccumulator) {
	for k, b := range o.acc {
		a := c.acc[k]
		if a == nil {
			a = &CategoryAgg{}
			c.acc[k] = a
		}
		a.Decisions += b.Decisions
		a.SumErrorMP += b.SumErrorMP
		a.SumSqMP += b.SumSqMP
		a.Errors += b.Errors
	}
}

// Aggs returns the sums per key.
func (c *CategoryAccumulator) Aggs() map[string]CategoryAgg {
	out := make(map[string]CategoryAgg, len(c.acc))
	for k, a := range c.acc {
		out[k] = *a
	}
	return out
}

// AggregateCategories folds rows into one CategoryAgg per key.
func AggregateCategories(rows []CategoryRow) map[string]CategoryAgg {
	c := NewCategoryAccumulator()
	for _, r := range rows {
		c.Add(r)
	}
	return c.Aggs()
}

// CategoryGroup is one row of a ranking or one cell of the matrix.
type CategoryGroup struct {
	Key       string `json:"Key"`
	Axis      string `json:"Axis"`
	Structure string `json:"Structure,omitempty"`
	PipBand   string `json:"PipBand,omitempty"`
	Phase     string `json:"Phase,omitempty"`
	Kind      string `json:"Kind,omitempty"`
	Theme     string `json:"Theme,omitempty"`
	// Decisions is the group's denominator: a family's structure, a theme's
	// whole filter, the group itself otherwise.
	Decisions int `json:"Decisions"`
	Errors    int `json:"Errors"`
	// PR is the group's errors (all decisions for an axis group) over
	// Decisions; Contribution the same over the filter's decisions, with the
	// half-width of its 95 % interval.
	PR           float64 `json:"PR"`
	Contribution float64 `json:"Contribution"`
	CI           float64 `json:"CI"`
	// BasePR is the library's PR in the same group; Excess what the player
	// loses there beyond the library at his level, in PR points of his total.
	// Both are nil when the library has no decision there.
	BasePR    *float64          `json:"BasePR"`
	Excess    *float64          `json:"Excess"`
	Precision CategoryPrecision `json:"Precision"`
	// Hidden gives the reasons the group is hidden by default.
	Hidden []string `json:"Hidden"`
}

// CategoryPlan is a plan of play offered as a filter, with its precision.
type CategoryPlan struct {
	GameType  string            `json:"GameType"`
	Errors    int               `json:"Errors"`
	Precision CategoryPrecision `json:"Precision"`
}

// CategoryMatch is one match of the filter, in date order.
type CategoryMatch struct {
	MatchID    int64   `json:"MatchID"`
	Date       string  `json:"Date"`
	Decisions  int     `json:"Decisions"`
	SumErrorMP int64   `json:"SumErrorMP"`
	PR         float64 `json:"PR"`
	// RollingPR is the PR of this match and the previous ones, up to
	// CategoryRollingMatches, weighted by decisions.
	RollingPR float64 `json:"RollingPR"`
}

// CategoryTrend is the least-squares slope of the rolling PR over the last
// CategoryTrendMatches matches, in PR points per week.
type CategoryTrend struct {
	SlopePerWeek float64 `json:"SlopePerWeek"`
	From         string  `json:"From"`
	To           string  `json:"To"`
	Matches      int     `json:"Matches"`
}

// CategoryReference is the library's aggregates, the reference of every
// excess. It is derived from the library's own rows and never exported.
type CategoryReference struct {
	Aggs map[string]CategoryAgg `json:"aggs"`
}

// CategoryRequest is a categories computation: the stats filter, and a plan
// of play that narrows it ("" for all).
type CategoryRequest struct {
	Filter   StatsFilter `json:"Filter"`
	GameType string      `json:"GameType,omitempty"`
	// WaitReference waits for the library's reference when it is not ready.
	// Without it the reference is computed in the background and the
	// categories come back at once, ReferencePending, for the caller to ask
	// again: the first reference reads every decision of the library.
	WaitReference bool `json:"WaitReference,omitempty"`
}

// CategoryPositionsRequest asks for the positions behind one group.
type CategoryPositionsRequest struct {
	CategoryRequest
	Key        string `json:"Key"`
	ErrorsOnly bool   `json:"ErrorsOnly"`
}

// CategoryStats is the categories of one filter.
type CategoryStats struct {
	NumDecisions  int     `json:"NumDecisions"`
	ThresholdMP   int     `json:"ThresholdMP"`
	MinErrors     int     `json:"MinErrors"`
	MinPrecision  float64 `json:"MinPrecision"`
	PR            float64 `json:"PR"`
	BasePR        float64 `json:"BasePR"`
	BaseDecisions int     `json:"BaseDecisions"`
	// Ratio is PR over BasePR: the level the library is scaled to.
	Ratio    float64         `json:"Ratio"`
	GameType string          `json:"GameType"`
	Groups   []CategoryGroup `json:"Groups"`
	Plans    []CategoryPlan  `json:"Plans"`
	Matches  []CategoryMatch `json:"Matches"`
	Trend    CategoryTrend   `json:"Trend"`
	// ReferencePending is set while the library's reference is computed in
	// the background: the Base and excess fields are then empty, and
	// ReferenceProgress is the share of it already read, in [0, 1).
	ReferencePending  bool    `json:"ReferencePending"`
	ReferenceProgress float64 `json:"ReferenceProgress"`
}

// FilterCategoryRows keeps the rows of one plan of play ("" keeps all).
func FilterCategoryRows(rows []CategoryRow, gameType string) []CategoryRow {
	if gameType == "" {
		return rows
	}
	out := rows[:0:0]
	for _, r := range rows {
		if r.GameType == gameType {
			out = append(out, r)
		}
	}
	return out
}

// BuildCategoryStats ranks the rows' groups against the library's reference.
// It is pure and shared by every backend.
func BuildCategoryStats(all []CategoryRow, ref *CategoryReference, gameType string, thresholdMP int) *CategoryStats {
	out := &CategoryStats{ThresholdMP: thresholdMP, MinErrors: StudyPlanMinErrors, MinPrecision: CategoryMinPrecision,
		GameType: gameType, Groups: []CategoryGroup{}, Plans: categoryPlans(all), Matches: []CategoryMatch{}}
	rows := FilterCategoryRows(all, gameType)
	aggs := AggregateCategories(rows)
	n := aggs["all"].Decisions
	out.NumDecisions = n
	out.PR = prOf(aggs["all"].SumErrorMP, n)
	var base map[string]CategoryAgg
	if ref != nil {
		base = ref.Aggs
		b := base["all"]
		out.BaseDecisions = b.Decisions
		out.BasePR = prOf(b.SumErrorMP, b.Decisions)
		if out.BasePR > 0 {
			out.Ratio = out.PR / out.BasePR
		}
	}
	for key, a := range aggs {
		if key == "all" {
			continue
		}
		g := categoryGroup(key, a, aggs, base, n, out.Ratio)
		out.Groups = append(out.Groups, g)
	}
	sort.Slice(out.Groups, func(i, j int) bool {
		a, b := out.Groups[i], out.Groups[j]
		if a.Contribution != b.Contribution {
			return a.Contribution > b.Contribution
		}
		return a.Key < b.Key
	})
	out.Matches = categoryMatches(rows)
	out.Trend = categoryTrend(out.Matches)
	return out
}

// categoryDenominator is the group whose decisions a key's PR is counted
// over: a family's structure, the whole filter for a theme.
func categoryDenominator(key string) string {
	switch {
	case strings.HasPrefix(key, "fam:"):
		st, _, _ := strings.Cut(strings.TrimPrefix(key, "fam:"), "|")
		return "st:" + st
	case strings.HasPrefix(key, "theme:"):
		return "all"
	}
	return key
}

func categoryGroup(key string, a CategoryAgg, aggs, base map[string]CategoryAgg, n int, ratio float64) CategoryGroup {
	axis, rest, _ := strings.Cut(key, ":")
	g := CategoryGroup{Key: key, Axis: axis, Errors: a.Errors, Precision: exactPrecision, Hidden: []string{}}
	switch axis {
	case CategoryAxisFamily:
		st, kt, _ := strings.Cut(rest, "|")
		g.Structure = st
		g.Kind, g.Theme, _ = strings.Cut(kt, ":")
		g.Precision = ThemePrecision(g.Kind, g.Theme)
	case CategoryAxisTheme:
		g.Kind, g.Theme, _ = strings.Cut(rest, ":")
		g.Precision = ThemePrecision(g.Kind, g.Theme)
	case CategoryAxisStructure:
		g.Structure = rest
	case CategoryAxisPhase:
		g.Phase = rest
	case CategoryAxisPip:
		g.PipBand = rest
	case CategoryAxisCell:
		g.Structure, g.PipBand, _ = strings.Cut(rest, "|")
	}
	denom := categoryDenominator(key)
	g.Decisions = aggs[denom].Decisions
	g.PR = prOf(a.SumErrorMP, g.Decisions)
	if n > 0 {
		mean := float64(a.SumErrorMP) / float64(n)
		variance := math.Max(a.SumSqMP/float64(n)-mean*mean, 0)
		g.Contribution = 0.5 * mean
		g.CI = 1.96 * 0.5 * math.Sqrt(variance/float64(n))
	}
	if b, ok := base[key]; ok && base[denom].Decisions > 0 && n > 0 {
		bpr := prOf(b.SumErrorMP, base[denom].Decisions)
		excess := (g.PR - bpr*ratio) * float64(g.Decisions) / float64(n)
		g.BasePR, g.Excess = &bpr, &excess
	}
	if !g.Precision.Exact && g.Precision.Precision < CategoryMinPrecision {
		g.Hidden = append(g.Hidden, CategoryHiddenPrecision)
	}
	if g.Errors < StudyPlanMinErrors {
		g.Hidden = append(g.Hidden, CategoryHiddenErrors)
	}
	return g
}

func prOf(sumErrMP int64, n int) float64 {
	if n == 0 {
		return 0
	}
	return 500 * float64(sumErrMP) / 1000 / float64(n)
}

// categoryPlans are the named plans of play offered as filters, with the
// filter's errors in each. The residual "contact" is not offered: the
// structure already splits it.
func categoryPlans(rows []CategoryRow) []CategoryPlan {
	errs := map[string]int{}
	for _, r := range rows {
		if r.IsError {
			errs[r.GameType]++
		}
	}
	out := []CategoryPlan{}
	for _, gt := range []string{"race", "bearin", "holding", "mutualholding", "backgame", "crunch"} {
		out = append(out, CategoryPlan{GameType: gt, Errors: errs[gt], Precision: planPrecisions[gt]})
	}
	return out
}

func categoryMatches(rows []CategoryRow) []CategoryMatch {
	byID := map[int64]*CategoryMatch{}
	for _, r := range rows {
		m := byID[r.MatchID]
		if m == nil {
			m = &CategoryMatch{MatchID: r.MatchID, Date: r.Day}
			byID[r.MatchID] = m
		}
		m.Decisions++
		m.SumErrorMP += r.ErrorMP
	}
	out := make([]CategoryMatch, 0, len(byID))
	for _, m := range byID {
		m.PR = prOf(m.SumErrorMP, m.Decisions)
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].MatchID < out[j].MatchID
	})
	for i := range out {
		var s int64
		var d int
		for j := max(0, i-CategoryRollingMatches+1); j <= i; j++ {
			s += out[j].SumErrorMP
			d += out[j].Decisions
		}
		out[i].RollingPR = prOf(s, d)
	}
	return out
}

// categoryTrend fits the rolling PR of the last matches against their date.
// Undated matches are left out; fewer than two dated weeks give no slope.
func categoryTrend(ms []CategoryMatch) CategoryTrend {
	type pt struct{ t, y float64 }
	var pts []pt
	var from, to string
	for _, m := range ms[max(0, len(ms)-CategoryTrendMatches):] {
		if len(m.Date) < 10 {
			continue
		}
		d, err := time.Parse("2006-01-02", m.Date[:10])
		if err != nil {
			continue
		}
		if from == "" {
			from = m.Date[:10]
		}
		to = m.Date[:10]
		pts = append(pts, pt{float64(d.Unix()) / (7 * 86400), m.RollingPR})
	}
	tr := CategoryTrend{From: from, To: to, Matches: len(pts)}
	if len(pts) < 2 {
		return tr
	}
	var tm, ym float64
	for _, p := range pts {
		tm += p.t
		ym += p.y
	}
	tm /= float64(len(pts))
	ym /= float64(len(pts))
	var num, den float64
	for _, p := range pts {
		num += (p.t - tm) * (p.y - ym)
		den += (p.t - tm) * (p.t - tm)
	}
	if den > 0 {
		tr.SlopePerWeek = num / den
	}
	return tr
}

// CategoryPositionIDs are the distinct positions behind a group, the worst
// error first: its errors when errorsOnly, else its denominator's decisions.
func CategoryPositionIDs(rows []CategoryRow, key string, errorsOnly bool) []int64 {
	target := key
	if !errorsOnly {
		target = categoryDenominator(key)
	}
	worst := map[int64]int64{}
	for _, r := range rows {
		if errorsOnly && !r.IsError {
			continue
		}
		for _, k := range CategoryKeys(r) {
			if k == target {
				if e, seen := worst[r.PositionID]; !seen || r.ErrorMP > e {
					worst[r.PositionID] = r.ErrorMP
				}
				break
			}
		}
	}
	ids := make([]int64, 0, len(worst))
	for id := range worst {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if worst[ids[i]] != worst[ids[j]] {
			return worst[ids[i]] > worst[ids[j]]
		}
		return ids[i] < ids[j]
	})
	return ids
}
