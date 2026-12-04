// Package structure reads the backgammon diagrams of page images by their
// structure, not by a style: two rows of twelve points cut by a bar, and
// checkers that are discs of two classes stacked from a point's base. A
// document draws all its diagrams the same way, so the reader learns its
// style from the document itself, in two passes, and keeps nothing from one
// document to the next:
//
//  1. Profile: the checker's ellipse and stacking step, learned on the holes
//     of the light checkers of the first diagrams found (at least 30).
//  2. Reading: every page is normalised (divided by its paper), its large
//     components of ink straightened and framed (two halves, a bar, points
//     proven at their mid-height), and each column followed slot by slot.
//  3. Relevé: the two checker classes, the printed numbering, where the pip
//     counts are printed and the direction of play are learned over all the
//     diagrams, then each diagram is judged.
//
// The printed pip counts come from the text layer and from the image
// itself (numbers.go): numbers standing alone around a diagram are read
// figure by figure — against the document's own numbering, labelled by its
// shape, eight embedded typefaces, then the figures read elsewhere in the
// document — and a number is read only when every figure is clear; the two
// places where the document prints its pips are learned by a vote over the
// diagrams read with fifteen checkers a side. No figure is chosen after a
// diagram's pips, and nothing is kept from one document to the next. When
// the text and the image give different pips, neither is taken and the
// disagreement is a named doubt.
//
// A diagram is sure only when the pip counts printed beside it agree with
// both sides of the reading, no side has more than fifteen checkers and
// nothing is in doubt. The printed pips may also fix the height of one
// ambiguous stack, and the reading is then sure only if that side reaches
// fifteen checkers, a second equation the pips did not give. The checkers
// borne off are counted in the tray when the document draws them there as
// bars: a side's drawn and tray checkers make fifteen, or the gap is a named
// doubt. A fifteen that rests on the tray makes the diagram complete only
// when printed pips agree with the board; otherwise the tray's count is a
// named doubt, so a stray shape in a tray never completes an entry alone.
// With no tray read they are taken as fifteen less those drawn, and
// the direction of play when no pips confirm it is a supposition: both are
// named doubts. A document whose two checker classes are both lighter than
// mid-grey draws no filled checker: its checkers are read as letters X and O
// (letters.go), a diagram where none is read uncertain with that cause.
//
// The context — cube, dice, player on roll, score — is read apart
// (context.go, Diagram.Context), a field certified only by a cross-check: a
// cube's value read in its square or in the text, coherent with its place;
// dice counted in the image and confirmed by the text, their colour and their
// half of the board telling the same player on roll; a score panel whose
// scores the printed pips assign. A cube not found is not centred, and what is
// drawn or printed and not certified is a named doubt, never invented.
//
// Pages and text come from the caller: an image per page (grey or colour,
// 150 to 300 dpi) and, when the document has one, its text layer as words
// with their boxes in the image's pixels; a page the caller cannot give is
// passed over with its reason (Page.Unread, Result.Unread). Images are bounded (MaxPixels) and
// never kept: a page is decoded, read and dropped, twice (once per pass).
package structure

import (
	"context"
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/capture"
	"github.com/kevung/blunderdb/pkg/blunderdb/document/internal/trace"
)

// MaxPixels bounds one page image: a letter page at 300 dpi is 8.4 million
// pixels; twelve times as many is not a page.
const MaxPixels = 100_000_000

// MaxPages bounds a document.
const MaxPages = 10_000

// minLearned is how many diagrams the checker's shape is learned on.
const minLearned = 30

// ErrNoDiagram is the refusal of a document in which no diagram was found.
var ErrNoDiagram = errors.New("structure: no backgammon diagram was found in the pages")

// ErrNoCheckerShape is the refusal of a document whose diagrams show too few
// light checkers to learn their shape.
var ErrNoCheckerShape = errors.New("structure: too few light checkers to learn how the document draws them")

// ErrPage is the refusal of a page the reader does not take.
var ErrPage = errors.New("structure: page refused")

// ErrNoPage is the refusal of a document none of whose pages could be read.
var ErrNoPage = errors.New("structure: no page of the document could be read")

// errUnread marks a page passed over (Page.Unread).
var errUnread = errors.New("structure: page passed over")

// inspectSources, set by the measure only, sees the diagrams judged with the
// text layer's pips alone and with the image's alone, beside the reading.
var inspectSources func(text, image, both []Diagram)

// Word is a word of a page's text layer, its box in the page image's pixels.
type Word struct {
	X0, Y0, X1, Y1 float64
	Text           string
}

// Page is one page of a document.
type Page struct {
	Image image.Image
	// DPI is the image's resolution; a diagram is at least 0.8 inch wide.
	DPI   float64
	Words []Word
	// Unread, when set, says why the page has no image to read: the reader
	// passes over it and reads the others.
	Unread error
}

// Pages are a document's pages, in order. Page may be called more than once
// for one page: the reader reads the document twice and keeps no image.
type Pages interface {
	Len() int
	Page(i int) (Page, error)
}

// State is how far a diagram's checkers can be trusted; the context has its
// own certainty (Context.Read), and a context doubt holds the state to verify.
type State int

const (
	ToVerify State = iota
	// Confirmed — the printed pip counts confirm the checkers and nothing
	// drawn (cube off the centre, dice) is left unread.
	Confirmed
	Uncertain
)

// Figure is a stack topped by a checker bearing a figure: its point (the
// doubt's numbering), the figure's shape and the checkers drawn.
type Figure struct {
	Point int    `json:"point"`
	Shape string `json:"shape"`
	Drawn int    `json:"drawn"`
	// Read is the height the figure states, read with the document's
	// figures; 0 when it is not read.
	Read int `json:"read,omitempty"`
}

// Diagram is the reading of one diagram.
type Diagram struct {
	Page     int             // index of the page, from 0
	Rect     image.Rectangle // where the diagram lies on its page, in pixels
	PageSize [2]int          // the page image's width and height
	// Board is the XGID board (26 characters): the player whose home is in
	// the bottom row is the upper-case one. Empty when the reading is not a
	// position.
	Board    string
	State    State
	Doubts   []capture.Doubt
	Families []string // the named causes, to verify diagrams by family
	// Figures are the stacks topped by a checker bearing a figure, whether
	// the printed pips solved their height or not: where a figure's shape
	// and the height it stands for are measured.
	Figures []Figure
	// CubeShape is the face of the one cube drawn, read or not: where a
	// cube's shape and the value it stands for are measured.
	CubeShape string
	Checkers  [2]int  // checkers drawn, bottom player then top player
	Pips      [2]int  // pips read, bottom then top
	Printed   *[2]int // pips printed, the upper number then the lower one
	// TextPips and ImagePips are the printed pips as the text layer and the
	// image give them; Printed is the one taken, nil when they disagree.
	TextPips, ImagePips *[2]int
	// Complete is fifteen checkers a side read with no doubt: not a state,
	// kept as information.
	Complete bool
	// pipVoter is a diagram whose checkers drawn were read with no doubt,
	// fifteen a side with those counted in its trays. A borne-off checker
	// counts no pip, so a stray mark miscounted in a tray leaves the pip
	// count whole: unlike Complete, which a tray holds back until printed
	// pips confirm it, such a diagram votes where pips are printed
	// (learnPipSlots).
	pipVoter bool
	// CheckersSure is a reading whose checkers would be sure; only a cube
	// or dice drawn and not read hold it to verify.
	CheckersSure bool
	// Context is the cube, dice, player on roll and score as the diagram
	// prints them, each given only when read (readContext).
	Context Context
	// Numbered is the corner of point 1 ("BL"…) by the numbering this
	// diagram prints, read on its own; "" when it does not say.
	Numbered string
}

// NoPipsReason is the reason of the "pips" doubt of a diagram next to which
// no pip count was found — absent, as against printed and disagreeing.
const NoPipsReason = "no printed pip count was found next to the diagram"

// AssumedDirectionReason is the reason of the "orientation" doubt of a
// document whose direction of play no printed pips voted for.
const AssumedDirectionReason = "the direction of play is assumed (no printed pips confirm it): checkers taken to move toward the side with the fewer pips"

// Profile is what the reader learned of the document.
type Profile struct {
	Rx, Ry, Step   float64 // checker half axes and stacking step, in point widths
	LearnedOn      int     // diagrams the checker was learned on
	Classes        [2]float64
	HomeSide       byte // 'L' or 'R': side of the bottom player's home
	BottomIsDark   bool
	DirectionVoted bool   // false: assumed from the fewer pips
	DirectionShown bool   // given by a person (Hints), not learned
	Numbering      string // corner of point 1 per the printed numbering ("BL"…), or ""
	PipPlace       byte   // 'G' left, 'D' right, 'L' tagged "pips", 'B' at the bar, or 0
	// PipsInImage: the two places where the document prints its pip counts
	// were learned on its images, and the pips are read there.
	PipsInImage bool
}

// Result is the reading of a document.
type Result struct {
	Profile  Profile
	Diagrams []Diagram
	Rejected int // components shaped or framed unlike a diagram
	// Unread are the pages passed over, each with its reason (Page.Unread).
	Unread []PageError
	// Read is the number of pages read, from the first: less than the
	// document's when the context was cancelled after a diagram was found,
	// and Diagrams are then those of the pages read, the style, figures and
	// direction of play learned on them alone.
	Read int
}

// PageError is a page the reader passed over.
type PageError struct {
	Page int // from 0
	Err  error
}

// cancelled reports an error that is a context's cancellation, raised while
// a page was decoded.
func cancelled(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// inspectReading, set by the measure only, sees each raw reading.
var inspectReading func(*boardReading)

func image2Rect(b box) image.Rectangle { return image.Rect(b.x0, b.y0, b.x1, b.y1) }

func loadPage(pages Pages, i int) (*raster, Page, error) {
	g, pg, _, err := loadPageTimed(pages, i)
	return g, pg, err
}

// loadPageTimed is loadPage also giving how long the page took to compose
// and to normalise, for the trace.
func loadPageTimed(pages Pages, i int) (*raster, Page, [2]time.Duration, error) {
	var took [2]time.Duration
	t0 := time.Now()
	pg, err := pages.Page(i)
	took[0] = time.Since(t0)
	if err != nil {
		return nil, pg, took, err
	}
	if pg.Unread != nil {
		return nil, pg, took, errUnread
	}
	if pg.Image == nil {
		return nil, pg, took, fmt.Errorf("%w: page %d has no image", ErrPage, i+1)
	}
	b := pg.Image.Bounds()
	if b.Dx() < 32 || b.Dy() < 32 || b.Dx()*b.Dy() > MaxPixels || b.Dx() > 40_000 || b.Dy() > 40_000 {
		return nil, pg, took, fmt.Errorf("%w: page %d is %d×%d pixels", ErrPage, i+1, b.Dx(), b.Dy())
	}
	if pg.DPI < 50 || pg.DPI > 1200 {
		return nil, pg, took, fmt.Errorf("%w: page %d at %.0f dpi, want 50 to 1200", ErrPage, i+1, pg.DPI)
	}
	t1 := time.Now()
	g := normalize(fromImage(pg.Image))
	took[1] = time.Since(t1)
	return g, pg, took, nil
}

func diagramsOf(g *raster, dpi float64, tpl *fieldTemplate) ([]zone, int) {
	var ok []zone
	rejected := 0
	for _, z := range locate(g, dpi, tpl) {
		if z.reject == "" {
			ok = append(ok, z)
		} else {
			rejected++
		}
	}
	return readingOrder(ok, g.w), rejected
}

// readPage is what reading a page keeps of it: its diagrams' zones, the
// figures printed in each, and the page's size.
type readPage struct {
	pg       Page
	zs       []zone
	rejected int
	numbers  [][]printedNumber
	captions [][][]captionWord
	w, h     int
	// boards are the zones' checkers, read once the document's geometry
	// is learned (readBoards); nil before.
	boards []boardReading
	// holes are each zone's checker holes, kept once the checker is
	// learned on the page: a page taken back from a cache has no ink left
	// to find them in.
	holes [][]hole
	// geo is the geometry the boards of a page taken back from a cache
	// were read with; cached says it was taken back.
	geo    *geometry
	cached bool
}

// findHoles finds the checker holes of each zone, unless they are known.
func (rp *readPage) findHoles() {
	if rp.holes != nil {
		return
	}
	rp.holes = make([][]hole, len(rp.zs))
	for k, z := range rp.zs {
		rp.holes[k] = holes(z.ink, z.frame)
	}
}

// readings appends to rds the readings of the page's boards, page i, each
// with what its zone and the page found around it.
func (rp *readPage) readings(i int, rds []*boardReading) []*boardReading {
	for k, z := range rp.zs {
		rd := rp.boards[k]
		rd.digits, rd.cubes, rd.dice, rd.field, rd.trays = z.digits, z.cubes, z.dice, z.field, z.trays
		rd.marks, rd.money = z.marks, z.money
		rd.page, rd.bbox, rd.pageW, rd.pageH = i, z.bbox, rp.w, rp.h
		rd.numbers = rp.numbers[k]
		if k < len(rp.captions) {
			rd.captions = rp.captions[k]
		}
		rds = append(rds, &rd)
		if inspectReading != nil {
			inspectReading(&rd)
		}
	}
	return rds
}

// readPageAt loads page i and reads its zones; an unread page is returned
// with pg.Unread set and no error.
func readPageAt(pages Pages, i int, cal *calibration, cache PageCache) (*readPage, error) {
	if rp := loadCachedPage(cache, i); rp != nil {
		trace.Event("page", map[string]any{"page": i + 1, "cached": true})
		return rp, nil
	}
	g, pg, took, err := loadPageTimed(pages, i)
	if errors.Is(err, errUnread) {
		trace.Event("page", map[string]any{"page": i + 1, "scan": took[0], "unread": true})
		return &readPage{pg: pg}, nil
	}
	if err != nil {
		return nil, err
	}
	pg.Image = nil
	rp := &readPage{pg: pg, w: g.w, h: g.h}
	t0 := time.Now()
	rp.zs, rp.rejected = diagramsOf(g, pg.DPI, cal.template())
	t1 := time.Now()
	for _, z := range rp.zs {
		rp.numbers = append(rp.numbers, extractNumbers(g, z.bbox))
		if len(pg.Words) == 0 {
			rp.captions = append(rp.captions, extractCaptions(g, z.bbox))
		}
	}
	if trace.On() {
		trace.Event("page", map[string]any{"page": i + 1, "scan": took[0], "normalize": took[1],
			"locate": t1.Sub(t0), "figures": time.Since(t1), "zones": len(rp.zs), "w": g.w, "h": g.h})
	}
	return rp, nil
}

// Read reads every diagram of the pages, in the document's order.
func Read(ctx context.Context, pages Pages) (*Result, error) {
	return ReadProgress(ctx, pages, nil)
}

// ReadProgress is Read reporting, after each page read, how many pages are
// done (never decreasing, the pages the style is learned on included) and how
// many diagrams were found so far. onPage may be nil.
func ReadProgress(ctx context.Context, pages Pages, onPage func(done, diagrams int)) (*Result, error) {
	return ReadHinted(ctx, pages, nil, onPage)
}

// ReadHinted is ReadProgress under the hints a person gave (nil for none):
// they stand for the style learned from the document where they say
// something, and Result.Profile.Hinted names what they set.
//
// A cancelled context stops the reading at the next page; what was read is
// returned (Result.Read) when it holds a diagram, the context's error
// otherwise.
func ReadHinted(ctx context.Context, pages Pages, hints *Hints, onPage func(done, diagrams int)) (*Result, error) {
	return ReadParallel(ctx, pages, hints, onPage, nil, 1)
}

// finishSteps counts the steps of the end of a reading for its onFinish:
// numbersPasses per diagram while the figures are learned, one per diagram
// while the contexts are read.
type finishSteps struct {
	done, total, diagrams int
	on                    func(done, total, diagrams int)
}

func startFinish(on func(done, total, diagrams int), diagrams int) *finishSteps {
	f := &finishSteps{total: (numbersPasses + 1) * diagrams, diagrams: diagrams, on: on}
	if on != nil {
		on(0, f.total, diagrams)
	}
	return f
}

func (f *finishSteps) step() {
	f.done++
	if f.on != nil {
		f.on(f.done, f.total, f.diagrams)
	}
}

// end reports the last step, should a diagram have given no context.
func (f *finishSteps) end() {
	if f.on != nil && f.done < f.total {
		f.done = f.total
		f.on(f.done, f.total, f.diagrams)
	}
}

// readContexts reads each diagram's context, in the words of its page or,
// without a text layer, those read in its captions; step after each.
func readContexts(rds []*boardReading, ds []Diagram, words, text map[int][]Word, prof Profile, step func()) {
	envs := contextEnvs(rds)
	for i := range ds {
		ws := words[rds[i].page]
		if ws == nil {
			ws = text[rds[i].page]
		}
		ds[i].Numbered = rds[i].numbered
		readContext(rds[i], &ds[i], ws, prof, envs[i])
		step()
	}
}

// ReadParallel is ReadHinted reading up to workers pages at once when the
// pages can be forked (Forker): the result, the progress reported and what
// a cancellation keeps are the same whatever their number, the pages being
// read ahead and taken in order. Each worker holds a page's images and
// rasters while it reads it: workers bounds that memory.
//
// onFinish, when not nil, is told how far the end of the reading is, once
// every page is read: done steps of total, from 0, the figures of the whole
// document learned and every diagram's context read, of the diagrams
// found.
func ReadParallel(ctx context.Context, pages Pages, hints *Hints, onPage func(done, diagrams int), onFinish func(done, total, diagrams int), workers int) (*Result, error) {
	return readPages(ctx, pages, hints, onPage, onFinish, workers, nil, nil)
}

func readPages(ctx context.Context, pages Pages, hints *Hints, onPage func(done, diagrams int), onFinish func(done, total, diagrams int), workers int, cache PageCache, onPartial func(*Result)) (*Result, error) {
	n := pages.Len()
	reached := 0
	report := func(done, diagrams int) {
		if onPage != nil && done > reached {
			reached = done
			onPage(done, diagrams)
		}
	}
	if n > MaxPages {
		return nil, fmt.Errorf("%w: %d pages, at most %d", ErrPage, n, MaxPages)
	}
	if n > 0 && hints != nil && hints.Page >= n {
		return nil, fmt.Errorf("%w: page %d, the document has %d", ErrHints, hints.Page+1, n)
	}
	cal, err := calibrate(pages, hints)
	if err != nil {
		return nil, err
	}
	src := lookahead(ctx, pages, cal, workers, cache)
	defer src.stop()
	var samples [][]hole
	unread, firstUnread := 0, error(nil)
	var ps []float64
	// The shape is learned on diagrams whose frame is drawn plainly; those
	// framed by inference only stand in when the document has none.
	var inferred [][]hole
	var ips []float64
	// The pages the shape is learned on are kept as read, so that the
	// second pass decodes no page twice: what it needs of a page is its
	// zones and the figures printed in them, never the page's raster.
	memo := map[int]*readPage{}
	// limit is the number of pages the reading covers: the cancellation
	// stops it at the first page not yet decoded.
	limit := n
	var stopped error
	for i := 0; i < n && len(samples) < minLearned; i++ {
		if err := ctx.Err(); err != nil {
			limit, stopped = i, err
			break
		}
		rp, err := src.page(i)
		if err != nil {
			if cancelled(err) {
				limit, stopped = i, err
				break
			}
			return nil, err
		}
		if rp.cached && len(rp.zs) > 0 && rp.holes == nil {
			// Stored by a reading that learned the checker elsewhere: its
			// ink is needed, and only the page has it.
			if rp, err = readPageAt(pages, i, cal, nil); err != nil {
				if cancelled(err) {
					limit, stopped = i, err
					break
				}
				return nil, err
			}
		}
		memo[i] = rp
		report(i+1, len(samples)+len(rp.zs))
		if rp.pg.Unread != nil {
			if unread++; firstUnread == nil {
				firstUnread = fmt.Errorf("page %d: %w", i+1, rp.pg.Unread)
			}
			continue
		}
		rp.findHoles()
		for k, z := range rp.zs {
			if z.inferred {
				inferred = append(inferred, rp.holes[k])
				ips = append(ips, z.frame.pointWidth())
				continue
			}
			samples = append(samples, rp.holes[k])
			ps = append(ps, z.frame.pointWidth())
		}
	}
	if len(samples) == 0 {
		samples, ps = inferred, ips
	}
	if len(samples) == 0 {
		if stopped != nil {
			return nil, stopped
		}
		if n > 0 && unread == n {
			return nil, fmt.Errorf("%w: %w", ErrNoPage, firstUnread)
		}
		return nil, ErrNoDiagram
	}
	trace.Event("learned", map[string]any{"samples": len(samples)})
	geo, ok := estimateGeometry(samples, ps, cal.stackStep())
	if !ok {
		return nil, ErrNoCheckerShape
	}
	src.learned(geo, memo)
	live := startLive(onPartial, geo, cal, workers)
	res := &Result{Profile: Profile{Rx: geo.rx, Ry: geo.ry, Step: geo.step, LearnedOn: geo.learnedOn}}
	var rds []*boardReading
	words := map[int][]Word{}
	for i := 0; i < limit; i++ {
		rp := memo[i]
		delete(memo, i)
		if rp == nil {
			// A page the learning already decoded is kept even after a
			// cancellation: reading it costs no decoding.
			if ctx.Err() != nil {
				limit = i
				break
			}
			var err error
			if rp, err = src.page(i); err != nil {
				if cancelled(err) {
					limit = i
					break
				}
				return nil, err
			}
		}
		if rp.cached && rp.geo != nil && *rp.geo != geo {
			// Its boards were read under another geometry: only the page
			// can read them under this one.
			var err error
			if rp, err = readPageAt(pages, i, cal, nil); err != nil {
				if cancelled(err) {
					limit = i
					break
				}
				return nil, err
			}
		}
		if rp.pg.Unread != nil {
			res.Unread = append(res.Unread, PageError{i, rp.pg.Unread})
			live.unread(i, rp.pg.Unread)
			continue
		}
		res.Rejected += rp.rejected
		rp.readBoards(geo, i)
		storePage(cache, i, rp, geo)
		live.add(i, rp, geo)
		rds = rp.readings(i, rds)
		if len(rp.zs) > 0 && len(rp.pg.Words) > 0 {
			words[i] = rp.pg.Words
		}
		report(i+1, len(rds))
		live.offer(i + 1)
	}
	trace.Event("pages", map[string]any{"read": limit, "diagrams": len(rds)})
	live.close()
	ds, prof := assembleDocument(rds, words, geo, cal, workers, startFinish(onFinish, len(rds)), true)
	res.Profile, res.Diagrams, res.Read = prof, ds, limit
	return res, nil
}

// assembleDocument reads what the whole document teaches — its figures, the places
// of its pip counts, the colours of its checkers, its direction of play —
// on the readings rds, then each diagram's pips and context under it. The
// readings are consumed: a reading assembled once is not assembled again.
// fin counts the steps; inspect calls the test hook on the sources.
func assembleDocument(rds []*boardReading, words map[int][]Word, geo geometry, cal *calibration, workers int, fin *finishSteps, inspect bool) ([]Diagram, Profile) {
	// A document drawing no filled checker may draw letters: read, they
	// stand for its discs.
	readLetterDocument(rds)
	// The pips printed in the image: the document's figures read, then the
	// two places of its pip counts learned on the readings judged without
	// any printed pips, under the direction of play that gathers the most
	// voters, then read beside each diagram.
	all := make([][]printedNumber, len(rds))
	for i, rd := range rds {
		all[i] = rd.numbers
	}
	digits := readNumbers(all, workers, fin.step)
	slots := pipSlotsOf(rds, all, cal)
	trace.Event("corners", nil)
	stretch := 1.0
	if geo.rx > 0.03 && geo.ry > 0.03 {
		stretch = (geo.rx - 0.03) / (geo.ry - 0.03)
	}
	keepSquares(rds, stretch)
	img := make([]*[2]int, len(rds))
	for i, rd := range rds {
		img[i] = imagePips(rd.numbers, rd.bbox, slots)
		readStackFigures(rd, digits)
		rd.cubeFigs = cubeFigures(rd)
		// A value printed light on a filled cube is read with the
		// document's figures, never learned from.
		for _, s := range rd.cubes {
			if s.light != nil {
				n := *s.light
				n.val = readLight(digits, &n)
				rd.cubeFigs = append(rd.cubeFigs, n)
			}
		}
		rd.cubes, rd.offMarks = offMarks(rd)
		rd.numbers = nil
	}
	trace.Event("figures", nil)
	ds, prof := releve(rds, words, img, "", cal)
	// A page without a text layer gives the words read in its captions,
	// to the context only: the pips are read in the image.
	captions := map[int][][][]captionWord{}
	for _, rd := range rds {
		if rd.captions != nil {
			captions[rd.page] = append(captions[rd.page], rd.captions)
			rd.captions = nil
		}
	}
	text := map[int][]Word{}
	for pg, ls := range captions {
		text[pg] = captionWords(ls, captionFigures(digits))
	}
	readContexts(rds, ds, words, text, prof, fin.step)
	fin.end()
	missingCubes(rds, ds)
	trace.Event("assembled", nil)
	if inspect && inspectSources != nil {
		text, _ := releve(rds, words, nil, "", cal)
		image, _ := releve(rds, nil, img, "", cal)
		inspectSources(text, image, ds)
	}
	prof.PipsInImage = slots != nil
	prof.Rx, prof.Ry, prof.Step, prof.LearnedOn = geo.rx, geo.ry, geo.step, geo.learnedOn
	return ds, prof
}
