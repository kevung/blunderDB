package structure

import (
	_ "embed"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/capture"
)

// Checkers drawn as letters. A document that draws no filled checker (both
// disc classes hollow, HollowReason) may draw its checkers as letters of one
// grey, an X for one side and an O for the other, stacked from a point's
// base. They are read here by their drawing, never learned from the
// document: the bold ink of a point's column, cleared of the point's thin
// outline, makes a run from the base; the run is cut into as many letters as
// its length holds at the document's letter proportions, and each piece must
// read as an X or an O of the free typefaces (xo.bin), its holes agreeing (an
// O has one, an X none). A run that does not cut into whole letters, or a
// piece read as neither, leaves its column a named doubt. Each letter then
// stands for a disc of a class of its own, X the first, O the second, and
// the diagram is judged as any other: the side of each class, fifteen and
// fifteen, and the printed pips decide what is sure.

// xoFont holds the capitals X and O of wordFonts' typefaces, in digitFont's
// format but each filling its square (fillSquare), X then O for each typeface. TestGenerateWords writes it; it is
// never learned from a document.
//
//go:embed xo.bin
var xoFont []byte

const (
	letterX, letterO = 0, 1

	letterScore  = 0.35 // the least correlation for a letter to be read (a scan's X is blotted where its strokes cross)
	letterMargin = 0.30 // its least lead over the other letter
	letterCut    = 0.25 // the most a letter's proportions may differ from its kind's
	letterSingle = 1.6  // a run shorter than this many widths holds one letter
	letterLeast  = 5    // single letters needed to learn the letters' proportions

	// the greys that stand for each letter's class: far apart, so that the
	// classes learned on them are exactly the letters
	letterGreyX, letterGreyO = 0.15, 0.85
)

var xoTemplates = sync.OnceValue(func() [2][][]float64 {
	var out [2][][]float64
	for _, t := range templatesOf(xoFont) {
		out[t.digit%2] = append(out[t.digit%2], centred(t.v))
	}
	return out
})

// letterPiece is one piece of bold ink of a letter's size: a letter, or
// letters that touch, kept as its bitmap to be cut once the document's
// letter proportions are known.
type letterPiece struct {
	b   box    // in the crop
	ink []bool // b.w() × b.h()
}

// letterRun is a stack of letters: its pieces from the base.
type letterRun struct {
	pieces []letterPiece
	y0     int // the base piece's first row, for the discs it becomes
}

// letterReading is what the letters of one diagram are, before cutting:
// a run per column (nil when empty), in the order of boardReading.cols,
// and the bar's runs.
type letterReading struct {
	cols [24]*letterRun
	bar  []*letterRun
	top  []bool // per bar run, in the top half
}

// boldInk is the ink of a crop darker than 45 % of the way from its ink grey to
// its paper, opened so that strokes thinner than three pixels (a point's
// outline at the reading scale) are gone and a letter's strokes remain.
func boldInk(g *raster, ink float64) *mask {
	thr := float32(ink + 0.45*(1-ink))
	m := newMask(g.w, g.h)
	for i, v := range g.p {
		m.p[i] = v < thr
	}
	return m.erodeBox(1).dilateBox(1)
}

// letterPieces are the pieces of bold ink inside the field, off its frame
// and its bar's walls, of a letter's size: the remnants of a point's
// outline, of an arrow or of the frame are smaller, thinner or wider.
func letterPieces(B *mask, f frame) []letterPiece {
	p := f.pointWidth()
	inset := max(2, int(0.08*p))
	for y := 0; y < B.h; y++ {
		for x := 0; x < B.w; x++ {
			inField := y > f.y0+inset && y < f.y1-inset &&
				(x > f.a+inset && x < f.b-inset || x > f.c+inset && x < f.d-inset ||
					x >= f.b+inset && x <= f.c-inset)
			if !inField {
				B.p[y*B.w+x] = false
			}
		}
	}
	lab, boxes, areas := label(B)
	var out []letterPiece
	for i, b := range boxes {
		if float64(areas[i]) < 0.04*p*p || float64(b.h()) < 0.25*p || float64(b.w()) < 0.4*p || float64(b.w()) > 1.1*p {
			continue
		}
		pc := letterPiece{b: b, ink: make([]bool, b.w()*b.h())}
		for y := b.y0; y < b.y1; y++ {
			for x := b.x0; x < b.x1; x++ {
				pc.ink[(y-b.y0)*b.w()+x-b.x0] = lab[y*B.w+x] == int32(i+1)
			}
		}
		out = append(out, pc)
	}
	return out
}

// readLetters gathers the stacks of letters of a diagram's columns, from
// each point's base, and of its bar. f is the frame at the reading scale.
func readLetters(g *raster, f frame, ink float64) *letterReading {
	B := boldInk(g, ink)
	ps := letterPieces(B, f)
	p := f.pointWidth()
	out := &letterReading{}
	if len(ps) == 0 {
		return out
	}
	near := 0.5 * p
	for t, top := range []bool{true, false} {
		for j := 0; j < 12; j++ {
			base := f.a
			if j >= 6 {
				base = f.c
			}
			xc := float64(base) + (float64(j%6)+0.5)*p
			var in []letterPiece
			for _, pc := range ps {
				cx := float64(pc.b.x0+pc.b.x1) / 2
				if math.Abs(cx-xc) < 0.5*p {
					in = append(in, pc)
				}
			}
			// From the base: each piece starts within half a point of
			// where the last one ended.
			dist := func(pc letterPiece) float64 {
				if top {
					return float64(pc.b.y0 - f.y0)
				}
				return float64(f.y1 - pc.b.y1)
			}
			sort.Slice(in, func(a, b int) bool { return dist(in[a]) < dist(in[b]) })
			reach := 0.0
			var r letterRun
			for _, pc := range in {
				if dist(pc) > reach+near {
					break
				}
				r.pieces = append(r.pieces, pc)
				reach = dist(pc) + float64(pc.b.h())
			}
			if len(r.pieces) > 0 {
				r.y0 = r.pieces[0].b.y0
				out.cols[t*12+j] = &r
			}
		}
	}
	// The bar: its pieces from top to bottom, each its own run.
	for _, pc := range ps {
		if pc.b.x0 >= f.b && pc.b.x1 <= f.c+1 {
			out.bar = append(out.bar, &letterRun{pieces: []letterPiece{pc}, y0: pc.b.y0})
			out.top = append(out.top, (pc.b.y0+pc.b.y1)/2 < (f.y0+f.y1)/2)
		}
	}
	return out
}

// letterAspects are the height over the width of the document's X and of
// its O: the median of the pieces short enough to hold one letter and read
// whole as that letter; 0 for a letter fewer than letterLeast pieces show.
func letterAspects(ls []*letterReading) [2]float64 {
	var v [2][]float64
	for _, l := range ls {
		if l == nil {
			continue
		}
		for _, r := range l.cols {
			if r == nil {
				continue
			}
			for _, pc := range r.pieces {
				if float64(pc.b.h()) >= letterSingle*float64(pc.b.w()) {
					continue
				}
				if c, _, ok := pc.letterIn(0, pc.b.h()); ok {
					v[c] = append(v[c], float64(pc.b.h())/float64(pc.b.w()))
				}
			}
		}
	}
	var out [2]float64
	for c := range v {
		if len(v[c]) >= letterLeast {
			out[c] = median(v[c])
		}
	}
	return out
}

// cut reads a run as letters, from its base: their classes, or false when
// a piece does not cut into letters.
func (r *letterRun) cut(aspects [2]float64) ([]int, bool) {
	var out []int
	for _, pc := range r.pieces {
		cs, ok := pc.cut(aspects)
		if !ok {
			return nil, false
		}
		out = append(out, cs...)
	}
	return out, true
}

// cut reads a piece as k letters of one kind stacked, k the one count for
// which every letter is of that kind's proportions (within letterCut) and
// reads as that kind. A piece is read from the top; a stack's order does
// not matter, its letters being of one kind.
func (pc letterPiece) cut(aspects [2]float64) ([]int, bool) {
	w, n := pc.b.w(), pc.b.h()
	found, kind, count := 0, 0, 0
	for c, a := range aspects {
		if a == 0 {
			continue
		}
		for k := 1; k <= 15; k++ {
			q := float64(n) / float64(k) / (a * float64(w))
			if math.Abs(q-1) > letterCut {
				continue
			}
			all := true
			for i := 0; i < k && all; i++ {
				a, b := int(math.Round(float64(i)*float64(n)/float64(k))), int(math.Round(float64(i+1)*float64(n)/float64(k)))
				got, _, ok := pc.letterIn(a, b)
				all = ok && got == c
			}
			if all {
				found++
				kind, count = c, k
			}
		}
	}
	if found != 1 {
		return nil, false
	}
	out := make([]int, count)
	for i := range out {
		out[i] = kind
	}
	return out, true
}

// letterIn reads rows [a, b) of the piece as one letter.
func (pc letterPiece) letterIn(a, b int) (int, float64, bool) {
	W := pc.b.w()
	x0, y0, x1, y1 := W, b, 0, a
	for y := a; y < b; y++ {
		for x := 0; x < W; x++ {
			if pc.ink[y*W+x] {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
		}
	}
	if x1-x0 < 3 || y1-y0 < 3 {
		return 0, 0, false
	}
	return readLetter(x1-x0, y1-y0, func(x, y int) bool { return pc.ink[(y0+y)*W+x0+x] })
}

// fillSquare resizes a glyph's box to glyphSide × glyphSide, its
// proportions dropped (0 paper, 255 ink): a document's letters may be
// squatter or narrower than a typeface's, and an X or an O stays itself
// stretched.
func fillSquare(w, h int, ink func(x, y int) bool) []float64 {
	v := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if ink(x, y) {
				v[y*w+x] = 255
			}
		}
	}
	return resample(v, w, h, glyphSide, glyphSide, triangle, 1, true)
}

// readLetter is the letter a glyph's ink reads, X or O: its best
// correlation with the free typefaces' capitals reaches letterScore and
// leads the other letter's by letterMargin, and its holes agree.
func readLetter(w, h int, ink func(x, y int) bool) (int, float64, bool) {
	m := fillSquare(w, h, ink)
	u := centred(unitVector(m))
	var best [2]float64
	for c, ts := range xoTemplates() {
		best[c] = math.Inf(-1)
		for _, t := range ts {
			best[c] = max(best[c], dot(t, u))
		}
	}
	c := letterX
	if best[letterO] > best[letterX] {
		c = letterO
	}
	holes, _ := squareHoles(m)
	if best[c] < letterScore || best[c]-best[1-c] < letterMargin {
		return 0, best[c], false
	}
	if (c == letterO) != (holes >= 1) {
		return 0, best[c], false
	}
	return c, best[c], true
}

// readLetterDocument reads, in a document that draws no filled checker,
// each diagram's checkers as letters: a diagram's discs are replaced by its
// letters, each of its class's grey, and a column whose letters are not all
// read holds one disc of neither class, which names it. A diagram without
// any letter read keeps no disc and is marked letterless, to be judged
// hollow. It does nothing in a document whose classes are not hollow, and
// returns whether the letters were read.
func readLetterDocument(rds []*boardReading) bool {
	var means []float64
	var ls []*letterReading
	for _, rd := range rds {
		for _, c := range rd.cols {
			for _, x := range c.discs {
				means = append(means, x.mean)
			}
		}
		for _, x := range rd.bar {
			means = append(means, x.mean)
		}
		ls = append(ls, rd.letters)
	}
	cl := learnClasses(means, nil)
	if !cl.ok || cl.c0 <= hollowAbove(rds) {
		return false
	}
	aspect := letterAspects(ls)
	for _, rd := range rds {
		l := rd.letters
		rd.letters = nil
		rd.bar = nil
		read := 0
		for i := range rd.cols {
			rd.cols[i].discs, rd.cols[i].slotMeans = nil, nil
		}
		if aspect[letterX] == 0 && aspect[letterO] == 0 || l == nil {
			rd.letterless = true
			continue
		}
		for i, r := range l.cols {
			if r == nil {
				continue
			}
			cs, ok := r.cut(aspect)
			if !ok {
				rd.cols[i].discs = []disc{{y: r.y0, mean: 0.5, unread: true}}
				continue
			}
			for k, c := range cs {
				rd.cols[i].discs = append(rd.cols[i].discs, disc{y: r.y0 + k, mean: letterGrey(c), score: 1})
				read++
			}
		}
		for k, r := range l.bar {
			cs, ok := r.cut(aspect)
			if !ok {
				rd.bar = append(rd.bar, barDisc{y: r.y0, mean: 0.5, top: l.top[k], unread: true})
				continue
			}
			for _, c := range cs {
				rd.bar = append(rd.bar, barDisc{y: r.y0, mean: letterGrey(c), top: l.top[k]})
				read++
			}
		}
		// Letters are stacked closer than discs: a column holds as many
		// as are drawn, never a chain shared from top to bottom.
		rd.n = 2 * 15
		rd.letterless, rd.lettered = read == 0, read > 0
	}
	return true
}

// lettersOr is letterClasses in a document read as letters, cl otherwise.
func lettersOr(rds []*boardReading, cl classes) classes {
	for _, rd := range rds {
		if rd.lettered {
			return letterClasses()
		}
	}
	return cl
}

// partialLetters keeps uncertain a diagram whose letters are not all read:
// its board is too partial to correct, its unread columns named.
func partialLetters(rd *boardReading, d Diagram) Diagram {
	if rd.lettered && slices.ContainsFunc(d.Doubts, func(x capture.Doubt) bool { return strings.Contains(x.Reason, LettersUnreadReason) }) {
		d.State = Uncertain
	}
	return d
}

// letterClasses are the classes of a document read as letters: each
// letter's grey its class, anything else (a column not read) of neither.
func letterClasses() classes {
	return classes{c0: letterGreyX, c1: letterGreyO, t0: 0.08, t1: 0.08, split: (letterGreyX + letterGreyO) / 2, ok: true}
}

func letterGrey(c int) float64 {
	if c == letterO {
		return letterGreyO
	}
	return letterGreyX
}
