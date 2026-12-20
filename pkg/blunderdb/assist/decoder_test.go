package assist

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// sideBySide is eachFunc on every core.
func sideBySide(ctx context.Context, n int, unit func(i int, searcher *gammonnet.Searcher)) error {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(n, runtime.GOMAXPROCS(0)) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n && ctx.Err() == nil; i = int(next.Add(1)) - 1 {
				unit(i, nil)
			}
		})
	}
	wg.Wait()
	return ctx.Err()
}

type oracle struct {
	H, C1  int
	Params struct {
		Pi        float64 `json:"pi"`
		T, Tb     float64
		Rho       float64 `json:"rho"`
		False     float64 `json:"p_faux"`
		Missed    float64 `json:"p_manque"`
		MissedOpe float64 `json:"p_manque_ouv"`
		New       float64 `json:"p_nouv"`
	}
	Plays []struct {
		Game           int
		Side           side
		Dice           [2]int
		Imposed, First bool
		RollMS, TickMS *int64
		After          []int
		OnEvent        bool
		Event          int
	}
	Sequence []struct {
		Play    *int
		NewGame int
		Side    side
		Event   int
	}
	On, Off *struct {
		Actions, Cubes int
		Channels       map[string]int
		Interventions  [][3]any
	}
}

func (o *oracle) params() params {
	p := o.Params
	return params{persistent: p.Pi, pointHeat: p.T, barHeat: p.Tb, floor: p.Rho,
		falseEvent: p.False, missed: p.Missed, missedOpening: p.MissedOpe, newGame: p.New}
}

// match is one of the campaign's, its events and rests Python's.
type match struct {
	oracle
	cache  DiceCache
	events []Event
	rests  []*Reading
	// pythonRolls is the likelihood of the rolls as Python has it. Its softmax
	// rounds the last bit of a float32 otherwise, which settles the few exact ties
	// between two paths.
	pythonRolls [][nRolls]float64
}

// seenAsPython is m with the bands out of the picture masked as Python does: by
// point where they are numbered by place. Only a picture with a hidden band, all
// in one match, tells them apart; ours is the right one.
func (m *match) seenAsPython() *match {
	v, out := viewOf(m.H, m.C1), *m
	out.rests = make([]*Reading, len(m.rests))
	for n, r := range m.rests {
		if r == nil {
			continue
		}
		moved := *r
		moved.Seen = slices.Clone(r.Seen)
		for i := 1; i <= bands; i++ {
			moved.Seen[v.bandOf(i)] = r.Seen[i-1]
		}
		out.rests[n] = &moved
	}
	return &out
}

func readMatch(t testing.TB, dir string) *match {
	t.Helper()
	m := new(match)
	readJSON(t, filepath.Join(dir, "oracle.json"), &m.oracle)
	des, ev, preds := readNPZ(t, filepath.Join(dir, "des.npz")), readNPZ(t, filepath.Join(dir, "ev.npz")), readNPZ(t, filepath.Join(dir, "preds.npz"))
	m.cache = DiceCache{MS: integers(des["ms"]), found: singles(des["P"]), logp: singles(des["lp"])}
	m.events = m.cache.events()
	m.rests = make([]*Reading, len(m.events))
	all := readingsOf(integers(ev["repos_ms"]), singles(preds["logp"]), singles(preds["logpb"]), singles(preds["vu"]))
	for i, n := range integers(preds["n"]) {
		m.rests[n] = &all[i]
	}
	lj := readNPZ(t, filepath.Join(dir, "rolls.npz"))["logp"]
	m.pythonRolls = make([][nRolls]float64, len(m.events))
	for i := range m.pythonRolls {
		copy(m.pythonRolls[i][:], lj[i*nRolls:])
	}
	return m
}

func (m *match) decoder(prior bool, each eachFunc) *decoder {
	return newDecoder(&m.cache, m.events, m.rests, viewOf(m.H, m.C1), m.params(), newPlayCache(), prior, each)
}

func eachMatch(t *testing.T, run func(t *testing.T, dir string)) {
	root := os.Getenv(matchesEnv)
	if root == "" {
		t.Skipf("%s is not set", matchesEnv)
	}
	dirs, err := filepath.Glob(filepath.Join(root, "*", "oracle.json"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no match under %s: %v", root, err)
	}
	for _, path := range dirs {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) { run(t, filepath.Dir(path)) })
	}
}

// fullPath is what Python decodes: [event, kind, board, roll, side] a step.
func fullPath(t *testing.T, path string) (out []step) {
	t.Helper()
	var all [][5]any
	readJSON(t, path, &all)
	kinds := map[string]kind{"jet": rolled, "manque": missed, "nouv": newGame}
	for _, e := range all {
		s := step{event: int(e[0].(float64)), kind: kinds[e[1].(string)], side: side(e[4].(float64))}
		for i, n := range e[2].([]any) {
			s.board[i] = int8(n.(float64))
		}
		if e[3] != nil {
			r := e[3].([]any)
			s.roll = int8(slices.Index(rolls[:], [2]int{int(r[0].(float64)), int(r[1].(float64))}))
		}
		out = append(out, s)
	}
	return out
}

func TestWholeMatches_DecodedAsPython(t *testing.T) {
	eachMatch(t, func(t *testing.T, dir string) {
		m := readMatch(t, dir)
		for _, set := range []struct {
			name, file string
			prior      bool
		}{{"on", "full.json", true}, {"off", "full0.json", false}} {
			t.Run(set.name, func(t *testing.T) {
				if _, err := os.Stat(filepath.Join(dir, set.file)); err != nil {
					t.Skip(err)
				}
				want := fullPath(t, filepath.Join(dir, set.file))
				d := m.seenAsPython().decoder(set.prior, sideBySide)
				d.dice = m.pythonRolls
				start := time.Now()
				var got []step
				err := d.run(context.Background(), 0, []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}, false,
					func(s []step) bool { got = append(got, s...); return true })
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("%d steps in %v", len(got), time.Since(start).Round(time.Millisecond))
				differ, shown := 0, 0
				for i := range max(len(got), len(want)) {
					if i >= len(got) || i >= len(want) || got[i] != want[i] {
						if differ++; shown < 3 && i < min(len(got), len(want)) {
							shown++
							t.Logf("step %d: %v, Python %v", i, got[i], want[i])
						}
					}
				}
				if differ > 0 {
					t.Errorf("%d steps of %d are not Python's (%d)", differ, len(got), len(want))
				}
			})
		}
	})
}

func TestWholeMatches_RollsAsLikelyAsWithPython(t *testing.T) {
	eachMatch(t, func(t *testing.T, dir string) {
		m := readMatch(t, dir)
		for i, e := range m.events {
			for r, lp := range m.cache.rollsOf(e) {
				if want := m.pythonRolls[i][r]; math.Abs(lp-want) > 1e-6 {
					t.Errorf("event %d, roll %v: %v, Python %v", i, rolls[r], lp, want)
				}
			}
		}
	})
}
