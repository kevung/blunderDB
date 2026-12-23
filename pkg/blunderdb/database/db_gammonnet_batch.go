package database

import (
	"context"
	"database/sql"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
)

// The analysis batch (ADR-0013): "an evaluation only ever fills a gap." A
// Position carrying ANY evaluation, from any engine, is never touched: the
// query is "no analysis row, or one without any evaluation". It lives on *Database so the CLI shares
// it; gui.App wraps it for progress and cancellation.
//
// AnalyzeMissing, AnalyzeStale and AnalyzeMatch run it on any engine; they are
// functions, not methods, because every method of *Database is bound to the
// frontend. The GammonNet methods are the same batch at a number of plies.

// CountPositionsWithoutAnalysis reports how many positions have no analysis
// row, or only an empty one — the batch's known-in-advance total.
func (d *Database) CountPositionsWithoutAnalysis() (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Analyses().CountWithoutAnalysis(context.Background(), "")
}

// positionIDsWithoutAnalysis snapshots the ids to process — a snapshot, not a
// cursor, so the batch's own writes cannot reappear. A fresh call finds what
// is still missing: ADR-0013's resume, with no journal.
func (d *Database) positionIDsWithoutAnalysis() ([]int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Analyses().WithoutAnalysisIDs(context.Background(), "")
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
//
// onProgress runs on the single writer goroutine with a monotone count of
// positions PROCESSED (evaluated, refused and failed alike).
func AnalyzeMissing(ctx context.Context, d *Database, settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return d.runAnalysisBatch(ctx, d.positionIDsWithoutAnalysis, settings, jobs, yield, onProgress)
}

// runAnalysisBatch takes the job slot, then lists the positions gather finds
// and analyses them. The slot comes first: a queued batch may wait behind
// another job, and must list the positions as they are once it runs.
func (d *Database) runAnalysisBatch(ctx context.Context, gather func() ([]int64, error), settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	release, err := d.acquireJob(ctx, JobGammonNet, nil)
	if err != nil {
		return GammonNetBatchSummary{}, err
	}
	defer release()
	gen := d.currentGeneration()
	ids, err := gather()
	if err != nil {
		return GammonNetBatchSummary{}, err
	}
	return d.analyzeIDs(ctx, gen, ids, settings, jobs, yield, onProgress)
}

// AnalyzeMissingWithGammonNet is AnalyzeMissing at ply plies.
func (d *Database) AnalyzeMissingWithGammonNet(ctx context.Context, ply, pruneK, candidates, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return AnalyzeMissing(ctx, d, analyst.AtPly(ply, pruneK, candidates), jobs, yield, onProgress)
}

// StaleAnalysisIDs snapshots the ids whose entries by the engine of settings
// are outdated at its level (analyst.IsStale). The analysis_engine column
// discards every row an imported analysis labels without reading its blob;
// only the survivors (an engine's of this build, or not derived yet) are
// decoded, by batches, to confirm on every entry. A stored analysis that
// cannot be decoded is logged by the store and skipped, never silently
// counted as up to date.
func StaleAnalysisIDs(d *Database, settings analyst.Settings) ([]int64, error) {
	eng, level, err := settings.Resolve()
	if err != nil {
		return nil, err
	}
	var stale []int64
	for rec, err := range d.store.Analyses().WithEngine(context.Background(), "", analyst.LabelPrefixes()...) {
		if err != nil {
			return nil, err
		}
		if analyst.IsStale(eng, rec.Analysis, level.Depth) {
			stale = append(stale, rec.PositionID)
		}
	}
	return stale, nil
}

// CountPositionsWithStaleGammonNet is how many positions
// AnalyzeStaleGammonNet would re-run at ply.
func (d *Database) CountPositionsWithStaleGammonNet(ply int) (int, error) {
	ids, err := StaleAnalysisIDs(d, analyst.AtPly(ply, 0, 0))
	return len(ids), err
}

// StaleGammonNetIDs lists the positions CountPositionsWithStaleGammonNet
// counts: one scan gives the Maintenance tab both the count and the list its
// click opens. The scan reads the backend's own pool, without d.mu, as the
// count does: held for minutes, the read lock would stall every write.
func (d *Database) StaleGammonNetIDs(ply int) ([]int64, error) {
	if _, err := d.openStore("stale gammonNet"); err != nil {
		return nil, err
	}
	return StaleAnalysisIDs(d, analyst.AtPly(ply, 0, 0))
}

// StaleEngineIDs is StaleGammonNetIDs for any engine at one of its levels
// (analyst.Choice), "" being the default engine and its default level.
func (d *Database) StaleEngineIDs(engineName, level string) ([]int64, error) {
	settings, err := analyst.Choice{Engine: engineName, Level: level}.Choose(gammonnet.DefaultPly, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.openStore("stale analyses"); err != nil {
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
	gather := func() ([]int64, error) { return StaleAnalysisIDs(d, settings) }
	return d.runAnalysisBatch(ctx, gather, settings, jobs, yield, onProgress)
}

// AnalyzeStaleGammonNet is AnalyzeStale at ply plies.
func (d *Database) AnalyzeStaleGammonNet(ctx context.Context, ply, pruneK, candidates, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return AnalyzeStale(ctx, d, analyst.AtPly(ply, pruneK, candidates), jobs, yield, onProgress)
}

// gammonNetOutcome is what the batch decided
// happened to one position, once a write (if any) has been attempted.
type gammonNetOutcome int

const (
	// gnEvaluated: a new analysis was computed and written.
	gnEvaluated gammonNetOutcome = iota
	// gnRefused: nothing to write, and not a failure — a dance or
	// analyst.ErrNotEvaluable (score beyond the MET, cube state declined).
	// Kept apart from gnFailed so it is not retried as a failure forever.
	gnRefused
	// gnFailed: the position could not be loaded, could not be evaluated for
	// a reason other than ErrNotEvaluable, or its analysis could not be
	// saved. Retried on the next run, unchanged.
	gnFailed
)

// GammonNetBatchSummary is a batch's outcome: Evaluated got a new analysis,
// Refused were legitimately skipped (not an error), Failed are retried next
// run. Their sum is the positions processed, less than the total on cancel.
type GammonNetBatchSummary struct {
	Evaluated int
	Refused   int
	Failed    int
}

// Processed is Evaluated+Refused+Failed — the positions this run actually
// looked at, the number progress reporting counts up to.
func (s GammonNetBatchSummary) Processed() int {
	return s.Evaluated + s.Refused + s.Failed
}

// gammonNetBatchResult is one position's outcome on its way from a worker
// goroutine to the single goroutine that writes.
type gammonNetBatchResult struct {
	id       int64
	analysis *PositionAnalysis
	outcome  gammonNetOutcome
}

// analyzeIDs is the batch every pass runs: jobs goroutines take ids
// from a shared counter, each reusing ONE evaluator (megabytes to allocate;
// what it keeps warm cannot change an answer). Its caller holds the job slot.
//
// Every write goes through a single goroutine: Database.mu would serialise N
// writers anyway, and write order is irrelevant.
//
// A cancelled run starts no further position, interrupts the searches in
// flight and writes the results already computed.
func (d *Database) analyzeIDs(ctx context.Context, gen uint64, ids []int64, settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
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

	// The whole batch is valued with the table current at its start, and
	// each analysis records it (ADR-0068).
	metID, met, err := mets.Current(ctx, d.store, "")
	if err != nil {
		return GammonNetBatchSummary{}, err
	}

	if err := analyst.CheckTable(eng, metID); err != nil {
		return GammonNetBatchSummary{}, err
	}
	metID, met = analyst.Table(eng, metID, met)

	if jobs <= 0 {
		jobs = runtime.NumCPU()
	}
	if jobs > total {
		jobs = total
	}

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
				analysis, err := analyzeOne(positionsByID[id], own, met, settings)
				ownUnbind()
				release()
				if analyst.IsCanceled(err) {
					return // not a failure: the position is picked up on the next run
				}
				outcome := gnEvaluated
				switch {
				case err != nil:
					outcome = gnFailed
					slog.Warn("analysis batch: evaluating a position failed", "engine", eng.Identity().Version, "position_id", id, "error", err)
				case analysis == nil:
					outcome = gnRefused
				}
				results <- gammonNetBatchResult{id: id, analysis: analysis, outcome: outcome}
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
		outcome := res.outcome
		if outcome == gnEvaluated {
			// A write failure is a skip like an evaluation failure: the
			// position is picked up again on the next run.
			if err := d.saveAnalysisAt(gen, res.id, *res.analysis, metID); err != nil {
				outcome = gnFailed
				slog.Warn("analysis batch: saving the computed analysis failed", "engine", eng.Identity().Version, "position_id", res.id, "error", err)
			}
		}

		switch outcome {
		case gnEvaluated:
			summary.Evaluated++
		case gnRefused:
			summary.Refused++
		case gnFailed:
			summary.Failed++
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
func analyzeOne(pos *Position, ev analyst.Evaluator, met *engine.MET, settings analyst.Settings) (*PositionAnalysis, error) {
	if pos == nil {
		return nil, sql.ErrNoRows
	}
	return analyst.Analyze(ev, *pos, met, settings)
}

// positionIDsWithoutAnalysisForMatch is positionIDsWithoutAnalysis narrowed
// to the positions one match walks through, each once
// (storage.AnalysisStore.WithoutAnalysisIDsInMatch). A Position shared with
// another match is analysed all the same — by the gap rule (ADR-0013) it gets
// the write a full sweep would give.
func (d *Database) positionIDsWithoutAnalysisForMatch(matchID int64) ([]int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Analyses().WithoutAnalysisIDsInMatch(context.Background(), "", matchID)
}

// CountMatchPositionsToAnalyze is how many of this match's positions have no
// analysis. An unfinished analysis is this count being nonzero, never a
// stored flag (ADR-0045 §8).
func (d *Database) CountMatchPositionsToAnalyze(matchID int64) (int, error) {
	ids, err := d.positionIDsWithoutAnalysisForMatch(matchID)
	if err != nil {
		return 0, err
	}
	return len(ids), nil
}

// AnalyzeMatch is AnalyzeMissing scoped to one match (ADR-0045 §8), same
// contract, so a corrected transcription analyses only what changed.
// Deliberately not an optional match id on the library batch: a "0 means
// everything" sentinel is how a scoped batch silently becomes a full one.
func AnalyzeMatch(ctx context.Context, d *Database, matchID int64, settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	gather := func() ([]int64, error) { return d.positionIDsWithoutAnalysisForMatch(matchID) }
	return d.runAnalysisBatch(ctx, gather, settings, jobs, yield, onProgress)
}

// AnalyzeMatchWithGammonNet is AnalyzeMatch at ply plies.
func (d *Database) AnalyzeMatchWithGammonNet(ctx context.Context, matchID int64, ply, pruneK, candidates, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return AnalyzeMatch(ctx, d, matchID, analyst.AtPly(ply, pruneK, candidates), jobs, yield, onProgress)
}
