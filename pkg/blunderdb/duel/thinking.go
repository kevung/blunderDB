package duel

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// ErrInterrupted: the Bot was still thinking when another gesture gave the Duel
// up or put it in suspense, or the library was left. The Play it was answering
// was not written; the draft is as it was before it. It is a storage.ErrConflict.
var ErrInterrupted = fmt.Errorf("the Bot was interrupted, nothing was played: %w", storage.ErrConflict)

// thinking is a gesture whose delegated Sides are answering. A Bot may take
// seconds — the first bear-off at a score fills an exact table — so it computes
// on the draft it read, holding neither the Duel's lock nor its caller's, and
// the draft's revision decides afterwards whether its answer still stands.
type thinking struct {
	key         duelKey
	revision    int64
	since       time.Time
	cancel      context.CancelFunc
	interrupted atomic.Bool
}

// thinkers are the gestures of a Service that are thinking.
type thinkers struct {
	mu sync.Mutex
	m  map[*thinking]struct{}
}

func (ts *thinkers) begin(ctx context.Context, key duelKey, revision int64, since time.Time) (context.Context, *thinking) {
	ctx, cancel := context.WithCancel(ctx)
	t := &thinking{key: key, revision: revision, since: since, cancel: cancel}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.m == nil {
		ts.m = map[*thinking]struct{}{}
	}
	ts.m[t] = struct{}{}
	return ctx, t
}

func (ts *thinkers) end(t *thinking) {
	t.cancel()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	delete(ts.m, t)
}

// interrupt ends those of key thinking at revision (0: whichever), and returns
// one of them, nil when there was none.
func (ts *thinkers) interrupt(key duelKey, revision int64) (found *thinking) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for t := range ts.m {
		if t.key == key && (revision == 0 || revision == t.revision) {
			t.interrupted.Store(true)
			t.cancel()
			found = t
		}
	}
	return found
}

// on reports a gesture of key still thinking, one given up excepted: its answer
// is already refused.
func (ts *thinkers) on(key duelKey) bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for t := range ts.m {
		if t.key == key && !t.interrupted.Load() {
			return true
		}
	}
	return false
}

// Interrupt ends every Bot thinking, for a caller about to leave the library.
func (s *Service) Interrupt() {
	s.thinkers.mu.Lock()
	defer s.thinkers.mu.Unlock()
	for t := range s.thinkers.m {
		t.interrupted.Store(true)
		t.cancel()
	}
}

type outsideKey struct{}

// WithOutside has the Bots of the gestures made under ctx think inside run,
// which lets go of what the caller holds, calls compute, and takes it back. An
// error of run refuses the gesture: nothing is written.
func WithOutside(ctx context.Context, run func(compute func() error) error) context.Context {
	return context.WithValue(ctx, outsideKey{}, run)
}

// think lets the Arbiter play g on to the next Decision of an external Side.
// Nothing of the store is read or written meanwhile.
func (s *Service) think(ctx context.Context, t *thinking, g *game) error {
	sides, err := s.sides(g.doc.Sides)
	if err != nil {
		return err
	}
	compute := func() error { return g.settle(ctx, sides) }
	if run, ok := ctx.Value(outsideKey{}).(func(func() error) error); ok {
		err = run(compute)
	} else {
		err = compute()
	}
	if t.interrupted.Load() {
		return ErrInterrupted
	}
	return err
}

// playOn finishes a gesture that handed the turn over: the Sides answer with l
// released, then the draft is written, unless it moved meanwhile.
func (s *Service) playOn(ctx context.Context, scope string, row *storage.Duel, g *game, l *heldDuel) (*State, error) {
	thinkCtx, t := s.thinkers.begin(ctx, l.key, row.Revision, s.opts.Now())
	defer s.thinkers.end(t)
	l.release()
	err := s.think(thinkCtx, t, g)
	l.take()
	if t.interrupted.Load() {
		return nil, ErrInterrupted
	}
	if err != nil {
		return nil, err
	}
	now, err := s.store.Duels().Get(ctx, scope, row.ID)
	if err != nil {
		return nil, err
	}
	if now.Revision != row.Revision {
		return nil, fmt.Errorf("duel %d moved to revision %d while the Bot was thinking: %w", row.ID, now.Revision, storage.ErrConflict)
	}
	if g.finished() || g.timeLost() {
		return s.end(ctx, scope, row, g, !g.doc.DiscardAtEnd)
	}
	if err := s.save(ctx, scope, row, g); err != nil {
		return nil, err
	}
	return state(row, g), nil
}
