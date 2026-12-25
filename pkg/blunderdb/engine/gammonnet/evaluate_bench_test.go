// SPDX-License-Identifier: MIT

package gammonnet

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/neural"
)

// A raw evaluation's cost is the first number the search tranche needs. Run it
// on an idle machine: under load the figure measures the machine, not the code.
func BenchmarkEvaluate(b *testing.B) {
	net, err := embeddedNetwork()
	if err != nil {
		b.Fatal(err)
	}
	ev := neural.NewEvaluator(net)
	p := bearoffBoard(24, 1)
	gn, err := board.FromDomain(&p)
	if err != nil {
		b.Fatal(err)
	}
	var features [neural.NumFeatures]float32
	if !neural.Encode(&gn, &features) {
		b.Fatal("encoding refused")
	}
	var probs [board.NumOutputs]float32

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ev.Evaluate(features[:], &probs); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkEvaluateBatch is the per-position cost on DISTINCT positions, as
// the search meets them; BenchmarkEvaluate's single position stays in L1 and
// flatters any kernel. Reported per position, so scalar and batched runs
// divide.
func BenchmarkEvaluateBatch(b *testing.B) {
	net, err := embeddedNetwork()
	if err != nil {
		b.Fatal(err)
	}
	ev := neural.NewEvaluator(net)

	// EvalBatchWidth positions that differ, so no two share an encoding.
	batch := make([][neural.NumFeatures]float32, neural.EvalBatchWidth)
	for i := range batch {
		p := bearoffBoard(24-i, 1+i)
		gn, err := board.FromDomain(&p)
		if err != nil {
			b.Fatal(err)
		}
		if !neural.Encode(&gn, &batch[i]) {
			b.Fatal("encoding refused")
		}
	}
	var probs [board.NumOutputs]float32

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range batch {
			if err := ev.Evaluate(batch[j][:], &probs); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.StopTimer()
	// b.N iterations of EvalBatchWidth positions: report the unit the kernel
	// is specified in.
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*neural.EvalBatchWidth), "ns/position")
}

// BenchmarkDecision2Ply is one canonical 2-ply k=12 decision, serially, on
// one core.
func BenchmarkDecision2Ply(b *testing.B) {
	if testing.Short() {
		b.Skip("a 2-ply decision costs seconds")
	}
	dp, err := domain.DecodeXGID(openingXGID)
	if err != nil {
		b.Fatal(err)
	}
	dp.PlayerOnRoll = domain.White
	p, err := board.FromDomain(&dp)
	if err != nil {
		b.Fatal(err)
	}
	s, err := NewSearcher(DefaultConfig(2))
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pos := p
		if _, ok, err := s.BestPlay(&pos, 3, 1); err != nil || !ok {
			b.Fatalf("search refused: %v", err)
		}
	}
	b.StopTimer()
	filled, slotted := s.BatchFill()
	if slotted > 0 {
		b.ReportMetric(100*float64(filled)/float64(slotted), "%fill")
	}
}

// BenchmarkDecision2PlyMatch is the same decision as the application runs it
// (ConfigForPosition, match and cube-valued leaves): only at a score does the
// cube model build a stake chain.
func BenchmarkDecision2PlyMatch(b *testing.B) {
	if testing.Short() {
		b.Skip("a 2-ply decision costs seconds")
	}
	dp, err := domain.DecodeXGID(openingXGID)
	if err != nil {
		b.Fatal(err)
	}
	dp.PlayerOnRoll = domain.White
	p, err := board.FromDomain(&dp)
	if err != nil {
		b.Fatal(err)
	}
	cfg := DefaultConfig(2)
	cfg.UseMatch = true
	cfg.Match = board.MatchState{AwayOnRoll: 5, AwayOpponent: 5, Cube: 1}
	cfg.UseCube = true
	cfg.CubeOwner = board.CubeCentred
	cfg.CubeX = DefaultEfficiency(board.CubeCentred)
	s, err := NewSearcher(cfg)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pos := p
		if _, ok, err := s.BestPlay(&pos, 3, 1); err != nil || !ok {
			b.Fatalf("search refused: %v", err)
		}
	}
}

// bearoffBoard puts every checker of each colour on one point.
func bearoffBoard(whitePoint, blackPoint int) domain.Position {
	var p domain.Position
	p.Board.Points[whitePoint] = domain.Point{Checkers: 15, Color: domain.White}
	p.Board.Points[blackPoint] = domain.Point{Checkers: 15, Color: domain.Black}
	p.PlayerOnRoll = domain.White
	p.Dice = [2]int{1, 1}
	p.Score = [2]int{-1, -1}
	return p
}
