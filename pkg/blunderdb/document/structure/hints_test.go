package structure

import (
	"context"
	"errors"
	"math/rand"
	"testing"
)

// shownHints are the gestures a person makes on the first diagram of
// unconfirmedBook: its field, a checker of each player and the side of the
// bottom player's home, as fractions of the page.
func shownHints(home string) *Hints {
	const W, H = 1275.0, 1650.0
	const ox, oy, p, t = 300, 200, 36.0, 3
	a, cc := float64(ox+t), float64(ox+t)+6*p+p
	y0, y1 := float64(oy+t), float64(oy+t)+11*p
	centre := func(top bool, j int) [2]float64 {
		base := a
		if j >= 6 {
			base = cc
		}
		y := y1 - 0.48*p
		if top {
			y = y0 + 0.48*p
		}
		return [2]float64{(base + float64(j%6)*p + p/2) / W, y / H}
	}
	s := randomPos(rand.New(rand.NewSource(11)))
	h := &Hints{Field: [4]float64{a / W, y0 / H, (cc + 6*p) / W, y1 / H}, Home: home}
	for q := 1; q <= 12; q++ {
		if s.bottom[q] > 0 && h.Bottom == ([2]float64{}) {
			h.Bottom = centre(false, 12-q)
		}
		if s.top[q] > 0 && h.Top == ([2]float64{}) {
			h.Top = centre(true, 12-q)
		}
	}
	return h
}

// TestHintsDirection: a document without printed pips reads its direction of
// play as a supposition; shown by a person, it is no longer a doubt and the
// boards are those drawn. Shown the wrong way, every board is the mirror —
// and none is sure, since no printed pips confirm it.
func TestHintsDirection(t *testing.T) {
	src, want := unconfirmedBook(t)
	h := shownHints("right")
	if h.Bottom == ([2]float64{}) || h.Top == ([2]float64{}) {
		t.Fatal("no checker of each player on the first diagram")
	}
	res, err := ReadHinted(context.Background(), src, h, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Profile.DirectionShown || !res.Profile.DirectionVoted {
		t.Fatalf("profile %+v: the direction shown is not taken", res.Profile)
	}
	for i, d := range res.Diagrams {
		if d.Board != want[i] {
			t.Errorf("diagram %d: board %s, want %s", i+1, d.Board, want[i])
		}
		for _, x := range d.Doubts {
			if x.Field == "orientation" {
				t.Errorf("diagram %d: doubt %+v under a direction shown", i+1, x)
			}
		}
	}
	res, err = ReadHinted(context.Background(), src, shownHints("left"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range res.Diagrams {
		if d.Board == want[i] || d.CheckersSure {
			t.Errorf("diagram %d under the wrong direction: board %s, sure %v", i+1, d.Board, d.CheckersSure)
		}
	}
}

// TestHintsStep: a stack shown with its count stands for a step no column
// gives; where the document's own stacks give one, a gesture's coarser
// step does not replace it.
func TestHintsStep(t *testing.T) {
	src, want := unconfirmedBook(t)
	plain, err := Read(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	h := shownHints("right")
	const H = 1650.0
	h.StackBase = [2]float64{0.5, 0.5}
	h.StackTop = [2]float64{0.5, (0.5*H - 4*0.6*36) / H}
	h.StackCount = 5
	res, err := ReadHinted(context.Background(), src, h, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Profile.Step != plain.Profile.Step {
		t.Errorf("step %.3f, learned %.3f", res.Profile.Step, plain.Profile.Step)
	}
	for i, d := range res.Diagrams {
		if d.Board != want[i] {
			t.Errorf("diagram %d: board %s, want %s", i+1, d.Board, want[i])
		}
	}
	if g, ok := estimateGeometry([][]hole{{{0, 0, 30, 20}, {50, 0, 30, 20}, {100, 0, 30, 20}, {150, 0, 30, 20}, {200, 0, 30, 20}}}, []float64{36}, 0.61); !ok || g.step != 0.61 {
		t.Errorf("no column gives a step: %+v %v, want the step shown", g, ok)
	}
}

// TestHintsRefused: hints that do not hold together are refused before any
// page is read past the one shown.
func TestHintsRefused(t *testing.T) {
	src, _ := unconfirmedBook(t)
	good := shownHints("right")
	cases := map[string]func(h *Hints){
		"home without checkers": func(h *Hints) { h.Bottom, h.Top = [2]float64{}, [2]float64{} },
		"one checker":           func(h *Hints) { h.Top = [2]float64{} },
		"field inverted":        func(h *Hints) { h.Field[0], h.Field[2] = h.Field[2], h.Field[0] },
		"off the page":          func(h *Hints) { h.Bottom[0] = 1.5 },
		"home up":               func(h *Hints) { h.Home = "up" },
		"stack of one":          func(h *Hints) { h.StackBase, h.StackTop, h.StackCount = [2]float64{0.5, 0.5}, [2]float64{0.5, 0.4}, 1 },
		"page past the end":     func(h *Hints) { h.Page = 99 },
		"same checker twice":    func(h *Hints) { h.Top = h.Bottom },
		"no drawing at field":   func(h *Hints) { h.Field = [4]float64{0.01, 0.9, 0.1, 0.99} },
		"pips inside the field": func(h *Hints) { h.Pips = [2]float64{(h.Field[0] + h.Field[2]) / 2, (h.Field[1] + h.Field[3]) / 2} },
	}
	for name, spoil := range cases {
		h := *good
		spoil(&h)
		if _, err := ReadHinted(context.Background(), src, &h, nil); !errors.Is(err, ErrHints) {
			t.Errorf("%s: err %v, want ErrHints", name, err)
		}
	}
}
