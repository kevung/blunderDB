package assist

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"
)

// doubtfulMatch is n events the networks read badly: every path is close to
// another, where a bound too tight would lose one.
func doubtfulMatch(n int) *decoder {
	rng := rand.New(rand.NewPCG(3, 9))
	events, rests := make([]Event, n), make([]*Reading, n)
	at, s := openingBoard, player1
	g := newPlayCache()
	noise := func(n, right int, heat float64) (out []float32) {
		for i := range n {
			lp := -heat * rng.Float64()
			if i == right {
				lp = -heat / 8
			}
			out = append(out, float32(lp))
		}
		return out
	}
	v := View{HomeRight: true, Player1Bottom: true}
	for i := range events {
		roll := rng.IntN(nRolls)
		events[i].Frames, events[i].Peaks = []int{0}, [2][]int{{0}, {0}}
		for die := range events[i].LogP {
			copy(events[i].LogP[die][:], noise(faces, rolls[roll][die]-1, 5))
		}
		r := &Reading{Seen: make([]float32, bands)}
		b := at.domain()
		for band := range bands {
			r.Seen[band] = 1
			point := 13 + band
			if band >= 12 {
				point = 24 - band
			}
			cell := 0
			if p := b.Points[point]; p.Checkers > 0 {
				cell = (1+v.colorOf(p.Color))*counts + p.Checkers
			}
			r.Points = append(r.Points, noise(colors*counts, cell, 8)...)
		}
		r.Bar = append(noise(barCounts, b.Points[blackBar].Checkers, 5), noise(barCounts, b.Points[whiteBar].Checkers, 5)...)
		rests[i] = r
		boards := g.plays(&at, s, roll).boards
		at, s = boards[rng.IntN(len(boards))], -s
	}
	d, err := newDecoder(context.Background(), &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)},
		events, rests, v, counted, g, true, sideBySide)
	if err != nil {
		panic(err)
	}
	return d
}

// The plays the decoder spares are those that would not have been kept: it decides
// as if it had tried them all.
func TestDecoder_SparesNothingThatCounts(t *testing.T) {
	paths := map[float64][]step{}
	scores := map[float64]float64{}
	for _, spare := range []float64{slack, math.Inf(1)} {
		d := doubtfulMatch(8)
		d.slack = spare
		beam := []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}
		for i := range d.dice {
			var err error
			if beam, err = d.advance(context.Background(), i, beam, false); err != nil {
				t.Fatal(err)
			}
			for _, h := range beam {
				scores[spare] += h.score
				paths[spare] = append(paths[spare], step{board: h.board, side: h.side})
			}
		}
	}
	if scores[slack] != scores[math.Inf(1)] {
		t.Fatalf("the beams add up to %v, %v when every play is tried", scores[slack], scores[math.Inf(1)])
	}
	for i, p := range paths[slack] {
		if p != paths[math.Inf(1)][i] {
			t.Fatalf("hypothesis %d: %v, %v when every play is tried", i, p, paths[math.Inf(1)][i])
		}
	}
}
