package assist

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
)

// sideBySide is EachFunc on every core.
var sideBySide = OnCores(cores.Process())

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

func (m *match) decoder(prior bool, each EachFunc) *decoder {
	d, err := newDecoder(context.Background(), &m.cache, m.events, m.rests, viewOf(m.H, m.C1), m.params(), newPlayCache(), prior, each)
	if err != nil {
		panic(err)
	}
	return d
}

func eachMatch(t *testing.T, run func(t *testing.T, dir string)) {
	root := os.Getenv(matchesEnv)
	if root == "" {
		t.Skipf("%s is not set", matchesEnv)
	}
	dirs, err := filepath.Glob(filepath.Join(root, "*", "oracle.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) == 0 {
		t.Skipf("%s has no oracle.json: tools/vision/decoder_reference.py writes them", root)
	}
	for _, path := range dirs {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) { run(t, filepath.Dir(path)) })
	}
}

// fullPath is what Python decodes: [event, kind, board, roll, side] a step.
func fullPath(t *testing.T, path string) []step {
	t.Helper()
	var all [][5]any
	readJSON(t, path, &all)
	return stepsOf(all)
}

func stepsOf(all [][5]any) (out []step) {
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

// aside is where the decoder leaves Python on the recorded matches, with the input that
// is to blame: given Python's, the two agree.
type aside struct {
	// at are the steps, or the interventions, that differ.
	at []int
	// like is the match with that input as Python has it.
	like func(*match) (*match, [][nRolls]float64)
}

// maskedAsPython and roundedAsPython are the two inputs on which the decoder and
// Python differ; the rolls are nil where the decoder keeps its own.
func maskedAsPython(m *match) (*match, [][nRolls]float64)  { return m.seenAsPython(), nil }
func roundedAsPython(m *match) (*match, [][nRolls]float64) { return m, m.pythonRolls }

// decodedAside are the only whole decodings that are not Python's.
var decodedAside = map[string]aside{
	"R1/on":    {at: []int{41, 42, 43, 44, 45, 46}, like: maskedAsPython},
	"N297/off": {at: []int{178, 179}, like: roundedAsPython},
}

func (m *match) wholePath(t *testing.T, d *decoder) (got []step) {
	t.Helper()
	err := d.run(context.Background(), 0, []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}, false,
		func(nodes []*node) bool {
			for _, n := range nodes {
				got = append(got, n.step)
			}
			return true
		})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// differing are the places where a and b are not the same.
func differing[E comparable](a, b []E) (out []int) {
	for i := range max(len(a), len(b)) {
		if i >= len(a) || i >= len(b) || a[i] != b[i] {
			out = append(out, i)
		}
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
				if set.prior {
					t.Skip(noPythonPrior)
				}
				want := fullPath(t, filepath.Join(dir, set.file))
				start := time.Now()
				got := m.wholePath(t, m.decoder(set.prior, sideBySide))
				t.Logf("%d steps in %v", len(got), time.Since(start).Round(time.Millisecond))
				known, excepted := decodedAside[filepath.Base(dir)+"/"+set.name]
				if at := differing(got, want); !slices.Equal(at, known.at) {
					t.Errorf("steps %v of %d are not Python's, only %v are known", at, len(want), known.at)
				}
				if !excepted {
					return
				}
				like, dice := known.like(m)
				d := like.decoder(set.prior, sideBySide)
				if dice != nil {
					d.dice = dice
				}
				if at := differing(like.wholePath(t, d), want); at != nil {
					t.Errorf("given Python's input, steps %v are not Python's", at)
				}
			})
		}
	})
}

func TestWholeMatches_RollsAsLikelyAsWithPython(t *testing.T) {
	eachMatch(t, func(t *testing.T, dir string) {
		m := readMatch(t, dir)
		got, err := m.cache.rolls(context.Background(), m.events)
		if err != nil {
			t.Fatal(err)
		}
		for i := range m.events {
			for r, lp := range got[i] {
				if want := m.pythonRolls[i][r]; math.Abs(lp-want) > 1e-6 {
					t.Errorf("event %d, roll %v: %v, Python %v", i, rolls[r], lp, want)
				}
			}
		}
	})
}
