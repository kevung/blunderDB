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

// The traits of every play of the synthetic match, and the chance that it is wrong,
// are those vision-proto's Python finds with the coefficients embedded here.
func TestSyntheticMatch_DoubtedAsPython(t *testing.T) {
	s, trace := readSynthetic(t)
	changed := slices.Index(traitNames[:], "changed")
	if !slices.Equal(fitted.Names, traitNames[:]) || changed != nTraits-1 || !slices.Equal(s.Names, traitNames[:changed]) {
		t.Fatalf("traits %v, embedded %v, Python's %v", traitNames, fitted.Names, s.Names)
	}
	d, err := NewDecoder(context.Background(), trace, Options{Each: sideBySide})
	if err != nil {
		t.Fatal(err)
	}
	row, seen := 0, [nTraits]bool{}
	both := []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}
	if err := settle(d.d, 0, both, false, func(at *walk, n, next *node) bool {
		if n.step.kind == newGame {
			return true
		}
		if row >= len(s.On.Traits) {
			t.Fatalf("Python has %d plays only", row)
		}
		got := d.d.traitsOf(at, n.step, next, false)
		for i, want := range s.On.Traits[row] {
			if want == nil != math.IsNaN(got[i]) || want != nil && math.Abs(got[i]-*want) > traitGap {
				t.Errorf("play %d, %s: %v, Python %v", row, traitNames[i], got[i], want)
			}
			seen[i] = seen[i] || want != nil && *want != 0
		}
		if p, want := fitted.wrong(&got), s.On.Wrong[row]; math.Abs(p-want) > traitGap {
			t.Errorf("play %d: wrong with %v, Python %v", row, p, want)
		}
		row++
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if row != len(s.On.Traits) || row != len(s.On.Wrong) {
		t.Errorf("%d plays, Python %d", row, len(s.On.Traits))
	}
	for i := range changed {
		if !seen[i] {
			t.Errorf("no play of the match has %s", traitNames[i])
		}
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
