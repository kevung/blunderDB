// SPDX-License-Identifier: MIT

package board

import (
	"math"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

func TestMatchStateIsValid(t *testing.T) {
	for name, c := range map[string]struct {
		s    MatchState
		want bool
	}{
		"ordinary":                         {MatchState{AwayOnRoll: 3, AwayOpponent: 5, Cube: 2}, true},
		"zero away":                        {MatchState{AwayOnRoll: 0, AwayOpponent: 5, Cube: 1}, false},
		"negative away":                    {MatchState{AwayOnRoll: 3, AwayOpponent: -1, Cube: 1}, false},
		"non power of two cube":            {MatchState{AwayOnRoll: 3, AwayOpponent: 5, Cube: 3}, false},
		"beyond horizon":                   {MatchState{AwayOnRoll: MaxAway + 1, AwayOpponent: 5, Cube: 1}, false},
		"at horizon":                       {MatchState{AwayOnRoll: MaxAway, AwayOpponent: 5, Cube: 1}, true},
		"crawford, nobody at match point":  {MatchState{AwayOnRoll: 2, AwayOpponent: 4, Cube: 1, Crawford: true}, false},
		"crawford, on-roll at match point": {MatchState{AwayOnRoll: 1, AwayOpponent: 5, Cube: 1, Crawford: true}, true},
		"crawford, opponent at it":         {MatchState{AwayOnRoll: 5, AwayOpponent: 1, Cube: 1, Crawford: true}, true},
	} {
		if got := c.s.IsValid(); got != c.want {
			t.Errorf("%s: IsValid() = %v, want %v", name, got, c.want)
		}
	}
}

// The scores a position stores read as match states from the player on roll: 0 is
// one point away after the Crawford game, 1 is that game itself, a double match
// point written [1,1] included.
func TestMatchStateFromPosition(t *testing.T) {
	for _, c := range []struct {
		score  [2]int
		onRoll int
		want   MatchState
	}{
		{[2]int{0, 7}, domain.White, MatchState{AwayOnRoll: 7, AwayOpponent: 1, Cube: 1}},
		{[2]int{0, 7}, domain.Black, MatchState{AwayOnRoll: 1, AwayOpponent: 7, Cube: 1}},
		{[2]int{1, 7}, domain.White, MatchState{AwayOnRoll: 7, AwayOpponent: 1, Cube: 1, Crawford: true}},
		{[2]int{1, 1}, domain.White, MatchState{AwayOnRoll: 1, AwayOpponent: 1, Cube: 1, Crawford: true}},
		{[2]int{3, 5}, domain.Black, MatchState{AwayOnRoll: 3, AwayOpponent: 5, Cube: 1}},
	} {
		pos := domain.InitializePosition()
		pos.Score, pos.PlayerOnRoll = c.score, c.onRoll
		if got, ok := MatchStateFromPosition(&pos); !ok || got != c.want {
			t.Errorf("%v, player %d on roll: %+v (%v), want %+v", c.score, c.onRoll, got, ok, c.want)
		}
	}
}

// The cubeless equity of a double is priced at twice the stake: twice the points
// at money, worth nothing more once the cube already covers both scores.
func TestCubelessEquityOfADouble(t *testing.T) {
	probs := &[NumOutputs]float32{PWin: 0.95, PWinGammon: 0.8, PWinBackgammon: 0.05, PLoseGammon: 0.01}
	for _, tc := range []struct {
		state *MatchState
		holds func(noDouble, double float64) bool
	}{
		{nil, func(nd, d float64) bool { return d == 2*nd }},
		{&MatchState{AwayOnRoll: 1, AwayOpponent: 1, Cube: 1, Crawford: true}, func(nd, d float64) bool { return math.Abs(d-nd) < 1e-9 }},
		{&MatchState{AwayOnRoll: 9, AwayOpponent: 9, Cube: 1}, func(nd, d float64) bool { return d > 1.5*nd && d < 2.5*nd }},
	} {
		scale, ok := NewEquityScale(tc.state)
		if !ok {
			t.Fatalf("%+v: no scale", tc.state)
		}
		if nd, d := scale.CubelessEquities(probs, tc.state); nd <= 0 || !tc.holds(nd, d) {
			t.Errorf("%+v: cubeless %v, doubled %v", tc.state, nd, d)
		}
	}
}
