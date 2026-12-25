// SPDX-License-Identifier: MIT

package grebe

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/neural"
)

// One decision on several cores, bit for bit (ADR-0093). Three loops hand their
// tasks out: the plays of a decision, the 21 rolls of a node searched two plies
// or deeper, and the batches of leaves of any node. A task writes only its own
// slot, a leaf's value does not depend on the batch it is in, and every sum is
// taken after the barrier in roll order: cores decide who computes a term, never
// the order terms are added in.
//
// A fork recruits a helper only for a token that is free and runs the tasks
// itself otherwise. It never waits for one, so nested forks cannot deadlock.

// decision is what the goroutines of one decision share beside the cache.
type decision struct {
	// failed is the first error a checkpoint gave. Every goroutine of the
	// decision returns it at its next checkpoint, whatever its own would say.
	failed atomic.Pointer[error]
}

// helpers are the idle searchers of the whole process, not of one Evaluator: a
// batch has an evaluator per core, each of which would keep one per core.
var helpers sync.Pool

// SetCores lets the decisions fork into the free tokens of c; nil, the initial
// state, keeps them on the calling goroutine. A background evaluator takes none
// while a visible computation claims c. The result is the same bits either way.
// With cores the checkpoint is called from several goroutines at once, each
// holding a token of c.
func (e *Evaluator) SetCores(c *cores.Cores, background bool) {
	e.cores, e.background = c, background
	if c != nil {
		e.cache.share()
	}
}

// LentTime is the time helpers have spent on this evaluator's decisions since it
// was built, the time they were parked included: what the decisions cost beyond
// the caller's own.
func (e *Evaluator) LentTime() time.Duration { return e.lent }

func (g *searcher) borrow() *searcher {
	h, ok := helpers.Get().(*searcher)
	if !ok {
		h = &searcher{}
	}
	if h.eval == nil || h.net != g.net {
		h.eval = neural.NewEvaluator(g.net)
	}
	h.shared, h.cache, h.checkpoint, h.decision = g.shared, g.cache, g.checkpoint, g.decision
	h.cores, h.background = g.cores, g.background
	return h
}

// giveBack drops what ties g to the decision, so that the pool keeps nothing of
// an evaluator alive.
func (g *searcher) giveBack() {
	g.cache, g.checkpoint, g.decision, g.cores = nil, nil, nil, nil
	g.leafCounts, g.lent = leafCounts{}, 0
	helpers.Put(g)
}

// fork runs task(w, k) for every k in [0, n), w being the searcher the task must
// use, and returns once all have returned. An error ends the loop early.
func (g *searcher) fork(n int, task func(w *searcher, k int) error) error {
	if g.cores == nil || n < 2 {
		for k := range n {
			if err := task(g, k); err != nil {
				return err
			}
		}
		return nil
	}

	var (
		next, active atomic.Int64
		wg           sync.WaitGroup
		mu           sync.Mutex
		first        error
		helped       leafCounts
		lent         time.Duration
		failed       atomic.Bool
	)
	run := func(w *searcher) bool {
		k := int(next.Add(1)) - 1
		if k >= n || failed.Load() {
			return false
		}
		if err := task(w, k); err != nil {
			mu.Lock()
			if first == nil {
				first = err
			}
			mu.Unlock()
			failed.Store(true)
			return false
		}
		return true
	}
	for {
		for int64(n)-next.Load() > active.Load()+1 && !failed.Load() {
			release, ok := g.cores.TryHold(g.background)
			if !ok {
				break
			}
			active.Add(1)
			h := g.borrow()
			wg.Go(func() {
				defer release()
				start := time.Now()
				for run(h) {
				}
				mu.Lock()
				helped.asked += h.asked
				helped.computed += h.computed
				lent += h.lent + time.Since(start)
				mu.Unlock()
				h.giveBack()
			})
		}
		if !run(g) {
			break
		}
	}
	wg.Wait()
	g.asked += helped.asked
	g.computed += helped.computed
	g.lent += lent
	return first
}
