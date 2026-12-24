// SPDX-License-Identifier: MIT

package grebe

import (
	"encoding/binary"
	"fmt"
	"math"
	"unsafe"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// The tiled forward pass, after Grebe's nn_simd.c (from PureTD): weights packed
// in panels of 16 output units, and a kernel that takes one panel over four
// positions at once, visiting only the inputs that some of the four has nonzero.
// Unlike gammonnet's batch, whose lanes are positions, it reads the weights in
// place: no copy per batch, and one set of them for all cores.
//
// Each sum starts from the bias and takes its terms in ascending order, multiply
// and add apart, as gammonnet's kernels do. So the two give the same bits, and a
// machine without the tiled kernel runs gammonnet's (TestTilesAreGammonnets).
const (
	panelUnits = 16
	tileRows   = 4
	// leafBatch is how many leaves go through the network together.
	leafBatch = 32
	// tileWidth is the widest layer.
	tileWidth = 512
)

type tiledLayer struct {
	in, panels int
	weight     []float32 // panel by panel, input by input, 16 units
	bias       []float32 // padded to whole panels
	floor      float32   // 0 under a ReLU, −Inf on the output layer
}

type tiledNet []tiledLayer

// newTiledNet packs a BGNN file, which gammonnet.Load must have accepted: its
// header is int32s after the magic, the hidden sizes from the fifth on.
func newTiledNet(raw []byte) (tiledNet, error) {
	word := func(i int) int { return int(int32(binary.LittleEndian.Uint32(raw[4+4*i:]))) }
	hidden := word(0)
	var net tiledNet
	at, in := 4*(5+hidden), word(1)
	for l := range hidden + 1 {
		out := gammonnet.NumOutputs
		if l < hidden {
			out = word(4 + l)
		}
		if in > tileWidth || out > tileWidth {
			return nil, fmt.Errorf("grebe: network layer of %d by %d", in, out)
		}
		t := tiledLayer{in: in, panels: (out + panelUnits - 1) / panelUnits}
		t.weight = make([]float32, t.panels*in*panelUnits)
		t.bias = make([]float32, t.panels*panelUnits)
		read := func() float32 {
			v := math.Float32frombits(binary.LittleEndian.Uint32(raw[at:]))
			at += 4
			return v
		}
		for i := range out {
			for k := range in {
				t.weight[(i/panelUnits*in+k)*panelUnits+i%panelUnits] = read()
			}
		}
		for i := range out {
			t.bias[i] = read()
		}
		if l == hidden {
			t.floor = float32(math.Inf(-1))
		}
		net, in = append(net, t), out
	}
	return net, nil
}

// tileScratch is what one goroutine needs to run a tiledNet.
type tileScratch struct {
	act  [2][leafBatch * tileWidth]float32
	live [leafBatch / tileRows]struct {
		n  int
		at [tileWidth]int32
	}
}

// forward writes the probabilities of the first n rows of x. The rows that
// complete the last tile are computed too, on whatever they hold.
func (net tiledNet) forward(s *tileScratch, x *[leafBatch][gammonnet.NumFeatures]float32, n int, y *[leafBatch][gammonnet.NumOutputs]float32) {
	in, stride := unsafe.Slice(&x[0][0], leafBatch*gammonnet.NumFeatures), gammonnet.NumFeatures
	tiles := (n + tileRows - 1) / tileRows
	for l := range net {
		t := &net[l]
		for i := range tiles {
			live, from := &s.live[i], in[i*tileRows*stride:]
			live.n = nonzero(from, from[stride:], from[2*stride:], from[3*stride:], live.at[:t.in])
		}
		out := &s.act[l%2]
		// A panel fits the first-level cache and serves every tile in turn.
		for p := range t.panels {
			weight, bias := &t.weight[p*t.in*panelUnits], &t.bias[p*panelUnits]
			for i := range tiles {
				row, live := i*tileRows, &s.live[i]
				tileKernel(&in[row*stride], uintptr(stride), weight, &live.at[0], live.n, bias, &out[row*tileWidth+p*panelUnits], tileWidth, t.floor)
			}
		}
		in, stride = out[:], tileWidth
	}
	for r := range n {
		copy(y[r][:], in[r*stride:])
		gammonnet.Probabilities(&y[r])
	}
}

// nonzero lists into at, ascending, the inputs that some row has nonzero, and
// returns how many: never none, a zero input changing no sum. The list is
// written without a branch, which the pattern of a layer would defeat.
func nonzero(a, b, c, d []float32, at []int32) (n int) {
	a, b, c, d = a[:len(at)], b[:len(at)], c[:len(at)], d[:len(at)]
	for k := range at {
		bits := math.Float32bits(a[k]) | math.Float32bits(b[k]) | math.Float32bits(c[k]) | math.Float32bits(d[k])
		at[n&(tileWidth-1)] = int32(k)
		n += int((bits | -bits) >> 31)
	}
	if n == 0 {
		at[0], n = 0, 1
	}
	return n
}
