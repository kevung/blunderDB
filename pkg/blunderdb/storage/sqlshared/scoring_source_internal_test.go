package sqlshared

import (
	"math"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// twoSourcePlay is a 4-2 with White blots on 11 and 7. XG ranks its candidates
// at 4-ply and writes "13/7*" and "13/11* 11/7*", two plays of one shape that
// only the board tells apart; gammonNet, at 2-ply, wrote the played move as
// the match recorded it, "13/9 9/7*", and has its own best.
func twoSourcePlay() (*domain.Position, *domain.PositionAnalysis) {
	start := domain.InitializePosition()
	pos := &start
	pos.DecisionType = domain.CheckerAction
	pos.Dice = [2]int{4, 2}
	pos.Board.Points[11] = domain.Point{Checkers: 1, Color: domain.White}
	pos.Board.Points[7] = domain.Point{Checkers: 1, Color: domain.White}
	mv := func(move, eng, depth string, eq float64) domain.CheckerMove {
		return domain.CheckerMove{Move: move, AnalysisEngine: eng, AnalysisDepth: depth, Equity: eq}
	}
	xg := []domain.CheckerMove{
		mv("8/4 6/4", "XG", "4-ply", 0.100),
		mv("13/7*", "XG", "4-ply", 0.080),
		mv("13/11* 11/7*", "XG", "4-ply", 0.060),
	}
	gn := []domain.CheckerMove{
		mv("24/20 24/22", "gammonNet", "2-ply", 0.300),
		mv("13/9 9/7*", "gammonNet", "2-ply", -0.200),
	}
	merged := engine.MergeCheckerMoves(xg, gn)
	engine.RankCheckerMovesDepthFirst(merged)
	return pos, &domain.PositionAnalysis{
		AnalysisType:    "CheckerMove",
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: merged},
		AllCheckerAnalyses: []domain.CheckerSourceAnalysis{
			{AnalysisEngine: "gammonNet", AnalysisDepth: "2-ply", Moves: gn},
			{AnalysisEngine: "XG", AnalysisDepth: "4-ply", Moves: xg},
		},
	}
}

// From its position, "13/9 9/7*" is XG's "13/7*": scored within XG at 20 mp,
// beside XG's best, as the stored error column scores it. Read as text alone
// the two XG plays of its shape cannot be told apart and gammonNet, which
// wrote it verbatim, would score it.
func TestCheckerPlayError_ChoisitLaSourceParLePlateau(t *testing.T) {
	pos, a := twoSourcePlay()
	played := "13/9 9/7*"
	e, ok := checkerPlayError(a, pos, played)
	if !ok || math.Round(e*1000) != 20 {
		t.Fatalf("erreur depuis la position : %v (ok %v), attendu 0.020 dans XG", e, ok)
	}
	col := engine.PlayedDecisionColumns(a, played, "", pos)
	if col.BestMoveUnscored || col.BestMoveEquityError != 20 {
		t.Fatalf("colonne stockée %+v, attendu 20 comme checkerPlayError", col)
	}
	if best, _ := bestPlay(a, pos, "checker", played, ""); best != "8/4 6/4" {
		t.Fatalf("meilleur coup %q, attendu celui d'XG qui note le coup", best)
	}
	if got := decisionCosts(a, pos, "checker", played, ""); len(got) != 3 || math.Round(got[1]*1000) != 20 || math.Round(got[2]*1000) != 40 {
		t.Fatalf("difficulté %v, attendu les coûts d'XG [0 0.02 0.04]", got)
	}
}

// XG never listed the play; gammonNet did. Its loss, its difficulty and the
// best move shown are all gammonNet's: the avoidable mark compares figures of
// one engine, never gammonNet's loss to XG's spread.
func TestDecisionCosts_MemeSourceQueLaPerteDuCoup(t *testing.T) {
	pos, a := twoSourcePlay()
	played := "24/20 24/22"
	e, ok := checkerPlayError(a, pos, played)
	if !ok || e != 0 {
		t.Fatalf("erreur %v (ok %v), attendu 0 : le meilleur de gammonNet", e, ok)
	}
	if got := decisionCosts(a, pos, "checker", played, ""); !reflect.DeepEqual(got, []float64{0, 0.5}) {
		t.Fatalf("difficulté %v, attendu les coûts de gammonNet [0 0.5]", got)
	}
	if best, _ := bestPlay(a, pos, "checker", played, ""); best != "24/20 24/22" {
		t.Fatalf("meilleur coup %q, attendu celui de gammonNet", best)
	}
}
