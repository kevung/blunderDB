package document

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// sansPipsCalibration is shown on the first page of testdata/sans-pips (a
// page of 1275×1650 pixels, its first diagram's field at 303-771 × 203-599,
// dark checkers for the bottom player, home on the right).
func sansPipsCalibration(t *testing.T, home string) *Calibration {
	t.Helper()
	r, err := AnalyzeFile("testdata/sans-pips", AnalyzeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	e := r.Entries[0]
	_ = e
	const W, H = 1275.0, 1650.0
	c := &Calibration{Page: 1, Field: &Rect{X: 303 / W, Y: 203 / H, W: 468 / W, H: 396 / H}, Home: home}
	// The bottom player's checkers are the dark ones: the first dark disc
	// met in the field. The light ones are filled with the paper's white,
	// the grey of the field's middle band, between the two rows' points.
	f, err := os.Open("testdata/sans-pips/p001.png")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	dark := func(x, y int) bool {
		for dy := -6; dy <= 6; dy++ {
			for dx := -6; dx <= 6; dx++ {
				if g, _, _, _ := img.At(x+dx, y+dy).RGBA(); g > 0x6000 {
					return false
				}
			}
		}
		return true
	}
	for y := 210; y < 595 && c.Bottom == nil; y += 2 {
		for x := 310; x < 765; x += 2 {
			if dark(x, y) {
				c.Bottom = &Point{X: float64(x) / W, Y: float64(y) / H}
				break
			}
		}
	}
	c.Top = &Point{X: 321 / W, Y: 401 / H}
	if c.Bottom == nil || c.Top == nil {
		t.Fatal("no checker of each player in the bottom right quarter")
	}
	return c
}

// TestAnalyzeCalibrated: a document whose direction of play was assumed
// reads it as shown under a calibration; the Relevé keeps the calibration
// in its header, decodes back with it, and its defaults no longer carry an
// assumed direction. A calibration file is read alone or from a Relevé.
func TestAnalyzeCalibrated(t *testing.T) {
	plain, err := AnalyzeFile("testdata/sans-pips", AnalyzeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if d := plain.Document.Defaults; d == nil || d.Direction == nil {
		t.Fatal("the uncalibrated reading does not assume its direction")
	}
	c := sansPipsCalibration(t, "right")
	r, err := AnalyzeFile("testdata/sans-pips", AnalyzeOptions{Calibration: c})
	if err != nil {
		t.Fatal(err)
	}
	if r.Document.Calibration != c {
		t.Error("the Relevé does not keep its calibration")
	}
	if d := r.Document.Defaults; d != nil && d.Direction != nil {
		t.Errorf("direction %+v assumed under a calibration that shows it", d.Direction)
	}
	// The direction shown decides the positions (package structure checks
	// that the one shown right is the one drawn).
	left, err := AnalyzeFile("testdata/sans-pips", AnalyzeOptions{Calibration: sansPipsCalibration(t, "left")})
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range r.Entries {
		if l := left.Entries[i].Position; e.Position == l {
			t.Errorf("rank %d: %s shown right and left", e.Rank, l)
		}
		if hasDoubt(e.Doubts, AssumedDirectionDoubt) {
			t.Errorf("rank %d: direction doubt under a calibration", e.Rank)
		}
	}
	data, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.Document.Calibration == nil || back.Document.Calibration.Home != "right" {
		t.Errorf("calibration after a round trip: %+v", back.Document.Calibration)
	}
	dir := t.TempDir()
	rp := filepath.Join(dir, "r.json")
	if err := os.WriteFile(rp, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadCalibration(rp); err != nil || got.Home != "right" {
		t.Errorf("calibration read from a Relevé: %+v, %v", got, err)
	}
	cp := filepath.Join(dir, "c.json")
	if err := os.WriteFile(cp, []byte(`{"page": 1, "home": "left", "bottom": {"x": 0.3, "y": 0.35}, "top": {"x": 0.3, "y": 0.13}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadCalibration(cp); err != nil || got.Home != "left" {
		t.Errorf("calibration file: %+v, %v", got, err)
	}
}

// TestCalibrationRefused: a calibration that does not hold together is
// refused by name, alone and in a Relevé's header.
func TestCalibrationRefused(t *testing.T) {
	for name, js := range map[string]string{
		"no gesture":       `{"page": 1}`,
		"page 0":           `{"page": 0, "home": "left", "bottom": {"x": 0.3, "y": 0.3}, "top": {"x": 0.3, "y": 0.1}}`,
		"unknown field":    `{"page": 1, "cube": {"x": 0.3, "y": 0.3}}`,
		"home alone":       `{"page": 1, "home": "left"}`,
		"stack no field":   `{"page": 1, "stack": {"base": {"x": 0.3, "y": 0.3}, "top": {"x": 0.3, "y": 0.2}, "count": 5}}`,
		"trailing":         `{"page": 1, "home": "left", "bottom": {"x": 0.3, "y": 0.3}, "top": {"x": 0.3, "y": 0.1}} {}`,
		"corner of page":   `{"page": 1, "bottom": {"x": 0, "y": 0}, "top": {"x": 0.3, "y": 0.1}}`,
		"checker off page": `{"page": 1, "bottom": {"x": 1.3, "y": 0.3}, "top": {"x": 0.3, "y": 0.1}}`,
	} {
		if _, err := DecodeCalibration([]byte(js)); !errors.Is(err, ErrCalibration) || !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err %v, want ErrCalibration", name, err)
		}
	}
	r, err := AnalyzeFile("testdata/sans-pips", AnalyzeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r.Document.Calibration = &Calibration{Page: 1, Home: "up"}
	if err := r.Validate(); !errors.Is(err, ErrInvalid) {
		t.Errorf("a Relevé with a bad calibration: %v", err)
	}
}
