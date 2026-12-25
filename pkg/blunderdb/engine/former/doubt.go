package former

import (
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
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

// Doubtful reports whether a shows the trace a wrong value leaves: the upgrade
// of an earlier schema would still change it, or a file import of XG names a
// level "Book", the opening book or an XG Roller under its former name.
func Doubtful(pos *domain.Position, a *domain.PositionAnalysis) bool {
	return a != nil && (Analysis(pos, clone(a), Source{Version: unstamped}) || maybeMisnamedBook(pos, a))
}

func maybeMisnamedBook(pos *domain.Position, a *domain.PositionAnalysis) bool {
	if pos.IndividuallyImported || pasted(a) {
		return false
	}
	book := func(engineName, depth string) bool { return depth == "Book" && isXG(engineName) }
	return slices.ContainsFunc(cubesOf(a), func(d *domain.DoublingCubeAnalysis) bool { return book(d.AnalysisEngine, d.AnalysisDepth) }) ||
		slices.ContainsFunc(movesOf(a), func(m domain.CheckerMove) bool { return book(m.AnalysisEngine, m.AnalysisDepth) })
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
