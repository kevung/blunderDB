package engine

import "github.com/kevung/blunderdb/pkg/blunderdb/domain"

// unevaluatedEquity bounds XG's marker for a candidate it lists without having
// evaluated it — the played move, appended at equity -1000. No evaluated play
// comes near it (an equity never leaves ±3 cubes), so anything at or below it
// is the marker.
const unevaluatedEquity = -999.0

// IsUnevaluatedEquity reports whether a candidate's equity is XG's "not
// evaluated" marker rather than an evaluation: scoring a play against it
// would charge ≈ 1000 points.
func IsUnevaluatedEquity(equity float64) bool { return equity <= unevaluatedEquity }

// NoDoubleLabel names a cube decision whose best play is not to double, from
// its cubeful equities: "Too good to double, …" when playing on is worth more
// than the cash (ND > D/P), the answer to a double then being the cheaper of
// take and pass for the opponent; "No Double" otherwise. A too-good position
// labelled "No Double" reads as one the opponent should take
// (BestCubeVerdict) and is counted among the no-doubles. Playing on worth
// exactly the cash (ND == D/P) is too good when the double is a pass
// (D/T > D/P): "No Double" would make a correct pass a wrong one.
func NoDoubleLabel(nd, dt, dp float64) string {
	switch {
	case nd < dp, nd == dp && dt <= dp:
		return "No Double"
	case dt <= dp:
		return "Too good to double, take"
	default:
		return "Too good to double, pass"
	}
}

// foldsTooGood is the set of engines whose importers wrote too good as "No
// Double": XG, GNUbg and HedgeHog through the shared computeBestCubeAction of
// ingest, BGBlitz through its own mapping. Their stored label is read from the
// equities instead. The other producers (gammonNet, its rollouts, pasted
// text) name too good themselves.
var foldsTooGood = map[string]bool{"XG": true, "GNUbg": true, "HedgeHog": true, "BGBlitz": true}

// correctImportedAnalysis reads a stored analysis as the importers write it
// today, so that a blob written before them yields the same columns once
// `blunderdb repair` recomputes them: a too-good verdict folded into "No
// Double" gets its own label, and XG's unevaluated candidates are dropped —
// the played move among them is then unscored, as any play the analysis
// does not rank. The per-engine views get the same reading as the merged
// one, or the two would disagree on the same engine's verdict.
func correctImportedAnalysis(a *domain.PositionAnalysis) {
	correctCubeLabel(a.DoublingCubeAnalysis)
	for i := range a.AllCubeAnalyses {
		correctCubeLabel(&a.AllCubeAnalyses[i])
	}
	if ca := a.CheckerAnalysis; ca != nil {
		ca.Moves = dropUnevaluatedCandidates(ca.Moves)
	}
	for i := range a.AllCheckerAnalyses {
		a.AllCheckerAnalyses[i].Moves = dropUnevaluatedCandidates(a.AllCheckerAnalyses[i].Moves)
	}
}

func correctCubeLabel(d *domain.DoublingCubeAnalysis) {
	if d != nil && d.BestCubeAction == "No Double" && foldsTooGood[d.AnalysisEngine] {
		d.BestCubeAction = NoDoubleLabel(d.CubefulNoDoubleEquity, d.CubefulDoubleTakeEquity, d.CubefulDoublePassEquity)
	}
}

// dropUnevaluatedCandidates returns moves without the candidates XG listed
// unevaluated (IsUnevaluatedEquity). When the first candidate was one, the
// errors of the others are measured again from the first remaining, the
// candidates being ranked best first.
func dropUnevaluatedCandidates(moves []domain.CheckerMove) []domain.CheckerMove {
	firstDropped, found := false, false
	for i, m := range moves {
		if IsUnevaluatedEquity(m.Equity) {
			found = true
			firstDropped = firstDropped || i == 0
		}
	}
	if !found {
		return moves
	}
	kept := make([]domain.CheckerMove, 0, len(moves)-1)
	for _, m := range moves {
		if !IsUnevaluatedEquity(m.Equity) {
			kept = append(kept, m)
		}
	}
	if firstDropped && len(kept) > 0 {
		best := kept[0].Equity
		kept[0].EquityError = nil
		for i := 1; i < len(kept); i++ {
			e := best - kept[i].Equity
			kept[i].EquityError = &e
		}
	}
	return kept
}
