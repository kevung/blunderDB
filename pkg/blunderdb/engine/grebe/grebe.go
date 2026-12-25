// SPDX-License-Identifier: MIT

package grebe

import (
	"errors"
	"fmt"
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/neural"
)

// rootFilter is how many plays, ranked at 0 ply, are searched deeper.
const rootFilter = 8

// The cube's efficiency, by kind of decision (js/cubeEfficiency.mjs).
const (
	checkerEfficiency = 0.76
	cubeEfficiency    = 0.66
	bearoffEfficiency = 0.70
)

// cubePly is the depth of every cube decision.
const cubePly = 2

// maxCubeExponent bounds what is read as a cube at all: far past any game, and
// far below where a stake overflows.
const maxCubeExponent = 30

// ErrNotEvaluable marks a position the engine cannot value.
var ErrNotEvaluable = errors.New("grebe: position not evaluable")

// ErrOutOfRange is the ErrNotEvaluable of a sound position the engine's numbers
// do not reach: a match all but decided.
var ErrOutOfRange = fmt.Errorf("%w: out of range", ErrNotEvaluable)

// stakes is what the game is played for, seen by the player on roll.
type stakes struct {
	match  bool
	score  matchScore
	cube   int
	owner  int // root, foe or nobody
	jacoby bool
}

// Position is a position as the engine reads it: the board and the stakes in
// the view of the player on roll.
type Position struct {
	board  board
	stakes stakes
	// searched: no two-sided table answers it.
	searched bool
}

// Searched is p for a decision that must not fill a two-sided table: the search
// answers it whatever the bear-off. For whoever asks one position at many
// scores, each of which has a table of its own.
func (p Position) Searched() Position {
	p.searched = true
	return p
}

// SkipsTable reports whether p is searched where a two-sided table would have
// answered it, its cube decision or its plays: the numbers then differ from
// those of the same position asked without Searched.
func (p *Position) SkipsTable(cube bool) bool {
	return p.searched && p.board.twoSided() && (!cube || p.stakes.tabled())
}

// FromDomain converts a blunderDB position. A score the match equity table
// does not cover is refused, never valued as money (ADR-0016).
func FromDomain(p *domain.Position) (Position, error) {
	var out Position
	me := p.PlayerOnRoll
	if me != domain.Black && me != domain.White {
		return out, fmt.Errorf("%w: no player on roll (%d)", ErrNotEvaluable, me)
	}
	for i, pt := range p.Board.Points {
		if pt.Checkers == 0 {
			continue
		}
		if pt.Checkers < 0 || pt.Checkers > numCheckers || (pt.Color != domain.Black && pt.Color != domain.White) {
			return out, fmt.Errorf("%w: %d checkers of colour %d on point %d", ErrNotEvaluable, pt.Checkers, pt.Color, i)
		}
		bar := domain.BlackBar
		if pt.Color == domain.White {
			bar = domain.WhiteBar
		}
		if (i == domain.BlackBar || i == domain.WhiteBar) && i != bar {
			return out, fmt.Errorf("%w: colour %d on the other side's bar", ErrNotEvaluable, pt.Color)
		}
		// Black travels from 24 to 1 and enters from 25, as the root does here.
		pip, n := i, int8(pt.Checkers)
		if me == domain.White {
			pip = 25 - i
		}
		if pt.Color != me {
			n = -n
		}
		out.board.add(pip, n)
	}
	left := out.board.left
	if left[root] < 1 || left[foe] < 1 || left[root] > numCheckers || left[foe] > numCheckers {
		return out, fmt.Errorf("%w: %d and %d checkers in play", ErrNotEvaluable, left[root], left[foe])
	}

	s := &out.stakes
	s.owner = nobody
	switch p.Cube.Owner {
	case me:
		s.owner = root
	case 1 - me:
		s.owner = foe
	}
	if p.Cube.Value < 0 || p.Cube.Value > maxCubeExponent {
		return out, fmt.Errorf("%w: cube exponent %d", ErrNotEvaluable, p.Cube.Value)
	}
	// 64 decides every match maxAway allows.
	s.cube = min(1<<p.Cube.Value, maxCube)
	if p.IsMoney() {
		// Money equities are per unit of the cube, whatever it shows, and the
		// search stops doubling at maxCube: from there up, and one or two
		// doubles below, it would answer that a double changes nothing.
		s.cube = min(s.cube, 2)
		s.jacoby = p.HasJacoby != 0
		return out, nil
	}
	if p.Score[0] < 0 || p.Score[1] < 0 || p.Score[0] > maxAway || p.Score[1] > maxAway {
		return out, fmt.Errorf("%w: score %v", ErrNotEvaluable, p.Score)
	}
	// An away score of 1 is the Crawford game, 0 is one point away after it.
	s.match = true
	s.score = matchScore{
		my:       max(p.Score[me], 1),
		opp:      max(p.Score[1-me], 1),
		crawford: p.Score[0] == 1 || p.Score[1] == 1,
	}
	if !s.score.apart(s.cube) {
		return out, fmt.Errorf("%w: the match is all but decided at score %v", ErrOutOfRange, p.Score)
	}
	return out, nil
}

// Tier is how deep the plays are searched. The cube decision is the same at
// Quick and at Smart.
type Tier int

// Instant is the bare network, on plays and on the cube: one evaluation of each
// position at stake, no search and no two-sided table, which may take seconds
// to fill. For a first answer, never for one to keep: Tiers does not list it.
const Instant Tier = -1

const (
	// Quick searches a play 1 ply in contact and in the bear-off, 2 in a race.
	Quick Tier = iota
	// Smart searches every play 2 plies.
	Smart
)

// Tiers lists the tiers, from the fastest to the strongest.
func Tiers() []Tier { return []Tier{Quick, Smart} }

// Name is the tier's name.
func (t Tier) Name() string {
	switch t {
	case Instant:
		return "Instant"
	case Smart:
		return "Smart"
	}
	return "Quick"
}

func (p *Position) checkerPly(t Tier) int {
	switch t {
	case Instant:
		return 0
	case Smart:
		return 2
	}
	if p.board.contact() || p.board.home(root) || p.board.home(foe) {
		return 1
	}
	return 2
}

// problem sets up a search whose two branches serve doubler's cube decision.
func (s *stakes) problem(doubler int, x float32, leafDecision bool) *problem {
	q := &problem{
		match: s.match, score: s.score, rootScore: s.score, cube: s.cube, owner: s.owner,
		jacoby: s.jacoby, x: x, doubler: doubler, leafDecision: leafDecision,
		crawford: s.match && s.score.crawford,
	}
	if doubler != root {
		q.score = s.score.flip()
	}
	if q.crawford {
		q.price = [2]crawfordKey{newCrawfordKey(s.score, s.cube), newCrawfordKey(s.score.flip(), s.cube)}
	}
	return q
}

// scaled puts a match-winning chance of the player on roll on the scale
// blunderDB stores; money passes unchanged.
func (s *stakes) scaled(v float32) float32 {
	if !s.match {
		return v
	}
	lo, hi := s.score.anchors(s.cube)
	return normalised(v, lo, hi)
}

// Candidate is one legal play and its value to the player who makes it.
type Candidate struct {
	// Moves are the hops, in the mover's numbering, one per die played.
	Moves []Move
	// Probs are the mover's chances after the play.
	Probs Probs
	// CubelessEquity is Probs priced with the cube out of play, on the same
	// scale as CubefulEquity.
	CubelessEquity float32
	// CubefulEquity ranks the plays, on blunderDB's scale (ADR-0019).
	CubefulEquity float32
	// Ply is the depth the play was searched at; 0 for a play outside the
	// filter, whose equity does not compare with a deeper one.
	Ply int

	board board
}

// Verdict is the doubler's decision with the answer it meets.
type Verdict string

const (
	NoDouble   Verdict = "no-double"
	DoubleTake Verdict = "double-take"
	DoublePass Verdict = "double-pass"
	TooGood    Verdict = "too-good"
)

// CubeDecision is the cube decision of the player on roll, before the dice.
// The equities are on blunderDB's scale, per unit of the current cube.
type CubeDecision struct {
	Probs      Probs
	NoDouble   float32
	DoubleTake float32
	DoublePass float32
	Verdict    Verdict
	Ply        int
}

// Evaluator answers decisions one at a time. It holds scratch and a cache of
// leaves and is not for concurrent use; the network and the bear-off tables are
// shared between evaluators.
type Evaluator struct {
	searcher
	turn frame // Roll's
}

// NewEvaluator loads what the engine needs, once per process, and returns an
// evaluator.
func NewEvaluator() (*Evaluator, error) {
	s, err := loadShared()
	if err != nil {
		return nil, err
	}
	e := &Evaluator{}
	e.shared = s
	e.eval = neural.NewEvaluator(s.net)
	e.cache = newLeafCache(quickCacheBits)
	e.decision = &decision{}
	return e, nil
}

// SetCheckpoint has f called before every roll of a search, every network batch
// and every row of a bear-off table: a few milliseconds of work at most between
// two calls, but for the plan of those tables, about 20 ms once per process. f
// may block, which parks the decision without holding anything
// another evaluator waits for. Its error abandons the decision and is returned
// as it is; the evaluator stays usable, and nothing half-computed is kept. nil
// removes it.
func (e *Evaluator) SetCheckpoint(f func() error) { e.checkpoint = f }

// ErrIllegalPlay is what Checker returns for a play of `also` the roll does not
// allow.
var ErrIllegalPlay = errors.New("grebe: not a legal play")

// Checker is CheckerAt the Quick tier.
func (e *Evaluator) Checker(p *Position, d1, d2 int, also ...[]Move) ([]Candidate, error) {
	return e.CheckerAt(Quick, p, d1, d2, also...)
}

// CheckerAt ranks the legal plays of a roll, best first. At Instant every play
// has its 0-ply value, and all of them compare. Otherwise the plays the filter
// keeps come first, searched at the tier's depth; the others follow in the
// order of their 0-ply values. A play of `also`, given by its hops in the
// mover's numbering, is searched too when the filter drops it, and ranks with
// the kept ones. No legal play gives no candidate.
//
// The first Smart decision makes the evaluator hold 4 MB of leaves.
func (e *Evaluator) CheckerAt(t Tier, p *Position, d1, d2 int, also ...[]Move) ([]Candidate, error) {
	if t == Smart {
		e.cache.grow(smartCacheBits)
	}
	return e.rank(p, d1, d2, p.checkerPly(t), checkerEfficiency, also, t != Instant)
}

func (e *Evaluator) checker(p *Position, d1, d2, ply int, x float32, also [][]Move) ([]Candidate, error) {
	return e.rank(p, d1, d2, ply, x, also, true)
}

// rank is CheckerAt at a depth. exact lets the two-sided table answer the
// bear-offs it holds, whatever the depth.
func (e *Evaluator) rank(p *Position, d1, d2, ply int, x float32, also [][]Move, exact bool) ([]Candidate, error) {
	if d1 < 1 || d1 > 6 || d2 < 1 || d2 > 6 {
		return nil, fmt.Errorf("grebe: dice %d-%d", d1, d2)
	}
	e.failed.Store(nil)
	plays := rootPlays(&p.board, d1, d2)
	asked := make([][26]int8, len(also))
	for k, hops := range also {
		pips, ok := p.board.after(hops)
		if !ok || !slices.ContainsFunc(plays, func(r rootPlay) bool { return r.board.pips == pips }) {
			return nil, fmt.Errorf("%w: %v with %d-%d", ErrIllegalPlay, hops, d1, d2)
		}
		asked[k] = pips
	}
	if len(plays) == 0 {
		return nil, nil
	}
	return e.value(p, plays, asked, ply, x, exact)
}

// Dance is what CheckerAt would give for a roll without a legal play: the one
// candidate that leaves the board as it is, without a hop.
func (e *Evaluator) Dance(t Tier, p *Position) (Candidate, error) {
	if t == Smart {
		e.cache.grow(smartCacheBits)
	}
	e.failed.Store(nil)
	c, err := e.value(p, []rootPlay{{board: p.board}}, nil, p.checkerPly(t), checkerEfficiency, false)
	if err != nil {
		return Candidate{}, err
	}
	return c[0], nil
}

// value values plays, best first, those of asked searched whatever their rank.
func (e *Evaluator) value(p *Position, plays []rootPlay, asked [][26]int8, ply int, x float32, exact bool) ([]Candidate, error) {
	out := make([]Candidate, len(plays))
	boards := make([]board, len(plays))
	for i := range plays {
		out[i] = Candidate{Moves: plays[i].moves[:plays[i].n:plays[i].n], board: plays[i].board}
		boards[i] = plays[i].board
	}
	a, op, ok := 0, 0, false
	if exact && !p.searched {
		a, op, ok = e.two.locate(&p.board)
	}
	if ok {
		t, err := e.two.aim(a, op, &p.stakes, e.pause)
		if err != nil {
			return nil, err
		}
		for i := range out {
			a2, _, _ := e.two.locate(&boards[i])
			chance := 1.0
			if a2 != 0 {
				chance = 1 - t.chance(op, a2)
			}
			c := &out[i]
			c.Probs = Probs{win: float32(chance)}
			c.CubelessEquity = p.stakes.cubeless(&c.Probs)
			c.CubefulEquity = p.stakes.scaled(float32(t.afterPlay(a2, op)))
			c.Ply = ply
		}
		byEquity(out)
		return out, nil
	}

	// The plays are the opponent's positions before the roll, so the search
	// serves the opponent's cube decision there.
	s := p.stakes.problem(foe, x, true)
	probs := make([]Probs, len(plays))
	if err := e.evaluate(boards, foe, probs); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].set(&p.stakes, probs[i], p.stakes.atRoot(&probs[i], x), 0)
	}
	byEquity(out)
	if ply == 0 {
		return out, nil
	}

	kept := min(rootFilter, len(out))
	for _, pips := range asked {
		i := slices.IndexFunc(out, func(c Candidate) bool { return c.board.pips == pips })
		if i >= kept {
			c := out[i]
			out = slices.Insert(slices.Delete(out, i, i+1), kept, c)
			kept++
		}
	}
	err := e.fork(kept, func(w *searcher, i int) error {
		c := &out[i]
		o, err := w.search(s, &c.board, ply)
		if err == nil {
			c.set(&p.stakes, o.probs, p.stakes.afterReply(&o, x), ply)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	byEquity(out[:kept])
	return out, nil
}

// atRoot is the equity of the mover's vector with the cube priced once, on the
// vector itself.
func (s *stakes) atRoot(p *Probs, x float32) float32 {
	own := ownershipFor(s.owner, root)
	switch {
	case !s.match:
		return moneyValue(p, x, own, s.jacoby)
	case s.score.crawford:
		return s.scaled(deadMWC(p, s.score, s.cube))
	}
	return s.scaled(matchValue(p, x, s.score, s.cube, own))
}

// afterReply is the mover's equity of a searched play: the opponent takes its
// best cube action first. In the Crawford game there is none, and the averaged
// probabilities are priced once.
func (s *stakes) afterReply(o *outcome, x float32) float32 {
	if s.match && s.score.crawford {
		return s.atRoot(&o.probs, x)
	}
	best := o.noDouble
	if o.canDouble {
		pass := float32(1)
		if s.match {
			pass = s.score.flip().after(s.cube)
		}
		best = max(best, min(o.double, pass))
	}
	if !s.match {
		return -best
	}
	return s.scaled(1 - best)
}

// cubeless prices the mover's vector with the cube out of play.
func (s *stakes) cubeless(p *Probs) float32 {
	if !s.match {
		return p.cubeless()
	}
	return s.scaled(deadMWC(p, s.score, s.cube))
}

func (c *Candidate) set(s *stakes, p Probs, cubeful float32, ply int) {
	c.Probs, c.CubelessEquity, c.CubefulEquity, c.Ply = p, s.cubeless(&p), cubeful, ply
}

func byEquity(c []Candidate) {
	slices.SortStableFunc(c, func(a, b Candidate) int {
		switch {
		case a.CubefulEquity > b.CubefulEquity:
			return -1
		case a.CubefulEquity < b.CubefulEquity:
			return 1
		}
		return 0
	})
}

// after plays hops of the player on roll, a checker hitting only where it
// stops, and reports whether each finds a checker and an open point.
func (b *board) after(hops []Move) ([26]int8, bool) {
	n := *b
	for _, m := range hops {
		if m.From < 1 || m.From > rootBar || m.To < 0 || m.To >= m.From || n.pips[m.From] <= 0 {
			return n.pips, false
		}
		n.pips[m.From]--
		if m.To == 0 {
			continue
		}
		switch {
		case n.pips[m.To] < -1:
			return n.pips, false
		case n.pips[m.To] == -1:
			n.pips[m.To] = 0
			n.pips[foeBar]--
		}
		n.pips[m.To]++
	}
	return n.pips, true
}

// Cube answers the cube decision of the player on roll, the same at both tiers.
// It reports false when that player may not double: the Crawford game, or the
// opponent's cube. The decision then only says what the position is worth: the
// chances, and one value with the cube as it stands, NoDouble, which DoubleTake
// repeats so that no error is ever read there. It is valued as the plays are, so
// that it is their mean over the rolls.
func (e *Evaluator) Cube(p *Position) (CubeDecision, bool, error) {
	x, leafDecision := p.cubeModel()
	return e.cube(p, cubePly, x, leafDecision)
}

// cubeModel is the cube's efficiency before the roll, and whether the leaves
// take their own cube decision.
func (p *Position) cubeModel() (x float32, leafDecision bool) {
	switch {
	case !p.stakes.mayDouble():
		return checkerEfficiency, true
	case !p.board.contact() && (p.board.home(root) || p.board.home(foe)):
		// The reference keeps its earlier leaves in the bear-off.
		return bearoffEfficiency, false
	}
	return cubeEfficiency, true
}

// mayDouble reports whether the rules let the player on roll double.
func (s *stakes) mayDouble() bool {
	return s.owner != foe && (!s.match || !s.score.crawford)
}

func (e *Evaluator) cube(p *Position, ply int, x float32, leafDecision bool) (CubeDecision, bool, error) {
	st := &p.stakes
	e.failed.Store(nil)
	d := CubeDecision{DoublePass: 1, Ply: ply}

	a, op, ok := 0, 0, false
	if !p.searched && st.tabled() {
		a, op, ok = e.two.locate(&p.board)
	}
	if ok {
		t, err := e.two.aim(a, op, st, e.pause)
		if err != nil {
			return CubeDecision{}, false, err
		}
		noDouble, take := t.decision(a, op)
		d.Probs = Probs{win: float32(t.chance(a, op))}
		d.NoDouble, d.DoubleTake = st.scaled(float32(noDouble)), st.scaled(float32(take))
	} else {
		o, err := e.search(st.problem(root, x, leafDecision), &p.board, ply)
		if err != nil {
			return CubeDecision{}, false, err
		}
		d.Probs = o.probs
		d.NoDouble, d.DoubleTake = st.scaled(o.noDouble), st.scaled(o.double)
	}

	if !st.mayDouble() {
		d.DoubleTake, d.Verdict = d.NoDouble, NoDouble
		return d, false, nil
	}
	d.decide()
	return d, true, nil
}

// decide reads the verdict off the equities.
func (d *CubeDecision) decide() {
	switch {
	case min(d.DoubleTake, d.DoublePass) > d.NoDouble:
		d.Verdict = DoublePass
		if d.DoubleTake <= d.DoublePass {
			d.Verdict = DoubleTake
		}
	case d.DoubleTake > d.NoDouble:
		d.Verdict = TooGood
	default:
		d.Verdict = NoDouble
	}
}

// InstantCube is Cube at the Instant tier. The cube model alone doubles more
// freely than a search does.
func (e *Evaluator) InstantCube(p *Position) (CubeDecision, bool, error) {
	w, err := e.Worth(p, 0)
	if err != nil {
		return CubeDecision{}, false, err
	}
	st := &p.stakes
	d := CubeDecision{
		Probs: w.Probs, NoDouble: st.scaled(float32(w.NoDouble)), DoubleTake: st.scaled(float32(w.DoubleTake)),
		DoublePass: 1, Verdict: NoDouble,
	}
	if !st.mayDouble() {
		d.DoubleTake = d.NoDouble
		return d, false, nil
	}
	d.decide()
	return d, true, nil
}

// WouldPass reports whether the opponent, whom the play c leaves on roll at p,
// would pass a double there: the market is then lost. The cube model answers on
// the chances of c, without a search. ok is false where the player on roll has
// no cube to turn.
func (p *Position) WouldPass(c *Candidate) (pass, ok bool) {
	st := &p.stakes
	if !st.mayDouble() {
		return false, false
	}
	x, _ := (&Position{board: c.board, stakes: *st}).cubeModel()
	if !st.match {
		return 2*moneyValue(&c.Probs, x, theirs, false) > 1, true
	}
	return matchValue(&c.Probs, x, st.score, 2*st.cube, theirs) > st.score.after(st.cube), true
}

// UnderBeaver is d, a money decision, where the opponent may beaver: turn the
// doubled cube once more and keep it. He does exactly when the double is worth
// less than nothing to the doubler, and that worth then doubles: DoubleTake
// becomes his best answer other than a pass, and the verdict follows. A raccoon
// would only double the loss again.
func (d CubeDecision) UnderBeaver() CubeDecision {
	if d.DoubleTake < 0 {
		d.DoubleTake *= 2
		d.decide()
	}
	return d
}
