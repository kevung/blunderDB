package structure

import "testing"

// A diagram printed paler than the document's others: its dark checkers,
// alike among themselves, fall out of the document's tight dark class.
func TestLocalClassesRecentreAPaleDiagram(t *testing.T) {
	cl := classes{c0: 0.33, c1: 1, t0: 0.08, t1: 0.08, split: 0.665, ok: true}
	rd := &boardReading{cols: []column{
		{discs: []disc{{mean: 0.41}, {mean: 0.41}, {mean: 0.42}}},
		{discs: []disc{{mean: 0.40}, {mean: 1}, {mean: 1}}},
	}}
	if cl.isChecker(0.42) {
		t.Fatal("the pale checker should be out of the document's class")
	}
	lc := cl.local(rd)
	if !lc.isDark(0.42) || lc.of(0.42) != 0 || lc.of(1) != 1 {
		t.Errorf("local classes %+v do not take the pale checkers as dark", lc)
	}
	// Spread dark discs are no class of their own: the document's stands.
	rd.cols[0].discs = []disc{{mean: 0.38}, {mean: 0.52}, {mean: 0.45}, {mean: 0.60}}
	rd.cols[1].discs = nil
	if lc := cl.local(rd); lc != cl {
		t.Errorf("a loose cluster moved the classes: %+v", lc)
	}
	// A diagram close to the document's grey keeps its classes.
	rd.cols[0].discs = []disc{{mean: 0.34}, {mean: 0.35}, {mean: 0.34}}
	if lc := cl.local(rd); lc != cl {
		t.Errorf("a usual diagram moved the classes: %+v", lc)
	}
}

func TestReadColumnPaperAndHatching(t *testing.T) {
	cl := classes{c0: 0.3, c1: 1, t0: 0.08, t1: 0.08, split: 0.65, ok: true, s1: 0.04}
	// Hatching ringed like a light checker, alone at a point's base or
	// above a stack.
	out, doubt, _, _ := readColumn(column{discs: []disc{{mean: 0.95, std: 0.08}}}, column{}, cl, 11)
	if doubt != "" || out[0] != nil {
		t.Errorf("hatching read as a checker: %+v %q", out[0], doubt)
	}
	out, _, _, _ = readColumn(column{discs: []disc{{mean: 1}, {mean: 0.95, std: 0.08, open: true}}}, column{}, cl, 11)
	if out[0] == nil || out[0].n != 1 {
		t.Errorf("hatching above a checker: %+v", out[0])
	}
	// Closed on top of a stack, crossed by an arrow: a checker.
	out, _, _, _ = readColumn(column{discs: []disc{{mean: 1}, {mean: 0.97, std: 0.08}}}, column{}, cl, 11)
	if out[0] == nil || out[0].n != 2 {
		t.Errorf("a checker an arrow leaves: %+v", out[0])
	}
	// The same unevenness under a checker is a stained checker, counted.
	out, _, _, _ = readColumn(column{discs: []disc{{mean: 0.95, std: 0.08}, {mean: 1}}}, column{}, cl, 11)
	if out[0] == nil || out[0].n != 2 {
		t.Errorf("a stained checker on a stack: %+v", out[0])
	}
	// Five light and five dark meeting at mid-height, with the paper
	// between them ringed by their arcs: 5 and 5, not 6 and 5.
	chain := func(ms ...float64) column {
		c := column{slotMeans: []float64{1}}
		for _, m := range ms {
			c.discs = append(c.discs, disc{mean: m})
		}
		return c
	}
	ct := chain(1, 1, 1, 1, 1, 1, 0.3, 0.3, 0.3, 0.3, 0.3)
	cb := chain(0.3, 0.3, 0.3, 0.3, 0.3, 1, 1, 1, 1, 1, 1)
	ct.discs[5].open, cb.discs[5].open = true, true
	out, doubt, _, _ = readColumn(ct, cb, cl, 11)
	if doubt != "" || out[0] == nil || out[1] == nil || out[0].n != 5 || out[1].n != 5 || out[0].class != 1 {
		t.Errorf("gap between stacks: %+v %+v %q", out[0], out[1], doubt)
	}
	// Closed all round, the sixth light disc is a checker.
	ct.discs[5].open = false
	out, _, _, _ = readColumn(ct, cb, cl, 11)
	if out[0] == nil || out[0].n != 6 {
		t.Errorf("a closed disc dropped: %+v", out[0])
	}
}

// A cube printed against a frame as thick as the opening: the frame's
// column is wiped, the cube is found.
func TestCubeBodyAgainstAThickFrame(t *testing.T) {
	const p = 50
	m := newMask(200, 600)
	for y := 0; y < 600; y++ {
		for x := 150; x < 168; x++ {
			m.p[y*m.w+x] = true
		}
	}
	for y := 280; y < 328; y++ {
		for x := 100; x < 150; x++ {
			m.p[y*m.w+x] = true
		}
	}
	if bs := solidBodies(m, 0, 0, 170, 600, p); len(bs) != 0 {
		t.Fatalf("without wiping, the cube is lost in the frame, got %v", bs)
	}
	bs := solidBodiesOf(m, 0, 0, 170, 600, p, true)
	if len(bs) != 1 || bs[0].x0 > 101 || bs[0].x1 < 149 || bs[0].y0 > 281 || bs[0].y1 < 327 {
		t.Errorf("cube bodies %v", bs)
	}
}

// A tray's stacked bars against its wall: before the wipe they make one
// oversized body with the wall, which does not vouch for them, so the body
// the wipe frees is marked so; a cube clear of the wall is found either way.
func TestCubeBodyFreedOnlyByTheWipe(t *testing.T) {
	f := frame{a: 100, b: 400, c: 450, d: 750, y0: 50, y1: 650}
	m := newMask(900, 700)
	fill := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				m.p[y*m.w+x] = true
			}
		}
	}
	fill(750, 0, 768, 700)   // the frame's side, as thick as the opening
	fill(768, 560, 818, 600) // bars stacked against it
	fill(800, 100, 845, 145) // a cube standing clear of it
	bs, freed := cubeBodies(m, 0, 0, f)
	var gotBars, gotCube bool
	for i, b := range bs {
		switch {
		case b.y0 >= 550 && b.y1 <= 610:
			gotBars = true
			if !freed[i] {
				t.Errorf("bars against the wall %v not marked freed", b)
			}
		case b.y0 >= 90 && b.y1 <= 155:
			gotCube = true
			if freed[i] {
				t.Errorf("a cube clear of the wall %v marked freed", b)
			}
		}
	}
	if !gotBars || !gotCube {
		t.Errorf("bodies %v", bs)
	}
}

// A column of nothing but uneven light discs is hatching, judged so when
// the light checkers are too many.
func TestReadColumnAllUnevenIsHatching(t *testing.T) {
	cl := classes{c0: 0.3, c1: 1, t0: 0.08, t1: 0.08, split: 0.65, ok: true, s1: 0.04}
	out, _, _, _ := readColumn(column{discs: []disc{{mean: 0.94, std: 0.07}, {mean: 0.98, std: 0.05}}}, column{}, cl, 11)
	if out[0] != nil && out[0].n != 0 {
		t.Errorf("hatching read as checkers: %+v", out[0])
	}
}

// Two light checkers an arrow crosses, uneven and the top one open, on a
// board of fifteen light checkers: counted, since nothing is in surplus.
func TestAssembleJudgesEvennessOnlyOnASurplus(t *testing.T) {
	cl := classes{c0: 0.3, c1: 1, t0: 0.08, t1: 0.08, split: 0.65, ok: true, s1: 0.04}
	rd := &boardReading{cols: make([]column, 24), n: 11}
	put := func(j int, ds ...disc) { rd.cols[j].discs = ds }
	even := disc{mean: 1}
	dark := disc{mean: 0.3}
	put(0, even, even, even, even, even)
	put(5, even, even, even, even, even)
	put(7, even, even, even)
	put(11, disc{mean: 0.95, std: 0.13}, disc{mean: 0.95, std: 0.18, open: true})
	put(12, dark, dark, dark, dark, dark)
	put(17, dark, dark, dark, dark, dark)
	put(19, dark, dark, dark, dark, dark)
	for j := range rd.cols {
		rd.cols[j].top = j < 12
		rd.cols[j].j = j % 12
	}
	a := assemble(rd, cl, "BR")
	if n := checkersOf(a.pts, a.bar, 1); n != 15 {
		t.Errorf("light checkers %d, want 15", n)
	}
	// A sixteenth light disc, uneven at a point's base: hatching dropped.
	put(9, disc{mean: 0.95, std: 0.08})
	a = assemble(rd, cl, "BR")
	if n := checkersOf(a.pts, a.bar, 1); n > 15 {
		t.Errorf("light checkers %d, hatching kept", n)
	}
}
