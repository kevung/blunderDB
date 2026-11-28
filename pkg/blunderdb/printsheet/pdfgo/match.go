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

// codeModuleMM is printsheet's module of the reimport code.
const codeModuleMM = 0.33

// archiveAttachment is the name ingest gives the payload a PDF carries.
const archiveAttachment = "blunderdb-archive.html"

// MatchPDF draws the match sheets of ms as one A4 PDF, laid out by the
// fitting script's rules, the reimport codes attached as ingest reads them.
func MatchPDF(sheets []*printsheet.MatchSheet, o printsheet.MatchOptions, fonts Fonts) ([]byte, Report, error) {
	var rep Report
	w, err := newWriter(fonts)
	if err != nil {
		return nil, rep, err
	}
	_, c := printsheet.Labels(o.Language)
	var code []arkqr.Frame
	for _, ms := range sheets {
		m := &matchLayout{w: w, ms: ms, o: o, c: c}
		if err := m.prepare(); err != nil {
			return nil, rep, err
		}
		m.render(&rep)
		code = append(code, ms.Code...)
	}
	w.gp.SetInfo(gopdfInfo("blunderDB · " + printsheet.Label(c, "title")))
	pdf, err := w.gp.GetBytesPdfReturnErr()
	if err != nil {
		return nil, rep, err
	}
	if len(code) > 0 {
		pdf, err = pdfattach.Attach(pdf, archiveAttachment, "text/html", []byte(arkqr.EmbedFrames(code)))
	}
	return pdf, rep, err
}

type matchLayout struct {
	w       *writer
	ms      *printsheet.MatchSheet
	o       printsheet.MatchOptions
	c       map[string]string
	mods    [][][]bool
	trCache map[trKey][]box
}

// pe is one entry of the positions block; cont marks the rest of one cut.
type pe struct {
	e    *printsheet.Entry
	cms  []string
	cont bool
}

// sheet is what one sheet holds.
type sheet struct {
	front  bool // header, legend and transcription
	flow   bool
	ph     bool // the head of the positions block
	pes    []*pe
	hasPos bool // a positions block, even emptied
	// The transcription items this sheet holds, [trFrom, trTo); trTo < 0 is
	// all from trFrom on.
	trFrom, trTo int
	legend       bool
}

func (m *matchLayout) prepare() error {
	if m.o.ReimportCode {
		for _, f := range m.ms.Code {
			mods, err := arkqr.Modules(f)
			if err != nil {
				return err
			}
			m.mods = append(m.mods, mods)
		}
	}
	return nil
}

func (m *matchLayout) render(rep *Report) {
	var all []*pe
	for _, e := range m.ms.Entries {
		p := &pe{e: e}
		if m.o.Comments {
			p.cms = append(p.cms, e.Comments...)
		}
		all = append(all, p)
	}
	s1 := &sheet{front: true, legend: true, ph: true, pes: all, hasPos: len(all) > 0, trTo: -1}
	sheets := []*sheet{s1}
	if _, ok := fit(m.content(s1)); !ok && s1.hasPos {
		back := &sheet{ph: true, pes: all, hasPos: true}
		s1.ph, s1.pes, s1.hasPos = false, nil, false
		if _, ok := fit(m.content(s1)); !ok {
			s1.flow = true
		}
		sheets = append(m.spillTranscription(s1), m.spill(back)...)
	} else if !ok {
		s1.flow = true
		sheets = m.spillTranscription(s1)
	}
	for _, s := range sheets {
		fs, _ := fit(m.content(s))
		m.w.page(rep, fs, m.content(s)(fs), nil)
	}
}

// spillTranscription goes past the script, which lets a transcription still
// too long as running text at the smallest size run off its sheet: the
// items that do not fit go on over further sheets, the header repeated.
func (m *matchLayout) spillTranscription(s *sheet) []*sheet {
	out := []*sheet{s}
	n := len(m.trItems(printsheet.MinBodyPt, s.flow))
	for !fitsAtMin(m.content(s)) {
		lo, hi := s.trFrom+1, n
		if s.trTo > 0 {
			hi = s.trTo
		}
		for lo < hi {
			mid := (lo + hi + 1) / 2
			s.trTo = mid
			if fitsAtMin(m.content(s)) {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		s.trTo = lo
		next := &sheet{front: true, flow: s.flow, trFrom: lo, trTo: -1}
		out = append(out, next)
		s = next
	}
	return out
}

// spill is the script's spill: entries move from the end of s to a further
// sheet until s fits at the smallest size; one entry alone too tall is cut.
func (m *matchLayout) spill(s *sheet) []*sheet {
	out := []*sheet{s}
	for {
		if _, ok := fit(m.content(s)); ok || len(s.pes) < 1 {
			return out
		}
		next := &sheet{hasPos: true}
		for len(s.pes) > 1 && !fitsAtMin(m.content(s)) {
			next.pes = append([]*pe{s.pes[len(s.pes)-1]}, next.pes...)
			s.pes = s.pes[:len(s.pes)-1]
		}
		if !fitsAtMin(m.content(s)) {
			e := s.pes[0]
			rest := cutComments(&e.cms, func() bool { return fitsAtMin(m.content(s)) })
			if len(rest) == 0 {
				return out
			}
			next.pes = append([]*pe{{e: e.e, cms: rest, cont: true}}, next.pes...)
		}
		out = append(out, next)
		s = next
	}
}

func (m *matchLayout) content(s *sheet) func(fs float64) []box {
	return func(fs float64) []box {
		bs := []box{m.header(fs)}
		if s.front {
			if m.o.Comments && strings.TrimSpace(m.ms.Comment) != "" {
				p := m.w.para([]span{{text: m.ms.Comment, f: fItal}}, fs, contentW)
				bs = append(bs, m.w.paraBox(p, contentW, 0.3*fs*ptMM, 0))
			}
			if s.legend {
				bs = append(bs, m.legend(fs))
			}
			items := m.trItems(fs, s.flow)
			to := len(items)
			if s.trTo >= 0 {
				to = min(s.trTo, to)
			}
			n, colW, gap := m.trGeom(fs, s.flow)
			bs = append(bs, m.w.columns(items[min(s.trFrom, to):to], n, colW, gap))
		}
		if s.hasPos {
			if s.ph {
				bs = append(bs, m.posHead(fs))
			}
			bs = append(bs, m.positions(fs, s.pes))
		}
		return bs
	}
}

func em(fs, n float64) float64 { return n * fs * ptMM }

func (m *matchLayout) header(fs float64) box {
	w, ms, c := m.w, m.ms, m.c
	title := fmt.Sprintf("%s %d – %d %s", ms.Players[0], ms.Score[0], ms.Score[1], ms.Players[1])
	var meta []string
	if ms.Length > 0 {
		meta = append(meta, printsheet.Label(c, "length", "n", strconv.Itoa(ms.Length)))
	} else {
		meta = append(meta, printsheet.Label(c, "money"))
	}
	ev := ms.Event
	if ms.Round != "" {
		ev = strings.TrimPrefix(strings.TrimSpace(ev+", "+ms.Round), ", ")
	}
	if ev != "" {
		meta = append(meta, ev)
	}
	if !ms.Date.IsZero() {
		meta = append(meta, ms.Date.Format("2006-01-02"))
	}
	meta = append(meta, printsheet.Label(c, "games", "n", strconv.Itoa(len(ms.Games))), printsheet.Label(c, "plies", "n", strconv.Itoa(ms.Plies)))
	if ms.TotalMS != nil {
		meta = append(meta, duration(*ms.TotalMS))
	}
	// The table of statistics.
	rows := [][]string{{"", "PR", printsheet.Label(c, "errors"), printsheet.Label(c, "blunders")}}
	if ms.TotalMS != nil {
		rows[0] = append(rows[0], printsheet.Label(c, "time"))
	}
	for i, st := range ms.Stats {
		pr := "—"
		if st.PR != nil {
			pr = strconv.FormatFloat(*st.PR, 'f', 1, 64)
		}
		r := []string{ms.Players[i], pr, strconv.Itoa(st.Errors), strconv.Itoa(st.Blunders)}
		if ms.TotalMS != nil {
			t := "—"
			if st.TimeMS != nil {
				t = duration(*st.TimeMS)
			}
			r = append(r, t)
		}
		rows = append(rows, r)
	}
	cellFace := func(r, k int) face {
		if r > 0 && k == 0 {
			return fBold
		}
		return fReg
	}
	// Columns past the first hold numbers; the first, the names, is the one
	// a narrow table wraps.
	cw := make([]float64, len(rows[0]))
	nameMin := 0.0
	for r, row := range rows {
		for k, cell := range row {
			wd := w.width(cellFace(r, k), fs, cell)
			if k > 0 {
				wd += em(fs, 1.2)
			} else if cell != "" {
				nameMin = max(nameMin, w.minContent([]span{{text: cell, f: cellFace(r, k)}}, fs))
			}
			cw[k] = max(cw[k], wd)
		}
	}
	nums := 0.0
	for _, x := range cw[1:] {
		nums += x
	}
	lh := 1.2 * fs * ptMM
	titleSp := []span{{text: title, f: fBold, scale: 1.9}}
	metaSp := []span{{text: strings.Join(meta, " · "), gray: soft}}
	lb := max(w.para(titleSp, fs, 1e6).maxWidth(), w.para(metaSp, fs, 1e6).maxWidth())
	tb := cw[0] + nums
	gap := em(fs, 2)
	leftW, tableW := lb, tb
	if over := lb + tb + gap - contentW; over > 0 {
		lmin := max(w.minContent(titleSp, fs), w.minContent(metaSp, fs))
		leftW = max(lmin, lb-over*lb/(lb+tb))
		tableW = max(nameMin+nums, contentW-gap-leftW)
		leftW = contentW - gap - tableW
	}
	cw[0] = tableW - nums
	tp := w.para(titleSp, fs, leftW)
	tp.lh = 1.1 * 1.9 * fs * ptMM
	mp := w.para(metaSp, fs, leftW)
	names := make([]para, len(rows))
	tableH := 0.0
	rowH := make([]float64, len(rows))
	for r, row := range rows {
		names[r] = w.para([]span{{text: row[0], f: cellFace(r, 0)}}, fs, cw[0])
		rowH[r] = max(lh, names[r].height())
		tableH += rowH[r]
	}
	leftH := tp.height() + mp.height()
	h := max(leftH, tableH)
	pad := em(fs, 0.35)
	return box{h: h + pad + 0.6*ptMM, draw: func(x, y float64) {
		ly := y + h - leftH
		w.drawPara(tp, x, ly, 0, leftW)
		w.drawPara(mp, x, ly+tp.height(), 0, leftW)
		ty := y + h - tableH
		tx := x + contentW - tableW
		for r, row := range rows {
			cx := tx
			// Cells sit on the first line's baseline, as a table row aligns them.
			base := ty + w.baseline(fReg, fs, lh)
			for k, cell := range row {
				f, g := cellFace(r, k), uint8(ink)
				if r == 0 {
					g = soft
				}
				if k == 0 {
					w.drawPara(names[r], cx, ty, 0, cw[0])
				} else {
					w.text(f, fs, g, cx+cw[k]-w.width(f, fs, cell), base, cell)
				}
				cx += cw[k]
			}
			ty += rowH[r]
		}
		w.fill(x, y+h+pad, contentW, 0.6*ptMM, ink)
	}}
}

func (m *matchLayout) legend(fs float64) box {
	c := m.c
	sp := []span{{text: "?", f: fBold, gray: soft}, {text: " " + printsheet.Label(c, "lgError") + " · ", gray: soft},
		{text: "??", f: fBold, gray: soft}, {text: " " + printsheet.Label(c, "lgBlunder") + " · ", gray: soft},
		{text: "n", badge: 1, ml: 0.2}, {text: " " + printsheet.Label(c, "lgRef") + " · ", gray: soft},
		{text: "n", badge: 2, ml: 0.2}, {text: " " + printsheet.Label(c, "lgRemark"), gray: soft}}
	if m.ms.TotalMS != nil {
		sp = append(sp, span{text: " · ", gray: soft}, span{text: "47s", f: fItal, gray: soft}, span{text: " " + printsheet.Label(c, "lgSlow"), gray: soft})
	}
	sp = append(sp, span{text: " · " + printsheet.Label(c, "lgArk"), gray: soft})
	p := m.w.para(sp, fs, contentW)
	return m.w.paraBox(p, contentW, em(fs, 0.3), em(fs, 0.5))
}

func (m *matchLayout) cubeLabel(action string) string {
	if _, ok := m.c[action]; ok {
		return printsheet.Label(m.c, action)
	}
	if l := printsheet.Label(map[string]string{}, action); l != "" {
		return l
	}
	return action
}

func (m *matchLayout) cell(cell printsheet.Cell) []span {
	var out []span
	for i, p := range cell.Parts {
		if i > 0 {
			out = append(out, span{text: " "})
		}
		text := p.Text
		switch {
		case p.Dice != "" && p.Text == "":
			text = printsheet.Label(m.c, "dance")
		case p.Dice == "":
			text = m.cubeLabel(p.Text)
			if p.Cube > 0 {
				text += " " + strconv.Itoa(p.Cube)
			}
		}
		if p.Dice != "" {
			out = append(out, span{text: p.Dice, f: fBold}, span{text: " "})
		}
		if p.Grade == printsheet.GradeBlunder {
			out = append(out, span{text: text, f: fBold, under: true}, span{text: "??", f: fBold})
		} else {
			out = append(out, span{text: text})
			if p.Grade == printsheet.GradeError {
				out = append(out, span{text: "?", f: fBold})
			}
		}
		if p.Ref > 0 {
			out = append(out, refSpan(p.Ref, p.Kind, 0.2))
		}
		if p.SlowMS > 0 {
			out = append(out, span{text: strconv.FormatInt(p.SlowMS/1000, 10) + "s", f: fItal, gray: soft, scale: 0.88, ml: 0.25})
		}
	}
	return out
}

func refSpan(n int, kind string, ml float64) span {
	b := 1
	if kind == printsheet.KindRemark {
		b = 2
	}
	return span{text: strconv.Itoa(n), badge: b, ml: ml}
}

func (m *matchLayout) trGeom(fs float64, flow bool) (int, float64, float64) {
	gap := em(fs, 1.5)
	colMin := em(fs, 20)
	if flow {
		colMin = em(fs, 30)
	}
	n := max(1, int(math.Floor((contentW+gap)/(colMin+gap))))
	return n, (contentW - float64(n-1)*gap) / float64(n), gap
}

type trKey struct {
	fs   float64
	flow bool
}

// trItems are the blocks of the transcription at fs, in column order.
func (m *matchLayout) trItems(fs float64, flow bool) []box {
	k := trKey{fs, flow}
	if it, ok := m.trCache[k]; ok {
		return it
	}
	if m.trCache == nil {
		m.trCache = map[trKey][]box{}
	}
	it := m.layTranscription(fs, flow)
	m.trCache[k] = it
	return it
}

func (m *matchLayout) layTranscription(fs float64, flow bool) []box {
	w, ms, c := m.w, m.ms, m.c
	_, colW, _ := m.trGeom(fs, flow)
	lh := 1.2 * fs * ptMM
	var items []box
	for _, g := range ms.Games {
		left := []span{{text: printsheet.Label(c, "game") + " " + strconv.Itoa(g.Number), f: fBold}}
		if ms.Length > 0 {
			cr := ""
			if g.Crawford {
				cr = "c"
			}
			left = append(left, span{text: " "}, span{text: fmt.Sprintf("%da–%da%s", g.Away[0], g.Away[1], cr), gray: soft})
		}
		var res []string
		if g.Winner >= 0 {
			res = append(res, fmt.Sprintf("%s +%d", ms.Players[g.Winner], g.Points))
		}
		if g.TimeMS != nil {
			res = append(res, duration(*g.TimeMS))
		}
		var right []span
		if len(res) > 0 {
			right = []span{{text: strings.Join(res, " · "), gray: soft}}
		}
		lp, rp, _, rw := w.flexPair(left, right, fs, colW, em(fs, 1))
		gh := max(lp.height(), rp.height())
		items = append(items, box{h: gh + 0.3*ptMM, mt: em(fs, 0.45), keepNext: true, draw: func(x, y float64) {
			w.drawPara(lp, x, y, 0, colW)
			w.drawPara(rp, x+colW-rw, y, 1, rw)
			w.fill(x, y+gh, colW, 0.3*ptMM, ink)
		}})
		if flow {
			var sp []span
			for i, row := range g.Rows {
				sp = append(sp, span{text: strconv.Itoa(i+1) + ".", f: fBold, ml: 0.5})
				sp = append(sp, m.cell(row[0])...)
				if len(row[1].Parts) > 0 {
					sp = append(sp, span{text: " / ", gray: dim})
					sp = append(sp, m.cell(row[1])...)
				}
			}
			p := w.para(sp, fs, colW)
			// A paragraph breaks across columns line by line.
			for _, l := range p.lines {
				items = append(items, box{h: lh, draw: func(x, y float64) { w.drawLine(l, x, y, fs, lh) }})
			}
			continue
		}
		noW := em(fs, 1.7)
		cellW := (colW - noW) / 2
		for i, row := range g.Rows {
			no := strconv.Itoa(i + 1)
			p1, p2 := w.para(m.cell(row[0]), fs, cellW), w.para(m.cell(row[1]), fs, cellW)
			h := max(lh, p1.height(), p2.height())
			items = append(items, box{h: h, draw: func(x, y float64) {
				w.text(fReg, fs, soft, x, y+w.baseline(fReg, fs, lh), no)
				w.drawPara(p1, x+noW, y, 0, cellW)
				w.drawPara(p2, x+noW+cellW, y, 0, cellW)
			}})
		}
	}
	if m.o.ReimportCode {
		switch {
		case len(m.mods) > 0:
			items = append(items, m.codeBlock(fs, colW, printsheet.Label(c, "reimport"),
				printsheet.Label(c, "bytes", "n", strconv.Itoa(ms.CodeSize)), printsheet.Label(c, "reimportNote")))
		case ms.CodeErr != "":
			p := w.para([]span{{text: printsheet.Label(c, "noCode", "err", ms.CodeErr), gray: soft}}, fs, colW)
			items = append(items, box{h: p.height(), mt: em(fs, 0.9), draw: func(x, y float64) { w.drawPara(p, x, y, 0, colW) }})
		}
	}
	return items
}

// codeBlock is a .qrb: the codes in a row that wraps, then their caption,
// beside them when it fits, under them otherwise; bottoms aligned.
func (m *matchLayout) codeBlock(fs, width float64, head, size, note string) box {
	return codeBlock(m.w, m.mods, fs, width, head, size, note)
}

func codeBlock(w *writer, mods [][][]bool, fs, width float64, head, size, note string) box {
	gap := em(fs, 1.2)
	type item struct {
		x, y, side float64
		mods       [][]bool
	}
	var placed []item
	var lines [][]int // indexes of placed per flex line
	x, lineH, y := 0.0, 0.0, 0.0
	cur := []int{}
	for _, md := range mods {
		side := float64(len(md)) * codeModuleMM
		if x > 0 && x+side > width {
			lines = append(lines, cur)
			y += lineH + gap
			x, lineH, cur = 0, 0, []int{}
		}
		placed = append(placed, item{x, y, side, md})
		cur = append(cur, len(placed)-1)
		x += side + gap
		lineH = max(lineH, side)
	}
	sp := []span{{text: head, f: fBold, gray: soft}, {text: " · " + size, gray: soft}, {text: note, gray: soft, brk: true}}
	full := w.para(sp, fs, 1e6)
	var cap para
	var cx, cy float64
	if x > 0 && x+full.maxWidth() <= width {
		cap = full
		cx = x
		cy = y + lineH - cap.height()
		if cap.height() > lineH {
			// The line grows to the caption; codes sit at its bottom.
			d := cap.height() - lineH
			for _, k := range cur {
				placed[k].y += d + (lineH - placed[k].side)
			}
			lineH = cap.height()
			cy = y
		} else {
			for _, k := range cur {
				placed[k].y += lineH - placed[k].side
			}
		}
		y += lineH
	} else {
		for _, k := range cur {
			placed[k].y += lineH - placed[k].side
		}
		if x > 0 {
			y += lineH + gap
		}
		cap = w.para(sp, fs, width)
		cx, cy = 0, y
		y += cap.height()
	}
	_ = lines
	return box{h: y, mt: em(fs, 0.9), draw: func(bx, by float64) {
		for _, p := range placed {
			drawCode(w, p.mods, bx+p.x, by+p.y, codeModuleMM)
		}
		w.drawPara(cap, bx+cx, by+cy, 0, width)
	}}
}

// drawCode draws a QR code's dark modules, a rectangle per run.
func drawCode(w *writer, mods [][]bool, x, y, mod float64) {
	for r, row := range mods {
		for c := 0; c < len(row); {
			if !row[c] {
				c++
				continue
			}
			s := c
			for c < len(row) && row[c] {
				c++
			}
			w.gp.SetFillColor(0, 0, 0)
			w.gp.RectFromUpperLeftWithStyle(x+float64(s)*mod, y+float64(r)*mod, float64(c-s)*mod, mod, "F")
		}
	}
	w.mark(y + float64(len(mods))*mod)
}

func (m *matchLayout) posHead(fs float64) box {
	w, c, ms := m.w, m.c, m.ms
	blunders, remarks := 0, 0
	for _, e := range ms.Entries {
		if e.Kind == printsheet.KindBlunder {
			blunders++
		} else {
			remarks++
		}
	}
	who := printsheet.Label(c, "blundersOf", "n", strconv.Itoa(blunders), "p", ms.Players[ms.Self])
	if m.o.OpponentBlunders {
		who = printsheet.Label(c, "blundersBoth", "n", strconv.Itoa(blunders))
	}
	right := who + " · " + printsheet.Label(c, "remarks", "n", strconv.Itoa(remarks))
	hs := 1.15 * fs
	lh := 1.2 * hs * ptMM
	rs := 0.87 * hs
	rw := w.width(fReg, rs, right)
	left := printsheet.Label(c, "positions")
	return box{h: lh + 0.6*ptMM + em(fs, 0.25), mt: em(fs, 0.8), draw: func(x, y float64) {
		base := y + w.baseline(fReg, hs, lh)
		w.text(fBold, hs, ink, x, base, left)
		w.text(fReg, rs, soft, x+contentW-rw, base, right)
		w.fill(x, y+lh, contentW, 0.6*ptMM, ink)
	}}
}

func (m *matchLayout) positions(fs float64, pes []*pe) box {
	w := m.w
	gap := em(fs, 1.8)
	colW := (contentW - gap) / 2
	lh := 1.2 * fs * ptMM
	refW := em(fs, 2.2)
	cg := em(fs, 0.6)
	ntS := 0.93 * fs
	ntMin := 34 * w.width(fMono, ntS, "0")
	var items []box
	for _, p := range pes {
		e := p.e
		pad := em(fs, 0.12)
		var cms []para
		cmW := colW - refW - cg
		for i, cm := range p.cms {
			t := cm
			if p.cont && i == 0 {
				t = "… " + t
			}
			cms = append(cms, w.para([]span{{text: t, f: fItal}}, fs, cmW))
		}
		cmH := 0.0
		for _, cp := range cms {
			cmH += cp.height()
		}
		if p.cont {
			items = append(items, box{h: 2*pad + cmH, draw: func(x, y float64) {
				yy := y + pad
				for _, cp := range cms {
					w.drawPara(cp, x+refW+cg, yy, 0, cmW)
					yy += cp.height()
				}
			}})
			continue
		}
		ntW := max(ntMin, w.width(fMono, ntS, e.ArkID))
		bodyW := colW - refW - ntW - 2*cg
		body := w.para(m.entryBody(e), fs, bodyW)
		ntLH := 1.2 * ntS * ptMM
		bs := fs * badgeScale
		refLH := 1.2 * bs * ptMM
		refH := refLH + 2*badgeBorder
		row := max(body.height(), ntLH, refH)
		ref := refSpan(e.Ref, e.Kind, 0)
		refTok := wrap(w.tokens([]span{ref}, fs), refW)
		items = append(items, box{h: 2*pad + row + cmH, draw: func(x, y float64) {
			yy := y + pad
			// The number is a grid item of its own size: its line box is the badge's.
			w.drawLine(refTok[0], x, yy+badgeBorder+(refLH-1.2*fs*ptMM)/2, fs, 1.2*fs*ptMM)
			w.text(fMono, ntS, ink, x+refW+cg, yy+w.baseline(fMono, ntS, ntLH), e.ArkID)
			w.drawPara(body, x+refW+cg+ntW+cg, yy, 0, bodyW)
			yy += row
			for _, cp := range cms {
				w.drawPara(cp, x+refW+cg, yy, 0, cmW)
				yy += cp.height()
			}
		}})
	}
	_ = lh
	return w.columns(items, 2, colW, gap)
}

func (m *matchLayout) entryBody(e *printsheet.Entry) []span {
	ms, c := m.ms, m.c
	sp := []span{{text: fmt.Sprintf("%s%d·%d %s", gameInitial(c), e.Game, e.Row, ms.Players[e.Player]), gray: soft}}
	if m.o.Analysis && e.Played != "" {
		sp = append(sp, span{text: printsheet.Label(c, "played") + " ", brk: true})
		played := e.Played
		if e.Cube {
			played = m.cubeLabel(e.Played)
		}
		if e.CostMP != nil && *e.CostMP > 0 {
			sp = append(sp, span{text: played + " " + cost(*e.CostMP), f: fBold})
			if e.Best != "" {
				best := e.Best
				if e.Cube {
					best = m.cubeLabel(e.Best)
				}
				sp = append(sp, span{text: " › " + best})
			}
		} else {
			sp = append(sp, span{text: played})
			if e.CostMP != nil {
				sp = append(sp, span{text: " (" + printsheet.Label(c, "best") + ")"})
			}
		}
		if e.Alt != "" {
			sp = append(sp, span{text: fmt.Sprintf(" · %d. %s %s", e.AltRank, e.Alt, cost(e.AltCostMP))})
		}
	}
	return sp
}

func gameInitial(c map[string]string) string {
	r := []rune(printsheet.Label(c, "game"))
	if len(r) == 0 {
		return ""
	}
	return string(r[0])
}

func cost(mp int) string { return "−" + strconv.FormatFloat(float64(mp)/1000, 'f', 3, 64) }

func duration(ms int64) string {
	m := (ms + 30_000) / 60_000
	if m >= 60 {
		return fmt.Sprintf("%d h %02d", m/60, m%60)
	}
	return fmt.Sprintf("%d min", m)
}
