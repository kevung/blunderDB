//go:build measure

package structure

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/document/pdf"
)

// TestDiagnoseLocate draws what locate saw on tuning pages: every candidate
// component, green when kept, red when rejected (the reason in the log). The
// draw (BLUNDERDB_DIAG_DRAW, per book its "reglage" pages) is checked first:
// a page it does not keep for tuning is never decoded. BLUNDERDB_DIAG_BOOKS
// is the books' folder, BLUNDERDB_DIAG_BOOK a substring naming one,
// BLUNDERDB_DIAG_PAGES a comma list of pages, BLUNDERDB_DIAG_OUT a folder.
func TestDiagnoseLocate(t *testing.T) {
	drawPath, books, name, list, out := os.Getenv("BLUNDERDB_DIAG_DRAW"), os.Getenv("BLUNDERDB_DIAG_BOOKS"),
		os.Getenv("BLUNDERDB_DIAG_BOOK"), os.Getenv("BLUNDERDB_DIAG_PAGES"), os.Getenv("BLUNDERDB_DIAG_OUT")
	if drawPath == "" || books == "" || name == "" || list == "" || out == "" {
		t.Skip("BLUNDERDB_DIAG_DRAW, _BOOKS, _BOOK, _PAGES and _OUT are not set")
	}
	raw, err := os.ReadFile(drawPath)
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Livres map[string]struct {
			Chemin  string
			Reglage []int
		}
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	var file string
	var tuning []int
	for k, v := range d.Livres {
		if strings.Contains(k, name) {
			if file != "" {
				t.Fatalf("%q names more than one book", name)
			}
			file, tuning = filepath.Join(books, v.Chemin), v.Reglage
		}
	}
	var pages []int
	for _, s := range strings.Split(list, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tuning, n) {
			t.Fatalf("page %d is not a tuning page", n)
		}
		pages = append(pages, n)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rd, err := pdf.Open(data, pdf.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range pages {
		g, pg, err := loadPage(scannedPages{rd}, n-1)
		if err != nil {
			t.Fatalf("page %d: %v", n, err)
		}
		im := image.NewRGBA(image.Rect(0, 0, g.w, g.h))
		for i, v := range g.p {
			c := uint8(max(0, min(255, v*255)))
			im.Pix[4*i], im.Pix[4*i+1], im.Pix[4*i+2], im.Pix[4*i+3] = c, c, c, 255
		}
		t.Logf("page %d: %d×%d at %.0f dpi", n, g.w, g.h, pg.DPI)
		for _, z := range locate(g, pg.DPI, nil) {
			col := color.RGBA{0, 160, 0, 255}
			if z.reject != "" {
				col = color.RGBA{220, 0, 0, 255}
			}
			b := z.bbox
			for k := 0; k < 3; k++ {
				draw.Draw(im, image.Rect(b.x0-k, b.y0-k, b.x1+k, b.y0-k+1), image.NewUniform(col), image.Point{}, draw.Src)
				draw.Draw(im, image.Rect(b.x0-k, b.y1+k-1, b.x1+k, b.y1+k), image.NewUniform(col), image.Point{}, draw.Src)
				draw.Draw(im, image.Rect(b.x0-k, b.y0-k, b.x0-k+1, b.y1+k), image.NewUniform(col), image.Point{}, draw.Src)
				draw.Draw(im, image.Rect(b.x1+k-1, b.y0-k, b.x1+k, b.y1+k), image.NewUniform(col), image.Point{}, draw.Src)
			}
			t.Logf("  %v %dx%d reject=%q points=%.2f angle=%.2f frame=%+v ink=%v", image2Rect(b), b.w(), b.h(), z.reject, z.points, z.angle, z.frame,
				func() string {
					if z.ink == nil {
						return "-"
					}
					return fmt.Sprintf("%dx%d", z.ink.w, z.ink.h)
				}())
			if z.ink != nil && z.reject == "frame" {
				y0, y1 := fieldRows(z.ink)
				fp, e := frameByPoints(z.ink, z.crop)
				t.Logf("    by points %.2f %+v", e, fp)
				t.Logf("    rows %d..%d of %d, lines %v", y0, y1, z.ink.h, verticalLines(z.ink, y0, y1))
				var prof []string
				for x := z.ink.w / 4; x < 3*z.ink.w/4; x++ {
					n, m := 0, 0
					for y := y0; y < y1; y++ {
						v := float32(1)
						for dx := -1; dx <= 1; dx++ {
							if xx := x + dx; xx >= 0 && xx < z.crop.w {
								v = min(v, z.crop.at(xx, y))
							}
						}
						if v < 0.92 {
							n++
						}
						if z.ink.at(x, y) {
							m++
						}
					}
					fr := float64(n) / float64(y1-y0)
					if fr > 0.6 {
						prof = append(prof, fmt.Sprintf("%d:%.2f/%.2f", x, fr, float64(m)/float64(y1-y0)))
					}
				}
				_ = prof
			}
		}
		f, err := os.Create(filepath.Join(out, fmt.Sprintf("%s_p%d.png", name, n)))
		if err != nil {
			t.Fatal(err)
		}
		_ = png.Encode(f, im)
		_ = f.Close()
	}
}
