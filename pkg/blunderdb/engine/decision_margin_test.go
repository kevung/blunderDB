package engine

import (
	"math"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

func TestDecisionMargin(t *testing.T) {
	checker := func(eqs ...float64) *domain.PositionAnalysis {
		ca := &domain.CheckerAnalysis{}
		for _, e := range eqs {
			ca.Moves = append(ca.Moves, domain.CheckerMove{Equity: e})
		}
		return &domain.PositionAnalysis{AnalysisType: "CheckerMove", CheckerAnalysis: ca}
	}
	cube := &domain.PositionAnalysis{AnalysisType: "DoublingCube", DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{
		CubefulNoDoubleEquity: 0.600, CubefulDoubleTakeEquity: 0.640, CubefulDoublePassEquity: 1.000,
	}}
	tooGood := &domain.PositionAnalysis{AnalysisType: "DoublingCube", DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{
		CubefulNoDoubleEquity: 1.100, CubefulDoubleTakeEquity: 1.400, CubefulDoublePassEquity: 1.000,
	}}
	cases := []struct {
		name     string
		ana      *domain.PositionAnalysis
		response bool
		want     float64
		ok       bool
	}{
		{"two best, sorted", checker(0.120, 0.100, -0.300), false, 0.020, true},
		{"two best, unsorted", checker(-0.300, 0.100, 0.120), false, 0.020, true},
		{"tied best", checker(0.050, 0.050), false, 0, true},
		{"single candidate", checker(0.4), false, 0, false},
		{"no analysis", nil, false, 0, false},
		{"double: no double against double/take", cube, false, 0.040, true},
		{"take against pass", cube, true, 0.360, true},
		{"too good: no double against double/pass", tooGood, false, 0.100, true},
		{"cube analysis absent", &domain.PositionAnalysis{AnalysisType: "DoublingCube"}, false, 0, false},
	}
	for _, c := range cases {
		got, ok := DecisionMargin(c.ana, c.response)
		if ok != c.ok || math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: got (%v, %v), want (%v, %v)", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestDecisionMarginIsReadWithinTheReferenceSource(t *testing.T) {
	// gammonNet's 2-ply outranks XG's 1-ply label, so the merged view holds
	// gammonNet's 0.095 for 8/4 6/3 beside XG's 0.100: a 5 mp margin across
	// two engines. XG alone gives 0.100 against 0.080.
	a := twoEngineAnalysis()
	a.AllCheckerAnalyses[0].Moves[1].Equity = 0.095
	a.CheckerAnalysis.Moves = MergeCheckerMoves(a.AllCheckerAnalyses[1].Moves, a.AllCheckerAnalyses[0].Moves)
	m, ok := DecisionMargin(a, false)
	if !ok || RoundToMillipoint(m) != 0.02 {
		t.Fatalf("margin: got %v (ok %v), want 0.020 within XG", m, ok)
	}
}
