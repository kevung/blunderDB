package structure

import (
	"encoding/hex"
	"math/bits"
	"strconv"
	"strings"
)

// A shape is the mark printed in a small box — the figure on a checker, the
// face of a cube — kept as bits so that a correction a person makes on one
// diagram can be replayed on the diagrams that print the same mark
// (document.ProposeReplay). It holds no image: a grid of shapeGrid × shapeGrid
// cells, each set when the cell is ink rather than ground, fitted to the
// mark's own extent so that the same glyph printed in another diagram of the
// same document, a pixel off or a little larger, gives nearly the same bits.
const shapeGrid = 12

// shapeTolerance is the share of cells two shapes may differ by and still be
// the same mark: under it a scan's noise, over it another glyph (a 6 and an
// 8 of one font differ by about a fifth of their cells at this grid).
const shapeTolerance = 0.08

// shapeOf is the mark inside the box of g (pixels, x1 and y1 excluded): ""
// when the box holds no mark distinct from its ground, or too few pixels to
// tell one. The ground is the box's majority tone, light or dark, so a figure
// printed light on a filled face is drawn as one printed dark on paper.
func shapeOf(g *raster, x0, y0, x1, y1 int) string {
	x0, y0, x1, y1 = max(0, x0), max(0, y0), min(g.w, x1), min(g.h, y1)
	if x1-x0 < 6 || y1-y0 < 6 {
		return ""
	}
	lo, hi := float32(1), float32(0)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			v := g.at(x, y)
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if hi-lo < 0.25 {
		return ""
	}
	mid := (lo + hi) / 2
	dark := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if g.at(x, y) < mid {
				dark++
			}
		}
	}
	inkDark := 2*dark < (x1-x0)*(y1-y0)
	ink := func(x, y int) bool { return (g.at(x, y) < mid) == inkDark }
	bx0, by0, bx1, by1 := x1, y1, x0, y0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if ink(x, y) {
				bx0, by0, bx1, by1 = min(bx0, x), min(by0, y), max(bx1, x+1), max(by1, y+1)
			}
		}
	}
	w, h := bx1-bx0, by1-by0
	if w < 2 || h < 3 {
		return ""
	}
	var cells [shapeGrid * shapeGrid / 8]byte
	for cy := 0; cy < shapeGrid; cy++ {
		for cx := 0; cx < shapeGrid; cx++ {
			ya, yb := by0+cy*h/shapeGrid, by0+((cy+1)*h+shapeGrid-1)/shapeGrid
			xa, xb := bx0+cx*w/shapeGrid, bx0+((cx+1)*w+shapeGrid-1)/shapeGrid
			n, on := 0, 0
			for y := ya; y < max(yb, ya+1); y++ {
				for x := xa; x < max(xb, xa+1); x++ {
					n++
					if ink(x, y) {
						on++
					}
				}
			}
			if 2*on >= n {
				i := cy*shapeGrid + cx
				cells[i/8] |= 1 << (i % 8)
			}
		}
	}
	// The mark's aspect, in tenths, tells a 1 from a wider figure that the
	// grid, stretched to the extent, would otherwise make alike.
	return strconv.Itoa(roundHalfEven(10*float64(w)/float64(h))) + ":" + hex.EncodeToString(cells[:])
}

// SameShape reports whether two shapes are the same mark: aspects within a
// tenth of each other and cells within shapeTolerance. An empty shape is
// never the same as any.
func SameShape(a, b string) bool {
	d, ok := shapeDistance(a, b)
	return ok && float64(d) <= shapeTolerance*shapeGrid*shapeGrid
}

// shapeDistance is the number of cells two shapes differ by; false when
// either is empty or malformed or their aspects differ by more than a tenth.
func shapeDistance(a, b string) (int, bool) {
	ra, ca, ok1 := splitShape(a)
	rb, cb, ok2 := splitShape(b)
	if !ok1 || !ok2 || ra-rb > 1 || rb-ra > 1 {
		return 0, false
	}
	d := 0
	for i := range ca {
		d += bits.OnesCount8(ca[i] ^ cb[i])
	}
	return d, true
}

func splitShape(s string) (int, []byte, bool) {
	r, c, ok := strings.Cut(s, ":")
	if !ok {
		return 0, nil, false
	}
	n, err := strconv.Atoi(r)
	cells, err2 := hex.DecodeString(c)
	if err != nil || err2 != nil || len(cells) != shapeGrid*shapeGrid/8 {
		return 0, nil, false
	}
	return n, cells, true
}
