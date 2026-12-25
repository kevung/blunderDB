package domain

import (
	"math/rand/v2"
	"testing"
)

// NothingToPlay is LegalMoves finding nothing, at the price of one look.
func TestNothingToPlay(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	idle := 0
	for range 3000 {
		p := Position{PlayerOnRoll: rng.IntN(2), DecisionType: CheckerAction, Dice: [2]int{1 + rng.IntN(6), 1 + rng.IntN(6)}}
		for i := range p.Board.Points {
			p.Board.Points[i].Color = None
		}
		for color := range 2 {
			for left := 15; left > 0; {
				at, n := 1+rng.IntN(24), min(left, 2)
				if left == 15 && rng.IntN(2) == 0 {
					at, n = barIndex(color), 1
				}
				pt := &p.Board.Points[at]
				if pt.Checkers > 0 && pt.Color != color {
					continue
				}
				pt.Checkers, pt.Color = pt.Checkers+n, color
				left -= n
			}
		}
		want := len(LegalMoves(&p)) == 0
		if want {
			idle++
		}
		if got := NothingToPlay(&p); got != want {
			t.Fatalf("%v, want %v: %+v", got, want, p)
		}
		p.DecisionType = CubeAction
		if NothingToPlay(&p) {
			t.Fatal("a cube decision has something to decide")
		}
	}
	if idle < 20 {
		t.Fatalf("only %d rolls without a play: the test says little", idle)
	}
}
