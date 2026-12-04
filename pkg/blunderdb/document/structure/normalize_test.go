package structure

import (
	"math/rand"
	"testing"
)

// normalizeWhole is normalize enlarging the paper as a whole plane with
// resample: what normalize must give, value for value.
func normalizeWhole(g *raster) *raster {
	h4, w4 := g.h/4, g.w/4
	small := make([]float64, w4*h4)
	for y := 0; y < h4; y++ {
		for x := 0; x < w4; x++ {
			m := float32(0)
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 4; dx++ {
					m = max(m, g.p[(4*y+dy)*g.w+4*x+dx])
				}
			}
			small[y*w4+x] = float64(m)
		}
	}
	bg := windowFilter(small, w4, h4, 25, true)
	bg = uniformFilter(bg, w4, h4, 9)
	for i := range bg {
		bg[i] = float64(float32(bg[i]))
	}
	up := resample(bg, w4, h4, g.w, g.h, triangle, 1, false)
	out := newRaster(g.w, g.h)
	for i, v := range g.p {
		d := max(float32(up[i]), 0.05)
		out.p[i] = min(max(v/d, 0), 1)
	}
	return out
}

// TestNormalizeRowByRow: the page divided row by row is the page divided
// by the whole enlarged plane, to the bit, whatever its size.
func TestNormalizeRowByRow(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, sz := range [][2]int{{4, 4}, {7, 5}, {33, 61}, {211, 157}, {640, 480}} {
		g := newRaster(sz[0], sz[1])
		for i := range g.p {
			// A paper of slow gradients under sparse ink.
			x, y := i%g.w, i/g.w
			g.p[i] = float32(0.6 + 0.3*float64(x)/float64(g.w) + 0.1*float64(y)/float64(g.h))
			if r.Intn(9) == 0 {
				g.p[i] = r.Float32() * 0.4
			}
		}
		want := normalizeWhole(g.clone())
		got := normalize(g)
		for i := range want.p {
			if got.p[i] != want.p[i] {
				t.Fatalf("%dx%d: pixel %d is %v, want %v", sz[0], sz[1], i, got.p[i], want.p[i])
			}
		}
	}
}
