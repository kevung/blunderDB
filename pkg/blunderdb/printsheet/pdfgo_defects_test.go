package printsheet_test

import (
	"slices"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet/pdfgo"
)

// The browser path this package replaced printed a blank page after every
// full sheet followed by another, gave up on a 16 000-character comment
// past its 90 s delay, and cut off part of the transcription of a long
// match. These tests hold the pure Go layout free of all three.

func matchPDF(t *testing.T, lang string, sheets ...*printsheet.MatchSheet) pdfgo.Report {
	t.Helper()
	o := printsheet.DefaultMatchOptions()
	o.Language = lang
	pdf, rep, err := pdfgo.MatchPDF(sheets, o, pdfgo.DefaultFonts())
	if err != nil || len(pdf) == 0 {
		t.Fatalf("no PDF: %v", err)
	}
	for i, over := range rep.Overflow {
		if over {
			t.Errorf("page %d of %d: content past a margin", i+1, rep.Pages)
		}
	}
	return rep
}

// TestPDFGoNoBlankPageBetweenFullSheets: two matches print exactly the
// pages each prints alone.
func TestPDFGoNoBlankPageBetweenFullSheets(t *testing.T) {
	long := synthMatch(t, 5, 1, 420, 30, [2]string{"Alpha", "Bravo"}, 0)
	one := matchPDF(t, "en", long).Pages
	if one < 2 {
		t.Fatalf("the long game takes %d page, want a full sheet and more", one)
	}
	if two := matchPDF(t, "en", long, long).Pages; two != 2*one {
		t.Errorf("two matches: %d pages, want %d", two, 2*one)
	}
}

// TestPDFGoLongCommentGoesOn: a 16 000-character comment is cut at a word
// and goes on over further sheets, well before the 90 s the browser path gave
// up at. The bound leaves room for the race detector and the coverage counters
// on a slow runner.
func TestPDFGoLongCommentGoesOn(t *testing.T) {
	start := time.Now()
	rep := matchPDF(t, "fr", synthMatch(t, 7, 4, 20, 20, [2]string{"Maximilian-Alexander Hohenzollern-Sigmaringen", "Παπαδόπουλος-Κωνσταντινίδης"}, 16000))
	if took := time.Since(start); took > time.Minute {
		t.Errorf("took %v", took)
	}
	if rep.Pages < 3 {
		t.Errorf("%d pages: the comment did not go on over further sheets", rep.Pages)
	}
}

// TestPDFGoLongTranscriptionNothingHidden: a 25-point match of 40 games
// does not fit one sheet even as running text; it goes on over further
// sheets, nothing past a margin.
func TestPDFGoLongTranscriptionNothingHidden(t *testing.T) {
	rep := matchPDF(t, "de", synthMatch(t, 25, 40, 18, 60, [2]string{"Maximilian-Alexander Hohenzollern-Sigmaringen", "Bartholomäus Wolkenstein-Trostburg"}, 0))
	if rep.Pages < 2 {
		t.Errorf("%d page: the transcription did not go on", rep.Pages)
	}
}

// TestPDFGoScripts: the embedded faces print the app's languages and the
// players' names in Latin, Greek, Cyrillic and Japanese — kanji of both
// JIS levels among them — without a substitute; a name in a script no face
// holds prints readably (Hangul romanized, any other as its code point),
// and the report names those characters.
func TestPDFGoScripts(t *testing.T) {
	covered := [2]string{"Ελευθέριος Ξανθόπουλος", "Дмитрий Щербаков"}
	for _, lang := range printsheet.Languages() {
		rep := matchPDF(t, lang, synthMatch(t, 7, 2, 10, 6, covered, 0))
		if len(rep.Substituted) > 0 {
			t.Errorf("%s: substituted %q", lang, string(rep.Substituted))
		}
	}
	if rep := matchPDF(t, "ja", synthMatch(t, 7, 2, 10, 6, [2]string{"山田太郎・鬱金", "ｶﾀｶﾅ　ひらがな「」"}, 0)); len(rep.Substituted) > 0 {
		t.Errorf("ja: substituted %q", string(rep.Substituted))
	}
	rep := matchPDF(t, "en", synthMatch(t, 7, 2, 10, 6, [2]string{"김철수", "محمد"}, 0))
	want := []rune("김철수محمد")
	slices.Sort(want)
	want = slices.Compact(want)
	if !slices.Equal(rep.Substituted, want) {
		t.Errorf("substituted %q, want %q", string(rep.Substituted), string(want))
	}
}
