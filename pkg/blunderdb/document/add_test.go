package document

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"testing"
)

// A diagram the reading missed, shown by its zone, comes back as the reader
// read it with the whole document, at its rank.
func TestAddDiagramRestoresAMissedDiagram(t *testing.T) {
	r := sansPips(t)
	if len(r.Entries) < 3 {
		t.Fatalf("%d entries, want at least 3", len(r.Entries))
	}
	k := 1
	missed := r.Entries[k]
	if missed.Rect == nil {
		t.Fatal("no rect on the entry")
	}
	r.Entries = append(r.Entries[:k:k], r.Entries[k+1:]...)
	for i := range r.Entries {
		r.Entries[i].Rank = i + 1
	}
	rank, err := AddDiagram(context.Background(), r, "testdata/sans-pips", missed.Page, *missed.Rect)
	if err != nil {
		t.Fatal(err)
	}
	if rank != missed.Rank {
		t.Errorf("added at rank %d, want %d", rank, missed.Rank)
	}
	got := r.Entries[rank-1]
	if got.Page != missed.Page || got.Rank != rank {
		t.Errorf("entry page %d rank %d, want page %d rank %d", got.Page, got.Rank, missed.Page, rank)
	}
	if got.Position != missed.Position {
		t.Errorf("position %q, want %q as read with the document", got.Position, missed.Position)
	}
	if got.Verified {
		t.Error("an added entry is verified")
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestAddDiagramRefusals(t *testing.T) {
	r := sansPips(t)
	e := r.Entries[0]
	n := len(r.Entries)
	if _, err := AddDiagram(context.Background(), r, "testdata/sans-pips", e.Page, *e.Rect); !errors.Is(err, ErrAlreadyRead) {
		t.Errorf("a diagram already read: %v, want ErrAlreadyRead", err)
	}
	if _, err := AddDiagram(context.Background(), r, "testdata/sans-pips", e.Page, Rect{X: 0.9, Y: 0.9, W: 0.5, H: 0.5}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a zone off the page: %v, want ErrInvalid", err)
	}
	if len(r.Entries) != n {
		t.Errorf("a refusal changed the relevé: %d entries, want %d", len(r.Entries), n)
	}
}

// A zone the reader cannot read is still the diagram the person showed: it
// becomes an entry with no position, its checkers to set by hand.
func TestAddDiagramUnreadZoneIsKept(t *testing.T) {
	r := sansPips(t)
	e := r.Entries[0]
	n := len(r.Entries)
	// The page's top corner, above any diagram: nothing to read.
	zone := Rect{X: 0, Y: 0, W: 0.15, H: 0.08}
	rank, err := AddDiagram(context.Background(), r, "testdata/sans-pips", e.Page, zone)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Entries) != n+1 {
		t.Fatalf("%d entries, want %d", len(r.Entries), n+1)
	}
	got := r.Entries[rank-1]
	if got.Position != "" || got.Checkers != Uncertain || got.Verified || got.Page != e.Page || got.Rect == nil || *got.Rect != zone {
		t.Errorf("unread zone entry = %+v", got)
	}
	if len(got.Doubts) != 1 || got.Doubts[0].Reason != NotReadReason {
		t.Errorf("doubts = %+v, want the not-read doubt", got.Doubts)
	}
	if r.StateOf(got) != Uncertain {
		t.Errorf("state %q, want uncertain", r.StateOf(got))
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDiagramImageShowsTheContext(t *testing.T) {
	r := sansPips(t)
	e := r.Entries[0]
	// At full size, the crop reaches three point widths beside the frame and
	// four above and below it.
	data, err := DiagramImage(context.Background(), "testdata/sans-pips", e.Page, *e.Rect, 0)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := pageImage(context.Background(), "testdata/sans-pips", e.Page)
	if err != nil {
		t.Fatal(err)
	}
	w := e.Rect.W * float64(pg.Bounds().Dx())
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := float64(img.Bounds().Dx()), w*(1+2.0*contextMarginX/13); got < want*0.95 && got < float64(pg.Bounds().Dx())*0.95 {
		t.Errorf("crop %0.f pixels wide, want about %.0f", got, want)
	}
}
