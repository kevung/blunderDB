package evalmap

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// MaxPly is the deepest a map searches: it is 21 or up to 225 decisions
// answered while the player waits, in every mode alike.
const MaxPly = 2

// Request is the level of a map as a user names it.
type Request struct {
	// Engine is an engine's name, "" for the default one.
	Engine string
	// Ply is the level's depth, 0 to MaxPly.
	Ply int
	// PruneK is refused by an engine that prunes nothing; nil when not given.
	PruneK *int
}

// Settings is the one reading of a map's level, shared by the CLI and the
// daemon.
func (r Request) Settings() (analyst.Settings, error) {
	if r.Ply < 0 || r.Ply > MaxPly {
		return analyst.Settings{}, fmt.Errorf("ply must be between 0 and %d", MaxPly)
	}
	return analyst.Choice{Engine: r.Engine, Ply: &r.Ply, PruneK: r.PruneK}.Choose()
}

// CellExec runs the n cells of a phase: it calls cell(i, ev) once for every i
// in [0, n), on any goroutines and in any order, ev an evaluator the goroutine
// reuses, and returns once every call it made has returned. It may leave cells
// uncalled only when ctx has ended or by returning an error. One computation
// calls it once a phase, one phase after the other.
type CellExec func(n int, cell func(i int, ev analyst.Evaluator)) error

// deepWidth is how many cells at once LocalExec runs a map on. A search forks
// onto the idle cores of the budget, so a few cells at a time finish one after
// another, in the map's order, about as fast in total as every cell at once
// finishing together at the end. The width belongs to the executor: a shared one
// (the daemon's pool) takes one cell per unit and keeps its own turns.
const deepWidth = 4

// LocalExec is the CellExec of a computation that owns its cores: workers
// goroutines (0: deepWidth, or one per core for a map at the instant level),
// each keeping one evaluator from phase to phase and holding a core of the
// process budget while it searches, taking cells in index order.
func LocalExec(workers int, s analyst.Settings) CellExec {
	if workers <= 0 {
		workers = deepWidth
		if _, l, err := s.Resolve(); err != nil || l.Instant {
			workers = runtime.NumCPU()
		}
	}
	kept := newEvaluators(workers, s, analyst.Budget{})
	return func(n int, cell func(int, analyst.Evaluator)) error {
		var next atomic.Int64
		return kept.each(min(workers, n), func(ev analyst.Evaluator) {
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				func() {
					defer analyst.ProcessCores().Hold()()
					cell(i, ev)
				}()
			}
		})
	}
}

// BackgroundExec is the CellExec of a computation that yields to the one on
// screen (ADR-0120): a goroutine per token of the process budget, each taking its token with HoldBackground for one cell at a time, its
// evaluator parking at each roll while a visible computation claims the cores. A
// claim therefore stops it from starting cells and parks the ones it runs; ctx
// ending while it waits for a token ends the phase with nothing more run. A
// panic in a worker is raised again on the caller's goroutine, once the others
// have stopped.
func BackgroundExec(ctx context.Context, s analyst.Settings) CellExec {
	budget := analyst.ProcessCores()
	workers := max(budget.Cap(), 1)
	kept := newEvaluators(workers, s, analyst.Budget{Yields: true})
	return func(n int, cell func(int, analyst.Evaluator)) error {
		var next atomic.Int64
		var mu sync.Mutex
		var panicked any
		err := kept.each(min(workers, n), func(ev analyst.Evaluator) {
			defer func() {
				if r := recover(); r != nil {
					mu.Lock()
					if panicked == nil {
						panicked = r
					}
					mu.Unlock()
					next.Store(int64(n)) // the others take no further cell
				}
			}()
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				release, err := budget.HoldBackground(ctx)
				if err != nil {
					return
				}
				func() {
					defer release()
					cell(i, ev)
				}()
			}
		})
		if panicked != nil {
			panic(panicked)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
}

// evaluators are the evaluators of an executor, one a goroutine, built on first
// use and kept: what one cell or phase left in its cache serves the next, the
// same boards coming back at every score.
type evaluators struct {
	settings analyst.Settings
	budget   analyst.Budget
	kept     []analyst.Evaluator
}

func newEvaluators(n int, s analyst.Settings, b analyst.Budget) *evaluators {
	return &evaluators{settings: s, budget: b, kept: make([]analyst.Evaluator, n)}
}

// each runs work on n goroutines and returns once all have, with the first
// evaluator that could not be built.
func (e *evaluators) each(n int, work func(analyst.Evaluator)) error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	for w := range n {
		wg.Go(func() {
			if e.kept[w] == nil {
				if e.kept[w], errs[w] = e.settings.NewEvaluator(e.budget); errs[w] != nil {
					e.kept[w] = nil
					return
				}
			}
			work(e.kept[w])
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// phase is one pass over a map.
type phase struct {
	settings analyst.Settings
	// ply is the depth the level is shown and ranked as.
	ply int
}

// phasesTo are the levels a map asked with s goes through, shallow to deep, each
// replacing the previous one's answers, and the level it ends at. A checker map
// passes through every level of the engine below s; a cube map goes from the
// instant answer to s at once, the levels between them deciding a cube alike.
func phasesTo(s analyst.Settings, checker bool) ([]phase, analyst.Level, error) {
	s.Candidates, s.Unchosen = 0, false
	e, target, err := s.Resolve()
	if err != nil {
		return nil, target, err
	}
	s.Engine, s.Level = e.Identity().Name, target.Name
	steps := analyst.Progression(s)
	if levels := e.Levels(); checker && len(steps) > 1 {
		steps = steps[:1:1]
		for _, l := range levels {
			at := s
			at.Level = l.Name
			steps = append(steps, at)
			if l.Name == target.Name {
				break
			}
		}
	}
	out := make([]phase, len(steps))
	for i, step := range steps {
		_, l, err := step.Resolve()
		if err != nil {
			return nil, target, err
		}
		out[i] = phase{settings: step, ply: domain.AnalysisDepthRank(l.Depth)}
	}
	return out, target, nil
}

// abandoned reports a map no one waits for any more. A cell is handed out only
// under the map's lock, once this has said no.
func abandoned(ctx context.Context) bool { return ctx.Err() != nil }
