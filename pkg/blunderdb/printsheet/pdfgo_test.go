package printsheet_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet/pdfgo"
)

// The pure Go PDF prototype (package pdfgo) is held to the cases where the
// fitting script has to decide: one tiny game, a long match of many games, a
// game of hundreds of moves, a comment longer than a sheet, long names, the
// scripts of the nine languages, lists over many pages.

const repoRoot = "../../.."

type pdfCase struct {
	name string
	lang string
	// one of
	match *printsheet.MatchSheet
	list  *printsheet.PositionList
	lopts printsheet.PositionsOptions
	real  string // a testdata match file
}

func synthMatch(t *testing.T, length, games, rows, entries int, names [2]string, longComment int) *printsheet.MatchSheet {
	base := printsheet.FixtureMatch(t)
	ms := &printsheet.MatchSheet{Players: names, Length: length, Plies: games * rows * 2, Score: [2]int{length, length - 1}}
	pr1, pr2 := 4.2, 7.9
	ms.Stats = [2]printsheet.PlayerLine{{PR: &pr1, Errors: 12, Blunders: 3}, {PR: &pr2, Errors: 20, Blunders: 9}}
	ref := 0
	for g := 1; g <= games; g++ {
		sg := printsheet.SheetGame{Number: g, Away: [2]int{max(1, length-g/2), max(1, length-(g+1)/2)}, Winner: g % 2, Points: 1 + g%3}
		for r := 1; r <= rows; r++ {
			p0 := printsheet.Part{Dice: "31", Text: "8/5 6/5"}
			if ref < entries && (r*7+g)%5 == 0 {
				ref++
				e := *base.Entries[(ref-1)%len(base.Entries)]
				e.Ref, e.Game, e.Row, e.Player = ref, g, r, ref%2
				e.Comments = nil
				if ref%4 == 0 {
					e.Kind = printsheet.KindRemark
					e.Comments = []string{"Le blot sur la barre se paie cher quand l'adversaire tient quatre points."}
				}
				if longComment > 0 && ref == 3 {
					e.Comments = []string{strings.Repeat("le pion arrière tient la barre pendant que le videau attend une meilleure occasion ", longComment/84+1)}
				}
				ms.Entries = append(ms.Entries, &e)
				p0.Grade, p0.Ref, p0.Kind = printsheet.GradeBlunder, ref, e.Kind
			}
			row := [2]printsheet.Cell{{Parts: []printsheet.Part{p0}}, {Parts: []printsheet.Part{{Dice: "42", Text: "24/20 13/11"}}}}
			if r == rows {
				row[1] = printsheet.Cell{Parts: []printsheet.Part{{Text: "Double", Cube: 2}, {Text: "Pass"}}}
			}
			sg.Rows = append(sg.Rows, row)
		}
		ms.Games = append(ms.Games, sg)
	}
	return ms
}

func pdfCases(t *testing.T) []pdfCase {
	long := [2]string{"Maximilian-Alexander von Hohenzollern-Sigmaringen", "Αλέξανδρος Παπαδόπουλος-Κωνσταντινίδης"}
	return []pdfCase{
		{name: "fixture-match", lang: "fr", match: printsheet.FixtureMatch(t)},
		{name: "real-7p-fr", lang: "fr", real: "charlot1-charlot2_7p_2025-11-08-2305.xg"},
		{name: "real-7p-ja", lang: "ja", real: "charlot1-charlot2_7p_2025-11-08-2305.xg"},
		{name: "real-marseille-el", lang: "el", real: "HsbtMarseille_main_ronde4_LamourDeCaslouGildas_UngerKevin_7p.xg"},
		{name: "real-gammonnet-ru", lang: "ru", real: "Kev_GammonNetNormal_2026-10-06_7p.xg"},
		{name: "synth-1pt", lang: "fr", match: synthMatch(t, 1, 1, 9, 2, [2]string{"Alpha", "Bravo"}, 0)},
		{name: "synth-25pt-long-names", lang: "de", match: synthMatch(t, 25, 40, 18, 60, long, 0)},
		{name: "synth-long-game", lang: "en", match: synthMatch(t, 5, 1, 420, 30, [2]string{"Alpha", "Bravo"}, 0)},
		{name: "synth-long-comment", lang: "fr", match: synthMatch(t, 7, 4, 20, 20, long, 16000)},
		{name: "synth-ja", lang: "ja", match: synthMatch(t, 11, 12, 16, 30, [2]string{"山田太郎", "佐藤花子"}, 0)},
		{name: "list-analysis", lang: "fr", list: printsheet.FixtureList(t, 400, nil, false), lopts: printsheet.PositionsOptions{Analysis: true, Comments: true}},
		{name: "list-plain-ru", lang: "ru", list: printsheet.FixtureList(t, 400, nil, false), lopts: printsheet.PositionsOptions{}},
		{name: "list-long", lang: "fr", list: printsheet.FixtureList(t, 60, map[int]int{12: 9000}, false), lopts: printsheet.PositionsOptions{Analysis: true, Comments: true}},
		{name: "list-codes", lang: "fr", list: printsheet.FixtureList(t, 330, nil, true), lopts: printsheet.PositionsOptions{Analysis: true, ReimportCode: true}},
		{name: "list-verso", lang: "fr", list: printsheet.FixtureList(t, 400, nil, false), lopts: printsheet.PositionsOptions{Analysis: true, Verso: true, Comments: true}},
		{name: "list-verso-long", lang: "fr", list: printsheet.FixtureList(t, 60, map[int]int{12: 9000, 40: 30000}, false), lopts: printsheet.PositionsOptions{Analysis: true, Verso: true, Comments: true}},
		{name: "list-nocode", lang: "fr", list: noCodeList(t), lopts: printsheet.PositionsOptions{Analysis: true, ReimportCode: true}},
	}
}

// noCodeList is a list asked for its codes that could not be coded.
func noCodeList(t *testing.T) *printsheet.PositionList {
	l := printsheet.FixtureList(t, 30, nil, false)
	l.CodeErr = "position 3: too large"
	return l
}

func openDB(t *testing.T, files ...string) (*database.Database, []int64) {
	t.Helper()
	db := database.NewDatabase()
	if err := db.SetupDatabase(filepath.Join(t.TempDir(), "t.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var ids []int64
	for _, f := range files {
		id, err := db.ImportXGMatch(filepath.Join(repoRoot, "testdata", f))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		ids = append(ids, id)
	}
	return db, ids
}

// realFiles are the analysed matches the real cases print.
var realFiles = []string{"charlot1-charlot2_7p_2025-11-08-2305.xg", "Kev_GammonNetNormal_2026-10-06_7p.xg", "HsbtMarseille_main_ronde4_LamourDeCaslouGildas_UngerKevin_7p.xg"}

var realLib struct {
	once sync.Once
	dir  string
	db   *database.Database
	ids  map[string]int64
	err  error
}

// realMatches is one library holding realFiles, imported once for every test
// that prints them: an analysed match takes seconds to import under the race
// detector, and printing reads the library, never writes it.
func realMatches(t *testing.T) (*database.Database, map[string]int64) {
	t.Helper()
	realLib.once.Do(func() {
		if realLib.dir, realLib.err = os.MkdirTemp("", "printsheet-real"); realLib.err != nil {
			return
		}
		realLib.db = database.NewDatabase()
		if realLib.err = realLib.db.SetupDatabase(filepath.Join(realLib.dir, "t.db")); realLib.err != nil {
			return
		}
		realLib.ids = map[string]int64{}
		for _, f := range realFiles {
			id, err := realLib.db.ImportXGMatch(filepath.Join(repoRoot, "testdata", f))
			if err != nil {
				realLib.err = fmt.Errorf("%s: %w", f, err)
				return
			}
			realLib.ids[f] = id
		}
	})
	if realLib.err != nil {
		t.Fatal(realLib.err)
	}
	return realLib.db, realLib.ids
}

func TestMain(m *testing.M) {
	code := m.Run()
	if realLib.db != nil {
		_ = realLib.db.Close()
	}
	if realLib.dir != "" {
		_ = os.RemoveAll(realLib.dir)
	}
	os.Exit(code)
}

// render draws a case both ways: the HTML page the browser prints, and the
// pure Go PDF with its report.
func render(t *testing.T, c pdfCase, fonts pdfgo.Fonts) (page, pdf []byte, rep pdfgo.Report, took time.Duration) {
	t.Helper()
	_, labels := printsheet.Labels(c.lang)
	start := time.Now()
	var err error
	switch {
	case c.real != "":
		db, all := realMatches(t)
		ids := []int64{all[c.real]}
		o := printsheet.DefaultMatchOptions()
		o.Language = c.lang
		start = time.Now()
		pdf, rep, err = database.MatchSheetPDF(context.Background(), db, ids, o)
		took = time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		html, err := db.MatchSheetHTML(ids, o)
		if err != nil {
			t.Fatal(err)
		}
		return []byte(html), pdf, rep, took
	case c.match != nil:
		o := printsheet.DefaultMatchOptions()
		o.Language = c.lang
		pdf, rep, err = pdfgo.MatchPDF([]*printsheet.MatchSheet{c.match}, o, fonts)
		took = time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := printsheet.RenderMatch(c.match, o, labels)
		if err != nil {
			t.Fatal(err)
		}
		return printsheet.Document(c.lang, "fixture", []string{doc}, ""), pdf, rep, took
	default:
		o := c.lopts
		o.Language = c.lang
		pdf, rep, err = pdfgo.ListPDF(c.list, o, fonts)
		took = time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := printsheet.RenderPositions(c.list, o, labels)
		if err != nil {
			t.Fatal(err)
		}
		return printsheet.Document(c.lang, "fixture", []string{doc}, ""), pdf, rep, took
	}
}

// TestPDFGoNothingOffPage: whatever the length of the match, the number of
// games and moves, the comments and the language, nothing the pure Go
// layout draws goes past the bottom of its page.
func TestPDFGoNothingOffPage(t *testing.T) {
	for _, c := range pdfCases(t) {
		t.Run(c.name, func(t *testing.T) {
			_, pdf, rep, _ := render(t, c, pdfgo.DefaultFonts())
			if len(pdf) == 0 || rep.Pages == 0 {
				t.Fatal("no page")
			}
			for i, o := range rep.Overflow {
				if o {
					t.Errorf("page %d of %d: content past the bottom or right margin (body %.2f pt)", i+1, rep.Pages, rep.BodyPt[i])
				}
			}
		})
	}
}

// TestPDFGoArchiveRoundTrip: the codes the pure Go PDF draws read back
// through the import of a scanned archive — the PDF rasterised at 200 dpi,
// a scanner's lowest setting and the hardest to read, each page a PNG —
// into a library that did not hold the matches.
func TestPDFGoArchiveRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm not installed")
	}
	files := realFiles
	src, all := realMatches(t)
	var ids []int64
	for _, f := range files {
		ids = append(ids, all[f])
	}
	scan := func(t *testing.T, pdf []byte, dpi string) []string {
		dir := t.TempDir()
		in := filepath.Join(dir, "sheet.pdf")
		if err := os.WriteFile(in, pdf, 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("pdftoppm", "-r", dpi, "-png", in, filepath.Join(dir, "p")).CombinedOutput(); err != nil {
			t.Fatalf("pdftoppm: %v %s", err, out)
		}
		pngs, _ := filepath.Glob(filepath.Join(dir, "p*.png"))
		return pngs
	}
	t.Run("archive", func(t *testing.T) {
		pdf, exp, _, err := database.PaperArchivePDF(context.Background(), src, nil, "Club de test")
		if err != nil {
			t.Fatal(err)
		}
		dst, _ := openDB(t)
		imp, err := dst.ImportPaperArchive(scan(t, pdf, "200"))
		if err != nil || len(imp.Imported) != len(files) || imp.Codes != exp.Codes || len(imp.Missing) != 0 || imp.Repaired != 0 {
			t.Fatalf("scan import: %+v, want %d matches from %d codes (%v)", imp, len(files), exp.Codes, err)
		}
		// The attached payload imports the PDF itself, as the interface's does.
		path := filepath.Join(t.TempDir(), "archive.pdf")
		if err := os.WriteFile(path, pdf, 0o644); err != nil {
			t.Fatal(err)
		}
		again, _ := openDB(t)
		if imp, err := again.ImportPaperArchive([]string{path}); err != nil || len(imp.Imported) != len(files) {
			t.Fatalf("PDF import: %+v (%v)", imp, err)
		}
	})
	t.Run("match sheet", func(t *testing.T) {
		o := printsheet.DefaultMatchOptions()
		pdf, _, err := database.MatchSheetPDF(context.Background(), src, ids[2:], o)
		if err != nil {
			t.Fatal(err)
		}
		dst, _ := openDB(t)
		imp, err := dst.ImportPaperArchive(scan(t, pdf, "200"))
		if err != nil || len(imp.Imported) != 1 || len(imp.Missing) != 0 {
			t.Fatalf("scan import: %+v (%v)", imp, err)
		}
	})
	t.Run("position list", func(t *testing.T) {
		l := printsheet.FixtureList(t, 330, nil, true)
		pdf, _, err := pdfgo.ListPDF(l, printsheet.PositionsOptions{Analysis: true, ReimportCode: true}, pdfgo.DefaultFonts())
		if err != nil {
			t.Fatal(err)
		}
		dst, _ := openDB(t)
		imp, err := dst.ImportPaperArchive(scan(t, pdf, "200"))
		if err != nil || imp.Positions+imp.KnownPositions != 330 || len(imp.Missing) != 0 {
			t.Fatalf("scan import: %+v (%v)", imp, err)
		}
	})
}

// TestPDFGoCompare writes, for each case, the HTML page, the pure Go PDF
// and its report into BLUNDERDB_PDFGO_COMPARE, the faces read from
// BLUNDERDB_PDFGO_FONTS when set: the material of the comparison with the
// browser's print (tasks/pdf-pur-go).
func TestPDFGoCompare(t *testing.T) {
	dir := os.Getenv("BLUNDERDB_PDFGO_COMPARE")
	if dir == "" {
		t.Skip("BLUNDERDB_PDFGO_COMPARE not set")
	}
	fonts := pdfgo.DefaultFonts()
	if fd := os.Getenv("BLUNDERDB_PDFGO_FONTS"); fd != "" {
		var err error
		if fonts, err = pdfgo.FontsFromDir(fd); err != nil {
			t.Fatal(err)
		}
	}
	cases := pdfCases(t)
	if only := os.Getenv("BLUNDERDB_PDFGO_ONLY"); only != "" {
		var keep []pdfCase
		for _, c := range cases {
			if strings.Contains(","+only+",", ","+c.name+",") {
				keep = append(keep, c)
			}
		}
		cases = keep
	}
	type result struct {
		pdfgo.Report
		Millis int64 `json:"millis"`
		Bytes  int   `json:"bytes"`
	}
	for _, c := range cases {
		page, pdf, rep, took := render(t, c, fonts)
		write := func(name string, b []byte) {
			if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(c.name+".html", page)
		write(c.name+"-go.pdf", pdf)
		j, _ := json.Marshal(result{rep, took.Milliseconds(), len(pdf)})
		write(c.name+"-go.json", j)
	}
	if os.Getenv("BLUNDERDB_PDFGO_ARCHIVE") != "" {
		db, _ := openDB(t, "test.xg", "match_with_comment.xg", "charlot1-charlot2_7p_2025-11-08-2305.xg")
		if _, err := db.ExportPaperArchive(nil, filepath.Join(dir, "archive.html"), "Club de test"); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		pdf, _, _, err := database.PaperArchivePDF(context.Background(), db, nil, "Club de test")
		if err != nil {
			t.Fatal(err)
		}
		j, _ := json.Marshal(result{pdfgo.Report{Pages: 1}, time.Since(start).Milliseconds(), len(pdf)})
		_ = os.WriteFile(filepath.Join(dir, "archive-go.pdf"), pdf, 0o644)
		_ = os.WriteFile(filepath.Join(dir, "archive-go.json"), j, 0o644)
	}
}

// Several matches in one PDF print as many sheets as they need and no
// blank one between them.
func TestPDFMultiMatchHasNoBlankPage(t *testing.T) {
	fonts := pdfgo.DefaultFonts()
	o := printsheet.DefaultMatchOptions()
	names := [2]string{"Alpha", "Bravo"}
	one, r1, err := pdfgo.MatchPDF([]*printsheet.MatchSheet{synthMatch(t, 1, 1, 9, 2, names, 0)}, o, fonts)
	if err != nil {
		t.Fatal(err)
	}
	three, r3, err := pdfgo.MatchPDF([]*printsheet.MatchSheet{
		synthMatch(t, 1, 1, 9, 2, names, 0), synthMatch(t, 1, 1, 9, 2, names, 0), synthMatch(t, 1, 1, 9, 2, names, 0),
	}, o, fonts)
	if err != nil {
		t.Fatal(err)
	}
	count := func(b []byte) int {
		return strings.Count(string(b), "/Type /Page\n") + strings.Count(string(b), "/Type /Page/") + strings.Count(string(b), "/Type /Page ")
	}
	if want := 3 * r1.Pages; r3.Pages != want {
		t.Errorf("report: %d pages, want %d", r3.Pages, want)
	}
	t.Logf("pdf pages: one=%d three=%d", count(one), count(three))
	if got, want := count(three), 3*count(one); got != want {
		t.Errorf("PDF holds %d pages, want %d", got, want)
	}
}

// A PDF of the same matches printed together holds the pages of each printed
// alone, none blank between them.
func TestPDFRealMatchesTogetherHaveNoBlankPage(t *testing.T) {
	db, all := realMatches(t)
	var ids []int64
	for _, f := range realFiles {
		ids = append(ids, all[f])
	}
	o := printsheet.DefaultMatchOptions()
	alone := 0
	for _, id := range ids {
		_, rep, err := database.MatchSheetPDF(context.Background(), db, []int64{id}, o)
		if err != nil {
			t.Fatal(err)
		}
		alone += rep.Pages
	}
	pdf, rep, err := database.MatchSheetPDF(context.Background(), db, ids, o)
	if err != nil {
		t.Fatal(err)
	}
	n := strings.Count(string(pdf), "/Type /Page\n") + strings.Count(string(pdf), "/Type /Page/") + strings.Count(string(pdf), "/Type /Page ")
	t.Logf("alone=%d together report=%d pdf=%d", alone, rep.Pages, n)
	if rep.Pages != alone || n != alone {
		t.Errorf("together: report %d, pdf %d pages; alone: %d", rep.Pages, n, alone)
	}
}

func TestPDFSynthMatchesTogetherHaveNoBlankPage(t *testing.T) {
	o := printsheet.DefaultMatchOptions()
	mk := func() []*printsheet.MatchSheet {
		return []*printsheet.MatchSheet{
			synthMatch(t, 25, 40, 18, 60, [2]string{"A", "B"}, 0),
			synthMatch(t, 5, 1, 420, 30, [2]string{"A", "B"}, 0),
			synthMatch(t, 7, 4, 20, 20, [2]string{"A", "B"}, 16000),
		}
	}
	count := func(b []byte) int {
		return strings.Count(string(b), "/Type /Page\n") + strings.Count(string(b), "/Type /Page/") + strings.Count(string(b), "/Type /Page ")
	}
	alone := 0
	for _, m := range mk() {
		pdf, rep, err := pdfgo.MatchPDF([]*printsheet.MatchSheet{m}, o, pdfgo.DefaultFonts())
		if err != nil {
			t.Fatal(err)
		}
		if count(pdf) != rep.Pages {
			t.Errorf("alone: pdf %d, report %d", count(pdf), rep.Pages)
		}
		alone += rep.Pages
	}
	pdf, rep, err := pdfgo.MatchPDF(mk(), o, pdfgo.DefaultFonts())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("alone=%d together report=%d pdf=%d", alone, rep.Pages, count(pdf))
	if rep.Pages != alone || count(pdf) != alone {
		t.Errorf("together: report %d, pdf %d; alone %d", rep.Pages, count(pdf), alone)
	}
}
