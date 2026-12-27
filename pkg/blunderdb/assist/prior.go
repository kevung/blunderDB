package assist

import (
	"fmt"
	"math"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/grebe"
)

// The prior on the plays, flat enough to keep the blunders: the campaign's
// guard-rail (chantier S3) refused a sharper one, which rewrote them. It was set
// on gammonNet's equities, not on those it now reads.
const (
	// priorHeat is the equity, in points of the cube, that divides a play's weight by e.
	priorHeat = 0.5
	// priorEven is the share of the prior spread evenly over the legal plays.
	priorEven = 0.5
	// priorAway is the score the plays are valued at: the decoder does not know the real one.
	priorAway = 9
)

// cachedRolls bounds each half of a playCache: about 60 Mo in all.
const cachedRolls = 40000

// playsOf is what a roll can leave, and once priced the log-prior of each board.
type playsOf struct {
	boards []board
	mu     sync.Mutex
	prior  []float64
}

type rollKey struct {
	board board
	side  side
	roll  uint8
}

// playCache keeps the boards a roll leaves and their prior, which cost more than
// all the rest of a decoding. It holds nothing a computation would not give again.
type playCache struct {
	mu          sync.Mutex
	recent, old map[rollKey]*playsOf
	generators  sync.Pool
	values      valuer
}

func newPlayCache() *playCache {
	return &playCache{recent: map[rollKey]*playsOf{}, generators: sync.Pool{New: func() any { return newGenerator() }}, values: grebeValues}
}

func (c *playCache) plays(b *board, s side, roll int) *playsOf {
	k := rollKey{*b, s, uint8(roll)}
	c.mu.Lock()
	p := c.recent[k]
	if p == nil {
		if p = c.old[k]; p != nil {
			c.keep(k, p)
		}
	}
	c.mu.Unlock()
	if p != nil {
		return p
	}
	g := c.generators.Get().(*generator)
	from := b.seenBy(s)
	p = &playsOf{boards: g.boards(&from, rolls[roll])}
	c.generators.Put(g)
	if s == player2 {
		for i := range p.boards {
			p.boards[i] = p.boards[i].seenBy(s)
		}
	}
	c.mu.Lock()
	c.keep(k, p)
	c.mu.Unlock()
	return p
}

func (c *playCache) keep(k rollKey, p *playsOf) {
	if len(c.recent) >= cachedRolls {
		c.old, c.recent = c.recent, make(map[rollKey]*playsOf, cachedRolls)
	}
	c.recent[k] = p
}

// priced is the log-prior of each of p's boards, played by s from b.
func (c *playCache) priced(p *playsOf, b *board, s side, roll int) []float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prior == nil {
		p.prior = priorOf(c.values, b, s, roll, p.boards)
	}
	return p.prior
}

// valuer is what an engine makes of the plays of a roll: the equity to s, on roll
// at from, of leaving each of boards; none where it has nothing to say.
type valuer func(from *board, s side, roll int, boards []board) []float32

// priorOf is even where the engine has nothing to say: a finished game.
func priorOf(values valuer, from *board, s side, roll int, boards []board) []float64 {
	out := make([]float64, len(boards))
	equities := values(from, s, roll, boards)
	if len(equities) == 0 {
		return out
	}
	best, sum := math.Inf(-1), 0.0
	for _, e := range equities {
		best = max(best, float64(e))
	}
	for i, e := range equities {
		out[i] = math.Exp(-(best - float64(e)) / priorHeat)
		sum += out[i]
	}
	for i, w := range out {
		out[i] = math.Log((1-priorEven)*w/sum + priorEven/float64(len(boards)))
	}
	return out
}

// priorVersion names the engine grebeValues asks and what priorOf makes of its
// equities: what a doubtModel must have been fitted with.
var priorVersion = fmt.Sprintf("%s heat %v even %v away %v", grebe.EngineVersion, priorHeat, priorEven, priorAway)

// evaluators are shared by the decodings of the process: each holds the leaves it
// has seen, and a unit of work borrows one.
var evaluators = sync.Pool{New: func() any {
	e, err := grebe.NewEvaluator()
	if err != nil {
		return err
	}
	return e
}}

// grebeValues are Grebe's equities at 0 ply: one evaluation a play, no search.
func grebeValues(from *board, s side, _ int, boards []board) []float32 {
	if from.over() {
		return nil
	}
	e, ok := evaluators.Get().(*grebe.Evaluator)
	if !ok {
		return nil
	}
	defer evaluators.Put(e)
	before, after := from.pips(s), make([]grebe.Pips, len(boards))
	for i := range boards {
		after[i] = boards[i].pips(s)
	}
	at := grebe.At(&before, grebe.Stakes{Match: true, Away: priorAway, OppAway: priorAway, Cube: 1, Owner: grebe.CubeCentred})
	out, err := e.PlayValues(&at, after, nil)
	if err != nil {
		return nil
	}
	return out
}

// pips is the board in s's numbering, as Grebe reads it.
func (b *board) pips(s side) (out grebe.Pips) {
	mine := b.seenBy(s)
	for i := range out {
		out[i] = -mine[i]
	}
	return out
}
