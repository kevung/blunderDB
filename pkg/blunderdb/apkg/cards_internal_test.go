package apkg

import (
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// Le verso chiffre le coup joué, pas un autre de même forme qui frappe
// autrement : 4-1, « 6/2 2/1* » n'est pas « 6/5* 5/1* ».
func TestBack_ErreurDuCoupJoueSelonSesPrises(t *testing.T) {
	start := domain.InitializePosition()
	p := &start
	p.DecisionType = domain.CheckerAction
	p.Dice = [2]int{4, 1}
	p.Board.Points[5] = domain.Point{Checkers: 1, Color: domain.White}
	p.Board.Points[1] = domain.Point{Checkers: 1, Color: domain.White}
	a := &domain.PositionAnalysis{
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: "6/5* 5/1*", Equity: 0.10, AnalysisEngine: "XG"},
			{Move: "6/2 2/1*", Equity: 0.02, AnalysisEngine: "XG"},
		}},
		PlayedMoves: []string{"6/2/1*"},
	}
	_, _, played := back(p, a, "en")
	if !strings.Contains(played, "0.080") {
		t.Errorf("verso : %q, attendu l'erreur 0.080 du coup à une prise", played)
	}
}

// Un coup joué sans marque, de source inconnue, suit ses pas : « 6/2 2/1 » passe
// par le blot de 2 et y frappe. C'est le « 6/2* 2/1 » de gammonNet, pas son
// « 6/5 5/1 » de même forme.
func TestBack_UnCoupSansMarqueSuitSesPas(t *testing.T) {
	start := domain.InitializePosition()
	p := &start
	p.DecisionType = domain.CheckerAction
	p.Dice = [2]int{4, 1}
	p.Board.Points[1] = domain.Point{Color: domain.None}
	p.Board.Points[2] = domain.Point{Checkers: 1, Color: domain.White}
	a := &domain.PositionAnalysis{
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: "6/5 5/1", Equity: 0.10, AnalysisEngine: "gammonNet v1.7.0"},
			{Move: "6/2* 2/1", Equity: 0.03, AnalysisEngine: "gammonNet v1.7.0"},
		}},
		PlayedMoves: []string{"6/2 2/1"},
	}
	_, _, played := back(p, a, "en")
	if !strings.Contains(played, "0.070") {
		t.Errorf("verso : %q, attendu l'erreur 0.070 du coup qui frappe sur 2", played)
	}
}

// Deux moteurs : XG note son meilleur coup en 4-ply et le coup joué en 1-ply ;
// gammonNet donne au coup joué −0,200 en 2-ply, une étiquette que la vue
// fusionnée place au-dessus du 1-ply d'XG. L'erreur se lit dans XG seul :
// 0,100 − 0,050, jamais 0,100 − (−0,200).
func TestBack_ErreurMesureeDansUnSeulMoteur(t *testing.T) {
	start := domain.InitializePosition()
	p := &start
	p.DecisionType = domain.CheckerAction
	p.Dice = [2]int{4, 3}
	mv := func(move, eng, depth string, eq float64) domain.CheckerMove {
		return domain.CheckerMove{Move: move, AnalysisEngine: eng, AnalysisDepth: depth, Equity: eq}
	}
	xg := []domain.CheckerMove{
		mv("13/9 13/10", "XG", "4-ply", 0.100),
		mv("24/20 13/10", "XG", "4-ply", 0.080),
		mv("8/4 6/3", "XG", "1-ply", 0.050),
	}
	gn := []domain.CheckerMove{
		mv("13/9 13/10", "gammonNet", "2-ply", 0.300),
		mv("8/4 6/3", "gammonNet", "2-ply", -0.200),
	}
	merged := engine.MergeCheckerMoves(xg, gn)
	engine.RankCheckerMovesDepthFirst(merged)
	a := &domain.PositionAnalysis{
		AnalysisType:    "CheckerMove",
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: merged},
		AllCheckerAnalyses: []domain.CheckerSourceAnalysis{
			{AnalysisEngine: "gammonNet", AnalysisDepth: "2-ply", Moves: gn},
			{AnalysisEngine: "XG", AnalysisDepth: "4-ply", Moves: xg},
		},
		PlayedMoves: []string{"8/4 6/3"},
	}
	answer, equity, played := back(p, a, "en")
	if answer != "13/9 13/10" || !strings.Contains(equity, "+0.100") {
		t.Errorf("recto : %q %q, attendu le meilleur coup d'XG à +0.100", answer, equity)
	}
	if !strings.Contains(played, "0.050") {
		t.Errorf("verso : %q, attendu l'erreur 0.050 mesurée dans XG, pas 0.300", played)
	}
}
