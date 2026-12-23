// SPDX-License-Identifier: MIT

package grebe

import (
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// The reduced search. Every chance node ranks each roll's children at 0 ply and
// searches only the best one deeper. The cube never changes the tree: it adds,
// beside each node's probabilities, one value per cube level its subtree can
// reach. Ported from Grebe's search_reduced.hpp and search_cube.hpp.

// maxCube is where the cube stops turning.
const maxCube = 64

// level is a cube state below the root: its value as a multiple of the root's
// cube, and its owner.
type level struct {
	mult  int
	owner int
}

// maxLevels bounds the levels of one node: each decision below the root at most
// doubles them, and the deepest search here is 2 ply plus the leaf's decision.
const maxLevels = 16

type levels struct {
	n int
	s [maxLevels]level
}

func (l *levels) add(x level) int {
	for i := range l.n {
		if l.s[i] == x {
			return i
		}
	}
	l.s[l.n] = x
	l.n++
	return l.n - 1
}

type values [maxLevels]float32

// problem is what one search values: the stakes, and whose cube decision its
// two root branches serve.
type problem struct {
	match     bool
	score     matchScore // the doubler's
	rootScore matchScore // the root player's, the same score seen by its side
	cube      int
	owner     int
	jacoby    bool
	x         float32
	doubler   int
	// leafDecision gives the player on roll at a leaf its cube decision there,
	// instead of valuing the leaf at no double.
	leafDecision bool

	crawford bool // the cube is dead: moves are ranked cubeless
	price    [2]crawfordKey
}

func (s *problem) mayDouble(l level, side int) bool {
	cube := s.cube * l.mult
	if cube >= maxCube || (l.owner != nobody && l.owner != side) {
		return false
	}
	if !s.match {
		return true
	}
	score := s.score
	if side != s.doubler {
		score = score.flip()
	}
	return !score.crawford && cube < score.my
}

// valueAt values the doubler's vector e at one cube level: money in units of
// the root's cube, match-winning chances at a score. Jacoby bears on a cube
// that has not turned.
func (s *problem) valueAt(e *Probs, l level) float32 {
	own := ownershipFor(l.owner, s.doubler)
	if s.match {
		return matchValue(e, s.x, s.score, s.cube*l.mult, own)
	}
	return float32(l.mult) * moneyValue(e, s.x, own, s.jacoby && l.mult == 1)
}

// cash is what the level is worth to the doubler when side doubles and the
// other side passes.
func (s *problem) cash(l level, side int) float32 {
	points := l.mult
	if s.match {
		points *= s.cube
	}
	if side != s.doubler {
		points = -points
	}
	if s.match {
		return s.score.after(points)
	}
	return float32(points)
}

func (s *problem) valueAll(e *Probs, want *levels, out *values) {
	for i := range want.n {
		out[i] = s.valueAt(e, want.s[i])
	}
}

// withDoubles extends want with the level each of side's doubles leads to;
// doubled[i] is its index, or −1 where side may not double.
func (s *problem) withDoubles(want *levels, side int, doubled *[maxLevels]int) levels {
	need := *want
	for i := range want.n {
		doubled[i] = -1
		if s.mayDouble(want.s[i], side) {
			doubled[i] = need.add(level{want.s[i].mult * 2, 1 - side})
		}
	}
	return need
}

// decide takes side's cube decision on each wanted level: the better, for side,
// of no double and of the double as the other side answers it.
func (s *problem) decide(side int, want *levels, doubled *[maxLevels]int, after, out *values) {
	for i := range want.n {
		out[i] = after[i]
		if doubled[i] < 0 {
			continue
		}
		take, cash := after[doubled[i]], s.cash(want.s[i], side)
		if side == s.doubler {
			out[i] = max(out[i], min(take, cash))
		} else {
			out[i] = min(out[i], max(take, cash))
		}
	}
}

// view turns a vector in the root's view into the doubler's.
func (s *problem) view(p *Probs) Probs {
	if s.doubler == root {
		return *p
	}
	return p.flip()
}

// leafValues values a leaf, side to roll there.
func (s *problem) leafValues(p *Probs, side int, want *levels, out *values) {
	e := s.view(p)
	if !s.leafDecision {
		s.valueAll(&e, want, out)
		return
	}
	var doubled [maxLevels]int
	var after values
	need := s.withDoubles(want, side, &doubled)
	s.valueAll(&e, &need, &after)
	s.decide(side, want, &doubled, &after, out)
}

// key is what side maximises when it picks a move: its cubeful equity at the
// root's cube as it stands.
func (s *problem) key(p *Probs, side int, lo, hi float32) float32 {
	e := *p
	if side != root {
		e = p.flip()
	}
	if s.crawford {
		return s.price[side].of(&e)
	}
	own := ownershipFor(s.owner, side)
	if !s.match {
		return moneyValue(&e, s.x, own, false)
	}
	score := s.rootScore
	if side != root {
		score = score.flip()
	}
	return normalised(matchValue(&e, s.x, score, s.cube, own), lo, hi)
}

// frame is one depth's scratch.
type frame struct {
	boards []board
	probs  []Probs
	// What each roll gives, summed once all are in.
	rollProbs  [rolls]Probs
	rollValues [rolls]values
}

// searcher runs the searches of one Evaluator, or helps with them.
type searcher struct {
	leaves
	gen    generator
	frames [3]frame

	cores      *gammonnet.Cores // nil: no fork
	background bool
	lent       time.Duration
}

const rolls = 21

// chance averages the 21 rolls of side at b: the probabilities in the root's
// view and the wanted levels' values in the doubler's. The sums run in roll
// order in float32, as the reference's do. The children of all rolls are
// evaluated together, which fills the network's batches; a leaf's value does
// not depend on the batch it is in.
func (g *searcher) chance(s *problem, b *board, side, depth int, want *levels, out *values) (Probs, error) {
	f := &g.frames[depth]
	f.boards = f.boards[:0]
	var from [rolls + 1]int
	r := 0
	for d1 := 1; d1 <= 6; d1++ {
		for d2 := d1; d2 <= 6; d2++ {
			f.boards = g.gen.successors(b, side, d1, d2, f.boards)
			r++
			from[r] = len(f.boards)
		}
	}
	if len(f.probs) < len(f.boards) {
		f.probs = make([]Probs, 2*len(f.boards))
	}
	if err := g.evaluate(f.boards, 1-side, f.probs); err != nil {
		return Probs{}, err
	}

	var lo, hi float32
	if s.match {
		score := s.rootScore
		if side != root {
			score = score.flip()
		}
		lo, hi = score.anchors(s.cube)
	}

	one := func(w *searcher, r int) error {
		if err := w.pause(); err != nil {
			return err
		}
		best := from[r]
		if from[r+1] > best+1 {
			top := s.key(&f.probs[best], side, lo, hi)
			for i := best + 1; i < from[r+1]; i++ {
				if k := s.key(&f.probs[i], side, lo, hi); k > top {
					best, top = i, k
				}
			}
		}
		p, v := &f.rollProbs[r], &f.rollValues[r]
		*p = f.probs[best]
		if depth == 1 {
			s.leafValues(p, 1-side, want, v)
			return nil
		}
		child := f.boards[best]
		var err error
		*p, err = w.node(s, &child, p, 1-side, depth-1, want, v)
		return err
	}
	if depth == 1 {
		// A roll costs less than handing it out.
		for r := range rolls {
			if err := one(g, r); err != nil {
				return Probs{}, err
			}
		}
	} else if err := g.fork(rolls, one); err != nil {
		return Probs{}, err
	}

	var sum Probs
	var total values
	r = 0
	for d1 := 1; d1 <= 6; d1++ {
		for d2 := d1; d2 <= 6; d2++ {
			weight := float32(2)
			if d1 == d2 {
				weight = 1
			}
			for k := range sum {
				sum[k] += float32(f.rollProbs[r][k] * weight)
			}
			for k := range want.n {
				total[k] += float32(f.rollValues[r][k] * weight)
			}
			r++
		}
	}
	const inv = float32(1) / 36
	for k := range sum {
		sum[k] *= inv
	}
	for k := range want.n {
		out[k] = total[k] * inv
	}
	return sum, nil
}

// node values a position below the root, side to roll, side's cube decision
// included. leaf is the position's own 0-ply vector, which a finished game
// keeps.
func (g *searcher) node(s *problem, b *board, leaf *Probs, side, depth int, want *levels, out *values) (Probs, error) {
	if b.winner() >= 0 {
		e := s.view(leaf)
		s.valueAll(&e, want, out)
		return *leaf, nil
	}
	var doubled [maxLevels]int
	var after values
	need := s.withDoubles(want, side, &doubled)
	p, err := g.chance(s, b, side, depth, &need, &after)
	if err != nil {
		return Probs{}, err
	}
	s.decide(side, want, &doubled, &after, out)
	return p, nil
}

// outcome is a searched position: its probabilities in the root's view, and the
// doubler's value with the cube as it stands and after a double and a take.
// Without the right to double the two are one.
type outcome struct {
	probs            Probs
	noDouble, double float32
	canDouble        bool
}

// search runs the problem from b, the doubler to roll. The doubler's own
// decision at b is the caller's.
func (g *searcher) search(s *problem, b *board, depth int) (outcome, error) {
	var want levels
	want.add(level{1, s.owner})
	can := s.mayDouble(want.s[0], s.doubler)
	if can {
		want.add(level{2, 1 - s.doubler})
	}

	var o outcome
	var v values
	if depth > 0 && b.winner() < 0 {
		p, err := g.chance(s, b, s.doubler, depth, &want, &v)
		if err != nil {
			return outcome{}, err
		}
		o.probs = p
	} else {
		var p [1]Probs
		if err := g.evaluate([]board{*b}, s.doubler, p[:]); err != nil {
			return outcome{}, err
		}
		o.probs = p[0]
		e := s.view(&o.probs)
		s.valueAll(&e, &want, &v)
	}
	o.noDouble, o.double, o.canDouble = v[0], v[0], can
	if can {
		o.double = v[1]
	}
	return o, nil
}
