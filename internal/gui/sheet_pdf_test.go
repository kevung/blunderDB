package gui

import "testing"

// A sheet goes only to an absolute .pdf or .html path, the one the save
// dialog gave.
func TestCheckSheetPath_RefusesARelativeOrForeignPath(t *testing.T) {
	for _, p := range []string{"sheet.pdf", "sheet.html", "/tmp/sheet.txt", "/tmp/sheet"} {
		if _, err := checkSheetPath(p); err == nil {
			t.Errorf("checkSheetPath(%q) accepted", p)
		}
	}
	for p, want := range map[string]bool{"/tmp/sheet.pdf": true, "/tmp/sheet.PDF": true, "/tmp/sheet.html": false} {
		if pdf, err := checkSheetPath(p); err != nil || pdf != want {
			t.Errorf("checkSheetPath(%q) = %v, %v", p, pdf, err)
		}
	}
}
