// SPDX-License-Identifier: MIT

package grebe

import "fmt"

// What a rollout asks of the engine, one turn at a time. Values are native: money
// per unit of the cube as it stands, or the match-winning chance, to the player
// on roll. A rollout averages them and converts once, at the end.

// Stakes is what a game is played for, seen by the player on roll. Away scores
// are points to go, 1 for a player one point away; Crawford is the Crawford game
// itself.
type Stakes struct {
	Match         bool
	Away, OppAway int
	Crawford      bool
	Cube          int
	Owner         Owner
	Jacoby        bool // money only
}

// Owner is who holds the cube, seen by the player on roll.
type Owner int

const (
	CubeCentred Owner = nobody
	CubeMine    Owner = root
	CubeTheirs  Owner = foe
)

// Pips is a board in the mover's numbering: his checkers counted up, the
// opponent's down, 25 his bar, 0 the opponent's.
type Pips [26]int8

// At is the position with the player to whom pips is numbered on roll.
func At(pips *Pips, s Stakes) Position {
	p := Position{stakes: stakes{match: s.Match, cube: s.Cube, owner: int(s.Owner), jacoby: s.Jacoby}}
	if s.Match {
		p.stakes.score = matchScore{my: s.Away, opp: s.OppAway, crawford: s.Crawford}
	}
	for pip, n := range pips {
		if n != 0 {
			p.board.add(pip, n)
		}
	}
	return p
}

// Worth is a position before the roll: its chances, and its native value with the
// cube as it stands, doubled and taken, and doubled and passed.
type Worth struct {
	Probs                            Probs
	NoDouble, DoubleTake, DoublePass float64
}

func (s *stakes) cashed() float64 {
	if s.match {
		return float64(s.score.after(s.cube))
	}
	return 1
}

// Exact is the worth of a bear-off of the two-sided class, and false outside it.
func (e *Evaluator) Exact(p *Position) (Worth, bool, error) {
	a, op, ok := e.two.locate(&p.board)
	if !ok || !p.stakes.tabled() {
		return Worth{}, false, nil
	}
	e.failed.Store(nil)
	t, err := e.two.aim(a, op, &p.stakes, e.pause)
	if err != nil {
		return Worth{}, false, err
	}
	w := Worth{Probs: Probs{win: float32(t.chance(a, op))}, DoublePass: p.stakes.cashed()}
	w.NoDouble, w.DoubleTake = t.decision(a, op)
	return w, true, nil
}

// Worth searches the position ply deep, 0 to 2, and never reads the two-sided
// table. Where the player on roll may not double, DoubleTake repeats NoDouble.
func (e *Evaluator) Worth(p *Position, ply int) (Worth, error) {
	if ply < 0 || ply > len(e.frames)-1 {
		return Worth{}, fmt.Errorf("grebe: ply %d", ply)
	}
	e.failed.Store(nil)
	x, leafDecision := p.cubeModel()
	o, err := e.search(p.stakes.problem(root, x, leafDecision), &p.board, ply)
	if err != nil {
		return Worth{}, err
	}
	return Worth{Probs: o.probs, NoDouble: float64(o.noDouble), DoubleTake: float64(o.double), DoublePass: p.stakes.cashed()}, nil
}

// Roll plays d1-d2 ply deep. mean is the value of the position over the 21 rolls,
// actual its value at d1-d2, each roll taken at its best play at 0 ply: actual
// minus mean is the luck of the roll, zero on average whatever the network's
// errors. next is the board after the play, still in the mover's numbering;
// without a legal play, the board as it is.
func (e *Evaluator) Roll(p *Position, d1, d2, ply int) (mean, actual float64, next Pips, err error) {
	if d1 > d2 {
		d1, d2 = d2, d1
	}
	if d1 < 1 || d2 > 6 || ply < 0 || ply > len(e.frames)-1 {
		return 0, 0, next, fmt.Errorf("grebe: dice %d-%d at ply %d", d1, d2, ply)
	}
	e.failed.Store(nil)
	f := &e.turn
	f.boards = f.boards[:0]
	var from [rolls + 1]int
	r := 0
	for a := 1; a <= 6; a++ {
		for b := a; b <= 6; b++ {
			f.boards = e.gen.successors(&p.board, root, a, b, f.boards)
			r++
			from[r] = len(f.boards)
		}
	}
	if len(f.probs) < len(f.boards) {
		f.probs = make([]Probs, 2*len(f.boards))
	}
	if err := e.evaluate(f.boards, foe, f.probs); err != nil {
		return 0, 0, next, err
	}
	sum := 0.0
	r = 0
	for a := 1; a <= 6; a++ {
		for b := a; b <= 6; b++ {
			best, top := from[r], p.stakes.native(&f.probs[from[r]])
			for i := best + 1; i < from[r+1]; i++ {
				if v := p.stakes.native(&f.probs[i]); v > top {
					best, top = i, v
				}
			}
			weight := 2.0
			if a == b {
				weight = 1
			}
			sum += float64(weight * float64(top))
			if a == d1 && b == d2 {
				actual, next = float64(top), Pips(f.boards[best].pips)
			}
			r++
		}
	}
	if ply > 0 {
		c, err := e.checker(p, d1, d2, ply, checkerEfficiency, nil)
		if err != nil {
			return 0, 0, next, err
		}
		if len(c) > 0 {
			next = Pips(c[0].board.pips)
		}
	}
	return sum / 36, actual, next, nil
}

// native is the mover's value of the vector its play leaves.
func (s *stakes) native(p *Probs) float32 {
	own := ownershipFor(s.owner, root)
	switch {
	case !s.match:
		return moneyValue(p, checkerEfficiency, own, s.jacoby)
	case s.score.crawford:
		return deadMWC(p, s.score, s.cube)
	}
	return matchValue(p, checkerEfficiency, s.score, s.cube, own)
}
