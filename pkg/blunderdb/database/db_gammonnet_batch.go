package database

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// The analysis batch (ADR-0013): "an evaluation only ever fills a gap." A
// Position carrying ANY evaluation, from any engine, is never touched: the
// query is "no analysis row, or one without any evaluation". It lives on *Database so the CLI shares
// it; gui.App wraps it for progress and cancellation.
//
// Analyze runs it on any engine and any batch.Scope; AnalyzeMissing, AnalyzeStale
// and AnalyzeMatch name the usual ones. They are functions, not methods, because
// every method of *Database is bound to the frontend. The GammonNet methods are
// the same batch at a number of plies.

// CountPositionsWithoutAnalysis reports how many positions lack an analysis
// (batch.Unanalysed) — the batch's known-in-advance total.
func (d *Database) CountPositionsWithoutAnalysis() (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	ids, err := batch.Unanalysed(context.Background(), d.store, "")
	return len(ids), err
}

// AnalysisRun is one batch: what it works on, the engine that evaluates it and
// what the caller follows it with. Every func may be nil.
type AnalysisRun struct {
	Scope    batch.Scope
	Settings analyst.Settings
	// Rollout, when not nil, rolls the positions out in the place of evaluating
	// them: Settings, Jobs and the cover of Scope are then unread, and what
	// carries that rollout already is left out (GatherRollouts).
	Rollout *rollout.Settings
	// Resumed goes on with what the library still holds of Scope; without it an
	// absent id refuses the run.
	Resumed bool
	// Jobs is the number of goroutines, NumCPU when 0 or less.
	Jobs int
	// Yield is called by each goroutine before each position; it blocks while
	// the caller gives priority elsewhere.
	Yield func()
	// Progress runs on the single writer goroutine with a monotone count of
	// positions PROCESSED (evaluated, refused and failed alike).
	Progress func(done, total int)
	// Record, when not nil, receives the outcome of each position.
	Record *batch.Record
	// Pace, when not nil, times the evaluations.
	Pace *batch.Pace
}

// Analyze runs r on the open library. The job slot comes first: a queued batch
// may wait behind another job, and must list the positions as they are once it
// runs. A fresh call finds what is still to do: ADR-0013's resume, with no
// journal.
func Analyze(ctx context.Context, d *Database, r AnalysisRun) (GammonNetBatchSummary, error) {
	slot := JobGammonNet
	if r.Rollout != nil {
		slot = JobRollout
	}
	release, err := d.acquireJob(ctx, slot, nil)
	if err != nil {
		return GammonNetBatchSummary{}, err
	}
	defer release()
	gen := d.currentGeneration()
	st, err := d.openStore("analysis batch")
	if err != nil {
		return GammonNetBatchSummary{}, err
	}
	if r.Resumed {
		if r.Scope, err = r.Scope.Left(ctx, st, ""); err != nil {
			return GammonNetBatchSummary{}, err
		}
	}
	if r.Rollout != nil {
		positions, err := batch.GatherRollouts(ctx, st, "", r.Scope, *r.Rollout)
		if err != nil {
			return GammonNetBatchSummary{}, err
		}
		return d.rollOutWork(ctx, gen, positions, r)
	}
	work, err := batch.Gather(ctx, st, "", r.Scope, r.Settings)
	if err != nil {
		return GammonNetBatchSummary{}, err
	}
	return d.analyzeWork(ctx, gen, work, r)
}

// GatherAnalysis lists the positions Analyze would evaluate for scope now. It
// reads the backend's own pool, without d.mu: a stale scan can last minutes, and
// the read lock held for as long would stall every write.
func GatherAnalysis(ctx context.Context, d *Database, scope batch.Scope, settings analyst.Settings) ([]int64, error) {
	st, err := d.openStore("analyses to run")
	if err != nil {
		return nil, err
	}
	work, err := batch.Gather(ctx, st, "", scope, settings)
	return work.IDs, err
}

// HeldPositions is batch.Held on the open library.
func HeldPositions(ctx context.Context, d *Database, ids []int64) ([]int64, error) {
	st, err := d.openStore("positions of an analysis")
	if err != nil {
		return nil, err
	}
	return batch.Held(ctx, st, "", ids)
}

// ErrorsAmong is batch.ErrorsAmong on the open library.
func ErrorsAmong(ctx context.Context, d *Database, ids []int64) ([]int64, error) {
	st, err := d.openStore("errors among analyses")
	if err != nil {
		return nil, err
	}
	return batch.ErrorsAmong(ctx, st, "", ids)
}

// AnalyzeMissing writes the analysis settings asks for on every position that
// has none, over jobs goroutines (<= 0 means NumCPU). Each goroutine holds a
// token of the process budget while it searches, and its evaluator forks only
// into tokens left free: a batch as wide as the machine runs serial searches,
// its tail and a short match spread over the idle cores, and nothing stacked
// oversubscribes them.
//
// ctx is checked before each position and interrupts the search in flight
// (analyst.Evaluator.Bind), so cancelling a deep batch returns at once; the
// interrupted positions are left unwritten. Each goroutine calls yield before
// each position, which blocks while the caller gives priority elsewhere; the
// batch thus yields within at most jobs positions.
func AnalyzeMissing(ctx context.Context, d *Database, settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return Analyze(ctx, d, AnalysisRun{Settings: settings, Jobs: jobs, Yield: yield, Progress: onProgress})
}

// AnalyzeMissingWithGammonNet is AnalyzeMissing by gammonNet at ply plies, which
// no mode offers: gammonNet's own tests run it.
func (d *Database) AnalyzeMissingWithGammonNet(ctx context.Context, ply, pruneK, candidates, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return AnalyzeMissing(ctx, d, analyst.AtPly(ply, pruneK, candidates), jobs, yield, onProgress)
}

// StaleAnalysisIDs is batch.StaleAnalysisIDs on the open library.
func StaleAnalysisIDs(d *Database, settings analyst.Settings) ([]int64, error) {
	return GatherAnalysis(context.Background(), d, batch.Scope{Cover: batch.Stale}, settings)
}

// CountPositionsWithStaleGammonNet is how many positions
// AnalyzeStaleGammonNet would re-run at ply.
func (d *Database) CountPositionsWithStaleGammonNet(ply int) (int, error) {
	ids, err := StaleAnalysisIDs(d, analyst.AtPly(ply, 0, 0))
	return len(ids), err
}

// StaleEngineIDs lists the positions whose analysis by an engine is outdated at
// one of its levels (analyst.Choice; "" is the default engine and its default
// level): one scan gives the Maintenance tab both the count and the list its
// click opens.
func (d *Database) StaleEngineIDs(engineName, level string) ([]int64, error) {
	settings, err := analyst.Choice{Engine: engineName, Level: level, Batch: true}.Choose()
	if err != nil {
		return nil, err
	}
	return StaleAnalysisIDs(d, settings)
}

// AnalyzeStale re-runs the engine of settings on every position it wrote at
// another version or another depth than the level writes: an older engine can
// be silently wrong at a match score (ADR-0016). A row an imported analysis
// stands on is never touched, and another engine's entries stay. Same contract as
// AnalyzeMissing; a separate pass so ADR-0013 is never read as licensing a
// general re-analysis switch.
func AnalyzeStale(ctx context.Context, d *Database, settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return Analyze(ctx, d, AnalysisRun{Scope: batch.Scope{Cover: batch.Stale}, Settings: settings, Jobs: jobs, Yield: yield, Progress: onProgress})
}

// AnalyzeStaleGammonNet is AnalyzeStale at ply plies.
func (d *Database) AnalyzeStaleGammonNet(ctx context.Context, ply, pruneK, candidates, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return AnalyzeStale(ctx, d, analyst.AtPly(ply, pruneK, candidates), jobs, yield, onProgress)
}

// GammonNetBatchSummary is a batch's outcome: Evaluated got a new analysis,
// Refused were legitimately skipped (not an error), Failed are retried next
// run. Their sum is the positions processed, less than the total on cancel.
type GammonNetBatchSummary struct {
	Evaluated int
	Refused   int
	Failed    int
	// NoMove is the rolls without a legal play: nothing to evaluate.
	NoMove int
	// BuiltInMET is the part of Evaluated valued with the built-in match equity
	// table while the library's current one is another (batch.PartBuiltInMET).
	BuiltInMET int `json:"builtInMet,omitempty"`
	// Refusals is the part of Refused with a reason, by what the engine lacks:
	// what this pass found, not what an earlier one reported.
	analyst.Refusals
}

// Add counts o's positions with s's.
func (s *GammonNetBatchSummary) Add(o GammonNetBatchSummary) {
	s.Evaluated += o.Evaluated
	s.Refused += o.Refused
	s.Failed += o.Failed
	s.NoMove += o.NoMove
	s.BuiltInMET += o.BuiltInMET
	s.Refusals.Add(o.Refusals)
}

// Processed is Evaluated+Refused+Failed+NoMove — the positions this run actually
// looked at, the number progress reporting counts up to.
func (s GammonNetBatchSummary) Processed() int {
	return s.Evaluated + s.Refused + s.Failed + s.NoMove
}

// gammonNetBatchResult is one position's outcome on its way from a worker
// goroutine to the single goroutine that writes.
type gammonNetBatchResult struct {
	id       int64
	analysis *PositionAnalysis
	outcome  batch.Outcome
	reason   analyst.Reason
	err      error // of a failure
	// known: refused without a search, an earlier pass having refused the
	// position or the batch itself (batch.Work.Refuses).
	known bool
}

// analyzeWork is the batch every pass runs: r.Jobs goroutines take ids
// from a shared counter, each reusing ONE evaluator (megabytes to allocate;
// what it keeps warm cannot change an answer). Its caller holds the job slot.
//
// Every write goes through a single goroutine: Database.mu would serialise N
// writers anyway, and write order is irrelevant.
//
// A cancelled run starts no further position, interrupts the searches in
// flight and writes the results already computed.
func (d *Database) analyzeWork(ctx context.Context, gen uint64, work batch.Work, r AnalysisRun) (GammonNetBatchSummary, error) {
	ids, settings, jobs, yield, onProgress := work.IDs, r.Settings, r.Jobs, r.Yield, r.Progress
	// Before the empty return: an unknown engine or level is an error even
	// when there is nothing to analyse.
	eng, _, err := settings.Resolve()
	if err != nil {
		return GammonNetBatchSummary{}, err
	}
	total := len(ids)
	if total == 0 {
		return GammonNetBatchSummary{}, ctx.Err()
	}

	// Prefetch every position in batched round trips. An id missing from the
	// result was deleted since the snapshot and is reported as a failure.
	loaded, err := d.LoadPositionsByIDs(ids)
	if err != nil {
		return GammonNetBatchSummary{}, err
	}
	positionsByID := make(map[int64]*Position, len(loaded))
	for i := range loaded {
		positionsByID[loaded[i].ID] = &loaded[i]
	}
	r.Pace.Plan(loaded)
	defer r.Pace.Stop()

	played, err := storage.PlayedCheckerMoves(ctx, d.store, "", ids, d.mu.RLocker())
	if err != nil {
		return GammonNetBatchSummary{}, err
	}

	// The whole batch is valued with the table current at its start, and
	// each analysis records it (ADR-0068).
	metID, met, err := mets.Current(ctx, d.store, "")
	if err != nil {
		return GammonNetBatchSummary{}, err
	}

	if jobs <= 0 {
		jobs = runtime.NumCPU()
	}
	if jobs > total {
		jobs = total
	}

	library := ""
	if open := d.openPath.Load(); open != nil {
		library = *open
	}
	d.cancelMu.Lock()
	refused := &d.gateLocked().refused
	d.cancelMu.Unlock()

	// 0/total at once: the first position of a deep batch can take minutes,
	// and the caller shows the batch from its start.
	if onProgress != nil {
		onProgress(0, total)
	}

	var next atomic.Int64
	results := make(chan gammonNetBatchResult, jobs)

	var wg sync.WaitGroup
	wg.Add(jobs)
	for w := 0; w < jobs; w++ {
		go func() {
			defer wg.Done()

			// One evaluator for this goroutine's whole share. If it cannot be
			// built, one is built per position: the batch still runs, slower,
			// and the log says why.
			evaluator, unbind, err := newYieldingEvaluator(ctx, settings)
			if err != nil {
				slog.Warn("analysis batch: building the shared evaluator failed; this worker falls back to one per position", "engine", eng.Identity().Version, "error", err)
			} else {
				defer unbind()
			}

			for {
				if ctx.Err() != nil {
					return
				}
				if yield != nil {
					yield()
				}
				if ctx.Err() != nil {
					return
				}

				i := next.Add(1) - 1
				if i >= int64(total) {
					return
				}
				id := ids[i]

				// One token of the process budget per position: the batch
				// lends its evaluators only the cores it leaves idle — its
				// tail, a match shorter than the machine is wide. A visible
				// computation's claim parks the search at its next roll and
				// takes the token over until it ends.
				release, err := analyst.ProcessCores().HoldBackground(ctx)
				if err != nil {
					return // cancelled while waiting: picked up on the next run
				}
				own, ownUnbind := evaluator, func() {}
				if own == nil {
					// Built per position, it yields like the shared one; if
					// it cannot be built either, the evaluation reports why.
					if s, u, err := newYieldingEvaluator(ctx, settings); err == nil {
						own, ownUnbind = s, u
					}
				}
				pos := positionsByID[id]
				var analysis *PositionAnalysis
				var why analyst.Reason
				known := false
				began := time.Now()
				if pos != nil {
					why, known = work.Refuses(id)
				}
				if pos != nil && !known {
					why, known = refused.Known(library, *pos, settings, metID)
				}
				if !known {
					analysis, err = analyzeOne(pos, own, met, settings, played[id])
					why = analyst.RefusalReason(err)
				}
				ownUnbind()
				release()
				spent := time.Since(began)
				if analyst.IsCanceled(err) {
					return // not a failure: the position is picked up on the next run
				}
				outcome := batch.Evaluated
				switch {
				case known:
					outcome = batch.Refused
				case errors.Is(err, analyst.ErrNotEvaluable):
					outcome = batch.Refused
				case err != nil:
					outcome = batch.Failed
					slog.Warn("analysis batch: evaluating a position failed", "engine", eng.Identity().Version, "position_id", id, "error", err)
				case analysis == nil:
					outcome, why = batch.Refused, analyst.ReasonNoMove
				}
				if pos != nil {
					if outcome == batch.Evaluated {
						r.Pace.Took(*pos, spent)
					} else {
						r.Pace.Skipped(*pos)
					}
				}
				if outcome == batch.Refused && !known {
					refused.Note(library, *pos, settings, metID, why)
				}
				results <- gammonNetBatchResult{id: id, analysis: analysis, outcome: outcome, reason: why, known: known, err: err}
			}
		}()
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	var summary GammonNetBatchSummary
	done := 0
	for res := range results {
		outcome, failure := res.outcome, res.err
		if outcome == batch.Evaluated {
			by, _ := analyst.Table(analyst.Author(res.analysis), metID, met)
			// A write failure is a skip like an evaluation failure: the
			// position is picked up again on the next run.
			if err := d.saveAnalysisAt(gen, res.id, *res.analysis, by); err != nil {
				outcome, failure = batch.Failed, err
				slog.Warn("analysis batch: saving the computed analysis failed", "engine", eng.Identity().Version, "position_id", res.id, "error", err)
			}
		}

		onBuiltIn := outcome == batch.Evaluated && analyst.OnBuiltInMET(eng, positionsByID[res.id], met)
		switch outcome {
		case batch.Evaluated:
			summary.Evaluated++
			if onBuiltIn {
				summary.BuiltInMET++
			}
		case batch.Refused:
			if res.reason == analyst.ReasonNoMove {
				summary.NoMove++
				break
			}
			summary.Refused++
			if !res.known {
				summary.Refusals.Count(res.reason)
			}
		case batch.Failed:
			summary.Failed++
		}

		if r.Record != nil {
			switch {
			case outcome == batch.Failed:
				r.Record.NoteFailure(res.id, failure)
			default:
				r.Record.Note(res.id, outcome, res.reason)
			}
			if onBuiltIn {
				r.Record.NoteBuiltInMET(res.id)
			}
		}

		// Monotone over positions PROCESSED, failures and refusals included,
		// so the progress bar reaches total.
		done++
		if onProgress != nil {
			onProgress(done, total)
		}
	}

	return summary, ctx.Err()
}

// newYieldingEvaluator is a batch's evaluator bound to ctx, which parks behind
// a visible computation's claim on the process budget (Cores.Claim); unbind
// releases the binding.
func newYieldingEvaluator(ctx context.Context, settings analyst.Settings) (ev analyst.Evaluator, unbind func(), err error) {
	ev, err = settings.NewEvaluator(analyst.Budget{Yields: true})
	if err != nil {
		return nil, nil, err
	}
	return ev, ev.Bind(ctx), nil
}

// analyzeOne is analyst.Analyze on one already-loaded position. A nil pos
// (deleted since the snapshot) returns sql.ErrNoRows.
func analyzeOne(pos *Position, ev analyst.Evaluator, met *engine.MET, settings analyst.Settings, played []string) (*PositionAnalysis, error) {
	if pos == nil {
		return nil, sql.ErrNoRows
	}
	return analyst.Analyze(ev, *pos, met, settings, played...)
}

// CountMatchPositionsToAnalyze is how many of this match's positions have no
// analysis. An unfinished analysis is this count being nonzero, never a
// stored flag (ADR-0045 §8).
func (d *Database) CountMatchPositionsToAnalyze(matchID int64) (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	ids, err := batch.UnanalysedInMatch(context.Background(), d.store, "", matchID)
	return len(ids), err
}

// AnalyzeMatch is AnalyzeMissing scoped to one match (ADR-0045 §8), same
// contract, so a corrected transcription analyses only what changed. A position
// shared with another match is analysed all the same. A match id of 0 is an
// error (batch.Scope.Validate), never the whole library.
func AnalyzeMatch(ctx context.Context, d *Database, matchID int64, settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return Analyze(ctx, d, AnalysisRun{Scope: batch.Scope{Matches: []int64{matchID}}, Settings: settings, Jobs: jobs, Yield: yield, Progress: onProgress})
}

// AnalyzeMatchWithGammonNet is AnalyzeMatch at ply plies.
func (d *Database) AnalyzeMatchWithGammonNet(ctx context.Context, matchID int64, ply, pruneK, candidates, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return AnalyzeMatch(ctx, d, matchID, analyst.AtPly(ply, pruneK, candidates), jobs, yield, onProgress)
}
