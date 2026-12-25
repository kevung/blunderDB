// SPDX-License-Identifier: MIT

package board

// maxLevel bounds the number of DISTINCT positions reachable after k sub-moves.
// Deduplicating level by level rather than at the end is what keeps this small:
// a double can be played in tens of thousands of orders, but they land on a few
// thousand distinct positions at most.
//
// The bound is proven, not observed. A play of k sub-moves with one die gives
// each checker a number of steps; the resulting position — hits included, since
// a checker lands on every point it passes through — depends only on the
// multiset of (starting point, steps) pairs. Checkers sharing a point are
// interchangeable, so a point holding n checkers contributes the partitions of
// its steps into at most n parts, and spreading the fifteen checkers one per
// point maximises the count: C(k+14, k) — 15, 120, 680, then 3060 for the four
// sub-moves of a double (TestGenerationCapacityCoversEveryDouble computes it
// over every spread). A non-double stays far below: at most 15 + 15 + 15×15.
// Hits break the coincidences that keep real boards lower, and a rollout does
// reach more than 2048 distinct plays for a 1-1.
const maxLevel = 3072

type levelEntry struct {
	pos   Position
	moves [MaxMovesPerPlay]Move
	n     int
}

// dedupTable is the "already seen" test for deduplication by resulting
// position, used past a threshold instead of a quadratic scan. It changes
// neither what is produced nor its order: entries are written in generation
// order, which determines the stable sort and so the gold.
//
// Open addressing with linear probing, and an epoch instead of a clear: a
// slot counts only if its stamp matches; cleared only on epoch wraparound.
const (
	dedupBits  = 12 // 4096 slots: at most maxLevel = 3072 entries, a load of 3/4
	dedupSlots = 1 << dedupBits
	dedupMask  = dedupSlots - 1

	// dedupLinearMax is where the scan stops paying. Below it, comparing a
	// few dozen contiguous positions costs less than hashing one; above it
	// the quadratic term takes over.
	dedupLinearMax = 32

	// FNV-1a.
	dedupOffset = 0xcbf29ce484222325
	dedupPrime  = 0x100000001b3
)

type dedupTable struct {
	key   [dedupSlots]Position
	stamp [dedupSlots]uint32
	epoch uint32
}

// reset opens a new deduplication. Nothing is written: the epoch bump
// invalidates every slot at once.
func (d *dedupTable) reset() {
	d.epoch++
	if d.epoch == 0 {
		// Wraparound: the only moment the table is actually cleared.
		for i := range d.stamp {
			d.stamp[i] = 0
		}
		d.epoch = 1
	}
}

// add reports whether pos was already in the table, inserting it when it was
// not. The table is sized so it can never fill.
func (d *dedupTable) add(pos *Position) bool {
	slot := int(dedupHash(pos)) & dedupMask
	for {
		if d.stamp[slot] != d.epoch {
			d.stamp[slot] = d.epoch
			d.key[slot] = *pos
			return false
		}
		if d.key[slot] == *pos {
			return true
		}
		slot = (slot + 1) & dedupMask
	}
}

// dedupHash is FNV-1a folded four bytes at a time. It owes only a good
// spread: add compares the whole position on a hit.
func dedupHash(p *Position) uint64 {
	h := uint64(dedupOffset)
	for i := 0; i < NumPoints; i += 4 {
		w := uint64(uint8(p.Points[i])) |
			uint64(uint8(p.Points[i+1]))<<8 |
			uint64(uint8(p.Points[i+2]))<<16 |
			uint64(uint8(p.Points[i+3]))<<24
		h = (h ^ w) * dedupPrime
	}
	w := uint64(p.Bar[0]) | uint64(p.Bar[1])<<8 |
		uint64(p.Off[0])<<16 | uint64(p.Off[1])<<24 |
		uint64(p.Turn)<<32
	return (h ^ w) * dedupPrime
}

// Generator holds the scratch legal-play generation needs. Allocate one per
// goroutine and reuse it; generating then allocates nothing.
//
// The two working levels sit in one array and generation ALTERNATES between
// them: swapping them by value would copy a whole level per die played.
type Generator struct {
	levels [2][maxLevel]levelEntry
	side   int // which half of levels is the current one
	sub    [NumPoints + 1]Move
	seen   dedupTable
}

// cur is the level being played from, next the one being written; advance
// makes the written level current. side survives between calls harmlessly:
// every entry point rewrites cur[0] first.
func (g *Generator) cur() *[maxLevel]levelEntry  { return &g.levels[g.side] }
func (g *Generator) next() *[maxLevel]levelEntry { return &g.levels[g.side^1] }
func (g *Generator) advance()                    { g.side ^= 1 }

// LegalPlays fills out with every distinct legal play for p.Turn given the
// dice, and returns how many there are.
//
// It returns 0 when the player has no legal play — a real and legal outcome, a
// dance, not an error. It returns -1 when the position is invalid, the dice are
// out of range, or generation would exceed its capacity.
//
// A truncated list is NEVER returned: it would be indistinguishable from a
// position with fewer options.
func (g *Generator) LegalPlays(p *Position, d1, d2 int, out []Play) int {
	if !p.Valid() || d1 < 1 || d1 > 6 || d2 < 1 || d2 > 6 {
		return -1
	}
	player := p.Turn

	if d1 == d2 {
		return g.generate(p, player, []int{d1, d1, d1, d1}, out, 0)
	}
	// Both orders are explored; the "as many dice as possible" rule is applied
	// over their union, and the larger-die rule only when a single die is all
	// that can be played.
	hi, lo := d1, d2
	if lo > hi {
		hi, lo = lo, hi
	}
	return g.generateOrders(p, player, hi, lo, out)
}

// expand plays one die from every entry of cur into next, deduplicating by
// resulting position. It returns the number of distinct entries written, or -1
// on capacity overflow.
func (g *Generator) expand(count, die int, player uint8) int {
	cur, next := g.cur(), g.next()
	n := 0
	hashed := false
	for i := 0; i < count; i++ {
		e := &cur[i]
		k := subMoves(&e.pos, player, die, &g.sub)
		for s := 0; s < k; s++ {
			res := apply(&e.pos, player, g.sub[s])
			dup := false
			if hashed {
				dup = g.seen.add(&res)
			} else {
				for j := 0; j < n; j++ {
					if next[j].pos == res {
						dup = true
						break
					}
				}
			}
			if dup {
				continue
			}
			if n == maxLevel {
				return -1
			}
			next[n].pos = res
			next[n].moves = e.moves
			next[n].moves[e.n] = g.sub[s]
			next[n].n = e.n + 1
			n++
			if !hashed && n > dedupLinearMax {
				g.seen.reset()
				for j := 0; j < n; j++ {
					g.seen.add(&next[j].pos)
				}
				hashed = true
			}
		}
	}
	return n
}

// generate plays a fixed sequence of dice as deeply as it can, and returns the
// plays that used the most dice. `usedFloor` is the number of dice a play must
// use to be admissible at all (0 for doubles, set by the caller otherwise).
func (g *Generator) generate(p *Position, player uint8, dice []int, out []Play, usedFloor int) int {
	g.cur()[0] = levelEntry{pos: *p}
	count := 1
	deepest := 0
	deepestCount := 1

	for _, die := range dice {
		n := g.expand(count, die, player)
		if n < 0 {
			return -1
		}
		if n == 0 {
			break
		}
		g.advance()
		count = n
		deepest++
		deepestCount = n
	}
	if deepest < usedFloor {
		return 0
	}
	if deepest == 0 {
		return 0 // a dance
	}
	return g.emit(deepestCount, player, out)
}

// emit writes the current level into out, switching the turn on each result.
func (g *Generator) emit(count int, player uint8, out []Play) int {
	if count > len(out) || count > MaxPlays {
		return -1
	}
	opp := uint8(White)
	if player == White {
		opp = Black
	}
	cur := g.cur()
	for i := 0; i < count; i++ {
		e := &cur[i]
		out[i].Result = e.pos
		out[i].Result.Turn = opp
		out[i].Moves = e.moves
		out[i].NumMoves = e.n
	}
	return count
}

// generateOrders handles a non-double. Both orders are tried; the union is
// filtered by the two rules that make a play compulsory:
//
//   - as many dice as possible must be played, so a two-dice play beats any
//     one-dice play;
//   - when only one die can be played and either would do alone, it must be the
//     larger one.
func (g *Generator) generateOrders(p *Position, player uint8, hi, lo int, out []Play) int {
	// Depth 2 first: whichever order reaches it, those plays are compulsory.
	two := g.twoDice(p, player, hi, lo, out)
	if two != 0 {
		return two
	}

	// Only one die can be played. The larger one wins if it can be played at
	// all; the smaller is only a fallback.
	for _, die := range [2]int{hi, lo} {
		g.cur()[0] = levelEntry{pos: *p}
		n := g.expand(1, die, player)
		if n < 0 {
			return -1
		}
		if n > 0 {
			g.advance()
			return g.emit(n, player, out)
		}
	}
	return 0 // a dance
}

// twoDice collects the plays that use BOTH dice, in either order, deduplicated
// across the two orders. It returns 0 when neither order reaches depth two.
//
// The smaller die goes first. The order of the list is part of the contract:
// the search sorts its candidates stably, so plays of equal value come out in
// generation order, and upstream generates depth first starting with the
// smaller die (gn_legal_plays sorts the dice ascending for the backend).
// Within one order, the level-by-level expansion keeps each result at its
// first depth-first occurrence, so the two lists coincide.
func (g *Generator) twoDice(p *Position, player uint8, hi, lo int, out []Play) int {
	total := 0
	for _, order := range [2][2]int{{lo, hi}, {hi, lo}} {
		g.cur()[0] = levelEntry{pos: *p}
		n := g.expand(1, order[0], player)
		if n < 0 {
			return -1
		}
		if n == 0 {
			continue
		}
		g.advance()
		n = g.expand(n, order[1], player)
		if n < 0 {
			return -1
		}
		if n == 0 {
			continue
		}
		g.advance()

		// Merge into out, deduplicating against what the other order produced.
		opp := uint8(White)
		if player == White {
			opp = Black
		}
		cur := g.cur()
		// hashed is per order, not per call: the expands just above run
		// their own deduplication through the same table, so whatever this
		// merge had built is gone by the time the next order gets here.
		hashed := false
		if total > dedupLinearMax {
			g.seen.reset()
			for j := 0; j < total; j++ {
				g.seen.add(&out[j].Result)
			}
			hashed = true
		}
		for i := 0; i < n; i++ {
			res := cur[i].pos
			res.Turn = opp
			dup := false
			if hashed {
				dup = g.seen.add(&res)
			} else {
				for j := 0; j < total; j++ {
					if out[j].Result == res {
						dup = true
						break
					}
				}
			}
			if dup {
				continue
			}
			if total == len(out) || total == MaxPlays {
				return -1
			}
			out[total].Result = res
			out[total].Moves = cur[i].moves
			out[total].NumMoves = cur[i].n
			total++
			if !hashed && total > dedupLinearMax {
				g.seen.reset()
				for j := 0; j < total; j++ {
					g.seen.add(&out[j].Result)
				}
				hashed = true
			}
		}
	}
	return total
}
