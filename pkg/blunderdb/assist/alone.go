package assist

import "context"

// judged is a settled step, seen from the board it is played on.
type judged struct {
	at walk
	*node
	next *node
	// changed says the prior made this step what it is, or the start of the game it
	// opens; seen is the step the pictures alone take there, nil when they take none
	// or when it is this one.
	changed bool
	seen    *step
}

// alone is a second decoding, by the pictures and the rules alone, that keeps step
// with the first: where it leaves it, the prior is what made the difference. It goes
// on from the step written, as if that one were known to be right: the plays after a
// change are weighed from the same board on both sides.
type alone struct {
	decoding
	ready []*node
	done  bool
}

func (d *decoder) alone(i0 int, beam []*hypothesis, noNewGame bool) *alone {
	without := *d
	without.prior, without.rests = false, d.rests.unscored()
	return &alone{decoding: decoding{decoder: &without, i: i0, beam: beam, noNewGame: noNewGame}}
}

// step is the next one, nil after the last.
func (a *alone) step(ctx context.Context) (*step, error) {
	for len(a.ready) == 0 && !a.done {
		var err error
		if a.ready, a.done, err = a.more(ctx); err != nil {
			return nil, err
		}
	}
	if len(a.ready) == 0 {
		return nil, nil
	}
	s := &a.ready[0].step
	a.ready = a.ready[1:]
	return s, nil
}

// place orders the steps by event, what happened before one coming first.
func (s step) place() int {
	if s.kind == rolled {
		return 2*s.event + 1
	}
	return 2 * s.event
}

// leftOut says that the pictures alone take a step before this one that the prior does not.
func (j *judged) leftOut() bool { return j.seen != nil && j.seen.place() < j.step.place() }

// from goes on after s, which led to w.
func (a *alone) from(w *walk, s step) {
	h := &hypothesis{board: w.board, side: -s.side, stay: w.stay}
	if s.kind == newGame {
		h.side = s.side
	}
	for p, since := range h.stay.since {
		h.stay.since[p] = min(since, int32(w.next))
	}
	*a = alone{decoding: decoding{decoder: a.decoder, i: w.next, beam: []*hypothesis{h}, noNewGame: s.kind == newGame}}
}

// settle runs a decoding and hands its steps over in order, one behind it: what a
// step is worth is only known once the next one is. A step waits for the decoding by
// the pictures alone to settle too, so that nothing said of it changes later. say
// stops the decoding by returning false.
func (d *decoder) settle(ctx context.Context, i0 int, beam []*hypothesis, noNewGame bool, say func([]judged) bool) error {
	at := walkFrom(i0, beam[0].board)
	var pictures *alone
	if d.prior {
		pictures = d.alone(i0, beam, noNewGame)
	}
	var held *node
	var failed error
	stopped, carried := false, false
	judge := func(next *node, before []judged) (judged, error) {
		out := judged{at: at, node: held, next: next, changed: carried}
		s := held.step
		at.take(s)
		if pictures == nil {
			return out, nil
		}
		seen, err := pictures.step(ctx)
		if err != nil {
			return out, err
		}
		if seen == nil || *seen != s {
			out.changed, out.seen = true, seen
			pictures.from(&at, s)
		}
		// A game wrongly started is no play: the next one takes the blame.
		carried = s.kind == newGame && out.changed
		if next != nil {
			return out, nil
		}
		// What the prior changed at the end has no later play to be told by.
		more, err := pictures.step(ctx)
		out.changed = out.changed || more != nil
		if n := len(before); n > 0 && s.kind == newGame && out.changed {
			before[n-1].changed = true
		}
		return out, err
	}
	var waiting []judged
	hand := func(nodes []*node) bool {
		ready := waiting
		for _, next := range nodes {
			if held != nil {
				var one judged
				if one, failed = judge(next, ready); failed != nil {
					return false
				}
				ready = append(ready, one)
			}
			held = next
		}
		waiting = nil
		if n := len(ready); n > 0 && held != nil && held.step.kind == newGame {
			// If that game is the last step, the play before it tells what the prior changed.
			ready, waiting = ready[:n-1], []judged{ready[n-1]}
		}
		stopped = len(ready) > 0 && !say(ready)
		return !stopped
	}
	if err := d.run(ctx, i0, beam, noNewGame, hand); err != nil || failed != nil || stopped {
		if err == nil {
			err = failed
		}
		return err
	}
	hand([]*node{nil})
	return failed
}
