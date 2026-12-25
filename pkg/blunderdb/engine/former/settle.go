package former

import (
	"math"
	"slices"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
)

// Two copies of one evaluation differ by a storage rounding at most.
const (
	equityRounding = 0.0011
	chanceRounding = 0.011
	// exactly is under half a millipoint: the same stored value.
	exactly = 0.0005
	// errorSpan is how far an error measured before its two equities were
	// rounded lies from their difference.
	errorSpan = 0.0015
)

// levelChains order the names one XG level was given, the right one last. An
// XG Roller was once "Book" and an XG Roller+ "XG Roller": the figures of an
// evaluation being equal, the later name is the one read right.
var levelChains = [][]string{{"Book", "XG Roller", "XG Roller+"}, {"100", "Rollout"}, {"12", "3-ply"}}

// Settle gives a the better values held, another analysis of pos, has of the
// same evaluations: the later name of a level, the equity of a double that says
// more of its source, the error measured before rounding. It reports whether a
// changed. An evaluation held does not have stays as it came.
//
// Each choice follows a fixed order that knows nothing of which side is which,
// so two libraries that settle one pair of contents reach the same one, and
// settling again changes nothing.
func Settle(pos *domain.Position, a, held *domain.PositionAnalysis) bool {
	if a == nil || held == nil {
		return false
	}
	changed := false
	for _, d := range cubesOf(a) {
		for _, h := range cubesOf(held) {
			if !sameCube(d, h) {
				continue
			}
			if later(d.AnalysisDepth, h.AnalysisDepth) {
				d.AnalysisDepth, changed = h.AnalysisDepth, true
			}
			if doubleRank(pos, held, h) > doubleRank(pos, a, d) {
				d.CubelessNoDoubleEquity, d.CubelessDoubleEquity = h.CubelessNoDoubleEquity, h.CubelessDoubleEquity
				changed = true
			}
		}
	}
	plays := movesOf(held)
	renamed := renameMoves(a, func(m domain.CheckerMove) string {
		name := m.AnalysisDepth
		for _, h := range plays {
			if later(name, h.AnalysisDepth) && sameMove(m, h) {
				name = h.AnalysisDepth
			}
		}
		return name
	})
	changed = renamed || changed
	// A play may cost a millipoint more in the merged view than in its source:
	// each list is settled with its counterpart, the other kind standing in only
	// where that one ranks another play first.
	settle := func(moves []domain.CheckerMove, with [][]domain.CheckerMove) {
		for _, h := range with {
			if ranked, better := settleList(moves, h); ranked {
				changed = better || changed
				return
			}
		}
	}
	merged, sources := listsOf(held)
	if a.CheckerAnalysis != nil {
		settle(a.CheckerAnalysis.Moves, append(slices.Clone(merged), sources...))
	}
	for _, s := range a.AllCheckerAnalyses {
		settle(s.Moves, append(slices.Clone(sources), merged...))
	}
	return changed
}

// echo undoes on a, just upgraded from raw, the guesses held answers. An "XG
// Roller" sent back as it is held here comes from here, or from the same source,
// and its age proves nothing against it. An equity of a double that is once or
// twice the no-double one says nothing, nor does what the upgrade made of it: the
// one held stays, unless it surely is a fault.
func echo(pos *domain.Position, a, raw, held *domain.PositionAnalysis) {
	if held == nil {
		return
	}
	sent, twins := cubesOf(raw), cubesOf(held)
	for i, d := range cubesOf(a) {
		was := sent[i]
		for _, h := range twins {
			if !sameCube(d, h) {
				continue
			}
			if was.AnalysisDepth == h.AnalysisDepth && was.AnalysisDepth == "XG Roller" {
				d.AnalysisDepth = was.AnalysisDepth
			}
			traced := was.CubelessDoubleEquity != d.CubelessDoubleEquity || once(was) || twice(was)
			if traced && !repairs(pos, held, h, true) {
				d.CubelessNoDoubleEquity, d.CubelessDoubleEquity = h.CubelessNoDoubleEquity, h.CubelessDoubleEquity
			}
		}
	}
	plays, former := movesOf(held), movesOf(raw)
	renameMoves(a, func(m domain.CheckerMove) string {
		roller := func(o domain.CheckerMove) bool { return o.AnalysisDepth == "XG Roller" && sameMove(m, o) }
		if m.AnalysisDepth == "XG Roller+" && slices.ContainsFunc(plays, roller) && slices.ContainsFunc(former, roller) {
			return "XG Roller"
		}
		return m.AnalysisDepth
	})
}

func near(a, b, within float64) bool { return math.Abs(a-b) < within }

// isXG reports whether an entry labelled name may be XG's: importers left the
// engine of an entry empty at first.
func isXG(name string) bool { return name == "XG" || name == "" }

func pasted(a *domain.PositionAnalysis) bool {
	return a.XGID != "" || strings.HasPrefix(a.AnalysisEngineVersion, engine.XGPasteVersionPrefix)
}

// later reports whether held is a later name than depth of one level.
func later(depth, held string) bool {
	for _, chain := range levelChains {
		if at := slices.Index(chain, depth); at >= 0 && slices.Index(chain, held) > at {
			return true
		}
	}
	return false
}

func sameLevel(engineName, a, b string) bool {
	return a == b || isXG(engineName) && (later(a, b) || later(b, a))
}

// sameCube reports whether d and h are one evaluation, but for its level name
// and its cubeless equities.
func sameCube(d, h *domain.DoublingCubeAnalysis) bool {
	return d.AnalysisEngine == h.AnalysisEngine && sameLevel(d.AnalysisEngine, d.AnalysisDepth, h.AnalysisDepth) &&
		near(d.PlayerWinChances, h.PlayerWinChances, chanceRounding) &&
		near(d.PlayerGammonChances, h.PlayerGammonChances, chanceRounding) &&
		near(d.PlayerBackgammonChances, h.PlayerBackgammonChances, chanceRounding) &&
		near(d.OpponentGammonChances, h.OpponentGammonChances, chanceRounding) &&
		near(d.OpponentBackgammonChances, h.OpponentBackgammonChances, chanceRounding) &&
		near(d.CubefulNoDoubleEquity, h.CubefulNoDoubleEquity, equityRounding) &&
		near(d.CubefulDoubleTakeEquity, h.CubefulDoubleTakeEquity, equityRounding) &&
		near(d.CubefulDoublePassEquity, h.CubefulDoublePassEquity, equityRounding)
}

func sameMove(m, h domain.CheckerMove) bool {
	return m.AnalysisEngine == h.AnalysisEngine && sameLevel(m.AnalysisEngine, m.AnalysisDepth, h.AnalysisDepth) &&
		near(m.Equity, h.Equity, equityRounding) &&
		near(m.PlayerWinChance, h.PlayerWinChance, chanceRounding) &&
		near(m.PlayerGammonChance, h.PlayerGammonChance, chanceRounding) &&
		near(m.PlayerBackgammonChance, h.PlayerBackgammonChance, chanceRounding) &&
		near(m.OpponentGammonChance, h.OpponentGammonChance, chanceRounding) &&
		near(m.OpponentBackgammonChance, h.OpponentBackgammonChance, chanceRounding) &&
		(m.Move == h.Move || engine.NormalizeMove(m.Move) == engine.NormalizeMove(h.Move))
}

// repairs reports whether the upgrade would change d, an entry of a.
func repairs(pos *domain.Position, a *domain.PositionAnalysis, d *domain.DoublingCubeAnalysis, ageUnknown bool) bool {
	one := *d
	return cubeless.Repair(&domain.PositionAnalysis{XGID: a.XGID, AnalysisEngineVersion: a.AnalysisEngineVersion, DoublingCubeAnalysis: &one},
		cubeless.Row{Position: pos, AgeUnknown: ageUnknown})
}

// doubleRank says how much the cubeless equity of the double of d, an entry of
// a, tells of its source: nothing where it carries the trace of an earlier
// release, the no-double equity or, right at money and now and then at a score,
// twice it; no more than the chances where it
// is the one they make; most where nothing here can make it, so the source gave
// it. A millipoint off what the chances make is that of a source as well, and
// comes between.
func doubleRank(pos *domain.Position, a *domain.PositionAnalysis, d *domain.DoublingCubeAnalysis) int {
	double := d.CubelessDoubleEquity
	made, ok := cubeless.Double(d, pos)
	switch {
	case ok && near(double, made, exactly):
		return 2
	case twice(d):
		return 1
	case once(d), repairs(pos, a, d, false):
		return 0
	case ok && near(double, made, equityRounding):
		return 3
	}
	return 4
}

// once and twice report the traces of an earlier release: an equity of the
// double that is the no-double one, or twice it.
func once(d *domain.DoublingCubeAnalysis) bool {
	return near(d.CubelessDoubleEquity, d.CubelessNoDoubleEquity, equityRounding)
}

func twice(d *domain.DoublingCubeAnalysis) bool {
	return near(d.CubelessDoubleEquity, 2*d.CubelessNoDoubleEquity, equityRounding)
}

// listsOf gives the lists of plays of a: the merged view, if any, and those of
// its sources.
func listsOf(a *domain.PositionAnalysis) (merged, sources [][]domain.CheckerMove) {
	if a.CheckerAnalysis != nil {
		merged = append(merged, a.CheckerAnalysis.Moves)
	}
	for _, s := range a.AllCheckerAnalyses {
		sources = append(sources, s.Moves)
	}
	return merged, sources
}

func cubesOf(a *domain.PositionAnalysis) []*domain.DoublingCubeAnalysis {
	var out []*domain.DoublingCubeAnalysis
	if a.DoublingCubeAnalysis != nil {
		out = append(out, a.DoublingCubeAnalysis)
	}
	for i := range a.AllCubeAnalyses {
		out = append(out, &a.AllCubeAnalyses[i])
	}
	return out
}

func movesOf(a *domain.PositionAnalysis) []domain.CheckerMove {
	merged, sources := listsOf(a)
	return slices.Concat(append(merged, sources...)...)
}

// renameMoves gives every play of a the level name says. A source is then
// labelled again by its deepest play, and kept once per label.
func renameMoves(a *domain.PositionAnalysis, name func(domain.CheckerMove) string) bool {
	rename := func(moves []domain.CheckerMove) bool {
		changed := false
		for i := range moves {
			if n := name(moves[i]); n != moves[i].AnalysisDepth {
				moves[i].AnalysisDepth, changed = n, true
			}
		}
		return changed
	}
	changed := a.CheckerAnalysis != nil && rename(a.CheckerAnalysis.Moves)
	sources := false
	for i := range a.AllCheckerAnalyses {
		s := &a.AllCheckerAnalyses[i]
		if !rename(s.Moves) {
			continue
		}
		sources = true
		s.AnalysisDepth = s.Moves[0].AnalysisDepth
		for _, m := range s.Moves {
			if domain.AnalysisDepthRank(m.AnalysisDepth) > domain.AnalysisDepthRank(s.AnalysisDepth) {
				s.AnalysisDepth = m.AnalysisDepth
			}
		}
	}
	if sources {
		a.AllCheckerAnalyses = engine.OnePerSource(a.AllCheckerAnalyses)
	}
	return changed || sources
}

// settleList gives moves the order of held, the same plays at the same levels,
// where it ranks them better, and the errors held measured from the same best
// play. ranked is false when the two have neither in common, better reports a
// change.
func settleList(moves, held []domain.CheckerMove) (ranked, better bool) {
	if len(moves) == 0 || len(held) == 0 {
		return false, false
	}
	twin := func(m domain.CheckerMove, in []domain.CheckerMove) int {
		return slices.IndexFunc(in, func(o domain.CheckerMove) bool { return o.AnalysisDepth == m.AnalysisDepth && sameMove(m, o) })
	}
	if len(moves) == len(held) && orderRank(held) > orderRank(moves) {
		ordered := make([]domain.CheckerMove, 0, len(held))
		for _, h := range held {
			at := twin(h, moves)
			if at < 0 {
				break
			}
			m := moves[at]
			m.Index, m.EquityError = h.Index, h.EquityError
			ordered = append(ordered, m)
		}
		if len(ordered) == len(moves) {
			copy(moves, ordered)
			return true, true
		}
	}
	if twin(moves[0], held[:1]) < 0 {
		return false, false
	}
	for i := 1; i < len(moves); i++ {
		at := twin(moves[i], held)
		if at > 0 && errorRank(held[0], held[at]) > errorRank(moves[0], moves[i]) {
			e := *held[at].EquityError
			moves[i].EquityError, better = &e, true
		}
	}
	return true, better
}

// orderRank says how XG's plays are ranked: 0 not as an import ranks them, the
// deeper then the better first; 1 as it ranks them, plays of one rounded equity
// by notation, the order of a list ranked again; 2 with such a tie the other
// way, which the unrounded equities of the source alone decide.
func orderRank(moves []domain.CheckerMove) int {
	rank := 1
	for i, m := range moves {
		if m.AnalysisEngine != moves[0].AnalysisEngine || !isXG(m.AnalysisEngine) {
			return 0
		}
		if i == 0 {
			continue
		}
		before := moves[i-1]
		db, dm := domain.AnalysisDepthRank(before.AnalysisDepth), domain.AnalysisDepthRank(m.AnalysisDepth)
		switch {
		case dm > db, dm == db && m.Equity > before.Equity:
			return 0
		case dm == db && m.Equity == before.Equity && m.Move < before.Move:
			rank = 2
		}
	}
	return rank
}

// errorRank says what the error of m against best is: 0 not theirs, 1 the
// difference of their rounded equities, 2 measured before the rounding.
func errorRank(best, m domain.CheckerMove) int {
	if m.EquityError == nil {
		return 0
	}
	switch off := math.Abs(*m.EquityError - (best.Equity - m.Equity)); {
	case off < exactly:
		return 1
	case off < errorSpan:
		return 2
	}
	return 0
}
