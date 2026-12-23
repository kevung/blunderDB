// SPDX-License-Identifier: MIT

package grebe

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"sync"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// weights is the reference's network, data/puretd-prob5-512-512-256-256.bin,
// under the BGNN header gammonnet.Load reads. In float32: half precision would
// save 1.1 MB, but its rounding reorders near ties, and a gap from the reference
// could then no longer be told from a defect. Same architecture as gammonnet's
// alternate network, other weights: their answers do not compare.
//
//go:embed puretd-prob5-512-512-256-256.bin
var weights []byte

// oneSidedPacked is the reference's data/bearoff-os6-u16.bin, repacked by
// _convert: gzip over the 16-bit cells, low bytes then high bytes, distribution
// column by column, without the columns that are zero throughout.
//
//go:embed bearoff-os6.gz
var oneSidedPacked []byte

const (
	homePoints = 6
	// oneSidedPositions counts the placements of up to fifteen checkers on six
	// points, the empty one included.
	oneSidedPositions = 54264
	// clearRolls and firstRolls are the longest distributions of the table: the
	// rolls to bear everything off, and to bear the first checker off.
	clearRolls = 18
	firstRolls = 6
	cells      = clearRolls + firstRolls
)

// oneSided holds per placement, in units of 1/65535, the chance of bearing
// everything off in exactly r+1 rolls, then of bearing the first checker off
// in exactly r+1 rolls. below[p][n] counts the placements of at most n checkers
// on points 1..p, from which a placement's rank is summed.
type oneSided struct {
	dist  []uint16
	below [homePoints + 1][numCheckers + 1]int
}

func loadOneSided(packed []byte) (*oneSided, error) {
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, fmt.Errorf("grebe: one-sided table: %w", err)
	}
	raw := make([]byte, 2*oneSidedPositions*cells)
	if _, err := io.ReadFull(z, raw); err != nil {
		return nil, fmt.Errorf("grebe: one-sided table: %w", err)
	}
	t := &oneSided{dist: make([]uint16, oneSidedPositions*cells)}
	low, high := raw[:len(raw)/2], raw[len(raw)/2:]
	for c := range cells {
		for i := range oneSidedPositions {
			at := c*oneSidedPositions + i
			t.dist[i*cells+c] = uint16(low[at]) | uint16(high[at])<<8
		}
	}
	for n := range numCheckers + 1 {
		t.below[0][n] = 1
	}
	for p := 1; p <= homePoints; p++ {
		for n := range numCheckers + 1 {
			for k := 0; k <= n; k++ {
				t.below[p][n] += t.below[p-1][n-k]
			}
		}
	}
	return t, nil
}

// row is the distributions of side's home board, which must hold everything
// side has left.
func (t *oneSided) row(b *board, side int) []uint16 {
	rank, free := 0, numCheckers
	for p := homePoints; p >= 1; p-- {
		n := int(b.pips[p])
		if side == foe {
			n = -int(b.pips[25-p])
		}
		// Placements are ordered by their highest point first.
		for k := range max(n, 0) {
			rank += t.below[p-1][free-k]
		}
		free -= max(n, 0)
	}
	return t.dist[rank*cells : (rank+1)*cells]
}

// eval convolves the two sides' distributions into the chances of side, on
// roll. Exact for the play each distribution assumes. A gammon needs the loser
// to have borne nothing off, and there are no backgammons.
func (t *oneSided) eval(b *board, side int) Probs {
	const unit = 65535.0
	me, op := t.row(b, side), t.row(b, 1-side)
	var p, pwg, plg, clearedOp, firstOp, firstMe float64
	for r := range clearRolls {
		f := float64(me[r]) / unit
		p += float64(f * (1 - clearedOp))
		pwg += float64(f * (1 - firstOp))
		fo := float64(op[r]) / unit
		clearedOp += fo
		if r < firstRolls {
			firstOp += float64(op[clearRolls+r]) / unit
			firstMe += float64(me[clearRolls+r]) / unit
		}
		plg += float64(fo * (1 - firstMe))
	}
	if b.left[1-side] != numCheckers {
		pwg = 0
	}
	if b.left[side] != numCheckers {
		plg = 0
	}
	return Probs{float32(p), float32(pwg), 0, float32(plg), 0}
}

// shared is what every Evaluator reads: immutable once loaded, but for the
// two-sided tables, which guard themselves.
type shared struct {
	net   *gammonnet.Network
	tiles tiledNet  // nil: gammonnet's kernel answers
	one   *oneSided // nil: the network answers bear-offs too, as in the older references
	two   *twoSided
}

var loadShared = sync.OnceValues(func() (*shared, error) {
	net, err := gammonnet.Load(weights)
	if err != nil {
		return nil, fmt.Errorf("grebe: network: %w", err)
	}
	one, err := loadOneSided(oneSidedPacked)
	if err != nil {
		return nil, err
	}
	s := &shared{net: net, one: one, two: &twoSided{}}
	if tiled() {
		if s.tiles, err = newTiledNet(weights); err != nil {
			return nil, err
		}
	}
	return s, nil
})

const (
	blockOpponent = gammonnet.NumFeatures / 2
	featureBar    = 96
	featureOff    = 97
)

// encode writes b as side, on roll, sees it: gammonnet's perspective encoding,
// feature for feature (TestEncodingIsGammonnets).
func encode(b *board, side int, x *[gammonnet.NumFeatures]float32) {
	*x = [gammonnet.NumFeatures]float32{}
	for pip := 1; pip <= 24; pip++ {
		n := int(b.pips[pip])
		if n == 0 {
			continue
		}
		at := (pip - 1) * 4
		if side == foe {
			at, n = (24-pip)*4, -n
		}
		if n < 0 {
			at, n = at+blockOpponent, -n
		}
		x[at] = 1
		if n >= 2 {
			x[at+1] = 1
		}
		if n >= 3 {
			x[at+2] = 1
			x[at+3] = float32(n-3) * 0.5
		}
	}
	bars := [2]int8{b.pips[rootBar], -b.pips[foeBar]}
	x[featureBar] = float32(bars[side]) * 0.5
	x[featureOff] = float32(numCheckers-b.left[side]) / numCheckers
	x[blockOpponent+featureBar] = float32(bars[1-side]) * 0.5
	x[blockOpponent+featureOff] = float32(numCheckers-b.left[1-side]) / numCheckers
}

// extent is what the outcome rules read of one side: how far back its rearmost
// checker is (0..24), how many quarter crossings it needs to bear everything
// off, and one more than it needs to bring everything home: the crossing that
// saves the gammon, bearing one checker off.
type extent struct{ rear, off, home int }

func (b *board) extent(side int) extent {
	e := extent{home: 1}
	count := func(own, n int) {
		quarter := (own-1)/6 + 1
		e.off += n * quarter
		e.home += n * (quarter - 1)
		e.rear = own - 1 // own ascends
	}
	if side == root {
		for p := 1; p <= rootBar; p++ {
			if n := int(b.pips[p]); n > 0 {
				count(p, n)
			}
		}
	} else {
		for p := 24; p >= foeBar; p-- {
			if n := -int(b.pips[p]); n > 0 {
				count(25-p, n)
			}
		}
	}
	return e
}

// applyOutcomeRules zeroes the gammons and backgammons of side's vector that
// the board rules out and keeps the nested outcomes in order. The rules are
// those of the reference's docs/specs (grebe-outcome-rules.md); NOTICE.grebe says
// where they come from.
func applyOutcomeRules(b *board, side int, p *Probs) {
	me, op := b.extent(side), b.extent(1-side)
	race := me.rear+op.rear < 24
	meShort, opShort := b.left[side] < numCheckers, b.left[1-side] < numCheckers
	if opShort || (race && me.off > 8*op.home) {
		p[winGammon] = 0
	}
	if opShort || (race && op.rear < 18) {
		p[winBackgammon] = 0
	}
	if meShort || (race && op.off > 8*me.home-4) {
		p[loseGammon] = 0
	}
	if meShort || (race && me.rear < 18) {
		p[loseBackgammon] = 0
	}
	p[winGammon] = min(p[winGammon], p[win])
	p[loseGammon] = min(p[loseGammon], 1-p[win])
	p[winBackgammon] = min(p[winBackgammon], p[winGammon])
	p[loseBackgammon] = min(p[loseBackgammon], p[loseGammon])
}

// The leaf cache is direct-mapped. A leaf's value depends on the board and the
// side on roll alone, so an entry never goes stale and the cache cannot change
// a result, only skip recomputing it. The sizes are by tier: the Quick one stays
// within a core's cache, a decision repeating few leaves; the Smart one holds
// the plays of one decision, which reach the same positions in other orders.
const (
	quickCacheBits = 13
	smartCacheBits = 16
	// cacheLockBits is how many locks guard a shared cache, one per slice of
	// slots.
	cacheLockBits = 10
)

type cacheEntry struct {
	hash  uint64
	pips  [26]int8
	side  int8 // side on roll plus one; 0 marks an empty entry
	net   bool
	probs Probs
}

type leafCache struct {
	entries []cacheEntry
	bits    uint
	locks   []sync.Mutex // nil while one goroutine uses the cache
}

func newLeafCache(bits uint) *leafCache {
	return &leafCache{entries: make([]cacheEntry, 1<<bits), bits: bits}
}

func (c *leafCache) share() {
	if c.locks == nil {
		c.locks = make([]sync.Mutex, 1<<cacheLockBits)
	}
}

// grow empties the cache into a larger one. No fork may be running.
func (c *leafCache) grow(bits uint) {
	if c.bits < bits {
		c.entries, c.bits = make([]cacheEntry, 1<<bits), bits
	}
}

func (c *leafCache) slot(b *board, side int) uint64 {
	return ((b.hash ^ uint64(side)) * hashMix) >> (64 - c.bits)
}

// lookup writes the leaf's value in the root's view when it is held, and
// reports whether the network answered it.
func (c *leafCache) lookup(b *board, side int, out *Probs) (hit, net bool) {
	i := c.slot(b, side)
	e := &c.entries[i]
	if c.locks != nil {
		l := &c.locks[i%(1<<cacheLockBits)]
		l.Lock()
		defer l.Unlock()
	}
	if e.side != int8(side+1) || e.hash != b.hash || e.pips != b.pips {
		return false, false
	}
	*out = e.probs
	return true, e.net
}

func (c *leafCache) store(b *board, side int, p *Probs, net bool) {
	i := c.slot(b, side)
	if c.locks != nil {
		l := &c.locks[i%(1<<cacheLockBits)]
		l.Lock()
		defer l.Unlock()
	}
	c.entries[i] = cacheEntry{hash: b.hash, pips: b.pips, side: int8(side + 1), net: net, probs: *p}
}

// leafCounts counts the leaves the network answers: all of them, and those it
// really ran on.
type leafCounts struct{ asked, computed int }

// leaves evaluates positions at 0 ply. Not for concurrent use.
type leaves struct {
	*shared
	eval  *gammonnet.Evaluator
	cache *leafCache

	x       [leafBatch][gammonnet.NumFeatures]float32
	y       [leafBatch][gammonnet.NumOutputs]float32
	rows    [leafBatch]int
	scratch tileScratch

	leafCounts

	checkpoint func() error
	*decision
}

func (l *leaves) pause() error {
	if l.checkpoint == nil {
		return nil
	}
	if err := l.failed.Load(); err != nil {
		return *err
	}
	if err := l.checkpoint(); err != nil {
		l.failed.CompareAndSwap(nil, &err)
		return *l.failed.Load()
	}
	return nil
}

func terminal(b *board, w int) Probs {
	stake := b.points(w)
	var p Probs
	if stake >= 2 {
		p[winGammon] = 1
	}
	if stake >= 3 {
		p[winBackgammon] = 1
	}
	p[win] = 1
	if w == foe {
		p = p.flip()
	}
	return p
}

// evaluate writes, for each board with side on roll, its probabilities in the
// root player's view. Each task takes boards until it has a full batch for the
// network, so that only the last batch of each goroutine can be partial.
func (g *searcher) evaluate(boards []board, side int, out []Probs) error {
	var next atomic.Int64
	return g.fork((len(boards)+leafBatch-1)/leafBatch, func(w *searcher, _ int) error {
		held := 0
		for held < leafBatch {
			i := int(next.Add(1)) - 1
			if i >= len(boards) {
				break
			}
			if !w.known(&boards[i], side, &out[i]) {
				encode(&boards[i], side, &w.x[held])
				w.rows[held] = i
				held++
			}
		}
		return w.flush(boards, side, out, held)
	})
}

// known answers a leaf without the network: a finished game, a cached leaf, or
// the bear-off table.
func (l *leaves) known(b *board, side int, out *Probs) bool {
	if w := b.winner(); w >= 0 {
		*out = terminal(b, w)
		return true
	}
	if hit, net := l.cache.lookup(b, side, out); hit {
		if net {
			l.asked++
		}
		return true
	}
	if l.one == nil || !b.bothHome() {
		return false
	}
	*out = l.one.eval(b, side)
	l.store(b, side, out, false)
	return true
}

// flush runs the network on the n rows of l.x that are filled.
func (l *leaves) flush(boards []board, side int, out []Probs, n int) error {
	if n == 0 {
		return nil
	}
	if err := l.pause(); err != nil {
		return err
	}
	if err := l.network(n); err != nil {
		return err
	}
	for j, i := range l.rows[:n] {
		p := Probs(l.y[j])
		applyOutcomeRules(&boards[i], side, &p)
		out[i] = p
		l.store(&boards[i], side, &out[i], true)
	}
	l.asked += n
	l.computed += n
	return nil
}

// network writes into l.y the network's answers to the first n rows of l.x.
func (l *leaves) network(n int) error {
	if l.tiles != nil {
		l.tiles.forward(&l.scratch, &l.x, n, &l.y)
		return nil
	}
	const width = gammonnet.EvalBatchWidth
	for i := 0; i < n; i += width {
		x, y := (*[width][gammonnet.NumFeatures]float32)(l.x[i:]), (*[width][gammonnet.NumOutputs]float32)(l.y[i:])
		if err := l.eval.EvaluateBatch(x, min(n-i, width), y); err != nil {
			return err
		}
	}
	return nil
}

// store turns the on-roll player's vector *p into the root's view and keeps it.
func (l *leaves) store(b *board, side int, p *Probs, net bool) {
	if side == foe {
		*p = p.flip()
	}
	l.cache.store(b, side, p, net)
}
