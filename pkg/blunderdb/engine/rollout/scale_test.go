package rollout

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// TestMoneyRolloutsIgnoreTheSizeOfTheCube: equities are per unit of the cube of
// the position, so in money the same dice give the same bits whatever it shows,
// up to the highest cube Grebe accepts.
func TestMoneyRolloutsIgnoreTheSizeOfTheCube(t *testing.T) {
	heavy(t)
	const (
		contact = "-a-a--E-C---eE---c-e----B-"
		race    = "-BCCCCA------------accccb-"
	)
	for _, c := range []struct {
		name, board string
		s           Settings
	}{
		{"contact, fast", contact, Fast()},
		{"contact, standard", contact, Standard()},
		{"race, fast", race, Fast()},
		{"race, standard", race, Standard()},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.s.Engine = Grebe
			var want *Result
			for _, exp := range []int{0, 1, 4, 5, 6} {
				pos := decode(t, fmt.Sprintf("XGID=%s:%d:1:1:00:0:0:0:0:10", c.board, exp))
				if pos.Cube.Value != exp || pos.Cube.Owner != pos.PlayerOnRoll {
					t.Fatalf("read as cube %+v", pos.Cube)
				}
				r, err := Run(context.Background(), pos, c.s, Options{})
				if err != nil {
					t.Fatalf("cube %d: %v", 1<<exp, err)
				}
				t.Logf("cube %d: no double %v ± %v, double/take %v ± %v", 1<<exp,
					r.Cube.NoDouble.Equity, r.Cube.NoDouble.StdErr, r.Cube.DoubleTake.Equity, r.Cube.DoubleTake.StdErr)
				if want == nil {
					want = r
				} else if !reflect.DeepEqual(r, want) {
					t.Errorf("cube %d does not give the numbers of cube 1", 1<<exp)
				}
			}
		})
	}
}

// TestGrebeWeighsEveryDoubleARolloutAllows: where Grebe forbids a double it
// repeats the value of no double, and that tie reads as a double. Its cap and the
// rollout's must therefore be one: every double allowed is weighed, up to the
// last, and none is made past it.
func TestGrebeWeighsEveryDoubleARolloutAllows(t *testing.T) {
	const board = "XGID=-a-a--E-C---eE---c-e----B-:"
	for _, tail := range []string{
		"0:0:1:00:0:0:0:0:10",  // money
		"6:1:1:00:0:0:0:0:10",  // money, 64-cube
		"0:0:1:00:2:1:0:5:10",  // 3-away 4-away
		"0:0:1:00:4:1:1:5:10",  // Crawford
		"0:0:1:00:0:4:0:25:10", // 25-away 21-away
	} {
		setup, err := prepare(context.Background(), decode(t, board+tail), Settings{Engine: Grebe, MaxGames: 36, Seed: 1}, Options{noDecision: true})
		if err != nil {
			t.Fatal(err)
		}
		tab := setup.t
		p, err := newGrebePlayer(tab)
		if err != nil {
			t.Fatal(err)
		}
		w := p.(*grebePlayer)
		start := setup.branches[0].start
		mover := start.Turn
		top, allowed := 64, 0
		if !tab.match {
			top = tab.rootCube * 2 * maxMoneyCube
		}
		for value := tab.rootCube; value <= top; value *= 2 {
			for _, owner := range []uint8{mover, 1 - mover} {
				c := cubeState{value, int(owner)}
				g := w.at(&start, c)
				v, err := w.ev.Worth(&g, grebeCubePly)
				if err != nil {
					t.Fatal(err)
				}
				got, err := w.cube(&start, c, false)
				if err != nil {
					t.Fatal(err)
				}
				if tab.canDouble(c, mover) {
					allowed++
					if v.DoubleTake == v.NoDouble {
						t.Errorf("%s, cube %+v: the double is allowed and not weighed", tail, c)
					}
				} else if got.action != gammonnet.NoDouble {
					t.Errorf("%s, cube %+v: doubles a cube that may not turn", tail, c)
				}
			}
		}
		if allowed == 0 && !tab.crawford {
			t.Errorf("%s: no double allowed", tail)
		}
	}
}
