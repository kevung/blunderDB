package assist

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// picturesBut is the instants of the pictures of a video of endMS, those of unseen missing.
func picturesBut(endMS int64, unseen ...Span) *DiceCache {
	c := &DiceCache{durationMS: endMS}
	for ms := int64(0); ms < endMS; ms += stepMS {
		if !slices.ContainsFunc(unseen, func(s Span) bool { return ms >= s.FromMS && ms < s.ToMS }) {
			c.MS = append(c.MS, ms)
		}
	}
	c.found, c.logp = make([]float32, len(c.MS)*3*peaks), make([]float32, len(c.MS)*classes*peaks)
	return c
}

// sureEvent is an event from t0 to t1 nobody can misread.
func sureEvent(t0, t1 int64, roll int) (e Event) {
	e.T0, e.T1 = t0, t1
	e.Frames, e.Peaks = []int{0}, [2][]int{{0}, {0}}
	for die, face := range rolls[roll] {
		for f := range e.LogP[die] {
			e.LogP[die][f] = -12
		}
		e.LogP[die][face-1] = -0.01
	}
	return e
}

var fromBelow = View{HomeRight: true, Player1Bottom: true}

func TestNewDecoder_FindsWhereTheVideoHides(t *testing.T) {
	var events []Event
	var rests []*Reading
	for i := range 5 {
		t0 := int64(i+1) * 10000
		events = append(events, sureEvent(t0, t0+3000, 2))
		r := torn(fromBelow, openingBoard, openingBoard)
		r.MS = t0 - 4000
		rests = append(rests, r)
	}
	c := picturesBut(60000,
		Span{17000, 17000 + pairMS - stepMS}, // too short for a roll
		Span{27000, 27000 + pairMS},          // after the picture before event 2
		Span{33500, 33500 + pairMS},          // before the picture before event 3
		Span{42000, 42000 + pairMS - stepMS}, // while the dice of event 3 lie there
	)
	d, err := newDecoder(context.Background(), c, events, rests, fromBelow, counted, newPlayCache(), false, sideBySide)
	if err != nil {
		t.Fatal(err)
	}
	if want := []bool{false, false, true, true, false}; !slices.Equal(d.gap, want) {
		t.Errorf("a roll may be hidden before %v, want %v", d.gap, want)
	}
	if want := []bool{false, false, true, false, false}; !slices.Equal(d.stale, want) {
		t.Errorf("the picture may be out of date before %v, want %v", d.stale, want)
	}
}

// Nothing was read of the video before the only event: that a roll went unseen there
// is as likely as not, where it is rare elsewhere.
func TestDecoder_ARollIsMissedMoreEasilyInAHole(t *testing.T) {
	var scores [2]float64
	for i, hole := range [2]bool{false, true} {
		d := &decoder{params: counted, gap: []bool{hole}}
		m := &moment{decoder: d}
		scores[i] = m.missedHere(false)
		if o := m.missedHere(true); hole && o != missedUnseen || !hole && o != counted.missedOpening {
			t.Errorf("hole %v: an opening roll is missed with chance %v", hole, o)
		}
	}
	if scores != [2]float64{counted.missed, missedUnseen} {
		t.Errorf("a roll is missed with chances %v", scores)
	}
	// The same 3-1 unseen before the same 6-5: only the hole tells the paths apart.
	for i, hole := range [2]bool{false, true} {
		c := picturesBut(20000)
		if hole {
			c = picturesBut(20000, Span{1000, 1000 + pairMS})
		}
		d, err := newDecoder(context.Background(), c, []Event{sureEvent(10000, 13000, 19)}, []*Reading{nil}, fromBelow, counted, newPlayCache(), false, sideBySide)
		if err != nil {
			t.Fatal(err)
		}
		// The opening rolls have chances of their own.
		start := openingBoard
		start[8], start[6], start[5] = -2, -4, -2
		beam, err := d.advance(context.Background(), 0, []*hypothesis{startAt(0, start, player1)}, true)
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(beam, func(h *hypothesis) bool {
			return h.last != nil && h.last.before != nil && h.last.before.step.kind == missed
		})
		if at < 0 {
			t.Fatalf("hole %v: no missed roll in the beam", hole)
		}
		scores[i] = beam[at].score
	}
	want := math.Log(missedUnseen*(1-missedUnseen)) - math.Log(counted.missed*(1-counted.missed))
	if got := scores[1] - scores[0]; math.Abs(got-want) > 1e-9 {
		t.Errorf("a hole adds %v to a path with a missed roll, want %v", got, want)
	}
}

// A picture taken before a hole does not show what was played in it: whatever it
// shows, the missed plays tried are the same.
func TestDecoder_AnOldPictureDoesNotChooseTheMissedPlay(t *testing.T) {
	book, odd := openingBoard, openingBoard
	book[8], book[6], book[5] = -2, -4, -2 // 8/5 6/5
	odd[13], odd[10], odd[6], odd[5] = -4, -1, -4, -1
	tried := func(shown board, stale bool) (out []board) {
		c := &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)}
		d, err := newDecoder(context.Background(), c, []Event{sureEvent(10000, 13000, 19)}, []*Reading{torn(fromBelow, shown, shown)}, fromBelow, counted, newPlayCache(), true, sideBySide)
		if err != nil {
			t.Fatal(err)
		}
		d.stale[0] = stale
		d.rests.prepare(0, 0)
		d.rests.prepare(1, 0)
		m := &moment{decoder: d, threshold: math.Inf(-1), looks: []*look{{hypothesis: startAt(0, openingBoard, player1), held: []board{openingBoard}}}}
		var searcher *gammonnet.Searcher
		looks, _ := m.missedBefore(0, searcher)
		for _, l := range looks {
			out = append(out, l.board)
		}
		return out
	}
	if a, b := tried(book, true), tried(odd, true); len(a) != beamMissed || !slices.Equal(a, b) {
		t.Errorf("an old picture chose the plays: %v, then %v", a, b)
	}
	if a, b := tried(book, false), tried(odd, false); a[0] != book || b[0] != odd {
		t.Errorf("the picture of the play did not choose it: %v, then %v", a[0], b[0])
	}
}

// Nor does it say what the pictures alone would have chosen.
func TestDecoder_AnOldPictureIsNotWhatWasSeen(t *testing.T) {
	book, odd := openingBoard, openingBoard
	book[8], book[6], book[5] = -2, -4, -2
	odd[13], odd[10], odd[6], odd[5] = -4, -1, -4, -1
	events := []Event{sureEvent(10000, 13000, 19), sureEvent(20000, 23000, 19)}
	c := &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)}
	d, err := newDecoder(context.Background(), c, events, []*Reading{torn(fromBelow, book, odd), nil}, fromBelow, counted, newPlayCache(), true, sideBySide)
	if err != nil {
		t.Fatal(err)
	}
	start := startAt(0, openingBoard, player1)
	n := &node{step: step{event: 0, kind: missed, board: book, roll: 2, side: player1}, stay: start.stay}
	if seen, ok := d.seenAlone(n, openingBoard, nil); !ok || seen != odd {
		t.Errorf("the picture of the play shows another: got %v, %v", seen, ok)
	}
	d.stale[0] = true
	if seen, ok := d.seenAlone(n, openingBoard, nil); ok {
		t.Errorf("a picture taken before the play is said to show %v", seen)
	}
}
