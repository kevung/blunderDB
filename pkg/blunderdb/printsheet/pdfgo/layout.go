package pdfgo

import (
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet"
)

// Geometry of a sheet (the .sheet rule of the style sheet), in mm.
const (
	pageW, pageH = 210.0, 297.0
	padX, padY   = 8.0, 9.0
	contentW     = pageW - 2*padX
	availH       = pageH - 2*padY
)

// box is a laid block: its height, its top margin (dropped at the top of a
// column after a break) and how to draw it with its top left corner at x, y.
type box struct {
	h, mt    float64
	keepNext bool // break-after: avoid
	draw     func(x, y float64)
}

func stackHeight(bs []box) float64 {
	h := 0.0
	for _, b := range bs {
		h += b.mt + b.h
	}
	return h
}

func stack(bs []box) box {
	return box{h: stackHeight(bs), draw: func(x, y float64) {
		for _, b := range bs {
			y += b.mt
			b.draw(x, y)
			y += b.h
		}
	}}
}

// fillColumns lays items in columns of height at most h, in order; it
// returns the columns, or false when they need more than n.
func fillColumns(items []box, n int, h float64) ([][]box, bool) {
	cols := [][]box{{}}
	used := 0.0
	for i := 0; i < len(items); i++ {
		it := items[i]
		need := it.h
		if len(cols[len(cols)-1]) > 0 || len(cols) == 1 {
			need += it.mt
		}
		if it.keepNext && i+1 < len(items) {
			need += items[i+1].mt + items[i+1].h
		}
		if used+need > h+1e-6 && len(cols[len(cols)-1]) > 0 {
			if len(cols) == n {
				return nil, false
			}
			cols = append(cols, []box{})
			used = 0
		}
		if len(cols[len(cols)-1]) == 0 && len(cols) > 1 {
			it.mt = 0
		}
		cols[len(cols)-1] = append(cols[len(cols)-1], it)
		used += it.mt + it.h
	}
	return cols, true
}

// columns balances items over n columns colW wide, gap apart, a rule
// between them: the shortest height that holds them, as a browser balances
// a multi-column block of no fixed height.
func (w *writer) columns(items []box, n int, colW, gap float64) box {
	if len(items) == 0 {
		return box{draw: func(float64, float64) {}}
	}
	lo, hi := 0.0, 0.0
	for _, it := range items {
		lo = max(lo, it.h)
		hi += it.mt + it.h
	}
	var cols [][]box
	if c, ok := fillColumns(items, n, lo); ok {
		cols = c
	} else {
		for k := 0; k < 40 && hi-lo > 0.01; k++ {
			mid := (lo + hi) / 2
			if _, ok := fillColumns(items, n, mid); ok {
				hi = mid
			} else {
				lo = mid
			}
		}
		cols, _ = fillColumns(items, n, hi)
	}
	h := 0.0
	for _, c := range cols {
		h = max(h, stackHeight(c))
	}
	return box{h: h, draw: func(x, y float64) {
		for i, c := range cols {
			cx := x + float64(i)*(colW+gap)
			if i > 0 {
				w.fill(cx-gap/2-0.3*ptMM/2, y, 0.3*ptMM, h, rule)
			}
			stack(c).draw(cx, y)
		}
	}}
}

// paraBox is a paragraph as a block, with padding above and below.
func (w *writer) paraBox(p para, width, padTop, padBottom float64) box {
	return box{h: padTop + p.height() + padBottom, draw: func(x, y float64) { w.drawPara(p, x, y+padTop, 0, width) }}
}

// fit returns the largest body size at which content fits a sheet, and
// whether it does at the smallest: the fitting script's fit.
func fit(content func(fs float64) []box) (float64, bool) {
	sizes := printsheet.BodySizes()
	for _, fs := range sizes {
		if stackHeight(content(fs)) <= availH+1e-6 {
			return fs, true
		}
	}
	return sizes[len(sizes)-1], false
}

func fitsAtMin(content func(fs float64) []box) bool {
	return stackHeight(content(printsheet.MinBodyPt)) <= availH+1e-6
}

// Report is what the layout decided, page by page.
type Report struct {
	Pages    int
	BodyPt   []float64 // the body size of each page
	Overflow []bool    // a page whose text goes past its bottom or right margin
	// Substituted lists the characters no face holds, printed as their
	// substitute (romanized Hangul, a code point).
	Substituted []rune
}

// finish writes the document out and notes in rep what it substituted.
func (w *writer) finish(rep *Report) ([]byte, error) {
	for r := range w.missing {
		rep.Substituted = append(rep.Substituted, r)
	}
	slices.Sort(rep.Substituted)
	return w.gp.GetBytesPdfReturnErr()
}

// page draws a sheet's content at fs and records it.
func (w *writer) page(rep *Report, fs float64, content []box, after func()) {
	w.gp.AddPage()
	w.maxY, w.maxX = 0, 0
	stack(content).draw(padX, padY)
	// A line laid to the column's width can end a fraction of a millimetre
	// past it, the sum of its words' advances rounded; a millimetre is well
	// inside the margin, a word running off the paper is not.
	rep.Overflow = append(rep.Overflow, w.maxY > pageH-padY+0.05 || w.maxX > pageW-padX+1)
	if after != nil {
		after()
	}
	rep.Pages++
	rep.BodyPt = append(rep.BodyPt, fs)
}

// cutComments is the script's split: the comments of an entry too tall for
// its sheet are cut at the last word that keeps the sheet within fits; what
// is cut off is returned, comments moved whole from the end then the end of
// the one cut. cms is changed in place.
func cutComments(cms *[]string, fits func() bool) []string {
	var rest []string
	for k := len(*cms) - 1; k >= 0; k-- {
		text := (*cms)[k]
		(*cms)[k] = ""
		if !fits() {
			*cms = (*cms)[:k]
			rest = append([]string{text}, rest...)
			continue
		}
		r := []rune(text)
		lo, hi := 0, len(r)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			(*cms)[k] = string(r[:mid])
			if fits() {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		cut := lastSpace(r, lo)
		if cut <= 0 {
			cut = lo
		}
		(*cms)[k] = string(r[:cut])
		tail := trimLeftSpace(string(r[cut:]))
		rest = append([]string{tail}, rest...)
		break
	}
	return rest
}

func lastSpace(r []rune, from int) int {
	for i := min(from, len(r)-1); i >= 0; i-- {
		if r[i] == ' ' {
			return i
		}
	}
	return -1
}

func trimLeftSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\t') {
		s = s[1:]
	}
	return s
}
