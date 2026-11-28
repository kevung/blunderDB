package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestCLI_SheetsAsPDF: an --output ending in .pdf gets the interface's PDF
// for the match sheet, the position list (answers overleaf) and the paper
// archive; the archive PDF imports back into another library.
func TestCLI_SheetsAsPDF(t *testing.T) {
	t.Parallel()
	cli, dbPath := setupCLIWithDB(t)
	if err := cli.Run([]string{"import", "--db", dbPath, "--type", "match", "--file", testdataPath("test.mat")}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	runs := map[string][]string{
		"match.pdf":   {"match", "sheet", "--db", dbPath, "--match", "1", "--lang", "ja"},
		"list.pdf":    {"sheet", "--db", dbPath, "--query", "s", "--verso", "--reimport-code"},
		"archive.pdf": {"archive", "export", "--db", dbPath, "--format", "json"},
	}
	for name, args := range runs {
		out := filepath.Join(dir, name)
		captureOut(t, cli, func() {
			if err := cli.Run(append(args, "--output", out)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		})
		b, err := os.ReadFile(out)
		if err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
			t.Fatalf("%s: not a PDF (%v)", name, err)
		}
	}

	other, otherDB := setupCLIWithDB(t)
	out := captureOut(t, other, func() {
		if err := other.Run([]string{"archive", "import", "--db", otherDB, "--format", "json", filepath.Join(dir, "archive.pdf")}); err != nil {
			t.Error(err)
		}
	})
	var imp struct{ Imported []int64 }
	if err := json.Unmarshal([]byte(out), &imp); err != nil || len(imp.Imported) != 1 {
		t.Fatalf("archive PDF import: %+v (%v) in %s", imp, err, out)
	}
}
