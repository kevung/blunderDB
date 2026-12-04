package ingest_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/arkqr"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/pdfattach"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet/pdfgo"
)

// fullArchiveTest is the answer read from the whole file, with nothing
// skipped: the reference IsArchiveFile must agree with on every file.
func fullArchiveTest(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm", ".pdf":
	default:
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	if arkqr.IsPage(data) {
		return true
	}
	if !ingest.IsPDF(data) {
		return false
	}
	frames, err := ingest.ReadArchive(data)
	return err == nil && len(frames) > 0
}

// pdfWithText is a one-page PDF whose uncompressed content stream shows
// text, so its raw bytes hold that text as it is.
func pdfWithText(text string) []byte {
	stream := "BT /F1 12 Tf 72 720 Td (" + text + ") Tj ET"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return b.Bytes()
}

// IsArchiveFile answers, on every kind of file a person brings, what reading
// the whole file answers: archives printed by the export, pages saved with
// their codes, books, a book quoting the payload's opening in its text, a
// PDF carrying someone else's attachment.
func TestIsArchiveFile_AgreesWithAFullRead(t *testing.T) {
	frames, _, err := arkqr.Frames([][]byte{[]byte("a coded match"), []byte("another one")})
	if err != nil {
		t.Fatal(err)
	}
	codes := make([]arkqr.Code, len(frames))
	for i, f := range frames {
		codes[i] = arkqr.Code{Frame: f, Label: fmt.Sprintf("match %d", i+1)}
	}
	printed, _, err := pdfgo.ArchivePDF("Archive", "test", codes, pdfgo.DefaultFonts())
	if err != nil {
		t.Fatal(err)
	}
	page, err := arkqr.Page("Archive", "test", codes)
	if err != nil {
		t.Fatal(err)
	}
	book := pdfWithText("Chapter 1")
	quoted := pdfWithText(`<script type="application/vnd.blunderdb.archive">`)
	quotedWhole := pdfWithText(`<script type="application/vnd.blunderdb.archive">AAAA</script>`)
	other, err := pdfattach.Attach(book, "notes.txt", "text/plain", []byte("not an archive"))
	if err != nil {
		t.Fatal(err)
	}
	corrupt, err := pdfattach.Attach(book, "blunderdb-archive.html", "text/html",
		[]byte(`<script type="application/vnd.blunderdb.archive">!!not base64</script>`))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		data []byte
		want bool
	}{
		{"printed.pdf", printed, true},
		{"page.html", page, true},
		{"page.htm", page, true},
		{"page.txt", page, false},
		{"book.pdf", book, false},
		{"quoted.pdf", quoted, false},
		{"quoted-whole.pdf", quotedWhole, true},
		{"other-attachment.pdf", other, false},
		// Its attachment is stored as it is: the raw bytes hold the whole
		// payload element, which a full read takes for an archive page.
		{"corrupt-attachment.pdf", corrupt, true},
		{"notes.html", []byte("<html></html>"), false},
		{"empty.pdf", nil, false},
	}
	dir := t.TempDir()
	for _, c := range cases {
		p := filepath.Join(dir, c.name)
		if err := os.WriteFile(p, c.data, 0o600); err != nil {
			t.Fatal(err)
		}
		ref := fullArchiveTest(p)
		if ref != c.want {
			t.Fatalf("%s: the full read answers %v, the case expects %v", c.name, ref, c.want)
		}
		for _, chunk := range []int{1, 7, 64, 1 << 20} {
			restore := ingest.SetMarkerChunk(chunk)
			got := ingest.IsArchiveFile(p)
			restore()
			if got != ref {
				t.Errorf("%s, chunks of %d: IsArchiveFile = %v, a full read %v", c.name, chunk, got, ref)
			}
		}
	}
}

// The documents of the tuning bench, when present on this machine: real
// books, none an archive, each answered as a full read answers it.
func TestIsArchiveFile_AgreesOnTheBench(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	paths, _ := filepath.Glob(filepath.Join(home, "bkgm/bancs/import-document/ergonomie-2026-12/f/docs/*.pdf"))
	if len(paths) == 0 {
		t.Skip("no bench document on this machine")
	}
	for _, p := range paths {
		if got, ref := ingest.IsArchiveFile(p), fullArchiveTest(p); got != ref {
			t.Errorf("%s: IsArchiveFile = %v, a full read %v", filepath.Base(p), got, ref)
		}
	}
}
