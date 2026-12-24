package engine

import (
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// What a checker play costs is measured inside one source: one engine at one
// depth, its best candidate against the played one (ADR-0124). The merged view
// (CheckerAnalysis) lists each move at the deepest depth any engine gave it,
// and depth labels of two engines are not comparable — a gammonNet "2-ply" is
// not deeper than an XG "1-ply" — so an error read from it may subtract one
// engine's equity from another's. The merged view is shown, never scored.

// ReferenceCheckerMoves is the candidate list a position's checker plays are
// scored against: the first source in SortCheckerSources order (XG, then
// GNUbg, then the others, the deeper first within an engine), ranked as its
// engine ranks it. Without stored sources the merged view is its own source
// and is returned as it stands, so a position one source analysed keeps the
// errors that source wrote; a merged view mixing engines written before the
// sources were kept is left as it is too, what each engine said being lost.
func ReferenceCheckerMoves(a *domain.PositionAnalysis) []domain.CheckerMove {
	sources := sortedCheckerSources(a)
	if sources == nil {
		return mergedCheckerMoves(a)
	}
	return rankedSourceMoves(sources[0])
}

// ScoringCheckerMoves is the candidate list that scores playedMove from pos:
// the reference source (ReferenceCheckerMoves) when it evaluated the play,
// else the first other source, in the same order, that did — the error then
// measured entirely within that source. When no source evaluated it the
// reference is returned, where the play is not found and goes unscored. pos
// may be nil (PlayedCandidate).
func ScoringCheckerMoves(a *domain.PositionAnalysis, pos *domain.Position, playedMove string) []domain.CheckerMove {
	sources := sortedCheckerSources(a)
	if sources == nil {
		return mergedCheckerMoves(a)
	}
	ref := rankedSourceMoves(sources[0])
	if playedMove == "" || PlayedCandidate(pos, ref, playedMove) != nil {
		return ref
	}
	for _, s := range sources[1:] {
		if moves := rankedSourceMoves(s); PlayedCandidate(pos, moves, playedMove) != nil {
			return moves
		}
	}
	return ref
}

// sortedCheckerSources is a's stored sources in SortCheckerSources order, nil
// when it stores none. The stored set is sorted already; a copy is sorted
// again so that a set built by hand scores as a stored one does.
func sortedCheckerSources(a *domain.PositionAnalysis) []domain.CheckerSourceAnalysis {
	if a == nil || len(a.AllCheckerAnalyses) == 0 {
		return nil
	}
	sources := slices.Clone(a.AllCheckerAnalyses)
	SortCheckerSources(sources)
	return sources
}

func mergedCheckerMoves(a *domain.PositionAnalysis) []domain.CheckerMove {
	if a == nil || a.CheckerAnalysis == nil {
		return nil
	}
	return a.CheckerAnalysis.Moves
}

// rankedSourceMoves is a copy of s's moves with their indices and errors
// measured from s's own best move. Moves that already carry the errors of a
// ranking are read as they stand: the source alone would be, and its errors
// must not depend on another one standing beside it.
func rankedSourceMoves(s domain.CheckerSourceAnalysis) []domain.CheckerMove {
	moves := slices.Clone(s.Moves)
	for i := range moves {
		if moves[i].AnalysisEngine == "" {
			moves[i].AnalysisEngine = s.AnalysisEngine
		}
	}
	if !scoredFromFirst(moves) {
		RankCheckerMovesDepthFirst(moves)
	}
	return moves
}
