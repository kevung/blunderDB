package former

import (
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
)

// Unknown is the stamp of an analysis whose writer cannot be told: nothing
// rewrites it, and nothing takes it for right.
const Unknown = "unknown"

// StampOf is the stamp a, the analysis of pos held here, leaves with: the
// current schema, or Unknown where it still shows what an earlier release
// could have written. Such a value may have come in unproven (Relayed); it may
// as well be right, an XG Roller read from its file for one. The library does
// not record which, and the receiver needs no more than the doubt.
func StampOf(pos *domain.Position, a *domain.PositionAnalysis) string {
	if Doubtful(pos, a) {
		return Unknown
	}
	return domain.DatabaseVersion
}

// Doubtful reports whether the upgrade of an earlier schema would still change
// a: the trace a wrong value leaves is there.
func Doubtful(pos *domain.Position, a *domain.PositionAnalysis) bool {
	return a != nil && Analysis(pos, clone(a), Source{Version: unstamped})
}

// Settle gives the doubtful values of a those that held, another analysis of
// pos, has of the same evaluation without a doubt, and reports whether a
// changed: what a peer could not prove must not replace what is right here.
// An evaluation held does not have stays as it came.
func Settle(pos *domain.Position, a, held *domain.PositionAnalysis) bool {
	if held == nil || !Doubtful(pos, a) {
		return false
	}
	changed := false
	if heldAsRollerPlus(a, held) {
		// One evaluation tells for all: they were imported together.
		changed = engine.NameXGLevels(a, false)
	}
	twins := cubesOf(held)
	for _, d := range cubesOf(a) {
		if !repairs(pos, d) {
			continue
		}
		for _, h := range twins {
			if sameCube(d, h) && !repairs(pos, h) {
				d.CubelessNoDoubleEquity, d.CubelessDoubleEquity = h.CubelessNoDoubleEquity, h.CubelessDoubleEquity
				changed = true
				break
			}
		}
	}
	return changed
}

func repairs(pos *domain.Position, d *domain.DoublingCubeAnalysis) bool {
	one := *d
	return cubeless.Repair(&domain.PositionAnalysis{DoublingCubeAnalysis: &one}, cubeless.Row{Position: pos})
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
	var out []domain.CheckerMove
	if a.CheckerAnalysis != nil {
		out = append(out, a.CheckerAnalysis.Moves...)
	}
	for _, s := range a.AllCheckerAnalyses {
		out = append(out, s.Moves...)
	}
	return out
}

// sameCube reports whether d and h are one evaluation, but for its level name
// and its cubeless equities.
func sameCube(d, h *domain.DoublingCubeAnalysis) bool {
	return d.AnalysisEngine == h.AnalysisEngine && (d.AnalysisDepth == h.AnalysisDepth || misnamedPlus(d.AnalysisDepth, h.AnalysisDepth)) &&
		d.PlayerWinChances == h.PlayerWinChances && d.PlayerGammonChances == h.PlayerGammonChances &&
		d.PlayerBackgammonChances == h.PlayerBackgammonChances && d.OpponentGammonChances == h.OpponentGammonChances &&
		d.OpponentBackgammonChances == h.OpponentBackgammonChances && d.CubefulNoDoubleEquity == h.CubefulNoDoubleEquity &&
		d.CubefulDoubleTakeEquity == h.CubefulDoubleTakeEquity && d.CubefulDoublePassEquity == h.CubefulDoublePassEquity
}

func misnamedPlus(depth, held string) bool { return depth == "XG Roller" && held == "XG Roller+" }

// heldAsRollerPlus reports whether a names "XG Roller" an evaluation held has
// as XG Roller+: earlier importers gave the first name to the second level.
func heldAsRollerPlus(a, held *domain.PositionAnalysis) bool {
	twins := cubesOf(held)
	for _, d := range cubesOf(a) {
		if slices.ContainsFunc(twins, func(h *domain.DoublingCubeAnalysis) bool {
			return misnamedPlus(d.AnalysisDepth, h.AnalysisDepth) && sameCube(d, h)
		}) {
			return true
		}
	}
	plays := movesOf(held)
	return slices.ContainsFunc(movesOf(a), func(m domain.CheckerMove) bool {
		return slices.ContainsFunc(plays, func(h domain.CheckerMove) bool {
			return misnamedPlus(m.AnalysisDepth, h.AnalysisDepth) && m.AnalysisEngine == h.AnalysisEngine &&
				m.Move == h.Move && m.Equity == h.Equity && m.PlayerWinChance == h.PlayerWinChance
		})
	})
}

// clone copies what Analysis may write.
func clone(a *domain.PositionAnalysis) *domain.PositionAnalysis {
	out := *a
	if a.DoublingCubeAnalysis != nil {
		d := *a.DoublingCubeAnalysis
		out.DoublingCubeAnalysis = &d
	}
	out.AllCubeAnalyses = slices.Clone(a.AllCubeAnalyses)
	if a.CheckerAnalysis != nil {
		c := *a.CheckerAnalysis
		c.Moves = slices.Clone(c.Moves)
		out.CheckerAnalysis = &c
	}
	out.AllCheckerAnalyses = slices.Clone(a.AllCheckerAnalyses)
	for i := range out.AllCheckerAnalyses {
		out.AllCheckerAnalyses[i].Moves = slices.Clone(out.AllCheckerAnalyses[i].Moves)
	}
	return &out
}
