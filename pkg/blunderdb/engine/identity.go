package engine

import (
	"slices"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Identity names an analysis engine this build runs or once ran, and holds the rules that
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

// GammonNet names the engine this build once analysed with, GammonNetVersion the
// last label it wrote.
const (
	GammonNet        = "gammonNet"
	GammonNetVersion = GammonNet + " v1.9.0"
)

// retired are the engines no analysis is made with any more. Their entries
// stay attributed and readable, and never stand in the way of a new analysis
// (Relaunch).
var retired = []Identity{{Name: GammonNet, Version: GammonNetVersion}}

// Retired lists the retired engines.
func Retired() []Identity { return slices.Clone(retired) }

// IsRetired reports whether label is a retired engine's, at any version. An
// entry without a label is not: it may be XG's, pasted without its version line
// or imported by an early build, and keeps its place.
func IsRetired(label string) bool {
	return ownsAny(retired, label)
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
	return OwnedBy(a, id)
}

// OwnedBy reports whether every entry of a's primary view was written by one
// of ids. An analysis with no entry at all is nobody's and answers false.
func OwnedBy(a *domain.PositionAnalysis, ids ...Identity) bool {
	owned, sawAny := true, false
	eachEntry(a, func(label, _ string) {
		sawAny = true
		owned = owned && ownsAny(ids, label)
	})
	return sawAny && owned
}

func ownsAny(ids []Identity, label string) bool {
	return slices.ContainsFunc(ids, func(id Identity) bool { return id.Owns(label) })
}

// Holds reports whether any entry of a, primary or kept beside it, was written
// by this engine.
func (id Identity) Holds(a *domain.PositionAnalysis) bool {
	holds := false
	visit := func(label, _ string) { holds = holds || id.Owns(label) }
	eachEntry(a, visit)
	eachSource(a, visit)
	return holds
}

// IsStale reports whether one of this engine's own entries in a is either
// older than the running Version or not at targetDepth (the exact
// AnalysisDepth label, so a depth change alone marks rows stale). It is the
// one staleness predicate every re-analysis sweep uses.
//
// peers are the other engines this build runs. Their entries never make this
// engine's stale nor keep it from being so: each is refreshed on its own. Any
// other label is an imported analysis, and a row whose primary view holds one
// is never stale. Only the primary view counts for that: an imported source
// kept beside it alone, in AllCheckerAnalyses or AllCubeAnalyses, does not
// prevent staleness, and Supersede keeps it.
func (id Identity) IsStale(a *domain.PositionAnalysis, targetDepth string, peers ...Identity) bool {
	stale, imported, shared := false, false, false
	eachEntry(a, func(label, depth string) {
		switch {
		case id.Owns(label):
			stale = stale || label != id.Version || depth != targetDepth
		case ownsAny(peers, label):
			shared = true
		default:
			imported = true
		}
	})
	if shared {
		// A peer's entry may hide this engine's from the primary view.
		eachSource(a, func(label, depth string) {
			if id.Owns(label) {
				stale = stale || label != id.Version || depth != targetDepth
			}
		})
	}
	return stale && !imported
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

// eachSource visits the labels of the entries kept beside a's primary view.
func eachSource(a *domain.PositionAnalysis, visit func(label, depth string)) {
	if a == nil {
		return
	}
	for _, s := range a.AllCheckerAnalyses {
		visit(s.AnalysisEngine, s.AnalysisDepth)
	}
	for _, c := range a.AllCubeAnalyses {
		visit(c.AnalysisEngine, c.AnalysisDepth)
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
// A verdict never becomes the position's main source in the place of another
// engine's (leads): it then stands beside it, among the sources, and the view
// the columns are derived from stays as it was.
//
// A row that MixesEngines is returned as it stands: the verdict of a play has
// nowhere to stand there but among the moves the errors are measured in
// (ADR-0124).
//
// Everything else the row holds is not this engine's to drop and is kept: the
// other engines' entries (ADR-0013), the rollouts (ADR-0060), the moves and
// cube actions played there — they feed the denormalised error columns the
// search reads — the creation date, and the XGID and player names an import
// recorded when the verdict carries none: the XGID is what the Crawford
// repair reads the match state from.
func (id Identity) Supersede(existing *domain.PositionAnalysis, verdict domain.PositionAnalysis) domain.PositionAnalysis {
	return id.supersede(existing, verdict, false)
}

// Relaunch is Supersede for an analysis the user asked for: the verdict becomes
// the position's main source where a retired engine's was, which stays beside
// it. The errors shown are then measured in the verdict, so no writer the user
// did not start an analysis with may call it.
func (id Identity) Relaunch(existing *domain.PositionAnalysis, verdict domain.PositionAnalysis) domain.PositionAnalysis {
	return id.supersede(existing, verdict, true)
}

func (id Identity) supersede(existing *domain.PositionAnalysis, verdict domain.PositionAnalysis, relaunched bool) domain.PositionAnalysis {
	out := verdict
	if out.PlayedMove != "" && len(out.PlayedMoves) == 0 {
		out.PlayedMoves = []string{out.PlayedMove}
	}
	if out.PlayedCubeAction != "" && len(out.PlayedCubeActions) == 0 {
		out.PlayedCubeActions = []string{out.PlayedCubeAction}
	}
	out.PlayedMove, out.PlayedCubeAction = "", ""
	// Ranked before it becomes a source: its errors are measured from
	// equities no store has rounded yet.
	rankVerdict(out.CheckerAnalysis)
	if existing == nil {
		out.AllCheckerAnalyses = MergeAnalysisCheckerSources(nil, &out)
		return out
	}

	kept := id.Without(existing)
	if verdict.CheckerAnalysis != nil && MixesEngines(&kept) {
		return *existing
	}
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
	if out.CheckerAnalysis == nil {
		out.CheckerAnalysis = kept.CheckerAnalysis
	} else if kept.CheckerAnalysis != nil && !id.leads(checkerEngines(existing), checkerEngines(&kept), relaunched) {
		out.CheckerAnalysis = kept.CheckerAnalysis
		out.AnalysisType, out.AnalysisEngineVersion = kept.AnalysisType, kept.AnalysisEngineVersion
		slices.SortStableFunc(out.AllCheckerAnalyses, func(a, b domain.CheckerSourceAnalysis) int {
			return boolRank(id.Owns(a.AnalysisEngine)) - boolRank(id.Owns(b.AnalysisEngine))
		})
		SortCheckerSources(out.AllCheckerAnalyses)
	}

	verdictCube := out.DoublingCubeAnalysis
	out.DoublingCubeAnalysis, out.AllCubeAnalyses = MergeCubeAnalyses(
		kept.DoublingCubeAnalysis, kept.AllCubeAnalyses,
		out.DoublingCubeAnalysis, out.AllCubeAnalyses)
	if verdictCube != nil && kept.DoublingCubeAnalysis != nil && !id.leads(cubeEngines(existing), cubeEngines(&kept), relaunched) {
		out.DoublingCubeAnalysis = kept.DoublingCubeAnalysis
		out.AnalysisType, out.AnalysisEngineVersion = kept.AnalysisType, kept.AnalysisEngineVersion
	}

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

// MixesEngines reports a view of the candidate moves merged from several engines
// that keeps no source apart, as they were written before the sources were kept:
// what each engine said is lost, and such a view is left as it is (ADR-0124).
func MixesEngines(a *domain.PositionAnalysis) bool {
	return len(mergedCheckerMoves(a)) > 0 && CheckerSources(a) == nil
}

// KeepsMixedView withholds incoming's evaluation of the plays from existing
// when existing MixesEngines, and reports whether it did: the rule of a merge
// (a saved, pasted or imported analysis) as Supersede is a verdict's. Whatever
// the engine, its moves could only replace an evaluation of the view, or join
// the moves the errors are measured in (ADR-0124). The row then keeps the type
// and engine it was stored with; the cube, the plays and the rollouts incoming
// brings still merge.
func KeepsMixedView(existing *domain.PositionAnalysis, incoming *domain.PositionAnalysis) bool {
	if existing == nil || len(mergedCheckerMoves(incoming)) == 0 && incoming.AllCheckerAnalyses == nil || !MixesEngines(existing) {
		return false
	}
	incoming.CheckerAnalysis, incoming.AllCheckerAnalyses = nil, nil
	incoming.AnalysisType, incoming.AnalysisEngineVersion = existing.AnalysisType, existing.AnalysisEngineVersion
	return true
}

// leads is the one rule that says whether a verdict of this engine is a
// position's main source, the one its errors are measured in: before names the
// engines the position held, the main one first, and beside those of them that
// are not this engine. An engine of a better EnginePriority always leads;
// otherwise the engine in place stays, and this one leads only where it was the
// main source already, where there is no other, or where a relaunched analysis
// finds a retired engine in place.
func (id Identity) leads(before, beside []string, relaunched bool) bool {
	if len(beside) == 0 {
		return true
	}
	if slices.ContainsFunc(beside, func(l string) bool { return EnginePriority(l) < EnginePriority(id.Version) }) {
		return false
	}
	return id.Owns(before[0]) || (relaunched && IsRetired(before[0]))
}

// BesideRetired reports whether a holds an entry of this engine beside a main
// one of a retired engine's, for the plays or for the cube: what an analysis
// the user asks for again puts in first place (Relaunch).
func (id Identity) BesideRetired(a *domain.PositionAnalysis) bool {
	for _, engines := range [][]string{checkerEngines(a), cubeEngines(a)} {
		if len(engines) > 1 && IsRetired(engines[0]) && id.leads(engines, others(engines, id), true) && slices.ContainsFunc(engines, id.Owns) {
			return true
		}
	}
	return false
}

func others(labels []string, id Identity) []string {
	return slices.DeleteFunc(slices.Clone(labels), id.Owns)
}

// checkerEngines lists the engines that evaluated a's candidate moves, the
// reference of ReferenceCheckerMoves first.
func checkerEngines(a *domain.PositionAnalysis) []string {
	var out []string
	for _, s := range sortedCheckerSources(a) {
		out = append(out, s.AnalysisEngine)
	}
	if out == nil {
		for _, m := range mergedCheckerMoves(a) {
			out = append(out, m.AnalysisEngine)
		}
	}
	return out
}

// cubeEngines is checkerEngines for the cube: the primary analysis first.
func cubeEngines(a *domain.PositionAnalysis) []string {
	var out []string
	if a.DoublingCubeAnalysis != nil {
		out = append(out, a.DoublingCubeAnalysis.AnalysisEngine)
	}
	for _, c := range a.AllCubeAnalyses {
		out = append(out, c.AnalysisEngine)
	}
	return out
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Without is a copy of a holding no checker move nor cube entry this engine
// wrote, at any version; a never shares its slices with it. A primary view this
// engine had a part in falls back to the first source of another engine, or to
// none: what is left of a list mixing the two is not what the other one said.
// A view that would still mix engines without this one stays whole
// (MixesEngines).
func (id Identity) Without(a *domain.PositionAnalysis) domain.PositionAnalysis {
	out := *a
	if a.CheckerAnalysis != nil {
		var moves []domain.CheckerMove
		for _, m := range a.CheckerAnalysis.Moves {
			if !id.Owns(m.AnalysisEngine) {
				moves = append(moves, m)
			}
		}
		if others := id.others(a.AllCheckerAnalyses); len(moves) < len(a.CheckerAnalysis.Moves) && len(others) > 0 {
			moves = rankedSourceMoves(others[0])
		}
		out.CheckerAnalysis = nil
		if len(moves) > 0 {
			out.CheckerAnalysis = &domain.CheckerAnalysis{Moves: moves}
		}
	}
	out.AllCheckerAnalyses = id.others(a.AllCheckerAnalyses)
	if a.AllCheckerAnalyses == nil && MixesEngines(&out) {
		out.CheckerAnalysis = &domain.CheckerAnalysis{Moves: slices.Clone(a.CheckerAnalysis.Moves)}
	}
	var others []domain.DoublingCubeAnalysis
	for _, ca := range a.AllCubeAnalyses {
		if !id.Owns(ca.AnalysisEngine) {
			others = append(others, ca)
		}
	}
	out.AllCubeAnalyses = others
	if c := a.DoublingCubeAnalysis; c != nil && (c.Blank() || id.Owns(c.AnalysisEngine)) {
		out.DoublingCubeAnalysis = nil
		if len(others) > 0 {
			first := others[0]
			out.DoublingCubeAnalysis = &first
		}
	}
	return out
}

// others is sources without this engine's, nil when none is left.
func (id Identity) others(sources []domain.CheckerSourceAnalysis) []domain.CheckerSourceAnalysis {
	var out []domain.CheckerSourceAnalysis
	for _, s := range sources {
		if !id.Owns(s.AnalysisEngine) {
			out = append(out, s)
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
