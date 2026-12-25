package compare

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// La comparaison porte sur la DÉCISION, pas sur sa notation : deux moteurs qui
// jouent le même coup en le notant différemment sont d'accord.
// ouverture51 : la position de départ, 5-1 pour Noir.
func ouverture51() *domain.Position {
	p := domain.InitializePosition()
	p.Dice = [2]int{5, 1}
	return &p
}

// en41 : 4-1 pour Noir, des blots blancs sur les points donnés, le point 1
// vidé sauf s'il est nommé.
func en41(blots ...int) *domain.Position {
	p := domain.InitializePosition()
	p.Dice = [2]int{4, 1}
	p.Board.Points[1] = domain.Point{Color: domain.None}
	for _, b := range blots {
		p.Board.Points[b] = domain.Point{Checkers: 1, Color: domain.White}
	}
	return &p
}

// Les moteurs n'écrivent pas les actions de videau de la même façon. La
// comparaison porte sur la substance : doubler ou non, pris ou passé.
func TestCubeActionKind_LesDialectesSeRejoignent(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{"No Double", "No double", true},
		{"Double, take", "Double/Take", true},
		{"Double, pass", "Double/Pass", true},
		{"Too good to double, pass", "No double", true},
		{"No double", "Double, take", false},
		{"Double, take", "Double, pass", false},
	} {
		if got := cubeActionKind(tc.a) == cubeActionKind(tc.b); got != tc.same {
			t.Errorf("%q vs %q : même décision = %v, attendu %v", tc.a, tc.b, got, tc.same)
		}
	}
}

func TestAggregate_UnRefusNEstPasUnEchec(t *testing.T) {
	cmp := Aggregate(analyst.Settings{}, []Sample{
		{outcome: refused},
		{outcome: failed},
		{same: true, dis: Disagreement{Phase: "race"}},
		{same: false, dis: Disagreement{Phase: "race", Cost: 0.20}},
	})
	if cmp.Refused != 1 || cmp.Failed != 1 {
		t.Errorf("refusés %d, échecs %d ; attendu 1 et 1", cmp.Refused, cmp.Failed)
	}
	if cmp.Compared != 2 || cmp.SameBest != 1 {
		t.Errorf("comparés %d dont %d d'accord ; attendu 2 et 1", cmp.Compared, cmp.SameBest)
	}
	if cmp.OverThreshold != 1 {
		t.Errorf("au-dessus du seuil : %d, attendu 1", cmp.OverThreshold)
	}
	if b := cmp.ByPhase["race"]; b.Compared != 2 || b.SameBest != 1 {
		t.Errorf("ventilation par phase : %+v", b)
	}
	if len(cmp.Worst) != 1 || cmp.Worst[0].Cost != 0.20 {
		t.Errorf("pires désaccords : %+v", cmp.Worst)
	}
}

// TestCompareOne : la réponse du moteur contre la liste stockée d'un autre
// moteur. Un coup que ce moteur n'a jamais listé ne se tarife pas sur son
// échelle ; un coup stocké sans marque qui peut frapper ou non ne laisse pas un
// plateau unique, il n'y a rien à comparer.
func TestCompareOne(t *testing.T) {
	type coup struct {
		move   string
		equity float64
	}
	midgame := domain.PhaseMiddlegame.String()
	for _, tc := range []struct {
		nom     string
		pos     *domain.Position
		engine  string
		stored  []coup
		gn      string
		phase   string
		same    bool
		refused bool
		cost    float64
	}{
		{"le dialecte n'est pas un désaccord", ouverture51(), "XG", []coup{{"13/7", 0.10}, {"24/18", 0.05}}, "13/8 8/7", domain.PhaseOpening.String(), true, false, 0},
		{"un vrai désaccord est chiffré", ouverture51(), "XG", []coup{{"13/7", 0.10}, {"24/18", 0.05}}, "24/18", domain.PhaseOpening.String(), false, false, 0.05},
		{"un coup non listé ne se tarife pas", ouverture51(), "XG", []coup{{"13/7", 0.10}}, "24/18", domain.PhaseOpening.String(), false, false, 0},
		// Même forme, pas les mêmes pions frappés : deux décisions.
		{"les prises distinguent deux coups", en41(5, 1), "XG", []coup{{"6/5* 5/1*", 0.10}, {"6/2 2/1*", 0.02}}, "6/2 2/1*", midgame, false, false, 0.08},
		// XG écrit ses prises même sans étoile : son « 6/2/1 » ne frappe pas.
		{"le dialecte dit les prises", en41(5), "XG", []coup{{"6/2/1", 0.10}, {"13/9 6/5", 0.04}}, "6/5*/1", midgame, false, false, 0},
		// Un coup gnubg sans marque suit ses pas : « 6/2 2/1 » frappe sur 2.
		{"les pas écrits distinguent deux coups", en41(5, 2), "GNUbg", []coup{{"6/2 2/1", 0.10}, {"6/5 5/1", 0.04}}, "6/5* 5/1", midgame, false, false, 0.06},
		{"un coup ambigu ne se compare pas", en41(2), "GNUbg", []coup{{"6/1", 0.10}}, "6/5 5/1", midgame, false, true, 0},
	} {
		moves := make([]domain.CheckerMove, len(tc.stored))
		for i, c := range tc.stored {
			moves[i] = domain.CheckerMove{Move: c.move, Equity: c.equity, AnalysisEngine: tc.engine}
		}
		stored := &domain.PositionAnalysis{CheckerAnalysis: &domain.CheckerAnalysis{Moves: moves}}
		got := compareCheckerAnswer(tc.pos, stored, tc.gn, tc.phase, 1)
		if declined := got.outcome == refused; declined != tc.refused {
			t.Errorf("%s : refusé = %v, attendu %v (%+v)", tc.nom, declined, tc.refused, got)
			continue
		}
		if tc.refused {
			continue
		}
		if got.same != tc.same {
			t.Errorf("%s : même coup = %v, attendu %v", tc.nom, got.same, tc.same)
		}
		if got.dis.Cost < tc.cost-1e-9 || got.dis.Cost > tc.cost+1e-9 {
			t.Errorf("%s : coût %v, attendu %v", tc.nom, got.dis.Cost, tc.cost)
		}
	}
}
