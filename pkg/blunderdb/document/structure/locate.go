package structure

import (
	"math"
	"slices"
	"sort"
)

func sortFloats(s []float64) { sort.Float64s(s) }

// frame is the playing field of a straightened diagram: the inner left and
// right edges of each half (a..b, c..d) and the field's top and bottom
// (y0..y1), in the pixels of its zone.
type frame struct{ a, b, c, d, y0, y1 int }

// pointWidth is the width of one point: twelve points over the two halves.
func (f frame) pointWidth() float64 { return float64((f.b-f.a)+(f.d-f.c)) / 12 }

func (f frame) shift(dx, dy int) frame {
	return frame{f.a + dx, f.b + dx, f.c + dx, f.d + dx, f.y0 + dy, f.y1 + dy}
}

// fieldRows bounds the field: the innermost horizontal stroke spanning three
// quarters of the zone in its top sixth, and in its bottom sixth. A stroke cut
// by the scan falls back on the first band inked at 60 %, an erased frame on
// the first row of ink.
func fieldRows(ink *mask) (int, int) {
	y0, y1, _ := fieldRowsStroked(ink)
	return y0, y1
}

// fieldRowsStroked is fieldRows, telling whether both bounds are strokes.
func fieldRowsStroked(ink *mask) (int, int, bool) {
	H, W := ink.h, ink.w
	v := ink.thicken(true)
	run := longestRuns(v, false)
	top, bot := -1, -1
	for y, r := range run {
		if float64(r) >= 0.75*float64(W) {
			if float64(y) < float64(H)/6 {
				top = y
			}
			if float64(y) > 5*float64(H)/6 && bot < 0 {
				bot = y
			}
		}
	}
	frac := make([]float64, H)
	first, last := -1, -1
	for y := 0; y < H; y++ {
		n := 0
		any := false
		for x := 0; x < W; x++ {
			if v.p[y*W+x] {
				n++
			}
			if ink.p[y*W+x] {
				any = true
			}
		}
		frac[y] = float64(n) / float64(W)
		if any {
			if first < 0 {
				first = y
			}
			last = y
		}
	}
	firstBand := func(from, to, step int) []int {
		var band []int
		for y := from; y != to; y += step {
			if frac[y] >= 0.6 {
				band = append(band, y)
			} else if len(band) > 0 {
				break
			}
		}
		return band
	}
	var y0, y1 int
	if top >= 0 {
		y0 = top
	} else if b := firstBand(0, trunc(float64(H)/6), 1); len(b) > 0 {
		y0 = b[len(b)-1] + 1
	} else {
		y0 = first
	}
	if bot >= 0 {
		y1 = bot + 1
	} else if b := firstBand(H-1, trunc(5*float64(H)/6), -1); len(b) > 0 {
		y1 = b[len(b)-1]
	} else {
		y1 = last + 1
	}
	return y0, y1, top >= 0 && bot >= 0
}

type line struct{ lo, hi int }

// verticalLines are the vertical strokes of the field: a run of ink over
// 85 % of its height. When the frame is erased the zone's edges stand for it.
func verticalLines(ink *mask, y0, y1 int) []line {
	f := ink.sub(0, y0, ink.w, y1).thicken(false)
	run := longestRuns(f, true)
	var cand []int
	for x, r := range run {
		if float64(r) >= 0.85*float64(y1-y0) {
			cand = append(cand, x)
		}
	}
	var out []line
	for i := 0; i < len(cand); {
		j := i
		for j+1 < len(cand) && cand[j+1]-cand[j] <= 2 {
			j++
		}
		out = append(out, line{cand[i] + 1, cand[j] - 1})
		i = j + 1
	}
	W := ink.w
	if len(out) == 0 || float64(out[0].lo) > 0.02*float64(W) {
		out = append([]line{{-1, -1}}, out...)
	}
	if float64(out[len(out)-1].hi) < 0.98*float64(W) {
		out = append(out, line{W, W})
	}
	return out
}

// findFrame finds two halves of equal width (3 %) separated by a bar narrower
// than a third of a half, with no full stroke inside either half; the widest
// such pair wins.
func findFrame(ink *mask) (frame, bool) {
	H, W := ink.h, ink.w
	y0, y1 := fieldRows(ink)
	if float64(y1-y0) < 0.5*float64(H) {
		return frame{}, false
	}
	lines := verticalLines(ink, y0, y1)
	n := len(lines)
	best, found := frame{}, false
	bestW := 0
	inside := func(lo, hi int) bool {
		for _, l := range lines {
			if lo+2 < l.lo && l.hi < hi-2 {
				return true
			}
		}
		return false
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			for k := j; k < n; k++ {
				for m := k + 1; m < n; m++ {
					a, b, c, d := lines[i].hi+1, lines[j].lo, lines[k].hi+1, lines[m].lo
					w1, w2, bar := b-a, d-c, c-b
					if float64(w1) < 0.25*float64(W) || math.Abs(float64(w1-w2)) > 0.03*float64(w1) || bar < 0 || float64(bar) >= 0.35*float64(w1) {
						continue
					}
					if inside(a, b) || inside(c, d) {
						continue
					}
					if !found || w1 > bestW {
						best, bestW, found = frame{a, b, c, d, y0, y1}, w1, true
					}
				}
			}
		}
	}
	return best, found
}

// byPointsNeed is the share of the 24 columns that must look like points for
// frameByPoints to be believed.
const byPointsNeed = 0.5

// frameByPoints frames a field whose bar is not drawn as two full strokes (a
// faint line, one hidden behind the checkers stacked beside it, a single
// stroke): within a field bounded above and below by strokes, between two
// vertical strokes at least 60 % of the zone apart and
// 80 % of the field's height (a half board is about half as wide as tall), the
// two halves are taken equal and the bar's width is the one whose 24 columns
// look most like points, the middle of the best widths. It returns that frame
// and its evidence.
func frameByPoints(ink *mask, gray *raster) (frame, float64) {
	H, W := ink.h, ink.w
	y0, y1, stroked := fieldRowsStroked(ink)
	if !stroked || float64(y1-y0) < 0.5*float64(H) {
		return frame{}, 0
	}
	lines := verticalLines(ink, y0, y1)
	best, bestE := frame{}, 0.0
	for i := range lines {
		for m := i + 1; m < len(lines); m++ {
			a, d := lines[i].hi+1, lines[m].lo
			span := d - a
			if float64(span) < 0.6*float64(W) || float64(span) < 0.8*float64(y1-y0) {
				continue
			}
			var top []frame
			topE := 0.0
			for bw := 0; float64(bw) <= 0.3*float64(span); bw++ {
				w := (span - bw) / 2
				f := frame{a, a + w, d - w, d, y0, y1}
				e := triangleEvidence(ink, f, gray)
				if e > topE {
					top, topE = top[:0], e
				}
				if e == topE {
					top = append(top, f)
				}
			}
			if topE > bestE {
				best, bestE = top[len(top)/2], topE
			}
		}
	}
	return best, bestE
}

// pointEvidence counts, per row, the columns whose band at lo..hi of the
// field's height from the base looks like a point: inked at its centre, empty
// at its edges; a point drawn too pale for the ink threshold is looked for in
// the grey.
func pointEvidence(ink *mask, f frame, gray *raster, lo, hi float64) [2]int {
	p := f.pointWidth()
	var per [2]int
	h := float64(f.y1 - f.y0)
	for r, top := range []bool{true, false} {
		for j := 0; j < 12; j++ {
			x0 := float64(f.a) + float64(j%6)*p
			if j >= 6 {
				x0 = float64(f.c) + float64(j%6)*p
			}
			var ya, yb int
			if top {
				ya, yb = trunc(float64(f.y0)+lo*h), trunc(float64(f.y0)+hi*h)
			} else {
				ya, yb = trunc(float64(f.y1)-hi*h), trunc(float64(f.y1)-lo*h)
			}
			xa, xb := trunc(x0+0.08*p), trunc(x0+0.92*p)
			ya, yb = max(ya, 0), min(yb, ink.h)
			xa, xb = max(xa, 0), min(xb, ink.w)
			if ya >= yb || xa >= xb {
				continue
			}
			m := xb - xa
			prof := make([]float64, m)
			gp := make([]float64, m)
			for x := xa; x < xb; x++ {
				s, g := 0, 0.0
				for y := ya; y < yb; y++ {
					if ink.at(x, y) {
						s++
					}
					if gray != nil {
						g += float64(gray.at(x, y))
					}
				}
				prof[x-xa] = float64(s) / float64(yb-ya)
				gp[x-xa] = 1 - g/float64(yb-ya)
			}
			if edgeMean(prof) < 0.15 && slices.Max(prof) > 0.3 {
				per[r]++
			} else if gray != nil && edgeMean(gp) < 0.05 && slices.Max(gp) > 0.15 {
				per[r]++
			}
		}
	}
	return per
}

// edgeMean is the mean of the outer fifths of a profile (the whole profile
// when it is too short to have fifths).
func edgeMean(v []float64) float64 {
	k := len(v) / 5
	var e []float64
	if k == 0 {
		e = v
	} else {
		e = append(append([]float64(nil), v[:k]...), v[len(v)-k:]...)
	}
	s := 0.0
	for _, x := range e {
		s += x
	}
	return s / float64(len(e))
}

var pointBands = [2][2]float64{{0.28, 0.36}, {0.16, 0.24}}

// triangleEvidence is the share of the 24 columns that look like points,
// best of a band near the middle of a point and one near its base.
func triangleEvidence(ink *mask, f frame, gray *raster) float64 {
	best := 0.0
	for _, b := range pointBands {
		e := pointEvidence(ink, f, gray, b[0], b[1])
		best = max(best, float64(e[0]+e[1])/24)
	}
	return best
}

// rowEvidence is the number of points attested in each row (top, bottom): a
// row with none is a half board, one row printed alone.
func rowEvidence(ink *mask, f frame, gray *raster) [2]int {
	a := pointEvidence(ink, f, gray, pointBands[0][0], pointBands[0][1])
	b := pointEvidence(ink, f, gray, pointBands[1][0], pointBands[1][1])
	return [2]int{max(a[0], b[0]), max(a[1], b[1])}
}

// skew is the angle, in degrees, that makes the horizontal projection of the
// component's ink the most peaked (sum of squares of the sheared histogram),
// searched over ±3 degrees by quarters then by twentieths.
func skew(m *mask) float64 {
	var xs, ys []float64
	for y := 0; y < m.h; y++ {
		for x := 0; x < m.w; x++ {
			if m.p[y*m.w+x] {
				xs = append(xs, float64(x))
				ys = append(ys, float64(y))
			}
		}
	}
	if len(xs) < 50 {
		return 0
	}
	mean := 0.0
	for _, x := range xs {
		mean += x
	}
	mean /= float64(len(xs))
	for i := range xs {
		xs[i] -= mean
	}
	yp := make([]int, len(xs))
	score := func(a float64) float64 {
		t := math.Tan(a * math.Pi / 180)
		lo, hi := math.MaxInt, math.MinInt
		for i := range xs {
			yp[i] = roundHalfEven(ys[i] - xs[i]*t)
			lo, hi = min(lo, yp[i]), max(hi, yp[i])
		}
		hist := make([]int, hi-lo+1)
		for _, y := range yp {
			hist[y-lo]++
		}
		s := 0.0
		for _, c := range hist {
			s += float64(c) * float64(c)
		}
		return s
	}
	search := func(start, stop, step float64) float64 {
		best, bs := 0.0, -1.0
		n := int(math.Ceil((stop - start) / step))
		for i := 0; i < n; i++ {
			a := start + float64(i)*step
			if s := score(a); s > bs {
				best, bs = a, s
			}
		}
		return best
	}
	best := search(-3, 3.01, 0.25)
	return search(best-0.25, best+0.26, 0.05)
}

// zone is one candidate diagram of a page.
type zone struct {
	bbox   box // in the page's pixels, before straightening
	angle  float64
	reject string
	points float64
	frame  frame
	// inferred: the frame was not drawn plainly (found by its points
	// alone, or halves paired across what the bar carries).
	inferred bool
	crop     *raster // straightened, tightly cropped, neighbours whitened
	ink      *mask
	digits   [2][12]int
	cubes    []square // the cubes drawn
	dice     []square // the dice drawn
	trays    [2]int   // checkers in the trays of the top and bottom rows, 0 when none is read
	// field is the field's frame (a, b, c, d, y0, y1) in the page's pixels,
	// the straightening neglected: where a cube's figure or a word lies.
	field [6]float64

	// marks are the marks of ink in the dice's band, money where a money
	// sign is drawn beside the field (contextMarks).
	marks []inkMark
	money []string
}

// locate finds the diagrams of a normalised page: large components of ink,
// straightened, framed and proven to carry points.
// A template a person showed (Hints.Field) frames a component of its size
// whose frame or points the reader does not prove.
func locate(g *raster, dpi float64, tpl *fieldTemplate) []zone {
	ink := hysteresis(g)
	H, W := g.h, g.w
	d := ink.dilate(1)
	lab, boxes, _ := label(d)
	minSide := trunc(0.8 * dpi)
	type comp struct {
		ids     []int32
		b       box
		relaxed bool
	}
	var comps []comp
	for i, b := range boxes {
		if b.h() >= minSide && b.w() >= minSide {
			comps = append(comps, comp{[]int32{int32(i + 1)}, b, false})
		}
	}
	// Two halves drawn each in its own frame, side by side (same height and
	// width, a bar's width apart at most), are one candidate.
	// Halves are taller than wide; one carrying the bar's contents less so.
	var tall []comp
	for _, c := range comps {
		if float64(c.b.w())/float64(c.b.h()) < 0.75 {
			tall = append(tall, c)
		}
	}
	used := map[int32]bool{}
	var pairs []comp
	pair := func(widths, overlap, narrow float64) {
		for _, u := range tall {
			for _, v := range tall {
				if v.b.x0 <= u.b.x0 || used[u.ids[0]] || used[v.ids[0]] ||
					(float64(u.b.w()) >= narrow*float64(u.b.h()) || float64(v.b.w()) >= narrow*float64(v.b.h())) {
					continue
				}
				hu, hv, wu, wv := float64(u.b.h()), float64(v.b.h()), float64(u.b.w()), float64(v.b.w())
				gap := float64(v.b.x0 - u.b.x1)
				if math.Abs(hu-hv) <= 0.05*hu && math.Abs(float64(u.b.y0-v.b.y0)) <= 0.05*hu && math.Abs(wu-wv) <= widths*max(wu, wv) && gap >= -overlap*wu && gap <= 0.45*wu {
					pairs = append(pairs, comp{[]int32{u.ids[0], v.ids[0]}, box{u.b.x0, min(u.b.y0, v.b.y0), v.b.x1, max(u.b.y1, v.b.y1)}, widths > 0.08})
					used[u.ids[0]], used[v.ids[0]] = true, true
				}
			}
		}
	}
	pair(0.08, 0, 0.6)
	// What stands on the bar (a checker, the cube, pips) can join one half,
	// widening it, a mark drawn across the bar both: halves of the same
	// height and top still pair, the frame found in their union judging
	// them. A template's halves are left to it.
	if tpl == nil {
		pair(0.25, 0.05, 0.75)
	}
	var cands []comp
	for _, c := range comps {
		if !used[c.ids[0]] {
			cands = append(cands, c)
		}
	}
	cands = append(cands, pairs...)
	var found []zone
	for _, c := range cands {
		b := c.b
		z := zone{bbox: b, inferred: c.relaxed}
		if r := float64(b.w()) / float64(b.h()); (r < 0.6 || r > 2.6) && (tpl == nil || !tpl.fits(b, dpi)) {
			z.reject = "shape"
			found = append(found, z)
			continue
		}
		cm := newMask(b.w(), b.h())
		for y := b.y0; y < b.y1; y++ {
			for x := b.x0; x < b.x1; x++ {
				if l := lab[y*W+x]; l == c.ids[0] || (len(c.ids) == 2 && l == c.ids[1]) {
					cm.p[(y-b.y0)*cm.w+x-b.x0] = true
				}
			}
		}
		ang := skew(cm)
		z.angle = ang
		mg := trunc(0.1*float64(max(b.h(), b.w()))) + 4
		X0, Y0, X1, Y1 := max(0, b.x0-mg), max(0, b.y0-mg), min(W, b.x1+mg), min(H, b.y1+mg)
		crop := g.crop(X0, Y0, X1, Y1)
		raw := rotate(crop, ang)
		lm := newMask(crop.w, crop.h)
		for y := 0; y < cm.h; y++ {
			for x := 0; x < cm.w; x++ {
				if cm.p[y*cm.w+x] {
					lm.p[(y+b.y0-Y0)*lm.w+x+b.x0-X0] = true
				}
			}
		}
		lm = lm.dilate(2)
		for i, keep := range lm.p {
			if !keep {
				crop.p[i] = 1
			}
		}
		rc := rotate(crop, ang)
		ri := hysteresis(rc)
		r0, r1, c0, c1 := -1, -1, -1, -1
		for y := 0; y < ri.h; y++ {
			for x := 0; x < ri.w; x++ {
				if ri.p[y*ri.w+x] {
					if r0 < 0 {
						r0 = y
					}
					r1 = y
					if c0 < 0 || x < c0 {
						c0 = x
					}
					c1 = max(c1, x)
				}
			}
		}
		if r0 < 0 {
			continue
		}
		rc = rc.crop(c0, r0, c1+1, r1+1)
		ri = ri.sub(c0, r0, c1+1, r1+1)
		fb, ok := findFrame(ri)
		if !ok {
			// Without two full strokes at the bar, the points alone must
			// prove the frame, more clearly than a frame whose strokes do.
			if f, e := frameByPoints(ri, rc); e >= byPointsNeed {
				fb, ok, z.inferred = f, true, true
			}
		}
		need := 0.4
		if len(c.ids) == 2 {
			need = 0.3
		}
		shown := false
		if tpl != nil && tpl.fits(b, dpi) && (!ok || triangleEvidence(ri, fb, rc) < need) {
			fb, ok, shown = tpl.frameIn(ri.w, ri.h), true, true
		}
		if !ok {
			z.reject = "frame"
		} else {
			z.points = triangleEvidence(ri, fb, rc)
			z.frame = fb
			if z.points < need && !shown {
				z.reject = "points"
			} else {
				rawInk := hysteresis(raw)
				z.digits = labelDigits(rawInk, r0, c0, fb)
				// The cube may stand farther out than the board's margin:
				// squares are sought in a crop widened alike on each side,
				// so it turns about the same centre as raw.
				ex := min(trunc(0.25*float64(b.w())), X0, W-X1)
				ey := min(trunc(0.25*float64(b.w())), Y0, H-Y1)
				wide := rotate(g.crop(X0-ex, Y0-ey, X1+ex, Y1+ey), ang)
				z.cubes, z.dice = squares(wide, hysteresis(wide), r0+ey, c0+ex, fb, X0-ex, Y0-ey)
				z.trays = trays(rawInk, r0, c0, fb, z.cubes, X0, Y0)
				z.marks, z.money = contextMarks(wide, r0+ey, c0+ex, fb, X0-ex, Y0-ey)
				z.field = [6]float64{float64(X0 + c0 + fb.a), float64(X0 + c0 + fb.b), float64(X0 + c0 + fb.c),
					float64(X0 + c0 + fb.d), float64(Y0 + r0 + fb.y0), float64(Y0 + r0 + fb.y1)}
			}
		}
		z.crop, z.ink = rc, ri
		found = append(found, z)
	}
	return found
}

// labelDigits counts the glyphs printed above and below each column, in a
// band 0.1 to 1 point outside the field: numbers 1-9 have one glyph, 10-24
// two, so the row and side of the one-glyph numbers give the corner of point
// 1 without reading a digit.
func labelDigits(ink *mask, oy, ox int, f frame) [2][12]int {
	p := f.pointWidth()
	var out [2][12]int
	for r, top := range []bool{true, false} {
		var ya, yb int
		if top {
			ya, yb = trunc(float64(oy+f.y0)-1.0*p), trunc(float64(oy+f.y0)-0.1*p)
		} else {
			ya, yb = trunc(float64(oy+f.y1)+0.1*p), trunc(float64(oy+f.y1)+1.0*p)
		}
		ya, yb = max(ya, 0), min(yb, ink.h)
		for j := 0; j < 12; j++ {
			base := f.a
			if j >= 6 {
				base = f.c
			}
			xa := trunc(float64(ox+base) + float64(j%6)*p)
			xb := trunc(float64(xa) + p)
			if ya >= yb || max(xa, 0) >= min(max(xb, 0), ink.w) {
				continue
			}
			band := ink.sub(max(xa, 0), ya, max(xb, 0), yb)
			_, bs, _ := label(band)
			for _, b := range bs {
				if float64(b.h()) >= 0.15*p {
					out[r][j]++
				}
			}
		}
	}
	return out
}

// square is a square drawn about the board: a cube, with its height, or a
// die, with its colour and the pips counted on it.
type square struct {
	place string // a cube's: "top", "middle", "bottom"
	blank bool   // a cube's face bare of any mark: no value printed
	// aspect is its width over its height, judged against the stretch the
	// document's checkers measure (keepSquares)
	aspect float64
	dark   bool // a die filled with ink
	pips   int  // a die's pips, 0 when they are not counted clearly
	// face is the pips counted laid out as a die's face (dieFace): the
	// count is then a reading of its own, not only a number of spots
	face bool
	// light is the number a cube prints light on its filled face, its
	// figures cut out but not yet read (val -1); nil for any other square
	light *printedNumber
	// the square in the page's pixels, the straightening neglected
	x0, y0, x1, y1 float64
	// shape is a cube's face inside its frame (shapeOf): what a person's
	// reading of one cube replays on (document.ProposeReplay)
	shape string
	// outline is a cube's sides drawn, the least share of the four
	// (sidesDrawn)
	outline float64
	// letter is the square's ink read as a capital X or O (readLetter): a
	// checker drawn as a letter, whose box has ink in its corners
	letter bool
}

// faceShape is the shape of a cube's face, its frame left out.
func faceShape(g *raster, b box) string {
	k := max(1, trunc(0.15*float64(min(b.w(), b.h()))))
	return shapeOf(g, b.x0+k, b.y0+k, b.x1-k, b.y1-k)
}

// squares finds the squares drawn about the board by their shape alone (ink
// in the four corners of their box, which a round checker has not; a side of
// 0.45 to 1.4 point): in the field near mid-height, a die, whose pips are
// counted; on the bar or beside the field, at most 2.5 points out, a cube,
// with its height and whether its face is bare. A square of a scan
// stretched by up to a third either way is kept, with its aspect, for the
// stretch the checkers measure to judge (keepSquares). The cube's value is
// read with the document's figures (cubeFigures).
func squares(g *raster, ink *mask, oy, ox int, f frame, px, py int) ([]square, []square) {
	p := f.pointWidth()
	h := float64(f.y1 - f.y0)
	lab, bs, _ := label(ink)
	var cubes, dice []square
	// consider classes one box of ink, l its component's label: whole
	// components first, then the solid squares cut out of components that
	// merged with a triangle's tip (dieBodies), taken for dice only: a cube is
	// found whole beside the field or on the bar.
	consider := func(b box, l int32, body bool) {
		hh, ww := float64(b.h()), float64(b.w())
		if hh < 0.45*p || hh > 1.4*p || ww/hh < 0.75/1.33 || ww/hh > 1.33*1.33 {
			return
		}
		k := max(1, trunc(0.12*min(hh, ww)))
		corner := func(x0, y0 int) bool {
			for y := y0; y < y0+k; y++ {
				for x := x0; x < x0+k; x++ {
					if ink.at(x, y) {
						return true
					}
				}
			}
			return false
		}
		if !corner(b.x0, b.y0) || !corner(b.x1-k, b.y0) || !corner(b.x0, b.y1-k) || !corner(b.x1-k, b.y1-k) {
			return
		}
		cy := float64(b.y0+b.y1)/2 - float64(oy)
		cx := float64(b.x0+b.x1)/2 - float64(ox)
		if cy < float64(f.y0)-0.5*p || cy > float64(f.y1)+0.5*p {
			return
		}
		sq := square{aspect: ww / hh, x0: float64(px + b.x0), y0: float64(py + b.y0), x1: float64(px + b.x1), y1: float64(py + b.y1)}
		inBar := float64(f.b) <= cx && cx <= float64(f.c)
		inField := (float64(f.a) < cx && cx < float64(f.b)) || (float64(f.c) < cx && cx < float64(f.d))
		switch {
		case inField && float64(f.y0)+0.3*h <= cy && cy <= float64(f.y1)-0.3*h:
			for _, d := range dice {
				if d.x0 < sq.x1 && sq.x0 < d.x1 && d.y0 < sq.y1 && sq.y0 < d.y1 {
					return
				}
			}
			sq.dark, sq.pips, sq.face = diePips(g, ink, lab, l, b)
			// A body cut out of a larger component is a die only when
			// pips are counted on it, or a pip runs into its edge: the
			// opening also leaves pieces of checkers and letters that
			// look square.
			if body && sq.pips == 0 {
				return
			}
			sq.pips = max(sq.pips, 0)
			dice = append(dice, sq)
		case !body && (inBar || (cx < float64(f.a) && cx > float64(f.a)-2.5*p) || (cx > float64(f.d) && cx < float64(f.d)+2.5*p)):
			sq.blank = bareFace(g, b)
			sq.shape = faceShape(g, b)
			sq.outline = sidesDrawn(g, b)
			_, _, sq.letter = readLetter(b.w(), b.h(), func(x, y int) bool { return lab[(b.y0+y)*ink.w+b.x0+x] == l })
			switch {
			case cy < float64(f.y0)+0.3*h:
				sq.place = "top"
			case cy > float64(f.y1)-0.3*h:
				sq.place = "bottom"
			default:
				sq.place = "middle"
			}
			cubes = append(cubes, sq)
		}
	}
	for i, b := range bs {
		consider(b, int32(i+1), false)
	}
	// A cube printed light on dark — its value in paper on a filled square —
	// is a solid body of ink, which a stroke close by (the board's frame)
	// can merge into a larger component: it is sought as the dice's bodies
	// are, beside the field and on the bar, and taken only where figures
	// stand out in paper on it.
	bodies, freed := cubeBodies(ink, oy, ox, f)
	for i, b := range bodies {
		light, b, dark := lightNumber(g, ink, b, p)
		if !dark || light == nil {
			continue
		}
		// A body found only once the rules were wiped is taken when figures
		// stand cleanly on it: a tray's stacked bars, freed of its walls,
		// are a solid square too.
		if freed[i] && light.glyphs == nil {
			continue
		}
		light.x0, light.y0, light.x1, light.y1 = light.x0+px, light.y0+py, light.x1+px, light.y1+py
		sq := square{aspect: float64(b.w()) / float64(b.h()), x0: float64(px + b.x0), y0: float64(py + b.y0), x1: float64(px + b.x1), y1: float64(py + b.y1), light: light, shape: faceShape(g, b), outline: sidesDrawn(g, b)}
		merged := false
		for i, c := range cubes {
			if c.x0 < sq.x1 && sq.x0 < c.x1 && c.y0 < sq.y1 && sq.y0 < c.y1 {
				cubes[i].light, merged = light, true
			}
		}
		if merged {
			continue
		}
		cy := float64(b.y0+b.y1)/2 - float64(oy)
		switch {
		case cy < float64(f.y0)+0.3*h:
			sq.place = "top"
		case cy > float64(f.y1)-0.3*h:
			sq.place = "bottom"
		default:
			sq.place = "middle"
		}
		cubes = append(cubes, sq)
	}
	for _, b := range dieBodies(ink, oy, ox, f) {
		l := int32(0)
		for y := b.y0; y < b.y1 && l == 0; y++ {
			for x := b.x0; x < b.x1 && l == 0; x++ {
				if ink.at(x, y) {
					l = lab[y*ink.w+x]
				}
			}
		}
		consider(b, l, true)
	}
	return cubes, dice
}

// dieBodies finds the solid squares in the dice's band of the field (its
// middle, a quarter of its height off either row) that a component of ink
// hides when a die touches a point's tip (solidBodies); consider judges
// their shape as any other square's.
func dieBodies(ink *mask, oy, ox int, f frame) []box {
	h := float64(f.y1 - f.y0)
	return solidBodies(ink, ox+f.a, oy+f.y0+trunc(0.25*h), ox+f.d, oy+f.y1-trunc(0.25*h), f.pointWidth())
}

// cubeBodies are the solid squares where a cube stands: beside the field,
// at most 2.5 points out, and on the bar, from half a point above the field
// to half a point below it (solidBodies). The board's frame is wiped out:
// thinner than the opening, it goes with it; as thick, or thickened by a
// scan's grey, it is a column inked over most of that height, which no cube
// is (solidBodiesOf), so a cube printed against it is not lost in it. A
// body found only so is marked freed.
func cubeBodies(ink *mask, oy, ox int, f frame) ([]box, []bool) {
	p := f.pointWidth()
	Y0, Y1 := oy+f.y0-trunc(0.5*p), oy+f.y1+trunc(0.5*p)
	var out []box
	var freed []bool
	for _, xs := range [3][2]int{{ox + f.a - trunc(2.5*p), ox + f.a}, {ox + f.b, ox + f.c}, {ox + f.d, ox + f.d + trunc(2.5*p)}} {
		cubeSized := func(b box) bool {
			hh, ww := float64(b.h()), float64(b.w())
			return hh >= 0.45*p && hh <= 1.4*p && ww/hh >= 0.75/1.33 && ww/hh <= 1.33*1.33
		}
		// A body is freed when no body of cube size stands there before the
		// wipe: a tray's bars merged with its walls make an oversized one,
		// which does not vouch for them.
		var plain []box
		for _, b := range solidBodies(ink, xs[0], Y0, xs[1], Y1, p) {
			if cubeSized(b) {
				plain = append(plain, b)
			}
		}
		for _, b := range solidBodiesOf(ink, xs[0], Y0, xs[1], Y1, p, true) {
			if !cubeSized(b) {
				continue
			}
			alone := true
			for _, c := range plain {
				if c.x0 < b.x1 && b.x0 < c.x1 && c.y0 < b.y1 && b.y0 < c.y1 {
					alone = false
				}
			}
			out, freed = append(out, b), append(freed, alone)
		}
	}
	return out, freed
}

// solidBodies finds the solid squares of ink in [x0,x1)×[y0,y1) of the
// mask, p being the point's width: the ink, its enclosed holes filled (a
// die's pips, a light die's face, a cube's light figures), opened by a
// square a third of a point wide, which wipes out strokes, hatching and the
// narrow tips while keeping a square's body and corners whole; a body whose
// corners the opening rounded off is no square. Each body is given as a box
// of the mask.
func solidBodies(ink *mask, x0, y0, x1, y1 int, p float64) []box {
	return solidBodiesOf(ink, x0, y0, x1, y1, p, false)
}

// solidBodiesOf is solidBodies; with wipeRules, the columns inked over four
// fifths of the window's height (the frame's sides, the bar's edges) are
// cleared first.
func solidBodiesOf(ink *mask, x0, y0, x1, y1 int, p float64, wipeRules bool) []box {
	X0, X1 := max(0, x0), min(ink.w, x1)
	Y0, Y1 := max(0, y0), min(ink.h, y1)
	w, hh := X1-X0, Y1-Y0
	r := trunc(p / 6)
	if w < 4*r || hh < 4*r || r < 1 {
		return nil
	}
	m := newMask(w, hh)
	for y := range hh {
		for x := range w {
			m.p[y*w+x] = ink.at(X0+x, Y0+y)
		}
	}
	if wipeRules {
		for x := range w {
			n := 0
			for y := range hh {
				if m.p[y*w+x] {
					n++
				}
			}
			if 5*n >= 4*hh {
				for y := range hh {
					m.p[y*w+x] = false
				}
			}
		}
	}
	fillHoles(m)
	op := m.erodeBox(r).dilateBox(r)
	lab, bs, _ := label(op)
	out := make([]box, 0, len(bs))
	for i, b := range bs {
		// A square keeps its corners through the opening; a disc (a
		// checker, alone or among strokes) loses them.
		k := max(1, trunc(0.12*float64(min(b.w(), b.h()))))
		corner := func(x0, y0 int) bool {
			for y := y0; y < y0+k; y++ {
				for x := x0; x < x0+k; x++ {
					if lab[y*w+x] == int32(i+1) {
						return true
					}
				}
			}
			return false
		}
		if !corner(b.x0, b.y0) || !corner(b.x1-k, b.y0) || !corner(b.x0, b.y1-k) || !corner(b.x1-k, b.y1-k) {
			continue
		}
		out = append(out, box{b.x0 + X0, b.y0 + Y0, b.x1 + X0, b.y1 + Y0})
	}
	return out
}

// fillHoles sets every pixel of the background that the mask encloses: the
// background not reached from the mask's border.
func fillHoles(m *mask) {
	seen := make([]bool, len(m.p))
	var stack []int
	push := func(i int) {
		if !m.p[i] && !seen[i] {
			seen[i] = true
			stack = append(stack, i)
		}
	}
	for x := range m.w {
		push(x)
		push((m.h-1)*m.w + x)
	}
	for y := range m.h {
		push(y * m.w)
		push(y*m.w + m.w - 1)
	}
	for len(stack) > 0 {
		j := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := j%m.w, j/m.w
		if x > 0 {
			push(j - 1)
		}
		if x < m.w-1 {
			push(j + 1)
		}
		if y > 0 {
			push(j - m.w)
		}
		if y < m.h-1 {
			push(j + m.w)
		}
	}
	for i := range m.p {
		if !seen[i] {
			m.p[i] = true
		}
	}
}

// bareFace tells whether a square's inside, its outline left out, holds no
// mark at all, judged against this square's own print: its ink is the
// darkest grey of its outline, its paper the median grey inside, and a
// pixel inside darker than paper by 30 % of that contrast is a mark. A
// faint figure on a washed-out scan is as dark as the faint outline about
// it, so it is still a mark; too little contrast to tell is not bare.
func bareFace(g *raster, b box) bool {
	m := max(2, trunc(0.2*float64(min(b.w(), b.h()))))
	x0, y0, x1, y1 := b.x0+m, b.y0+m, b.x1-m, b.y1-m
	if x1-x0 < 3 || y1-y0 < 3 {
		return false
	}
	ink := 1.0
	var inside []float64
	for y := b.y0; y < b.y1; y++ {
		for x := b.x0; x < b.x1; x++ {
			v := float64(g.at(x, y))
			if x0 <= x && x < x1 && y0 <= y && y < y1 {
				inside = append(inside, v)
			} else {
				ink = min(ink, v)
			}
		}
	}
	sort.Float64s(inside)
	paper := inside[len(inside)/2]
	if paper-ink < 0.25 {
		return false
	}
	return inside[0] >= paper-0.3*(paper-ink)
}

// sidesDrawn is the least share, over the four sides of the box, of the
// middle three fifths of a side along which ink runs within a twelfth of the
// side's length from the edge: a square drawn, outlined or filled, inks its
// sides all along; letters or discs of checkers, which the box only touches,
// leave them mostly paper. A rounded corner is outside the middle measured.
// Ink is what is darker than halfway between the box's darkest grey and the
// paper about it, so that a pale or grey square is judged as a dark one.
func sidesDrawn(g *raster, b box) float64 {
	s := min(b.w(), b.h())
	if s < 5 {
		return 0
	}
	k := max(2, trunc(float64(s)/12))
	m := s / 2
	var about, inside []float64
	for y := max(0, b.y0-m); y < min(g.h, b.y1+m); y++ {
		for x := max(0, b.x0-m); x < min(g.w, b.x1+m); x++ {
			v := float64(g.at(x, y))
			about = append(about, v)
			if b.x0 <= x && x < b.x1 && b.y0 <= y && y < b.y1 {
				inside = append(inside, v)
			}
		}
	}
	if len(inside) == 0 {
		return 0
	}
	sort.Float64s(about)
	sort.Float64s(inside)
	thr := (about[len(about)*9/10] + inside[len(inside)/50]) / 2
	dark := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < g.w && y < g.h && float64(g.at(x, y)) < thr
	}
	side := func(n int, at func(i, j int) (int, int)) float64 {
		lo, hi := n/5, n-n/5
		c := 0
		for i := lo; i < hi; i++ {
			for j := range k {
				if dark(at(i, j)) {
					c++
					break
				}
			}
		}
		return float64(c) / float64(max(1, hi-lo))
	}
	return min(
		side(b.w(), func(i, j int) (int, int) { return b.x0 + i, b.y0 + j }),
		side(b.w(), func(i, j int) (int, int) { return b.x0 + i, b.y1 - 1 - j }),
		side(b.h(), func(i, j int) (int, int) { return b.x0 + j, b.y0 + i }),
		side(b.h(), func(i, j int) (int, int) { return b.x1 - 1 - j, b.y0 + i }),
	)
}

// diePips tells a die's colour (ink over most of its inside) and counts its
// pips: the spots of the other colour inside it, away from its edge, of one
// size. It gives 0 pips unless one to six spots of one size are found, -1
// when a pip runs into the die's edge (a die, not counted), and tells
// whether the pips are laid out as that face of a die (dieFace).
func diePips(g *raster, ink *mask, lab []int32, l int32, b box) (bool, int, bool) {
	side := float64(min(b.w(), b.h()))
	m := max(1, trunc(0.1*side))
	x0, y0, x1, y1 := b.x0+m, b.y0+m, b.x1-m, b.y1-m
	if x1-x0 < 4 || y1-y0 < 4 {
		return false, 0, false
	}
	inked := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if ink.at(x, y) {
				inked++
			}
		}
	}
	dark := 2*inked > (x1-x0)*(y1-y0)
	// A spot: on a dark die, paper; on a light one, ink of another
	// component than the die's outline. Spots are taken within a thin
	// border only, a pip may lie close to the edge; the paper outside a
	// rounded corner touches the box and is left out.
	m = max(1, trunc(0.04*side))
	x0, y0, x1, y1 = b.x0+m, b.y0+m, b.x1-m, b.y1-m
	spot := newMask(x1-x0, y1-y0)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			// The grey, not the ink mask: a small pip on a dark die
			// is closed by the ink's hysteresis.
			on := g.at(x, y) < 0.5
			if dark {
				spot.p[(y-y0)*spot.w+x-x0] = !on
			} else {
				spot.p[(y-y0)*spot.w+x-x0] = on && lab[y*ink.w+x] != l
			}
		}
	}
	_, ss, areas := label(spot)
	// On a light die, a pip run into the outline is part of its component:
	// the outline's ink well inside the face leaves the count short.
	if !dark {
		i0, i1 := trunc(0.2*side), trunc(0.8*side)
		n := 0
		for y := b.y0 + i0; y < b.y0+i1; y++ {
			for x := b.x0 + i0; x < b.x0+i1; x++ {
				if lab[y*ink.w+x] == l {
					n++
				}
			}
		}
		if float64(n) > 0.01*side*side {
			return dark, 0, false
		}
	}

	var kept []float64
	var spots [][2]float64
	round := true
	for j, s := range ss {
		if s.x0 == 0 || s.y0 == 0 || s.x1 == spot.w || s.y1 == spot.h {
			// The paper outside a rounded corner stays by the edge; a
			// spot reaching well inside from it is a pip run into the
			// edge, which leaves the count short.
			depth := float64(spot.w + spot.h)
			if s.x0 == 0 {
				depth = min(depth, float64(s.x1))
			}
			if s.y0 == 0 {
				depth = min(depth, float64(s.y1))
			}
			if s.x1 == spot.w {
				depth = min(depth, float64(spot.w-s.x0))
			}
			if s.y1 == spot.h {
				depth = min(depth, float64(spot.h-s.y0))
			}
			if depth > 0.15*side {
				return dark, -1, false
			}
			continue
		}
		d := float64(max(s.w(), s.h()))
		if d < 0.06*side {
			continue
		}
		if d > 0.35*side || s.w() > 2*s.h() || s.h() > 2*s.w() {
			return dark, 0, false
		}
		kept = append(kept, float64(areas[j]))
		// A pip is a round spot: it fills about π/4 of its box, which
		// a figure's stroke or a smudge does not.
		if fill := float64(areas[j]) / float64(s.w()*s.h()); fill < 0.55 || fill > 0.95 || s.w() > 3*s.h()/2 || s.h() > 3*s.w()/2 {
			round = false
		}
		spots = append(spots, [2]float64{
			(float64(x0+s.x0+x0+s.x1)/2 - float64(b.x0+b.x1)/2) / side,
			(float64(y0+s.y0+y0+s.y1)/2 - float64(b.y0+b.y1)/2) / side,
		})
	}
	if len(kept) < 1 || len(kept) > 6 {
		return dark, 0, false
	}
	lo, hi := kept[0], kept[0]
	for _, a := range kept {
		lo, hi = min(lo, a), max(hi, a)
	}
	if hi > 2.5*lo {
		return dark, 0, false
	}
	return dark, len(kept), round && hi <= 1.6*lo && dieFace(spots)
}

// dieFaces are the faces of a die on a 3 × 3 grid of cells -1, 0, 1 across
// and down; a face drawn turned a quarter (2, 3, 6) is the same face.
var dieFaces = [7][][2]int{
	1: {{0, 0}},
	2: {{-1, -1}, {1, 1}},
	3: {{-1, -1}, {0, 0}, {1, 1}},
	4: {{-1, -1}, {1, -1}, {-1, 1}, {1, 1}},
	5: {{-1, -1}, {1, -1}, {0, 0}, {-1, 1}, {1, 1}},
	6: {{-1, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {1, 1}},
}

// dieFace tells whether spots, their centres as offsets from the die's
// centre in die widths, are laid out exactly as the face of their count:
// each on a cell of one grid whose pitch q (centre to corner pip, a sixth
// to two fifths of the die) the corner pips set, within a third of q, no
// cell twice, the cells those of the face or of the face turned a quarter.
// A lone pip must stand in the middle. The count of a die read so is a
// reading of its own; spots that make no face are only counted.
func dieFace(spots [][2]float64) bool {
	n := len(spots)
	if n < 1 || n > 6 {
		return false
	}
	if n == 1 {
		return math.Abs(spots[0][0]) < 0.12 && math.Abs(spots[0][1]) < 0.12
	}
	q, k := 0.0, 0
	for _, s := range spots {
		if m := max(math.Abs(s[0]), math.Abs(s[1])); m > 0.08 {
			q += m
			k++
		}
	}
	if k == 0 {
		return false
	}
	q /= float64(k)
	if q < 1.0/6 || q > 0.4 {
		return false
	}
	cells := map[[2]int]bool{}
	for _, s := range spots {
		var c [2]int
		for i := range 2 {
			c[i] = int(math.Round(s[i] / q))
			if c[i] < -1 || c[i] > 1 || math.Abs(s[i]-float64(c[i])*q) > q/3 {
				return false
			}
		}
		if cells[c] {
			return false
		}
		cells[c] = true
	}
	for _, turn := range [2]bool{false, true} {
		ok := true
		for _, c := range dieFaces[n] {
			if turn {
				c = [2]int{-c[1], c[0]}
			}
			if !cells[c] {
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

// readingOrder sorts a page's diagrams as a reader meets them: the left page
// of a spread before the right (a diagram wholly on one side of the middle),
// then columns (overlapping in x), then top to bottom.
func readingOrder(zs []zone, W int) []zone {
	side := func(z zone) int {
		if float64(z.bbox.x1) <= float64(W)/2 {
			return 0
		}
		if float64(z.bbox.x0) >= float64(W)/2 {
			return 1
		}
		return 0
	}
	var out []zone
	for s := 0; s < 2; s++ {
		var bs []zone
		for _, z := range zs {
			if side(z) == s {
				bs = append(bs, z)
			}
		}
		sort.SliceStable(bs, func(i, j int) bool { return bs[i].bbox.x0 < bs[j].bbox.x0 })
		var cols [][]zone
		for _, z := range bs {
			placed := false
			for ci, col := range cols {
				last := col[len(col)-1].bbox
				if float64(min(last.x1, z.bbox.x1)-max(last.x0, z.bbox.x0)) > 0.3*float64(z.bbox.w()) {
					cols[ci] = append(cols[ci], z)
					placed = true
					break
				}
			}
			if !placed {
				cols = append(cols, []zone{z})
			}
		}
		for _, col := range cols {
			sort.SliceStable(col, func(i, j int) bool { return col[i].bbox.y0 < col[j].bbox.y0 })
			out = append(out, col...)
		}
	}
	return out
}

// trays counts the checkers drawn borne off, seen edge-on as thin bars
// stacked in a tray: a band beside the field bounded by two vertical strokes
// (the field's edge and the board's, or a box of its own), on the side of
// either row. A bar is a run of rows inked across the band, thinner than 0.4
// point, away from the band's own ends; a run thicker is a divider or a
// stack whose bars touch. The bars must also look like checkers seen
// edge-on: of one thickness, at one pitch, no thinner than 0.08 point, not
// the edges of hollow rectangles (two bars joined at both ends by side
// strokes), and stacked against the tray's outer end. A band that a square
// (a cube) overlaps, or whose bars fail these, is not read. A
// row's tray is read only when exactly one band beside it holds bars; 0 is
// "not read", never "empty".
func trays(ink *mask, oy, ox int, f frame, cubes []square, px, py int) [2]int {
	p := f.pointWidth()
	var out [2]int
	mid := (f.y0 + f.y1) / 2
	minLine := max(4, trunc(1.5*p))
	for row := 0; row < 2; row++ {
		ya, yb := oy+f.y0-trunc(0.3*p), oy+mid
		if row == 1 {
			ya, yb = oy+mid, oy+f.y1+trunc(0.3*p)
		}
		ya, yb = max(ya, 0), min(yb, ink.h)
		if yb-ya < minLine {
			continue
		}
		found, count := 0, 0
		for _, side := range []int{-1, 1} {
			// x from the field's edge outward, 2.2 points at most.
			edge := ox + f.d
			if side < 0 {
				edge = ox + f.a
			}
			type vline struct{ lo, hi, y0, y1 int }
			var lines []vline
			for k := 0; float64(k) <= 2.2*p; k++ {
				x := edge + side*k
				if x < 0 || x >= ink.w {
					break
				}
				best, b0, run, r0 := 0, 0, 0, 0
				for y := ya; y < yb; y++ {
					if ink.at(x, y) {
						if run == 0 {
							r0 = y
						}
						run++
						if run > best {
							best, b0 = run, r0
						}
					} else {
						run = 0
					}
				}
				if best < minLine {
					continue
				}
				if n := len(lines); n > 0 && abs(lines[n-1].hi-x) <= 1 || n > 0 && abs(lines[n-1].lo-x) <= 1 {
					l := &lines[n-1]
					l.lo, l.hi = min(l.lo, x), max(l.hi, x)
					l.y0, l.y1 = max(l.y0, b0), min(l.y1, b0+best)
					continue
				}
				lines = append(lines, vline{x, x, b0, b0 + best})
			}
			for i := 0; i+1 < len(lines); i++ {
				l, r := lines[i], lines[i+1]
				if side < 0 {
					l, r = r, l
				}
				x0, x1 := l.hi+2, r.lo-1
				if float64(x1-x0) < 0.25*p || float64(x1-x0) > 1.4*p {
					continue
				}
				y0, y1 := max(l.y0, r.y0), min(l.y1, r.y1)
				if y1-y0 < minLine {
					continue
				}
				// A run at an end of the band holds its border, as thick as
				// its vertical strokes, and a bar only beyond that.
				wt := max(l.hi-l.lo, r.hi-r.lo) + 1
				covered := false
				for _, q := range cubes {
					qx0, qx1, qy0, qy1 := q.x0-float64(px), q.x1-float64(px), q.y0-float64(py), q.y1-float64(py)
					if qx1 >= float64(l.lo) && qx0 <= float64(r.hi) && qy1 >= float64(y0) && qy0 <= float64(y1) {
						covered = true
					}
				}
				if covered {
					found += 2
					continue
				}
				// A checker seen edge-on is a fraction of its diameter thick,
				// never a hairline: a run thinner than 0.08 point is a
				// stroke (a cube's or a box's outline), not a checker.
				minBar := max(1, 0.08*p)
				var bs []trayBar
				run := 0
				end := func(y int) {
					n, edge := run, y-run <= y0+2 || y >= y1-2
					// A run cut by the split between the rows is a divider
					// or a stack across it, not a bar of this row.
					if row == 0 && y >= yb-2 || row == 1 && y-run <= ya+2 {
						n = 0
					}
					if edge && n > 0 {
						n -= wt + 1
					}
					if float64(n) >= minBar && float64(n) < 0.4*p {
						bs = append(bs, trayBar{y - n, n, edge})
					}
					run = 0
				}
				for y := y0; y < y1; y++ {
					n := 0
					for x := x0; x < x1; x++ {
						if ink.at(x, y) {
							n++
						}
					}
					if float64(n) >= 0.6*float64(x1-x0) {
						run++
					} else {
						end(y)
					}
				}
				end(y1)
				if len(bs) == 0 {
					continue
				}
				if !edgeOnBars(ink, bs, x0, x1) {
					found += 2
					continue
				}
				// Checkers borne off rest against the tray's outer end, level
				// with the field's: a stack that stops short of it is
				// something else drawn in the band, or a stack cut short by
				// the band's strokes, and its count would be a guess.
				gap := float64(bs[0].y - (oy + f.y0))
				if row == 1 {
					last := bs[len(bs)-1]
					gap = float64(oy + f.y1 - (last.y + last.h))
				}
				if math.Abs(gap) > 0.5*p {
					found += 2
					continue
				}
				found++
				count = len(bs)
			}
		}
		if found == 1 {
			out[row] = count
		}
	}
	return out
}

// trayBar is a bar of a tray: its first row and its thickness.
type trayBar struct {
	y, h int
	edge bool // merged with the band's border: its thickness is an estimate
}

// barExtent is the first and last column a bar inks in the band, over its
// rows.
func barExtent(ink *mask, b trayBar, x0, x1 int) (int, int) {
	l, r := x1-1, x0
	for y := max(b.y, 0); y < min(b.y+b.h, ink.h); y++ {
		for x := x0; x < x1; x++ {
			if ink.at(x, y) {
				l, r = min(l, x), max(r, x)
			}
		}
	}
	if l > r {
		return x0, x1 - 1
	}
	return l, r
}

// edgeOnBars tells bars that are checkers seen edge-on: one thickness, one
// pitch, and no two of them joined at both ends by side strokes, wherever
// the bars end in the band, which would make them the edges of hollow
// rectangles.
func edgeOnBars(ink *mask, bs []trayBar, x0, x1 int) bool {
	hs, pitches := []float64{}, []float64{}
	for i, b := range bs {
		if !b.edge {
			hs = append(hs, float64(b.h))
		}
		if i > 0 && !b.edge && !bs[i-1].edge {
			pitches = append(pitches, float64(b.y-bs[i-1].y))
		}
	}
	same := func(v []float64) bool {
		m := median(append([]float64(nil), v...))
		for _, x := range v {
			if math.Abs(x-m) > max(1, 0.35*m) {
				return false
			}
		}
		return true
	}
	if len(hs) > 0 && !same(hs) || len(pitches) > 1 && !same(pitches) {
		return false
	}
	for i := 1; i < len(bs); i++ {
		a, b := bs[i-1], bs[i]
		ya, yb := a.y+a.h, b.y
		if yb-ya < 2 {
			continue
		}
		// The sides of a rectangle stand at the ends of its edges, wherever
		// those lie in the band: sought at each bar's own inked extent.
		al, ar := barExtent(ink, a, x0, x1)
		bl, br := barExtent(ink, b, x0, x1)
		inkIn := func(y, lo, hi int) bool {
			for x := max(lo, x0); x <= min(hi, x1-1); x++ {
				if ink.at(x, y) {
					return true
				}
			}
			return false
		}
		sides := 0
		for y := ya; y < yb; y++ {
			if inkIn(y, min(al, bl), max(al, bl)+2) && inkIn(y, min(ar, br)-2, max(ar, br)) {
				sides++
			}
		}
		if float64(sides) >= 0.7*float64(yb-ya) {
			return false
		}
	}
	return true
}
