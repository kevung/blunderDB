package jbig2

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
)

var (
	// ErrUnsupported: a valid JBIG2 stream this decoder does not take.
	ErrUnsupported = errors.New("jbig2: unsupported")
	// ErrMalformed: bytes that are not a JBIG2 stream.
	ErrMalformed = errors.New("jbig2: malformed")
	// ErrBudget: the pixels a document may decode in JBIG2 are spent.
	ErrBudget = errors.New("jbig2: pixel budget of the document exhausted")
)

func unsupported(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrUnsupported}, a...)...)
}

func malformed(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrMalformed}, a...)...)
}

// Info is what the segment headers of a stream say.
type Info struct {
	Width, Height int
	// Segments counts the segments read, Regions the region segments;
	// Symbols the new symbols the dictionaries announce, Instances the
	// symbols the text regions announce they place.
	Segments, Regions, Symbols, Instances int
}

// Budget bounds the pixels a document decodes in JBIG2: its page and
// regions, each symbol of its dictionaries and each symbol its text regions
// place. The zero value allows nothing; a nil *Budget allows everything.
type Budget struct{ Left int64 }

// spend takes n pixels from the budget, which decoders running at once on
// one document share; false, the budget untouched, when fewer are left.
func (b *Budget) spend(n int64) bool {
	for {
		left := atomic.LoadInt64(&b.Left)
		if n > left {
			return false
		}
		if atomic.CompareAndSwapInt64(&b.Left, left, left-n) {
			return true
		}
	}
}

// Page is a decoded page: rows of Stride bytes, the most significant bit
// first, a 1 bit black.
type Page struct {
	Width, Height, Stride int
	Data                  []byte
}

// Decode parses the stream of a PDF's JBIG2Decode filter (data, with the
// segments of its JBIG2Globals in globals, nil when it has none), spends the
// pixels of its page and regions from budget, and decodes it, checking ctx
// before each segment and each region. width and height, when positive, are
// the dimensions the image dictionary announces: another page is refused.
func Decode(ctx context.Context, data, globals []byte, width, height int, budget *Budget) (*Page, Info, error) {
	pl, err := parseSafe(globals, data, width, height)
	if err != nil {
		return nil, pl.info, err
	}
	dc := &decoder{ctx: ctx, budget: budget}
	if err := dc.spend(pl.pixels); err != nil {
		return nil, pl.info, err
	}
	m, err := dc.run(pl)
	if err != nil {
		return nil, pl.info, err
	}
	return &Page{Width: m.w, Height: m.h, Stride: m.stride, Data: m.b}, pl.info, nil
}

// Inspect parses the segment headers of a stream and refuses what the
// package doc lists, decoding nothing.
func Inspect(data, globals []byte, width, height int) (Info, error) {
	pl, err := parseSafe(globals, data, width, height)
	return pl.info, err
}

func parseSafe(globals, data []byte, width, height int) (pl *plan, err error) {
	defer func() {
		if e := recover(); e != nil {
			pl, err = &plan{}, malformed("%v", e)
		}
	}()
	return parse(globals, data, width, height)
}

type decoder struct {
	ctx       context.Context
	budget    *Budget
	symbols   int64 // pixels of the symbols decoded, input and exports
	instances int   // symbols placed, aggregations included
	work      int64 // pixels composed since the context was last read
}

func (dc *decoder) check() error {
	if dc.ctx == nil {
		return nil
	}
	return dc.ctx.Err()
}

func (dc *decoder) spend(n int64) error {
	if dc.budget == nil {
		return nil
	}
	if !dc.budget.spend(n) {
		return ErrBudget
	}
	return nil
}

// symbolSize bounds a symbol before it is decoded, and spends its pixels.
func (dc *decoder) symbolSize(w, h int) error {
	if w < 0 || h < 0 || w > maxSide || h > maxSide || int64(w)*int64(h) > MaxPixels {
		return malformed("a symbol of %d×%d pixels", w, h)
	}
	return dc.holdSymbols(int64(max(w*h, minCost)))
}

// holdSymbols counts pixels of symbols a stream holds, and spends them.
func (dc *decoder) holdSymbols(n int64) error {
	if dc.symbols += n; dc.symbols > maxStreamPixels {
		return unsupported("symbols of more than %d pixels", maxStreamPixels)
	}
	return dc.spend(n)
}

// place accounts for n symbols placed, and spends the pixels a composition
// of area pixels costs, before it is done; the context is read once a
// million pixels or so have been composed.
func (dc *decoder) place(n, area int) error {
	if dc.instances += n; dc.instances > maxInstances {
		return unsupported("more than %d symbols placed", maxInstances)
	}
	c := int64(max(area, minCost*n))
	if err := dc.spend(c); err != nil {
		return err
	}
	if dc.work += c; dc.work >= 1<<20 {
		dc.work = 0
		return dc.check()
	}
	return nil
}

func (dc *decoder) run(pl *plan) (m *bitmap, err error) {
	defer func() {
		if e := recover(); e != nil {
			m, err = nil, malformed("%v", e)
		}
	}()
	page := newBitmap(pl.w, pl.h)
	if pl.defpix == 1 {
		page.fill(1)
	}
	for _, s := range pl.segs {
		if err := dc.check(); err != nil {
			return nil, err
		}
		if err := dc.segment(s, page); err != nil {
			return nil, err
		}
	}
	return page, nil
}

func (dc *decoder) segment(s *segment, page *bitmap) error {
	var m *bitmap
	var err error
	op := s.region.op
	switch s.typ {
	case segSymbolDict:
		return dc.decodeSymbolDict(s)
	case segTextIntermediate, segText, segTextLossless:
		p := s.tp
		// The symbols it draws from and its symbol-ID contexts are built for
		// each region: they are spent first, a region placing nothing as
		// much as another, and built only when it places something.
		if err := dc.spend(int64(minCost)*int64(exports(s)) + 2<<p.idLen); err != nil {
			return err
		}
		if p.ninst == 0 {
			m = newBitmap(p.w, p.h)
			if p.defpix == 1 {
				m.fill(1)
			}
			break
		}
		for _, t := range s.refs {
			if t.typ == segSymbolDict {
				p.syms = append(p.syms, t.exported...)
			}
		}
		d := newMQ(s.data)
		m, err = dc.decodeText(d, newIA(p.idLen), make(contexts, refineCX), &p)
	case segGenericIntermed, segGeneric, segGenericLossless:
		if s.gp.mmr {
			m = decodeMMR(s.data, s.gp.w, s.gp.h)
		} else {
			m, err = decodeGeneric(newMQ(s.data), make(contexts, genericCX[s.gp.template]), s.gp, dc.check)
		}
	default: // refinement
		p := s.rp
		if len(s.refs) == 1 {
			p.ref = s.refs[0].result
			if p.ref == nil {
				return malformed("refinement segment %d of a region not decoded", s.num)
			}
		} else {
			p.ref = page.crop(s.region.x, s.region.y, p.w, p.h)
			op = opREPLACE
		}
		m, err = decodeRefine(newMQ(s.data), make(contexts, refineCX), p, dc.check)
	}
	if err != nil {
		return err
	}
	switch s.typ {
	case segTextIntermediate, segGenericIntermed, segRefineIntermediate:
		s.result = m
	default:
		page.compose(m, s.region.x, s.region.y, op)
	}
	return nil
}
