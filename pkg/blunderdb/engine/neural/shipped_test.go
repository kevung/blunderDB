// SPDX-License-Identifier: MIT

package neural

import (
	"encoding/binary"
	"math"
	"os"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

const openingXGID = "XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10"

// shippedWeights are the networks the binary carries, read where their engines
// embed them: the two evaluation networks, then the 32-unit pruning one.
var shippedWeights = []string{
	"../gammonnet/strehl-prob5-768-768-256-256-256_v1.9.0_2026-11-07.bin16",
	"../grebe/puretd-prob5-512-512-256-256.bin",
	"../gammonnet/strehl-prune-32_v1.9.0_2026-11-07.bin16",
}

func loadShipped(tb testing.TB, file string) *Network {
	tb.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		tb.Fatal(err)
	}
	net, err := Load(raw)
	if err != nil {
		tb.Fatalf("%s: %v", file, err)
	}
	return net
}

// referenceMagic is 'GNRF' little-endian.
const referenceMagic = 0x46524E47

type reference struct {
	count       int
	numFeatures int
	numOutputs  int
	features    []float32
	outputs     []float32
}

func loadReference(t *testing.T) reference {
	t.Helper()
	raw, err := os.ReadFile("testdata/reference16.bin")
	if err != nil {
		t.Fatalf("reference vectors: %v", err)
	}
	if len(raw) < 16 || binary.LittleEndian.Uint32(raw) != referenceMagic {
		t.Fatalf("reference16.bin: unexpected magic")
	}
	r := reference{
		count:       int(int32(binary.LittleEndian.Uint32(raw[4:]))),
		numFeatures: int(int32(binary.LittleEndian.Uint32(raw[8:]))),
		numOutputs:  int(int32(binary.LittleEndian.Uint32(raw[12:]))),
	}
	readFloats := func(off, n int) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[off+4*i:]))
		}
		return out
	}
	featBytes := r.count * r.numFeatures * 4
	r.features = readFloats(16, r.count*r.numFeatures)
	r.outputs = readFloats(16+featBytes, r.count*r.numOutputs)
	return r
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
