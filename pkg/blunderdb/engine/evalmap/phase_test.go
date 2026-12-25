package evalmap

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

func TestPhases(t *testing.T) {
	for _, c := range []struct {
		ply     int
		checker bool
		want    []int
	}{
		{0, true, []int{0}}, {1, true, []int{0, 1}}, {2, true, []int{0, 1, 2}},
		{0, false, []int{0}}, {1, false, []int{0, 1}}, {2, false, []int{0, 2}},
	} {
		phases, _, err := phasesTo(at(t, c.ply), c.checker)
		var got []int
		for _, p := range phases {
			got = append(got, p.ply)
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("a map at %d ply, checker %v, goes through %v (%v), want %v", c.ply, c.checker, got, err, c.want)
		}
	}
}

// Every row and cell arrives once per phase, never going back; a phase of the
// score map starts at the position's own score and moves outwards.
func TestMaps_ArriveByPhases(t *testing.T) {
	ctx, s := context.Background(), at(t, 2)
	rows := map[int][]int{}
	if _, err := (*Cache)(nil).RollMap(ctx, "", decode(t, shortBearoffXGID), nil, s, LocalExec(0, s), func(i int, r RollMapRow) {
		rows[i] = append(rows[i], r.Ply)
	}); err != nil {
		t.Fatal(err)
	}
	for i := range NumRolls {
		if !slices.Equal(rows[i], []int{0, 1, 2}) {
			t.Fatalf("row %d arrived at plies %v, want [0 1 2]", i, rows[i])
		}
	}

	pos := withDice(t, scoreMapCheckerXGID, 3, 1)
	state, _ := board.MatchStateFromPosition(&pos)
	var plies []int
	far := -1
	if _, err := (*Cache)(nil).ScoreMap(ctx, "", pos, nil, 7, at(t, 1), LocalExec(1, s), func(_ int, c ScoreMapCell) {
		if len(plies) > 0 && plies[len(plies)-1] != c.Ply {
			far = -1
		}
		plies = append(plies, c.Ply)
		d := max(c.AwayOnRoll-state.AwayOnRoll, state.AwayOnRoll-c.AwayOnRoll) + max(c.AwayOpponent-state.AwayOpponent, state.AwayOpponent-c.AwayOpponent)
		if d < far || (far < 0 && d != 0) {
			t.Errorf("%d/%d at %d ply comes %d away from the position's score, after %d", c.AwayOnRoll, c.AwayOpponent, c.Ply, d, far)
		}
		far = d
	}); err != nil {
		t.Fatal(err)
	}
	if len(plies) != 2*49 || !slices.IsSorted(plies) {
		t.Fatalf("cells arrived at plies %v, want 49 at 0 then 49 at 1", plies)
	}
}

// Once a map is cancelled nothing more is handed out, whatever its workers were
// searching, and the call says so: at the instant phase as at the deepest.
func TestMaps_ACancelledMapHandsOutNothing(t *testing.T) {
	s := at(t, 2)
	for _, stopAt := range []int{0, 1, 2} {
		for name, run := range map[string]func(context.Context, func(ply int)) error{
			"rolls": func(ctx context.Context, seen func(int)) error {
				_, err := (*Cache)(nil).RollMap(ctx, "", decode(t, openingXGID), nil, s, LocalExec(0, s), func(_ int, r RollMapRow) { seen(r.Ply) })
				return err
			},
			"scores": func(ctx context.Context, seen func(int)) error {
				_, err := (*Cache)(nil).ScoreMap(ctx, "", withDice(t, scoreMapCheckerXGID, 3, 1), nil, 5, s, LocalExec(0, s), func(_ int, c ScoreMapCell) { seen(c.Ply) })
				return err
			},
		} {
			ctx, cancel := context.WithCancel(context.Background())
			after := 0
			err := run(ctx, func(ply int) {
				if ctx.Err() != nil {
					after++
				}
				if ply == stopAt {
					cancel()
				}
			})
			cancel()
			if !errors.Is(err, context.Canceled) || after != 0 {
				t.Errorf("%s cancelled at %d ply: %d answers after it, error %v", name, stopAt, after, err)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ComputeCubeMatrix(ctx, decode(t, openingXGID), nil, 9, s, LocalExec(0, s)); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled cube matrix: %v", err)
	}
}

// LocalExec runs every cell once and never more than deepWidth at once on a deep
// map, so the cores left over go to the cells' own forks.
func TestLocalExec_DeepMapIsNarrow(t *testing.T) {
	var mu sync.Mutex
	calls := map[int]int{}
	running, peak := 0, 0
	err := LocalExec(0, at(t, 2))(30, func(i int, ev analyst.Evaluator) {
		mu.Lock()
		calls[i]++
		running++
		peak = max(peak, running)
		mu.Unlock()
		_, _ = ev.Evaluate(withDice(t, openingXGID, 3, 1), nil, at(t, 0))
		mu.Lock()
		running--
		mu.Unlock()
	})
	if err != nil || len(calls) != 30 || peak > deepWidth {
		t.Fatalf("%d cells called, %d at once (width %d), %v", len(calls), peak, deepWidth, err)
	}
	for i, n := range calls {
		if n != 1 {
			t.Fatalf("cell %d called %d times", i, n)
		}
	}
}
