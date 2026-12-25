package former

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
)

func plays(level string, equities []float64, errors []float64, names ...string) *domain.PositionAnalysis {
	a := &domain.PositionAnalysis{AnalysisEngineVersion: "XG", CheckerAnalysis: &domain.CheckerAnalysis{}}
	for i, n := range names {
		m := domain.CheckerMove{Index: i, Move: n, AnalysisEngine: "XG", AnalysisDepth: level, Equity: equities[i], PlayerWinChance: 50}
		if i > 0 {
			e := errors[i]
			m.EquityError = &e
		}
		a.CheckerAnalysis.Moves = append(a.CheckerAnalysis.Moves, m)
	}
	return a
}

func withDouble(level string, double float64) *domain.PositionAnalysis {
	return &domain.PositionAnalysis{AnalysisEngineVersion: "XG", DoublingCubeAnalysis: cube("XG", level, 0.680, double)}
}

func text(t *testing.T, a *domain.PositionAnalysis) string {
	t.Helper()
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Whichever of the two came last, one evaluation settles into the better of its
// two copies, and a second pass changes nothing.
func TestSettleKeepsTheBetterCopy(t *testing.T) {
	made, ok := cubeless.Double(cube("XG", "3-ply", 0.680, 0), position())
	if !ok {
		t.Fatal("no table prices the score")
	}
	for name, tc := range map[string]struct{ better, worse *domain.PositionAnalysis }{
		"an XG Roller once named Book":        {withDouble("XG Roller", 1.431), withDouble("Book", 1.431)},
		"and its double, no-double's copy":    {withDouble("XG Roller", 1.431), withDouble("Book", 0.680)},
		"a double given over one made":        {withDouble("3-ply", 1.431), withDouble("3-ply", made)},
		"a millipoint off is given too":       {withDouble("3-ply", made+0.001), withDouble("3-ply", made)},
		"a double made over twice the other":  {withDouble("3-ply", made), withDouble("3-ply", 1.360)},
		"twice, right at money, over a copy":  {withDouble("3-ply", 1.360), withDouble("3-ply", 0.680)},
		"a rollout once a bare code":          {plays("Rollout", []float64{0.1}, nil, "a"), plays("100", []float64{0.1}, nil, "a")},
		"3-ply red once a bare code":          {plays("3-ply", []float64{0.1}, nil, "a"), plays("12", []float64{0.1}, nil, "a")},
		"the error measured before rounding":  {plays("3-ply", []float64{0.5, 0.436}, []float64{0, 0.065}, "a", "b"), plays("3-ply", []float64{0.5, 0.436}, []float64{0, 0.064}, "a", "b")},
		"the source's order of a rounded tie": {plays("3-ply", []float64{0.5, 0.5}, []float64{0, 0.001}, "b", "a"), plays("3-ply", []float64{0.5, 0.5}, []float64{0, 0}, "a", "b")},
		"levels and errors, play by play":     {plays("XG Roller", []float64{0.5, 0.436}, []float64{0, 0.065}, "a", "b"), plays("Book", []float64{0.5, 0.436}, []float64{0, 0.064}, "a", "b")},
	} {
		t.Run(name, func(t *testing.T) {
			want := text(t, tc.better)
			got := clone(tc.worse)
			if !Settle(position(), got, tc.better) || text(t, got) != want {
				t.Errorf("the worse one came: %s, want %s", text(t, got), want)
			}
			if Settle(position(), got, tc.better) {
				t.Error("a second pass changed it")
			}
			got = clone(tc.better)
			if Settle(position(), got, tc.worse) || text(t, got) != want {
				t.Errorf("the better one came: %s, want %s", text(t, got), want)
			}
		})
	}
}

// The merged view and a source may differ by a millipoint on one play: neither
// takes the other's error.
func TestSettleComparesLikeWithLike(t *testing.T) {
	view := func() *domain.PositionAnalysis {
		a := plays("3-ply", []float64{0.5, 0.436}, []float64{0, 0.064}, "a", "b")
		source := plays("3-ply", []float64{0.5, 0.436}, []float64{0, 0.065}, "a", "b").CheckerAnalysis.Moves
		other := plays("2-ply", []float64{0.4, 0.3}, []float64{0, 0.1}, "b", "a").CheckerAnalysis.Moves
		a.AllCheckerAnalyses = []domain.CheckerSourceAnalysis{
			{AnalysisEngine: "XG", AnalysisDepth: "3-ply", Moves: source}, {AnalysisEngine: "XG", AnalysisDepth: "2-ply", Moves: other}}
		return a
	}
	if a := view(); Settle(position(), a, view()) {
		t.Errorf("two equal contents settled into %s", text(t, a))
	}
}

// A different evaluation follows the ordinary rule: the later change stands.
func TestSettleLeavesAnotherEvaluation(t *testing.T) {
	other := withDouble("Book", 0.680)
	other.DoublingCubeAnalysis.PlayerWinChances += 0.1
	pasteOfOther := withDouble("2-ply", 0.680)
	for name, tc := range map[string]struct{ came, held *domain.PositionAnalysis }{
		"other chances":   {other, withDouble("XG Roller", 1.431)},
		"other level":     {pasteOfOther, withDouble("XG Roller", 1.431)},
		"other play":      {plays("Book", []float64{0.5}, nil, "a"), plays("XG Roller", []float64{0.5}, nil, "b")},
		"other best play": {plays("3-ply", []float64{0.51, 0.436}, []float64{0, 0.074}, "c", "b"), plays("3-ply", []float64{0.5, 0.436}, []float64{0, 0.065}, "a", "b")},
		"nothing is held": {withDouble("Book", 0.680), nil},
	} {
		if Settle(position(), tc.came, tc.held) {
			t.Errorf("%s: settled into %s", name, text(t, tc.came))
		}
	}
}

// "Book" is the opening book or an XG Roller under its former name: no one can
// tell, unless the user pasted it.
func TestBookIsDoubtful(t *testing.T) {
	a := withDouble("Book", 1.431)
	if StampOf(position(), a) != Unknown || StampOf(position(), plays("Book", []float64{0.1}, nil, "a")) != Unknown {
		t.Error("handed on as right")
	}
	a.XGID = "XGID=pasted"
	if StampOf(position(), a) != domain.DatabaseVersion {
		t.Error("a pasted one is doubted")
	}
}

// The upgrade of a value received guesses: it does not contradict the same
// evaluation held here, whatever the date says, even a double worth by chance
// twice the no-double equity.
func TestAValueSentBackStays(t *testing.T) {
	old, _ := released(t)
	for _, since := range []time.Time{{}, RightSince} {
		RightSince = since
		sent := withDouble("XG Roller", 1.360)
		sent.LastModifiedDate = old
		held := clone(sent)
		Relayed(position(), sent, held, Source{})
		if d := sent.DoublingCubeAnalysis; d.AnalysisDepth != "XG Roller" || d.CubelessDoubleEquity != 1.360 {
			t.Errorf("sent back as %s %v", d.AnalysisDepth, d.CubelessDoubleEquity)
		}
		copied := withDouble("XG Roller", 0.680)
		copied.LastModifiedDate = old
		if Relayed(position(), copied, held, Source{}); copied.DoublingCubeAnalysis.CubelessDoubleEquity != 1.360 {
			t.Errorf("the no-double's copy became %v", copied.DoublingCubeAnalysis.CubelessDoubleEquity)
		}
	}
}
