//go:build measure

package document

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/document/pdf"
	"github.com/kevung/blunderdb/pkg/blunderdb/document/structure"
)

// TestMeasureContextOnPages reads the context of a scanned book's diagrams
// on the pages a draw kept for tuning, and only those: a held-out page is
// never composed. It runs only where the books and the draw are, outside the
// repository: BLUNDERDB_MEASURE_DRAW is the draw (JSON, per book its
// "reglage" pages), BLUNDERDB_MEASURE_BOOKS the folder of the PDFs,
// BLUNDERDB_MEASURE_BOOK a substring naming the book, BLUNDERDB_MEASURE_OUT
// the JSON lines written (one a diagram, then one of counts).
func TestMeasureContextOnPages(t *testing.T) {
	draw, books, name, out := os.Getenv("BLUNDERDB_MEASURE_DRAW"), os.Getenv("BLUNDERDB_MEASURE_BOOKS"), os.Getenv("BLUNDERDB_MEASURE_BOOK"), os.Getenv("BLUNDERDB_MEASURE_OUT")
	if draw == "" || books == "" || name == "" || out == "" {
		t.Skip("BLUNDERDB_MEASURE_DRAW, _BOOKS, _BOOK and _OUT are not set")
	}
	raw, err := os.ReadFile(draw)
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Livres map[string]struct {
			Chemin  string
			Reglage []int
		}
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	var file string
	var pages []int
	for k, v := range d.Livres {
		if strings.Contains(k, name) {
			if file != "" {
				t.Fatalf("%q names more than one book", name)
			}
			file, pages = filepath.Join(books, v.Chemin), v.Reglage
		}
	}
	if file == "" {
		t.Fatalf("no book named %q", name)
	}
	sort.Ints(pages)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rd, err := pdf.Open(data, pdf.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if measureBoardFont(t, rd, pages, out) {
		return
	}
	// BLUNDERDB_MEASURE_DUMP, when set, is a tuning page written as PNG
	// beside the output, as the reader sees it: where a calibration's
	// gestures are measured from.
	if p := os.Getenv("BLUNDERDB_MEASURE_DUMP"); p != "" {
		n, _ := strconv.Atoi(p)
		at := sort.SearchInts(pages, n)
		if at == len(pages) || pages[at] != n {
			t.Fatalf("page %s is not a tuning page", p)
		}
		pg, err := pdfScans{t.Context(), rd, rd.NumPages()}.Page(n - 1)
		if err != nil || pg.Image == nil {
			t.Fatalf("page %d: %v", n, err)
		}
		var b bytes.Buffer
		if err := png.Encode(&b, pg.Image); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out+".png", b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Logf("page %d: %v", n, pg.Image.Bounds())
		return
	}
	// BLUNDERDB_MEASURE_CALIBRATION, when set, is a calibration file whose
	// page is the PDF's, a tuning page: the reading is made under it.
	var hints *structure.Hints
	if p := os.Getenv("BLUNDERDB_MEASURE_CALIBRATION"); p != "" {
		c, err := ReadCalibration(p)
		if err != nil {
			t.Fatal(err)
		}
		at := sort.SearchInts(pages, c.Page)
		if at == len(pages) || pages[at] != c.Page {
			t.Fatalf("calibration page %d is not a tuning page", c.Page)
		}
		local := *c
		local.Page = at + 1
		hints = local.hints()
	}
	res, err := structure.ReadHinted(t.Context(), pickedScans{pdfScans{t.Context(), rd, rd.NumPages()}, pages}, hints, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	enc := json.NewEncoder(f)
	count := map[string]int{"diagrams": len(res.Diagrams)}
	// The entry each diagram becomes once a person confirmed the defaults the
	// reader learned: the state an import would accept it in.
	defaults := learnDefaults(res.Diagrams, res.Profile)
	defaults.Confirmed = true
	rel := &Releve{Version: Version, Document: Source{Defaults: defaults}}
	for i, x := range res.Diagrams {
		c := x.Context
		e := structureEntry(x, i+1, defaults)
		st := rel.StateOf(e)
		count["entries "+string(st)]++
		_ = enc.Encode(map[string]any{"page": pages[x.Page], "rect": x.Rect, "state": x.State, "context": c, "doubts": x.Doubts,
			"board": x.Board, "sure": x.CheckersSure, "complete": x.Complete, "pips": x.Pips, "printed": x.Printed, "textPips": x.TextPips, "imagePips": x.ImagePips,
			"entry": st, "position": e.Position, "entryContext": e.Context, "figures": x.Figures, "cubeShape": x.CubeShape, "numbered": x.Numbered})
		for k, v := range map[string]bool{"cube read": c.CubeRead, "dice read": c.DiceRead, "turn read": c.TurnRead, "context read": c.Read, "score read": c.Score != nil} {
			if v {
				count[k]++
			}
		}
		for _, y := range x.Doubts {
			switch y.Field {
			case "cube", "dice", "turn", "score":
				count[y.Field+" doubts"]++
			}
		}
	}
	count["sure"], count["complete"], count["uncertain"] = 0, 0, 0
	for _, x := range res.Diagrams {
		switch {
		case x.State == structure.Confirmed:
			count["sure"]++
		case x.State == structure.Uncertain:
			count["uncertain"]++
		case x.Complete:
			count["complete"]++
		}
	}
	_ = enc.Encode(count)
	t.Log(fmt.Sprint(count))
}

// measureBoardFont reads a book drawn with a board font (eXtreme Gammon's or
// Snowie's) on its tuning pages only, as AnalyzePDF reads every page: a
// held-out page's glyphs are never decoded. It reports false, writing
// nothing, when no tuning page draws a diagram that way, so the book is read
// from its images.
func measureBoardFont(t *testing.T, rd *pdf.Reader, pages []int, out string) bool {
	t.Helper()
	sr := newSnowieRead(t.Context())
	var entries []Entry
	unread := map[string]bool{}
	for _, n := range pages {
		page, err := rd.Page(n)
		if err != nil {
			t.Fatal(err)
		}
		gs, err := rd.Glyphs(page)
		if err != nil {
			continue
		}
		gs = visibleGlyphs(gs)
		es, _ := readPage(gs, page)
		if len(es) == 0 {
			var names []string
			es, _, names, err = readSnowiePage(gs, page, sr)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range names {
				unread[f] = true
			}
		}
		for _, e := range es {
			e.Rank, e.Page = len(entries)+1, n
			entries = append(entries, e)
		}
	}
	if len(entries) == 0 && len(unread) == 0 {
		return false
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	enc := json.NewEncoder(f)
	rel := &Releve{Format: Format, Version: Version}
	count := map[string]int{"diagrams": len(entries), "unread fonts": len(unread)}
	for _, e := range entries {
		st := rel.StateOf(e)
		count["entries "+string(st)]++
		_ = enc.Encode(map[string]any{"page": e.Page, "rect": e.Rect, "entry": st, "position": e.Position,
			"entryContext": e.Context, "doubts": e.Doubts, "complete": e.Complete, "vector": true})
	}
	_ = enc.Encode(count)
	t.Log(fmt.Sprint(count))
	return true
}

// pickedScans are some pages of a PDF, renumbered from 0 in their order.
type pickedScans struct {
	all   pdfScans
	pages []int // 1-based pages of the PDF
}

func (s pickedScans) Len() int { return len(s.pages) }

func (s pickedScans) Page(i int) (structure.Page, error) { return s.all.Page(s.pages[i] - 1) }
