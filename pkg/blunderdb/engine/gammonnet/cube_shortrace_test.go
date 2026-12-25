// SPDX-License-Identifier: MIT

package gammonnet

import (
	"math"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

// shortRaceXGID is a pure race, 52 pips against 59, the player on roll
// leading 3-away/5-away with a centred cube. Cubeless it wins 77.9% with no
// gammon, which every engine agrees on.
const shortRaceXGID = "XGID=-BBBBCD------------acdcbb-:0:0:-1:00:0:2:0:5:0"

// The match arithmetic (MET, normalisation, Janowski blend) reproduces gnubg
// 1.08's 0-ply cube equities when given gnubg's bearoff efficiency (0.6):
// whatever separates the two verdicts is the coefficient, not the passage
// from probabilities to match equity.
func TestShortRaceCubeArithmeticMatchesGnubgAtItsEfficiency(t *testing.T) {
	var probs [board.NumOutputs]float32
	probs[board.PWin] = 0.779

	s := board.MatchState{AwayOnRoll: 3, AwayOpponent: 5, Cube: 1}
	w1, _ := board.METAfter(s, 1, true)
	l1, _ := board.METAfter(s, 1, false)
	norm := func(mwc float64) float64 { return 2*(mwc-l1)/(w1-l1) - 1 }

	match, ok := Decide(&probs, board.CubeCentred, &s, 0.6, false)
	if !ok {
		t.Fatal("3-away/5-away not evaluable")
	}
	money, _ := Decide(&probs, board.CubeCentred, nil, 0.6, false)

	// gnubg 1.08.003, 0-ply hint, same position: match ND +0.767 DT +0.999,
	// money ND +0.781 DT +0.983.
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"match no double", norm(match.EquityNoDouble), 0.767},
		{"match double/take", norm(match.EquityDoubleTake), 0.999},
		{"money no double", money.EquityNoDouble, 0.781},
		{"money double/take", money.EquityDoubleTake, 0.983},
	} {
		if math.Abs(c.got-c.want) > 0.002 {
			t.Errorf("%s = %.3f, gnubg %.3f", c.name, c.got, c.want)
		}
	}
}

// At 3-away/5-away the double is a pass: XG Roller++ (D/T +1.263), gnubg
// 2-ply (D/T +1.002) and a TD chouette all pass. DefaultEfficiency's centred
// 0.688, fitted across all positions, credits the taker's live cube with more
// than it is worth in a race this short, so the engine takes; a pass needs
// x < 0.587, and no single x reproduces the rollout (gammonNet#42). Separate
// efficiencies for no double and take were judged too costly for an edge case.
//
// The test holds that limit where it is: a take by less than 0.1, never a
// drop or a pass by the wrong side. A cube model that reaches the pass also
// satisfies it; one that widens the error fails it.
func TestShortRaceTakeStaysMarginalAtThreeAwayFiveAway(t *testing.T) {
	pos, err := domain.DecodePositionID(shortRaceXGID)
	if err != nil {
		t.Fatal(err)
	}
	if pos.Score != [2]int{5, 3} || pos.PlayerOnRoll != 1 {
		t.Fatalf("decoded score %v, on roll %d; want [5 3], 1", pos.Score, pos.PlayerOnRoll)
	}
	r, err := EvaluatePosition(pos, 2, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if w := r.Cube.PlayerWinChances; math.Abs(w-77.9) > 0.5 {
		t.Fatalf("win chances %.2f%%, XG and gnubg 77.9%%", w)
	}
	c := r.Cube
	switch r.CubeAction {
	case board.DoublePass:
	case board.DoubleTake:
		if m := c.CubefulDoublePassEquity - c.CubefulDoubleTakeEquity; m > 0.1 {
			t.Errorf("take by %.3f (DT %+.3f DP %+.3f); the known error is 0.045", m, c.CubefulDoubleTakeEquity, c.CubefulDoublePassEquity)
		}
	default:
		t.Errorf("verdict %v (ND %+.3f DT %+.3f DP %+.3f), want double/pass or a marginal double/take",
			r.CubeAction, c.CubefulNoDoubleEquity, c.CubefulDoubleTakeEquity, c.CubefulDoublePassEquity)
	}
}
