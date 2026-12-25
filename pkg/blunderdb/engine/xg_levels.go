package engine

import (
	"slices"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// XGPasteVersionPrefix opens the engine version the XG text parser writes; a
// file import writes "XG" alone.
const XGPasteVersionPrefix = "eXtreme Gammon Version"

// xgFileVersion is the engine version an XG file import writes.
const xgFileVersion = "XG"

// Importers wrote three of XG's file levels under a wrong name: a rollout as
// its bare code, XG Roller+ as "XG Roller", XG Roller as "Book"; 3-ply red
// too was its bare code. No text XG prints holds a bare code, so the first
// table applies to any XG entry. "XG Roller" is what a pasted XG Roller is
// rightly called, and "Book" is the opening book's name as well: the one is
// renamed only where no paste can have written it, the other never.
var (
	bareXGLevels   = map[string]string{"100": "Rollout", "12": "3-ply"}
	xgRollerLevel  = "XG Roller"
	xgRollerPlus   = "XG Roller+"
	misnamedLevels = []string{"100", "12", xgRollerLevel, "Book"}
)

// NameXGLevels gives the entries XG wrote in a, an analysis stored by an
// importer that misread XG's levels, the name XG gives them. pasted says the
// user may have pasted an analysis of this position; so do a's own XGID and
// engine version, which a file import leaves empty and "XG". Where a paste is
// possible "XG Roller" stays: nothing tells the wrong name from the right
// one. An entry of another engine is never touched, "Book" neither.
//
// The equities stay, and so does the order of the candidates, except where a
// rollout stands beside an XG Roller, under either of the names it was given:
// it was ranked under it. It reports whether a changed.
func NameXGLevels(a *domain.PositionAnalysis, pasted bool) bool {
	pasted = pasted || a.XGID != "" || strings.HasPrefix(a.AnalysisEngineVersion, XGPasteVersionPrefix)
	rename := func(engine string, depth *string) bool {
		if engine != "XG" && (engine != "" || a.AnalysisEngineVersion != xgFileVersion) {
			return false
		}
		if name, ok := bareXGLevels[*depth]; ok {
			*depth = name
			return true
		}
		if *depth == xgRollerLevel && !pasted {
			*depth = xgRollerPlus
			return true
		}
		return false
	}
	changed := false
	cubes := func(depth string) bool {
		return slices.ContainsFunc(a.AllCubeAnalyses, func(o domain.DoublingCubeAnalysis) bool { return o.AnalysisEngine == "XG" && o.AnalysisDepth == depth })
	}
	// An entry beside one that already bears the name is another evaluation.
	beside := cubes(xgRollerPlus)
	renameCube := func(d *domain.DoublingCubeAnalysis) {
		if !beside || d.AnalysisDepth != xgRollerLevel {
			changed = rename(d.AnalysisEngine, &d.AnalysisDepth) || changed
		}
	}
	if d := a.DoublingCubeAnalysis; d != nil {
		renameCube(d)
	}
	for i := range a.AllCubeAnalyses {
		renameCube(&a.AllCubeAnalyses[i])
	}
	named := func(m domain.CheckerMove) string {
		rename(m.AnalysisEngine, &m.AnalysisDepth)
		return m.AnalysisDepth
	}
	next := make([]domain.CheckerSourceAnalysis, len(a.AllCheckerAnalyses))
	for i, s := range a.AllCheckerAnalyses {
		rename(s.AnalysisEngine, &s.AnalysisDepth)
		next[i] = renameSource(s, func(_ int, m domain.CheckerMove) string { return named(m) })
	}
	return RenameSources(a, next, named) || changed
}

// renameSource is s with its plays under the level names name gives them,
// labelled by the deepest (CheckerSourcesOf) when one changed.
func renameSource(s domain.CheckerSourceAnalysis, name func(i int, m domain.CheckerMove) string) domain.CheckerSourceAnalysis {
	s.Moves = slices.Clone(s.Moves)
	changed := false
	for i := range s.Moves {
		if n := name(i, s.Moves[i]); n != s.Moves[i].AnalysisDepth {
			s.Moves[i].AnalysisDepth, changed = n, true
		}
	}
	if changed {
		s.AnalysisDepth = s.Moves[0].AnalysisDepth
		for _, m := range s.Moves {
			if domain.AnalysisDepthRank(m.AnalysisDepth) > domain.AnalysisDepthRank(s.AnalysisDepth) {
				s.AnalysisDepth = m.AnalysisDepth
			}
		}
		rankRolloutsFirst(s.Moves)
	}
	return s
}

// RenameSource is renameSource for the names of each play of s, in order.
func RenameSource(s domain.CheckerSourceAnalysis, names []string) domain.CheckerSourceAnalysis {
	return renameSource(s, func(i int, _ domain.CheckerMove) string { return names[i] })
}

// RenameSources gives a the sources next, its own in the same order under other
// level names, and the merged view the names its plays now have there; other
// names a play no source holds. It reports whether a changed.
//
// A set holds one source per engine and level: one that would take the label of
// another, with a play the two do not evaluate alike, keeps its names, as
// dropping either would lose an evaluation.
func RenameSources(a *domain.PositionAnalysis, next []domain.CheckerSourceAnalysis, other func(domain.CheckerMove) string) bool {
	was := a.AllCheckerAnalyses
	relabelled := func(i int) bool { return sourceNames(was[i]) != sourceNames(next[i]) }
	for again := true; again; {
		again = false
		for i := range next {
			if relabelled(i) && slices.ContainsFunc(next, func(o domain.CheckerSourceAnalysis) bool {
				return o.AnalysisEngine == next[i].AnalysisEngine && o.AnalysisDepth == next[i].AnalysisDepth && !covers(o, next[i]) && !covers(next[i], o)
			}) {
				next[i], again = was[i], true
			}
		}
	}
	changed := false
	if ca := a.CheckerAnalysis; ca != nil {
		for i, m := range ca.Moves {
			name, held := m.AnalysisDepth, false
			for j, s := range was {
				at := slices.IndexFunc(s.Moves, func(o domain.CheckerMove) bool { return o.AnalysisDepth == m.AnalysisDepth && sameFigures(o, m) })
				if at < 0 {
					continue
				}
				held = true
				if !relabelled(j) {
					name = m.AnalysisDepth
					break
				}
				k := slices.IndexFunc(next[j].Moves, func(o domain.CheckerMove) bool { return sameFigures(o, m) })
				name = next[j].Moves[k].AnalysisDepth
			}
			if !held {
				name = other(m)
			}
			if name != m.AnalysisDepth {
				ca.Moves[i].AnalysisDepth, changed = name, true
			}
		}
		if changed {
			rankRolloutsFirst(ca.Moves)
		}
	}
	for i := range next {
		if relabelled(i) {
			a.AllCheckerAnalyses = onePerSource(next)
			return true
		}
	}
	return changed
}

func sourceNames(s domain.CheckerSourceAnalysis) string {
	names := []string{s.AnalysisDepth}
	for _, m := range s.Moves {
		names = append(names, m.Move, m.AnalysisDepth)
	}
	return strings.Join(names, "\n")
}

// covers reports whether s evaluates every play of o as o does.
func covers(s, o domain.CheckerSourceAnalysis) bool {
	for _, m := range o.Moves {
		if !slices.ContainsFunc(s.Moves, func(n domain.CheckerMove) bool { return sameFigures(n, m) }) {
			return false
		}
	}
	return true
}

// sameFigures reports whether a and b evaluate one play of one engine alike at
// storage precision, whatever the names of their levels.
func sameFigures(a, b domain.CheckerMove) bool {
	return a.AnalysisEngine == b.AnalysisEngine && a.Move == b.Move && RoundToMillipoint(a.Equity) == RoundToMillipoint(b.Equity) &&
		RoundToHundredthPercent(a.PlayerWinChance) == RoundToHundredthPercent(b.PlayerWinChance) &&
		RoundToHundredthPercent(a.PlayerGammonChance) == RoundToHundredthPercent(b.PlayerGammonChance) &&
		RoundToHundredthPercent(a.OpponentGammonChance) == RoundToHundredthPercent(b.OpponentGammonChance)
}

// rankRolloutsFirst ranks again the candidates of one engine when some are
// rollouts and others XG Rollers, as an import ranks them. "Book" is one of
// them or the opening book, which ranks under a rollout all the same.
func rankRolloutsFirst(moves []domain.CheckerMove) {
	rollout, roller := false, false
	for _, m := range moves {
		if m.AnalysisEngine != moves[0].AnalysisEngine {
			return
		}
		rollout = rollout || m.AnalysisDepth == "Rollout"
		roller = roller || strings.HasPrefix(m.AnalysisDepth, xgRollerLevel) || m.AnalysisDepth == "Book"
	}
	if rollout && roller {
		RankCheckerMovesDepthFirst(moves)
	}
}

// onePerSource drops a source whose every play another of its engine and level
// evaluates alike, and gives no set at all for a single source
// (MergeCheckerSources).
func onePerSource(sources []domain.CheckerSourceAnalysis) []domain.CheckerSourceAnalysis {
	var kept []domain.CheckerSourceAnalysis
	for _, s := range sources {
		at := slices.IndexFunc(kept, func(k domain.CheckerSourceAnalysis) bool {
			return k.AnalysisEngine == s.AnalysisEngine && k.AnalysisDepth == s.AnalysisDepth && (covers(k, s) || covers(s, k))
		})
		switch {
		case at < 0:
			kept = append(kept, s)
		case !covers(kept[at], s):
			kept[at] = s
		}
	}
	if len(kept) < 2 {
		return nil
	}
	SortCheckerSources(kept)
	return kept
}

// renamedBy reports whether in is the stored source ex read again under the
// name XG gives its level: the same XG evaluation, ex under a name importers
// gave a level by mistake. Reading the file again then replaces ex instead of
// setting the same figures beside it twice.
func renamedBy(ex, in domain.CheckerSourceAnalysis) bool {
	if ex.AnalysisEngine != "XG" || in.AnalysisEngine != "XG" || len(ex.Moves) != len(in.Moves) ||
		!slices.Contains(misnamedLevels, ex.AnalysisDepth) ||
		domain.AnalysisDepthRank(in.AnalysisDepth) <= domain.AnalysisDepthRank(ex.AnalysisDepth) {
		return false
	}
	for _, m := range in.Moves {
		if !slices.ContainsFunc(ex.Moves, func(s domain.CheckerMove) bool {
			return s.Move == m.Move && RoundToMillipoint(s.Equity) == RoundToMillipoint(m.Equity) &&
				RoundToHundredthPercent(s.PlayerWinChance) == RoundToHundredthPercent(m.PlayerWinChance)
		}) {
			return false
		}
	}
	return true
}

// HasXGRollerPlus reports whether an entry of a is labelled "XG Roller+"
// (domain.XGLevelsReaderVersion).
func HasXGRollerPlus(a *domain.PositionAnalysis) bool {
	if d := a.DoublingCubeAnalysis; d != nil && d.AnalysisDepth == xgRollerPlus {
		return true
	}
	inMoves := func(moves []domain.CheckerMove) bool {
		return slices.ContainsFunc(moves, func(m domain.CheckerMove) bool { return m.AnalysisDepth == xgRollerPlus })
	}
	return slices.ContainsFunc(a.AllCubeAnalyses, func(d domain.DoublingCubeAnalysis) bool { return d.AnalysisDepth == xgRollerPlus }) ||
		a.CheckerAnalysis != nil && inMoves(a.CheckerAnalysis.Moves) ||
		slices.ContainsFunc(a.AllCheckerAnalyses, func(s domain.CheckerSourceAnalysis) bool { return inMoves(s.Moves) })
}
