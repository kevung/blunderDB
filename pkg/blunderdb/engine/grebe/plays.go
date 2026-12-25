// SPDX-License-Identifier: MIT

package grebe

// PlayValues is the equity, to the player on roll at p, of each play given by the
// board it leaves in his numbering: CubefulEquity as CheckerAt has it at Instant,
// without the hops, the chances nor the ranking. The caller lists the plays; none
// is checked to be legal. out is reused when it is large enough.
func (e *Evaluator) PlayValues(p *Position, after []Pips, out []float32) ([]float32, error) {
	e.failed.Store(nil)
	f := &e.turn
	f.boards = f.boards[:0]
	for i := range after {
		f.boards = append(f.boards, boardOf(&after[i]))
	}
	if len(f.probs) < len(f.boards) {
		f.probs = make([]Probs, 2*len(f.boards))
	}
	if err := e.evaluate(f.boards, foe, f.probs); err != nil {
		return nil, err
	}
	out = out[:0]
	for i := range f.boards {
		out = append(out, p.stakes.atRoot(&f.probs[i], checkerEfficiency))
	}
	return out, nil
}

// Board is the board the play leaves, in the mover's numbering.
func (c *Candidate) Board() Pips { return Pips(c.board.pips) }

func boardOf(pips *Pips) (b board) {
	for pip, n := range pips {
		if n != 0 {
			b.add(pip, n)
		}
	}
	return b
}
