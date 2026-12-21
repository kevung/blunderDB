// SPDX-License-Identifier: MIT

package grebe

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

func mustPosition(t testing.TB, xgid string) (Position, domain.Position) {
	t.Helper()
	dp, err := domain.DecodeXGID(xgid)
	if err != nil {
		t.Fatal(err)
	}
	p, err := FromDomain(&dp)
	if err != nil {
		t.Fatal(err)
	}
	return p, dp
}

// The network is run by gammonnet's kernel, which is licit only if it is fed
// the very features gammonnet would feed it.
func TestEncodingIsGammonnets(t *testing.T) {
	for _, a := range readLines[wireAnswer](t, "recorded.jsonl.gz") {
		p, dp := mustPosition(t, a.XGID)
		for side := range 2 {
			g, err := gammonnet.FromDomain(&dp)
			if err != nil {
				t.Fatal(err)
			}
			if side == foe {
				g.Turn = 1 - g.Turn
			}
			var want, got [gammonnet.NumFeatures]float32
			if !gammonnet.Encode(&g, &want) {
				t.Fatalf("%s: refused", a.XGID)
			}
			if encode(&p.board, side, &got); got != want {
				t.Fatalf("%s, side %d: features differ", a.XGID, side)
			}
		}
	}
}

// board.hash is updated hop by hop; the cache and the deduplication rely on it
// agreeing with the counts however a board was reached.
func TestMovesKeepHashAndCounts(t *testing.T) {
	var gen generator
	for _, a := range readLines[wireAnswer](t, "recorded.jsonl.gz") {
		p, _ := mustPosition(t, a.XGID)
		for side := range 2 {
			for d1 := 1; d1 <= 6; d1++ {
				for d2 := d1; d2 <= 6; d2++ {
					for _, b := range gen.successors(&p.board, side, d1, d2, nil) {
						var again board
						for pip, n := range b.pips {
							if n != 0 {
								again.add(pip, n)
							}
						}
						if again != b {
							t.Fatalf("%s %d-%d: %+v rebuilt as %+v", a.XGID, d1, d2, b, again)
						}
					}
				}
			}
		}
	}
}

// Every board the search generates for the root is a legal play, and the other
// way round: two generators, one rule.
func TestTheTwoGeneratorsAgree(t *testing.T) {
	var gen generator
	for _, a := range readLines[wireAnswer](t, "recorded.jsonl.gz") {
		p, _ := mustPosition(t, a.XGID)
		for d1 := 1; d1 <= 6; d1++ {
			for d2 := d1; d2 <= 6; d2++ {
				want := map[[26]int8]bool{}
				for _, b := range gen.successors(&p.board, root, d1, d2, nil) {
					want[b.pips] = true
				}
				plays := rootPlays(&p.board, d1, d2)
				if len(plays) == 0 {
					plays = []rootPlay{{board: p.board}}
				}
				if len(plays) != len(want) {
					t.Fatalf("%s %d-%d: %d plays, %d successors", a.XGID, d1, d2, len(plays), len(want))
				}
				for i := range plays {
					if !want[plays[i].board.pips] {
						t.Fatalf("%s %d-%d: %v is not a successor", a.XGID, d1, d2, plays[i].moves)
					}
				}
			}
		}
	}
}

// A result must not depend on what the evaluator answered before.
func TestCacheIsNeutral(t *testing.T) {
	warm := newTestEvaluator(t)
	for i, a := range readLines[wireAnswer](t, "recorded.jsonl.gz") {
		if i%48 > 1 {
			continue
		}
		p, dp := mustPosition(t, a.XGID)
		cold := newTestEvaluator(t)
		for range 2 {
			if dp.Dice[0] == 0 {
				w, _, err1 := warm.Cube(&p)
				c, _, err2 := cold.Cube(&p)
				if err1 != nil || err2 != nil || w != c {
					t.Fatalf("%s: warm %+v, cold %+v", a.XGID, w, c)
				}
				continue
			}
			w, err1 := warm.Checker(&p, dp.Dice[0], dp.Dice[1])
			c, err2 := cold.Checker(&p, dp.Dice[0], dp.Dice[1])
			if err1 != nil || err2 != nil || len(w) != len(c) {
				t.Fatalf("%s: %v %v", a.XGID, err1, err2)
			}
			for k := range w {
				if w[k].Probs != c[k].Probs || w[k].CubefulEquity != c[k].CubefulEquity || w[k].board != c[k].board {
					t.Fatalf("%s: warm %+v, cold %+v", a.XGID, w[k], c[k])
				}
			}
		}
	}
}

// A play the filter drops, once asked for, is searched like the kept ones and
// leaves their values alone.
func TestAskedPlayIsSearched(t *testing.T) {
	e := newTestEvaluator(t)
	p, _ := mustPosition(t, "XGID=-b----E-C---eE---c-e----B-:0:0:1:41:0:0:0:5:10")
	plain, err := e.Checker(&p, 4, 1)
	if err != nil {
		t.Fatal(err)
	}
	dropped := plain[len(plain)-1]
	if dropped.Ply != 0 {
		t.Fatalf("the last of %d plays was searched", len(plain))
	}
	asked, err := e.Checker(&p, 4, 1, dropped.Moves, plain[0].Moves)
	if err != nil {
		t.Fatal(err)
	}
	searched := map[board]Candidate{}
	for i, c := range asked {
		if (c.Ply == 1) != (i <= rootFilter) {
			t.Errorf("play %d searched at %d ply", i, c.Ply)
		}
		searched[c.board] = c
	}
	if searched[dropped.board].Ply != 1 {
		t.Error("the asked play was not searched")
	}
	for _, c := range plain[:rootFilter] {
		if searched[c.board].CubefulEquity != c.CubefulEquity {
			t.Errorf("%v: %v once another play is asked, %v before", c.Moves, searched[c.board].CubefulEquity, c.CubefulEquity)
		}
	}
}

// The two sides of a score read one table; each must find in it what a table
// built for its own view holds.
func TestMatchTableServesBothSides(t *testing.T) {
	l := newLayout()
	score := matchScore{my: 3, opp: 6}
	one, other := newMatchTable(l, score), newMatchTable(l, score.flip())
	a, b := l.index[placement{1, 1, 0, 1}.key()], l.index[placement{0, 2, 1}.key()]
	one.fill(int(a), int(b))
	other.fill(int(b), int(a))
	for _, pair := range [][2]int{{int(a), int(b)}, {int(b), int(a)}} {
		for side := range 2 {
			for cube := 1; cube <= one.top; cube *= 2 {
				for _, own := range []ownership{ours, theirs} {
					x := one.at(pair[0], pair[1])[one.slot(side, cube, own)]
					y := other.at(pair[0], pair[1])[other.slot(1-side, cube, own)]
					if x != y {
						t.Errorf("pair %v side %d cube %d: %v and %v", pair, side, cube, x, y)
					}
				}
			}
		}
	}
	if w := newMatchTable(l, matchScore{my: maxAway, opp: maxAway}).width; w > maxWidth || bits.OnesCount(maxWidth) != 1 {
		t.Errorf("a vector of %d values in %d", w, maxWidth)
	}
}

// The two-sided tables fill while several evaluators read them.
func TestEvaluatorsShareTheBearoffTables(t *testing.T) {
	const turns = 4
	xgids := []string{
		"XGID=-ABA----------------b-a---:0:0:1:00:1:3:0:7:10",
		"XGID=-AB-A----------------ab---:1:1:1:00:3:1:0:7:10",
		"XGID=-A-B------------------b-a-:0:0:-1:21:2:3:0:5:10",
	}
	loaded := newTestEvaluator(t).shared
	tables := &shared{net: loaded.net, one: loaded.one, two: &twoSided{}}
	var wg sync.WaitGroup
	results := make([]string, 3*turns)
	for i := range results {
		p, dp := mustPosition(t, xgids[i%3])
		e := newTestEvaluator(t)
		// Tables of their own, empty when the evaluators start.
		e.shared = tables
		wg.Go(func() {
			if dp.Dice[0] == 0 {
				d, ok, err := e.Cube(&p)
				results[i] = fmt.Sprint(d, ok, err)
				return
			}
			c, err := e.Checker(&p, dp.Dice[0], dp.Dice[1])
			results[i] = fmt.Sprint(c, err)
		})
	}
	wg.Wait()
	if tables.two.money == nil || len(tables.two.matches) != tsScores {
		t.Fatal("the positions do not reach the two-sided tables")
	}
	for i, r := range results {
		if r != results[i%3] {
			t.Errorf("%s: %s, then %s", xgids[i%3], results[i%3], r)
		}
	}
}

// normalised divides by the distance between the anchors.
func TestMETAnchorsNeverMeet(t *testing.T) {
	for my := 1; my <= maxAway; my++ {
		for opp := 1; opp <= maxAway; opp++ {
			for cube := 1; cube <= maxCube; cube *= 2 {
				if lo, hi := (matchScore{my: my, opp: opp}).anchors(cube); hi-lo < 1e-4 {
					t.Errorf("%d-away %d-away, cube %d: %v and %v", my, opp, cube, lo, hi)
				}
			}
		}
	}
}

func TestFromDomainRefusesWhatItCannotValue(t *testing.T) {
	_, ok := mustPosition(t, "XGID=-b----E-C---eE---c-e----B-:0:0:1:41:0:0:0:5:10")
	for name, spoil := range map[string]func(*domain.Position){
		"half a score":   func(p *domain.Position) { p.Score[0] = -1 },
		"beyond the MET": func(p *domain.Position) { p.Score[1] = maxAway + 1 },
		"cube 128":       func(p *domain.Position) { p.Cube.Value = 7 },
		"empty side": func(p *domain.Position) {
			for i := range p.Board.Points {
				if p.Board.Points[i].Color == domain.White {
					p.Board.Points[i] = domain.Point{Color: domain.None}
				}
			}
		},
		"sixteen checkers": func(p *domain.Position) { p.Board.Points[6].Checkers++ },
		"wrong bar": func(p *domain.Position) {
			p.Board.Points[domain.WhiteBar] = domain.Point{Checkers: 1, Color: domain.Black}
		},
	} {
		p := ok
		spoil(&p)
		if _, err := FromDomain(&p); !errors.Is(err, ErrNotEvaluable) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// evaluationDigest pins the exact bits of a set of answers: every platform must
// give them (ADR-0106). An intentional change of the arithmetic re-pins it from
// default amd64.
const evaluationDigest = 0x613d8e74612d862

func TestEvaluationIsBitIdentical(t *testing.T) {
	e := newTestEvaluator(t)
	digest := uint64(14695981039346656037)
	mix := func(v ...float32) {
		for _, x := range v {
			digest = (digest ^ uint64(math.Float32bits(x))) * 1099511628211
		}
	}
	for i, a := range readLines[wireAnswer](t, "recorded.jsonl.gz") {
		if i%24 > 1 {
			continue
		}
		p, dp := mustPosition(t, a.XGID)
		if dp.Dice[0] == 0 {
			d, _, err := e.Cube(&p)
			if err != nil {
				t.Fatal(err)
			}
			mix(d.Probs[:]...)
			mix(d.NoDouble, d.DoubleTake)
			continue
		}
		plays, err := e.Checker(&p, dp.Dice[0], dp.Dice[1])
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range plays {
			mix(c.Probs[:]...)
			mix(c.CubefulEquity)
		}
	}
	if digest != evaluationDigest {
		t.Errorf("digest %#x, want %#x", digest, uint64(evaluationDigest))
	}
}
