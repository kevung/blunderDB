package ingest

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/gnubgparser"
	"github.com/kevung/ogxmparser"
	"github.com/kevung/ogxmparser/ogid"
	"github.com/kevung/xgparser/xgparser"
)

// A cube decision whose best play is not to double is "too good" when playing
// on beats the cash (ND > D/P): folded into "No Double", it reads as a
// position the opponent should take, and every statistic built on the label
// counts it as one.
func TestXGImportLabelsTooGood(t *testing.T) {
	g, err := MapXG("../../../testdata/HsbtMarseille_main_ronde4_LamourDeCaslouGildas_UngerKevin_7p.xg")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, gg := range g.Games {
		for _, mv := range gg.Moves {
			for _, a := range mv.Analyses {
				d := a.DoublingCubeAnalysis
				if d == nil {
					continue
				}
				nd, dt, dp := d.CubefulNoDoubleEquity, d.CubefulDoubleTakeEquity, d.CubefulDoublePassEquity
				if min(dt, dp) > nd || nd <= dp {
					continue
				}
				want := "Too good to double, pass"
				if dt <= dp {
					want = "Too good to double, take"
				}
				if d.BestCubeAction != want {
					t.Fatalf("ND %.3f D/T %.3f D/P %.3f: best cube action %q, want %q", nd, dt, dp, d.BestCubeAction, want)
				}
				seen[want]++
			}
		}
	}
	if seen["Too good to double, pass"] == 0 || seen["Too good to double, take"] == 0 {
		t.Fatalf("fixture no longer holds both kinds of too good: %v", seen)
	}
}

func TestComputeBestCubeActionLabels(t *testing.T) {
	for _, c := range []struct {
		nd, dt, dp float64
		want       string
	}{
		{0.5, 0.8, 1.0, "Double, Take"},
		{0.9, 1.4, 1.0, "Double, Pass"},
		{0.6, 0.4, 1.0, "No Double"},
		{1.2, 1.6, 1.0, "Too good to double, pass"},
		{1.2, 0.9, 1.0, "Too good to double, take"},
		// Playing on worth exactly the cash, the double a pass: the answer
		// the label implies must be pass, a take being worse for the
		// opponent.
		{1.0, 1.6, 1.0, "Too good to double, pass"},
		{1.0, 0.8, 1.0, "No Double"},
	} {
		if _, got := computeBestCubeAction(c.nd, c.dt, c.dp); got != c.want {
			t.Errorf("computeBestCubeAction(%v, %v, %v) = %q, want %q", c.nd, c.dt, c.dp, got, c.want)
		}
	}
}

// BGBlitz names too good itself (TO_GOOD); its answer to a double follows.
func TestBGFTooGoodLabel(t *testing.T) {
	equity := map[string]interface{}{}
	for _, c := range []struct{ other, want string }{
		{"REJECT", "Too good to double, pass"},
		{"ACCEPT", "Too good to double, take"},
	} {
		cube := map[string]interface{}{"stateOnMove": "TO_GOOD", "stateOther": c.other,
			"eqNoDouble": 1.2, "eqDoubleTake": 1.5, "eqDoublePass": 1.0}
		pa := buildBGFCubeAnalysis(equity, cube, "", &domain.Position{})
		if got := pa.DoublingCubeAnalysis.BestCubeAction; got != c.want {
			t.Errorf("TO_GOOD/%s: %q, want %q", c.other, got, c.want)
		}
	}
}

// XG lists a played move it never evaluated with equity -1000: a marker, not
// an equity, so it must never become a candidate whose error is ≈ 999 points.
func TestXGCheckerAnalysisDropsUnevaluatedCandidate(t *testing.T) {
	move := func(a, b int8) [8]int8 { return [8]int8{a, b, -1, -1, -1, -1, -1, -1} }
	analyses := []xgparser.CheckerAnalysis{
		{Move: move(13, 11), Equity: 0.10, AnalysisDepth: 3},
		{Move: move(24, 22), Equity: 0.05, AnalysisDepth: 3},
		{Move: move(8, 6), Equity: -1000, AnalysisDepth: -100},
	}
	pa := buildCheckerAnalysis(analyses, nil, nil)
	if n := len(pa.CheckerAnalysis.Moves); n != 2 {
		t.Fatalf("%d candidates, want 2: %+v", n, pa.CheckerAnalysis.Moves)
	}
	for _, m := range pa.CheckerAnalysis.Moves {
		if m.Equity <= -999 || (m.EquityError != nil && *m.EquityError > 10) {
			t.Fatalf("sentinel kept: %+v", m)
		}
	}
}

// Every importer that labels a cube decision names too good today, and a blob
// one of them wrote before — too good folded into "No Double" — reads with
// the same label: `repair` aligns an old base with a new import of the same
// engine instead of mixing the two conventions.
func TestEveryCubeImporterTooGoodReadsAlike(t *testing.T) {
	const nd, dt, dp = 1.2, 1.6, 1.0
	eq := func(v float64) *float64 { return &v }
	before := ogid.New()
	hh := ogxmCubeAnalysis(&ogxmAnalysis{block: &ogxmparser.Analysis{Currency: ogxmparser.CubefulMoney}},
		&ogxmparser.CubeDecision{NoDoubleEquity: eq(nd), DoubleTakeEquity: eq(dt), DoublePassEquity: eq(dp)},
		&before, domain.Black, 0, false)
	xg := buildDoublingCubeAnalysis(cubeAnalysisParams{Engine: "XG",
		CubefulNoDoubleEquity: nd, CubefulDoubleTakeEquity: dt, CubefulDoublePassEquity: dp})
	gnu := buildGnuBGCubeAnalysis(&gnubgparser.CubeAnalysis{CubefulNoDouble: nd, CubefulDoubleTake: dt, CubefulDoublePass: dp}, "")
	bgb := buildBGFCubeAnalysis(map[string]interface{}{}, map[string]interface{}{"stateOnMove": "TO_GOOD", "stateOther": "REJECT",
		"eqNoDouble": nd, "eqDoubleTake": dt, "eqDoublePass": dp}, "", &domain.Position{})
	const want = "Too good to double, pass"
	for _, d := range []*domain.DoublingCubeAnalysis{&xg, gnu.DoublingCubeAnalysis, hh, bgb.DoublingCubeAnalysis} {
		if d == nil {
			t.Fatal("importer produced no cube analysis")
		}
		if d.BestCubeAction != want {
			t.Errorf("%s import: %q, want %q", d.AnalysisEngine, d.BestCubeAction, want)
		}
		old := *d
		old.BestCubeAction = "No Double"
		blob, err := engine.EncodeAnalysisForStorage(&domain.PositionAnalysis{AnalysisType: "DoublingCube", DoublingCubeAnalysis: &old})
		if err != nil {
			t.Fatal(err)
		}
		got, err := engine.DecodeAnalysisFromStorage(blob)
		if err != nil {
			t.Fatal(err)
		}
		if l := got.DoublingCubeAnalysis.BestCubeAction; l != want {
			t.Errorf("%s blob stored as No Double reads %q, want %q", d.AnalysisEngine, l, want)
		}
	}
}
