// SPDX-License-Identifier: MIT

package grebe

import (
	"math"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// onTheBar is on the bar against five points, so that some rolls dance, with the
// cube of the player on roll: the opponent then takes no cube decision, and a
// search of his position is priced as a play is.
var onTheBar = []string{
	"XGID=aBBBBB-C-----B----dd-cc---:1:-1:-1:00:0:0:0:0:10",
	"XGID=aBBBBB-C-----B----dd-cc---:1:-1:-1:00:2:3:0:7:10",
}

// handedOver is p with the turn given to the opponent, the board untouched.
func handedOver(t *testing.T, dp domain.Position) Position {
	t.Helper()
	dp.PlayerOnRoll = 1 - dp.PlayerOnRoll
	p, err := FromDomain(&dp)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A dance is worth the position the opponent then rolls from, searched as deep
// as the plays of the other rolls are.
func TestDanceIsTheOpponentsPosition(t *testing.T) {
	for _, xgid := range onTheBar {
		e := newTestEvaluator(t)
		p, dp := mustPosition(t, xgid)
		if p.stakes.owner != root {
			t.Fatalf("%s: the cube is not the player's", xgid)
		}
		theirs := handedOver(t, dp)
		if c, err := e.Checker(&p, 5, 5); err != nil || len(c) != 0 {
			t.Fatalf("%s: 5-5 plays %v, %v", xgid, c, err)
		}
		for tier, ply := range map[Tier]int{Instant: 0, Quick: 1, Smart: 2} {
			c, err := e.Dance(tier, &p)
			if err != nil || len(c.Moves) != 0 || c.Ply != ply {
				t.Fatalf("%s %s: %+v, %v", xgid, tier.Name(), c, err)
			}
			w, err := e.Worth(&theirs, ply)
			if err != nil {
				t.Fatal(err)
			}
			want := -float32(w.NoDouble)
			if p.stakes.match {
				want = p.stakes.scaled(1 - float32(w.NoDouble))
			}
			if math.Abs(float64(c.CubefulEquity-want)) > 2e-5 {
				t.Errorf("%s: a dance at %s is worth %v, the position handed over %v", xgid, tier.Name(), c.CubefulEquity, want)
			}
		}
	}
}

// WouldPass is the take or pass of the instant cube decision, read off the same
// chances, and there is none where the player has no cube to turn.
func TestWouldPassIsTheInstantDecision(t *testing.T) {
	e := newTestEvaluator(t)
	passes, takes := 0, 0
	for _, c := range bitCases {
		p, _ := mustPosition(t, c.xgid)
		d, may, err := e.InstantCube(&p)
		if err != nil {
			t.Fatal(err)
		}
		pass, ok := p.WouldPass(&Candidate{Probs: d.Probs, board: p.board})
		if ok != may {
			t.Errorf("%s: a market %v, a cube %v", c.name, ok, may)
		}
		if !may {
			continue
		}
		if want := d.DoubleTake > d.DoublePass; pass != want {
			t.Errorf("%s: would pass %v, the decision says %v (%+v)", c.name, pass, want, d)
		}
		if pass {
			passes++
		} else {
			takes++
		}
	}
	if passes == 0 || takes == 0 {
		t.Errorf("%d passes and %d takes: one side is not put to the test", passes, takes)
	}
}

// A Searched position fills no two-sided table, and is answered by the search:
// close to the exact value, not equal to it.
func TestSearchedFillsNoTable(t *testing.T) {
	e := newTestEvaluator(t)
	e.shared = &shared{net: e.net, one: e.one, two: &twoSided{}}
	p, _ := mustPosition(t, "XGID=-BBAA---------------aabb--:0:0:1:00:2:3:0:7:10")
	s := p.Searched()
	held := func() (n int64) {
		for _, m := range e.two.matches {
			n += m.size.Load()
		}
		if e.two.money != nil {
			n += e.two.money.size.Load()
		}
		return n
	}
	var searched [2]float32
	for _, tier := range Tiers() {
		c, err := e.CheckerAt(tier, &s, 2, 1)
		if err != nil {
			t.Fatal(err)
		}
		searched[0] = c[0].CubefulEquity
	}
	d, _, err := e.Cube(&s)
	if err != nil {
		t.Fatal(err)
	}
	searched[1] = d.NoDouble
	if n := held(); n != 0 {
		t.Fatalf("a searched position left %d bytes of tables", n)
	}

	c, err := e.CheckerAt(Smart, &p, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	d, _, err = e.Cube(&p)
	if err != nil {
		t.Fatal(err)
	}
	if held() == 0 {
		t.Fatal("the position is not one of the tables': the test proves nothing")
	}
	for i, want := range []float32{c[0].CubefulEquity, d.NoDouble} {
		if diff := math.Abs(float64(searched[i] - want)); diff == 0 || diff > 0.05 {
			t.Errorf("searched %v, exact %v", searched[i], want)
		}
	}
}
