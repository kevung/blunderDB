package database

import (
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/document"
)

// Verdicts that cannot be carried never cost the reading: the final Relevé
// comes back as the reading gave it, with a warning.
func TestCarryDocumentVerdictsFailureKeepsReading(t *testing.T) {
	releve := func(sha string, verified bool) string {
		r := &document.Releve{Format: document.Format, Version: document.Version,
			Document: document.Source{Title: "x", SHA256: strings.Repeat(sha, 64), Pages: 1},
			Entries: []document.Entry{{Rank: 1, Page: 1, Position: "XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10",
				Checkers: document.ToVerify, Context: document.ContextRead, Verified: verified}}}
		out, err := r.Encode()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	final := releve("a", false)
	for name, former := range map[string]string{"other document": releve("b", true), "unreadable": "{"} {
		res, err := (&Database{}).CarryDocumentVerdicts("", final, former)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if res.Releve != final || res.Warning == "" || res.Carried.Entries != 0 {
			t.Errorf("%s: carried %+v, warning %q", name, res.Carried, res.Warning)
		}
	}
}
