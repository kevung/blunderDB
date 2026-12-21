// SPDX-License-Identifier: MIT

package grebe

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"sync"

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
	net *gammonnet.Network
	one *oneSided // nil: the network answers bear-offs too, as in the older references
	two *twoSided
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
	return &shared{net: net, one: one, two: &twoSided{}}, nil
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
// docs/specs/2026-11-25-grebe-outcome-rules.md of the reference; NOTICE.grebe
// says where they come from.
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
// a result, only skip recomputing it. The size keeps it within a core's cache: a
// decision repeats few leaves, and a larger table costs more to touch than it
// saves.
const (
	cacheBits = 13
	cacheSize = 1 << cacheBits
)

type cacheEntry struct {
	hash  uint64
	pips  [26]int8
	side  int8 // side on roll plus one; 0 marks an empty entry
	net   bool
	probs Probs
}

// leaves evaluates positions at 0 ply. Not for concurrent use.
type leaves struct {
	*shared
	eval  *gammonnet.Evaluator
	cache []cacheEntry

	x    [gammonnet.EvalBatchWidth][gammonnet.NumFeatures]float32
	y    [gammonnet.EvalBatchWidth][gammonnet.NumOutputs]float32
	rows [gammonnet.EvalBatchWidth]int
	held int

	// asked counts the leaves the network answers, cached or not; computed
	// those it really ran on.
	asked, computed int

	checkpoint func() error
}

func (l *leaves) pause() error {
	if l.checkpoint == nil {
		return nil
	}
	return l.checkpoint()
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
// root player's view.
func (l *leaves) evaluate(boards []board, side int, out []Probs) error {
	for i := range boards {
		b := &boards[i]
		if w := b.winner(); w >= 0 {
			out[i] = terminal(b, w)
			continue
		}
		e := l.slot(b, side)
		if e.side == int8(side+1) && e.hash == b.hash && e.pips == b.pips {
			out[i] = e.probs
			if e.net {
				l.asked++
			}
			continue
		}
		if l.one != nil && b.bothHome() {
			out[i] = l.one.eval(b, side)
			l.store(b, side, &out[i], false)
			continue
		}
		encode(b, side, &l.x[l.held])
		l.rows[l.held] = i
		if l.held++; l.held == gammonnet.EvalBatchWidth {
			if err := l.flush(boards, side, out); err != nil {
				return err
			}
		}
	}
	return l.flush(boards, side, out)
}

func (l *leaves) flush(boards []board, side int, out []Probs) error {
	n := l.held
	if n == 0 {
		return nil
	}
	l.held = 0
	if err := l.pause(); err != nil {
		return err
	}
	if err := l.eval.EvaluateBatch(&l.x, n, &l.y); err != nil {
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

func (l *leaves) slot(b *board, side int) *cacheEntry {
	return &l.cache[((b.hash^uint64(side))*hashMix)>>(64-cacheBits)]
}

// store turns the on-roll player's vector *p into the root's view and keeps it.
func (l *leaves) store(b *board, side int, p *Probs, net bool) {
	if side == foe {
		*p = p.flip()
	}
	*l.slot(b, side) = cacheEntry{hash: b.hash, pips: b.pips, side: int8(side + 1), net: net, probs: *p}
}
