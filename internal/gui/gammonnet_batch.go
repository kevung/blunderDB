package gui

import (
	"context"
	"errors"
	goruntime "runtime"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// The gammonNet batch (ADR-0013): the loops live on *database.Database, shared
// with the CLI and daemon; this file is the GUI shell and its events:
//
//	gammonnet-batch:waiting   {job, ply, engine, level, group}
//	gammonnet-batch:progress  {done, total, ply, engine, level, group, matches}
//	gammonnet-batch:done      {evaluated, refused, failed, engine, group, matches}
//	gammonnet-batch:cancelled {group, matches}
//	gammonnet-batch:error     {message, engine, group, matches}
//
// The events keep the name of the default engine whichever one runs: engine
// and level say which, ply being 0 for an engine that has none.
//
// group is the library group the batch analyses: it runs on a handle borrowed
// from that library (libraries.go), so it keeps analysing it when another
// group comes on screen. matches names the Matches a batch scoped to them
// analyses, empty for the library's: a batch started replaces the one in
// flight, so a caller waiting on its own Matches recognises its events.

// batchRun is the work of one batch, on the library handle it is given.
// ctx carries the batch's task (taskFrom), at whose checkpoint the batch
// yields before each position.
type batchRun func(ctx context.Context, db *database.Database, onProgress func(done, total int)) (database.GammonNetBatchSummary, error)

type taskKey struct{}

// batchTask is what a batch's context carries for its yield: the task, and
// how a preemption stops the current run (taskFrom).
type batchTask struct {
	job       *jobs.Job
	preempt   context.CancelFunc
	preempted *atomic.Bool
}

// taskFrom returns the registry task ctx carries, nil for none.
func taskFrom(ctx context.Context) *batchTask {
	t, _ := ctx.Value(taskKey{}).(*batchTask)
	return t
}

// batchYield is the yield a batch's loop calls before each position: the
// task's checkpoint — pause, every computation that outranks it (the visible
// ones on screen among them), a requested task waiting for the library,
// which stops the run.
func (a *App) batchYield(ctx context.Context) func() {
	t := taskFrom(ctx)
	return func() {
		if t != nil && errors.Is(t.job.Checkpoint(ctx), jobs.ErrPreempted) {
			t.preempted.Store(true)
			t.preempt()
		}
	}
}

// StartGammonNetBatch analyses every position without an analysis, in the
// background, cancelling any batch in flight. No-op when db is nil. While
// another task writes the library it waits its turn in the library's queue
// (ADR-0115).
func (a *App) StartGammonNetBatch(ply, pruneK, candidates int) {
	s := analyst.AtPly(ply, pruneK, candidates)
	a.runBatch(0, nil, s, jobs.GammonNetMissing, a.missingBatch(s))
}

// QueueGammonNetBatch is StartGammonNetBatch for the analysis an import
// starts on its own.
func (a *App) QueueGammonNetBatch(ply, pruneK, candidates int) {
	s := analyst.AtPly(ply, pruneK, candidates)
	a.runBatch(0, nil, s, jobs.GammonNetMissing, a.missingBatch(s))
}

// QueueGammonNetBatchIn is QueueGammonNetBatch for the library of group, on
// screen or not: an import that finished in a group the user left analyses
// that group's library, not the one shown.
func (a *App) QueueGammonNetBatchIn(group, ply, pruneK, candidates int) {
	a.QueueEngineBatchIn(group, analyst.AtPly(ply, pruneK, candidates))
}

// StartEngineBatch is StartGammonNetBatch on a chosen engine: same slot, same
// events. An engine or a level this build does not have, or a match equity
// table the engine cannot use, ends in "gammonnet-batch:error".
func (a *App) StartEngineBatch(settings analyst.Settings) {
	a.QueueEngineBatchIn(0, settings)
}

// QueueEngineBatchIn is QueueGammonNetBatchIn on a chosen engine; group 0 is
// the library on screen.
func (a *App) QueueEngineBatchIn(group int, settings analyst.Settings) {
	if s, ok := a.batchSettings(group, nil, settings); ok {
		a.runBatch(group, nil, s, jobs.GammonNetMissing, a.missingBatch(s))
	}
}

// batchSettings is chosenSettings, a mistake emitted as the batch's error.
func (a *App) batchSettings(group int, matches []int64, settings analyst.Settings) (analyst.Settings, bool) {
	s, err := chosenSettings(settings)
	if err != nil {
		if matches == nil {
			matches = []int64{}
		}
		a.emitBatch("gammonnet-batch:error", map[string]any{"message": err.Error(), "engine": settings.Engine, "group": group, "matches": matches})
	}
	return s, err == nil
}

func (a *App) missingBatch(settings analyst.Settings) batchRun {
	return func(ctx context.Context, db *database.Database, onProgress func(done, total int)) (database.GammonNetBatchSummary, error) {
		return database.AnalyzeMissing(ctx, db, settings, goruntime.NumCPU(),
			a.batchYield(ctx), onProgress)
	}
}

// StartGammonNetStaleBatch re-runs gammonNet on every position whose analysis
// is entirely its own but stale: another EngineVersion, or another depth.
func (a *App) StartGammonNetStaleBatch(ply, pruneK, candidates int) {
	a.StartEngineStaleBatch(analyst.AtPly(ply, pruneK, candidates))
}

// StartEngineStaleBatch re-runs a chosen engine on the positions whose entries
// of its own are stale at the level asked for; the other engines' stay.
func (a *App) StartEngineStaleBatch(settings analyst.Settings) {
	s, ok := a.batchSettings(0, nil, settings)
	if !ok {
		return
	}
	a.runBatch(0, nil, s, jobs.GammonNetStale, func(ctx context.Context, db *database.Database, onProgress func(done, total int)) (database.GammonNetBatchSummary, error) {
		return database.AnalyzeStale(ctx, db, s, goruntime.NumCPU(),
			a.batchYield(ctx), onProgress)
	})
}

// StartGammonNetMatchBatch is StartGammonNetBatch scoped to one match: the
// batch a transcription's or a duel's save starts (ADR-0045 §8). The caller
// sets depth.
func (a *App) StartGammonNetMatchBatch(matchID int64, ply, pruneK, candidates int) {
	a.StartGammonNetMatchesBatch([]int64{matchID}, ply, pruneK, candidates)
}

// StartGammonNetMatchesBatch is StartGammonNetMatchBatch for several matches
// in one batch, one after the other: a Duel series analyses the games it
// left without an analysis at once, rather than each batch cancelling the
// last. Progress counts across them.
func (a *App) StartGammonNetMatchesBatch(matchIDs []int64, ply, pruneK, candidates int) {
	a.StartEngineMatchesBatch(matchIDs, analyst.AtPly(ply, pruneK, candidates))
}

// StartEngineMatchesBatch is StartGammonNetMatchesBatch on a chosen engine.
func (a *App) StartEngineMatchesBatch(matchIDs []int64, settings analyst.Settings) {
	ids := append([]int64{}, matchIDs...)
	s, ok := a.batchSettings(0, ids, settings)
	if !ok {
		return
	}
	a.runBatch(0, ids, s, jobs.GammonNetMatch, func(ctx context.Context, db *database.Database, onProgress func(done, total int)) (database.GammonNetBatchSummary, error) {
		var sum database.GammonNetBatchSummary
		var doneBefore, totalBefore int
		for _, id := range ids {
			var total int
			part, err := database.AnalyzeMatch(ctx, db, id, s, goruntime.NumCPU(),
				a.batchYield(ctx), func(d, t int) {
					total = t
					onProgress(doneBefore+d, totalBefore+t)
				})
			sum.Evaluated += part.Evaluated
			sum.Refused += part.Refused
			sum.Failed += part.Failed
			if err != nil {
				return sum, err
			}
			doneBefore += total
			totalBefore += total
		}
		return sum, nil
	})
}

// GammonNetBatchRunning reports whether a batch is in flight, a cancelled one
// still stopping included: starting another would cancel it.
func (a *App) GammonNetBatchRunning() bool {
	a.gnBatchMu.Lock()
	defer a.gnBatchMu.Unlock()
	return a.gnBatchDone != nil
}

// runBatch is the shell every batch shares: run does the work, this
// owns the single-in-flight bookkeeping, the task in the registry and the
// events. The batch waits its turn in its library's queue, then for any job
// still holding the library outside the registry. A requested task waiting
// for the library preempts it: the run stops at its next position, the batch
// goes back into the queue behind that task and, once its turn comes again,
// runs anew over what is still missing.
func (a *App) runBatch(group int, matches []int64, settings analyst.Settings, kind jobs.Kind, run batchRun) {
	ply, _ := settings.Ply()
	if a.db == nil {
		return
	}
	// libs.mu until the batch is registered: a group closed meanwhile finds
	// it to stop.
	a.libs.mu.Lock()
	defer a.libs.mu.Unlock()
	if matches == nil {
		matches = []int64{}
	}
	group, db, err := a.borrowLibraryLocked(group)
	if err != nil {
		a.emitBatch("gammonnet-batch:error", map[string]any{"message": err.Error(), "engine": settings.Engine, "group": group, "matches": matches})
		return
	}

	a.gnBatchMu.Lock()
	if a.gnBatchCancel != nil {
		a.gnBatchCancel()
	}
	ctx, cancel := context.WithCancel(a.batchCtx())
	waiting := func(job string) {
		a.emitBatch("gammonnet-batch:waiting", map[string]any{"job": job, "ply": ply, "engine": settings.Engine, "level": settings.Level, "group": group})
	}
	ctx = database.WaitForDatabase(ctx, waiting)
	task := a.jobs.Start(jobs.Spec{
		Kind: kind, Library: group, Priority: jobs.Background,
		Exclusive: true, Pausable: true, Compute: true, Preemptible: true, Cancel: cancel,
	})
	stopped := make(chan struct{})
	a.gnBatchCancel = cancel
	a.gnBatchDone = stopped
	a.gnBatchGroup = group
	a.gnBatchMu.Unlock()

	go func() {
		// Registered first so it runs last, even after a panic: shutdown
		// waits on it, and the task ends, giving its library back.
		defer close(stopped)
		defer task.Finish(errTaskPanicked)
		defer recoverBackground(a.ctx, "batch analysis")
		defer db.Close() // lets the borrowed library go; closes nothing
		var summary database.GammonNetBatchSummary
		var err error
		for {
			if holder, ok := task.Behind(); ok {
				waiting(jobCode(holder))
			}
			if err = task.Turn(ctx); err != nil {
				break
			}
			runCtx, stopRun := context.WithCancel(ctx)
			bt := &batchTask{job: task, preempt: stopRun, preempted: new(atomic.Bool)}
			var part database.GammonNetBatchSummary
			part, err = run(context.WithValue(runCtx, taskKey{}, bt), db, func(done, total int) {
				task.Progress(done, total)
				a.emitBatch("gammonnet-batch:progress", map[string]any{"done": done, "total": total, "ply": ply, "engine": settings.Engine, "level": settings.Level, "group": group, "matches": matches})
			})
			stopRun()
			summary.Evaluated += part.Evaluated
			summary.Refused += part.Refused
			summary.Failed += part.Failed
			if !bt.preempted.Load() || ctx.Err() != nil {
				break
			}
			task.Requeue()
			err = nil
		}
		if ctx.Err() != nil && err != nil {
			err = context.Canceled
		}
		task.Finish(err)

		// Only if still the batch in flight: a newer one may have replaced it.
		a.gnBatchMu.Lock()
		if a.gnBatchDone == stopped {
			a.gnBatchCancel = nil
			a.gnBatchDone = nil
			a.gnBatchGroup = 0
		}
		a.gnBatchMu.Unlock()

		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				a.emitBatch("gammonnet-batch:cancelled", map[string]any{"group": group, "matches": matches})
				return
			}
			a.emitBatch("gammonnet-batch:error", map[string]any{"message": err.Error(), "engine": settings.Engine, "group": group, "matches": matches})
			return
		}
		a.emitBatch("gammonnet-batch:done", map[string]any{
			"evaluated": summary.Evaluated,
			"refused":   summary.Refused,
			"failed":    summary.Failed,
			"engine":    settings.Engine,
			"group":     group,
			"matches":   matches,
		})
	}()
}

// batchCtx is the Wails context, or a background one before startup
// (context.WithCancel(nil) panics).
func (a *App) batchCtx() context.Context {
	if a.ctx == nil {
		return context.Background()
	}
	return a.ctx
}

// emitBatch emits nothing without a window: EventsEmit on a non-Wails
// context ends the process (ADR-0004).
func (a *App) emitBatch(name string, payload ...any) {
	if hook := a.emitHook.Load(); hook != nil {
		(*hook)(name, payload...)
		return
	}
	if a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, name, payload...)
}

// CancelGammonNetBatch aborts an in-flight batch and returns at once; to wait
// for it to stop, use cancelGammonNetBatch's channel.
func (a *App) CancelGammonNetBatch() {
	a.cancelGammonNetBatch()
}

// cancelGammonNetBatch also returns a channel closed once the batch has
// finished, nil when none was in flight.
func (a *App) cancelGammonNetBatch() <-chan struct{} {
	a.gnBatchMu.Lock()
	defer a.gnBatchMu.Unlock()
	if a.gnBatchCancel != nil {
		a.gnBatchCancel()
		a.gnBatchCancel = nil
	}
	return a.gnBatchDone
}

// stopBackgroundJobs, shutdown's first step, cancels every job and waits (up
// to grace, shared) only for the ones that write the database.
// The bearoff generation never touches it, and waiting for it could hang.
func (a *App) stopBackgroundJobs(grace time.Duration) {
	a.CancelBearoffGeneration()
	a.stopDatabaseJobs(grace)
}

// stopDatabaseJobs cancels every job that writes a library, in any group,
// and waits for them up to grace, shared: before shutdown.
func (a *App) stopDatabaseJobs(grace time.Duration) {
	a.stopGroupJobs(0, grace)
}

// stopGroupJobs is stopDatabaseJobs for the tasks of the registry bound to
// the library of group (0: every group), running or waiting their turn:
// before that library is closed or replaced. A task names the group it
// writes at its start; the rollout and the maintenance run write through the
// bound handle, so they name the group on screen then.
func (a *App) stopGroupJobs(group int, grace time.Duration) {
	// One context for the whole grace period, shared by every task waited on.
	deadline, release := context.WithTimeout(context.Background(), grace)
	defer release()
	a.stopRegisteredJobs(deadline, group, grace)
	// The database's own slot, held by a maintenance pass, is waited for
	// directly: the bound handle is about to change under it.
	if (group == 0 || group == a.shownGroup()) && a.db != nil {
		a.db.StopMaintenance(deadline)
	}
	// The roll map prefetch writes no library and is not waited for; it is
	// stopped with the library on screen, whose table it values its maps by.
	if group == 0 || group == a.shownGroup() {
		a.CancelRollMapPrefetch()
	}
}

// shownGroup is the group on screen, read without libs.mu.
func (a *App) shownGroup() int {
	if id := int(a.libs.shown.Load()); id != 0 {
		return id
	}
	return 1
}
