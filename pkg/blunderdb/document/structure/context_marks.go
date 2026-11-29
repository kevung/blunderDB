package structure

import (
	_ "embed"
	"math"
	"sync"
)

// inkMark is a component of ink in the dice's band of the field, die-sized
// or smaller and at least three tenths of a point across either way: what an empty band is told from a band where something is
// drawn that no die was recognised in.
type inkMark struct {
	x0, y0, x1, y1 float64 // in the page's pixels, the straightening neglected
	ink            int     // its pixels of ink
	// round is a checker's outline: a disc of a checker's size with no ink
	// in the corners of its box, which a die, a figure or a stroke has.
	round bool
	// rows are its pixels' extent on each line of the page it crosses: what
	// tells a piece of a point or of a stack (pointInk) from a die.
	rows []markRow
}

// markRow is the extent of a mark's ink on one line of the page, x1
// excluded.
type markRow struct{ y, x0, x1 int }

// contextMarks reads, on a diagram's widened crop (g, the field's frame f
// at (ox, oy) in it, the crop at (px, py) on the page), what the context
// draws besides the dice and cubes: the marks of ink in the dice's band
// (squares' band: the field's halves, three tenths of its height off
// either row), and the places ("top", "bottom") where a money sign "$" is
// drawn beside the field, at most 2.5 points out (moneySign).
func contextMarks(g *raster, oy, ox int, f frame, px, py int) ([]inkMark, []string) {
	ink := hysteresis(g)
	p := f.pointWidth()
	h := float64(f.y1 - f.y0)
	lab, bs, areas := label(ink)
	var marks []inkMark
	var money []string
	for i, b := range bs {
		hh, ww := float64(b.h()), float64(b.w())
		cy := float64(b.y0+b.y1)/2 - float64(oy)
		cx := float64(b.x0+b.x1)/2 - float64(ox)
		inField := (float64(f.a) < cx && cx < float64(f.b)) || (float64(f.c) < cx && cx < float64(f.d))
		beside := (cx < float64(f.a) && cx > float64(f.a)-2.5*p) || (cx > float64(f.d) && cx < float64(f.d)+2.5*p)
		switch {
		case inField && float64(f.y0)+0.3*h <= cy && cy <= float64(f.y1)-0.3*h:
			// Die-sized at most, and no sliver: a point's tip the scan
			// broke off its triangle is narrow.
			if min(hh, ww) < 0.3*p || max(hh, ww) > 1.4*p {
				continue
			}
			marks = append(marks, inkMark{x0: float64(px + b.x0), y0: float64(py + b.y0), x1: float64(px + b.x1), y1: float64(py + b.y1),
				ink: areas[i], round: roundMark(ink, b, p), rows: markRows(lab, ink.w, int32(i+1), b, px, py)})
		case beside && (cy < float64(f.y0)+0.3*h || cy > float64(f.y1)-0.3*h):
			if hh < 0.3*p || hh > 1.3*p || ww < 0.12*p || ww > hh {
				continue
			}
			// A glyph the crop cuts is no glyph: the half of a legend's
			// checker or of a letter can look like a "$". The crop's edge
			// is blank where the straightening turned it: a tenth of a
			// point off it is taken as on it.
			e := max(2, trunc(0.1*p))
			if b.x0 < e || b.y0 < e || b.x1 > ink.w-e || b.y1 > ink.h-e {
				continue
			}
			l := int32(i + 1)
			if !isolated(bs, i) {
				continue
			}
			if moneySign(b, func(x, y int) bool { return lab[(b.y0+y)*ink.w+b.x0+x] == l }) {
				place := "top"
				if cy > float64(f.y1)-0.3*h {
					place = "bottom"
				}
				money = append(money, place)
			}
		}
	}
	return marks, money
}

// markRows is the extent of component l (its box b) on each line it
// crosses, in the page's pixels.
func markRows(lab []int32, w int, l int32, b box, px, py int) []markRow {
	var out []markRow
	for y := b.y0; y < b.y1; y++ {
		r := markRow{y: py + y, x0: math.MaxInt, x1: math.MinInt}
		for x := b.x0; x < b.x1; x++ {
			if lab[y*w+x] == l {
				r.x0, r.x1 = min(r.x0, px+x), max(r.x1, px+x+1)
			}
		}
		if r.x1 > r.x0 {
			out = append(out, r)
		}
	}
	return out
}

// isolated tells whether the i-th component stands alone on its line, as
// a sign does and a letter of a word does not: no other component at least
// four tenths as tall overlaps half its height within six tenths of its
// height across, a frame drawn about it apart.
func isolated(bs []box, i int) bool {
	b := bs[i]
	hh := float64(b.h())
	for j, o := range bs {
		if j == i || (o.x0 <= b.x0 && o.x1 >= b.x1 && o.y0 <= b.y0 && o.y1 >= b.y1) {
			continue
		}
		if float64(o.h()) < 0.4*hh || float64(min(o.y1, b.y1)-max(o.y0, b.y0)) < 0.5*hh {
			continue
		}
		if gap := float64(max(o.x0-b.x1, b.x0-o.x1)); gap < 0.6*hh {
			return false
		}
	}
	return true
}

// roundMark tells whether a component is a checker: a disc of a checker's
// size (0.6 to 1.4 point, its proportions within a third) with no ink in
// the corners of its box, as squares judges a die by them.
func roundMark(ink *mask, b box, p float64) bool {
	hh, ww := float64(b.h()), float64(b.w())
	if hh < 0.6*p || hh > 1.4*p || ww/hh < 0.75 || ww/hh > 1.33 {
		return false
	}
	k := max(1, trunc(0.12*min(hh, ww)))
	for _, c := range [4][2]int{{b.x0, b.y0}, {b.x1 - k, b.y0}, {b.x0, b.y1 - k}, {b.x1 - k, b.y1 - k}} {
		for y := c[1]; y < c[1]+k; y++ {
			for x := c[0]; x < c[0]+k; x++ {
				if ink.at(x, y) {
					return false
				}
			}
		}
	}
	return true
}

// dollarFont holds the money sign "$" of wordFonts' typefaces, in
// digitFont's format. TestGenerateWords writes it; it is never learned from
// a document.
//
//go:embed dollar.bin
var dollarFont []byte

const (
	moneyScore  = 0.70 // the least correlation for a money sign
	moneyMargin = 0.06 // its least lead over every figure
	moneyFill   = 0.70 // the most of its box it inks: a heavy "$" six tenths, half a disc 0.79
)

var dollarTemplates = sync.OnceValue(func() [][]float64 {
	var out [][]float64
	for _, t := range templatesOf(dollarFont) {
		out = append(out, centred(t.v))
	}
	return out
})

// moneyFigures are the figures a money sign must lead: the document-free
// typefaces', centred as captionFigures centres them.
var moneyFigures = sync.OnceValue(func() []template { return captionFigures(fontTemplates()) })

// moneySign tells whether a glyph (its box b, in its box's coordinates)
// is the money sign: its best correlation with the "$" of the free
// typefaces reaches moneyScore and leads every figure, of the same
// typefaces, by moneyMargin — an "8" or a "5" of a cube is no "$" — and
// it leaves most of its box blank, as a stroke does and a blot (a piece of
// a filled disc) does not.
func moneySign(b box, ink func(x, y int) bool) bool {
	n := 0
	for y := range b.h() {
		for x := range b.w() {
			if ink(x, y) {
				n++
			}
		}
	}
	if float64(n) > moneyFill*float64(b.w()*b.h()) {
		return false
	}
	m := normSquare(b.w(), b.h(), ink)
	u := centred(unitVector(m))
	best := math.Inf(-1)
	for _, t := range dollarTemplates() {
		best = max(best, dot(t, u))
	}
	if best < moneyScore {
		return false
	}
	for _, s := range figureScores(moneyFigures(), u) {
		if s > best-moneyMargin {
			return false
		}
	}
	return true
}

// diceZoneOf is where a document draws its dice, in the field's frame
// (across from its left edge, along from its top, each over the field's
// extent): the box of every pair of dice found, mirrored about the bar so
// that either player's dice fall in it, widened by a quarter point. A
// document draws its dice when they are found beside at least three of its
// diagrams; nil otherwise.
func diceZoneOf(rds []*boardReading) *[4]float64 {
	z := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	n := 0
	for _, rd := range rds {
		if len(rd.dice) != 2 {
			continue
		}
		n++
		for _, d := range rd.dice {
			x0, y0 := rd.fieldFraction(d.x0, d.y0)
			x1, y1 := rd.fieldFraction(d.x1, d.y1)
			z[0], z[1] = min(z[0], x0, 1-x1), min(z[1], y0)
			z[2], z[3] = max(z[2], x1, 1-x0), max(z[3], y1)
		}
	}
	if n < 3 {
		return nil
	}
	return &z
}

// fieldFraction places a point of the page in the diagram's field: 0 to 1
// across and along it.
func (rd *boardReading) fieldFraction(x, y float64) (float64, float64) {
	f := rd.field
	return (x - f[0]) / max(1, f[3]-f[0]), (y - f[4]) / max(1, f[5]-f[4])
}

// emptyDiceZone names the doubt of a diagram where no die is found and
// something is drawn where its document draws its dice (diceZoneOf): a mark
// of ink in that zone that is no checker, no cube and not inside a checker
// (a figure on it). The dice may be drawn and missed, or printed in figures
// the reader does not read: "no dice" is then a guess, never said in
// silence.
func emptyDiceZone(rd *boardReading, env contextEnv, add func(string, string, string, ...any)) {
	z := env.diceZone
	if z == nil {
		return
	}
	p := rd.fieldPoint()
	pad := 0.25 * p / max(1, rd.field[3]-rd.field[0])
	padY := 0.25 * p / max(1, rd.field[5]-rd.field[4])
	inside := func(a, b inkMark) bool { return a.x0 >= b.x0 && a.x1 <= b.x1 && a.y0 >= b.y0 && a.y1 <= b.y1 }
	for _, m := range rd.marks {
		if m.round || float64(m.ink) < 0.04*p*p || rd.pointInk(m) {
			continue
		}
		fx, fy := rd.fieldFraction((m.x0+m.x1)/2, (m.y0+m.y1)/2)
		if fx < z[0]-pad || fx > z[2]+pad || fy < z[1]-padY || fy > z[3]+padY {
			continue
		}
		held := false
		for _, o := range rd.marks {
			if o.round && inside(m, o) {
				held = true
				break
			}
		}
		for _, s := range rd.cubes {
			if s.x0 < m.x1 && m.x0 < s.x1 && s.y0 < m.y1 && m.y0 < s.y1 {
				held = true
			}
		}
		if !held {
			add("dice", "dice zone", "something is drawn where the document draws its dice and no die is recognised: the position says no dice")
			return
		}
	}
}

// pointInk tells whether a mark is a piece of a point or of a stack that
// the scan broke off: every line of its ink lies within one column, either
// inside that point's triangle (as wide as the point at the field's edge,
// narrowing to nothing at mid-field) or within the checkers the column was
// read to hold. A point's tip cut off by a checker, the grey of a shaded
// point split by the threshold, a pale checker's broken outline, the
// figure printed in a stack's last checker are such pieces; a die, drawn
// across the field's middle, is none.
func (rd *boardReading) pointInk(m inkMark) bool {
	if len(m.rows) == 0 {
		return false
	}
	f := rd.field
	p := rd.fieldPoint()
	mid := (f[5] - f[4]) / 2
	tol := max(1, 0.06*p)
	for _, col := range rd.cols {
		base := f[0]
		if col.j >= 6 {
			base = f[2]
		}
		cx := base + (float64(col.j%6)+0.5)*p
		held := (float64(len(col.discs)) + 0.3) * p
		ok := true
		for _, r := range m.rows {
			d := f[5] - float64(r.y)
			if col.top {
				d = float64(r.y) - f[4]
			}
			off := max(math.Abs(float64(r.x0)-cx), math.Abs(float64(r.x1)-cx))
			inPoint := d >= -tol && d <= mid && off <= 0.5*p*(1-d/mid)+tol
			inStack := d >= -tol && d <= held && off <= 0.55*p+tol
			if !inPoint && !inStack {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// readMoney reads money play from the money signs drawn beside the field
// (contextMarks): a "$" on both sides, where a match diagram prints each
// player's score, is two marks that agree, and the score is money play.
// One sign alone is one source and reads nothing: the document's defaults
// stand. A sign beside a match score read contradicts it: a named doubt,
// and the score is dropped. The score so read is one field: the context is
// read only when its cube, dice and player on roll are too (readContext).
func readMoney(rd *boardReading, c *Context, add func(string, string, string, ...any)) {
	var top, bottom bool
	for _, p := range rd.money {
		top, bottom = top || p == "top", bottom || p == "bottom"
	}
	switch {
	case !top && !bottom:
	case c.Score != nil && c.Score.Length > 0:
		add("score", "money sign", "a money sign is drawn beside the diagram and a match score is printed: not read")
		c.Score = nil
	case top && bottom && c.Score == nil:
		c.Score = &Score{}
	}
}
