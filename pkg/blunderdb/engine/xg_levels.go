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
	renameMoves := func(moves []domain.CheckerMove) bool {
		changed := false
		for i := range moves {
			changed = rename(moves[i].AnalysisEngine, &moves[i].AnalysisDepth) || changed
		}
		if changed {
			rankRolloutsFirst(moves)
		}
		return changed
	}

	changed := false
	if d := a.DoublingCubeAnalysis; d != nil {
		changed = rename(d.AnalysisEngine, &d.AnalysisDepth)
	}
	for i := range a.AllCubeAnalyses {
		changed = rename(a.AllCubeAnalyses[i].AnalysisEngine, &a.AllCubeAnalyses[i].AnalysisDepth) || changed
	}
	if ca := a.CheckerAnalysis; ca != nil {
		changed = renameMoves(ca.Moves) || changed
	}
	sources := false
	for i := range a.AllCheckerAnalyses {
		s := &a.AllCheckerAnalyses[i]
		renamed := rename(s.AnalysisEngine, &s.AnalysisDepth)
		if renameMoves(s.Moves) {
			renamed = true
			// A source is labelled by its deepest move (CheckerSourcesOf).
			for _, m := range s.Moves {
				if domain.AnalysisDepthRank(m.AnalysisDepth) > domain.AnalysisDepthRank(s.AnalysisDepth) {
					s.AnalysisDepth = m.AnalysisDepth
				}
			}
		}
		sources = renamed || sources
	}
	if sources {
		a.AllCheckerAnalyses = onePerSource(a.AllCheckerAnalyses)
	}
	return changed || sources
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

// onePerSource keeps one entry per engine and depth, the one with the most
// candidates, and no set at all for a single source (MergeCheckerSources).
func onePerSource(sources []domain.CheckerSourceAnalysis) []domain.CheckerSourceAnalysis {
	var kept []domain.CheckerSourceAnalysis
	for _, s := range sources {
		at := slices.IndexFunc(kept, func(k domain.CheckerSourceAnalysis) bool {
			return k.AnalysisEngine == s.AnalysisEngine && k.AnalysisDepth == s.AnalysisDepth
		})
		switch {
		case at < 0:
			kept = append(kept, s)
		case len(s.Moves) > len(kept[at].Moves):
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
