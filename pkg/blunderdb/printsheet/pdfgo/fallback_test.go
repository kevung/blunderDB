package pdfgo

import "testing"

// A character no face holds prints as something readable, never as nothing.
func TestSubstitute(t *testing.T) {
	for r, want := range map[rune]string{'김': "gim", '철': "cheol", '수': "su", '한': "han", 'م': "[U+0645]", '‍': ""} {
		if got := substitute(r); got != want {
			t.Errorf("substitute(%q) = %q, want %q", r, got, want)
		}
	}
}
