package document

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/kevung/blunderdb/pkg/blunderdb/document/structure"
)

// Calibration is what a person showed of a document on one of its
// diagrams, when the reading alone finds few diagrams or leaves most of them
// uncertain: it holds for the whole document, is kept in the Relevé's
// header (Source.Calibration) and the document is read again under it. Every
// gesture is optional; a place is a fraction of its page (0 to 1), so the
// page may be shown at any size. A calibration takes the place of what the
// reader learns of the document's style, never of a cross-check: a diagram
// is sure only when its printed pips agree with it.
type Calibration struct {
	// Page is the page shown, from 1 (the picture's rank in a written
	// document).
	Page int `json:"page"`
	// Field is the playing field of the diagram shown: a drawing of its
	// size elsewhere is read as a diagram framed alike.
	Field *Rect `json:"field,omitempty"`
	// Bottom and Top are a checker of the player whose home board is in the
	// bottom row and one of the other player: their greys are the two
	// checker classes.
	Bottom *Point `json:"bottom,omitempty"`
	Top    *Point `json:"top,omitempty"`
	// Home is the side of the bottom player's home board, "left" or
	// "right": the direction of play, no longer assumed.
	Home string `json:"home,omitempty"`
	// Stack is a stack of checkers and its count: the stacking step.
	Stack *StackHint `json:"stack,omitempty"`
	// Pips is where a pip count is printed beside the diagram shown.
	Pips *Point `json:"pips,omitempty"`
}

// Point is a place on a page, in fractions of its width and height.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// StackHint is a stack of Count checkers, from the centre of its lowest
// checker to that of its highest.
type StackHint struct {
	Base  Point `json:"base"`
	Top   Point `json:"top"`
	Count int   `json:"count"`
}

// ErrCalibration is the refusal of a calibration that does not hold
// together; it matches ErrInvalid.
var ErrCalibration = fmt.Errorf("document: calibration refused: %w", ErrInvalid)

func (p *Point) pair() [2]float64 {
	if p == nil {
		return [2]float64{}
	}
	return [2]float64{p.X, p.Y}
}

// hints are the calibration in the reader's terms, its page from 0.
func (c *Calibration) hints() *structure.Hints {
	if c == nil {
		return nil
	}
	h := &structure.Hints{Page: c.Page - 1, Bottom: c.Bottom.pair(), Top: c.Top.pair(), Home: c.Home, Pips: c.Pips.pair()}
	if f := c.Field; f != nil {
		h.Field = [4]float64{f.X, f.Y, f.X + f.W, f.Y + f.H}
	}
	if s := c.Stack; s != nil {
		h.StackBase, h.StackTop, h.StackCount = s.Base.pair(), s.Top.pair(), s.Count
	}
	return h
}

// Validate reports the first fault of the calibration.
func (c *Calibration) Validate() error {
	if c.Page < 1 {
		return fmt.Errorf("%w: page %d, pages run from 1", ErrCalibration, c.Page)
	}
	if c.Field == nil && c.Bottom == nil && c.Top == nil && c.Home == "" && c.Stack == nil && c.Pips == nil {
		return fmt.Errorf("%w: no gesture", ErrCalibration)
	}
	for _, p := range []*Point{c.Bottom, c.Top, c.Pips} {
		if p != nil && *p == (Point{}) {
			return fmt.Errorf("%w: a place at the page's very corner", ErrCalibration)
		}
	}
	if err := c.hints().Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrCalibration, err)
	}
	return nil
}

// DecodeCalibration reads a calibration (JSON) and validates it; unknown
// fields and trailing data are refusals.
func DecodeCalibration(data []byte) (*Calibration, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var c Calibration
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCalibration, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: data after the calibration", ErrCalibration)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// ReadCalibration reads a calibration file: a calibration, or a Relevé
// whose header carries one (the calibration of an earlier reading).
func ReadCalibration(path string) (*Calibration, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if r, err := Decode(data); err == nil {
		if r.Document.Calibration == nil {
			return nil, fmt.Errorf("%w: the relevé %s carries no calibration", ErrCalibration, path)
		}
		return r.Document.Calibration, nil
	}
	return DecodeCalibration(data)
}
