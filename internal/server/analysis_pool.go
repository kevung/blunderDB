package server

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// analysisPool is the daemon's one set of engine workers, shared by every
// tenant. A request does not start goroutines of its own: it queues a job,
// and the workers take the job's positions one at a time, going round the
// tenants that have work. Two tenants sweeping at once each get half the
// cores, not all of them each; a tenant that asks for one evaluation while
// another sweeps a million positions waits for one position, not for the
// sweep.
//
// A tenant's weight (Options.AnalysisWeights, 1 when unlisted) is how many
// positions it is served per turn: a weight of 3 takes three positions
// while a tenant of weight 1 takes one. Within a tenant, jobs run in the
// order they came.
type analysisPool struct {
	workers int
	weights map[string]int
	// cores is the pool's own budget, workers tokens: a worker holds one
	// while its unit runs, and the searches fork into the rest, so a lone
	// request spreads over every idle worker's core and a full pool runs
	// serial searches — never more than workers cores either way.
	cores *cores.Cores

	start sync.Once
	mu    sync.Mutex
	cond  *sync.Cond
	// queues holds each tenant's jobs in arrival order; ring the tenants
	// with work, in turn order. turn indexes ring and credit is what ring[turn]
	// may still take this turn.
	queues map[string][]*poolJob
	ring   []string
	turn   int
	credit int
	closed bool
	// served counts the units handed out per tenant since the pool started.
	served map[string]int64
}

// workerEngine is what a worker lends the unit it runs: its own evaluator per
// engine, level and pruning width, made on first use and kept (nil when one
// cannot be made, which the evaluation functions take as "make one per
// position"), and the clock that prices the unit. searchers are the gammonNet
// searchers under those evaluators, for the units that need gammonNet's own
// search: a worker never holds two for the same settings.
type workerEngine struct {
	cores      *cores.Cores
	evaluators map[analyst.Settings]analyst.Evaluator
	searchers  map[[2]int]*gammonnet.Searcher
}

// searcherFor is the name a unit knows its worker's engine by.
type searcherFor = *workerEngine

// evaluator is the worker's evaluator for settings, whatever its candidates and
// whoever chose the engine.
func (e *workerEngine) evaluator(settings analyst.Settings) analyst.Evaluator {
	settings.Candidates, settings.Unchosen, settings.Searched = 0, false, false
	if ev, ok := e.evaluators[settings]; ok {
		return ev
	}
	ev, err := settings.NewEvaluator(analyst.Budget{Cores: e.cores})
	if err != nil {
		ev = nil
	}
	if e.evaluators == nil {
		e.evaluators = map[analyst.Settings]analyst.Evaluator{}
	}
	e.evaluators[settings] = ev
	return ev
}

func (e *workerEngine) searcher(ply, pruneK int) *gammonnet.Searcher {
	k := [2]int{ply, pruneK}
	if s, ok := e.searchers[k]; ok {
		return s
	}
	s := analyst.GammonNetSearcher(e.evaluator(analyst.AtPly(ply, pruneK, 0)))
	e.searchers[k] = s
	return s
}

// lent is the helper time the worker's evaluators have spent so far.
func (e *workerEngine) lent() time.Duration {
	var d time.Duration
	for _, ev := range e.evaluators {
		if ev != nil {
			d += ev.LentTime()
		}
	}
	return d
}

// clock starts pricing a unit: cost is the engine time spent since — the
// worker's wall time plus what its searches lent to helpers, so a search
// spread over eight idle workers costs eight workers' time, the same as
// eight positions searched side by side. A nil engine (a unit run outside
// the pool) prices wall time.
func (e *workerEngine) clock() (cost func() time.Duration) {
	start := time.Now()
	if e == nil {
		return func() time.Duration { return time.Since(start) }
	}
	lent := e.lent()
	return func() time.Duration { return time.Since(start) + e.lent() - lent }
}

// boundSearcher takes the worker's searcher for ply/pruneK and ties it to ctx,
// so a cancelled sweep or a client gone mid-search frees the worker at the
// next roll instead of at the end of the search. Call release before the
// worker's next unit.
func boundSearcher(ctx context.Context, get searcherFor, ply, pruneK int) (*gammonnet.Searcher, func()) {
	s := get.searcher(ply, pruneK)
	if s == nil {
		return nil, func() {}
	}
	return s, s.BindContext(ctx)
}

// boundEvaluator is boundSearcher for the evaluator of settings.
func boundEvaluator(ctx context.Context, get searcherFor, settings analyst.Settings) (analyst.Evaluator, func()) {
	ev := get.evaluator(settings)
	if ev == nil {
		return nil, func() {}
	}
	return ev, ev.Bind(ctx)
}

// poolJob is one request's work: next hands the pool the job's next unit,
// or false once there is none (the positions are exhausted, the request was
// cancelled, the tenant's engine time is spent). It is called under the
// pool's lock and must not block.
type poolJob struct {
	next func() (func(searcherFor), bool)

	inflight  int
	exhausted bool
	done      chan struct{}
}

// wait blocks until the job has handed out its last unit and every unit
// handed out has run.
func (j *poolJob) wait() { <-j.done }

func newAnalysisPool(workers int, weights map[string]int) *analysisPool {
	p := &analysisPool{workers: max(workers, 1), weights: weights, queues: map[string][]*poolJob{}, served: map[string]int64{}}
	p.cores = cores.New(p.workers)
	p.cond = sync.NewCond(&p.mu)
	return p
}

// submit queues a job for scope and returns it; the caller waits on it.
func (p *analysisPool) submit(scope string, next func() (func(searcherFor), bool)) *poolJob {
	p.start.Do(func() {
		for range p.workers {
			go p.work()
		}
	})
	j := &poolJob{next: next, done: make(chan struct{})}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		j.exhausted = true
		close(j.done)
		return j
	}
	if len(p.queues[scope]) == 0 {
		p.ring = append(p.ring, scope)
	}
	p.queues[scope] = append(p.queues[scope], j)
	p.cond.Broadcast()
	return j
}

// run queues one unit for scope, waits for it and reports whether it ran:
// false when ctx ended before its turn came or the pool was closed.
func (p *analysisPool) run(ctx context.Context, scope string, unit func(searcherFor)) bool {
	taken, ran := false, false
	p.submit(scope, func() (func(searcherFor), bool) {
		if taken || ctx.Err() != nil {
			return nil, false
		}
		taken = true
		return func(get searcherFor) {
			if ctx.Err() != nil {
				return
			}
			ran = true
			unit(get)
		}, true
	}).wait()
	return ran
}

// errPoolClosed ends a computation the daemon stopped before it was done.
var errPoolClosed = errors.New("the analysis workers are shutting down")

// errAnalysisSpent ends a computation whose tenant ran out of engine time.
var errAnalysisSpent = errors.New("analysis time for today is spent")

// each runs unit(i) for every i in [0, n) as n units of one job of scope,
// each unit's time charged with charge; it is how a computation made of many
// independent steps (a comparison's positions, a cube matrix's cells, a
// rollout's games) shares the workers with the other tenants instead of
// starting goroutines of its own. It stops handing out units once ctx ends
// (returning ctx's error) or charge reports the time spent (errAnalysisSpent),
// and returns errPoolClosed when the pool closed first.
func (p *analysisPool) each(ctx context.Context, scope string, n int, charge func(time.Duration) bool, unit func(i int, get searcherFor)) error {
	var ran atomic.Int64
	var spent atomic.Bool
	next := 0
	p.submit(scope, func() (func(searcherFor), bool) {
		if next >= n || ctx.Err() != nil || spent.Load() {
			return nil, false
		}
		i := next
		next++
		return func(get searcherFor) {
			if ctx.Err() != nil || spent.Load() {
				return
			}
			cost := get.clock()
			unit(i, get)
			ran.Add(1)
			if !charge(cost()) {
				spent.Store(true)
			}
		}, true
	}).wait()
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case ran.Load() == int64(n):
		return nil
	case spent.Load():
		return errAnalysisSpent
	default:
		return errPoolClosed
	}
}

// close stops the workers once their current unit is done; a job still
// queued is ended unrun.
func (p *analysisPool) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.closed = true
	for _, jobs := range p.queues {
		for _, j := range jobs {
			p.exhaustLocked(j)
		}
	}
	p.queues, p.ring = map[string][]*poolJob{}, nil
	p.cond.Broadcast()
}

// servedTo is how many units scope has been handed so far.
func (p *analysisPool) servedTo(scope string) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.served[scope]
}

func (p *analysisPool) weight(scope string) int {
	if w := p.weights[scope]; w > 0 {
		return w
	}
	return 1
}

// exhaustLocked marks j as handing out no more units, and ends it when none
// is running.
func (p *analysisPool) exhaustLocked(j *poolJob) {
	if j.exhausted {
		return
	}
	j.exhausted = true
	if j.inflight == 0 {
		close(j.done)
	}
}

// takeLocked returns the next unit to run, going round the tenants, or
// false when no job has one.
func (p *analysisPool) takeLocked() (*poolJob, func(searcherFor), bool) {
	for len(p.ring) > 0 {
		if p.turn >= len(p.ring) {
			p.turn = 0
		}
		scope := p.ring[p.turn]
		if p.credit <= 0 {
			p.credit = p.weight(scope)
		}
		jobs := p.queues[scope]
		for len(jobs) > 0 {
			j := jobs[0]
			if unit, ok := j.next(); ok {
				j.inflight++
				p.served[scope]++
				p.queues[scope] = jobs
				if p.credit--; p.credit <= 0 {
					p.turn++
				}
				return j, unit, true
			}
			p.exhaustLocked(j)
			jobs = jobs[1:]
		}
		// This tenant has nothing left: it leaves the ring, and the next
		// tenant, now at the same index, starts a fresh turn.
		delete(p.queues, scope)
		p.ring = append(p.ring[:p.turn], p.ring[p.turn+1:]...)
		p.credit = 0
	}
	return nil, nil, false
}

func (p *analysisPool) work() {
	get := &workerEngine{cores: p.cores, searchers: map[[2]int]*gammonnet.Searcher{}}
	for {
		p.mu.Lock()
		var (
			j    *poolJob
			unit func(searcherFor)
			ok   bool
		)
		for !p.closed {
			if j, unit, ok = p.takeLocked(); ok {
				break
			}
			p.cond.Wait()
		}
		if p.closed && !ok {
			p.mu.Unlock()
			return
		}
		p.mu.Unlock()

		release := p.cores.Hold()
		unit(get)
		release()

		p.mu.Lock()
		j.inflight--
		if j.exhausted && j.inflight == 0 {
			close(j.done)
		}
		p.mu.Unlock()
	}
}
