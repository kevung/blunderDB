// SPDX-License-Identifier: MIT

package grebe

import (
	"cmp"
	"math"
	"math/bits"
	"slices"
	"sync"
	"sync/atomic"
)

// The two-sided bear-off: exact cubeful values for every position with at most
// six checkers a side, all home. A side that has borne nine off cannot be
// gammoned, so every game is a single win and Jacoby changes nothing. Ported
// from Grebe's bearoff_ts.hpp, whose recursion this follows:
//
//	no double[s](a, b) = mean over the rolls of the best play a' of
//	                     won if a' is empty, else lost(V[flip s](b, a'))
//	V[s] = max(no double[s], min(double and take, cash)), s able to double
//
// Money values are per unit of cube, match values are match-winning chances.
// Finished values are kept on 16 bits, as in the reference, so the numbers are
// the reference's.
//
// The tables fill on demand, which leaves the numbers alone: a position needs
// only the placements its two sides can still reach, a small corner of the whole
// for most bear-offs that enter the class. And one match table answers both
// sides of its score, each half needing the other anyway.

const (
	tsCheckers = 6
	tsRolls    = 21
	// tsPlacements counts the placements, the empty one included, as index 0.
	tsPlacements = 924
	// tsMemory is what the match tables may hold together, in bytes, before the
	// least recently used are dropped; the last one used stays whatever its size.
	tsMemory = 64 << 20
)

type placement [homePoints]int8

func (c placement) pips() (n int) {
	for i, k := range c {
		n += (i + 1) * int(k)
	}
	return n
}

func (c placement) key() (k int) {
	for i := homePoints - 1; i >= 0; i-- {
		k = k*(tsCheckers+1) + int(c[i])
	}
	return k
}

// layout is the placements sorted by pips, and the plays between them.
type layout struct {
	index  []int16 // by key, −1 when out of the class
	start  []int32 // plays of placement i with roll k: moves[start[i*21+k]:start[i*21+k+1]]
	moves  []int16 // placements reached, ascending; 0 is the empty one
	weight [tsRolls]float64
	// reach[i] lists the non-empty placements that i leads to, itself last.
	reach [][]int16
}

func newLayout() *layout {
	var all []placement
	var fill func(c placement, point, left int)
	fill = func(c placement, point, left int) {
		if point < 0 {
			all = append(all, c)
			return
		}
		for n := 0; n <= left; n++ {
			c[point] = int8(n)
			fill(c, point-1, left-n)
		}
	}
	fill(placement{}, homePoints-1, tsCheckers)
	slices.SortFunc(all, func(x, y placement) int {
		return cmp.Or(cmp.Compare(x.pips(), y.pips()), cmp.Compare(x.key(), y.key()))
	})

	l := &layout{index: make([]int16, 117649)} // 7^6 keys
	for i := range l.index {
		l.index[i] = -1
	}
	for i, c := range all {
		l.index[c.key()] = int16(i)
	}
	for i, c := range all {
		k := 0
		var led [tsPlacements]bool
		for d1 := 1; d1 <= 6; d1++ {
			for d2 := d1; d2 <= 6; d2++ {
				l.start = append(l.start, int32(len(l.moves)))
				if i > 0 {
					for _, to := range l.plays(c, d1, d2) {
						l.moves = append(l.moves, to)
						if to == 0 || led[to] {
							continue
						}
						for _, further := range l.reach[to] {
							led[further] = true
						}
					}
				}
				l.weight[k] = 2
				if d1 == d2 {
					l.weight[k] = 1
				}
				k++
			}
		}
		var reach []int16
		for j := range i {
			if led[j] {
				reach = append(reach, int16(j))
			}
		}
		l.reach = append(l.reach, append(reach, int16(i)))
	}
	l.start = append(l.start, int32(len(l.moves)))
	return l
}

// plays lists the distinct placements a roll leads to. In a bear-off every die
// plays until the last checker is off.
func (l *layout) plays(c placement, d1, d2 int) []int16 {
	orders := [][]int{{d1, d2}, {d2, d1}}
	if d1 == d2 {
		orders = [][]int{{d1, d1, d1, d1}}
	}
	var out []int16
	for _, dice := range orders {
		frontier := []placement{c}
		for _, d := range dice {
			var next []placement
			for _, f := range frontier {
				next = f.play(d, next)
			}
			frontier = next
		}
		for _, f := range frontier {
			out = append(out, l.index[f.key()])
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (c placement) play(d int, out []placement) []placement {
	high := 0
	for p := homePoints; p >= 1 && high == 0; p-- {
		if c[p-1] > 0 {
			high = p
		}
	}
	if high == 0 {
		return append(out, c)
	}
	for p := 1; p <= homePoints; p++ {
		if c[p-1] == 0 || (p < d && p != high) {
			continue
		}
		n := c
		n[p-1]--
		if p > d {
			n[p-d-1]++
		}
		out = append(out, n)
	}
	return out
}

func (l *layout) of(i, k int) []int16 {
	return l.moves[l.start[i*tsRolls+k]:l.start[i*tsRolls+k+1]]
}

// table holds, for each pair of placements it has met, a vector of `width`
// values of the pair's player on roll. A row, all the pairs with one placement
// on roll, is allocated when first needed; its last tsPlacements cells mark the
// pairs that are filled. A filled pair never changes: once fill has returned,
// what it made available is read without the lock.
type table struct {
	*layout
	width int

	mu   sync.Mutex
	rows [tsPlacements][]float32
	size atomic.Int64 // bytes allocated

	// How value i of the player on roll follows from the opponent's after the
	// play: turn[i] minus its value from[i], or off[i] when the play bears the
	// last checker off.
	from [maxWidth]int
	turn [maxWidth]float64
	off  [maxWidth]float64
	// decide turns the values before the cube decision into the final ones.
	decide func(v *[maxWidth]float64)
}

// maxWidth bounds a vector: two sides by one centred and twice five owned cubes
// for the longest score the match equity table holds. A power of two, so that
// masking an index proves it in range.
const maxWidth = 32

func (t *table) at(a, b int) []float32 { return t.rows[a][b*t.width : (b+1)*t.width] }

func (t *table) row(a int) []float32 {
	if t.rows[a] == nil {
		t.rows[a] = make([]float32, tsPlacements*(t.width+1))
		t.size.Add(int64(4 * len(t.rows[a])))
	}
	return t.rows[a]
}

// fill makes every pair that (a, b) can lead to available, with either side on
// roll. Placements ascend, and a play only ever descends, so each vector finds
// the ones it reads, whichever evaluator filled them. The lock is held one row
// at a time: pause, called between rows, may block or give up.
func (t *table) fill(a, b int, pause func() error) error {
	const done = 1
	mark := tsPlacements * t.width
	t.mu.Lock()
	filled := t.row(a)[mark+b] == done && t.row(b)[mark+a] == done
	t.mu.Unlock()
	if filled {
		return nil
	}
	for _, x := range t.reach[a] {
		if err := pause(); err != nil {
			return err
		}
		t.mu.Lock()
		rx := t.row(int(x))
		for _, y := range t.reach[b] {
			ry := t.row(int(y))
			if rx[mark+int(y)] != done {
				t.solve(int(x), ry, t.at(int(x), int(y)))
				rx[mark+int(y)] = done
			}
			if ry[mark+int(x)] != done {
				t.solve(int(y), rx, t.at(int(y), int(x)))
				ry[mark+int(x)] = done
			}
		}
		t.mu.Unlock()
	}
	return nil
}

// solve computes the vector of a on roll from the opponent's row: the mean over
// the rolls of the play that leaves the opponent the least, value by value.
func (t *table) solve(a int, row, out []float32) {
	w := t.width
	var sum [maxWidth]float64
	for k := range tsRolls {
		weight, reached := t.weight[k], t.of(a, k)
		if reached[0] == 0 { // the empty placement sorts first, and nothing beats it
			for i := range w {
				sum[i] += float64(weight * t.off[i])
			}
			continue
		}
		var least [maxWidth]float32
		copy(least[:w], row[int(reached[0])*w:])
		for _, to := range reached[1:] {
			for i, v := range row[int(to)*w : (int(to)+1)*w] {
				if v < least[i&(maxWidth-1)] {
					least[i&(maxWidth-1)] = v
				}
			}
		}
		for i := range w {
			sum[i] += float64(weight * (t.turn[i] - float64(least[t.from[i]])))
		}
	}
	for i := range w {
		sum[i] /= 36
	}
	t.decide(&sum)
	for i := range w {
		out[i] = float32(sum[i])
	}
}

// rounded reads a finished value the way the reference stores it, on 16 bits
// over [lo, 1].
func rounded(v float32, lo float64) float64 {
	u := (float64(v) - lo) / (1 - lo)
	return lo + float64((1-lo)*(math.Round(min(1, max(0, u))*65535)/65535))
}

// The money vector: the chance of winning, then the equity per unit of cube for
// each ownership.
const (
	moneyWin = iota
	moneyValues
	moneyWidth = moneyValues + 3
)

func newMoneyTable(l *layout) *table {
	t := &table{layout: l, width: moneyWidth}
	t.off = [maxWidth]float64{1, 1, 1, 1}
	t.turn[moneyWin] = 1
	for _, own := range []ownership{centred, ours, theirs} {
		t.from[moneyValues+own] = int(moneyValues + own.turned())
	}
	t.decide = func(v *[maxWidth]float64) {
		doubled := min(2*v[moneyValues+theirs], 1)
		v[moneyValues+centred] = max(v[moneyValues+centred], doubled)
		v[moneyValues+ours] = max(v[moneyValues+ours], doubled)
	}
	return t
}

// matchTable holds one score for both sides: for each, the match-winning chance
// with the cube centred at 1, then at each higher cube with either owner, up to
// the first cube that decides the match whoever wins.
type matchTable struct {
	table
	score matchScore // of side 0
	top   int
}

// slot is where a side's value stands at a cube value. At 1 only the centred
// cube exists, above it only the owned ones.
func (t *matchTable) slot(side, cube int, own ownership) int {
	i := side * t.width / 2
	if cube > 1 {
		i += 2 * (bits.Len(uint(cube)) - 1)
		if own == ours {
			i--
		}
	}
	return i
}

// topCube is the first cube that decides the match whoever wins.
func (s matchScore) topCube() int {
	top := 1
	for !s.crawford && top < max(s.my, s.opp) {
		top *= 2
	}
	return top
}

func newMatchTable(l *layout, score matchScore) *matchTable {
	t := &matchTable{table: table{layout: l}, score: score, top: score.topCube()}
	t.width = 2 * (2*bits.Len(uint(t.top)) - 1)
	var won [2][maxWidth]float64 // by side and cube exponent
	for side, s := range []matchScore{score, score.flip()} {
		for e := 0; 1<<e <= t.top; e++ {
			cube := 1 << e
			won[side][e] = float64(s.after(cube))
			for _, own := range []ownership{ours, theirs} {
				i := t.slot(side, cube, own)
				t.from[i] = t.slot(1-side, cube, own.turned())
				t.turn[i], t.off[i] = 1, won[side][e]
			}
		}
	}
	t.decide = func(v *[maxWidth]float64) {
		for side := range 2 {
			for cube, e := t.top/2, bits.Len(uint(t.top))-2; cube >= 1; cube, e = cube/2, e-1 {
				i := t.slot(side, cube, ours)
				taken := rounded(float32(v[t.slot(side, 2*cube, theirs)]), 0)
				v[i] = max(v[i], min(taken, won[side][e]))
			}
		}
	}
	return t
}

// twoSided keeps the tables met so far. mu guards the list of match tables and
// is never held while one fills: an evaluator only ever waits for a row of the
// very table it reads.
type twoSided struct {
	once sync.Once
	*layout

	mu      sync.Mutex
	money   *table
	matches []*matchTable // most recently used first
}

// twoSided reports whether the board is in the class of the tables.
func (b *board) twoSided() bool {
	return b.left[root] <= tsCheckers && b.left[foe] <= tsCheckers && b.left[foe] != 0 && b.bothHome()
}

// locate gives the placements of the player on roll and of its opponent when
// the board is in the class. The player's may be empty (0) after a play.
func (t *twoSided) locate(b *board) (a, op int, ok bool) {
	if !b.twoSided() {
		return 0, 0, false
	}
	t.once.Do(func() {
		t.layout = newLayout()
		t.money = newMoneyTable(t.layout)
	})
	var me, other placement
	for p := 1; p <= homePoints; p++ {
		me[p-1], other[p-1] = b.pips[p], -b.pips[25-p]
	}
	return int(t.index[me.key()]), int(t.index[other.key()]), true
}

// matchFor returns the table of the score and the side of it that is on roll.
func (t *twoSided) matchFor(score matchScore) (*matchTable, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := slices.IndexFunc(t.matches, func(m *matchTable) bool {
		return m.score == score || m.score == score.flip()
	})
	var m *matchTable
	if i >= 0 {
		m = t.matches[i]
		t.matches = slices.Delete(t.matches, i, i+1)
	} else {
		m = newMatchTable(t.layout, score)
	}
	t.matches = slices.Insert(t.matches, 0, m)
	if m.score != score {
		return m, 1
	}
	return m, 0
}

// trim drops the least recently used match tables beyond tsMemory. A decision
// still reading one keeps it alive until it is done.
func (t *twoSided) trim() {
	t.mu.Lock()
	defer t.mu.Unlock()
	var held int64
	for i, m := range t.matches {
		if held += m.size.Load(); i > 0 && held > tsMemory {
			clear(t.matches[i:])
			t.matches = t.matches[:i]
			return
		}
	}
}

// exact answers a root position of the class: what each state is worth, money
// equity or match-winning chance, to the player on roll.
type exact struct {
	*twoSided
	match   *matchTable // nil at money, and once the cube decides the match
	side    int
	won     float64 // the value of winning the cube as it stands
	cube    int
	own     ownership
	isMoney bool
}

// aim fills what the pair (a, op) needs under the stakes. Its error is pause's.
func (t *twoSided) aim(a, op int, s *stakes, pause func() error) (exact, error) {
	e := exact{twoSided: t, won: 1, cube: s.cube, own: ownershipFor(s.owner, root), isMoney: !s.match}
	if err := t.money.fill(a, op, pause); err != nil {
		return e, err
	}
	if !s.match {
		return e, nil
	}
	e.won = float64(s.score.after(s.cube))
	if s.cube > s.score.topCube() {
		return e, nil
	}
	e.match, e.side = t.matchFor(s.score)
	defer t.trim()
	return e, e.match.fill(a, op, pause)
}

// tabled reports whether the tables hold the cube decision. The match tables
// have no cube owned at 1, centred above 1, or past the one that decides the
// match: the search answers those.
func (s *stakes) tabled() bool {
	return !s.match || (s.cube <= s.score.topCube() && (s.cube == 1) == (s.owner == nobody))
}

// chance is the chance of winning the game with a on roll.
func (e *exact) chance(a, op int) float64 { return rounded(e.money.at(a, op)[moneyWin], 0) }

// afterPlay is the value to the player on roll once its play leaves a2 against
// op.
func (e *exact) afterPlay(a2, op int) float64 {
	switch {
	case a2 == 0:
		return e.won
	case e.isMoney:
		return -rounded(e.money.at(op, a2)[moneyValues+e.own.turned()], -1)
	case e.match == nil:
		// The cube already decides the match for both: winning the game is
		// winning the match.
		return 1 - e.chance(op, a2)
	}
	own := ours
	if e.own == ours {
		own = theirs
	}
	return 1 - rounded(e.match.at(op, a2)[e.match.slot(1-e.side, e.cube, own)], 0)
}

// noDouble is the value of a before the roll with the cube as own sees it.
func (e exact) noDouble(a, op int, own ownership) float64 {
	e.own = own
	sum := 0.0
	for k := range tsRolls {
		best := -9.0
		for _, to := range e.of(a, k) {
			best = max(best, e.afterPlay(int(to), op))
		}
		sum += float64(e.weight[k] * best)
	}
	return sum / 36
}

// decision gives the values of no double and of a double taken, for stakes that
// are tabled.
func (e *exact) decision(a, op int) (noDouble, take float64) {
	noDouble = e.noDouble(a, op, e.own)
	switch {
	case e.isMoney:
		return noDouble, 2 * e.noDouble(a, op, theirs)
	case e.cube == e.match.top:
		return noDouble, noDouble
	}
	return noDouble, rounded(e.match.at(a, op)[e.match.slot(e.side, 2*e.cube, theirs)], 0)
}
