package engine

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

func f64(v float64) *float64 { return &v }

// A blob an importer wrote with too good folded into "No Double", or with
// XG's unevaluated marker as a candidate, reads corrected: `repair` then
// rewrites the columns derived from it without a re-import.
func TestDecodeCorrectsImportedVerdicts(t *testing.T) {
	cube := func(engine string, nd, dt, dp float64) domain.PositionAnalysis {
		return domain.PositionAnalysis{AnalysisType: "DoublingCube", DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{
			AnalysisEngine: engine, BestCubeAction: "No Double",
			CubefulNoDoubleEquity: nd, CubefulDoubleTakeEquity: dt, CubefulDoublePassEquity: dp}}
	}
	for _, c := range []struct {
		a    domain.PositionAnalysis
		want string
	}{
		{cube("XG", 1.2, 1.6, 1.0), "Too good to double, pass"},
		{cube("XG", 1.2, 0.9, 1.0), "Too good to double, take"},
		{cube("BGBlitz", 1.2, 1.6, 1.0), "Too good to double, pass"},
		{cube("XG", 0.6, 0.4, 1.0), "No Double"},
	} {
		blob, err := EncodeAnalysisForStorage(&c.a)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeAnalysisFromStorage(blob)
		if err != nil {
			t.Fatal(err)
		}
		if l := got.DoublingCubeAnalysis.BestCubeAction; l != c.want {
			t.Errorf("%s %+v: decoded %q, want %q", c.a.DoublingCubeAnalysis.AnalysisEngine, *c.a.DoublingCubeAnalysis, l, c.want)
		}
		if col := PopulateAnalysisColumns(&got, "", "", nil).BestCubeAction; col != c.want {
			t.Errorf("column %q, want %q", col, c.want)
		}
	}

	checker := domain.PositionAnalysis{AnalysisType: "CheckerMove", PlayedMoves: []string{"8/6"},
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Index: 0, AnalysisEngine: "XG", Move: "13/11", Equity: 0.1},
			{Index: 1, AnalysisEngine: "XG", Move: "24/22", Equity: 0.05, EquityError: f64(0.05)},
			{Index: 2, AnalysisEngine: "XG", AnalysisDepth: "-100", Move: "8/6", Equity: -1000, EquityError: f64(1000.1)},
		}}}
	blob, err := EncodeAnalysisForStorage(&checker)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeAnalysisFromStorage(blob)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.CheckerAnalysis.Moves); n != 2 {
		t.Fatalf("%d candidates after decode, want 2", n)
	}
	c := PopulateAnalysisColumns(&got, "8/6", "", nil)
	if !c.BestMoveUnscored || c.BestMoveErrorArg() != nil {
		t.Fatalf("played move scored by the sentinel: unscored=%v error=%v", c.BestMoveUnscored, c.BestMoveErrorArg())
	}
}
