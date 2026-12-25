package assist

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

// scoreGap is how far the score of a path may be from Python's. The chances of the
// dice are float32 on both sides, rounded in another order: one unit in the last
// place, 6e-8, for each of the two dice of a dozen events.
const scoreGap = 24 * 6e-8

// synthetic is a match nobody played and what Python's decoder makes of it, prior on
// and off (tools/vision/synthetic_reference.py). Unlike the recorded ones it belongs
// to the repository: its trace holds a case of each rule.
type synthetic struct {
	drawn
	// Flipped is a few rolls, of which the prior changes one: a roll, not a play.
	Flipped drawn
}

type drawn struct {
	Names   []string
	Trace   json.RawMessage
	On, Off struct {
		Score float64
		Steps [][5]any
		// Traits, Wrong and States are, for each play, what its doubt is drawn from,
		// the chance that it is wrong and how sure it is; Seen the roll and the board
		// the pictures alone prefer, none when they are the play's.
		Traits [][]*float64
		Wrong  []float64
		States []Doubt
		Seen   []*[2][]int
	}
}

func readSynthetic(t *testing.T) (s synthetic) {
	t.Helper()
	readJSON(t, "testdata/synthetic.json", &s)
	return s
}

func (d *drawn) trace(t *testing.T) *Trace {
	t.Helper()
	trace, err := ParseTrace(d.Trace)
	if err != nil {
		t.Fatal(err)
	}
	return trace
}

func TestSyntheticMatch_DecodedAsPython(t *testing.T) {
	s := readSynthetic(t)
	for _, set := range []struct {
		name    string
		trace   *Trace
		noPrior bool
		score   float64
		steps   [][5]any
	}{
		{"on", s.trace(t), false, s.On.Score, s.On.Steps},
		{"off", s.trace(t), true, s.Off.Score, s.Off.Steps},
		{"flipped", s.Flipped.trace(t), false, s.Flipped.On.Score, s.Flipped.On.Steps},
	} {
		t.Run(set.name, func(t *testing.T) {
			d, err := NewDecoder(context.Background(), set.trace, Options{NoPrior: set.noPrior, Each: sideBySide})
			if err != nil {
				t.Fatal(err)
			}
			d.d.cache.asPython()
			beam := []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}
			for i := range d.events {
				if beam, err = d.d.advance(context.Background(), i, beam, false); err != nil {
					t.Fatal(err)
				}
			}
			best := bestOf(beam)
			var got []step
			for _, n := range stepsAfter(best.last, nil) {
				got = append(got, n.step)
			}
			want := stepsOf(set.steps)
			for _, i := range differing(got, want) {
				if i < min(len(got), len(want)) {
					t.Errorf("step %d: %v, Python %v", i, got[i], want[i])
				}
			}
			if len(got) != len(want) {
				t.Errorf("%d steps, Python %d", len(got), len(want))
			}
			gap := best.score - set.score
			t.Logf("score %v, %g from Python's", best.score, gap)
			if math.Abs(gap) > scoreGap {
				t.Errorf("score %v, Python %v", best.score, set.score)
			}
		})
	}
}

// No path Python keeps on the synthetic match opens on a double: there, what one costs
// does not show. The rules forbid it: however sure the dice, that nobody rolled them is
// likelier; not so with any other board.
func TestDecoder_ADoubleNeverOpensAGame(t *testing.T) {
	const double = 11 // 3-3
	if r := rolls[double]; r[0] != 3 || r[1] != 3 {
		t.Fatalf("roll %d is %v", double, r)
	}
	second := openingBoard
	second[8], second[6], second[5] = -2, -4, -2 // 8/5 6/5
	for _, c := range []struct {
		name   string
		board  board
		double bool
	}{{"opening", openingBoard, false}, {"later", second, true}} {
		cache := &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)}
		d, err := newDecoder(context.Background(), cache, []Event{sureEvent(10000, 13000, double)}, []*Reading{nil}, fromBelow, counted, newPlayCache(), false, sideBySide)
		if err != nil {
			t.Fatal(err)
		}
		var got []step
		if err := d.run(context.Background(), 0, []*hypothesis{startAt(0, c.board, player1)}, true, func(nodes []*node) bool {
			for _, n := range nodes {
				got = append(got, n.step)
			}
			return true
		}); err != nil {
			t.Fatal(err)
		}
		if played := len(got) == 1 && got[0].kind == rolled && got[0].roll == double; played != c.double {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
