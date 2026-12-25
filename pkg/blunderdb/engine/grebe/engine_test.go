// SPDX-License-Identifier: MIT

package grebe

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"sync"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	gnboard "github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/neural"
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
			g, err := gnboard.FromDomain(&dp)
			if err != nil {
				t.Fatal(err)
			}
			if side == foe {
				g.Turn = 1 - g.Turn
			}
			var want, got [neural.NumFeatures]float32
			if !neural.Encode(&g, &want) {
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

func TestIllegalAskedPlayIsAnError(t *testing.T) {
	e := newTestEvaluator(t)
	for _, c := range []struct {
		xgid string
		ask  []Move
	}{
		{"XGID=-b----E-C---eE---c-e----B-:0:0:1:41:0:0:0:5:10", []Move{{13, 7}}},
		{"XGID=-b----E-C---eE---c-e----B-:0:0:1:41:0:0:0:5:10", []Move{{12, 8}, {6, 5}}},
		{"XGID=-A-B------------------b-a-:0:0:1:21:2:3:0:5:10", []Move{{3, 2}}},
	} {
		p, dp := mustPosition(t, c.xgid)
		if _, err := e.Checker(&p, dp.Dice[0], dp.Dice[1], c.ask); !errors.Is(err, ErrIllegalPlay) {
			t.Errorf("%s %v: %v", c.xgid, c.ask, err)
		}
	}
}

func goOn() error { return nil }

// Cancelled anywhere, a search or a table being filled gives the checkpoint's
// error, and the same evaluator then answers as one never interrupted.
func TestCancelledDecisionLeavesNoTrace(t *testing.T) {
	loaded := newTestEvaluator(t).shared
	for _, xgid := range []string{
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:41:0:0:0:5:10",
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10",
		"XGID=-ABBA---------------a-bb--:1:1:1:00:1:3:0:7:10",
		"XGID=-ABBA---------------a-bb--:0:0:1:21:1:3:0:7:10",
	} {
		p, dp := mustPosition(t, xgid)
		answer := func(e *Evaluator) (string, error) {
			if dp.Dice[0] == 0 {
				d, ok, err := e.Cube(&p)
				return fmt.Sprint(d, ok), err
			}
			c, err := e.Checker(&p, dp.Dice[0], dp.Dice[1])
			return fmt.Sprint(c), err
		}
		fresh := func() *Evaluator {
			e := newTestEvaluator(t)
			e.shared = &shared{net: loaded.net, one: loaded.one, two: &twoSided{}}
			return e
		}
		calls := 0
		e := fresh()
		e.SetCheckpoint(func() error { calls++; return nil })
		want, err := answer(e)
		if err != nil || calls < 10 {
			t.Fatalf("%s: %d checkpoints, %v", xgid, calls, err)
		}
		for _, at := range []int{1, calls / 3, calls / 2, calls} {
			ctx, cancel := context.WithCancel(context.Background())
			n := 0
			e := fresh()
			e.SetCheckpoint(func() error {
				if n++; n == at {
					cancel()
				}
				return ctx.Err()
			})
			if _, err := answer(e); !errors.Is(err, context.Canceled) || n != at {
				t.Errorf("%s: cancelled at checkpoint %d, stopped at %d with %v", xgid, at, n, err)
			}
			e.SetCheckpoint(nil)
			if got, err := answer(e); err != nil || got != want {
				t.Errorf("%s, cancelled at checkpoint %d of %d: then %s (%v), want %s", xgid, at, calls, got, err, want)
			}
			cancel()
		}
	}
}

// A decision parked at any row of a table keeps no other from answering, on
// that table or elsewhere.
func TestParkedDecisionBlocksNoOther(t *testing.T) {
	loaded := newTestEvaluator(t).shared
	tables := &shared{net: loaded.net, one: loaded.one, two: &twoSided{}}
	p, _ := mustPosition(t, "XGID=-ABBA---------------a-bb--:1:1:1:00:1:3:0:7:10")
	parked, other := newTestEvaluator(t), newTestEvaluator(t)
	parked.shared, other.shared = tables, tables
	var want CubeDecision
	n := 0
	parked.SetCheckpoint(func() error {
		if n++; n%20 != 5 {
			return nil
		}
		done := make(chan error, 1)
		go func() {
			d, _, err := other.Cube(&p)
			want = d
			done <- err
		}()
		select {
		case err := <-done:
			return err
		case <-time.After(20 * time.Second):
			return errors.New("the other evaluator waits for the parked one")
		}
	})
	if got, _, err := parked.Cube(&p); err != nil || got != want || n < 5 {
		t.Errorf("%+v (%v) after %d checkpoints, want %+v", got, err, n, want)
	}
}

func TestMatchTablesStayWithinTheirMemory(t *testing.T) {
	var two twoSided
	for my := 2; my < 8; my++ {
		m, _ := two.matchFor(matchScore{my: my, opp: 9})
		m.size.Store(tsMemory / 4)
		two.trim()
	}
	if len(two.matches) != 4 || two.matches[0].score.my != 7 {
		t.Errorf("%d tables kept", len(two.matches))
	}
	m, _ := two.matchFor(matchScore{my: 9, opp: 9})
	m.size.Store(2 * tsMemory)
	if two.trim(); len(two.matches) != 1 || two.matches[0] != m {
		t.Errorf("%d tables kept beside one beyond the limit", len(two.matches))
	}
}

// At a score the two equities of a candidate share one scale.
func TestCubelessEquityIsOnTheMatchScale(t *testing.T) {
	e := newTestEvaluator(t)
	for _, xgid := range []string{
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:41:4:4:0:5:10", // double match point
		"XGID=-ABBA---------------a-bb--:0:0:1:21:4:4:0:5:10", // the same, from the tables
	} {
		p, dp := mustPosition(t, xgid)
		plays, err := e.Checker(&p, dp.Dice[0], dp.Dice[1])
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range plays {
			// Only winning counts, and the cube is dead.
			want := 2*float64(c.Probs[win]) - 1
			if math.Abs(float64(c.CubelessEquity)-want) > 1e-4 || math.Abs(float64(c.CubefulEquity)-want) > 1e-4 {
				t.Errorf("%s %v: cubeless %v, cubeful %v, want %v", xgid, c.Moves, c.CubelessEquity, c.CubefulEquity, want)
			}
		}
	}
}

// The worked examples of the reference's description of the rules.
func TestOutcomeRulesFollowTheWorkedExamples(t *testing.T) {
	place := func(mover, opponent map[int]int8) (b board) {
		for p, n := range mover {
			b.add(p, n)
		}
		for p, n := range opponent {
			b.add(25-p, -n)
		}
		return b
	}
	start := map[int]int8{24: 2, 13: 5, 8: 3, 6: 5}
	for i, c := range []struct {
		mover, opponent map[int]int8
		raw, want       Probs
	}{
		{start, start, Probs{0.5, 0.2, 0.01, 0.2, 0.01}, Probs{0.5, 0.2, 0.01, 0.2, 0.01}},
		{start, start, Probs{0.25, 0.5, 0.75, 0.875, 0.9375}, Probs{0.25, 0.25, 0.25, 0.75, 0.75}},
		{map[int]int8{6: 15}, map[int]int8{6: 14}, Probs{0.5, 0.25, 0.125, 0.25, 0.125}, Probs{0.5, 0, 0, 0, 0}},
		{map[int]int8{6: 15}, map[int]int8{13: 15}, Probs{0.875, 0.5, 0.125, 0.0625, 0.03125}, Probs{0.875, 0.5, 0, 0, 0}},
		{map[int]int8{6: 13, 25: 2}, map[int]int8{1: 15}, Probs{0.125, 0.0625, 0.03125, 0.5, 0.25}, Probs{0.125, 0.0625, 0.03125, 0.5, 0.25}},
		// All home and nothing off, against few enough crossings: the gammon
		// stays possible for either side.
		{map[int]int8{6: 15}, map[int]int8{1: 3, 7: 1}, Probs{0.5, 0.25, 0, 0.25, 0}, Probs{0.5, 0, 0, 0, 0}},
		{map[int]int8{6: 2, 7: 1}, map[int]int8{6: 15}, Probs{0.5, 0.25, 0, 0.25, 0}, Probs{0.5, 0.25, 0, 0, 0}},
		{map[int]int8{6: 15}, map[int]int8{1: 2, 7: 1}, Probs{0.5, 0.25, 0, 0.25, 0}, Probs{0.5, 0, 0, 0.25, 0}},
	} {
		b := place(c.mover, c.opponent)
		mirrored := place(c.opponent, c.mover)
		for side, b := range []*board{&b, &mirrored} {
			p := c.raw
			if applyOutcomeRules(b, side, &p); p != c.want {
				t.Errorf("example %d, side %d: %v, want %v", i+1, side, p, c.want)
			}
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
	if err := errors.Join(one.fill(int(a), int(b), goOn), other.fill(int(b), int(a), goOn)); err != nil {
		t.Fatal(err)
	}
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
	if tables.two.money == nil || len(tables.two.matches) != 2 {
		t.Fatal("the positions do not reach the two-sided tables")
	}
	for i, r := range results {
		if r != results[i%3] {
			t.Errorf("%s: %s, then %s", xgids[i%3], results[i%3], r)
		}
	}
}

// normalised divides by the distance between the anchors. They only come too
// close when one side is all but sure of the match, past the published table.
func TestMETAnchorsNeverMeet(t *testing.T) {
	for my := 1; my <= maxAway; my++ {
		for opp := 1; opp <= maxAway; opp++ {
			for cube := 1; cube <= maxCube; cube *= 2 {
				s := matchScore{my: my, opp: opp}
				lo, hi := s.anchors(cube)
				if !(hi > lo) && s.apart(cube) {
					t.Errorf("%d-away %d-away, cube %d: %v and %v", my, opp, cube, lo, hi)
				}
				if !s.apart(cube) && max(my, opp)-min(my, opp) < 34 {
					t.Errorf("%d-away %d-away, cube %d is refused", my, opp, cube)
				}
			}
		}
	}
}

// Past 25 points the table goes on with the model gammonNet's goes on with, and
// the published part keeps its values.
func TestMETGoesOnAsGammonNets(t *testing.T) {
	for my := 2; my <= maxAway; my++ {
		for opp := 2; opp <= maxAway; opp++ {
			s := matchScore{my: my, opp: opp}
			state := gnboard.MatchState{AwayOnRoll: my, AwayOpponent: opp, Cube: 1}
			scale, ok := gnboard.NewEquityScale(&state)
			if !ok || !s.apart(1) {
				continue
			}
			lo, hi := s.anchors(1)
			// The chance halfway between the anchors is worth 0 on both scales.
			if eq := scale.FromDecision((float64(lo) + float64(hi)) / 2); math.Abs(eq) > 2e-3 {
				t.Fatalf("%d-away %d-away: the anchors are %v apart from gammonNet's", my, opp, eq)
			}
		}
	}
}

func TestFromDomainRefusesWhatItCannotValue(t *testing.T) {
	_, ok := mustPosition(t, "XGID=-b----E-C---eE---c-e----B-:0:0:1:41:0:0:0:5:10")
	for name, spoil := range map[string]func(*domain.Position){
		"half a score":   func(p *domain.Position) { p.Score[0] = -1 },
		"beyond the MET": func(p *domain.Position) { p.Score = [2]int{maxAway + 1, maxAway + 1} },
		"decided match":  func(p *domain.Position) { p.Score = [2]int{1, maxAway} },
		"cube 128":       func(p *domain.Position) { p.Cube.Value = 7 },
		"cube 2^64":      func(p *domain.Position) { p.Cube.Value = 64 },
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
const evaluationDigest = 0x6b412b7bad8ae261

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
			d, ok, err := e.Cube(&p)
			if err != nil {
				t.Fatal(err)
			}
			if !ok { // the reference gives no number there
				d = CubeDecision{}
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
