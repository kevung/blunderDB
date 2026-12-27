package assist

import (
	"context"
	"math"
	"slices"
	"testing"
)

// traitGap is how far a trait or a chance may be from Python's: the chances of the
// dice are float32 on both sides, rounded in another order.
const traitGap = 1e-5

// The traits of every play of the synthetic matches, what the pictures alone prefer to
// it, the chance that it is wrong and how sure it is are those Python finds with the
// coefficients embedded here.
func TestSyntheticMatch_DoubtedAsPython(t *testing.T) {
	s := readSynthetic(t)
	fittedOnPrior(t)
	if !slices.Equal(fitted.Names, traitNames[:]) {
		t.Fatalf("traits %v, embedded %v", traitNames, fitted.Names)
	}
	seen, states, changedRoll := [nTraits]bool{}, map[Doubt]bool{}, false
	for name, m := range map[string]*drawn{"match": &s.drawn, "flipped": &s.Flipped} {
		if !slices.Equal(m.Names, traitNames[:]) {
			t.Fatalf("traits %v, Python's %v", traitNames, m.Names)
		}
		d, err := NewDecoder(context.Background(), m.trace(t), Options{Each: sideBySide})
		if err != nil {
			t.Fatal(err)
		}
		d.d.cache.asPython()
		row, python := 0, m.On
		if n := len(python.Traits); len(python.Wrong) != n || len(python.States) != n || len(python.Seen) != n {
			t.Fatalf("%s: %d plays in Python, %d chances, %d states, %d seen", name, n, len(python.Wrong), len(python.States), len(python.Seen))
		}
		both := []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}
		if err := d.d.settle(context.Background(), 0, both, false, eachStep(func(j *judged) bool {
			if j.step.kind == newGame {
				return true
			}
			if row >= len(python.Traits) {
				t.Fatalf("%s: Python has %d plays only", name, row)
			}
			board, roll, changed := d.d.seenAlone(&j.at, j.step, j.next)
			if want := python.Seen[row]; changed != (want != nil) || changed && (rolls[roll] != [2]int(want[0]) || board != boardFrom(want[1])) {
				t.Errorf("%s, play %d: seen %v %v %v, Python %v", name, row, changed, rolls[roll], board, want)
			}
			changedRoll = changedRoll || changed && roll != j.step.roll && python.States[row] == Check
			got := d.d.traitsOf(&j.at, j.step, j.next, changed || j.changed)
			for i, want := range python.Traits[row] {
				if want == nil != math.IsNaN(got[i]) || want != nil && math.Abs(got[i]-*want) > traitGap {
					t.Errorf("%s, play %d, %s: %v, Python %v", name, row, traitNames[i], got[i], want)
				}
				seen[i] = seen[i] || want != nil && *want != 0
			}
			state, p := d.d.doubtOf(&got)
			if want := python.Wrong[row]; math.Abs(p-want) > traitGap {
				t.Errorf("%s, play %d: wrong with %v, Python %v", name, row, p, want)
			}
			if want := python.States[row]; state != want {
				t.Errorf("%s, play %d: %s, Python %s", name, row, state, want)
			}
			states[state] = true
			row++
			return true
		})); err != nil {
			t.Fatal(err)
		}
		if row != len(python.Traits) {
			t.Errorf("%s: %d plays, Python %d", name, row, len(python.Traits))
		}
	}
	for i := range seen {
		if !seen[i] {
			t.Errorf("no play has %s", traitNames[i])
		}
	}
	if len(states) != 3 || !changedRoll {
		t.Errorf("states %v; a roll changed by the prior: %v", states, changedRoll)
	}
}

func TestDoubtOf_NeverSureWhereNothingBacksIt(t *testing.T) {
	good := traits{}
	copy(good[:], fitted.Missing)
	good[slices.Index(traitNames[:], "margin_play")] = traitCap
	good[slices.Index(traitNames[:], "margin_roll")] = traitCap
	with := func(name string) *traits {
		x := good
		if name != "" {
			x[slices.Index(traitNames[:], name)] = 1
		}
		return &x
	}
	on, off := &decoder{prior: true}, &decoder{}
	if fitted.Prior != priorVersion {
		t.Errorf("the embedded map was fitted under the prior of %q, the one in use is %s: fit it again", fitted.Prior, priorVersion)
	}
	fittedOnPrior(t)
	fitted.Prior = "another"
	if got, p := on.doubtOf(with("")); got != Check {
		t.Errorf("a map fitted on another prior: %s at %v, want %s", got, p, Check)
	}
	fitted.Prior = priorVersion
	for _, c := range []struct {
		name string
		d    *decoder
		x    *traits
		want Doubt
	}{
		{"seen without a rival", on, with(""), Sure},
		{"changed by the prior", on, with("changed"), Check},
		{"no event shows the roll", on, with("missed"), Uncertain},
		{"no picture shows the board", on, with("unshown"), Uncertain},
		{"the map was not measured without the prior", off, with(""), Check},
	} {
		if got, p := c.d.doubtOf(c.x); got != c.want {
			t.Errorf("%s: %s at %v, want %s", c.name, got, p, c.want)
		}
	}
}
