package rollout

import (
	"context"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// xgid spells a board: X's points positive, O's negative, by X's numbering.
func xgid(points map[int]int, tail string) string {
	b := []byte("--------------------------")
	for p, n := range points {
		if n > 0 {
			b[p] = byte('A' + n - 1)
		} else {
			b[p] = byte('a' - n - 1)
		}
	}
	return "XGID=" + string(b) + ":" + tail
}

// ends are endings whose every game can be enumerated: short races both sides
// have started to bear off, and gammon and backgammon chases without contact.
var (
	shortRace = map[int]int{1: 1, 3: 1, 5: 1, 22: -2, 24: -1}
	closeRace = map[int]int{4: 2, 6: 1, 20: -1, 21: -2}
	gammonish = map[int]int{1: 1, 2: 2, 18: -1, 24: -14}
	backgammo = map[int]int{1: 1, 2: 2, 6: -2, 19: -13}
	ends      = []struct{ name, xgid string }{
		{"race, money", xgid(shortRace, "0:0:1:00:0:0:0:0:10")},
		{"close race, money", xgid(closeRace, "0:0:1:00:0:0:0:0:10")},
		{"close race, owned 2-cube", xgid(closeRace, "1:1:1:00:0:0:0:0:10")},
		{"close race, 3-away 4-away", xgid(closeRace, "0:0:1:00:2:1:0:5:10")},
		{"close race, 2-cube at 5-away 3-away", xgid(closeRace, "1:1:1:00:0:2:0:5:10")},
		{"close race, trailer after Crawford", xgid(closeRace, "0:0:1:00:1:4:0:5:10")},
		{"gammon, money", xgid(gammonish, "0:0:1:00:0:0:0:0:10")},
		{"gammon, Jacoby", xgid(gammonish, "0:0:1:00:0:0:1:0:10")},
		{"gammon, owned cube, Jacoby", xgid(gammonish, "1:1:1:00:0:0:1:0:10")},
		{"gammon, 4-away 4-away", xgid(gammonish, "0:0:1:00:1:1:0:5:10")},
		{"backgammon, money", xgid(backgammo, "0:0:1:00:0:0:0:0:10")},
		{"backgammon, 7-away 5-away", xgid(backgammo, "0:0:1:00:0:2:0:7:10")},
		{"checker play, money", xgid(closeRace, "0:0:1:21:0:0:0:0:10")},
		{"checker play, Crawford", xgid(gammonish, "0:0:1:21:4:1:1:5:10")},
	}
)

// expectation is what a branch is worth on average, by enumeration: every roll
// of every turn with its exact chance, the engine deciding the cube and the
// plays. It shares with the rollout the player's decisions and nothing of what
// the test is about: the dice, the luck, the averages.
type expectation struct {
	t    *table
	w    player
	memo map[state]outcome
}

type state struct {
	pos  board.Position
	cube cubeState
	skip bool
}

func (e *expectation) of(tb testing.TB, s state) outcome {
	if o, ok := e.memo[s]; ok {
		return o
	}
	if len(e.memo) > 200_000 {
		tb.Fatal("the ending is too long to enumerate")
	}
	if over(&s.pos) {
		return e.t.terminal(&s.pos, s.cube, 0)
	}
	mover, c := s.pos.Turn, s.cube
	if !s.skip && e.t.canDouble(c, mover) {
		v, err := e.w.cube(&s.pos, c, false)
		if err != nil {
			tb.Fatal(err)
		}
		switch v.action {
		case board.DoublePass:
			return e.t.passed(mover, c, 0)
		case board.DoubleTake:
			c = cubeState{c.value * 2, int(1 - mover)}
		}
	}
	var sum outcome
	for d1 := 1; d1 <= 6; d1++ {
		for d2 := 1; d2 <= 6; d2++ {
			_, _, next, err := e.w.roll(&s.pos, c, d1, d2)
			if err != nil {
				tb.Fatal(err)
			}
			o := e.of(tb, state{pos: next, cube: c})
			sum.value += o.value / 36
			for i := range sum.chances {
				sum.chances[i] += o.chances[i] / 36
			}
		}
	}
	e.memo[s] = sum
	return sum
}

// engines are the Settings.Engine a rollout can be played by.
var engines = map[string]string{"gammonNet": "", "Grebe": Grebe}

// TestRolloutConvergesToTheExactMean: over many seeds, the mean of the rollouts
// is the enumerated value, and the 95 % interval each prints holds it about 95
// times in 100. A luck that does not average to zero, dice off their chances, a
// stake miscounted or an error understated all show here.
func TestRolloutConvergesToTheExactMean(t *testing.T) {
	heavy(t)
	const seeds = 20
	for name, engine := range engines {
		t.Run(name, func(t *testing.T) {
			inside, rolled := 0, 0
			for _, end := range ends {
				pos := decode(t, end.xgid)
				s := Settings{Engine: engine, MinGames: 0, MaxGames: 180, Ply: 0, Candidates: 2, Seed: 1}
				setup, err := prepare(context.Background(), pos, s, Options{NoBearoffTable: true})
				if err != nil {
					t.Fatalf("%s: %v", end.name, err)
				}
				w, err := setup.t.engine.newPlayer(setup.t)
				if err != nil {
					t.Fatal(err)
				}
				e := expectation{t: setup.t, w: w, memo: map[state]outcome{}}
				for b, br := range setup.branches {
					exact := e.of(t, state{br.start, br.cube, br.skipFirstCube})
					var over accumulator
					var chances [board.NumOutputs]float64
					for seed := range uint64(seeds) {
						var a accumulator
						for g := range s.MaxGames {
							o, err := setup.t.play(w, &br, newGameDice(seed, g))
							if err != nil {
								t.Fatal(err)
							}
							a.add(o)
						}
						over.add(outcome{value: a.mean})
						for i := range chances {
							chances[i] += a.chances[i] / float64(a.n*seeds)
						}
						rolled++
						if math.Abs(a.mean-exact.value) <= z95*a.stdErr()+1e-6 {
							inside++
						}
					}
					if d := over.mean - exact.value; math.Abs(d) > 4*over.stdErr()+1e-6 {
						t.Errorf("%s, %s: mean %+.5f ± %.5f, exact %+.5f", end.name, setup.names[b], over.mean, over.stdErr(), exact.value)
					}
					for i := range chances {
						if d := chances[i] - exact.chances[i]; math.Abs(d) > 4*0.5/math.Sqrt(seeds*float64(s.MaxGames)) {
							t.Errorf("%s, %s: chance %d is %.4f, exact %.4f", end.name, setup.names[b], i, chances[i], exact.chances[i])
						}
					}
					t.Logf("%-40s %-12s exact %+.5f mean %+.5f ± %.5f", end.name, setup.names[b], exact.value, over.mean, over.stdErr())
				}
			}
			share := float64(inside) / float64(rolled)
			t.Logf("the 95 %% interval holds the exact value %d times in %d (%.3f)", inside, rolled, share)
			if share < 0.93 {
				t.Errorf("the 95 %% interval holds the exact value %.3f of the time over %d rollouts", share, rolled)
			}
		})
	}
}

// optimum is the value of a bear-off to the side on roll when both play and cube
// perfectly, by minimax over every play, native. It knows the rules and the
// match equity table, and no engine.
type optimum struct {
	t     *table
	plays *gammonnet.Searcher // lists the legal plays; its ranking is not read
	memo  map[state]float64
}

func (o *optimum) of(tb testing.TB, s state) float64 {
	if v, ok := o.memo[s]; ok {
		return v
	}
	mover, c := s.pos.Turn, s.cube
	if !s.skip && o.t.canDouble(c, mover) {
		noDouble := o.of(tb, state{s.pos, c, true})
		take := o.of(tb, state{s.pos, cubeState{c.value * 2, int(1 - mover)}, true})
		pass := 1.0
		if o.t.match {
			pass = o.t.wonBy(mover, c.value)
		} else {
			take *= 2
		}
		v := max(noDouble, min(take, pass))
		o.memo[s] = v
		return v
	}
	cands := make([]gammonnet.Candidate, board.MaxPlays)
	sum := 0.0
	for d1 := 1; d1 <= 6; d1++ {
		for d2 := 1; d2 <= 6; d2++ {
			n, err := o.plays.Plays(&s.pos, max(d1, d2), min(d1, d2), cands)
			if err != nil || n == 0 {
				tb.Fatalf("no play in a bear-off: %v", err)
			}
			boards := make([]board.Position, n)
			for i := range boards {
				boards[i] = cands[i].Play.Result
			}
			best := math.Inf(-1)
			for i := range boards {
				var v float64
				switch {
				case over(&boards[i]) && o.t.match:
					v = o.t.wonBy(mover, c.value)
				case over(&boards[i]):
					v = 1
				case o.t.match:
					v = 1 - o.of(tb, state{boards[i], c, false})
				default:
					v = -o.of(tb, state{boards[i], c, false})
				}
				best = max(best, v)
			}
			sum += best
		}
	}
	o.memo[s] = sum / 36
	return sum / 36
}

// wonBy is side's match winning chance once it wins points.
func (t *table) wonBy(side uint8, points int) float64 {
	v := t.mwcAfter(points, side == t.root)
	if side != t.root {
		return 1 - v
	}
	return v
}

// TestGrebeStopsOnTheExactValue: where Grebe's rollout ends a game on its
// two-sided table, the value it records is the optimum, at money and at a score,
// for every cube the game can hold.
func TestGrebeStopsOnTheExactValue(t *testing.T) {
	heavy(t)
	for _, tail := range []string{
		"0:0:1:00:0:0:0:0:10", // money
		"0:0:1:00:2:1:0:5:10", // 3-away 4-away
		"0:0:1:00:1:4:0:5:10", // 4-away, 1-away after Crawford
		"0:0:1:00:4:1:1:5:10", // Crawford
		"0:0:1:00:3:3:0:5:10", // 2-away 2-away
		"0:0:1:00:0:4:0:9:10",
	} {
		pos := decode(t, xgid(closeRace, tail))
		setup, err := prepare(context.Background(), pos, Settings{Engine: Grebe, MaxGames: 36, Seed: 1}, Options{noDecision: true})
		if err != nil {
			t.Fatal(err)
		}
		w, err := newGrebePlayer(setup.t)
		if err != nil {
			t.Fatal(err)
		}
		plays, err := gammonnet.NewSearcher(gammonnet.DefaultConfig(0))
		if err != nil {
			t.Fatal(err)
		}
		o := optimum{t: setup.t, plays: plays, memo: map[state]float64{}}
		start := setup.branches[0].start
		cubes := []cubeState{{1, noOwner}}
		if !setup.t.crawford {
			cubes = append(cubes, cubeState{2, 0}, cubeState{2, 1})
		}
		for _, c := range cubes {
			for _, skip := range []bool{true, false} {
				got, ok, err := w.exact(&start, c, skip)
				if err != nil || !ok {
					t.Fatalf("%s: not covered (%v)", tail, err)
				}
				// The table stores 16 bits over the scale.
				if want := o.of(t, state{start, c, skip}); math.Abs(got.value-want) > 1e-4 {
					t.Errorf("%s, cube %+v, declined %v: %.5f, optimum %.5f", tail, c, skip, got.value, want)
				}
			}
		}
	}
}

// TestGrebeSharesItsTableAcrossGames: the games of a rollout fill one two-sided
// table together, at a score as at money, and the numbers do not say who filled
// it.
func TestGrebeSharesItsTableAcrossGames(t *testing.T) {
	longer := map[int]int{2: 3, 4: 2, 6: 3, 19: -3, 21: -2, 23: -2}
	for _, tail := range []string{"0:0:1:00:0:0:0:0:10", "0:0:1:00:2:1:0:7:10"} {
		var want *Result
		for _, workers := range []int{1, 5} {
			s := Settings{Engine: Grebe, MaxGames: 36, Seed: 3, Workers: workers}
			r, err := Run(context.Background(), decode(t, xgid(longer, tail)), s, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !r.ExactBearoff {
				t.Error("Grebe's table is in every build")
			}
			if want == nil {
				want = r
			} else if !slices.Equal(r.Candidates, want.Candidates) {
				t.Errorf("%s: %d workers print other numbers", tail, workers)
			}
		}
	}
}

// TestSignatureSaysTheDepthOfTheCube: Grebe's cube is a ply deeper than its
// plays, and a rollout must say so to be reproduced.
func TestSignatureSaysTheDepthOfTheCube(t *testing.T) {
	for _, c := range []struct {
		settings Settings
		want     string
	}{
		{Settings{}, "0-ply plays, cube and leaves"},
		{Settings{Engine: Grebe}, "0-ply plays, 1-ply cube and leaves"},
		{Settings{Engine: Grebe, Ply: 2}, "2-ply plays, cube and leaves"},
	} {
		if got := c.settings.Signature(); !strings.Contains(got, c.want) {
			t.Errorf("signature %q does not say %q", got, c.want)
		}
	}
}
