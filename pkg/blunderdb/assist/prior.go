package assist

import (
	"math"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	gnboard "github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// The prior on the plays, flat enough to keep the blunders: the campaign's
// guard-rail (chantier S3) refused a sharper one, which rewrote them.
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
}

func newPlayCache() *playCache {
	return &playCache{recent: map[rollKey]*playsOf{}, generators: sync.Pool{New: func() any { return newGenerator() }}}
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
func (p *playsOf) priced(searcher *gammonnet.Searcher, b *board, s side, roll int) []float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prior == nil {
		p.prior = priorOf(searcher, b.seenBy(s), s, roll, p.boards)
	}
	return p.prior
}

// priorOf is even where the engine has nothing to say: a dance, a finished game.
func priorOf(searcher *gammonnet.Searcher, from board, s side, roll int, boards []board) []float64 {
	out := make([]float64, len(boards))
	pos := domain.Position{Board: from.domain(), PlayerOnRoll: domain.Black, DecisionType: domain.CheckerAction,
		Dice: rolls[roll], Cube: domain.Cube{Owner: domain.None}, Score: [2]int{priorAway, priorAway}}
	plays, err := gammonnet.PlayEquities(searcher, &pos, nil)
	if err != nil || len(plays) == 0 {
		return out
	}
	best, sum := math.Inf(-1), 0.0
	for _, p := range plays {
		best = max(best, p.Equity)
	}
	weights := make(map[gnboard.Position]float64, len(plays))
	for _, p := range plays {
		w := math.Exp(-(best - p.Equity) / priorHeat)
		weights[p.Result] = w
		sum += w
	}
	for i := range boards {
		mine := boards[i].seenBy(s)
		out[i] = math.Log((1-priorEven)*weights[mine.gammonnet()]/sum + priorEven/float64(len(plays)))
	}
	return out
}

// gammonnet is the position s leaves, seen by s, the opponent to play.
func (b *board) gammonnet() (out gnboard.Position) {
	for i := range out.Points {
		out.Points[i] = b[bands-i]
	}
	out.Bar = [2]uint8{gnboard.White: uint8(b[whiteBar]), gnboard.Black: uint8(-b[blackBar])}
	out.Off = [2]uint8{gnboard.White: uint8(b[whiteOff]), gnboard.Black: uint8(b[blackOff])}
	out.Turn = gnboard.White
	return out
}
