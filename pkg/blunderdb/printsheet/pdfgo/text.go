package pdfgo

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/signintech/gopdf"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Fonts are the TrueType faces a sheet is drawn with. A face missing a glyph
// hands it to CJK, as a browser falls back on a system font; a glyph no face
// holds prints as its code point (U+XXXX), never as an empty box. Archive is
// the face of the paper archive page (sans-serif there).
type Fonts struct {
	Regular, Bold, Italic, Mono, CJK, Archive []byte
}

// The faces are embedded gzipped: they are most of what printing adds to
// the binary, and gzip halves them.
var (
	//go:embed fonts/LiberationSans-Regular.ttf.gz
	liberationRegular []byte
	//go:embed fonts/LiberationSans-Bold.ttf.gz
	liberationBold []byte
	//go:embed fonts/LiberationSans-Italic.ttf.gz
	liberationItalic []byte
	//go:embed fonts/DejaVuSansMono-Bold.ttf.gz
	dejaVuMono []byte
	//go:embed fonts/NotoSansJP-Regular-JIS.ttf.gz
	notoSansJP []byte

	defaultFonts = sync.OnceValue(func() Fonts {
		return Fonts{Regular: gunzip(liberationRegular), Bold: gunzip(liberationBold), Italic: gunzip(liberationItalic),
			Mono: gunzip(dejaVuMono), CJK: gunzip(notoSansJP)}
	})
)

func gunzip(b []byte) []byte {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		panic("pdfgo: embedded face: " + err.Error())
	}
	out, err := io.ReadAll(r)
	if err != nil {
		panic("pdfgo: embedded face: " + err.Error())
	}
	return out
}

// DefaultFonts are the embedded faces: Liberation Sans (SIL OFL), the face
// the browser printed the sheets in on Linux, for Latin, Greek and Cyrillic;
// DejaVu Sans Mono for the ArkIDs; Noto Sans JP (SIL OFL) for Japanese, cut
// down to the kana, the kanji of JIS X 0208 levels 1 and 2, its symbols and
// the full-width forms. Japanese bold falls back on the regular weight.
func DefaultFonts() Fonts { return defaultFonts() }

// FontsFromDir reads sans.ttf, sans-bold.ttf, sans-italic.ttf, mono-bold.ttf,
// cjk.ttf and archive.ttf from dir; a missing face keeps its default.
func FontsFromDir(dir string) (Fonts, error) {
	f := DefaultFonts()
	for name, dst := range map[string]*[]byte{"sans.ttf": &f.Regular, "sans-bold.ttf": &f.Bold, "sans-italic.ttf": &f.Italic,
		"mono-bold.ttf": &f.Mono, "cjk.ttf": &f.CJK, "archive.ttf": &f.Archive} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return f, err
		}
		*dst = b
	}
	return f, nil
}

type face int

const (
	fReg face = iota
	fBold
	fItal
	fMono
	fCJK
	fArch
	nFaces
)

const ptMM = 25.4 / 72

// Colours of the style sheet.
const (
	ink  = 0x11
	soft = 0x55
	rule = 0xaa
	dim  = 0x99
)

// writer holds the document and the metrics of its faces.
type writer struct {
	gp     *gopdf.GoPdf
	fonts  [nFaces]*sfnt.Font
	asc    [nFaces]float64 // em
	desc   [nFaces]float64 // em
	buf    sfnt.Buffer
	widths map[wkey]float64
	glyph  map[gkey]bool
	curF   face
	curS   float64
	maxY   float64 // the lowest point drawn on the current page
	maxX   float64 // the rightmost end of a text drawn on the current page
	// missing holds the characters no face holds, printed as substitutes.
	missing map[rune]bool
}

type wkey struct {
	f face
	s string
}

type gkey struct {
	f face
	r rune
}

func newWriter(fs Fonts) (*writer, error) {
	w := &writer{gp: &gopdf.GoPdf{}, widths: map[wkey]float64{}, glyph: map[gkey]bool{}, curF: -1}
	w.gp.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4, Unit: gopdf.UnitMM})
	data := [nFaces][]byte{fs.Regular, fs.Bold, fs.Italic, fs.Mono, fs.CJK, fs.Archive}
	if data[fArch] == nil {
		data[fArch] = fs.Regular
	}
	for i, d := range data {
		if d == nil {
			continue
		}
		f, err := sfnt.Parse(d)
		if err != nil {
			return nil, fmt.Errorf("pdfgo: face %d: %w", i, err)
		}
		upem := fixed.Int26_6(f.UnitsPerEm())
		m, err := f.Metrics(&w.buf, upem, font.HintingNone)
		if err != nil {
			return nil, err
		}
		w.fonts[i] = f
		w.asc[i] = float64(m.Ascent) / float64(upem)
		w.desc[i] = float64(m.Descent) / float64(upem)
		if err := w.gp.AddTTFFontData(faceName(face(i)), d); err != nil {
			return nil, fmt.Errorf("pdfgo: face %d: %w", i, err)
		}
	}
	return w, nil
}

func faceName(f face) string { return fmt.Sprintf("f%d", f) }

func (w *writer) has(f face, r rune) bool {
	k := gkey{f, r}
	if v, ok := w.glyph[k]; ok {
		return v
	}
	v := false
	if w.fonts[f] != nil {
		g, err := w.fonts[f].GlyphIndex(&w.buf, r)
		v = err == nil && g != 0
	}
	w.glyph[k] = v
	return v
}

// run is text drawn in one face.
type run struct {
	text string
	f    face
}

// runs splits s where a glyph falls back to the CJK face, and writes a
// glyph no face holds as its substitute, noted in missing.
func (w *writer) runs(f face, s string) []run {
	var out []run
	var b strings.Builder
	cur := f
	for _, r := range s {
		g, sub := f, ""
		switch {
		case w.has(f, r):
		case w.fonts[fCJK] != nil && w.has(fCJK, r):
			g = fCJK
		default:
			sub = substitute(r)
			if w.missing == nil {
				w.missing = map[rune]bool{}
			}
			w.missing[r] = true
			if sub == "" {
				continue
			}
		}
		if g != cur && b.Len() > 0 {
			out = append(out, run{b.String(), cur})
			b.Reset()
		}
		cur = g
		if sub != "" {
			b.WriteString(sub)
		} else {
			b.WriteRune(r)
		}
	}
	if b.Len() > 0 {
		out = append(out, run{b.String(), cur})
	}
	return out
}

func (w *writer) setFont(f face, sizePt float64) {
	if f == w.curF && sizePt == w.curS {
		return
	}
	_ = w.gp.SetFont(faceName(f), "", sizePt)
	w.curF, w.curS = f, sizePt
}

// width is the advance of s in mm at sizePt.
func (w *writer) width(f face, sizePt float64, s string) float64 {
	total := 0.0
	for _, r := range w.runs(f, s) {
		k := wkey{r.f, r.text}
		v, ok := w.widths[k]
		if !ok {
			w.setFont(r.f, 1000)
			v, _ = w.gp.MeasureTextWidth(r.text)
			v /= 1000
			w.widths[k] = v
		}
		total += v * sizePt
	}
	return total
}

func (w *writer) text(f face, sizePt float64, gray uint8, x, baseline float64, s string) {
	w.gp.SetTextColor(gray, gray, gray)
	for _, r := range w.runs(f, s) {
		w.setFont(r.f, sizePt)
		w.gp.SetXY(x, baseline)
		_ = w.gp.Text(r.text)
		x += w.width(r.f, sizePt, r.text)
	}
	w.maxX = max(w.maxX, x)
	w.mark(baseline + w.desc[f]*sizePt*ptMM)
}

func (w *writer) fill(x, y, wd, h float64, gray uint8) {
	if wd <= 0 || h <= 0 {
		return
	}
	w.gp.SetFillColor(gray, gray, gray)
	w.gp.RectFromUpperLeftWithStyle(x, y, wd, h, "F")
	w.mark(y + h)
}

func (w *writer) mark(y float64) {
	if y > w.maxY {
		w.maxY = y
	}
}

// span is a piece of inline text in one style.
type span struct {
	text  string
	f     face
	scale float64 // of the body size; 0 is 1
	gray  uint8   // 0 is ink
	under bool
	badge int     // 1 a black number, 2 a framed one
	ml    float64 // left margin, em of the span
	brk   bool    // a forced line break before it
}

func (s span) size(fs float64) float64 {
	if s.scale == 0 {
		return fs
	}
	return fs * s.scale
}

func (s span) color() uint8 {
	if s.gray == 0 {
		return ink
	}
	return s.gray
}

// token is an unbreakable piece of a line.
type token struct {
	sp    span
	w     float64
	space bool
	brk   bool // a line may break before it
	force bool // a line must break before it
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || (r >= 0x3000 && r <= 0x303f) || (r >= 0xff00 && r <= 0xffef)
}

// badge geometry, em of the badge's size.
const (
	badgeScale  = 0.82
	badgePad    = 0.3
	badgeBorder = 0.4 * ptMM
)

func (w *writer) tokens(spans []span, fs float64) []token {
	var out []token
	prevBreak := true
	for _, s := range spans {
		size := s.size(fs)
		if s.badge > 0 {
			bs := fs * badgeScale
			tw := w.width(fBold, bs, s.text) + 2*badgePad*bs*ptMM + 2*badgeBorder + s.ml*bs*ptMM
			out = append(out, token{sp: s, w: tw, brk: prevBreak, force: s.brk})
			prevBreak = false
			continue
		}
		force := s.brk
		first := true
		emit := func(text string, space, cjk bool) {
			sp := s
			sp.text = text
			if !first {
				sp.ml = 0
			}
			wd := w.width(s.f, size, text)
			if first {
				wd += s.ml * size * ptMM
			}
			out = append(out, token{sp: sp, w: wd, space: space, brk: prevBreak || space || cjk, force: force})
			force, first = false, false
			prevBreak = space || cjk
		}
		var b strings.Builder
		flush := func() {
			if b.Len() > 0 {
				emit(b.String(), false, false)
				b.Reset()
			}
		}
		for _, r := range s.text {
			switch {
			case r == '\n':
				flush()
				force, prevBreak = true, true
			case r == ' ':
				flush()
				emit(" ", true, false)
			case isCJK(r):
				flush()
				emit(string(r), false, true)
			case r == '-' && b.Len() > 0 && unicode.IsLetter(lastRune(b.String())):
				// A line may break after the hyphen of a compound word, as
				// the browser breaks "Maximilian-Alexander".
				b.WriteRune(r)
				flush()
				prevBreak = true
			default:
				b.WriteRune(r)
			}
		}
		flush()
		if force && s.text != "" { // a span ending on a newline breaks before the next
			out = append(out, token{sp: span{f: s.f}, force: true, brk: true})
		}
	}
	return out
}

// line is a laid line: its tokens and its width without the spaces it ends on.
type line struct {
	toks []token
	w    float64
}

// wrap breaks tokens into lines of at most width mm; a word wider than
// width stays whole on its own line.
func wrap(toks []token, width float64) []line {
	var lines []line
	var cur line
	curW := 0.0
	push := func() {
		for len(cur.toks) > 0 && cur.toks[len(cur.toks)-1].space {
			curW -= cur.toks[len(cur.toks)-1].w
			cur.toks = cur.toks[:len(cur.toks)-1]
		}
		cur.w = curW
		lines = append(lines, cur)
		cur, curW = line{}, 0
	}
	for i := 0; i < len(toks); {
		t := toks[i]
		if t.force && (len(cur.toks) > 0 || len(lines) > 0 || i > 0) {
			push()
		}
		if t.space {
			if len(cur.toks) > 0 {
				cur.toks = append(cur.toks, t)
				curW += t.w
			}
			i++
			continue
		}
		j, ww := i+1, t.w
		for j < len(toks) && !toks[j].brk && !toks[j].force {
			ww += toks[j].w
			j++
		}
		trail := curW
		for k := len(cur.toks) - 1; k >= 0 && cur.toks[k].space; k-- {
			trail -= cur.toks[k].w
		}
		if len(cur.toks) > 0 && trail+ww > width+1e-6 && hasInk(cur.toks) {
			push()
		}
		cur.toks = append(cur.toks, toks[i:j]...)
		curW += ww
		i = j
	}
	if len(cur.toks) > 0 || len(lines) == 0 {
		push()
	}
	return lines
}

func hasInk(ts []token) bool {
	for _, t := range ts {
		if !t.space {
			return true
		}
	}
	return false
}

// para is a wrapped paragraph at body size fs, line height lh mm.
type para struct {
	lines []line
	fs    float64
	lh    float64
	f     face // the face whose metrics place the baseline
}

func (w *writer) para(spans []span, fs, width float64) para {
	if len(spans) == 0 {
		return para{fs: fs, lh: 1.2 * fs * ptMM}
	}
	return para{lines: wrap(w.splitWide(w.tokens(spans, fs), fs, width), width), fs: fs, lh: 1.2 * fs * ptMM, f: fReg}
}

// splitWide cuts a word wider than width wherever it must, as the style
// sheet's overflow-wrap does: a long name in a narrow column wraps rather
// than running past the margin, off the paper.
func (w *writer) splitWide(toks []token, fs, width float64) []token {
	var out []token
	for _, t := range toks {
		if t.w <= width+1e-6 || t.space || t.sp.badge > 0 || utf8.RuneCountInString(t.sp.text) < 2 {
			out = append(out, t)
			continue
		}
		size := t.sp.size(fs)
		first := true
		rest := []rune(t.sp.text)
		for len(rest) > 0 {
			n := 1
			for n < len(rest) && w.width(t.sp.f, size, string(rest[:n+1])) <= width {
				n++
			}
			sp := t.sp
			sp.text = string(rest[:n])
			tok := token{sp: sp, w: w.width(sp.f, size, sp.text), brk: true}
			if first {
				tok.brk, tok.force = t.brk, t.force
				tok.w += sp.ml * size * ptMM
			} else {
				tok.sp.ml = 0
			}
			out = append(out, tok)
			rest, first = rest[n:], false
		}
	}
	return out
}

func lastRune(s string) rune {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

func (p para) height() float64 { return float64(len(p.lines)) * p.lh }

// maxWidth is the widest line.
func (p para) maxWidth() float64 {
	m := 0.0
	for _, l := range p.lines {
		m = max(m, l.w)
	}
	return m
}

// baseline of a line of height lh in face f at size fs: CSS half-leading.
// The browser rounds a face's ascent and descent to whole CSS pixels.
func (w *writer) baseline(f face, fs, lh float64) float64 {
	px := fs * 96 / 72
	a, d := math.Round(w.asc[f]*px)*25.4/96, math.Round(w.desc[f]*px)*25.4/96
	return (lh-(a+d))/2 + a
}

func (w *writer) drawPara(p para, x, y float64, align float64, width float64) {
	for i, l := range p.lines {
		lx := x + (width-l.w)*align
		w.drawLine(l, lx, y+float64(i)*p.lh, p.fs, p.lh)
	}
}

func (w *writer) drawLine(l line, x, top, fs, lh float64) {
	// The strut is the body's; a larger span lowers the baseline as a
	// browser's line box does.
	bfs := fs
	for _, t := range l.toks {
		if t.sp.badge == 0 && t.sp.text != "" {
			bfs = max(bfs, t.sp.size(fs))
		}
	}
	base := top + w.baseline(fReg, bfs, lh)
	for _, t := range l.toks {
		s := t.sp
		if t.space || s.text == "" {
			x += t.w
			continue
		}
		size := s.size(fs)
		if s.badge > 0 {
			bs := fs * badgeScale
			x += s.ml * bs * ptMM
			tw := w.width(fBold, bs, s.text)
			bw := tw + 2*badgePad*bs*ptMM + 2*badgeBorder
			bt := base - w.asc[fBold]*bs*ptMM - badgeBorder
			bh := (w.asc[fBold]+w.desc[fBold])*bs*ptMM + 2*badgeBorder
			w.drawBadge(x, bt, bw, bh, bs, s.badge)
			col := uint8(0xff)
			if s.badge == 2 {
				col = ink
			}
			w.text(fBold, bs, col, x+badgeBorder+badgePad*bs*ptMM, base, s.text)
			x += bw
			continue
		}
		x += s.ml * size * ptMM
		w.text(s.f, size, s.color(), x, base, s.text)
		tw := w.width(s.f, size, s.text)
		if s.under {
			w.fill(x, base+0.1*size*ptMM, tw, 0.06*size*ptMM, s.color())
		}
		x += tw
	}
}

func (w *writer) drawBadge(x, y, wd, h, bs float64, kind int) {
	r := 0.25 * bs * ptMM
	w.gp.SetLineWidth(badgeBorder)
	w.gp.SetStrokeColor(ink, ink, ink)
	if kind == 1 {
		w.gp.SetFillColor(ink, ink, ink)
	} else {
		w.gp.SetFillColor(0xff, 0xff, 0xff)
	}
	style := "FD"
	h2 := badgeBorder / 2
	_ = w.gp.Rectangle(x+h2, y+h2, x+wd-h2, y+h-h2, style, r, 6)
	w.mark(y + h)
}

// flexPair lays two paragraphs side by side in width, gap apart, the second
// against the right edge: a flex row with justify-content: space-between.
// When their widest lines do not fit, both shrink in proportion to them, as
// flex-shrink does, never below their longest word.
func (w *writer) flexPair(left, right []span, fs, width, gap float64) (para, para, float64, float64) {
	lb := w.para(left, fs, 1e6).maxWidth()
	rb := w.para(right, fs, 1e6).maxWidth()
	if len(right) == 0 {
		rb = 0
	}
	lw, rw := lb, rb
	if over := lb + rb + gap - width; over > 0 && lb+rb > 0 {
		lmin, rmin := w.minContent(left, fs), w.minContent(right, fs)
		lw = max(lmin, lb-over*lb/(lb+rb))
		rw = max(rmin, width-gap-lw)
		if lw+rw+gap > width {
			lw = max(lmin, width-gap-rw)
		}
	}
	return w.para(left, fs, lw), w.para(right, fs, rw), lw, rw
}

// minContent is the widest unbreakable piece of spans.
func (w *writer) minContent(spans []span, fs float64) float64 {
	if len(spans) == 0 {
		return 0
	}
	m := 0.0
	for _, l := range wrap(w.tokens(spans, fs), 0) {
		m = max(m, l.w)
	}
	return m
}
