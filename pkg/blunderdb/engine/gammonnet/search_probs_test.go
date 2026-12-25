// SPDX-License-Identifier: MIT

package gammonnet

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

func TestInvertProbsIsAnInvolution(t *testing.T) {
	in := [board.NumOutputs]float32{0.6, 0.2, 0.05, 0.1, 0.02}
	once := invertProbs(&in)
	twice := invertProbs(&once)
	for i := range in {
		if math.Abs(float64(twice[i]-in[i])) > 1e-7 {
			t.Errorf("index %d: invertProbs(invertProbs(p)) = %v, want %v", i, twice[i], in[i])
		}
	}
}

// The linearity identity gn_search_probs is built to satisfy: the money
// equity of the distribution Probs returns must equal what BestPlay's own
// scalar recursion assigns to the same position at the same depth. If the
// two walks ever pick a different play out from under each other, or the
// perspective inversion is wrong, this is where it shows up — cheaply,
// without a C reference.
func TestProbsMoneyEquityMatchesPositionEquity(t *testing.T) {
	rng := rand.New(rand.NewSource(20260829))
	for ply := 0; ply <= 2; ply++ {
		cfg := DefaultConfig(ply)
		s, err := NewSearcher(cfg)
		if err != nil {
			t.Fatal(err)
		}
		trials := 8
		if ply == 2 {
			trials = 3 // 2-ply is expensive; a handful is enough to catch a wrong sign or a wrong depth.
		}
		for i := 0; i < trials; i++ {
			onRoll := domain.White
			if i%2 == 1 {
				onRoll = domain.Black
			}
			b := randomBoard(rng, onRoll)
			pos, err := board.FromDomain(&b)
			if err != nil || pos.IsOver() {
				continue
			}

			wantEquity, ok := s.positionEquity(&pos, cfg.Ply, 0, nil, board.CubeCentred)
			if !ok {
				t.Fatalf("ply=%d: positionEquity refused", ply)
			}

			probs, ok := s.Probs(&pos)
			if !ok {
				t.Fatalf("ply=%d: Probs refused", ply)
			}
			gotEquity := float64(board.MoneyEquity(&probs))

			if math.Abs(gotEquity-wantEquity) > 1e-4 {
				t.Errorf("ply=%d trial=%d: moneyEquity(Probs(pos))=%v, positionEquity(pos)=%v (Δ=%v)",
					ply, i, gotEquity, wantEquity, math.Abs(gotEquity-wantEquity))
			}
		}
	}
}

// randomTerminalPosition builds a finished game at a random stake: plain,
// gammon, or backgammon via the bar. Turn names the loser, matching the
// convention terminalEquity and terminalProbs both document.
func randomTerminalPosition(rng *rand.Rand) board.Position {
	winner := board.White
	if rng.Intn(2) == 1 {
		winner = board.Black
	}
	loser := board.Black
	if winner == board.Black {
		loser = board.White
	}

	var p board.Position
	p.Turn = uint8(loser)
	p.Off[winner] = board.NumCheckers
	switch rng.Intn(3) {
	case 0:
		p.Off[loser] = 1 // plain: the loser has borne off at least once
	case 1:
		// gammon: loser has borne off nothing, nothing on the bar, and (all
		// Points left zero) nothing sitting in the winner's home board.
	case 2:
		p.Bar[loser] = 1 // backgammon via the bar
	}
	return p
}

// A terminal position's distribution must be a one-hot vector agreeing with
// terminalEquity's own valuation of the same position.
func TestTerminalProbsMatchesTerminalEquity(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20; i++ {
		p := randomTerminalPosition(rng)
		probs := terminalProbs(&p)
		got := float64(board.MoneyEquity(&probs))
		want := terminalEquity(&p)
		if math.Abs(got-want) > 1e-6 {
			t.Errorf("trial %d: moneyEquity(terminalProbs)=%v, terminalEquity=%v", i, got, want)
		}
	}
}

// BenchmarkProbsSerial2Ply and BenchmarkProbsParallel2Ply time one canonical
// 2-ply Probs call (the panel's cube decision) serially and with a worker per
// core.
func BenchmarkProbsSerial2Ply(b *testing.B) {
	if testing.Short() {
		b.Skip("a 2-ply decision costs seconds")
	}
	p, err := probsBenchPosition()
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
		if _, ok := s.Probs(&pos); !ok {
			b.Fatal("Probs refused")
		}
	}
}

func BenchmarkProbsParallel2Ply(b *testing.B) {
	if testing.Short() {
		b.Skip("a 2-ply decision costs seconds")
	}
	p, err := probsBenchPosition()
	if err != nil {
		b.Fatal(err)
	}
	s, err := NewSearcher(DefaultConfig(2))
	if err != nil {
		b.Fatal(err)
	}
	s = s.WithWorkers(runtime.NumCPU())

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pos := p
		if _, ok := s.Probs(&pos); !ok {
			b.Fatal("Probs refused")
		}
	}
}

func probsBenchPosition() (board.Position, error) {
	dp, err := domain.DecodeXGID(openingXGID)
	if err != nil {
		return board.Position{}, err
	}
	dp.PlayerOnRoll = domain.White
	return board.FromDomain(&dp)
}

// TestShallowQueryOnDeepParallelSearcherIsBitIdentical holds the two root
// fan-outs to splitDepth. probsAt asked at 1 ply on a searcher built for 2 —
// the roll map's market check — and a 1-ply Plays, whose root deepens its
// candidates at 1 ply, must search serially on any worker count: no helper
// time lent, and the five floats and the ranked plays match the serial
// searcher's to the bit.
func TestShallowQueryOnDeepParallelSearcherIsBitIdentical(t *testing.T) {
	p := openingPosition(t)

	serial2, err := NewSearcher(DefaultConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	wantProbs, ok := serial2.probsAt(&p, 1, 0, serial2.matchState(), serial2.cfg.CubeOwner)
	if !ok {
		t.Fatal("serial probsAt refused")
	}
	serial1, err := NewSearcher(DefaultConfig(1))
	if err != nil {
		t.Fatal(err)
	}
	want := make([]Candidate, board.MaxPlays)
	pw := p
	nWant, err := serial1.Plays(&pw, 3, 1, want)
	if err != nil {
		t.Fatal(err)
	}

	for _, nw := range []int{2, runtime.NumCPU(), 64} {
		t.Run(fmt.Sprintf("workers=%d", nw), func(t *testing.T) {
			par2, err := NewSearcher(DefaultConfig(2))
			if err != nil {
				t.Fatal(err)
			}
			par2 = par2.WithWorkers(nw)
			pp := p
			got, ok := par2.probsAt(&pp, 1, 0, par2.matchState(), par2.cfg.CubeOwner)
			if !ok {
				t.Fatal("parallel probsAt refused")
			}
			for i := range wantProbs {
				if math.Float32bits(got[i]) != math.Float32bits(wantProbs[i]) {
					t.Fatalf("output %d: serial %.17g, parallel %.17g", i, wantProbs[i], got[i])
				}
			}
			if l := par2.lent; l != 0 {
				t.Fatalf("a 1-ply probsAt lent %v of helper time; it should search serially", l)
			}

			par1, err := NewSearcher(DefaultConfig(1))
			if err != nil {
				t.Fatal(err)
			}
			par1 = par1.WithWorkers(nw)
			out := make([]Candidate, board.MaxPlays)
			pg := p
			n, err := par1.Plays(&pg, 3, 1, out)
			if err != nil {
				t.Fatal(err)
			}
			if n != nWant {
				t.Fatalf("%d candidates serial, %d parallel", nWant, n)
			}
			for i := 0; i < n; i++ {
				if out[i].Play.Result != want[i].Play.Result ||
					math.Float64bits(out[i].Equity) != math.Float64bits(want[i].Equity) {
					t.Fatalf("candidate %d differs from the serial search", i)
				}
			}
			if l := par1.lent; l != 0 {
				t.Fatalf("a 1-ply Plays lent %v of helper time; its root should deepen serially", l)
			}
		})
	}
}
