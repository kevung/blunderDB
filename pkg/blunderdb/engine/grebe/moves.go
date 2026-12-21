// SPDX-License-Identifier: MIT

package grebe

// Move is one checker's hop in the mover's own numbering: 25 is the bar, 0 is
// off.
type Move struct{ From, To int8 }

// step plays one checker of side from pip `from` with a die, and reports
// whether the hop is legal. Checkers on the bar are the caller's concern.
func (b *board) step(side, from, die int) bool {
	sign, to := int8(1), from-die
	if side == foe {
		sign, to = -1, from+die
	}
	if to >= 1 && to <= 24 {
		there := b.pips[to] * sign
		if there <= -2 {
			return false
		}
		f := &hashFactors
		if there == -1 {
			b.pips[to] = 0
			bar := foeBar
			if side == foe {
				bar = rootBar
			}
			b.pips[bar] -= sign
			b.hash += uint64(int64(sign)) * (f[to] - f[bar])
		}
		b.pips[from] -= sign
		b.pips[to] += sign
		b.hash += uint64(int64(sign)) * (f[to] - f[from])
		return true
	}
	if !b.home(side) {
		return false
	}
	if to != 0 && to != 25 { // past the edge: only from the rearmost point
		if side == root {
			for p := from + 1; p <= 6; p++ {
				if b.pips[p] > 0 {
					return false
				}
			}
		} else {
			for p := from - 1; p >= 19; p-- {
				if b.pips[p] < 0 {
					return false
				}
			}
		}
	}
	b.pips[from] -= sign
	b.hash -= uint64(int64(sign)) * hashFactors[from]
	b.left[side]--
	return true
}

// dedupe is an open-addressed index of the boards of one list, emptied in
// constant time by advancing its stamp.
type dedupe struct {
	stamp [dedupeSlots]uint32
	index [dedupeSlots]uint16
	level uint32
}

const (
	dedupeBits  = 13
	dedupeSlots = 1 << dedupeBits
	hashMix     = 0x9E3779B97F4A7C15
)

func (d *dedupe) reset() {
	d.level++
	if d.level == 0 {
		d.stamp = [dedupeSlots]uint32{}
		d.level = 1
	}
}

// insert appends b to list[base:] unless that part already holds it.
func (d *dedupe) insert(list []board, base int, b *board) []board {
	for h := (b.hash * hashMix) >> (64 - dedupeBits); ; h = (h + 1) & (dedupeSlots - 1) {
		if d.stamp[h] != d.level {
			d.stamp[h] = d.level
			d.index[h] = uint16(len(list) - base)
			return append(list, *b)
		}
		if o := &list[base+int(d.index[h])]; o.hash == b.hash && o.pips == b.pips {
			return list
		}
	}
}

// generator lists the boards a roll can lead to. Its buffers are scratch.
type generator struct {
	seen dedupe
	a, b []board
}

// expand appends to out[base:] every board one hop of `die` makes from b.
func (g *generator) expand(b *board, side, die int, out []board, base int) []board {
	bar, sign := rootBar, int8(1)
	if side == foe {
		bar, sign = foeBar, -1
	}
	if b.pips[bar] != 0 {
		n := *b
		if n.step(side, bar, die) {
			out = g.seen.insert(out, base, &n)
		}
		return out
	}
	for from := 1; from <= 24; from++ {
		if b.pips[from]*sign <= 0 {
			continue
		}
		n := *b
		if n.step(side, from, die) {
			out = g.seen.insert(out, base, &n)
		}
	}
	return out
}

// successors appends every distinct board side can reach with the roll,
// d1 <= d2. A roll that cannot be played appends b itself.
//
// The order is the reference's (state_enum.hpp: smaller die first, pips
// ascending, first occurrence kept), because the first of equal plays wins.
func (g *generator) successors(b *board, side, d1, d2 int, out []board) []board {
	base := len(out)
	if d1 == d2 {
		cur, next := append(g.a[:0], *b), g.b[:0]
		for range 4 {
			next = next[:0]
			g.seen.reset()
			for i := range cur {
				next = g.expand(&cur[i], side, d1, next, 0)
			}
			if len(next) == 0 {
				break
			}
			cur, next = next, cur
		}
		g.a, g.b = cur, next
		return append(out, cur...)
	}

	g.seen.reset()
	small := g.expand(b, side, d1, g.a[:0], 0)
	g.seen.reset()
	large := g.expand(b, side, d2, g.b[:0], 0)
	g.a, g.b = small, large
	g.seen.reset()
	for i := range small {
		out = g.expand(&small[i], side, d2, out, base)
	}
	for i := range large {
		out = g.expand(&large[i], side, d1, out, base)
	}
	switch {
	case len(out) > base:
		return out
	case len(large) > 0: // only one die plays: the larger if it can
		return append(out, large...)
	case len(small) > 0:
		return append(out, small...)
	}
	return append(out, *b)
}

// rootPlay is one legal play at the root, with the hops that make it.
type rootPlay struct {
	board board
	moves [4]Move
	n     int
}

// rootPlays lists the legal plays of the root player in the reference's order
// (bgdb_engine.cpp legal_plays: rearmost checker first), which breaks ties.
func rootPlays(b *board, d1, d2 int) []rootPlay {
	type raw struct {
		rootPlay
		big bool
	}
	var all []raw
	most, big := 0, max(d1, d2)
	var gen func(b *board, dice []int, cur rootPlay, usedBig bool)
	gen = func(b *board, dice []int, cur rootPlay, usedBig bool) {
		moved := false
		if cur.n < len(dice) {
			die := dice[cur.n]
			for from := rootBar; from >= 1; from-- {
				if b.pips[from] <= 0 {
					continue
				}
				n := *b
				if n.step(root, from, die) {
					moved = true
					next := cur
					next.moves[cur.n] = Move{int8(from), int8(max(from-die, 0))}
					next.n++
					gen(&n, dice, next, usedBig || die == big)
				}
				if from == rootBar {
					break // a checker on the bar enters before anything else moves
				}
			}
		}
		if !moved && cur.n > 0 {
			most = max(most, cur.n)
			cur.board = *b
			all = append(all, raw{cur, usedBig})
		}
	}
	if d1 == d2 {
		gen(b, []int{d1, d1, d1, d1}, rootPlay{}, false)
	} else {
		gen(b, []int{d1, d2}, rootPlay{}, false)
		gen(b, []int{d2, d1}, rootPlay{}, false)
	}

	needBig := false
	if d1 != d2 && most == 1 {
		for i := range all {
			needBig = needBig || all[i].big
		}
	}
	var out []rootPlay
	known := map[[26]int8]bool{}
	for i := range all {
		p := &all[i]
		if p.n != most || (needBig && !p.big) || known[p.board.pips] {
			continue
		}
		known[p.board.pips] = true
		out = append(out, p.rootPlay)
	}
	return out
}
