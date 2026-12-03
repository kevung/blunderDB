package structure

import (
	"math"
	"sort"
)

// lightNumber cuts out the figures a cube prints light on its filled face:
// the square b (in the pixels of g and ink) is filled when ink covers half
// its box at least (dark); its figures are then the parts of its inside
// lighter than halfway between its own ink and white, each of a figure's
// shape, one to three on one line. A part that is neither a figure nor a
// speck — a mark the figures do not explain — leaves the number unread
// (no glyphs), so its cube is named as drawn and not read. The number is
// given in the pixels of g; nil when nothing light stands on the face.
func lightNumber(g *raster, ink *mask, b box, p float64) (*printedNumber, box, bool) {
	inked := 0
	var levels []float64
	for y := b.y0; y < b.y1; y++ {
		for x := b.x0; x < b.x1; x++ {
			if ink.at(x, y) {
				inked++
				levels = append(levels, float64(g.at(x, y)))
			}
		}
	}
	if 2*inked < b.w()*b.h() {
		return nil, b, false
	}
	sort.Float64s(levels)
	dark := levels[len(levels)/2]
	thr := (dark + 1) / 2
	// A stroke the opening kept with the face (the frame, joined to it by
	// the blur across a narrow gap) is cut off at the gap: a line of the
	// box all but light. The widest part left is the face.
	b = widestPart(g, b, thr)
	side := float64(min(b.w(), b.h()))
	if float64(b.h()) < 0.45*p || float64(b.w()) < 0.45*p || float64(b.w()) > 1.33*1.33*float64(b.h()) || float64(b.h()) > 1.33*1.33*float64(b.w()) {
		return nil, b, false
	}
	// The face inside the square's edge, which its rounded corners and the
	// blur of its outline leave grey.
	m := max(1, trunc(0.06*side))
	X0, Y0, X1, Y1 := b.x0+m, b.y0+m, b.x1-m, b.y1-m
	w, h := X1-X0, Y1-Y0
	if w < 6 || h < 6 {
		return nil, b, true
	}
	figs, comps, clean, glyphs := lightFigures(g, X0, Y0, w, h, side, thr)
	if len(figs) == 0 {
		if clean {
			return nil, b, true
		}
		return &printedNumber{x0: b.x0, y0: b.y0, x1: b.x1, y1: b.y1, h: b.h(), boxed: true, val: -1}, b, true
	}
	n := &printedNumber{boxed: true, val: -1, glyphs: glyphs}
	n.x0, n.y0, n.x1, n.y1 = w, h, 0, 0
	for _, i := range figs {
		c := comps[i]
		n.x0, n.y0, n.x1, n.y1 = min(n.x0, c.x0), min(n.y0, c.y0), max(n.x1, c.x1), max(n.y1, c.y1)
	}
	n.x0, n.y0, n.x1, n.y1 = n.x0+X0, n.y0+Y0, n.x1+X0, n.y1+Y0
	n.h = n.y1 - n.y0
	if glyphs == nil {
		return n, b, true
	}
	// The second cut, a fifth of the way back toward the face's grey: kept
	// only when it finds as many figures, each where the first found one.
	tf, tc, tclean, tg := lightFigures(g, X0, Y0, w, h, side, thr-0.2*(1-dark))
	if tclean && len(tf) == len(figs) && tg != nil {
		same := true
		for k := range figs {
			a, c := comps[figs[k]], tc[tf[k]]
			if c.x0 > a.x0 || c.y0 > a.y0 || c.x1 < a.x1 || c.y1 < a.y1 {
				same = false
			}
		}
		if same {
			n.thick = tg
		}
	}
	return n, b, true
}

// lightFigures cuts the parts of the face (w×h from X0, Y0 in g) lighter
// than thr: the figures, left to right, every part, and whether nothing but
// figures and specks stands there; the figures' glyphs when they make one
// line of one height of at most three, nil otherwise.
func lightFigures(g *raster, X0, Y0, w, h int, side, thr float64) ([]int, []box, bool, [][glyphSide * glyphSide]uint8) {
	light := newMask(w, h)
	for y := range h {
		for x := range w {
			light.p[y*w+x] = float64(g.at(X0+x, Y0+y)) > thr
		}
	}
	lab, comps := label8(light)
	var figs []int
	clean := true
	for i, c := range comps {
		ch, cw := float64(c.h()), float64(c.w())
		if ch < 0.25*side && cw < 0.25*side {
			continue // a speck of the scan
		}
		border := c.x0 == 0 || c.y0 == 0 || c.x1 == w || c.y1 == h
		if !border && ch >= 0.4*side && ch <= 0.95*side && cw <= 1.3*ch {
			figs = append(figs, i)
			continue
		}
		clean = false
	}
	if len(figs) == 0 {
		return nil, comps, clean, nil
	}
	sort.Slice(figs, func(i, j int) bool { return comps[figs[i]].x0 < comps[figs[j]].x0 })
	y0, y1, hmax := h, 0, 0
	for _, i := range figs {
		c := comps[i]
		y0, y1, hmax = min(y0, c.y0), max(y1, c.y1), max(hmax, c.h())
	}
	// One line of figures of one height: each as high as the tallest within
	// a quarter, and sharing most of its height.
	for _, i := range figs {
		c := comps[i]
		if 4*c.h() < 3*hmax || 4*(min(c.y1, y1)-max(c.y0, y0)) < 3*c.h() {
			clean = false
		}
	}
	if !clean || len(figs) > 3 {
		return figs, comps, false, nil
	}
	var glyphs [][glyphSide * glyphSide]uint8
	for _, i := range figs {
		c := comps[i]
		l := int32(i + 1)
		v := normSquare(c.w(), c.h(), func(x, y int) bool { return lab[(c.y0+y)*w+c.x0+x] == l })
		var q [glyphSide * glyphSide]uint8
		for k, x := range v {
			q[k] = uint8(x)
		}
		glyphs = append(glyphs, q)
	}
	return figs, comps, true, glyphs
}

// readLight reads a number cut out light on a cube's face with the
// document's figures: every figure read (readFigure), none lower than
// figureMinPx, no leading zero; -1 otherwise. The thicker cut is read only
// when the first gives no number, and under the same rules.
func readLight(ts []template, n *printedNumber) int {
	if v := readLightGlyphs(ts, n.glyphs, n.h); v >= 0 || n.thick == nil {
		return v
	}
	return readLightGlyphs(ts, n.thick, n.h)
}

func readLightGlyphs(ts []template, glyphs [][glyphSide * glyphSide]uint8, h int) int {
	if len(glyphs) == 0 || h < figureMinPx {
		return -1
	}
	v := 0
	for k := range glyphs {
		m := glyphFloats(&glyphs[k], 1)
		holes, hy := squareHoles(m)
		for i := range m {
			m[i] /= 255
		}
		d := readFigure(ts, unitVector(m), holes, hy)
		if d < 0 || (k == 0 && d == 0 && len(glyphs) > 1) {
			return -1
		}
		v = v*10 + d
	}
	return v
}

// widestPart cuts b at its columns, then its rows, whose pixels are light
// (above thr) but for a fifth at most, and keeps the widest part.
func widestPart(g *raster, b box, thr float64) box {
	cut := func(n int, darkAt func(i int) float64) (int, int) {
		best0, best1, run0 := 0, 0, -1
		for i := 0; i <= n; i++ {
			gap := i == n || darkAt(i) <= 0.2
			switch {
			case !gap && run0 < 0:
				run0 = i
			case gap && run0 >= 0:
				if i-run0 > best1-best0 {
					best0, best1 = run0, i
				}
				run0 = -1
			}
		}
		return best0, best1
	}
	col := func(x int) float64 {
		d := 0
		for y := b.y0; y < b.y1; y++ {
			if float64(g.at(x, y)) <= thr {
				d++
			}
		}
		return float64(d) / float64(b.h())
	}
	c0, c1 := cut(b.w(), func(i int) float64 { return col(b.x0 + i) })
	b.x0, b.x1 = b.x0+c0, b.x0+c1
	row := func(y int) float64 {
		d := 0
		for x := b.x0; x < b.x1; x++ {
			if float64(g.at(x, y)) <= thr {
				d++
			}
		}
		return float64(d) / float64(max(1, b.w()))
	}
	r0, r1 := cut(b.h(), func(i int) float64 { return row(b.y0 + i) })
	b.y0, b.y1 = b.y0+r0, b.y0+r1
	return b
}

// discLight cuts out the figure a filled checker (centre x, y, radii rx,
// ry) bears light on its fill: one or two figures of one line, of a height
// between half and all of the radius, nothing else light inside the disc
// (the paper round it is set to its fill, so the gap to the next checker is
// no part); nil otherwise. Its value is read later with the document's
// figures. fill is the disc's grey without the figure.
func discLight(g *raster, x, y int, rx, ry float64) (n *printedNumber, fill float64) {
	hx, hy := int(rx), int(ry)
	X0, Y0, w, h := x-hx, y-hy, 2*hx+1, 2*hy+1
	if w < 6 || h < 6 || X0 < 0 || Y0 < 0 || X0+w > g.w || Y0+h > g.h {
		return nil, 0
	}
	in := func(xx, yy int) bool {
		dx, dy := float64(xx-hx)/(0.9*rx), float64(yy-hy)/(0.9*ry)
		return dx*dx+dy*dy <= 1
	}
	var levels []float64
	for yy := range h {
		for xx := range w {
			if in(xx, yy) {
				levels = append(levels, float64(g.at(X0+xx, Y0+yy)))
			}
		}
	}
	sort.Float64s(levels)
	dark := levels[len(levels)/2]
	if dark >= 0.5 {
		return nil, 0
	}
	sub := newRaster(w, h)
	for yy := range h {
		for xx := range w {
			v := float32(dark)
			if in(xx, yy) {
				v = g.at(X0+xx, Y0+yy)
			}
			sub.p[yy*w+xx] = v
		}
	}
	figs, comps, clean, glyphs := lightFigures(sub, 0, 0, w, h, 1.2*min(rx, ry), (dark+1)/2)
	if !clean || glyphs == nil || len(figs) > 2 {
		return nil, 0
	}
	n = &printedNumber{val: -1, glyphs: glyphs}
	n.x0, n.y0, n.x1, n.y1 = w, h, 0, 0
	for _, i := range figs {
		c := comps[i]
		n.x0, n.y0, n.x1, n.y1 = min(n.x0, c.x0), min(n.y0, c.y0), max(n.x1, c.x1), max(n.y1, c.y1)
	}
	// A figure is printed in the middle of the checker: light out toward
	// its sides is paper seen past a disc found off its centre (the gaps
	// either side of the stack read as "11").
	if math.Abs(float64(n.x0-hx))/rx > 0.7 || math.Abs(float64(n.x1-1-hx))/rx > 0.7 {
		return nil, 0
	}
	n.x0, n.y0, n.x1, n.y1 = n.x0+X0, n.y0+Y0, n.x1+X0, n.y1+Y0
	n.h = n.y1 - n.y0
	// The second cut nearer the fill, as a light cube's (lightNumber).
	if tf, tc, tclean, tg := lightFigures(sub, 0, 0, w, h, 1.2*min(rx, ry), (dark+1)/2-0.2*(1-dark)); tclean && len(tf) == len(figs) && tg != nil {
		same := true
		for k := range figs {
			a, c := comps[figs[k]], tc[tf[k]]
			if c.x0 > a.x0 || c.y0 > a.y0 || c.x1 < a.x1 || c.y1 < a.y1 {
				same = false
			}
		}
		if same {
			n.thick = tg
		}
	}
	return n, dark
}

// readStackFigures reads, with the document's figures, the height a dark
// stack's last checker bears light. A figure counts only read and higher
// than the checkers drawn: the stack then holds that many, its last checker
// marked with the figure. Unread, nothing of it stays.
func readStackFigures(rd *boardReading, digits []template) {
	for c := range rd.cols {
		col := &rd.cols[c]
		if col.lightFig == nil {
			continue
		}
		drawn := len(col.discs)
		if col.lightAdds != nil {
			drawn++
		}
		if v := readLight(digits, col.lightFig); v > drawn && v <= 15 {
			if col.lightAdds != nil {
				col.discs = append(col.discs, *col.lightAdds)
			}
			d := &col.discs[len(col.discs)-1]
			d.marked, d.figure, d.mean = true, v, round3(col.lightFill)
		}
		col.lightFig, col.lightAdds = nil, nil
	}
}
