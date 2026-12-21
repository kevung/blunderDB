package assist

import (
	"cmp"
	"container/heap"
	"context"
	"fmt"
	"math"
	"runtime/debug"
	"slices"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

const (
	// beamWidth is how many boards survive each event.
	beamWidth = 64
	// beamMissed is how many missed rolls each of them may have had just before it.
	beamMissed = 3
	// openingDouble is how unlikely a double read on an opening roll is: the rules forbid it.
	openingDouble = 1e-3
	// missedUnseen is the chance of a missed roll where the video was not read for
	// at least pairMS: the trace says nothing for or against.
	missedUnseen = 0.5
	// slack covers the rounding of the bounds that spare the decoder a play.
	slack = 1e-6
	// taskRound is how many tasks run between two looks at the threshold.
	taskRound = 128
	// missedRound is taskRound for the missed rolls.
	missedRound = 16
)

// params are what the campaign counted or fitted, with version 0 of the networks.
type params struct {
	// persistent is the chance that a place is misread for a whole stay.
	persistent float64
	// pointHeat and barHeat temper the reader; floor is the share kept for every content.
	pointHeat, barHeat, floor float64
	// falseEvent is the chance that an event is no roll, missed and missedOpening
	// that a roll has no event, newGame that a game starts before an event.
	falseEvent, missed, missedOpening, newGame float64
}

// counted is what a match the campaign never saw is decoded with.
var counted = params{
	persistent: 0.0346093340325118, pointHeat: 1.5, barHeat: 1.5, floor: 0.03,
	falseEvent: 179. / 789, missed: 84. / 636, missedOpening: 6. / 18, newGame: 15. / 789,
}

// kind is what a step of a path is.
type kind uint8

const (
	// rolled is a roll seen as an event, and its play.
	rolled kind = iota
	// missed is a roll without an event, and its play.
	missed
	// newGame is the board set up again.
	newGame
)

// step is one thing that happened: at event, or just before it when missed or a
// new game. board is what it leaves; for a new game, side has the first roll.
type step struct {
	event int
	kind  kind
	board board
	roll  int8
	side  side
}

type node struct {
	before *node
	step   step
	// stay is what the pictures held before the step.
	stay stay
}

// hypothesis is a board the beam holds, side to play.
type hypothesis struct {
	score float64
	board board
	side  side
	last  *node
	stay  stay
}

// decoder finds what was played from the rolls and the boards at rest. Decoding from
// a corrected board is close to decoding the whole match under that correction, not
// the same: how long each place had held its content before the Anchor is lost, as
// in the reference, so a misreading that began earlier is paid for again.
type decoder struct {
	params
	dice  [][nRolls]float64
	rests *persistence
	// shown says a picture at rest goes before the event; gap that the video was
	// not read for a while before it, stale that this came after the picture.
	shown, gap, stale []bool
	cache             *playCache
	prior             bool
	each              EachFunc
	// slack is how far under the threshold a play is still tried.
	slack float64
}

// look is a hypothesis about what happened before an event: the board it starts
// from and those the picture at rest may have shown instead.
type look struct {
	*hypothesis
	held []board
	// seen is its score once the picture is counted, after the stay of the board it
	// ends on then.
	seen  float64
	after stay
}

// found is the best way to one board with one side to play.
type found struct {
	score float64
	// ranked is its score once the next picture is counted.
	ranked float64
	board  board
	side   side
	holds  holding
	from   *look
	roll   int8
	play   order
	first  order
}

// order is the place of a candidate in the reference's loops: between equal
// scores, the first one wins.
type order struct{ look, play int }

func (a order) compare(b order) int {
	return cmp.Or(cmp.Compare(a.look, b.look), cmp.Compare(a.play, b.play))
}

type foundKey struct {
	board board
	side  side
}

// task is a roll to play from a look, or, with roll negative, the missed rolls of
// one. bound is over the score of any board it has not offered yet.
type task struct {
	bound float64
	look  int
	roll  int
}

// taskQueue is a heap, the most promising task first.
type taskQueue []task

func (q taskQueue) Len() int      { return len(q) }
func (q taskQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q taskQueue) Less(i, j int) bool {
	a, b := &q[i], &q[j]
	if a.bound != b.bound {
		return a.bound > b.bound
	}
	return a.look < b.look || a.look == b.look && a.roll < b.roll
}
func (q *taskQueue) Push(x any) { *q = append(*q, x.(task)) }
func (q *taskQueue) Pop() any {
	last := (*q)[len(*q)-1]
	*q = (*q)[:len(*q)-1]
	return last
}

// take removes the first tasks that may still reach the threshold, at most n.
func (q *taskQueue) take(n int, threshold float64) (out []task) {
	for len(*q) > 0 && len(out) < n && (*q)[0].bound >= threshold {
		out = append(out, heap.Pop(q).(task))
	}
	return out
}

// startAt is a hypothesis at the start of a decoding before event i.
func startAt(i int, b board, s side) *hypothesis {
	h := &hypothesis{board: b, side: s}
	h.stay.holds = holdingOf(&b)
	for p := range h.stay.since {
		h.stay.since[p] = int32(i)
	}
	return h
}

// decoding is a decoder on its way through the events.
type decoding struct {
	*decoder
	// i is the event to come; noNewGame forbids a new game before it.
	i         int
	beam      []*hypothesis
	noNewGame bool
	// last is the last step every hypothesis shares.
	last *node
}

// more is the next steps no later event can change, every hypothesis sharing them;
// done says that they are the last.
func (g *decoding) more(ctx context.Context) (steps []*node, done bool, err error) {
	for ; g.i < len(g.dice); g.i++ {
		if len(steps) > 0 {
			return steps, false, nil
		}
		if g.beam, err = g.advance(ctx, g.i, g.beam, g.noNewGame); err != nil {
			return nil, false, err
		}
		g.noNewGame = false
		steps, g.last = agreed(g.beam, g.last)
	}
	return append(steps, stepsAfter(bestOf(g.beam).last, g.last)...), true, nil
}

// run decodes the events from i0 on; settled receives the steps in order, as soon as
// they are certain, and stops the decoding by returning false.
func (d *decoder) run(ctx context.Context, i0 int, beam []*hypothesis, noNewGame bool, settled func([]*node) bool) error {
	g := decoding{decoder: d, i: i0, beam: beam, noNewGame: noNewGame}
	for {
		steps, done, err := g.more(ctx)
		if err != nil {
			return err
		}
		if !settled(steps) || done {
			return nil
		}
	}
}

func bestOf(beam []*hypothesis) *hypothesis {
	best := beam[0]
	for _, h := range beam[1:] {
		if h.score > best.score {
			best = h
		}
	}
	return best
}

func stepsAfter(n, last *node) (out []*node) {
	for ; n != last; n = n.before {
		out = append(out, n)
	}
	slices.Reverse(out)
	return out
}

// agreed is the steps after last every hypothesis shares, and the last of them.
func agreed(beam []*hypothesis, last *node) ([]*node, *node) {
	var shared []*node
	for i, h := range beam {
		var chain []*node
		for n := h.last; n != last; n = n.before {
			chain = append(chain, n)
		}
		slices.Reverse(chain)
		if i == 0 {
			shared = chain
			continue
		}
		n := 0
		for n < min(len(shared), len(chain)) && shared[n] == chain[n] {
			n++
		}
		if shared = shared[:n]; n == 0 {
			return nil, last
		}
	}
	if len(shared) == 0 {
		return nil, last
	}
	return shared, shared[len(shared)-1]
}

// moment is the work on one event.
type moment struct {
	*decoder
	i     int
	looks []*look
	found map[foundKey]*found
	// rolls wait to be played; missing, dearer by far, until those have raised the
	// threshold.
	rolls, missing taskQueue
	// boards are the values of found.
	boards []*found
	// threshold is the score of the last board the beam would keep now. A better
	// way to a board may rank it lower, the next picture seeing another stay: the
	// threshold can fall, and a task come back.
	threshold float64
	ranks     []float64
	// most is the most the next picture adds to each content, whatever the stay.
	most   places31
	ranked bool
	// next is the most an event adds to a score.
	next float64
}

// advance takes the beam past event i.
func (d *decoder) advance(ctx context.Context, i int, beam []*hypothesis, noNewGame bool) ([]*hypothesis, error) {
	m := &moment{decoder: d, i: i, found: map[foundKey]*found{}, threshold: math.Inf(-1),
		ranked: i+1 < len(d.dice) && d.shown[i+1]}
	m.prepare(beam)
	stays := 0.0
	if !noNewGame {
		stays = math.Log(1 - d.newGame)
	}
	for _, h := range beam {
		at := *h
		at.score += stays
		m.looks = append(m.looks, &look{hypothesis: &at, held: []board{h.board}})
	}
	if !noNewGame {
		best := bestOf(beam)
		for _, s := range [2]side{player1, player2} {
			h := &hypothesis{score: best.score + math.Log(d.newGame), board: openingBoard, side: s, stay: best.stay,
				last: &node{best.last, step{event: i, kind: newGame, board: openingBoard, side: s}, best.stay}}
			m.looks = append(m.looks, &look{hypothesis: h, held: []board{best.board, openingBoard}})
		}
	}
	first := len(m.looks)
	m.looks = append(m.looks, make([]*look, first*beamMissed)...)
	m.next = max(math.Log(d.falseEvent), math.Log(1-d.falseEvent)+slices.Max(d.dice[i][:]))
	missing := math.Log(max(d.missed, d.missedOpening, missedUnseen)) + math.Log(2./36) + math.Log(36./30) + m.next
	for at, l := range m.looks[:first] {
		heap.Push(&m.missing, task{bound: l.score + missing, look: at, roll: -1})
		m.see(at)
	}
	if err := m.work(ctx, first); err != nil {
		return nil, err
	}
	d.rests.forget(i)
	return m.keep(), nil
}

// prepare makes the scores every stay of this event can be asked for.
func (m *moment) prepare(beam []*hypothesis) {
	since := map[int]bool{m.i: true, m.i + 1: true}
	for _, h := range beam {
		for _, s := range h.stay.since {
			since[int(s)] = true
		}
	}
	for s := range since {
		for j := m.i; j <= m.i+2; j++ {
			m.rests.prepare(j, s)
		}
	}
	if !m.ranked {
		return
	}
	for place := range m.most {
		for c := range m.most[place] {
			most := math.Inf(-1)
			for s := range since {
				most = max(most, m.rests.scored[m.i+2][s][place][c]-m.rests.scored[m.i+1][s][place][c])
			}
			m.most[place][c] = most
		}
	}
}

func (b *places31) of(h *holding) (sum float64) {
	for place, c := range h {
		sum += b[place][c]
	}
	return sum
}

// see counts the picture before the event under look at, then offers that the
// event is no roll and queues the rolls it may be.
func (m *moment) see(at int) {
	l := m.looks[at]
	best := math.Inf(-1)
	var as stay
	for i := range l.held {
		h := holdingOf(&l.held[i])
		s := l.stay.on(&h, m.i)
		if adds := m.rests.shown(m.i, &s); adds > best {
			best, as = adds, s
		}
	}
	ends := holdingOf(&l.held[len(l.held)-1])
	l.after = as.on(&ends, m.i+1)
	l.seen = l.score + best
	m.offer(found{score: l.seen + math.Log(m.falseEvent), board: l.board, side: l.side, holds: ends, from: l, roll: -1, play: order{at, 0}})
	for roll := range rolls {
		if p := m.rollScore(l, roll); !math.IsInf(p, -1) {
			heap.Push(&m.rolls, task{bound: p, look: at, roll: roll})
		}
	}
}

func (m *moment) rollScore(l *look, roll int) float64 {
	lp := m.dice[m.i][roll]
	missed := math.Log(m.missedHere(false))
	if l.board == openingBoard {
		missed = math.Log(m.missedHere(true))
		if rolls[roll][0] == rolls[roll][1] {
			lp += math.Log(openingDouble)
		}
	}
	return l.seen + math.Log(1-m.falseEvent) + math.Log(1-math.Exp(missed)) + lp
}

func (m *moment) missedHere(opening bool) float64 {
	switch {
	case m.gap[m.i]:
		return missedUnseen
	case opening:
		return m.missedOpening
	}
	return m.missed
}

// offer keeps the best way to a board, and where the first one came.
func (m *moment) offer(f found) {
	f.first = f.play
	k := foundKey{f.board, f.side}
	o := m.found[k]
	switch {
	case o == nil:
		o = new(found)
		*o = f
		m.found[k] = o
		m.boards = append(m.boards, o)
	case f.score > o.score || f.score == o.score && f.play.compare(o.play) < 0:
		if o.first.compare(f.first) < 0 {
			f.first = o.first
		}
		*o = f
	default:
		if f.first.compare(o.first) < 0 {
			o.first = f.first
		}
		return
	}
	if o.ranked = o.score; m.ranked {
		s := o.from.after.on(&o.holds, m.i+1)
		o.ranked += m.rests.shown(m.i+1, &s)
	}
}

// work runs the tasks, the most promising first, until none can reach the beam:
// the plays it spares are those the beam would have dropped.
func (m *moment) work(ctx context.Context, first int) error {
	for {
		m.raise()
		round := m.rolls.take(taskRound, m.threshold-m.slack)
		if len(round) == 0 {
			round = m.missing.take(missedRound, m.threshold-m.slack)
		}
		n := len(round)
		if n == 0 {
			return nil
		}
		plays, looks, left := make([][]found, n), make([][]*look, n), make([]float64, n)
		var crash atomic.Pointer[string]
		err := m.each(ctx, n, func(t int, searcher *gammonnet.Searcher) {
			// The unit runs on a goroutine of its own, where a panic ends the process.
			defer func() {
				if p := recover(); p != nil {
					said := fmt.Sprintf("%v\n%s", p, debug.Stack())
					crash.Store(&said)
				}
			}()
			if round[t].roll < 0 {
				looks[t], left[t] = m.missedBefore(round[t].look, searcher)
			} else {
				plays[t], left[t] = m.play(round[t], searcher)
			}
		})
		if said := crash.Load(); said != nil {
			panic(*said)
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		for t := range n {
			for _, f := range plays[t] {
				m.offer(f)
			}
			if !math.IsInf(left[t], -1) {
				again := task{bound: left[t], look: round[t].look, roll: round[t].roll}
				if again.roll < 0 {
					heap.Push(&m.missing, again)
				} else {
					heap.Push(&m.rolls, again)
				}
			}
			for k, l := range looks[t] {
				at := first + round[t].look*beamMissed + k
				m.looks[at] = l
				m.see(at)
			}
		}
	}
}

// raise sets the threshold from the boards found so far.
func (m *moment) raise() {
	if len(m.boards) < beamWidth {
		return
	}
	m.ranks = m.ranks[:0]
	for _, f := range m.boards {
		m.ranks = append(m.ranks, f.ranked)
	}
	m.threshold = kthLargest(m.ranks, beamWidth)
}

// kthLargest reorders v.
func kthLargest(v []float64, k int) float64 {
	for {
		pivot := v[len(v)/2]
		above, same := 0, 0
		for i, x := range v {
			if x >= pivot {
				v[i], v[above+same] = v[above+same], x
				if x > pivot {
					v[above], v[above+same] = x, v[above]
					above++
				} else {
					same++
				}
			}
		}
		switch {
		case k <= above:
			v = v[:above]
		case k <= above+same:
			return pivot
		default:
			v, k = v[above+same:], k-above-same
		}
	}
}

// play is every board the roll of t leaves that may reach the beam, and a bound on
// the score of the others.
func (m *moment) play(t task, searcher *gammonnet.Searcher) (out []found, left float64) {
	l := m.looks[t.look]
	p := m.cache.plays(&l.board, l.side, t.roll)
	out, left = make([]found, 0, len(p.boards)), math.Inf(-1)
	base, most := m.rollScore(l, t.roll), m.mostPrior(p)
	var prior []float64
	for k := range p.boards {
		f := found{score: base, board: p.boards[k], side: -l.side, from: l, roll: int8(t.roll), play: order{t.look, 1 + t.roll<<16 + k}}
		f.holds = holdingOf(&f.board)
		if bound := m.bound(&f) + most; bound < m.threshold-m.slack {
			left = max(left, bound)
			continue
		}
		if m.prior {
			if prior == nil {
				prior = p.priced(searcher, &l.board, l.side, t.roll)
			}
			f.score += prior[k]
			if bound := m.bound(&f); bound < m.threshold-m.slack {
				left = max(left, bound)
				continue
			}
		}
		out = append(out, f)
	}
	return out, left
}

// mostPrior is the most the prior adds to the score of one of p's boards.
func (m *moment) mostPrior(p *playsOf) float64 {
	if !m.prior {
		return 0
	}
	return math.Log(1 - priorEven + priorEven/float64(len(p.boards)))
}

// bound is over the score, next picture counted, of f's board reached by any way
// no better than f: what is under the threshold changes nothing in the beam.
func (m *moment) bound(f *found) float64 {
	if !m.ranked {
		return f.score
	}
	return f.score + m.most.of(&f.holds)
}

// missedBefore is the likeliest plays of a roll without an event, made after look
// at and before the event; none, and a bound on what they lead to, when that is
// under the threshold.
func (m *moment) missedBefore(at int, searcher *gammonnet.Searcher) (out []*look, left float64) {
	l := m.looks[at]
	type option struct {
		score float64
		board *board
		roll  int
		k     int
	}
	first := l.board == openingBoard
	cost := math.Log(m.missedHere(first))
	// The picture says which play was missed only when it was taken after it.
	pictured := m.shown[m.i] && !m.stale[m.i]
	var options [nRolls][]option
	var plays [nRolls]*playsOf
	var best [nRolls]float64
	left = math.Inf(-1)
	// unmoved is what the picture adds when it was taken before the missed roll.
	unmoved := math.Inf(-1)
	for i := range l.held {
		h := holdingOf(&l.held[i])
		s := l.stay.on(&h, m.i)
		unmoved = max(unmoved, m.rests.shown(m.i, &s))
	}
	for roll, r := range rolls {
		best[roll] = math.Inf(-1)
		base := math.Log(rollPrior[roll]) + cost
		if first {
			if r[0] == r[1] {
				continue
			}
			base = math.Log(rollPrior[roll]) + math.Log(36./30) + cost
		}
		p := m.cache.plays(&l.board, l.side, roll)
		plays[roll] = p
		options[roll] = make([]option, len(p.boards))
		most := m.mostPrior(p)
		for k := range p.boards {
			o := option{score: l.score + base, board: &p.boards[k], roll: roll, k: k}
			h := holdingOf(o.board)
			s := l.stay.on(&h, m.i)
			moved := m.rests.shown(m.i, &s)
			if pictured {
				best[roll] = max(best[roll], o.score+most+moved)
			} else {
				best[roll] = o.score + most
			}
			left = max(left, o.score+most+max(unmoved, moved)+m.next)
			options[roll][k] = o
		}
	}
	if left < m.threshold-m.slack {
		return nil, left
	}
	rank := func(o option) float64 {
		if !pictured {
			return o.score
		}
		h := holdingOf(o.board)
		s := l.stay.on(&h, m.i)
		return o.score + m.rests.shown(m.i, &s)
	}
	type kept struct {
		option
		rank float64
	}
	var top []kept
	byBest := make([]int, nRolls)
	for roll := range byBest {
		byBest[roll] = roll
	}
	slices.SortStableFunc(byBest, func(a, b int) int { return cmp.Compare(best[b], best[a]) })
	for _, roll := range byBest {
		if plays[roll] == nil || len(top) == beamMissed && best[roll] < top[beamMissed-1].rank-m.slack {
			break
		}
		var prior []float64
		if m.prior {
			prior = plays[roll].priced(searcher, &l.board, l.side, roll)
		}
		for k, o := range options[roll] {
			if prior != nil {
				o.score += prior[k]
			}
			top = append(top, kept{o, rank(o)})
		}
		slices.SortFunc(top, func(a, b kept) int {
			return cmp.Or(cmp.Compare(b.rank, a.rank), cmp.Compare(a.roll, b.roll), cmp.Compare(a.k, b.k))
		})
		top = top[:min(len(top), beamMissed)]
	}
	out = make([]*look, len(top))
	for i, o := range top {
		h := &hypothesis{score: o.score, board: *o.board, side: -l.side, stay: l.stay,
			last: &node{l.last, step{event: m.i, kind: missed, board: *o.board, roll: int8(o.roll), side: l.side}, l.stay}}
		out[i] = &look{hypothesis: h, held: append(slices.Clone(l.held), *o.board)}
	}
	return out, math.Inf(-1)
}

// keep is the beam after the event: the boards that score best once the next
// picture is counted, which is then taken back.
func (m *moment) keep() []*hypothesis {
	all := make([]*found, 0, len(m.boards))
	for _, f := range m.boards {
		if f.ranked >= m.threshold {
			all = append(all, f)
		}
	}
	slices.SortFunc(all, func(a, b *found) int {
		return cmp.Or(cmp.Compare(b.ranked, a.ranked), a.first.compare(b.first))
	})
	out := make([]*hypothesis, 0, beamWidth)
	for _, f := range all[:min(len(all), beamWidth)] {
		h := &hypothesis{score: f.score, board: f.board, side: f.side, last: f.from.last, stay: f.from.after.on(&f.holds, m.i+1)}
		if f.roll >= 0 {
			h.last = &node{f.from.last, step{event: m.i, kind: rolled, board: f.board, roll: f.roll, side: f.from.side}, f.from.after}
		}
		out = append(out, h)
	}
	return out
}
