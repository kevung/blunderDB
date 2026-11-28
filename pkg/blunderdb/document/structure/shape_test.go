package structure

import "testing"

// glyph paints a bar mark (a "1"-like stroke with a foot, or a box) in a
// paper raster, at an offset and a scale.
func glyph(box bool, ox, oy, scale int) *raster {
	g := newRaster(40, 40)
	for i := range g.p {
		g.p[i] = 1
	}
	ink := func(x, y int) { g.p[(oy+y)*g.w+ox+x] = 0.1 }
	for y := 0; y < 8*scale; y++ {
		for x := 0; x < 5*scale; x++ {
			on := x >= 2*scale && x < 3*scale || y >= 7*scale
			if box {
				on = x < scale || x >= 4*scale || y < scale || y >= 7*scale
			}
			if on {
				ink(x, y)
			}
		}
	}
	return g
}

func TestShapeTellsTheSameMarkFromAnother(t *testing.T) {
	one := shapeOf(glyph(false, 5, 5, 2), 0, 0, 40, 40)
	moved := shapeOf(glyph(false, 12, 9, 3), 0, 0, 40, 40)
	other := shapeOf(glyph(true, 5, 5, 2), 0, 0, 40, 40)
	if one == "" || !SameShape(one, moved) {
		t.Fatalf("the same mark moved and larger: %q %q", one, moved)
	}
	if SameShape(one, other) {
		t.Fatalf("two marks taken as one: %q %q", one, other)
	}
	if SameShape("", "") || shapeOf(newRaster(40, 40), 0, 0, 40, 40) != "" {
		t.Error("an empty box has a shape")
	}
}
