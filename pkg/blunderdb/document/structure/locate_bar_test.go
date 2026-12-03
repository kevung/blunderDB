package structure

import "testing"

// barBoard draws a diagram as the synthetic book does and returns the
// canvas, the page's dpi and the drawn bar's inner edges (b, c) in page
// pixels; edit then changes the drawing before it is read.
func barBoard(t *testing.T, edit func(c *canvas, ox, oy, b, cc, y1 int, p float64)) ([]zone, int, int) {
	t.Helper()
	const p = 30.0
	c := newCanvas(1200, 900)
	ox, oy := 200, 200
	c.draw(synthPos{top: [25]int{24: 2, 13: 5, 8: 3, 6: 5}, bottom: [25]int{24: 2, 13: 5, 8: 3, 6: 5}}, ox, oy, plainOpts(p))
	tk := 3
	a := ox + tk
	b := a + int(6*p)
	cc := b + int(p)
	y1 := oy + tk + int(11*p)
	edit(c, ox, oy, b, cc, y1, p)
	g := normalize(fromImage(c.image()))
	var kept []zone
	for _, z := range locate(g, 150, nil) {
		if z.reject == "" {
			kept = append(kept, z)
		}
	}
	return kept, b, cc
}

// A bar drawn without its two strokes (pale, or hidden behind the checkers
// stacked beside it) is framed by the points alone, its edges within a fifth
// of a point of where they are: points drawn narrower than their column leave
// the bar's width that much free.
func TestLocateBarWithoutStrokes(t *testing.T) {
	zs, b, cc := barBoard(t, func(c *canvas, ox, oy, b, cc, y1 int, p float64) {
		c.rect(b, oy+3, b+2, y1, 1)
		c.rect(cc-2, oy+3, cc, y1, 1)
	})
	if len(zs) != 1 {
		t.Fatalf("%d diagrams, want 1", len(zs))
	}
	f := zs[0].field
	if d := f[1] - float64(b); d < -6 || d > 6 {
		t.Errorf("bar's left edge at %.0f, drawn at %d", f[1], b)
	}
	if d := f[2] - float64(cc); d < -6 || d > 6 {
		t.Errorf("bar's right edge at %.0f, drawn at %d", f[2], cc)
	}
}

// Two halves framed apart, the bar's contents (a checker, the cube) joined
// to one of them, are still one diagram.
func TestLocateHalvesWithBarContents(t *testing.T) {
	zs, _, _ := barBoard(t, func(c *canvas, ox, oy, b, cc, y1 int, p float64) {
		c.rect(b+2, oy, cc-2, oy+3, 1)
		c.rect(b+2, y1, cc-2, y1+3, 1)
		r := 0.35 * p
		c.disc(float64(b+1)+r, float64(oy+y1)/2+2*p, r, 0.2)
		c.rect(b+2, (oy+y1)/2-int(p/2), cc-6, (oy+y1)/2+int(p/2), 0)
	})
	if len(zs) != 1 {
		t.Fatalf("%d diagrams, want 1", len(zs))
	}
	if bb := zs[0].bbox; bb.x0 > 200 || bb.x1 < 200+6+13*30 {
		t.Errorf("diagram %v, want both halves", image2Rect(bb))
	}
}

// Half a board drawn alone is not framed by its points as a whole board.
func TestLocateHalfBoardAlone(t *testing.T) {
	zs, _, _ := barBoard(t, func(c *canvas, ox, oy, b, cc, y1 int, p float64) {
		c.rect(b+2, oy-5, c.w, c.h, 1)
		c.rect(b, oy, b+2, y1+3, 0)
	})
	if len(zs) != 0 {
		t.Fatalf("%d diagrams, want 0", len(zs))
	}
}
