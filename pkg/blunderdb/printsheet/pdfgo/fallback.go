package pdfgo

import (
	"fmt"
	"unicode"
)

// A character no embedded face holds — a player's name in Hangul, Arabic,
// Thai, a Chinese character outside JIS X 0208 — must still print as
// something a reader can act on: Hangul as its Revised Romanization, any
// other one as its code point. An empty box would lose the name silently.

var (
	hangulInitial = [...]string{"g", "kk", "n", "d", "tt", "r", "m", "b", "pp", "s", "ss", "", "j", "jj", "ch", "k", "t", "p", "h"}
	hangulMedial  = [...]string{"a", "ae", "ya", "yae", "eo", "e", "yeo", "ye", "o", "wa", "wae", "oe", "yo", "u", "wo", "we", "wi", "yu", "eu", "ui", "i"}
	hangulFinal   = [...]string{"", "k", "k", "k", "n", "n", "n", "t", "l", "k", "m", "l", "l", "l", "p", "l", "m", "p", "p", "t", "t", "ng", "t", "t", "k", "t", "p", "t"}
)

// substitute is what prints in place of r, which no face holds; "" for a
// character that prints nothing anyway (a control or format character).
func substitute(r rune) string {
	if r >= 0xAC00 && r <= 0xD7A3 {
		i := int(r - 0xAC00)
		return hangulInitial[i/588] + hangulMedial[i%588/28] + hangulFinal[i%28]
	}
	if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
		return ""
	}
	return fmt.Sprintf("[U+%04X]", r)
}
