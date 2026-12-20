package assist

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// TraceVersion is the one version of the trace ParseTrace reads.
const TraceVersion = 1

const (
	peaks   = 8
	classes = 7 // the faces 1 to 6, then "not a die"
	faces   = 6
	// stepMS is the time between two pictures of the dice pass.
	stepMS = 250
)

// ErrBadTrace reports a trace that is not what a pass over a video writes.
var ErrBadTrace = errors.New("assist: not a trace of observations")

// Trace is what the webview observed on a whole video: the dice of every
// picture, then the board at rest before each roll. It only comes from
// ParseTrace or from JSON, checked either way; the zero Trace, what a request
// without one leaves, is refused by Events, RestsOf and Orient.
type Trace struct {
	// DurationMS is the length of the video.
	DurationMS int64
	Dice       DiceCache
	// View is what the calibration says of the board; its Player1Bottom says
	// nothing until Orient.
	View View
	// Rests are in the order of the video; none before the second pass.
	Rests []Rest
}

// DiceCache is what the dice networks read on the pictures of a video, one row
// per picture that showed something.
type DiceCache struct {
	// Radius is the size of a die the networks read at, in pixels.
	Radius float64
	// MS are the instants of the rows, increasing.
	MS []int64
	// Black are the instants where the video is black: they have no row.
	Black []int64
	// EndMS is the first instant asked for after the last picture, when the
	// pictures stop before DurationMS; nil when they do not.
	EndMS *int64

	durationMS int64
	found      []float32
	logp       []float32
}

// Peak is the place, in pixels of the picture, and the height of peak k of a row.
func (c *DiceCache) Peak(row, k int) (x, y, height float32) {
	p := c.found[(row*peaks+k)*3:]
	return p[0], p[1], p[2]
}

// Classes are the log-probabilities of peak k of a row: the faces 1 to 6, then
// "not a die".
func (c *DiceCache) Classes(row, k int) []float32 {
	at := (row*peaks + k) * classes
	return c.logp[at : at+classes]
}

// Span is a stretch of the video, To excluded.
type Span struct {
	FromMS int64 `json:"fromMs"`
	ToMS   int64 `json:"toMs"`
}

// Unseen are the stretches no row covers, whatever the reason: black pictures,
// pictures never read, or the pictures ending before the sound. Nothing is known
// of the dice there.
func (c *DiceCache) Unseen() []Span {
	var out []Span
	next := int64(0)
	for _, ms := range c.MS {
		if ms-next >= stepMS {
			out = append(out, Span{next, ms})
		}
		next = ms + stepMS
	}
	if next < c.durationMS {
		out = append(out, Span{next, c.durationMS})
	}
	return out
}

// Rest is the picture of the board at rest before a roll.
type Rest struct {
	// PreviousEndMS is the end of the event before the roll, nil for the first.
	PreviousEndMS *int64
	// RollMS is the start of the roll's event.
	RollMS int64
	Reading
}

// Events finds the rolls over the whole video, never nil without an error. No
// event in a stretch of Dice.Unseen is not the same as no dice there.
func (t *Trace) Events() ([]Event, error) {
	if err := t.read(); err != nil {
		return nil, err
	}
	return t.Dice.events(), nil
}

// read fails on a Trace no JSON went into.
func (t *Trace) read() error {
	if t.DurationMS == 0 {
		return fmt.Errorf("%w: none was given", ErrBadTrace)
	}
	return nil
}

// RestsOf gives each event the board seen before it, nil where no picture showed
// one. It fails on a rest that belongs to none of them: the trace was put
// together from two passes that do not go together.
func (t *Trace) RestsOf(events []Event) ([]*Reading, error) {
	if err := t.read(); err != nil {
		return nil, err
	}
	out := make([]*Reading, len(events))
	next := 0
	for i := range t.Rests {
		r := &t.Rests[i]
		for next < len(events) && events[next].T0 < r.RollMS {
			next++
		}
		if next == len(events) || events[next].T0 != r.RollMS || !r.follows(events[:next]) {
			return nil, fmt.Errorf("%w: the rest before %d ms goes with no event", ErrBadTrace, r.RollMS)
		}
		out[next] = &r.Reading
	}
	return out, nil
}

func (r *Rest) follows(before []Event) bool {
	if len(before) == 0 || r.PreviousEndMS == nil {
		return len(before) == 0 && r.PreviousEndMS == nil
	}
	return before[len(before)-1].T1 == *r.PreviousEndMS
}

// Orient finds the View of the whole trace, as OrientFromStarts.
func (t *Trace) Orient() (start StartView, ok bool, err error) {
	if err := t.read(); err != nil {
		return StartView{}, false, err
	}
	readings := make([]Reading, len(t.Rests))
	for i, r := range t.Rests {
		readings[i] = r.Reading
	}
	return OrientFromStarts(readings, t.View)
}

// wireTrace is the JSON: the large arrays are little-endian float32 or int32, in base64.
type wireTrace struct {
	Version    int   `json:"version"`
	DurationMS int64 `json:"durationMs"`
	Dice       struct {
		Radius float64 `json:"radius"`
		MS     []byte  `json:"ms"`
		Peaks  []byte  `json:"peaks"`
		LogP   []byte  `json:"logp"`
		Black  []int64 `json:"black"`
		EndMS  *int64  `json:"endMs"`
	} `json:"dice"`
	View *View `json:"view"`
	// Rests is a list of wireRest, read one by one.
	Rests json.RawMessage `json:"rests"`
}

type wireRest struct {
	PreviousEndMS *int64 `json:"previousEndMs"`
	RollMS        int64  `json:"rollMs"`
	MS            int64  `json:"ms"`
	Points        []byte `json:"points"`
	Bar           []byte `json:"bar"`
	Seen          []byte `json:"seen"`
}

// ParseTrace reads and checks a trace. Every error is an ErrBadTrace.
func ParseTrace(data []byte) (*Trace, error) {
	t := new(Trace)
	if err := json.Unmarshal(data, t); err != nil {
		if errors.Is(err, ErrBadTrace) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", ErrBadTrace, err)
	}
	return t, nil
}

// UnmarshalJSON reads and checks a trace, so that one carried by a request is checked too.
func (t *Trace) UnmarshalJSON(data []byte) error {
	// The version first: what another version holds may not even decode here.
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return fmt.Errorf("%w: %w", ErrBadTrace, err)
	}
	if head.Version != TraceVersion {
		return fmt.Errorf("%w: version %d, this program reads version %d", ErrBadTrace, head.Version, TraceVersion)
	}
	var w wireTrace
	if err := json.Unmarshal(data, &w); err != nil {
		return fmt.Errorf("%w: %w", ErrBadTrace, err)
	}
	out, err := w.trace()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBadTrace, err)
	}
	*t = out
	return nil
}

func (w *wireTrace) trace() (Trace, error) {
	if w.DurationMS <= 0 || w.DurationMS > math.MaxInt32 {
		return Trace{}, fmt.Errorf("a video of %d ms", w.DurationMS)
	}
	dice, err := w.diceCache()
	if err != nil {
		return Trace{}, err
	}
	out := Trace{DurationMS: w.DurationMS, Dice: dice}
	if out.Rests, err = w.rests(len(dice.MS)); err != nil {
		return Trace{}, err
	}
	if w.View != nil {
		out.View = *w.View
	} else if len(out.Rests) > 0 {
		return Trace{}, errors.New("rests without a view")
	}
	return out, nil
}

// rests reads at most limit rests and stops at the first one that is wrong: a
// short text can hold millions of empty ones.
func (w *wireTrace) rests(limit int) ([]Rest, error) {
	if len(w.Rests) == 0 || string(w.Rests) == "null" {
		return nil, nil
	}
	list := json.NewDecoder(bytes.NewReader(w.Rests))
	if open, err := list.Token(); err != nil || open != json.Delim('[') {
		return nil, errors.New("rests that are no list")
	}
	var out []Rest
	last := int64(-1)
	for i := 0; list.More(); i++ {
		if i == limit {
			return nil, fmt.Errorf("more than %d rests, one for each picture", limit)
		}
		var one wireRest
		if err := list.Decode(&one); err != nil {
			return nil, fmt.Errorf("rest %d: %w", i, err)
		}
		r, err := one.rest()
		if err != nil {
			return nil, fmt.Errorf("rest %d: %w", i, err)
		}
		if r.RollMS <= last || r.RollMS >= w.DurationMS || r.MS < 0 || r.MS > r.RollMS {
			return nil, fmt.Errorf("rest %d: at %d ms, before a roll at %d ms", i, r.MS, r.RollMS)
		}
		last = r.RollMS
		out = append(out, r)
	}
	return out, nil
}

func (w *wireTrace) diceCache() (DiceCache, error) {
	d := w.Dice
	none := DiceCache{}
	if !(d.Radius > 0) || math.IsInf(d.Radius, 0) {
		return none, fmt.Errorf("a die of radius %v", d.Radius)
	}
	if len(d.MS)%4 != 0 {
		return none, fmt.Errorf("instants: %d bytes", len(d.MS))
	}
	rows := len(d.MS) / 4
	c := DiceCache{Radius: d.Radius, MS: make([]int64, rows), Black: d.Black, EndMS: d.EndMS, durationMS: w.DurationMS}
	end := w.DurationMS
	if d.EndMS != nil {
		if *d.EndMS < 0 || *d.EndMS > end {
			return none, fmt.Errorf("pictures ending at %d ms of %d", *d.EndMS, end)
		}
		end = *d.EndMS
	}
	lit := make(map[int64]bool, rows)
	// The tracks are set for one picture every stepMS: closer ones are another sampling.
	last := int64(-stepMS)
	for i := range c.MS {
		ms := int64(int32(binary.LittleEndian.Uint32(d.MS[4*i:]))) // #nosec G115 -- the bits of an int32
		if ms < last+stepMS || ms >= end {
			return none, fmt.Errorf("picture %d at %d ms, after one at %d, pictures ending at %d", i, ms, last, end)
		}
		c.MS[i], last, lit[ms] = ms, ms, true
	}
	last = -1
	for _, ms := range d.Black {
		if ms <= last || ms >= end || lit[ms] {
			return none, fmt.Errorf("a black picture at %d ms", ms)
		}
		last = ms
	}
	var err error
	if c.found, err = floats("peaks", d.Peaks, rows*peaks*3); err != nil {
		return none, err
	}
	if c.logp, err = floats("dice log-probabilities", d.LogP, rows*peaks*classes); err != nil {
		return none, err
	}
	return c, nil
}

func (w *wireRest) rest() (Rest, error) {
	r := Rest{PreviousEndMS: w.PreviousEndMS, RollMS: w.RollMS, Reading: Reading{MS: w.MS}}
	var err error
	if r.Points, err = floats("points", w.Points, pointsSize); err != nil {
		return r, err
	}
	if r.Bar, err = floats("bar", w.Bar, barSize); err != nil {
		return r, err
	}
	r.Seen, err = floats("shares seen", w.Seen, bands)
	return r, err
}

func floats(what string, raw []byte, want int) ([]float32, error) {
	if len(raw) != 4*want {
		return nil, fmt.Errorf("%s: %d bytes where %d values are due", what, len(raw), want)
	}
	out := make([]float32, want)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
		if v := float64(out[i]); math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("%s: value %d is %v", what, i, out[i])
		}
	}
	return out, nil
}
