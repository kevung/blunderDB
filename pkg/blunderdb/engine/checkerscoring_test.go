package engine

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

func mv(move, eng, depth string, eq float64) domain.CheckerMove {
	return domain.CheckerMove{Move: move, AnalysisEngine: eng, AnalysisDepth: depth, Equity: eq}
}

// twoEngineAnalysis is the case the merged view mis-scores: XG rolls its best
// candidates at 4-ply and leaves the weak one at 1-ply; gammonNet's 2-ply
// outranks that label, so the merged view holds gammonNet's equity for the
// weak move beside XG's best.
func twoEngineAnalysis() *domain.PositionAnalysis {
	xg := []domain.CheckerMove{
		mv("13/9 13/10", "XG", "4-ply", 0.100),
		mv("24/20 13/10", "XG", "4-ply", 0.080),
		mv("8/4 6/3", "XG", "1-ply", 0.050),
	}
	gn := []domain.CheckerMove{
		mv("13/9 13/10", "gammonNet", "2-ply", 0.300),
		mv("8/4 6/3", "gammonNet", "2-ply", -0.200),
		mv("24/17", "gammonNet", "2-ply", -0.100),
	}
	merged := MergeCheckerMoves(xg, gn)
	RankCheckerMovesDepthFirst(merged)
	sources := []domain.CheckerSourceAnalysis{
		{AnalysisEngine: "gammonNet", AnalysisDepth: "2-ply", Moves: gn},
		{AnalysisEngine: "XG", AnalysisDepth: "4-ply", Moves: xg},
	}
	return &domain.PositionAnalysis{
		AnalysisType:       "CheckerMove",
		CheckerAnalysis:    &domain.CheckerAnalysis{Moves: merged},
		AllCheckerAnalyses: sources,
	}
}

func playedErrMP(t *testing.T, a *domain.PositionAnalysis, played string) (int64, bool) {
	t.Helper()
	c := PlayedDecisionColumns(a, played, "", nil)
	return c.BestMoveEquityError, !c.BestMoveUnscored
}

func TestPlayedErrorIsMeasuredWithinTheReferenceSource(t *testing.T) {
	a := twoEngineAnalysis()

	// The merged view would charge XG's best (0.100) against gammonNet's
	// -0.200: 300 mp. XG alone says 50.
	if e, ok := playedErrMP(t, a, "8/4 6/3"); !ok || e != 50 {
		t.Fatalf("8/4 6/3: got %d (scored %v), want 50 within XG", e, ok)
	}
	if e, ok := playedErrMP(t, a, "13/9 13/10"); !ok || e != 0 {
		t.Fatalf("XG's best: got %d (scored %v), want 0", e, ok)
	}
}

func TestPlayedErrorFallsBackOnTheFirstSourceThatEvaluatedThePlay(t *testing.T) {
	a := twoEngineAnalysis()
	// XG never listed 24/17; gammonNet did: 0.300 − (−0.100) within gammonNet.
	if e, ok := playedErrMP(t, a, "24/17"); !ok || e != 400 {
		t.Fatalf("24/17: got %d (scored %v), want 400 within gammonNet", e, ok)
	}
	// No source evaluated it: not scored, never guessed.
	if _, ok := playedErrMP(t, a, "6/1 6/2"); ok {
		t.Fatalf("a play no source evaluated must stay unscored")
	}
}

func TestSingleSourceIsScoredAsStored(t *testing.T) {
	// XG's own errors, deliberately not best − equity, must survive: a
	// position one source analysed is its own reference, read as it stands.
	e1, e2 := 0.0123, 0.0456
	moves := []domain.CheckerMove{
		{Move: "13/9 13/10", AnalysisEngine: "XG", AnalysisDepth: "3-ply", Equity: 0.1},
		{Move: "24/20 13/10", AnalysisEngine: "XG", AnalysisDepth: "3-ply", Equity: 0.09, EquityError: &e1, Index: 1},
		{Move: "8/4 6/3", AnalysisEngine: "XG", AnalysisDepth: "3-ply", Equity: 0.05, EquityError: &e2, Index: 2},
	}
	a := &domain.PositionAnalysis{AnalysisType: "CheckerMove", CheckerAnalysis: &domain.CheckerAnalysis{Moves: moves}}
	if e, ok := playedErrMP(t, a, "8/4 6/3"); !ok || e != 46 {
		t.Fatalf("got %d (scored %v), want the stored 46", e, ok)
	}
}

func TestReferenceCheckerMovesPrefersXGOverADeeperLabelOfAnotherEngine(t *testing.T) {
	ref := ReferenceCheckerMoves(twoEngineAnalysis())
	for _, m := range ref {
		if m.AnalysisEngine != "XG" {
			t.Fatalf("reference holds a %s move: %+v", m.AnalysisEngine, m)
		}
	}
	if len(ref) != 3 || ref[0].Move != "13/9 13/10" || ref[2].EquityError == nil || RoundToMillipoint(*ref[2].EquityError) != 0.05 {
		t.Fatalf("reference not ranked as XG ranks it: %+v", ref)
	}
}
