package document

import (
	"bytes"
	"slices"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/document/structure"
)

// readLive reads doc delivering its live Relevés, and checks the Relevé it
// returns is the one a reading without them returns, byte for byte.
func readLive(t *testing.T, doc string, want []byte) []*Releve {
	t.Helper()
	var mu sync.Mutex
	var lives []*Releve
	withPageCache(t)
	r, err := AnalyzeFile(doc, AnalyzeOptions{Title: "x", Workers: 2, Live: func(lr *Releve) {
		mu.Lock()
		defer mu.Unlock()
		lives = append(lives, lr)
	}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: the relevé read with its live relevés differs from the one read at once", doc)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Logf("%s: %d live relevés", doc, len(lives))
	return lives
}

// TestLiveReadingSameReleve: a scanned book's reading that delivers live
// Relevés as it goes returns the Relevé of a reading carried through at
// once, whether each live one is assembled beside the reading or in its
// goroutine. Each live Relevé holds the pages read so far, its entries
// provisional; the verdicts a person gives on one — a verification, a
// rejection, the defaults confirmed — are carried into the final Relevé.
func TestLiveReadingSameReleve(t *testing.T) {
	if raceEnabled {
		t.Skip("three readings of a document: tenfold under the race detector")
	}
	const doc = "testdata/sans-pips"
	withPageCache(t)
	full, err := AnalyzeFile(doc, AnalyzeOptions{Title: "x", Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	want, err := full.Encode()
	if err != nil {
		t.Fatal(err)
	}
	readLive(t, doc, want)
	old := structure.LiveInline
	structure.LiveInline = true
	t.Cleanup(func() { structure.LiveInline = old })
	lives := readLive(t, doc, want)
	if len(lives) == 0 {
		t.Fatal("no live relevé")
	}
	for k, lr := range lives {
		p := lr.Document.Partial
		if p == nil || !p.Live || !slices.Equal(p.Provisional, StructureProvisional) || p.Of != full.Document.Pages {
			t.Fatalf("live %d: partial %+v", k, p)
		}
		if k > 0 && p.Pages <= lives[k-1].Document.Partial.Pages {
			t.Errorf("live %d covers %d pages, after %d", k, p.Pages, lives[k-1].Document.Partial.Pages)
		}
		if lr.Document.Defaults == nil {
			t.Errorf("live %d: no defaults to confirm", k)
		}
		for _, e := range lr.Entries {
			if lr.Importable(e, true) {
				t.Errorf("live %d: entry %d importable without a verdict", k, e.Rank)
			}
		}
		for _, s := range Sheet(lr) {
			if !s.Provisional {
				t.Errorf("live %d: entry %d not provisional on the sheet", k, s.Rank)
			}
		}
	}

	live := lives[0]
	if len(live.Entries) < 2 {
		t.Fatalf("first live relevé holds %d entries", len(live.Entries))
	}
	a, b := live.Entries[0], live.Entries[1]
	if err := SetVerdicts(live, []EntryVerdict{{Rank: a.Rank, Verdict: VerdictVerified}, {Rank: b.Rank, Verdict: VerdictRejected}}); err != nil {
		t.Fatal(err)
	}
	live.Document.Defaults.Confirmed = true
	final, err := Decode(want)
	if err != nil {
		t.Fatal(err)
	}
	c, err := CarryVerdicts(final, live)
	if err != nil {
		t.Fatal(err)
	}
	if c.Entries+c.Reread != 2 || len(c.Lost) != 0 || !c.Defaults || c.DefaultsChanged {
		t.Fatalf("carried %+v", c)
	}
	byPage := func(e Entry) Entry {
		for _, f := range final.Entries {
			if f.Page == e.Page && *f.Rect == *e.Rect {
				return f
			}
		}
		t.Fatalf("entry of page %d not in the final relevé", e.Page)
		return Entry{}
	}
	// The verdict holds only where the final reading reads what was
	// verified; elsewhere the entry is to verify again.
	if fa := byPage(a); fa.Verified != (fa.Position == a.Position) || c.Reread != btoi(!fa.Verified) {
		t.Errorf("verified entry carried as %+v, %+v", fa, c)
	}
	if fb := byPage(b); !fb.Rejected {
		t.Errorf("rejected entry carried as %+v", fb)
	}
	if !final.Document.Defaults.Confirmed {
		t.Error("the confirmed defaults are not carried")
	}

	other := *live
	other.Document.SHA256 = "0"
	if _, err := CarryVerdicts(final, &other); err == nil {
		t.Error("verdicts carried from another document")
	}
}

// TestLiveGlyphReading: a document drawn with a board font gives its
// entries as they are read, as the end of the reading gives them: none is
// provisional.
func TestLiveGlyphReading(t *testing.T) {
	const doc = "testdata/xg-diagrammes.pdf"
	full, err := AnalyzeFile(doc, AnalyzeOptions{Title: "x"})
	if err != nil {
		t.Fatal(err)
	}
	want, err := full.Encode()
	if err != nil {
		t.Fatal(err)
	}
	old := liveGlyphEvery
	liveGlyphEvery = 0
	t.Cleanup(func() { liveGlyphEvery = old })
	lives := readLive(t, doc, want)
	if len(lives) == 0 && full.Entries[0].Page < full.Document.Pages {
		t.Fatal("no live relevé")
	}
	for k, lr := range lives {
		p := lr.Document.Partial
		if p == nil || !p.Live || len(p.Provisional) != 0 {
			t.Fatalf("live %d: partial %+v", k, p)
		}
		for i, e := range lr.Entries {
			f := full.Entries[i]
			f.Chapter, e.Chapter = "", ""
			if e.Position != f.Position || e.Checkers != f.Checkers || e.Context != f.Context || e.Page != f.Page {
				t.Errorf("live %d: entry %d differs from the final relevé's", k, e.Rank)
			}
			if lr.Importable(e, false) != full.Importable(f, false) {
				t.Errorf("live %d: entry %d importable %v, final %v", k, e.Rank, lr.Importable(e, false), full.Importable(f, false))
			}
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
