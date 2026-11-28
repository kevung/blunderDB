package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet/pdfgo"
)

// isPDFPath tells the printed commands' two outputs apart: a .pdf output is
// drawn as a PDF (package pdfgo, the interface's PDF), any other is the
// self-contained HTML page.
func isPDFPath(p string) bool { return strings.EqualFold(filepath.Ext(p), ".pdf") }

// warnSubstituted names on stderr the characters no embedded face holds,
// printed as their substitute (romanized Hangul, a code point).
func warnSubstituted(rep pdfgo.Report) {
	if len(rep.Substituted) > 0 {
		fmt.Fprintf(os.Stderr, "No embedded font holds %d characters, printed as substitutes: %s\n", len(rep.Substituted), string(rep.Substituted))
	}
}
