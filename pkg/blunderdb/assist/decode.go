package assist

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
)

// ErrNotOriented reports a trace whose pictures fit no sense of the board, or the
// mirror of the calibration: every play read from it would be wrong.
var ErrNotOriented = errors.New("assist: the calibration does not match the board seen at the start of the games")

// ErrBadBoard reports an Anchor whose board no game can reach.
var ErrBadBoard = errors.New("assist: the board to start from does not hold fifteen checkers a side")

// EachFunc runs unit for every i below n, side by side where it can, and returns
// once all are done, or ctx's error.
type EachFunc func(ctx context.Context, n int, unit func(i int)) error

// Options are the settings of a Decoder.
type Options struct {
	// NoPrior leaves the engine out: the pictures and the rules alone decide.
	NoPrior bool
	// Each lends the cores; nil runs on the caller's alone.
	Each EachFunc
}

// Decoder finds what was played in a video from its trace. It is for one
// goroutine; decoding again from another Anchor reuses what it worked out.
type Decoder struct {
	events []Event
	d      *decoder
}

// NewDecoder reads t: its rolls, its boards at rest, the sense it is seen in. It
// returns ctx's error as soon as ctx ends.
func NewDecoder(ctx context.Context, t *Trace, o Options) (*Decoder, error) {
	events, err := t.Events()
	if err != nil {
		return nil, err
	}
	rests, err := t.RestsOf(events)
	if err != nil {
		return nil, err
	}
	start, ok, err := t.Orient()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotOriented
	}
	each := o.Each
	if each == nil {
		each = oneByOne
	}
	d, err := newDecoder(ctx, &t.Dice, events, rests, start.View, counted, newPlayCache(), !o.NoPrior, each)
	if err != nil {
		return nil, err
	}
	return &Decoder{events, d}, nil
}

func oneByOne(ctx context.Context, n int, unit func(i int)) error {
	for i := 0; i < n && ctx.Err() == nil; i++ {
		unit(i)
	}
	return ctx.Err()
}

// OnCores runs the units on every core of c, a token held for each.
func OnCores(c *cores.Cores) EachFunc {
	return func(ctx context.Context, n int, unit func(i int)) error {
		var next atomic.Int64
		var workers sync.WaitGroup
		for range min(n, c.Cap()) {
			workers.Go(func() {
				if next.Load() >= int64(n) {
					return
				}
				defer c.Hold()()
				for i := int(next.Add(1)) - 1; i < n && ctx.Err() == nil; i = int(next.Add(1)) - 1 {
					unit(i)
				}
			})
		}
		workers.Wait()
		return ctx.Err()
	}
}

// Events are the rolls seen in the video, in order; the fields of a Play index them.
func (d *Decoder) Events() []Event { return d.events }

// RollChance is the chance of the likeliest roll of event e, from its dice alone.
func (d *Decoder) RollChance(e int) float64 { return math.Exp(slices.Max(d.d.dice[e][:])) }

// Anchor is the known state a decoding starts from.
type Anchor struct {
	// Event is the first one not yet played.
	Event int
	Board domain.Board
	// Side is the one to play; domain.None when a game starts there and the
	// opening roll is still to be seen.
	Side int
	// NewGame says that Board is the start of a game: none other starts before Event.
	NewGame bool
}

// PlayKind is what a Play is.
type PlayKind uint8

const (
	// PlaySeen is a roll seen as an event, and its play.
	PlaySeen PlayKind = iota
	// PlayMissed is a roll no event shows, played just before Event.
	PlayMissed
	// PlayNewGame is the board set up again before Event, Side to open.
	PlayNewGame
)

// Play is one thing the Decoder says was done.
type Play struct {
	Kind  PlayKind
	Event int
	Side  int
	// Dice is the roll, the smaller die first; none for a new game.
	Dice [2]int
	// Steps is the play; none for a dance or a new game.
	Steps []domain.CheckerStep
	// After is the board it leaves, its empty points of no colour.
	After domain.Board
	// Seen is the play the pictures and the dice alone would have chosen, of the roll
	// SeenDice, the smaller die first; nil when it is this one, when no prior was
	// used, or when they see no roll there. It has no steps for a dance.
	Seen     *domain.LegalPlay
	SeenDice [2]int
	// Changed says the prior made the play what it is: the pictures alone would have
	// chosen another, or a roll more or less before it, or after it when it is the last.
	Changed bool
	// LeftOut says that the pictures alone have something happen just before the play,
	// which the prior left out.
	LeftOut bool
	// Doubt is how sure the play is, and Wrong the chance that it is not the one
	// played, all that precedes it being right; both are zero for a new game.
	Doubt Doubt
	Wrong float64
}

// Decode finds the plays from a on. They are handed to settled in order, as soon as
// nothing later in the video can change them and what follows each is settled too;
// settled stops the decoding by returning false. Decode returns ctx's error as soon
// as ctx ends, and ErrBadBoard for a board that is none.
func (d *Decoder) Decode(ctx context.Context, a Anchor, settled func([]Play) bool) error {
	if !a.Board.Whole() {
		return ErrBadBoard
	}
	b := packed(a.Board)
	sides := []side{player1, player2}
	if a.Side != domain.None {
		sides = []side{sideOf(a.Side)}
	}
	var beam []*hypothesis
	for _, s := range sides {
		beam = append(beam, startAt(a.Event, b, s))
	}
	return d.d.settle(ctx, a.Event, beam, a.NewGame, func(steps []judged) bool {
		plays := make([]Play, len(steps))
		for i := range steps {
			plays[i] = d.play(&steps[i])
		}
		return settled(plays)
	})
}

func (d *Decoder) play(j *judged) Play {
	s, at, before := j.step, &j.at, j.at.board
	p := Play{Event: s.event, Side: s.side.color(), After: s.board.domain(), LeftOut: j.leftOut()}
	switch s.kind {
	case newGame:
		p.Kind = PlayNewGame
		return p
	case missed:
		p.Kind = PlayMissed
	}
	p.Dice = rolls[s.roll]
	seen, seenRoll, other := d.d.seenAlone(at, s, j.next)
	if a := j.seen; !other && a != nil && a.kind == s.kind && a.event == s.event && a.side == s.side {
		seen, seenRoll, other = a.board, a.roll, true
	}
	for _, legal := range legalFrom(before, p.Side, s.roll) {
		if packed(legal.Result.Board) == s.board {
			p.Steps = legal.Steps
		}
	}
	if other {
		p.SeenDice, p.Seen = rolls[seenRoll], &domain.LegalPlay{Result: domain.Position{Board: seen.domain()}}
		for _, legal := range legalFrom(before, p.Side, seenRoll) {
			if packed(legal.Result.Board) == seen {
				p.Seen = &legal
			}
		}
	}
	p.Changed = other || j.changed
	x := d.d.traitsOf(at, s, j.next, p.Changed)
	p.Doubt, p.Wrong = d.d.doubtOf(&x)
	return p
}

func legalFrom(b board, color int, roll int8) []domain.LegalPlay {
	return domain.LegalMoves(&domain.Position{Board: b.domain(), PlayerOnRoll: color, DecisionType: domain.CheckerAction, Dice: rolls[roll]})
}

// chances is the log-probability of each roll of the step s, played from b, before
// any play is weighed.
func (d *decoder) chances(s step, b *board) (out [nRolls]float64) {
	out = rollPrior
	for r := range out {
		out[r] = math.Log(out[r])
	}
	if s.kind == rolled {
		out = d.dice[s.event]
	}
	if *b == openingBoard {
		for r := range out {
			if rolls[r][0] == rolls[r][1] {
				out[r] += math.Log(openingDouble)
			}
		}
	}
	return out
}

// seenAlone is the roll and the board the pictures prefer among all those the side of
// s could have had after w, over the pictures taken while the board of s stood, until
// next was done. ok is false when they are those of s, when nothing but the pictures
// chose them, or when no picture shows that board.
func (d *decoder) seenAlone(w *walk, s step, next *node) (seen board, roll int8, ok bool) {
	if !d.prior {
		return seen, 0, false
	}
	from, to := s.event+1, len(d.dice)
	if next != nil {
		to = next.step.event + 1
	}
	if s.kind == missed && d.shown[s.event] && !d.stale[s.event] && d.prefers(s.event, w.stay, s.board, w.board) {
		from = s.event
	}
	if next != nil && next.step.kind != rolled && to > from && d.shown[to-1] && !d.prefers(to-1, w.stay, s.board, next.step.board) {
		to--
	}
	if from >= to || !slices.Contains(d.shown[from:to], true) {
		return seen, 0, false
	}
	scores := map[[2]int]*places31{}
	over := func(j, i int) *places31 {
		k := [2]int{j, i}
		if scores[k] == nil {
			scores[k] = d.rests.over(j, i)
		}
		return scores[k]
	}
	score := func(b *board) float64 {
		h := holdingOf(b)
		st := w.stay.on(&h, from)
		sum := 0.0
		for place, since := range st.since {
			i, c := int(since), st.holds[place]
			sum += over(to, i)[place][c] - over(from, i)[place][c]
		}
		return sum
	}
	chances := d.chances(s, &w.board)
	best := chances[s.roll] + score(&s.board)
	for r := range rolls {
		for _, b := range d.cache.plays(&w.board, s.side, r).boards {
			if at := chances[r] + score(&b); at > best+slack {
				best, seen, roll, ok = at, b, int8(r), true
			}
		}
	}
	return seen, roll, ok
}

// prefers says whether picture i, taken after st, shows a at least as well as b.
func (d *decoder) prefers(i int, st stay, a, b board) bool {
	score := func(b *board) float64 {
		h := holdingOf(b)
		at := st.on(&h, i)
		sum := 0.0
		for place, since := range at.since {
			c := at.holds[place]
			sum += d.rests.over(i+1, int(since))[place][c] - d.rests.over(i, int(since))[place][c]
		}
		return sum
	}
	return score(&a) >= score(&b)
}

func sideOf(color int) side {
	if color == domain.Black {
		return player1
	}
	return player2
}

// newDecoder weighs the events of a video and the boards at rest before them.
func newDecoder(ctx context.Context, c *DiceCache, events []Event, rests []*Reading, v View, p params, cache *playCache, prior bool, each EachFunc) (*decoder, error) {
	n := len(events)
	dice, err := c.rolls(ctx, events)
	if err != nil {
		return nil, err
	}
	stays, err := newPersistence(ctx, rests, v, p)
	if err != nil {
		return nil, err
	}
	d := &decoder{params: p, dice: dice, rests: stays,
		shown: make([]bool, n), gap: make([]bool, n), stale: make([]bool, n), cache: cache, prior: prior, each: each, slack: slack}
	for i := range events {
		d.shown[i] = rests[i] != nil
	}
	end := int64(0)
	unseen := c.Unseen()
	for i, e := range events {
		for len(unseen) > 0 && unseen[0].ToMS <= end {
			unseen = unseen[1:]
		}
		for _, s := range unseen {
			if s.FromMS >= e.T0 {
				break
			}
			if s.ToMS-s.FromMS >= pairMS {
				d.gap[i] = true
				d.stale[i] = d.stale[i] || rests[i] != nil && rests[i].MS <= s.FromMS
			}
		}
		end = e.T1
	}
	return d, nil
}
