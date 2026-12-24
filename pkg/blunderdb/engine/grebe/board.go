// SPDX-License-Identifier: MIT

package grebe

// The two sides of the search. The player to decide at the root is always
// `root`; it moves from pip 24 to pip 1, its opponent the other way.
const (
	root = 0
	foe  = 1
)

const (
	numCheckers = 15
	rootBar     = 25
	foeBar      = 0
)

// board holds signed checker counts by pip in the root player's numbering:
// positive for root, negative for foe. Pip 25 is root's bar, pip 0 foe's.
// hash is linear in the counts, so a move updates it in constant time.
type board struct {
	pips [26]int8
	left [2]int8 // checkers not borne off, by side
	_    [4]int8
	hash uint64
}

// hashFactors are the per-pip multipliers of board.hash: the splitmix64
// stream, whose only required property is to be well spread.
var hashFactors = func() (f [26]uint64) {
	x := uint64(0)
	for i := range f {
		x += 0x9E3779B97F4A7C15
		z := x
		z = (z ^ z>>30) * 0xBF58476D1CE4E5B9
		z = (z ^ z>>27) * 0x94D049BB133111EB
		f[i] = z ^ z>>31
	}
	return f
}()

// add puts n signed checkers on a pip.
func (b *board) add(pip int, n int8) {
	b.pips[pip] += n
	b.hash += hashFactors[pip] * uint64(int64(n))
	if n > 0 {
		b.left[root] += n
	} else {
		b.left[foe] -= n
	}
}

// winner is the side that has borne everything off, or -1.
func (b *board) winner() int {
	switch {
	case b.left[foe] == 0:
		return foe
	case b.left[root] == 0:
		return root
	}
	return -1
}

// points is the stake of a finished game won by w: 1, 2 for a gammon, 3 when
// the loser also has a checker on the bar or in the winner's home board.
func (b *board) points(w int) int {
	if b.left[1-w] < numCheckers {
		return 1
	}
	if w == root {
		if b.pips[foeBar] != 0 {
			return 3
		}
		for p := 1; p <= 6; p++ {
			if b.pips[p] < 0 {
				return 3
			}
		}
		return 2
	}
	if b.pips[rootBar] != 0 {
		return 3
	}
	for p := 19; p <= 24; p++ {
		if b.pips[p] > 0 {
			return 3
		}
	}
	return 2
}

// bothHome reports whether every checker still in play is in its owner's home
// board, the class the one-sided table answers.
func (b *board) bothHome() bool {
	for p := rootBar; p > 6; p-- {
		if b.pips[p] > 0 {
			return false
		}
	}
	for p := 0; p < 19; p++ {
		if b.pips[p] < 0 {
			return false
		}
	}
	return true
}

// contact reports whether a hit is still possible: a checker on the bar
// counts as behind everything.
func (b *board) contact() bool {
	rear, front := -1, 26
	for p, n := range b.pips {
		if n > 0 {
			rear = p
		}
		if n < 0 && p < front {
			front = p
		}
	}
	return rear > front
}

// home reports whether all of side's checkers are home, none on the bar.
func (b *board) home(side int) bool {
	if side == root {
		for p := 7; p <= rootBar; p++ {
			if b.pips[p] > 0 {
				return false
			}
		}
		return true
	}
	for p := foeBar; p <= 18; p++ {
		if b.pips[p] < 0 {
			return false
		}
	}
	return true
}
