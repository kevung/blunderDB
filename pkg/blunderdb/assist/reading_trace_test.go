package assist

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
)

// endsAfter is a context that ends once it was looked at that many times.
type endsAfter struct {
	context.Context
	looks int
}

func (c *endsAfter) Err() error {
	if c.looks == 0 {
		return context.Canceled
	}
	c.looks--
	return nil
}

// A correction makes a decoding stale while its trace may still be being read: it stops
// there too, wherever it is.
func TestNewDecoder_StopsWithItsContext(t *testing.T) {
	s := readSynthetic(t)
	trace := s.trace(t)
	events, err := trace.Events()
	if err != nil {
		t.Fatal(err)
	}
	looks := 0
	for {
		d, err := NewDecoder(&endsAfter{context.Background(), looks}, trace, Options{})
		if err == nil {
			break
		}
		if !errors.Is(err, context.Canceled) || d != nil {
			t.Fatalf("ended after %d looks: %v, %v", looks, d, err)
		}
		looks++
	}
	if looks < len(events) {
		t.Errorf("the context is looked at %d times for %d events", looks, len(events))
	}
	ended := &endsAfter{context.Background(), 0}
	if _, err := trace.Dice.shares(ended, events); !errors.Is(err, context.Canceled) {
		t.Errorf("the pictures were read without the context: %v", err)
	}
	// One look every 256 pictures, about a minute of video.
	long := picturesBut(stepMS * 2560)
	half := &endsAfter{context.Background(), 5}
	if _, err := long.shares(half, events[:1]); !errors.Is(err, context.Canceled) {
		t.Errorf("the pictures were read to the end: %v", err)
	}
}

// sharesOneByOne is the same count made the plain way: all the pictures again for each die.
func (c *DiceCache) sharesOneByOne(events []Event) [][2]float64 {
	out := make([][2]float64, len(events))
	for i, e := range events {
		for die := range e.Peaks {
			x, y := c.placeOf(e.Frames, e.Peaks[die])
			shown := 0
			for frame := range c.MS {
				for k := range peaks {
					if px, py, height := c.Peak(frame, k); height >= trackHeat && max(abs(px-x), abs(py-y)) <= decoyNear {
						shown++
						break
					}
				}
			}
			out[i][die] = float64(shown) / float64(len(c.MS))
		}
	}
	return out
}

func TestShares_AsIfReadAgainForEachDie(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 5))
	c := picturesBut(stepMS * 400)
	for i := range c.MS {
		for k := range peaks {
			at := c.found[(i*peaks+k)*3:]
			// A small picture, on a grid where many are exactly decoyNear apart, at the
			// edges of the cells and beyond the picture's.
			at[0], at[1] = float32(rng.IntN(120)-20)/2, float32(rng.IntN(120)-20)/2
			at[2] = trackHeat * float32(rng.IntN(4)) / 2
		}
	}
	events := make([]Event, 200)
	for i := range events {
		for n := 1 + rng.IntN(4); n > 0; n-- {
			events[i].Frames = append(events[i].Frames, rng.IntN(len(c.MS)))
			for die := range events[i].Peaks {
				events[i].Peaks[die] = append(events[i].Peaks[die], rng.IntN(peaks))
			}
		}
	}
	got, err := c.shares(context.Background(), events)
	if err != nil {
		t.Fatal(err)
	}
	distinct := map[float64]bool{}
	for i, want := range c.sharesOneByOne(events) {
		if got[i] != want {
			t.Errorf("event %d: %v, want %v", i, got[i], want)
		}
		distinct[want[0]] = true
	}
	if len(distinct) < 20 {
		t.Errorf("only %d shares: the test tells nothing", len(distinct))
	}
}

// crowded is the trace of a video made of rolls only: n of them, 1 s each.
func crowded(tb testing.TB, n int) *Trace {
	tb.Helper()
	const rows, every = 5, 8
	c := DiceCache{Radius: 8, durationMS: int64(n*every+every) * stepMS}
	for i := range n {
		for k := range rows {
			c.MS = append(c.MS, int64(i*every+k)*stepMS)
			found, logp := make([]float32, 3*peaks), make([]float32, classes*peaks)
			for j := range logp {
				logp[j] = -9
			}
			for die := range 2 {
				copy(found[3*die:], []float32{float32(20 + i*37%700 + 30*die), float32(20 + i*61%400), 0.9})
				logp[classes*die+(i+die)%faces] = -0.001
			}
			c.found, c.logp = append(c.found, found...), append(c.logp, logp...)
		}
	}
	t := &Trace{DurationMS: c.durationMS, Dice: c, View: View{HomeRight: true}}
	events, err := t.Events()
	if err != nil || len(events) != n {
		tb.Fatalf("%d events, want %d (%v)", len(events), n, err)
	}
	for i := range 3 {
		r := Rest{RollMS: events[i].T0, Reading: *torn(fromBelow, openingBoard, openingBoard)}
		if i > 0 {
			r.PreviousEndMS = &events[i-1].T1
		}
		t.Rests = append(t.Rests, r)
	}
	return t
}

// The worst trace a request of 30 MB can hold: what is read before the first event is
// decoded must not grow with the pictures times the events.
func BenchmarkNewDecoder_ManyEvents(b *testing.B) {
	t := crowded(b, 14000)
	b.ResetTimer()
	for range b.N {
		if _, err := NewDecoder(context.Background(), t, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}
