// SPDX-License-Identifier: MIT

package grebe

import (
	"math"
	"testing"
)

// In money the value of the cube changes nothing to the equities, which are per
// unit of it, nor to the verdict: below, at and beyond the value where the
// search stops doubling.
func TestMoneyDoesNotDependOnTheCubesValue(t *testing.T) {
	e := newTestEvaluator(t)
	doubled := false
	for _, xgid := range []string{
		"XGID=-b----E-C---eE---c-e----B-:1:1:1:00:0:0:0:0:10",
		"XGID=-a-B--D-B---eE---d-e----B-:1:1:1:00:0:0:0:0:10",
		"XGID=-BBBBBB------------bbbbbb-:1:1:1:00:0:0:0:0:10",
		"XGID=-A-B------------------b-c-:1:1:1:00:0:0:0:0:10",
		"XGID=-b----E-C---eE---c-e----B-:1:-1:1:00:0:0:0:0:10",
		"XGID=----BBCBBA-------ccbbbb---:1:1:1:00:0:0:0:0:10",
	} {
		_, dp := mustPosition(t, xgid)
		var want CubeDecision
		var plays []Candidate
		for _, exponent := range []int{1, 3, 5, 6, 7, 12} {
			dp.Cube.Value = exponent
			p, err := FromDomain(&dp)
			if err != nil {
				t.Fatalf("%s at %d: %v", xgid, 1<<exponent, err)
			}
			d, _, err := e.Cube(&p)
			if err != nil {
				t.Fatal(err)
			}
			c, err := e.Checker(&p, 3, 1)
			if err != nil {
				t.Fatal(err)
			}
			if exponent == 1 {
				want, plays = d, c
				doubled = doubled || d.Verdict == DoubleTake || d.Verdict == DoublePass
				continue
			}
			if d != want || c[0].CubefulEquity != plays[0].CubefulEquity {
				t.Errorf("%s, cube at %d: %+v and %v, want %+v and %v as at 2", xgid, 1<<exponent, d, c[0].CubefulEquity, want, plays[0].CubefulEquity)
			}
		}
	}
	if !doubled {
		t.Error("no position is a double: the verdict is not put to the test")
	}
}

// In a match a cube beyond 64 is a cube at 64, which decides every score.
func TestMatchCubeBeyond64(t *testing.T) {
	e := newTestEvaluator(t)
	_, dp := mustPosition(t, "XGID=-b----E-C---eE---c-e----B-:6:1:1:00:0:0:0:64:10")
	var want CubeDecision
	for _, exponent := range []int{6, 7, 10} {
		dp.Cube.Value = exponent
		p, err := FromDomain(&dp)
		if err != nil {
			t.Fatal(err)
		}
		d, _, err := e.Cube(&p)
		if err != nil {
			t.Fatal(err)
		}
		if exponent == 6 {
			want = d
		}
		if d != want || d.Verdict != NoDouble {
			t.Errorf("cube at %d: %+v, want %+v", 1<<exponent, d, want)
		}
	}
}

// Instant answers every play and the cube without the two-sided table: the
// evaluator here has none, and any use of it would panic.
func TestInstantNeedsNoTable(t *testing.T) {
	e := newTestEvaluator(t)
	s := *e.shared
	s.two = nil
	e.shared = &s
	for _, xgid := range []string{
		"XGID=-A-B------------------b-c-:0:0:1:31:0:0:0:0:10",
		"XGID=-A-B------------------b-c-:1:-1:1:31:1:3:0:7:10",
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:41:2:3:0:7:10",
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:41:6:3:1:7:10",
	} {
		p, dp := mustPosition(t, xgid)
		c, err := e.CheckerAt(Instant, &p, dp.Dice[0], dp.Dice[1])
		if err != nil {
			t.Fatal(err)
		}
		if n := len(rootPlays(&p.board, dp.Dice[0], dp.Dice[1])); len(c) != n || n == 0 {
			t.Errorf("%s: %d plays of %d", xgid, len(c), n)
		}
		for i := range c {
			if c[i].Ply != 0 || (i > 0 && c[i].CubefulEquity > c[i-1].CubefulEquity) {
				t.Errorf("%s: play %d is %+v", xgid, i, c[i])
			}
		}
		d, may, err := e.InstantCube(&p)
		if err != nil {
			t.Fatal(err)
		}
		if may != p.stakes.mayDouble() || d.Ply != 0 || (!may && (d.Verdict != NoDouble || d.DoubleTake != d.NoDouble)) ||
			math.IsNaN(float64(d.NoDouble)) || d.DoublePass != 1 {
			t.Errorf("%s: %+v, may double %v", xgid, d, may)
		}
	}
}

// The opponent beavers exactly when the doubled cube is worth less than nothing
// to the doubler; the double then costs twice as much, and the verdict follows
// from it. Anything else is left as it was.
func TestUnderBeaver(t *testing.T) {
	for _, tc := range []struct {
		noDouble, take, wantTake float32
		want                     Verdict
	}{
		{-0.30, -0.20, -0.40, NoDouble},
		{-0.50, -0.20, -0.40, DoubleTake},
		{-0.10, -0.40, -0.80, NoDouble},
		{0.40, 0.60, 0.60, DoubleTake},
		{0.40, 0, 0, NoDouble},
		{0.90, 1.20, 1.20, DoublePass},
		{1.10, 1.20, 1.20, TooGood},
	} {
		d := CubeDecision{NoDouble: tc.noDouble, DoubleTake: tc.take, DoublePass: 1}
		d.decide()
		if got := d.UnderBeaver(); got.DoubleTake != tc.wantTake || got.Verdict != tc.want || got.NoDouble != tc.noDouble || got.DoublePass != 1 {
			t.Errorf("no double %v, take %v: %+v, want take %v and %s", tc.noDouble, tc.take, got, tc.wantTake, tc.want)
		}
	}
}
