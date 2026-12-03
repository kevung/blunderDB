package gui

import (
	"path/filepath"
	"testing"
)

// A sheet goes only to an absolute .pdf or .html path, the one the save
// dialog gave.
func TestCheckSheetPath_RefusesARelativeOrForeignPath(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"sheet.pdf", "sheet.html", filepath.Join(dir, "sheet.txt"), filepath.Join(dir, "sheet")} {
		if _, err := checkSheetPath(p); err == nil {
			t.Errorf("checkSheetPath(%q) accepted", p)
		}
	}
	for p, want := range map[string]bool{filepath.Join(dir, "sheet.pdf"): true, filepath.Join(dir, "sheet.PDF"): true, filepath.Join(dir, "sheet.html"): false} {
		if pdf, err := checkSheetPath(p); err != nil || pdf != want {
			t.Errorf("checkSheetPath(%q) = %v, %v", p, pdf, err)
		}
	}
}
