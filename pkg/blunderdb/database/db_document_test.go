package database

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/document"
)

func TestAnalyzeDocumentReportsProgressAndIsTracked(t *testing.T) {
	d := newTestDB(t)
	var got []document.Progress
	SetDocumentProgress(d, func(p document.Progress) { got = append(got, p) })
	var kinds []string
	SetTaskTracker(d, func(kind, label string, cancel func()) func(error) {
		kinds = append(kinds, kind)
		if cancel == nil {
			t.Error("a document reading must be cancellable")
		}
		return func(error) {}
	})
	out, err := d.AnalyzeDocument("pkg/blunderdb/document/testdata/xg-diagrammes.pdf", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "entries") {
		t.Fatalf("no relevé: %.80s", out)
	}
	if len(got) == 0 || got[len(got)-1].Page != got[len(got)-1].Pages {
		t.Fatalf("progress = %+v, want it to end on the last page", got)
	}
	if len(kinds) != 1 || kinds[0] != TaskImport {
		t.Fatalf("tracked kinds = %v", kinds)
	}
}

func TestDocumentVerificationKeepsItsProgressBesideTheDocument(t *testing.T) {
	d := newTestDB(t)
	data, err := os.ReadFile("pkg/blunderdb/document/testdata/xg-diagrammes.pdf")
	if err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(t.TempDir(), "livre.pdf")
	if err := os.WriteFile(pdf, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := d.LoadDocumentReleve(pdf); err != nil || got != "" {
		t.Fatalf("no relevé yet: %q %v", got, err)
	}
	releve, err := d.AnalyzeDocument(pdf, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if dst, err := d.SaveDocumentReleve(pdf, releve); err != nil || dst != pdf+document.SidecarSuffix {
		t.Fatalf("saved to %q: %v", dst, err)
	}
	sheet, err := d.DocumentSheet(releve)
	if err != nil || len(sheet) == 0 {
		t.Fatalf("sheet: %v %v", sheet, err)
	}
	out, err := d.VerifyDocumentEntry(pdf, releve, sheet[0].Rank, true, "")
	if err != nil {
		t.Fatal(err)
	}
	kept, err := d.LoadDocumentReleve(pdf)
	if err != nil || kept != out {
		t.Fatalf("the verdict was not kept beside the document: %v", err)
	}
	if again, _ := d.DocumentSheet(kept); !again[0].Verified {
		t.Error("rank 1 not verified once read back")
	}
	if _, err := d.DocumentDiagramImage(pdf, 1, 0.1, 0.1, 0.5, 0.3); !errors.Is(err, document.ErrNoPageImage) {
		t.Errorf("a board-font page has no image: %v", err)
	}
	url, err := d.DocumentDiagramImage("pkg/blunderdb/document/testdata/sans-pips", 1, 0.1, 0.1, 0.5, 0.3)
	if err != nil || !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Errorf("crop of a page image: %.40q %v", url, err)
	}
}

func TestDocumentReplayProposesNothingWithoutAMark(t *testing.T) {
	d := newTestDB(t)
	pdf := "pkg/blunderdb/document/testdata/xg-diagrammes.pdf"
	releve, err := d.AnalyzeDocument(pdf, "", "")
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := d.DocumentSheet(releve)
	if err != nil || len(sheet) == 0 {
		t.Fatalf("sheet: %v %v", sheet, err)
	}
	rp, err := d.ProposeDocumentReplay(releve, sheet[0].Rank, sheet[0].Position)
	if err != nil || len(rp.Rules) != 0 || len(rp.Changes) != 0 {
		t.Fatalf("a read with no kept mark proposed %+v (%v)", rp, err)
	}
	stale := []document.ReplayChange{{Rank: sheet[0].Rank, From: "-a----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10", To: sheet[0].Position}}
	if _, err := d.ApplyDocumentReplay("", releve, stale); !errors.Is(err, document.ErrInvalid) {
		t.Fatalf("a change whose entry moved since: %v, want ErrInvalid", err)
	}
}

func TestAddDocumentDiagramIsKeptBesideTheDocument(t *testing.T) {
	d := newTestDB(t)
	dir := filepath.Join(t.TempDir(), "sans-pips")
	if err := os.CopyFS(dir, os.DirFS("pkg/blunderdb/document/testdata/sans-pips")); err != nil {
		t.Fatal(err)
	}
	releve, err := d.AnalyzeDocument(dir, "", "")
	if err != nil {
		t.Fatal(err)
	}
	r, err := document.Decode([]byte(releve))
	if err != nil {
		t.Fatal(err)
	}
	missed := r.Entries[0]
	r.Entries = r.Entries[1:]
	for i := range r.Entries {
		r.Entries[i].Rank = i + 1
	}
	without, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	out, err := d.AddDocumentDiagram(dir, string(without), missed.Page, missed.Rect.X, missed.Rect.Y, missed.Rect.W, missed.Rect.H)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := d.LoadDocumentReleve(dir)
	if err != nil || kept != out {
		t.Fatalf("the added diagram was not kept beside the document: %v", err)
	}
	sheet, err := d.DocumentSheet(out)
	if err != nil || len(sheet) != len(r.Entries)+1 || sheet[0].Page != missed.Page {
		t.Fatalf("sheet after the addition: %d entries, %v", len(sheet), err)
	}
	if _, err := d.AddDocumentDiagram(dir, out, missed.Page, missed.Rect.X, missed.Rect.Y, missed.Rect.W, missed.Rect.H); !errors.Is(err, document.ErrAlreadyRead) {
		t.Errorf("the same zone twice: %v, want ErrAlreadyRead", err)
	}
}
