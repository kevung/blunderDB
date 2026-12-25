package database

import (
	"context"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// The desktop/CLI half of the comparison sweep; what a comparison IS lives in
// engine/gammonnet/compare.go so every mode counts alike. It writes nothing:
// ADR-0013 protects an imported analysis unconditionally.

// positionIDsWithForeignAnalysis lists the positions carrying an analysis
// somebody else wrote — the only ones a comparison has anything to compare
// against. A position analysed solely by the engines of this build carries
// none.
//
// Every analysis is decoded: its analysis_engine column names one entry, not
// all of them, so a row the column calls gammonNet's may still carry another
// engine's. The store logs and leaves out a payload it cannot decode.
func (d *Database) positionIDsWithForeignAnalysis() ([]int64, error) {
	d.mu.RLock()
	analyses := d.store.Analyses()
	d.mu.RUnlock()
	var foreign []int64
	for rec, err := range analyses.WithEngine(context.Background(), "", "") {
		if err != nil {
			return nil, err
		}
		if analyst.IsImported(rec.Analysis) {
			foreign = append(foreign, rec.PositionID)
		}
	}
	return foreign, nil
}

// CountPositionsWithForeignAnalysis is how many positions a comparison sweep
// would look at — the number a "compare against my imported analyses (N)"
// button needs before committing to the run.
func (d *Database) CountPositionsWithForeignAnalysis() (int, error) {
	ids, err := d.positionIDsWithForeignAnalysis()
	if err != nil {
		return 0, err
	}
	return len(ids), nil
}

// CompareWithGammonNet runs gammonNet over every position carrying an analysis
// somebody else wrote, and reports where the two disagree and what the
// disagreement costs on the stored analysis's own scale.
//
// limit caps how many positions are looked at (0 = all): a comparison is a
// sample question. Same parallelism and cancellation contract as the analysis
// batch; a cancelled run reports what it compared.
// compareTokenTaken, when set by a test, runs once a comparison worker holds
// the token for its i-th position and before it searches: the instant a
// claim must land to catch the search itself.
var compareTokenTaken func(i int64)

func (d *Database) CompareWithGammonNet(ctx context.Context, ply, pruneK, candidates, jobs, limit int, onProgress func(done, total int)) (gammonnet.AnalysisComparison, error) {
	ids, err := d.positionIDsWithForeignAnalysis()
	if err != nil {
		return gammonnet.AnalysisComparison{}, err
	}
	if limit > 0 && limit < len(ids) {
		ids = ids[:limit]
	}
	total := len(ids)
	if total == 0 {
		return gammonnet.Aggregate(nil), ctx.Err()
	}

	loaded, err := d.LoadPositionsByIDs(ids)
	if err != nil {
		return gammonnet.AnalysisComparison{}, err
	}
	positionsByID := make(map[int64]*Position, len(loaded))
	for i := range loaded {
		positionsByID[loaded[i].ID] = &loaded[i]
	}
	storedByID := make(map[int64]*PositionAnalysis, len(ids))
	for _, id := range ids {
		if a, err := d.LoadAnalysis(id); err == nil && a != nil {
			storedByID[id] = a
		}
	}

	if jobs <= 0 {
		jobs = runtime.NumCPU()
	}
	if jobs > total {
		jobs = total
	}

	var next atomic.Int64
	results := make(chan gammonnet.ComparisonSample, jobs)
	var wg sync.WaitGroup
	wg.Add(jobs)
	for w := 0; w < jobs; w++ {
		go func() {
			defer wg.Done()
			// A comparison is background work like the analysis batch: its
			// searcher parks behind a visible computation's claim and its
			// positions take background tokens, so the claim gets its cores
			// and the parked batch resumes without waiting for a comparison.
			searcher, unbind, err := newYieldingBatchSearcher(ctx, ply, pruneK)
			if err != nil {
				slog.Warn("gammonnet comparison: building the shared searcher failed; this worker falls back to one per position", "error", err)
			} else {
				defer unbind()
			}
			for {
				if ctx.Err() != nil {
					return
				}
				i := next.Add(1) - 1
				if i >= int64(total) {
					return
				}
				id := ids[i]
				release, err := cores.Process().HoldBackground(ctx)
				if err != nil {
					return
				}
				if compareTokenTaken != nil {
					compareTokenTaken(i)
				}
				own, ownUnbind := searcher, func() {}
				if own == nil {
					if s, u, err := newYieldingBatchSearcher(ctx, ply, pruneK); err == nil {
						own, ownUnbind = s, u
					}
				}
				sample := gammonnet.CompareOne(positionsByID[id], storedByID[id], id, own, ply, pruneK, candidates)
				ownUnbind()
				release()
				if sample.Canceled() {
					return
				}
				results <- sample
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	samples := make([]gammonnet.ComparisonSample, 0, total)
	for res := range results {
		samples = append(samples, res)
		if onProgress != nil {
			onProgress(len(samples), total)
		}
	}
	return gammonnet.Aggregate(samples), ctx.Err()
}

// newYieldingBatchSearcher is a batch searcher bound to ctx that parks behind
// a visible computation's claim on the process budget (Cores.Claim); unbind
// releases the binding.
func newYieldingBatchSearcher(ctx context.Context, ply, pruneK int) (searcher *gammonnet.Searcher, unbind func(), err error) {
	searcher, err = gammonnet.NewBatchSearcher(ply, pruneK)
	if err != nil {
		return nil, nil, err
	}
	unbind = searcher.BindContext(ctx)
	searcher.YieldsTo(cores.Process())
	return searcher, unbind, nil
}
