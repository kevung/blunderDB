package engine

import (
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Identity names an analysis engine this build runs, and holds the rules that
// tell its stored entries from everybody else's. Staleness and replacement
// reason per engine: no rule here lets one engine's verdict outdate, or
// overwrite, an entry another engine wrote (ADR-0013).
type Identity struct {
	// Name is the engine's name as its label spells it, "gammonNet".
	Name string
	// Version is the AnalysisEngine label the running build writes: Name, a
	// space, then what fixes the results. Changing it makes every entry
	// written under another version stale.
	Version string
}

// LabelPrefix opens every label the engine writes, whatever the version: what
// a query on the analysis_engine column narrows on.
func (id Identity) LabelPrefix() string { return id.Name + " " }

// Owns reports whether label is one of this engine's, at any version.
func (id Identity) Owns(label string) bool {
	return strings.HasPrefix(label, id.LabelPrefix())
}

// OwnsAnalysis reports whether every entry of a was written by this engine,
// whatever the version. An analysis with no entry at all is nobody's and
// answers false.
func (id Identity) OwnsAnalysis(a *domain.PositionAnalysis) bool {
	ours, sawAny := true, false
	eachEntry(a, func(label, _ string) {
		sawAny = true
		ours = ours && id.Owns(label)
	})
	return sawAny && ours
}

// IsStale reports whether a's every entry is this engine's own and at least
// one is either older than the running Version or not at targetDepth (the
// exact AnalysisDepth label, so a depth change alone marks rows stale). It is
// the one staleness predicate every re-analysis sweep uses.
//
// An analysis whose primary view holds an entry of any other engine is never
// stale. Only the primary view counts: a source kept beside it alone, in
// AllCheckerAnalyses or AllCubeAnalyses, does not prevent staleness, and
// Supersede keeps it.
func (id Identity) IsStale(a *domain.PositionAnalysis, targetDepth string) bool {
	stale := false
	eachEntry(a, func(label, depth string) {
		stale = stale || label != id.Version || depth != targetDepth
	})
	return stale && id.OwnsAnalysis(a)
}

// eachEntry visits the engine and depth labels of a's primary entries.
func eachEntry(a *domain.PositionAnalysis, visit func(label, depth string)) {
	if a == nil {
		return
	}
	if a.CheckerAnalysis != nil {
		for _, m := range a.CheckerAnalysis.Moves {
			visit(m.AnalysisEngine, m.AnalysisDepth)
		}
	}
	if a.DoublingCubeAnalysis != nil {
		visit(a.DoublingCubeAnalysis.AnalysisEngine, a.DoublingCubeAnalysis.AnalysisDepth)
	}
}

// Supersede is what a verdict of this engine writes over existing, the
// analysis a position already carries (nil when none). It is the one rule
// every writer of a verdict applies — Database.saveAnalysisLocked for the
// CLI and the GUI, rollouts.SaveValuedAnalysis for the serve daemon — so a
// re-analysis leaves the same row whichever mode ran it.
//
// The verdict replaces this engine's earlier entries whatever their depth or
// version: merged by "the deeper entry wins", a sweep at a shallower depth
// would keep the old moves and find the position stale again on every pass.
// Everything else the row holds is not this engine's to drop and is kept: the
// other engines' entries (ADR-0013), the rollouts (ADR-0060), the moves and
// cube actions played there — they feed the denormalised error columns the
// search reads — the creation date, and the XGID and player names an import
// recorded when the verdict carries none: the XGID is what the Crawford
// repair reads the match state from.
func (id Identity) Supersede(existing *domain.PositionAnalysis, verdict domain.PositionAnalysis) domain.PositionAnalysis {
	out := verdict
	if out.PlayedMove != "" && len(out.PlayedMoves) == 0 {
		out.PlayedMoves = []string{out.PlayedMove}
	}
	if out.PlayedCubeAction != "" && len(out.PlayedCubeActions) == 0 {
		out.PlayedCubeActions = []string{out.PlayedCubeAction}
	}
	out.PlayedMove, out.PlayedCubeAction = "", ""
	if existing == nil {
		out.AllCheckerAnalyses = MergeAnalysisCheckerSources(nil, &out)
		rankVerdict(out.CheckerAnalysis)
		return out
	}

	kept := id.without(existing)
	if !kept.CreationDate.IsZero() {
		out.CreationDate = kept.CreationDate
	}
	if out.XGID == "" {
		out.XGID = kept.XGID
	}
	if out.Player1 == "" {
		out.Player1 = kept.Player1
	}
	if out.Player2 == "" {
		out.Player2 = kept.Player2
	}

	out.AllCheckerAnalyses = MergeAnalysisCheckerSources(&kept, &out)
	switch {
	case kept.CheckerAnalysis != nil && out.CheckerAnalysis != nil:
		out.CheckerAnalysis = &domain.CheckerAnalysis{
			Moves: MergeCheckerMoves(kept.CheckerAnalysis.Moves, out.CheckerAnalysis.Moves),
		}
	case out.CheckerAnalysis == nil:
		out.CheckerAnalysis = kept.CheckerAnalysis
	}
	rankVerdict(out.CheckerAnalysis)

	out.DoublingCubeAnalysis, out.AllCubeAnalyses = MergeCubeAnalyses(
		kept.DoublingCubeAnalysis, kept.AllCubeAnalyses,
		out.DoublingCubeAnalysis, out.AllCubeAnalyses)

	played := kept.PlayedMoves
	if kept.PlayedMove != "" && len(played) == 0 {
		played = []string{kept.PlayedMove}
	}
	out.PlayedMoves = UnionPlayed(played, out.PlayedMoves)
	actions := kept.PlayedCubeActions
	if kept.PlayedCubeAction != "" && len(actions) == 0 {
		actions = []string{kept.PlayedCubeAction}
	}
	out.PlayedCubeActions = UnionCubeActions(actions, out.PlayedCubeActions)

	out.Rollouts = domain.MergeRollouts(kept.Rollouts, out.Rollouts)
	return out
}

// without is a copy of a holding no checker move nor cube entry this engine
// wrote, at any version; a never shares its slices with it. A primary cube
// analysis that was this engine's falls back to another engine's entry, or to
// none.
func (id Identity) without(a *domain.PositionAnalysis) domain.PositionAnalysis {
	out := *a
	if a.CheckerAnalysis != nil {
		var moves []domain.CheckerMove
		for _, m := range a.CheckerAnalysis.Moves {
			if !id.Owns(m.AnalysisEngine) {
				moves = append(moves, m)
			}
		}
		out.CheckerAnalysis = nil
		if len(moves) > 0 {
			out.CheckerAnalysis = &domain.CheckerAnalysis{Moves: moves}
		}
	}
	out.AllCheckerAnalyses = nil
	for _, src := range a.AllCheckerAnalyses {
		if !id.Owns(src.AnalysisEngine) {
			out.AllCheckerAnalyses = append(out.AllCheckerAnalyses, src)
		}
	}
	var others []domain.DoublingCubeAnalysis
	for _, ca := range a.AllCubeAnalyses {
		if !id.Owns(ca.AnalysisEngine) {
			others = append(others, ca)
		}
	}
	out.AllCubeAnalyses = others
	if a.DoublingCubeAnalysis != nil && id.Owns(a.DoublingCubeAnalysis.AnalysisEngine) {
		out.DoublingCubeAnalysis = nil
		if len(others) > 0 {
			first := others[0]
			out.DoublingCubeAnalysis = &first
		}
	}
	return out
}

// rankVerdict ranks c's moves by equity (RankCheckerMoves).
func rankVerdict(c *domain.CheckerAnalysis) {
	if c != nil {
		RankCheckerMoves(c.Moves)
	}
}
