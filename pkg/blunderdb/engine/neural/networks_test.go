// SPDX-License-Identifier: MIT

package neural

import (
	"compress/gzip"
	"encoding/binary"
	"io"
	"math"
	"math/rand"
	"os"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

const openingXGID = "XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10"

// shipped is the network the binary carries, read where its engine embeds it.
func shipped(tb testing.TB) *Network {
	tb.Helper()
	raw, err := os.ReadFile("../grebe/puretd-prob5-512-512-256-256.bin")
	if err != nil {
		tb.Fatal(err)
	}
	return load(tb, raw)
}

func load(tb testing.TB, raw []byte) *Network {
	tb.Helper()
	net, err := Load(raw)
	if err != nil {
		tb.Fatal(err)
	}
	return net
}

type namedNetwork struct {
	name string
	*Network
}

// networks are the shipped one and two of other shapes, whose weights are drawn: a
// kernel is one arithmetic whatever the widths it tiles.
func networks(tb testing.TB) []namedNetwork {
	drawn := func(hidden ...int32) *Network {
		rng := rand.New(rand.NewSource(20261225))
		return load(tb, encodeBGNN(int32(len(hidden)), NumFeatures, activationReLU, outputModeProb5, hidden,
			func(int) float32 { return float32(rng.NormFloat64() / 16) }))
	}
	return []namedNetwork{
		{"shipped", shipped(tb)},
		{"32", drawn(32)},
		{"768-768-256-256-256", drawn(768, 768, 256, 256, 256)},
	}
}

type vectors struct {
	count    int
	features []float32
}

// loadVectors reads the 2 000 positions gammonNet's C build encoded for its own
// parity reference.
func loadVectors(t *testing.T) vectors {
	t.Helper()
	f, err := os.Open("testdata/features.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	v := vectors{count: len(raw) / 4 / NumFeatures, features: make([]float32, len(raw)/4)}
	if v.count != 2000 {
		t.Fatalf("%d vectors, want 2000", v.count)
	}
	for i := range v.features {
		v.features[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
	}
	return v
}

func TestShippedWeightsAreFinite(t *testing.T) {
	for _, lay := range shipped(t).layers {
		for _, w := range lay.weight {
			if math.IsNaN(float64(w)) || math.IsInf(float64(w), 0) {
				t.Fatalf("weight %v is not a finite value", w)
			}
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
