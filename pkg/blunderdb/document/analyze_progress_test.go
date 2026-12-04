package document

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func checkProgress(t *testing.T, path string) {
	t.Helper()
	var got []Progress
	_, err := AnalyzeFile(path, AnalyzeOptions{Title: "x", Progress: func(p Progress) { got = append(got, p) }})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("no progress reported")
	}
	// The pages examined come first, then the pages read, then the end of
	// the reading, each stage never going back.
	next := map[string]string{StageExamine: "", "": StageFinish}
	prev, stage, first := 0, got[0].Stage, got[0]
	for _, p := range got {
		if p.Stage != stage {
			if next[stage] != p.Stage {
				t.Fatalf("stage %q after %q", p.Stage, stage)
			}
			stage, prev, first = p.Stage, 0, p
		}
		if p.Page < prev || p.Page > p.Pages || p.Pages != first.Pages {
			t.Fatalf("progress not monotone or inconsistent: %+v after page %d", p, prev)
		}
		prev = p.Page
	}
	last := got[len(got)-1]
	if last.Page != last.Pages {
		t.Fatalf("last report %+v is not the total", last)
	}
}

func TestAnalyzeProgressPDF(t *testing.T) { checkProgress(t, "testdata/xg-diagrammes.pdf") }

// A PDF says how many pages it has as soon as it is open, before any page is
// examined: the window is never left without a stage to show.
func TestAnalyzeProgressPDFStartsOnOpening(t *testing.T) {
	var first *Progress
	_, err := AnalyzeFile("testdata/xg-diagrammes.pdf", AnalyzeOptions{Title: "x", Progress: func(p Progress) {
		if first == nil {
			first = &p
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	if first == nil || first.Stage != StageExamine || first.Page != 0 || first.Pages == 0 {
		t.Fatalf("first report = %+v, want the pages examined, none yet, of the total", first)
	}
}
func TestAnalyzeProgressImages(t *testing.T) { checkProgress(t, "testdata/sans-pips") }

func TestAnalyzeProgressCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	pages := 0
	// The end of the reading still runs on the pages read, and says so.
	r, err := AnalyzeFile("testdata/sans-pips", AnalyzeOptions{Context: ctx, Progress: func(p Progress) {
		if p.Stage == StageFinish {
			return
		}
		if pages++; pages == 1 {
			cancel()
		}
	}})
	if err != nil || r.Document.Partial == nil || r.Document.Partial.Pages != 1 {
		t.Fatalf("err = %v, want the first page read", err)
	}
	if pages != 1 {
		t.Fatalf("%d reports after cancel, want 1", pages)
	}
}

func TestThrottledProgress(t *testing.T) {
	n := 0
	f := ThrottledProgress(func(Progress) { n++ }, time.Hour)
	for i := 1; i <= 10; i++ {
		f(Progress{Page: i, Pages: 10})
	}
	if n != 2 {
		t.Fatalf("%d calls, want first and last", n)
	}
	// A new stage shows at once, however soon it follows.
	var stages []string
	g := ThrottledProgress(func(p Progress) { stages = append(stages, p.Stage) }, time.Hour)
	g(Progress{Stage: StageExamine, Page: 0, Pages: 10})
	g(Progress{Stage: StageExamine, Page: 1, Pages: 10})
	g(Progress{Page: 1, Pages: 10})
	g(Progress{Page: 2, Pages: 10})
	if len(stages) != 2 || stages[0] != StageExamine || stages[1] != "" {
		t.Fatalf("stages delivered = %q, want the examination then the reading", stages)
	}
}

// A cancelled reading gives back the diagrams of the pages it read, all to
// verify: the style learned on part of a document may read them otherwise
// than the whole would.
func TestAnalyzeCancelKeepsPagesRead(t *testing.T) {
	for _, path := range []string{"testdata/sans-pips", "testdata/xg-diagrammes.pdf"} {
		t.Run(path, func(t *testing.T) {
			full, err := AnalyzeFile(path, AnalyzeOptions{Title: "x"})
			if err != nil {
				t.Fatal(err)
			}
			// Cancelled at the first page read, which holds a diagram.
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			read, total := 0, 0
			r, err := AnalyzeFile(path, AnalyzeOptions{Title: "x", Context: ctx, Progress: func(p Progress) {
				if read == 0 && p.Stage == "" {
					read, total = p.Page, p.Pages
					cancel()
				}
			}})
			if last := full.Entries[len(full.Entries)-1].Page; last <= read {
				t.Fatalf("fixture has its last diagram on page %d, want one after page %d", last, read)
			}
			if err != nil {
				t.Fatalf("cancelled after %d page: %v, want the pages read", read, err)
			}
			if got := r.Document.Partial; got == nil || !reflect.DeepEqual(*got, Partial{Pages: read, Of: total}) {
				t.Fatalf("partial = %+v, want %d of %d pages", got, read, total)
			}
			var want []Entry
			for _, e := range full.Entries {
				if e.Page <= read {
					want = append(want, e)
				}
			}
			if len(r.Entries) != len(want) {
				t.Fatalf("%d entries, want the %d of the pages read", len(r.Entries), len(want))
			}
			for i, e := range r.Entries {
				if e.Page != want[i].Page || e.Rank != i+1 || (e.Rect == nil) != (want[i].Rect == nil) || (e.Rect != nil && *e.Rect != *want[i].Rect) {
					t.Fatalf("entry %d: page %d rect %v, want page %d rect %v", i+1, e.Page, e.Rect, want[i].Page, want[i].Rect)
				}
				if r.StateOf(e) == Sure || e.Complete || r.Importable(e, true) || r.FallbackCertified(e, true) {
					t.Fatalf("entry %d is certified by a partial reading: %+v", i+1, e)
				}
			}
			data, err := r.Encode()
			if err != nil {
				t.Fatal(err)
			}
			back, err := Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if back.Document.Partial == nil || !reflect.DeepEqual(*back.Document.Partial, *r.Document.Partial) {
				t.Fatalf("partial lost in the JSON: %+v", back.Document.Partial)
			}
			back.Entries[0].Verified = true
			if !back.Importable(back.Entries[0], false) {
				t.Fatal("a verified entry of a partial reading is not importable")
			}
		})
	}
}

// Cancelled before a page is read, there is nothing to give back.
func TestAnalyzeCancelBeforeAnyPage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AnalyzeFile("testdata/sans-pips", AnalyzeOptions{Context: ctx}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
