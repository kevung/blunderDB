// SPDX-License-Identifier: MIT

package neural

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

// BenchmarkEvaluateBatchKernel is the cost of one position when
// EvalBatchWidth of them go through the kernel together; it divides by
// BenchmarkEvaluateBatch (the scalar path, same distinct positions).
//
// Run the pure-Go twin with BLUNDERDB_GAMMONNET_KERNEL=go to separate what the
// batched LAYOUT buys from what the vector instructions buy.
func BenchmarkEvaluateBatchKernel(b *testing.B) {
	benchmarkBatchKernel(b, EvalBatchWidth)
}

// BenchmarkEvaluateBatchKernelPartial measures a batch that is 1/8 useful:
// one real position, the other seven lanes duplicating it.
func BenchmarkEvaluateBatchKernelPartial(b *testing.B) {
	benchmarkBatchKernel(b, 1)
}

func benchmarkBatchKernel(b *testing.B, n int) {
	ev := NewEvaluator(loadShipped(b, shippedWeights[0]))

	// EvalBatchWidth positions that differ, so no two share an encoding, and
	// the sparse first layer sees a realistic union of non-zero features.
	var feats [EvalBatchWidth][NumFeatures]float32
	for i := range feats {
		p := bearoffBoard(24-i, 1+i)
		gn, err := board.FromDomain(&p)
		if err != nil {
			b.Fatal(err)
		}
		if !Encode(&gn, &feats[i]) {
			b.Fatal("encoding refused")
		}
	}
	var probs [EvalBatchWidth][NumOutputs]float32
	if err := ev.EvaluateBatch(&feats, n, &probs); err != nil {
		b.Fatal(err) // also warms the lazily allocated scratch
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ev.EvaluateBatch(&feats, n, &probs); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*n), "ns/position")
}

// BenchmarkEvaluateBatchKernelSiblings is the same measurement over the batch
// the SEARCH actually assembles: eight plays of one roll from one position.
//
// Siblings union to ~32 non-zero features of 196, unrelated boards to 64, so
// the first-layer shortcut is worth about twice as much here.
func BenchmarkEvaluateBatchKernelSiblings(b *testing.B) {
	ev := NewEvaluator(loadShipped(b, shippedWeights[0]))
	feats := siblingBatch(b)

	var probs [EvalBatchWidth][NumOutputs]float32
	if err := ev.EvaluateBatch(&feats, EvalBatchWidth, &probs); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ev.EvaluateBatch(&feats, EvalBatchWidth, &probs); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*EvalBatchWidth), "ns/position")
}

// siblingBatch returns the first EvalBatchWidth plays of the 3-1 opening —
// eight positions that differ by a few checkers, which is what one node of the
// search hands the kernel.
func siblingBatch(tb testing.TB) [EvalBatchWidth][NumFeatures]float32 {
	tb.Helper()
	dp, err := domain.DecodeXGID(openingXGID)
	if err != nil {
		tb.Fatal(err)
	}
	root, err := board.FromDomain(&dp)
	if err != nil {
		tb.Fatal(err)
	}
	var gen board.Generator
	plays := make([]board.Play, 4096)
	n := gen.LegalPlays(&root, 3, 1, plays)
	if n < EvalBatchWidth {
		tb.Fatalf("the 3-1 opening yielded %d plays, need %d", n, EvalBatchWidth)
	}
	var out [EvalBatchWidth][NumFeatures]float32
	for l := 0; l < EvalBatchWidth; l++ {
		if !Encode(&plays[l].Result, &out[l]) {
			tb.Fatal("encoding refused a legal play")
		}
	}
	return out
}
