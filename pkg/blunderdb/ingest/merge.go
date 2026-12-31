package ingest

import (
	"reflect"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// Analysis merge/normalisation: the incoming analysis is merged into the stored
// one (combining checker moves, keeping per-engine cube analyses, unioning
// played moves/cube actions) and move ordering re-normalised. AnalysisStore.Save
// only *replaces*, so WriteMatch loads and merges here first;
// mergeAnalysis(nil, incoming) is the insert-path normalisation. The XG parity
// test holds it byte-faithful.

// mergeCheckerMoves merges two sets of checker moves keyed by move string,
// preferring the higher-depth analysis on conflict, then ranks them deeper
// analysis first (engine.RankCheckerMovesDepthFirst).
func mergeCheckerMoves(existing, incoming []domain.CheckerMove) []domain.CheckerMove {
	result := engine.MergeCheckerMoves(existing, incoming)
	engine.RankCheckerMovesDepthFirst(result)
	return result
}

// rankIncoming ranks the checker moves of an analysis a source file brings,
// deeper analysis first (engine.RankCheckerMovesDepthFirst).
func rankIncoming(a *domain.PositionAnalysis) {
	if a.CheckerAnalysis != nil {
		engine.RankCheckerMovesDepthFirst(a.CheckerAnalysis.Moves)
	}
}

// mergeAnalysis combines incoming into existing (which may be nil when no
// analysis is stored yet for the position) and returns the analysis to persist.
// AnalysisStore.Save then encodes and derives the scalar columns.
func mergeAnalysis(existing *domain.PositionAnalysis, incoming domain.PositionAnalysis) domain.PositionAnalysis {
	a := incoming
	a.LastModifiedDate = time.Now()
	// Ranked before it becomes a source: its errors are measured from equities
	// no store has rounded yet, the same whether it comes first or second.
	rankIncoming(&a)

	if existing != nil {
		a.CreationDate = existing.CreationDate
		engine.KeepsMixedView(existing, &a)

		// Each source keeps its own evaluation, whichever wins the merge.
		a.AllCheckerAnalyses = engine.MergeAnalysisCheckerSources(existing, &a)

		// Merge checker analysis.
		if existing.CheckerAnalysis != nil && a.CheckerAnalysis != nil {
			a.CheckerAnalysis = &domain.CheckerAnalysis{
				Moves: mergeCheckerMoves(existing.CheckerAnalysis.Moves, a.CheckerAnalysis.Moves),
			}
		} else if existing.CheckerAnalysis != nil && a.CheckerAnalysis == nil {
			a.CheckerAnalysis = existing.CheckerAnalysis
		}

		// Every engine's cube analysis is kept, the incoming one replacing
		// its own engine's entry (ADR-0013): the rule of a saved analysis.
		a.DoublingCubeAnalysis, a.AllCubeAnalyses = engine.MergeCubeAnalyses(
			existing.DoublingCubeAnalysis, existing.AllCubeAnalyses,
			a.DoublingCubeAnalysis, a.AllCubeAnalyses)

		// Merge played moves.
		existingPlayedMoves := existing.PlayedMoves
		if existing.PlayedMove != "" && len(existingPlayedMoves) == 0 {
			existingPlayedMoves = []string{existing.PlayedMove}
		}
		incomingPlayedMoves := a.PlayedMoves
		if a.PlayedMove != "" && len(incomingPlayedMoves) == 0 {
			incomingPlayedMoves = []string{a.PlayedMove}
		}
		a.PlayedMoves = engine.UnionPlayed(existingPlayedMoves, incomingPlayedMoves)

		// Merge played cube actions.
		existingCubeActions := existing.PlayedCubeActions
		if existing.PlayedCubeAction != "" && len(existingCubeActions) == 0 {
			existingCubeActions = []string{existing.PlayedCubeAction}
		}
		incomingCubeActions := a.PlayedCubeActions
		if a.PlayedCubeAction != "" && len(incomingCubeActions) == 0 {
			incomingCubeActions = []string{a.PlayedCubeAction}
		}
		a.PlayedCubeActions = engine.UnionCubeActions(existingCubeActions, incomingCubeActions)

		// Rollouts are their own analyses: a caller that does not know them
		// (an import, the frontend saving what it edited) must not drop them.
		a.Rollouts = domain.MergeRollouts(existing.Rollouts, a.Rollouts)

		a.PlayedMove = ""
		a.PlayedCubeAction = ""
		return a
	}

	// Insert path: no existing analysis.
	a.AllCheckerAnalyses = engine.MergeAnalysisCheckerSources(nil, &a)
	if a.CreationDate.IsZero() {
		a.CreationDate = time.Now()
	}
	if a.PlayedMove != "" && len(a.PlayedMoves) == 0 {
		a.PlayedMoves = []string{a.PlayedMove}
		a.PlayedMove = ""
	}
	if a.PlayedCubeAction != "" && len(a.PlayedCubeActions) == 0 {
		a.PlayedCubeActions = []string{a.PlayedCubeAction}
		a.PlayedCubeAction = ""
	}
	return a
}

// withCubelessOf is stored with the cubeless equities of in, when both are one
// evaluation (engine, depth, chances) and only these differ: a file read again
// states what the 2.69.0 repair could only derive from the stored chances. A
// BGBlitz match was stored in match winning chances, cubeful equities and errors
// included, which only the file gives back: its whole analysis is taken.
func withCubelessOf(stored, in *domain.DoublingCubeAnalysis) (domain.DoublingCubeAnalysis, bool) {
	d, r := *stored, domain.PositionAnalysis{DoublingCubeAnalysis: new(domain.DoublingCubeAnalysis)}
	*r.DoublingCubeAnalysis = *in
	engine.RoundAnalysisForStorage(&r)
	in = r.DoublingCubeAnalysis
	if d.AnalysisEngine != in.AnalysisEngine || d.AnalysisDepth != in.AnalysisDepth ||
		d.PlayerWinChances != in.PlayerWinChances || d.PlayerGammonChances != in.PlayerGammonChances ||
		d.PlayerBackgammonChances != in.PlayerBackgammonChances || d.OpponentGammonChances != in.OpponentGammonChances ||
		d.OpponentBackgammonChances != in.OpponentBackgammonChances {
		return d, false
	}
	if d.AnalysisEngine == "BGBlitz" && d != *in {
		return *in, true
	}
	if d.CubelessNoDoubleEquity == in.CubelessNoDoubleEquity && d.CubelessDoubleEquity == in.CubelessDoubleEquity {
		return d, false
	}
	d.CubelessNoDoubleEquity, d.CubelessDoubleEquity = in.CubelessNoDoubleEquity, in.CubelessDoubleEquity
	return d, true
}

// deepenAnalysis folds incoming into existing under the rule of a re-imported
// match: an analysis already stored is replaced only by a strictly deeper one
// (domain.AnalysisDepthRank), and on a tie the stored one stays — the
// opposite tie-break of mergeCheckerMoves, which serves the cross-format
// enrichment where the incoming engine is another one. What existing lacks
// (a candidate move, a cube analysis, a rollout) is added. It returns
// existing itself, unchanged, when incoming brings nothing, so the caller can
// tell a deepened position from an untouched one by pointer.
func deepenAnalysis(existing *domain.PositionAnalysis, incoming domain.PositionAnalysis) *domain.PositionAnalysis {
	if existing == nil {
		a := mergeAnalysis(nil, incoming)
		return &a
	}
	engine.KeepsMixedView(existing, &incoming)
	rankIncoming(&incoming)
	changed := false
	a := *existing

	if incoming.CheckerAnalysis != nil && len(incoming.CheckerAnalysis.Moves) > 0 {
		var moves []domain.CheckerMove
		if existing.CheckerAnalysis != nil {
			moves = append(moves, existing.CheckerAnalysis.Moves...)
		}
		for _, m := range incoming.CheckerAnalysis.Moves {
			at := -1
			for i := range moves {
				if moves[i].Move == m.Move {
					at = i
					break
				}
			}
			switch {
			case at < 0:
				moves = append(moves, m)
				changed = true
			case domain.AnalysisDepthRank(m.AnalysisDepth) > domain.AnalysisDepthRank(moves[at].AnalysisDepth):
				moves[at] = m
				changed = true
			}
		}
		if changed {
			engine.RankCheckerMovesDepthFirst(moves)
			a.CheckerAnalysis = &domain.CheckerAnalysis{Moves: moves}
		}
	}

	if in := incoming.DoublingCubeAnalysis; in != nil {
		cur := existing.DoublingCubeAnalysis
		switch {
		case cur == nil:
			c := *in
			a.DoublingCubeAnalysis = &c
			changed = true
		case cur.AnalysisEngine == in.AnalysisEngine || cur.AnalysisEngine == "" || in.AnalysisEngine == "":
			if domain.AnalysisDepthRank(in.AnalysisDepth) > domain.AnalysisDepthRank(cur.AnalysisDepth) {
				c := *in
				a.DoublingCubeAnalysis = &c
				if len(existing.AllCubeAnalyses) > 0 {
					all := append([]domain.DoublingCubeAnalysis(nil), existing.AllCubeAnalyses...)
					for i := range all {
						if all[i].AnalysisEngine == cur.AnalysisEngine {
							all[i] = c
						}
					}
					a.AllCubeAnalyses = all
				}
				changed = true
			} else if d, ok := withCubelessOf(cur, in); ok {
				a.DoublingCubeAnalysis = &d
				if len(existing.AllCubeAnalyses) > 0 {
					a.AllCubeAnalyses = append([]domain.DoublingCubeAnalysis(nil), existing.AllCubeAnalyses...)
					for i := range a.AllCubeAnalyses {
						if e, ok := withCubelessOf(&a.AllCubeAnalyses[i], in); ok {
							a.AllCubeAnalyses[i] = e
						}
					}
				}
				changed = true
			}
		default:
			all := existing.AllCubeAnalyses
			if len(all) == 0 {
				all = []domain.DoublingCubeAnalysis{*cur}
			}
			all = append([]domain.DoublingCubeAnalysis(nil), all...)
			at := -1
			for i := range all {
				if all[i].AnalysisEngine == in.AnalysisEngine {
					at = i
					break
				}
			}
			switch {
			case at < 0:
				all = append(all, *in)
				changed = true
			case domain.AnalysisDepthRank(in.AnalysisDepth) > domain.AnalysisDepthRank(all[at].AnalysisDepth):
				all[at] = *in
				changed = true
			default:
				if e, ok := withCubelessOf(&all[at], in); ok {
					all[at] = e
					changed = true
				}
			}
			if changed {
				engine.SortCubeAnalysesByEngine(all)
				a.AllCubeAnalyses = all
			}
		}
	}

	if len(incoming.Rollouts) > 0 {
		// Existing is passed as MergeRollouts' incoming side so that it wins
		// a tie in games, as every stored analysis does under this rule; a
		// new signature or a longer series of a known one still comes in.
		if merged := domain.MergeRollouts(incoming.Rollouts, existing.Rollouts); !reflect.DeepEqual(merged, existing.Rollouts) {
			a.Rollouts = merged
			changed = true
		}
	}

	// Every source comes in beside the others, a shallower one too: what
	// deepens the merged view is decided above, what a source is by engine.
	if sources := engine.MergeAnalysisCheckerSources(existing, &incoming); !reflect.DeepEqual(sources, existing.AllCheckerAnalyses) {
		a.AllCheckerAnalyses = sources
		changed = true
	}

	if !changed {
		return existing
	}
	a.LastModifiedDate = time.Now()
	return &a
}
