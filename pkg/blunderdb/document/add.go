package document

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"

	"github.com/kevung/blunderdb/pkg/blunderdb/capture"
	"github.com/kevung/blunderdb/pkg/blunderdb/document/structure"
)

// ErrAlreadyRead is the refusal of a zone whose diagram the Relevé already
// holds; it matches ErrInvalid.
var ErrAlreadyRead = fmt.Errorf("document: the diagram shown is already an entry: %w", ErrInvalid)

// addMargin widens the zone a person drew, as a fraction of its size: a
// frame drawn tight to the ink is not cut.
const addMargin = 0.05

// NotReadReason is the doubt of a zone a person showed where the reader
// finds no diagram (one drawn over, annotated, cut): the entry is kept with
// no position, for the person to set its checkers by hand.
const NotReadReason = "the zone shown is not read: set the checkers by hand"

// OrientationReadAloneReason is the doubt of a diagram added by hand whose
// reading, alone, did not find the document's direction of play: its
// checkers are then to be checked.
const OrientationReadAloneReason = "read alone, the diagram does not show the document's direction of play"

// AddDiagram reads the diagram a person showed in the zone rect of the given
// page (from 1) of the document at path — one the reading of the whole
// document missed — with the same reader, and inserts it in the Relevé at
// its place in the document. It returns the rank of the new entry; the
// entries after it move down by one. The entry is never verified: a person
// compares it as any other. A zone where the reader finds no diagram is
// still an entry, with no position and the doubt NotReadReason: the person
// who showed it saw a diagram there, and setting its checkers by hand is
// shorter than leaving it out.
func AddDiagram(ctx context.Context, r *Releve, path string, page int, rect Rect) (int, error) {
	if rect.W <= 0 || rect.H <= 0 || rect.X < 0 || rect.Y < 0 || rect.X+rect.W > 1.0001 || rect.Y+rect.H > 1.0001 {
		return 0, fmt.Errorf("%w: rect %+v", ErrInvalid, rect)
	}
	for _, e := range r.Entries {
		if e.Page == page && e.Rect != nil && overlaps(*e.Rect, rect) {
			return 0, fmt.Errorf("%w: rank %d", ErrAlreadyRead, e.Rank)
		}
	}
	pg, err := pageScan(ctx, path, page)
	if err != nil {
		return 0, err
	}
	b := pg.Image.Bounds()
	mx, my := addMargin*rect.W, addMargin*rect.H
	src := image.Rect(
		b.Min.X+int((rect.X-mx)*float64(b.Dx())), b.Min.Y+int((rect.Y-my)*float64(b.Dy())),
		b.Min.X+int((rect.X+rect.W+mx)*float64(b.Dx())+0.5), b.Min.Y+int((rect.Y+rect.H+my)*float64(b.Dy())+0.5),
	).Intersect(b)
	if src.Dx() < 32 || src.Dy() < 32 {
		return 0, fmt.Errorf("%w: rect %+v is too small", ErrInvalid, rect)
	}
	d, ok, err := readZone(ctx, pg, src, rect)
	if err != nil {
		return 0, err
	}
	if !ok {
		shown := rect
		return insertEntry(r, Entry{Page: page, Checkers: Uncertain, Context: ContextDefault, Rect: &shown,
			Doubts: []capture.Doubt{{Field: "checkers", Reason: NotReadReason}}})
	}
	homeAgrees := true
	if p := r.Document.Profile; p != nil {
		alone := structureProfile(d.profile)
		homeAgrees = p.Home == "" || p.Home == alone.Home
		if p.Bottom != "" && p.Bottom != alone.Bottom {
			d.Diagram = swapColours(d.Diagram)
		}
	}
	e := structureEntry(d.Diagram, 0, r.Document.Defaults)
	e.Page = page
	if e.Rect != nil {
		for _, x := range r.Entries {
			if x.Page == page && x.Rect != nil && overlaps(*x.Rect, *e.Rect) {
				return 0, fmt.Errorf("%w: rank %d", ErrAlreadyRead, x.Rank)
			}
		}
	}
	if !homeAgrees {
		e.Doubts = append(e.Doubts, capture.Doubt{Field: "orientation", Reason: OrientationReadAloneReason})
		e.Checkers = Uncertain
		e.Complete = false
	}
	return insertEntry(r, e)
}

// insertEntry puts e at its place in the document's order, in the chapter
// of the entry before it, and renumbers the ranks; it returns e's rank.
func insertEntry(r *Releve, e Entry) (int, error) {
	at := insertionIndex(r.Entries, e)
	if at > 0 {
		e.Chapter = r.Entries[at-1].Chapter
	} else if len(r.Entries) > 0 {
		e.Chapter = r.Entries[0].Chapter
	}
	entries := make([]Entry, 0, len(r.Entries)+1)
	entries = append(entries, r.Entries[:at]...)
	entries = append(entries, e)
	entries = append(entries, r.Entries[at:]...)
	for i := range entries {
		entries[i].Rank = i + 1
	}
	old := r.Entries
	r.Entries = entries
	if err := r.Validate(); err != nil {
		r.Entries = old
		return 0, err
	}
	return at + 1, nil
}

// zoneReading is the diagram read in a zone, on its page's coordinates, and
// what the reader learned of its style there.
type zoneReading struct {
	structure.Diagram
	profile structure.Profile
}

// readZone reads the part src of the page as a page of its own: alone, and
// if no diagram is found, again with the zone shown taken for the diagram's
// field. Of what is read, the diagram that covers the zone most is kept, on
// the page's coordinates.
func readZone(ctx context.Context, pg structure.Page, src image.Rectangle, shown Rect) (zoneReading, bool, error) {
	crop := image.NewRGBA(image.Rect(0, 0, src.Dx(), src.Dy()))
	draw.Draw(crop, crop.Bounds(), pg.Image, src.Min, draw.Src)
	one := structure.Page{Image: crop, DPI: pg.DPI}
	for _, w := range pg.Words {
		if w.X0 >= float64(src.Min.X) && w.Y0 >= float64(src.Min.Y) && w.X1 <= float64(src.Max.X) && w.Y1 <= float64(src.Max.Y) {
			ox, oy := float64(src.Min.X), float64(src.Min.Y)
			one.Words = append(one.Words, structure.Word{X0: w.X0 - ox, Y0: w.Y0 - oy, X1: w.X1 - ox, Y1: w.Y1 - oy, Text: w.Text})
		}
	}
	pb := pg.Image.Bounds()
	// The zone shown, on the crop: the field hint of the second reading.
	fx0 := (shown.X*float64(pb.Dx()) - float64(src.Min.X-pb.Min.X)) / float64(src.Dx())
	fy0 := (shown.Y*float64(pb.Dy()) - float64(src.Min.Y-pb.Min.Y)) / float64(src.Dy())
	fx1 := fx0 + shown.W*float64(pb.Dx())/float64(src.Dx())
	fy1 := fy0 + shown.H*float64(pb.Dy())/float64(src.Dy())
	clamp := func(v float64) float64 { return min(1, max(0, v)) }
	field := &structure.Hints{Field: [4]float64{clamp(fx0), clamp(fy0), clamp(fx1), clamp(fy1)}}
	for _, hints := range []*structure.Hints{nil, field} {
		res, err := structure.ReadHinted(ctx, onePage{one}, hints, nil)
		if errors.Is(err, structure.ErrNoDiagram) || errors.Is(err, structure.ErrNoCheckerShape) || errors.Is(err, structure.ErrHints) {
			continue
		}
		if err != nil {
			return zoneReading{}, false, fmt.Errorf("document: %w", err)
		}
		best, area := -1, 0
		for i, d := range res.Diagrams {
			if a := d.Rect.Intersect(crop.Bounds()).Dx() * d.Rect.Intersect(crop.Bounds()).Dy(); a > area {
				best, area = i, a
			}
		}
		if best < 0 {
			continue
		}
		d := res.Diagrams[best]
		d.Page = 0
		d.Rect = d.Rect.Add(src.Min.Sub(pb.Min))
		d.PageSize = [2]int{pb.Dx(), pb.Dy()}
		return zoneReading{Diagram: d, profile: res.Profile}, true, nil
	}
	return zoneReading{}, false, nil
}

// onePage is a single page given to the reader.
type onePage struct{ p structure.Page }

func (o onePage) Len() int                         { return 1 }
func (o onePage) Page(int) (structure.Page, error) { return o.p, nil }

// swapColours gives the checkers of a reading to the other player: alone, a
// diagram does not show which class of checkers is the bottom player's,
// which the document's other diagrams taught its reader. The places stay:
// an XGID board changes case. A certainty the reading drew from its pips,
// counted for the other player, no longer holds.
func swapColours(d structure.Diagram) structure.Diagram {
	b := []byte(d.Board)
	for i, c := range b {
		switch {
		case c >= 'a' && c <= 'z':
			b[i] = c - 'a' + 'A'
		case c >= 'A' && c <= 'Z':
			b[i] = c - 'A' + 'a'
		}
	}
	d.Board = string(b)
	d.Checkers[0], d.Checkers[1] = d.Checkers[1], d.Checkers[0]
	d.Pips[0], d.Pips[1] = d.Pips[1], d.Pips[0]
	if d.CheckersSure || d.State == structure.Confirmed {
		d.CheckersSure, d.State = false, structure.ToVerify
	}
	return d
}

// overlaps is two rectangles of one page sharing more than half of the
// smaller: the same diagram.
func overlaps(a, b Rect) bool {
	w := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
	h := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
	if w <= 0 || h <= 0 {
		return false
	}
	return w*h > 0.5*min(a.W*a.H, b.W*b.H)
}

// insertionIndex is where e goes among the entries, which follow the
// document: after the pages before its own and, on its page, before the
// first diagram below it in its column or in a column to its right.
func insertionIndex(es []Entry, e Entry) int {
	for i, x := range es {
		if x.Page < e.Page {
			continue
		}
		if x.Page > e.Page || x.Rect == nil || e.Rect == nil {
			return i
		}
		a, b := *e.Rect, *x.Rect
		across := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
		if across > 0.3*min(a.W, b.W) {
			if b.Y > a.Y {
				return i
			}
		} else if b.X > a.X {
			return i
		}
	}
	return len(es)
}
