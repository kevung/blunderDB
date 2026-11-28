package pdfgo

import (
	"math"
	"strconv"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/arkqr"
	"github.com/kevung/blunderdb/pkg/blunderdb/pdfattach"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet"
)

// ListPDF draws a position list as the fitting script's data-fill layout
// does: every page takes the lines that fit at the smallest size, header and
// legend repeated, a reimport code on the page holding the first line of its
// tranche; with the answers on the back (Verso), each front page is followed
// by the back that carries the same numbers. Then each page is fitted and
// numbered. A list whose codes could not be made says why on its first page.
func ListPDF(l *printsheet.PositionList, o printsheet.PositionsOptions, fonts Fonts) ([]byte, Report, error) {
	var rep Report
	w, err := newWriter(fonts)
	if err != nil {
		return nil, rep, err
	}
	_, c := printsheet.Labels(o.Language)
	verso := o.Verso && o.Analysis
	ll := &listLayout{w: w, l: l, o: o, c: c, verso: verso, inline: o.Analysis && !verso, cache: map[cacheKey]box{}}
	var code []arkqr.Frame
	qs := map[int]*listCode{}
	if o.ReimportCode {
		for _, tc := range l.Codes {
			lc := &listCode{tc: tc}
			for _, f := range tc.Frames {
				mods, err := arkqr.Modules(f)
				if err != nil {
					return nil, rep, err
				}
				lc.mods = append(lc.mods, mods)
			}
			if k := tc.From - 1; k >= 0 && k < len(l.Entries) {
				qs[k] = lc
			}
			code = append(code, tc.Frames...)
		}
	}
	comments := func(e *printsheet.ListEntry) []string {
		var cms []string
		if o.Comments {
			for _, cm := range e.Comments {
				if strings.TrimSpace(cm) != "" {
					cms = append(cms, cm)
				}
			}
		}
		return cms
	}
	es := make([]*de, len(l.Entries))
	var as []*de
	if verso {
		as = make([]*de, len(l.Entries))
	}
	for k, e := range l.Entries {
		if verso {
			es[k] = &de{e: e}
			as[k] = &de{e: e, cms: comments(e), ans: true}
		} else {
			es[k] = &de{e: e, cms: comments(e)}
		}
	}
	pages := ll.paginate(es, as, qs)
	if o.ReimportCode && l.CodeErr != "" {
		pages[0].noCode = printsheet.Label(c, "noCode", "err", l.CodeErr)
	}
	for k, p := range pages {
		fs, _ := fit(ll.content(p))
		num := strconv.Itoa(k+1) + " / " + strconv.Itoa(len(pages))
		w.page(&rep, fs, ll.content(p)(fs), func() {
			const pt = 6.0
			nw := w.width(fReg, pt, num)
			w.text(fReg, pt, soft, pageW-padX-nw, pageH-4-w.desc[fReg]*pt*ptMM-(1.2*pt*ptMM-(w.asc[fReg]+w.desc[fReg])*pt*ptMM)/2, num)
		})
	}
	w.gp.SetInfo(gopdfInfo(l.Title))
	pdf, err := w.finish(&rep)
	if err != nil {
		return nil, rep, err
	}
	if len(code) > 0 {
		pdf, err = pdfattach.Attach(pdf, archiveAttachment, "text/html", []byte(arkqr.EmbedFrames(code)))
	}
	return pdf, rep, err
}

// paginate lays the lines es — and, with the answers on the back, their
// answers as — page by page, each page holding what fits at the smallest
// size. A line taller than a page is cut at a word of its comments and goes
// on over the next one; a long line starts where a page has room rather
// than leaving it nearly empty.
func (ll *listLayout) paginate(es, as []*de, qs map[int]*listCode) []*listPage {
	var pages []*listPage
	for i := 0; ; {
		r := &listPage{}
		pages = append(pages, r)
		var b *listPage
		if as != nil {
			b = &listPage{back: true}
			pages = append(pages, b)
		}
		n := 0
		for i < len(es) {
			e, q := es[i], qs[i]
			var a *de
			if as != nil {
				a = as[i]
			}
			if e != nil {
				r.lines = append(r.lines, e)
			}
			if q != nil {
				r.qrs = append(r.qrs, q)
				qs[i] = nil
			}
			if a != nil {
				b.lines = append(b.lines, a)
			}
			if e == nil && a != nil && n == 0 && b != nil {
				// An answer going on past its back: the front of this sheet,
				// empty otherwise, carries it first, then its back.
				b.lines = b.lines[:len(b.lines)-1]
				r.lines = append(r.lines, a)
				if ll.fitsMin(r) {
					i++
					n++
					continue
				}
				rest := ll.split(a, r)
				if rest == nil {
					i++
					continue
				}
				b.lines = append(b.lines, rest)
				if ll.fitsMin(b) {
					i++
					n++
					continue
				}
				if as[i] = ll.split(rest, b); as[i] == nil {
					i++
				}
				break
			}
			okR, okB := ll.fitsMin(r), b == nil || ll.fitsMin(b)
			if okR && okB {
				i++
				n++
				continue
			}
			if n > 0 {
				var rest *de
				switch {
				case okB && ll.long(e, r):
					rest = ll.split(e, r)
				case !okB && okR && ll.long(a, b):
					rest = ll.split(a, b)
				}
				if rest == nil {
					if e != nil {
						r.lines = r.lines[:len(r.lines)-1]
					}
					if a != nil {
						b.lines = b.lines[:len(b.lines)-1]
					}
					if q != nil {
						r.qrs = r.qrs[:len(r.qrs)-1]
						qs[i] = q
					}
					break
				}
				if okB {
					es[i] = rest
					if as != nil {
						as[i] = nil
					}
				} else {
					as[i], es[i] = rest, nil
				}
				break
			}
			var rest *de
			if okR {
				rest = ll.split(a, b)
			} else {
				rest = ll.split(e, r)
			}
			switch {
			case rest == nil:
				i++
			case okR:
				as[i], es[i] = rest, nil
			default:
				es[i] = rest
				if as != nil {
					as[i] = nil
				}
			}
			break
		}
		if i >= len(es) {
			return pages
		}
	}
}

type listCode struct {
	tc   printsheet.TrancheCode
	mods [][][]bool
}

type de struct {
	e    *printsheet.ListEntry
	cms  []string
	cont bool
	ans  bool // the line of the answers on the back: number, analysis, comments
	gen  int  // bumped when cms change, for the cache
}

type listPage struct {
	back   bool // the answers of the front page before it
	lines  []*de
	qrs    []*listCode
	noCode string // why the list carries no code, on its first page
}

type cacheKey struct {
	d    *de
	gen  int
	fs   float64
	back bool
}

type listLayout struct {
	w      *writer
	l      *printsheet.PositionList
	o      printsheet.PositionsOptions
	c      map[string]string
	verso  bool // the answers on the back
	inline bool // the analyses on the line
	cache  map[cacheKey]box
}

func (ll *listLayout) fitsMin(p *listPage) bool { return fitsAtMin(ll.content(p)) }

// long: the line's comments are taller than a third of the page and the
// page fits without them.
func (ll *listLayout) long(d *de, p *listPage) bool {
	if d == nil || len(d.cms) == 0 || ll.line(d, printsheet.MinBodyPt, p.back).h <= availH/3 {
		return false
	}
	saved := d.cms
	d.cms = make([]string, len(saved))
	d.gen++
	ok := ll.fitsMin(p)
	d.cms = saved
	d.gen++
	return ok
}

func (ll *listLayout) split(d *de, p *listPage) *de {
	if d == nil {
		return nil
	}
	cms := append([]string(nil), d.cms...)
	d.cms = cms
	rest := cutComments(&d.cms, func() bool { d.gen++; return ll.fitsMin(p) })
	d.gen++
	if len(rest) == 0 {
		return nil
	}
	return &de{e: d.e, cms: rest, cont: true, ans: d.ans}
}

func (ll *listLayout) content(p *listPage) func(fs float64) []box {
	return func(fs float64) []box {
		if p.back {
			return []box{ll.header(fs), ll.answersHead(fs), ll.lines(fs, p)}
		}
		bs := []box{ll.header(fs), ll.legend(fs), ll.lines(fs, p)}
		for _, q := range p.qrs {
			tc := q.tc
			bs = append(bs, codeBlock(ll.w, q.mods, fs, contentW,
				printsheet.Label(ll.c, "reimportRange", "a", strconv.Itoa(tc.From), "b", strconv.Itoa(tc.To)),
				printsheet.Label(ll.c, "bytes", "n", strconv.Itoa(tc.Size)), printsheet.Label(ll.c, "reimportListNote")))
		}
		if p.noCode != "" {
			np := ll.w.para([]span{{text: p.noCode, gray: soft}}, fs, contentW)
			bs = append(bs, box{h: np.height(), mt: em(fs, 0.9), draw: func(x, y float64) { ll.w.drawPara(np, x, y, 0, contentW) }})
		}
		return bs
	}
}

func (ll *listLayout) header(fs float64) box {
	w, c := ll.w, ll.c
	meta := []string{printsheet.Label(c, "nPositions", "n", strconv.Itoa(len(ll.l.Entries)))}
	if ll.verso {
		meta = append(meta, printsheet.Label(c, "versoNote"))
	}
	if !ll.l.Printed.IsZero() {
		meta = append(meta, printsheet.Label(c, "printedOn", "d", ll.l.Printed.Format("2006-01-02")))
	}
	tp := w.para([]span{{text: ll.l.Title, f: fBold, scale: 1.9}}, fs, contentW)
	tp.lh = 1.1 * 1.9 * fs * ptMM
	mp := w.para([]span{{text: strings.Join(meta, " · "), gray: soft}}, fs, contentW)
	h := tp.height() + mp.height()
	pad := em(fs, 0.35)
	return box{h: h + pad + 0.6*ptMM, draw: func(x, y float64) {
		w.drawPara(tp, x, y, 0, contentW)
		w.drawPara(mp, x, y+tp.height(), 0, contentW)
		w.fill(x, y+h+pad, contentW, 0.6*ptMM, ink)
	}}
}

func (ll *listLayout) legend(fs float64) box {
	c := ll.c
	sp := []span{{text: printsheet.Label(c, "lgArk") + " · " + printsheet.Label(c, "lgPips"), gray: soft}}
	if ll.inline {
		sp = append(sp, span{text: " · ", gray: soft})
		sp = append(sp, boldSpans(printsheet.Label(c, "lgAnalysis"), 1)...)
	}
	p := ll.w.para(sp, fs, contentW)
	return ll.w.paraBox(p, contentW, em(fs, 0.3), em(fs, 0.5))
}

// boldSpans are the spans of a label that carries its own <b> (the best
// move in bold), in the soft colour, scaled by scale.
func boldSpans(a string, scale float64) []span {
	var sp []span
	for len(a) > 0 {
		i := strings.Index(a, "<b>")
		j := strings.Index(a, "</b>")
		if i < 0 || j < i {
			sp = append(sp, span{text: a, gray: soft, scale: scale})
			break
		}
		sp = append(sp, span{text: a[:i], gray: soft, scale: scale}, span{text: a[i+3 : j], f: fBold, gray: soft, scale: scale})
		a = a[j+4:]
	}
	return sp
}

// answersHead is the heading of a back page (the .ph rule): Answers, and on
// its right the legend of an analysis, over a rule.
func (ll *listLayout) answersHead(fs float64) box {
	w := ll.w
	hs := 1.15 * fs
	lh := 1.2 * hs * ptMM
	right := w.para(boldSpans(printsheet.Label(ll.c, "lgAnalysis"), 1.15*0.87), fs, contentW)
	left := printsheet.Label(ll.c, "answers")
	return box{h: lh + 0.6*ptMM + em(fs, 0.25), mt: em(fs, 0.8), draw: func(x, y float64) {
		w.text(fBold, hs, ink, x, y+w.baseline(fReg, hs, lh), left)
		if len(right.lines) > 0 {
			rl := right.lines[0]
			w.drawLine(rl, x+contentW-rl.w, y+lh-right.lh, right.fs, right.lh)
		}
		w.fill(x, y+lh, contentW, 0.6*ptMM, ink)
	}}
}

func (ll *listLayout) colGeom(fs float64, back bool) (int, float64, float64) {
	gap := em(fs, 1.6)
	if ll.inline {
		return 2, (contentW - gap) / 2, gap
	}
	col := 27.0
	if back {
		col = 30
	}
	n := max(1, int(math.Floor((contentW+gap)/(em(fs, col)+gap))))
	return n, (contentW - float64(n-1)*gap) / float64(n), gap
}

func (ll *listLayout) lines(fs float64, p *listPage) box {
	n, colW, gap := ll.colGeom(fs, p.back)
	items := make([]box, 0, len(p.lines))
	for _, d := range p.lines {
		items = append(items, ll.line(d, fs, p.back))
	}
	return ll.w.columns(items, n, colW, gap)
}

func (ll *listLayout) line(d *de, fs float64, back bool) box {
	k := cacheKey{d, d.gen, fs, back}
	if b, ok := ll.cache[k]; ok {
		return b
	}
	b := ll.layLine(d, fs, back)
	ll.cache[k] = b
	return b
}

func (ll *listLayout) cubeName(s string) string {
	parts := strings.Split(s, ",")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if l, ok := ll.c[p]; ok {
			parts[i] = l
		} else if l := printsheet.Label(map[string]string{}, p); l != "" {
			parts[i] = l
		} else {
			parts[i] = p
		}
	}
	return strings.Join(parts, ", ")
}

func (ll *listLayout) layLine(d *de, fs float64, back bool) box {
	w := ll.w
	_, colW, _ := ll.colGeom(fs, back)
	lh := 1.2 * fs * ptMM
	var cms []span
	for i, cm := range d.cms {
		if cm == "" {
			continue
		}
		if d.cont && i == 0 {
			cm = "… " + cm
		}
		cms = append(cms, span{text: cm, f: fItal, brk: true})
	}
	if d.cont {
		indent := em(fs, 2.5)
		p := w.para(cms, fs, colW-indent)
		return box{h: p.height(), draw: func(x, y float64) { w.drawPara(p, x+indent, y, 0, colW-indent) }}
	}
	e := d.e
	g := em(fs, 0.6)
	no := strconv.Itoa(e.N)
	noW := max(em(fs, 1.9), w.width(fBold, fs, no))
	if d.ans {
		anW := colW - noW - g
		an := w.para(append(ll.analysis(e, false), cms...), fs, anW)
		above := w.baseline(fReg, fs, lh)
		h := max(an.height(), lh)
		return box{h: h, draw: func(x, y float64) {
			w.text(fBold, fs, ink, x+noW-w.width(fBold, fs, no), y+above, no)
			w.drawPara(an, x+noW+g, y, 0, anW)
		}}
	}
	ntS := 0.93 * fs
	ntW := max(34*w.width(fMono, ntS, "0"), w.width(fMono, ntS, e.ArkID))
	anW := colW - noW - ntW - 2*g
	sp := []span{{text: strconv.Itoa(e.Pips[0]) + "–" + strconv.Itoa(e.Pips[1]), gray: soft}}
	if ll.inline {
		sp = append(sp, ll.analysis(e, true)...)
	}
	sp = append(sp, cms...)
	an := w.para(sp, fs, anW)
	// A flex row aligned on the baseline: each item's line box sits on the
	// shared baseline, and the ArkID's face reaches lower than the body's.
	above := w.baseline(fReg, fs, lh)
	ntLH := 1.2 * ntS * ptMM
	ntAbove := w.baseline(fMono, ntS, ntLH)
	top := max(above, ntAbove)
	h := top + max(an.height()-above, ntLH-ntAbove)
	return box{h: h, draw: func(x, y float64) {
		base := y + top
		y += top - above
		w.text(fBold, fs, ink, x+noW-w.width(fBold, fs, no), base, no)
		w.text(fMono, ntS, ink, x+noW+g, base, e.ArkID)
		w.drawPara(an, x+noW+ntW+2*g, y, 0, anW)
	}}
}

// analysis is the short analysis of a line: the best choice in bold, the
// others with their losses, the chances of winning and of a gammon; lead
// puts the space that follows the pips before it.
func (ll *listLayout) analysis(e *printsheet.ListEntry, lead bool) []span {
	if e.Best == "" {
		return nil
	}
	name := func(s string) string { return s }
	if e.Cube {
		name = ll.cubeName
	}
	var sp []span
	if lead {
		sp = append(sp, span{text: " "})
	}
	sp = append(sp, span{text: name(e.Best), f: fBold})
	for _, o := range e.Others {
		sp = append(sp, span{text: " · " + name(o.Text) + " " + thousandths(o.CostMP)})
	}
	if e.Win != nil && e.Gammon != nil {
		sp = append(sp, span{text: " · " + strconv.Itoa(int(*e.Win+0.5)) + "/" + strconv.Itoa(int(*e.Gammon+0.5))})
	}
	return sp
}

func thousandths(mp int) string {
	if mp == 0 {
		return "0"
	}
	return "−" + strconv.Itoa(mp)
}
