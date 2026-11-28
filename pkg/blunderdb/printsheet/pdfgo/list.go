package pdfgo

import (
	"fmt"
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
// tranche; then each page is fitted and numbered. The answers on the back
// (Verso) are not drawn by this prototype.
func ListPDF(l *printsheet.PositionList, o printsheet.PositionsOptions, fonts Fonts) ([]byte, Report, error) {
	var rep Report
	w, err := newWriter(fonts)
	if err != nil {
		return nil, rep, err
	}
	if o.Verso && o.Analysis {
		return nil, rep, fmt.Errorf("pdfgo: the answers on the back are not drawn")
	}
	_, c := printsheet.Labels(o.Language)
	ll := &listLayout{w: w, l: l, o: o, c: c, inline: o.Analysis, cache: map[cacheKey]box{}}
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
	var es []*de
	for _, e := range l.Entries {
		d := &de{e: e}
		if o.Comments {
			for _, cm := range e.Comments {
				if strings.TrimSpace(cm) != "" {
					d.cms = append(d.cms, cm)
				}
			}
		}
		es = append(es, d)
	}
	var pages []*listPage
	for i := 0; ; {
		r := &listPage{}
		pages = append(pages, r)
		n := 0
		for i < len(es) {
			e, q := es[i], qs[i]
			r.lines = append(r.lines, e)
			if q != nil {
				r.qrs = append(r.qrs, q)
				qs[i] = nil
			}
			if ll.fitsMin(r) {
				i++
				n++
				continue
			}
			if n > 0 {
				var rest *de
				if ll.long(e, r) {
					rest = ll.split(e, r)
				}
				if rest == nil {
					r.lines = r.lines[:len(r.lines)-1]
					if q != nil {
						r.qrs = r.qrs[:len(r.qrs)-1]
						qs[i] = q
					}
					break
				}
				es[i] = rest
				break
			}
			if rest := ll.split(e, r); rest == nil {
				i++
			} else {
				es[i] = rest
			}
			break
		}
		if i >= len(es) {
			break
		}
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
	pdf, err := w.gp.GetBytesPdfReturnErr()
	if err != nil {
		return nil, rep, err
	}
	if len(code) > 0 {
		pdf, err = pdfattach.Attach(pdf, archiveAttachment, "text/html", []byte(arkqr.EmbedFrames(code)))
	}
	return pdf, rep, err
}

type listCode struct {
	tc   printsheet.TrancheCode
	mods [][][]bool
}

type de struct {
	e    *printsheet.ListEntry
	cms  []string
	cont bool
	gen  int // bumped when cms change, for the cache
}

type listPage struct {
	lines []*de
	qrs   []*listCode
}

type cacheKey struct {
	d   *de
	gen int
	fs  float64
}

type listLayout struct {
	w      *writer
	l      *printsheet.PositionList
	o      printsheet.PositionsOptions
	c      map[string]string
	inline bool
	cache  map[cacheKey]box
}

func (ll *listLayout) fitsMin(p *listPage) bool { return fitsAtMin(ll.content(p)) }

// long: the line's comments are taller than a third of the page and the
// page fits without them.
func (ll *listLayout) long(d *de, p *listPage) bool {
	if len(d.cms) == 0 || ll.line(d, printsheet.MinBodyPt).h <= availH/3 {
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
	cms := append([]string(nil), d.cms...)
	d.cms = cms
	rest := cutComments(&d.cms, func() bool { d.gen++; return ll.fitsMin(p) })
	d.gen++
	if len(rest) == 0 {
		return nil
	}
	return &de{e: d.e, cms: rest, cont: true}
}

func (ll *listLayout) content(p *listPage) func(fs float64) []box {
	return func(fs float64) []box {
		bs := []box{ll.header(fs), ll.legend(fs), ll.lines(fs, p.lines)}
		for _, q := range p.qrs {
			tc := q.tc
			bs = append(bs, codeBlock(ll.w, q.mods, fs, contentW,
				printsheet.Label(ll.c, "reimportRange", "a", strconv.Itoa(tc.From), "b", strconv.Itoa(tc.To)),
				printsheet.Label(ll.c, "bytes", "n", strconv.Itoa(tc.Size)), printsheet.Label(ll.c, "reimportListNote")))
		}
		return bs
	}
}

func (ll *listLayout) header(fs float64) box {
	w, c := ll.w, ll.c
	meta := []string{printsheet.Label(c, "nPositions", "n", strconv.Itoa(len(ll.l.Entries)))}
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
		// lgAnalysis carries its own <b>: the best move in bold.
		a := printsheet.Label(c, "lgAnalysis")
		sp = append(sp, span{text: " · ", gray: soft})
		for len(a) > 0 {
			i := strings.Index(a, "<b>")
			if i < 0 {
				sp = append(sp, span{text: a, gray: soft})
				break
			}
			j := strings.Index(a, "</b>")
			sp = append(sp, span{text: a[:i], gray: soft}, span{text: a[i+3 : j], f: fBold, gray: soft})
			a = a[j+4:]
		}
	}
	p := ll.w.para(sp, fs, contentW)
	return ll.w.paraBox(p, contentW, em(fs, 0.3), em(fs, 0.5))
}

func (ll *listLayout) colGeom(fs float64) (int, float64, float64) {
	gap := em(fs, 1.6)
	if ll.inline {
		return 2, (contentW - gap) / 2, gap
	}
	n := max(1, int(math.Floor((contentW+gap)/(em(fs, 27)+gap))))
	return n, (contentW - float64(n-1)*gap) / float64(n), gap
}

func (ll *listLayout) lines(fs float64, ds []*de) box {
	n, colW, gap := ll.colGeom(fs)
	items := make([]box, 0, len(ds))
	for _, d := range ds {
		items = append(items, ll.line(d, fs))
	}
	return ll.w.columns(items, n, colW, gap)
}

func (ll *listLayout) line(d *de, fs float64) box {
	k := cacheKey{d, d.gen, fs}
	if b, ok := ll.cache[k]; ok {
		return b
	}
	b := ll.layLine(d, fs)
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

func (ll *listLayout) layLine(d *de, fs float64) box {
	w := ll.w
	_, colW, _ := ll.colGeom(fs)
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
	ntS := 0.93 * fs
	ntW := max(34*w.width(fMono, ntS, "0"), w.width(fMono, ntS, e.ArkID))
	anW := colW - noW - ntW - 2*g
	sp := []span{{text: strconv.Itoa(e.Pips[0]) + "–" + strconv.Itoa(e.Pips[1]), gray: soft}}
	if ll.inline && e.Best != "" {
		name := func(s string) string { return s }
		if e.Cube {
			name = ll.cubeName
		}
		sp = append(sp, span{text: " "}, span{text: name(e.Best), f: fBold})
		for _, o := range e.Others {
			sp = append(sp, span{text: " · " + name(o.Text) + " " + thousandths(o.CostMP)})
		}
		if e.Win != nil && e.Gammon != nil {
			sp = append(sp, span{text: " · " + strconv.Itoa(int(*e.Win+0.5)) + "/" + strconv.Itoa(int(*e.Gammon+0.5))})
		}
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

func thousandths(mp int) string {
	if mp == 0 {
		return "0"
	}
	return "−" + strconv.Itoa(mp)
}
