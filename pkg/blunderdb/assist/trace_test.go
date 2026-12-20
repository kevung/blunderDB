package assist

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// smallTrace is the file the webview's own test writes: two pictures, a black
// one between them, the pictures ending a second before the sound.
func smallTrace(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/trace.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestParseTrace_ReadsWhatTheWebviewWrites(t *testing.T) {
	tr, err := ParseTrace(smallTrace(t))
	if err != nil {
		t.Fatal(err)
	}
	if tr.DurationMS != 2000 || tr.Dice.Radius != 20 || !slices.Equal(tr.Dice.MS, []int64{0, 500}) ||
		!slices.Equal(tr.Dice.Black, []int64{250}) || *tr.Dice.EndMS != 1000 || tr.View != (View{HomeRight: true}) {
		t.Errorf("read %+v", tr)
	}
	// The webview wrote a ramp in each array: -0.5 a step in the peaks, -0.1 in the classes.
	if x, y, h := tr.Dice.Peak(1, 2); x != -15 || y != -15.5 || h != -16 {
		t.Errorf("peak %v %v %v", x, y, h)
	}
	if lp := tr.Dice.Classes(1, 1); len(lp) != classes || math.Abs(float64(lp[6])+6.9) > 1e-5 {
		t.Errorf("classes %v", lp)
	}
	r := tr.Rests[0]
	if r.PreviousEndMS != nil || r.RollMS != 750 || r.MS != 0 || math.Abs(float64(r.Points[1151])+11.51) > 1e-5 || r.Seen[23] != 1 {
		t.Errorf("rest %+v", r)
	}
	if got, want := tr.Dice.Unseen(), []Span{{250, 500}, {750, 2000}}; !slices.Equal(got, want) {
		t.Errorf("unseen %v, want %v", got, want)
	}
}

func raw32(values ...float32) []byte {
	var out []byte
	for _, v := range values {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(v))
	}
	return out
}

func instants(ms ...int32) []byte {
	var out []byte
	for _, v := range ms {
		out = binary.LittleEndian.AppendUint32(out, uint32(v)) // #nosec G115 -- the bits of an int32
	}
	return out
}

func TestParseTrace_RefusesWhatNoPassWrites(t *testing.T) {
	first := func(b []byte, v float32) []byte { return append(raw32(v), b[4:]...) }
	nan, inf := float32(math.NaN()), float32(math.Inf(-1))
	end := func(ms int64) *int64 { return &ms }
	var good wireTrace
	var rests []wireRest
	if err := errors.Join(json.Unmarshal(smallTrace(t), &good), json.Unmarshal(good.Rests, &rests)); err != nil {
		t.Fatal(err)
	}
	write := func(list ...wireRest) json.RawMessage {
		raw, err := json.Marshal(list)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	onRest := func(spoil func(*wireRest)) func(*wireTrace) {
		return func(w *wireTrace) {
			r := rests[0]
			spoil(&r)
			w.Rests = write(r)
		}
	}
	rolls := func(ms ...int64) json.RawMessage {
		var list []wireRest
		for _, at := range ms {
			r := rests[0]
			r.RollMS = at
			list = append(list, r)
		}
		return write(list...)
	}
	for name, spoil := range map[string]func(*wireTrace){
		"a later version":             func(w *wireTrace) { w.Version = TraceVersion + 1 },
		"no version":                  func(w *wireTrace) { w.Version = 0 },
		"no duration":                 func(w *wireTrace) { w.DurationMS = 0 },
		"an endless video":            func(w *wireTrace) { w.DurationMS = math.MaxInt64 },
		"no radius":                   func(w *wireTrace) { w.Dice.Radius = 0 },
		"half an instant":             func(w *wireTrace) { w.Dice.MS = w.Dice.MS[:6] },
		"an instant too many":         func(w *wireTrace) { w.Dice.MS = instants(0, 500, 750) },
		"instants going back":         func(w *wireTrace) { w.Dice.MS = instants(500, 0) },
		"the same instant twice":      func(w *wireTrace) { w.Dice.MS = instants(500, 500) },
		"another sampling":            func(w *wireTrace) { w.Dice.MS = instants(0, 125) },
		"a negative instant":          func(w *wireTrace) { w.Dice.MS = instants(-250, 500) },
		"a picture after the last":    func(w *wireTrace) { w.Dice.EndMS = end(500) },
		"pictures ending too late":    func(w *wireTrace) { w.Dice.EndMS = end(2001) },
		"short peaks":                 func(w *wireTrace) { w.Dice.Peaks = w.Dice.Peaks[4:] },
		"a peak that is no number":    func(w *wireTrace) { w.Dice.Peaks = first(w.Dice.Peaks, nan) },
		"short classes":               func(w *wireTrace) { w.Dice.LogP = nil },
		"an infinite class":           func(w *wireTrace) { w.Dice.LogP = first(w.Dice.LogP, inf) },
		"black where a picture is":    func(w *wireTrace) { w.Dice.Black = []int64{500} },
		"black instants going back":   func(w *wireTrace) { w.Dice.Black = []int64{750, 250} },
		"black after the last":        func(w *wireTrace) { w.Dice.Black = []int64{1000} },
		"rests without a view":        func(w *wireTrace) { w.View = nil },
		"a rest after its roll":       onRest(func(r *wireRest) { r.MS = 751 }),
		"a rest before the video":     onRest(func(r *wireRest) { r.MS = -1 }),
		"a roll after the video":      onRest(func(r *wireRest) { r.RollMS = 2000 }),
		"the same roll twice":         func(w *wireTrace) { w.Rests = rolls(750, 750) },
		"rests that are no list":      func(w *wireTrace) { w.Rests = []byte(`{}`) },
		"more rests than pictures":    func(w *wireTrace) { w.Rests = rolls(750, 1000, 1250) },
		"a rest short of a point":     onRest(func(r *wireRest) { r.Points = r.Points[4:] }),
		"a point that is no number":   onRest(func(r *wireRest) { r.Points = first(r.Points, nan) }),
		"a bar that is no number":     onRest(func(r *wireRest) { r.Bar = first(r.Bar, nan) }),
		"a share that is no number":   onRest(func(r *wireRest) { r.Seen = first(r.Seen, nan) }),
		"a share for a missing point": onRest(func(r *wireRest) { r.Seen = append(r.Seen, raw32(1)...) }),
	} {
		t.Run(name, func(t *testing.T) {
			var w wireTrace
			if err := json.Unmarshal(smallTrace(t), &w); err != nil {
				t.Fatal(err)
			}
			spoil(&w)
			raw, err := json.Marshal(w)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseTrace(raw); !errors.Is(err, ErrBadTrace) {
				t.Errorf("ParseTrace: %v", err)
			}
			// Carried by a request, it is checked all the same.
			var request struct{ Trace Trace }
			if err := json.Unmarshal([]byte(`{"trace":`+string(raw)+`}`), &request); !errors.Is(err, ErrBadTrace) {
				t.Errorf("in a request: %v", err)
			}
		})
	}
	for _, text := range []string{"", "null", "[]", "{", `{"version":1}`, `{"version":1,"dice":{"ms":"?"}}`} {
		if _, err := ParseTrace([]byte(text)); !errors.Is(err, ErrBadTrace) {
			t.Errorf("%q: %v", text, err)
		}
	}
}

// peak is one sure die, showing face, on a picture.
type peak struct {
	x, y float32
	face int
}

// diceCache is the pictures at ms, each with its peaks, all as high.
func diceCache(durationMS int64, ms []int64, seen func(ms int64) []peak) DiceCache {
	c := DiceCache{MS: ms, durationMS: durationMS}
	for _, at := range ms {
		found := seen(at)
		for k := range peaks {
			p, height := peak{}, float32(0)
			if k < len(found) {
				p, height = found[k], 0.9
			}
			c.found = append(c.found, p.x, p.y, height)
			for class := range classes {
				lp := float32(-5)
				if class == p.face-1 {
					lp = -0.1
				}
				c.logp = append(c.logp, lp)
			}
		}
	}
	return c
}

// diceAt is two dice, a 3 and a 5, lying still on the pictures at ms.
func diceAt(durationMS int64, ms ...int64) DiceCache {
	return diceCache(durationMS, ms, func(int64) []peak { return []peak{{100, 50, 3}, {200, 50, 5}} })
}

func every(from, to int64) (ms []int64) {
	for ; from < to; from += stepMS {
		ms = append(ms, from)
	}
	return ms
}

// A hole in the pictures is known as such: the roll it cuts in two comes back
// as two events, and the stretch between them is not one without dice.
func TestUnseen_TellsAHoleFromNoDice(t *testing.T) {
	c := diceAt(20000, append(every(0, 5000), every(10000, 15000)...)...)
	events := c.events()
	if len(events) != 2 || events[0].T1 != 4750 || events[1].T0 != 10000 {
		t.Fatalf("events %+v", events)
	}
	if got, want := c.Unseen(), []Span{{5000, 10000}, {15000, 20000}}; !slices.Equal(got, want) {
		t.Errorf("unseen %v, want %v", got, want)
	}
	whole := diceAt(5001, every(0, 5001)...)
	if got := whole.Unseen(); got != nil {
		t.Errorf("a video seen whole: %v", got)
	}
	blind := diceAt(5000)
	if got := blind.events(); got == nil || len(got) != 0 {
		t.Errorf("events of nothing: %v", got)
	}
	if got := blind.Unseen(); !slices.Equal(got, []Span{{0, 5000}}) {
		t.Errorf("nothing seen: %v", got)
	}
}

func TestEvents_FollowTheDice(t *testing.T) {
	three, five := peak{100, 50, 3}, peak{200, 50, 5}
	for name, tc := range map[string]struct {
		ms   []int64
		seen func(ms int64) []peak
		want []Span
	}{
		"a hand over the dice for a second and a half": {
			append(every(0, 2000), every(3250, 6000)...),
			func(int64) []peak { return []peak{three, five} },
			[]Span{{0, 5750}},
		},
		"a hand staying longer": {
			append(every(0, 2000), every(3500, 6000)...),
			func(int64) []peak { return []peak{three, five} },
			[]Span{{0, 1750}, {3500, 5750}},
		},
		"two marks on one die": {
			every(0, 5000),
			func(int64) []peak { return []peak{three, {102, 50, 3}} },
			[]Span{},
		},
		"dice touching, a mark between them": {
			every(0, 5000),
			func(int64) []peak { return []peak{three, {108, 50, 5}, {104, 50, 1}} },
			[]Span{{0, 4750}},
		},
		"a die moving as far as a still one may not": {
			every(0, 5000),
			func(ms int64) []peak {
				if ms < 2500 {
					return []peak{three, five}
				}
				return []peak{{105, 50, 3}, five}
			},
			[]Span{{0, 2250}, {2500, 4750}},
		},
		"dice left for a minute": {
			every(0, 60250),
			func(int64) []peak { return []peak{three, five} },
			[]Span{{0, 60000}},
		},
		"four pictures in a second": {
			[]int64{0, 250, 500, 1000},
			func(int64) []peak { return []peak{three, five} },
			[]Span{{0, 1000}},
		},
		"a mark of the table": {
			every(0, 60500),
			func(ms int64) []peak {
				if ms < 5000 {
					return []peak{five, three}
				}
				return []peak{five}
			},
			[]Span{},
		},
		"three pictures in a second": {
			[]int64{0, 250, 1000},
			func(int64) []peak { return []peak{three, five} },
			[]Span{},
		},
		"dice gone too soon": {
			every(0, 5000),
			func(ms int64) []peak {
				if ms < 1000 {
					return []peak{three, five}
				}
				return nil
			},
			[]Span{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := diceCache(80000, tc.ms, tc.seen)
			got := []Span{}
			for _, e := range c.events() {
				got = append(got, Span{e.T0, e.T1})
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("events %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRestsOf_PairsRestsWithTheirEvents(t *testing.T) {
	events := []Event{{T0: 2000, T1: 4000}, {T0: 9000, T1: 11000}, {T0: 15000, T1: 16000}}
	end := func(ms int64) *int64 { return &ms }
	tr := Trace{DurationMS: 30000, Rests: []Rest{{RollMS: 2000, Reading: Reading{MS: 500}}, {PreviousEndMS: end(11000), RollMS: 15000, Reading: Reading{MS: 12000}}}}
	got, err := tr.RestsOf(events)
	if err != nil || len(got) != 3 || got[0].MS != 500 || got[1] != nil || got[2].MS != 12000 {
		t.Fatalf("rests %v, %v", got, err)
	}
	for name, r := range map[string]Rest{
		"of another roll":         {PreviousEndMS: end(4000), RollMS: 9250},
		"after the last event":    {PreviousEndMS: end(16000), RollMS: 20000},
		"after another event":     {PreviousEndMS: end(4250), RollMS: 9000},
		"first, but not its roll": {RollMS: 9000},
		"not first, but its roll": {PreviousEndMS: end(1000), RollMS: 2000},
	} {
		tr := Trace{DurationMS: 30000, Rests: []Rest{r}}
		if _, err := tr.RestsOf(events); !errors.Is(err, ErrBadTrace) {
			t.Errorf("a rest %s: %v", name, err)
		}
	}
}

func TestOrientFromStarts_WithoutAnOpeningKnowsNothing(t *testing.T) {
	if _, ok, err := OrientFromStarts(nil, View{}); ok || err != nil {
		t.Errorf("no picture: ok %v, %v", ok, err)
	}
	// An empty board fits every sense as badly.
	r := Reading{Points: make([]float32, pointsSize), Bar: make([]float32, barSize), Seen: slices.Repeat([]float32{1}, bands)}
	if start, ok, err := OrientFromStarts([]Reading{r}, View{HomeRight: true}); ok || err != nil {
		t.Errorf("an empty board: %+v, ok %v, %v", start, ok, err)
	}
	if _, _, err := OrientFromStarts([]Reading{{}}, View{}); !errors.Is(err, ErrBadReading) {
		t.Errorf("an empty reading: %v", err)
	}
}

// Only the pictures closest to an opening vote, so a match's other boards say nothing.
func TestOrientFromStarts_ListensToTheOpenings(t *testing.T) {
	want := View{HomeRight: true, Player1Bottom: true}
	start := domain.InitializePosition().Board
	// A band out of the picture reads as anything.
	hidden := seeing(start, want, 12)
	hidden.Points[12*colors*counts+counts+9], hidden.Seen[12] = 1, 0.4
	// The bar point, empty, reads as holding one checker.
	hidden.Points[17*colors*counts+counts+1] = 1
	rests := slices.Repeat([]Reading{seeing(domain.Board{}, want, 12)}, 5)
	rests = append(rests, slices.Repeat([]Reading{hidden}, 10)...)
	got, ok, err := OrientFromStarts(rests, View{HomeRight: true})
	if err != nil || !ok || got.View != want || got.Gaps[0] != 10 {
		t.Errorf("%+v, ok %v, %v", got, ok, err)
	}
}

func TestParseTrace_StopsAtTheFirstWrongRest(t *testing.T) {
	var w wireTrace
	if err := json.Unmarshal(smallTrace(t), &w); err != nil {
		t.Fatal(err)
	}
	w.Rests = []byte("[" + strings.Repeat("{},", 1<<20) + "{}]")
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err = ParseTrace(raw)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrBadTrace) {
		t.Errorf("a million empty rests: %v", err)
	}
	if took := after.TotalAlloc - before.TotalAlloc; took > 8*uint64(len(raw)) {
		t.Errorf("%d bytes allocated for a text of %d", took, len(raw))
	}
}

func TestTrace_RefusesARequestWithoutOne(t *testing.T) {
	var request struct{ Trace Trace }
	if err := json.Unmarshal([]byte(`{}`), &request); err != nil {
		t.Fatal(err)
	}
	_, events := request.Trace.Events()
	_, rests := request.Trace.RestsOf(nil)
	_, _, orient := request.Trace.Orient()
	for name, err := range map[string]error{"Events": events, "RestsOf": rests, "Orient": orient} {
		if !errors.Is(err, ErrBadTrace) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
