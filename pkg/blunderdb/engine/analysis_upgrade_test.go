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
		{cube("XG", 1.0, 1.6, 1.0), "Too good to double, pass"},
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

// The per-engine views read as the merged one: otherwise the same engine
// gives two verdicts on one position, and its unevaluated candidate stays
// listed under its own name.
func TestDecodeCorrectsPerEngineViews(t *testing.T) {
	xg := domain.DoublingCubeAnalysis{AnalysisEngine: "XG", BestCubeAction: "No Double",
		CubefulNoDoubleEquity: 1.2, CubefulDoubleTakeEquity: 1.6, CubefulDoublePassEquity: 1.0}
	gnu := xg
	gnu.AnalysisEngine = "GNUbg"
	hh := xg
	hh.AnalysisEngine = "HedgeHog"
	hh.CubefulDoubleTakeEquity = 0.9
	moves := []domain.CheckerMove{
		{Index: 0, AnalysisEngine: "XG", Move: "13/11", Equity: 0.1},
		{Index: 1, AnalysisEngine: "XG", AnalysisDepth: "-100", Move: "8/6", Equity: -1000, EquityError: f64(1000.1)},
	}
	a := domain.PositionAnalysis{AnalysisType: "CheckerMove", DoublingCubeAnalysis: &xg,
		AllCubeAnalyses:    []domain.DoublingCubeAnalysis{xg, gnu, hh},
		CheckerAnalysis:    &domain.CheckerAnalysis{Moves: moves},
		AllCheckerAnalyses: []domain.CheckerSourceAnalysis{{AnalysisEngine: "XG", Moves: moves}}}
	blob, err := EncodeAnalysisForStorage(&a)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeAnalysisFromStorage(blob)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Too good to double, pass", "Too good to double, pass", "Too good to double, take"}
	for i, d := range got.AllCubeAnalyses {
		if d.BestCubeAction != want[i] {
			t.Errorf("view %s: %q, want %q", d.AnalysisEngine, d.BestCubeAction, want[i])
		}
	}
	if got.DoublingCubeAnalysis.BestCubeAction != got.AllCubeAnalyses[0].BestCubeAction {
		t.Errorf("merged %q and XG view %q disagree", got.DoublingCubeAnalysis.BestCubeAction, got.AllCubeAnalyses[0].BestCubeAction)
	}
	for _, src := range got.AllCheckerAnalyses {
		for _, m := range src.Moves {
			if IsUnevaluatedEquity(m.Equity) {
				t.Errorf("%s view keeps the unevaluated candidate %+v", src.AnalysisEngine, m)
			}
		}
	}
}
