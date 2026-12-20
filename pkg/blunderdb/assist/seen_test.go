package assist

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// torn is a picture that shows b, hesitating with a wherever the two differ.
func torn(v View, a, b board) *Reading {
	r := &Reading{Points: make([]float32, pointsSize), Bar: make([]float32, barSize), Seen: make([]float32, bands)}
	cell := func(point int, b *board) int {
		n := int(b[point])
		switch {
		case n < 0:
			return v.bandOf(point)*colors*counts + (1+v.colorOf(domain.Black))*counts - n
		case n > 0:
			return v.bandOf(point)*colors*counts + (1+v.colorOf(domain.White))*counts + n
		}
		return v.bandOf(point) * colors * counts
	}
	for i := range r.Points {
		r.Points[i] = -12
	}
	for i := range r.Bar {
		r.Bar[i] = -12
	}
	r.Bar[0], r.Bar[barCounts] = -0.01, -0.01
	for point := 1; point <= bands; point++ {
		r.Seen[point-1] = 1
		if a[point] != b[point] {
			r.Points[cell(point, &a)] = -0.75
		}
		r.Points[cell(point, &b)] = -0.65
	}
	return r
}

// The pictures lean towards a blunder, the prior towards the book play: the decoder
// takes the latter and says what it saw.
func TestDecode_SaysWhatThePicturesAlonePrefer(t *testing.T) {
	const roll = 2 // 3-1
	best, blunder := openingBoard, openingBoard
	best[8], best[6], best[5] = -2, -4, -2 // 8/5 6/5
	// 13/10 6/5.
	blunder[13], blunder[10], blunder[6], blunder[5] = -4, -1, -4, -1
	v := View{HomeRight: true, Player1Bottom: true}
	events := make([]Event, 2)
	for i := range events {
		events[i].Frames, events[i].Peaks = []int{0}, [2][]int{{0}, {0}}
		for die, face := range rolls[roll] {
			for f := range events[i].LogP[die] {
				events[i].LogP[die][f] = -12
			}
			events[i].LogP[die][face-1] = -0.01
		}
	}
	cache := &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)}
	for _, prior := range []bool{true, false} {
		d := &Decoder{events, newDecoder(cache, events, []*Reading{torn(v, openingBoard, openingBoard), torn(v, best, blunder)}, v, counted, newPlayCache(), prior, sideBySide)}
		var got []Play
		if err := d.Decode(context.Background(), Anchor{Board: openingBoard.domain(), Side: domain.Black, NewGame: true}, func(p []Play) bool { got = append(got, p...); return true }); err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 || got[0].Dice != rolls[roll] {
			t.Fatalf("prior %v: %+v", prior, got)
		}
		p := got[0]
		if !prior {
			if packed(p.After) != blunder || p.Seen != nil {
				t.Errorf("without a prior: %+v", p)
			}
			continue
		}
		if packed(p.After) != best || p.Seen == nil || packed(p.Seen.Result.Board) != blunder {
			t.Errorf("with the prior: %v, seen %+v", p.Steps, p.Seen)
		}
	}
}
