package assist

import (
	"encoding/binary"
	"testing"
)

// A decoding meets more rolls than memory can hold: the cache keeps the last ones used.
func TestPlayCache_IsBounded(t *testing.T) {
	c := newPlayCache()
	key := func(n int) (k rollKey) {
		k.side = player1
		var raw [4]byte
		binary.LittleEndian.PutUint32(raw[:], uint32(n))
		for i, b := range raw {
			k.board[i] = int8(b)
		}
		return k
	}
	kept := &playsOf{}
	first := key(0)
	c.recent[first] = kept
	most := 0
	for n := 1; n < 5*cachedRolls; n++ {
		c.keep(key(n), &playsOf{})
		if n%(cachedRolls/2) == 0 {
			if got := c.plays(&first.board, first.side, 0); got != kept {
				t.Fatalf("after %d rolls, one used all along was dropped", n)
			}
		}
		most = max(most, len(c.recent)+len(c.old))
	}
	if most > 2*cachedRolls {
		t.Errorf("%d rolls held, at most %d are wanted", most, 2*cachedRolls)
	}
	if c.recent[key(1)] != nil || c.old[key(1)] != nil {
		t.Error("a roll never used again is still held")
	}
}
