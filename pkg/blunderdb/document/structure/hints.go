package structure

import (
	"errors"
	"fmt"
	"math"
)

// Hints are what a person showed of a document on one of its diagrams, when
// its style escapes the reader: they hold for every diagram of the
// document, as the style learned from it does, and are never kept from one
// document to the next. Every place is a fraction of its page's width and
// height (0 to 1), so the page may be shown at any size; a zero place is a
// gesture not made, and a person makes only those they choose.
//
// The hints take the place of what the reader would have learned, never of
// a cross-check: a diagram is still sure only when its printed pips agree
// with it, so a hint given wrong leaves readings to verify, never a wrong
// one sure.
type Hints struct {
	// Page is the page shown, from 0.
	Page int
	// Field is the playing field of the diagram shown, its top left and
	// bottom right corners (x0, y0, x1, y1): a component of ink of its size
	// elsewhere is read as a diagram framed alike, even when its points are
	// not proven.
	Field [4]float64
	// Bottom and Top are a checker of the player whose home board is in the
	// bottom row and one of the other player: the grey of each seeds the
	// two checker classes, and says which class is the bottom player's.
	Bottom, Top [2]float64
	// Home is the side of the bottom player's home board, "left" or
	// "right"; with Bottom and Top it fixes the direction of play.
	Home string
	// StackBase and StackTop are the centres of the lowest and the highest
	// checker of a stack of StackCount checkers: its stacking step.
	StackBase, StackTop [2]float64
	StackCount          int
	// Pips is where a pip count is printed beside the diagram shown: left
	// or right of the field, or in its numbering row at the bar.
	Pips [2]float64
}

// ErrHints is the refusal of hints that do not hold together.
var ErrHints = errors.New("structure: hints refused")

func set(p [2]float64) bool { return p != [2]float64{} }

func inUnit(p [2]float64) bool { return p[0] >= 0 && p[0] <= 1 && p[1] >= 0 && p[1] <= 1 }

// Validate reports the first fault of the hints.
func (h *Hints) Validate() error {
	bad := func(f string, a ...any) error { return fmt.Errorf("%w: %s", ErrHints, fmt.Sprintf(f, a...)) }
	if h.Page < 0 || h.Page >= MaxPages {
		return bad("page %d", h.Page+1)
	}
	f := h.Field
	if f != [4]float64{} && (!inUnit([2]float64{f[0], f[1]}) || !inUnit([2]float64{f[2], f[3]}) || f[2] <= f[0] || f[3] <= f[1]) {
		return bad("the field %v is not a rectangle of the page", f)
	}
	for _, p := range [][2]float64{h.Bottom, h.Top, h.StackBase, h.StackTop, h.Pips} {
		if !inUnit(p) {
			return bad("the place %v is off the page", p)
		}
	}
	if h.Home != "" && h.Home != "left" && h.Home != "right" {
		return bad("home %q, want left or right", h.Home)
	}
	if h.Home != "" && (!set(h.Bottom) || !set(h.Top)) {
		return bad("the side of the home board needs a checker of each player")
	}
	if set(h.Bottom) != set(h.Top) {
		return bad("a checker of each player, or none")
	}
	stack := set(h.StackBase) || set(h.StackTop) || h.StackCount != 0
	if stack && (!set(h.StackBase) || !set(h.StackTop) || h.StackCount < 2 || h.StackCount > 15) {
		return bad("a stack needs its lowest and highest checker and its count, 2 to 15")
	}
	if (stack || set(h.Pips)) && h.Field == [4]float64{} {
		return bad("a stack or a pip count is placed against the field: show the field")
	}
	return nil
}

// calibration is the hints measured on their page, in the reader's units.
type calibration struct {
	// tpl is the frame of the diagram shown, as fractions of its
	// component's box, and the box's size in inches; nil without a field.
	tpl *fieldTemplate
	// grey are the two checkers' greys, bottom player then top player.
	grey    [2]float64
	hasGrey bool
	side    byte    // 'L' or 'R', the bottom player's home; 0 when not shown
	step    float64 // stacking step in point widths; 0 when not shown
	pipSide byte    // 'G', 'D' or 'B'; 0 when not shown
}

// fieldTemplate is the frame of a diagram a person showed.
type fieldTemplate struct {
	a, b, c, d, y0, y1 float64 // fractions of the component's box
	w, h               float64 // the component's box, in inches
}

// fits is a component box (pixels at dpi) of the template's size, to 8 %.
func (t *fieldTemplate) fits(bb box, dpi float64) bool {
	w, h := float64(bb.w())/dpi, float64(bb.y1-bb.y0)/dpi
	return math.Abs(w-t.w) <= 0.08*t.w && math.Abs(h-t.h) <= 0.08*t.h
}

// frameIn is the template's frame in an ink box of w×h pixels.
func (t *fieldTemplate) frameIn(w, h int) frame {
	fw, fh := float64(w), float64(h)
	return frame{trunc(t.a * fw), trunc(t.b * fw), trunc(t.c * fw), trunc(t.d * fw), trunc(t.y0 * fh), trunc(t.y1 * fh)}
}

// home0 is the corner of class 0's home under the hints, "" when not shown.
func (c *calibration) home0(cl classes) string {
	if c == nil || c.side == 0 || !c.hasGrey {
		return ""
	}
	row := "B"
	if cl.of(c.grey[0]) == cl.of(c.grey[1]) {
		return ""
	}
	if cl.of(c.grey[0]) != 0 {
		row = "T"
	}
	return row + string(c.side)
}

// calibrate measures the hints on their page.
func calibrate(pages Pages, h *Hints) (*calibration, error) {
	if h == nil {
		return nil, nil
	}
	if err := h.Validate(); err != nil {
		return nil, err
	}
	if h.Page >= pages.Len() {
		return nil, fmt.Errorf("%w: page %d, the document has %d", ErrHints, h.Page+1, pages.Len())
	}
	g, pg, err := loadPage(pages, h.Page)
	if err != nil {
		return nil, fmt.Errorf("%w: page %d: %w", ErrHints, h.Page+1, err)
	}
	W, H := float64(g.w), float64(g.h)
	px := func(p [2]float64) (float64, float64) { return p[0] * W, p[1] * H }
	cal := &calibration{}
	switch h.Home {
	case "left":
		cal.side = 'L'
	case "right":
		cal.side = 'R'
	}
	pw := 0.0
	if f := h.Field; f != [4]float64{} {
		fx0, fy0, fx1, fy1 := f[0]*W, f[1]*H, f[2]*W, f[3]*H
		pw = (fx1 - fx0) / 13
		cx, cy := (fx0+fx1)/2, (fy0+fy1)/2
		for _, z := range locate(g, pg.DPI, nil) {
			b := z.bbox
			if cx < float64(b.x0) || cx > float64(b.x1) || cy < float64(b.y0) || cy > float64(b.y1) {
				continue
			}
			bw, bh := float64(b.w()), float64(b.y1-b.y0)
			fr := func(v, o, s float64) float64 { return math.Min(math.Max((v-o)/s, 0), 1) }
			a, d := fr(fx0, float64(b.x0), bw), fr(fx1, float64(b.x0), bw)
			// The bar is taken a point wide, in the middle: twelve points and
			// a bar make the field's width.
			p := (d - a) / 13
			cal.tpl = &fieldTemplate{a: a, b: a + 6*p, c: a + 7*p, d: d,
				y0: fr(fy0, float64(b.y0), bh), y1: fr(fy1, float64(b.y0), bh), w: bw / pg.DPI, h: bh / pg.DPI}
			break
		}
		if cal.tpl == nil {
			return nil, fmt.Errorf("%w: no drawing found around the field shown on page %d", ErrHints, h.Page+1)
		}
		if x, y := px(h.Pips); set(h.Pips) {
			switch {
			case x < fx0:
				cal.pipSide = 'G'
			case x > fx1:
				cal.pipSide = 'D'
			case y < fy0 || y > fy1:
				cal.pipSide = 'B'
			default:
				return nil, fmt.Errorf("%w: a pip count is printed outside the field", ErrHints)
			}
		}
		if set(h.StackBase) {
			bx, by := px(h.StackBase)
			tx, ty := px(h.StackTop)
			cal.step = math.Round(math.Hypot(tx-bx, ty-by)/float64(h.StackCount-1)/pw*1000) / 1000
			if cal.step < 0.3 || cal.step > 1.2 {
				return nil, fmt.Errorf("%w: a stacking step of %.2f point widths", ErrHints, cal.step)
			}
		}
	}
	if set(h.Bottom) {
		r := 0.0
		if pw > 0 {
			r = 0.4 * pw
		} else {
			r = 0.06 * pg.DPI
		}
		for k, p := range [][2]float64{h.Bottom, h.Top} {
			x, y := px(p)
			m, _, ok := innerStats(g, trunc(x), trunc(y), r, r)
			if !ok {
				return nil, fmt.Errorf("%w: the checker shown at %v is at the page's edge", ErrHints, p)
			}
			cal.grey[k] = m
		}
		if math.Abs(cal.grey[0]-cal.grey[1]) < 0.15 {
			return nil, fmt.Errorf("%w: the two checkers shown are of one grey (%.2f and %.2f)", ErrHints, cal.grey[0], cal.grey[1])
		}
		cal.hasGrey = true
	}
	return cal, nil
}

func (c *calibration) template() *fieldTemplate {
	if c == nil {
		return nil
	}
	return c.tpl
}

func (c *calibration) seeds() *[2]float64 {
	if c == nil || !c.hasGrey {
		return nil
	}
	return &c.grey
}

func (c *calibration) stackStep() float64 {
	if c == nil {
		return 0
	}
	return c.step
}
