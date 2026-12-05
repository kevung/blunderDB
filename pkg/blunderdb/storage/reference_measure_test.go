//go:build measure

package storage

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

// BenchmarkSuggestReferences measures a proposal over n errors spread over
// some groups — the cost ADR-0080 §8 bounds. Run with -benchtime=1x.
func BenchmarkSuggestReferences(b *testing.B) {
	for _, n := range []int{2000, 10000, 50000} {
		for _, groups := range []int{1, 20} {
			rng := rand.New(rand.NewSource(int64(n)))
			vs := randomGameVectors(rng, n)
			rows := make([]ReferenceRow, n)
			for i := range rows {
				rows[i] = refRow(int64(i+1), int64(i/60), fmt.Sprintf("t%d", rng.Intn(groups)), rng.Float64()*0.02, vs[i])
			}
			b.Run(fmt.Sprintf("n=%d/groups=%d", n, groups), func(b *testing.B) {
				for b.Loop() {
					start := time.Now()
					SuggestReferences(rows, nil, n*10, 50, ReferenceMaxSize)
					b.ReportMetric(float64(time.Since(start).Milliseconds()), "ms")
				}
			})
		}
	}
}
