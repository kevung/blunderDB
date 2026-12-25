package assist

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// BenchmarkPriorOf is the prior on the plays of one roll, over the rolls of a few
// random games.
func BenchmarkPriorOf(b *testing.B) {
	type asked struct {
		from   board
		side   side
		roll   int
		boards []board
	}
	var all []asked
	cache := newPlayCache()
	randomGames(3, func(from board, s side, roll int, _ []domain.LegalPlay) {
		all = append(all, asked{from, s, roll, cache.plays(&from, s, roll).boards})
	})
	b.ResetTimer()
	for i := range b.N {
		a := &all[i%len(all)]
		priorOf(grebeValues, &a.from, a.side, a.roll, a.boards)
	}
}

// BenchmarkDecodeStep is one roll of the synthetic match decoded on one core.
func BenchmarkDecodeStep(b *testing.B) {
	var s synthetic
	readJSON(b, "testdata/synthetic.json", &s)
	trace, err := ParseTrace(s.Trace)
	if err != nil {
		b.Fatal(err)
	}
	rolls := 0
	for b.Loop() {
		d, err := NewDecoder(context.Background(), trace, Options{})
		if err != nil {
			b.Fatal(err)
		}
		beam := []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}
		for i := range d.events {
			if beam, err = d.d.advance(context.Background(), i, beam, false); err != nil {
				b.Fatal(err)
			}
		}
		rolls += len(d.events)
	}
	b.ReportMetric(float64(b.Elapsed().Milliseconds())/float64(rolls), "ms/roll")
}
