package pdfgo

import (
	"fmt"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/arkqr"
	"github.com/kevung/blunderdb/pkg/blunderdb/pdfattach"
	"github.com/signintech/gopdf"
)

func gopdfInfo(title string) gopdf.PdfInfo {
	// A fixed date: the same sheet prints to the same bytes, and the file
	// says nothing about when it was made.
	return gopdf.PdfInfo{Title: title, Creator: "blunderDB", Producer: "blunderDB", CreationDate: time.Unix(0, 0).UTC()}
}

// Geometry of arkqr.Page, in mm: an A4 sheet folded in four.
const (
	arcMargin = 8.0
	arcGutter = 12.0
	quadW     = (pageW - 2*arcMargin - arcGutter) / 2
	quadH     = (pageH - 2*arcMargin - arcGutter) / 2
	arcModule = 0.6
	codeGap   = 3.0
	labelH    = 6.5
)

type placedCode struct {
	code       arkqr.Code
	mods       [][]bool
	x, y, side float64
}

// ArchivePDF draws the paper archive arkqr.Page renders, the same codes at
// the same places, the frames attached as ingest reads them.
func ArchivePDF(title, origin string, codes []arkqr.Code, fonts Fonts) ([]byte, Report, error) {
	var rep Report
	w, err := newWriter(fonts)
	if err != nil {
		return nil, rep, err
	}
	var sheets [][4][]placedCode
	var cur [4][]placedCode
	q, x, y, rowH := 0, 0.0, 0.0, 0.0
	for _, c := range codes {
		mods, err := arkqr.Modules(c.Frame)
		if err != nil {
			return nil, rep, err
		}
		side := min(quadW, float64(len(mods))*arcModule)
		h := side + labelH
		if x > 0 && x+side > quadW {
			x, y, rowH = 0, y+rowH+codeGap, 0
		}
		if y > 0 && y+h > quadH {
			x, y, rowH = 0, 0, 0
			q++
			if q == 4 {
				sheets = append(sheets, cur)
				cur, q = [4][]placedCode{}, 0
			}
		}
		cur[q] = append(cur[q], placedCode{c, mods, x, y, side})
		x += side + codeGap
		rowH = max(rowH, h)
	}
	if len(cur[0]) > 0 {
		sheets = append(sheets, cur)
	}
	const headMM, labMM = 2.4, 2.3
	headPt, labPt := headMM/ptMM, labMM/ptMM
	for si, sh := range sheets {
		w.gp.AddPage()
		w.maxY = 0
		// The head sits 2.5 mm from the top, the foot 2.5 mm from the bottom,
		// each on a line of normal height.
		lhHead := (w.asc[fArch] + w.desc[fArch]) * headMM
		head := fmt.Sprintf("%s · %d/%d", title, si+1, len(sheets))
		w.text(fArch, headPt, soft, arcMargin, 2.5+w.asc[fArch]*headMM, head)
		if origin != "" {
			w.text(fArch, headPt, soft, arcMargin, pageH-2.5-lhHead+w.asc[fArch]*headMM, origin)
		}
		w.fill(pageW/2, 0, 0.2, 4, dim)
		w.fill(pageW/2, pageH-4, 0.2, 4, dim)
		w.fill(0, pageH/2, 4, 0.2, dim)
		w.fill(pageW-4, pageH/2, 4, 0.2, dim)
		for qi, quad := range sh {
			left := arcMargin + float64(qi%2)*(quadW+arcGutter)
			top := arcMargin + float64(qi/2)*(quadH+arcGutter)
			for _, p := range quad {
				n := float64(len(p.mods))
				drawCode(w, p.mods, left+p.x, top+p.y, p.side/n)
				lab := ellipsis(w, fArch, labPt, p.code.Label, p.side)
				w.text(fArch, labPt, ink, left+p.x, top+p.y+p.side+(2.8-(w.asc[fArch]+w.desc[fArch])*labMM)/2+w.asc[fArch]*labMM, lab)
			}
		}
		rep.Pages++
		rep.BodyPt = append(rep.BodyPt, labPt)
		rep.Overflow = append(rep.Overflow, w.maxY > pageH)
	}
	w.gp.SetInfo(gopdfInfo(title))
	pdf, err := w.gp.GetBytesPdfReturnErr()
	if err != nil {
		return nil, rep, err
	}
	frames := make([]arkqr.Frame, len(codes))
	for i, c := range codes {
		frames[i] = c.Frame
	}
	pdf, err = pdfattach.Attach(pdf, archiveAttachment, "text/html", []byte(arkqr.EmbedFrames(frames)))
	return pdf, rep, err
}

// ellipsis cuts s to width mm, an ellipsis at its end, as text-overflow does.
func ellipsis(w *writer, f face, pt float64, s string, width float64) string {
	if w.width(f, pt, s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && w.width(f, pt, string(r)+"…") > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
