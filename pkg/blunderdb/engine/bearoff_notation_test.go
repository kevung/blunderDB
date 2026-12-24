package engine

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Un fichier .mat écrit « 2/0 » la sortie que toute analyse écrit « 2/off » :
// le coup joué est retrouvé, avec ou sans position.
func TestPlayedCandidate_SortieÉcriteCommeDansUnMat(t *testing.T) {
	home := func(d1, d2 int, points map[int]int) *domain.Position {
		var p domain.Position
		p.Dice = [2]int{d1, d2}
		for pt, n := range points {
			p.Board.Points[pt] = domain.Point{Checkers: n, Color: domain.Black}
		}
		return &p
	}
	for _, tc := range []struct {
		pos          *domain.Position
		played, want string
	}{
		{home(4, 2, map[int]int{6: 2, 2: 2}), "6/2 2/0", "6/2 2/off"},
		{home(4, 2, map[int]int{6: 2, 2: 2}), "6/0", "6/2 2/off"},
		{home(1, 1, map[int]int{1: 6}), "1/0 1/0 1/0 1/0", "1/off(4)"},
		{home(1, 1, map[int]int{1: 6}), "1/0(4)", "1/off(4)"},
		{home(4, 1, map[int]int{5: 1, 4: 2}), "5/0", "5/4 4/off"},
		{home(3, 2, map[int]int{domain.BlackBar: 1, 3: 2}), "25/22 3/1", "bar/22 3/1"},
	} {
		moves := []domain.CheckerMove{{Move: "3/off 2/off", AnalysisEngine: "GNUbg"}, {Move: tc.want, AnalysisEngine: "GNUbg"}}
		if m := PlayedCandidate(tc.pos, moves, tc.played); m != &moves[1] {
			t.Errorf("%q : %+v, voulu %q", tc.played, m, tc.want)
		}
	}
	moves := []domain.CheckerMove{{Move: "6/off"}, {Move: "6/4 2/off"}}
	if m := PlayedCandidate(nil, moves, "2/0 6/4"); m != &moves[1] {
		t.Errorf("sans position : %+v", m)
	}
}
