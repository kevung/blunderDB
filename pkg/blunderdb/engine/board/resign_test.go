// SPDX-License-Identifier: MIT

package board

import "testing"

// The verdicts are those of gammonNet's reference policy on its own corpus: the
// races it holds lost for certain, and what they cost.
func TestCertainLoss(t *testing.T) {
	r := NewResignReader()
	for _, c := range []struct {
		want   int
		points map[int]int8
		off    [2]uint8
		turn   uint8
	}{
		{1, map[int]int8{0: 6, 1: 6, 22: -2, 23: -2}, [2]uint8{3, 11}, White},
		{1, map[int]int8{0: 1, 18: -1, 19: -3, 20: -2, 21: -3, 22: -2, 23: -3}, [2]uint8{14, 1}, Black},
		{1, map[int]int8{0: 2, 4: 3, 5: 3, 22: -1, 23: -1}, [2]uint8{7, 13}, White},
		{1, map[int]int8{12: 14, 23: -2}, [2]uint8{1, 13}, White},
		{2, map[int]int8{12: 15, 23: -2}, [2]uint8{0, 13}, White},
		{2, map[int]int8{12: 15, 23: -3}, [2]uint8{0, 12}, White},
		{3, map[int]int8{12: 9, 22: 6, 23: -1}, [2]uint8{0, 14}, White},
		// The player on roll may still finish first, and contact settles nothing.
		{0, map[int]int8{0: 2, 23: -2}, [2]uint8{13, 13}, White},
		{0, map[int]int8{0: -1, 12: 15}, [2]uint8{0, 14}, White},
	} {
		p := Position{Off: c.off, Turn: c.turn}
		for i, n := range c.points {
			p.Points[i] = n
		}
		if !p.Valid() {
			t.Errorf("%v: not a position", p)
		}
		if got := r.CertainLoss(&p); got != c.want {
			t.Errorf("%v: %d, want %d", p, got, c.want)
		}
	}
}
