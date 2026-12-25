package assist

import (
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"os"
	"sync"
	"testing"
)

// asPython gives c the prior the campaign's Python decoder ran with, gammonNet's:
// what Python found is found again under it alone. This build has no gammonNet: its
// values are those recorded for the synthetic matches, and no other match has any.
func (c *playCache) asPython() *playCache {
	c.values = gammonNetValues
	return c
}

// noPythonPrior is why a match of the campaign is not decoded as Python did with
// the prior on.
const noPythonPrior = "the prior on was gammonNet's, recorded for the synthetic matches only"

// fittedOnPrior makes the embedded map one of the prior in use, for a test of what
// it says rather than of whether it applies.
func fittedOnPrior(t *testing.T) {
	was := fitted
	t.Cleanup(func() { fitted = was })
	fitted.Prior = priorVersion
}

// gammonNetValues is a valuer; the boards come in the order they were recorded in,
// the generator's.
func gammonNetValues(from *board, s side, roll int, boards []board) []float32 {
	values, ok := recordedValues()[recordKey(from, s, roll)]
	if !ok || (len(values) != 0 && len(values) != len(boards)) {
		panic(fmt.Sprintf("no gammonNet value recorded for %v, side %d, roll %v: %d boards, %d recorded", *from, s, rolls[roll], len(boards), len(values)))
	}
	return values
}

func recordKey(from *board, s side, roll int) uint32 {
	h := fnv.New32a()
	for _, n := range from {
		h.Write([]byte{byte(n)})
	}
	h.Write([]byte{byte(s), byte(roll)})
	return h.Sum32()
}

// recordedValues reads testdata/gammonnet-prior.gz, little-endian: how many rolls;
// each one's key, less the one before; how many boards each leaves; then the first
// byte of every float32, the second, the third and the fourth.
var recordedValues = sync.OnceValue(func() map[uint32][]float32 {
	f, err := os.Open("testdata/gammonnet-prior.gz")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		panic(err)
	}
	raw, err := io.ReadAll(z)
	if err != nil {
		panic(err)
	}
	n := int(binary.LittleEndian.Uint32(raw))
	keys, counts := raw[4:4+4*n], raw[4+4*n:4+6*n]
	planes := raw[4+6*n:]
	total := len(planes) / 4
	out := make(map[uint32][]float32, n)
	key, at := uint32(0), 0
	for i := range n {
		key += binary.LittleEndian.Uint32(keys[4*i:])
		values := make([]float32, binary.LittleEndian.Uint16(counts[2*i:]))
		for j := range values {
			values[j] = math.Float32frombits(uint32(planes[at]) | uint32(planes[total+at])<<8 | uint32(planes[2*total+at])<<16 | uint32(planes[3*total+at])<<24)
			at++
		}
		out[key] = values
	}
	return out
})
