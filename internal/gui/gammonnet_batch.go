package gui

import (
	"context"
	"errors"
	"log/slog"
	goruntime "runtime"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// The gammonNet batch (ADR-0013): the loops live on *database.Database, shared
// with the CLI and daemon; this file is the GUI shell and its events:
//
//	gammonnet-batch:waiting   {job, engine, level, group}
//	gammonnet-batch:progress  {done, total, engine, level, group, matches}
//	gammonnet-batch:done      {evaluated, builtInMet, refused, refusedRange, failed,
//	                          noMove, errors, engine, group, matches}
//	gammonnet-batch:cancelled {group, matches}
//	gammonnet-batch:error     {message, engine, group, matches}
//
//	analysis:rate             AnalysisRate, the speed a run has shown
//
// The events keep gammonNet's name whichever engine runs: engine and level say
// which.
//
// group is the library group the batch analyses: it runs on a handle borrowed
// from that library (libraries.go), so it keeps analysing it when another
// group comes on screen. matches names the Matches a batch scoped to them
// analyses, empty for the library's: a batch started replaces the one in
// flight, so a caller waiting on its own Matches recognises its events.

// batchRun is the work of one batch, on the library handle it is given. ctx
// carries the batch's task (taskFrom), at whose checkpoint the batch yields
// before each position.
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

// StartEngineBatch analyses every position without an analysis with the engine
// and level of settings, in the background, cancelling any batch in flight.
// No-op when db is nil. While another task writes the library it waits its turn
// in the library's queue (ADR-0115). An engine or a level this build does not
// have ends in "gammonnet-batch:error".
func (a *App) StartEngineBatch(settings analyst.Settings) {
	a.QueueEngineBatchIn(0, settings)
}

// QueueEngineBatchIn is StartEngineBatch for the library of group, on screen or
// not: an import that finished in a group the user left analyses that group's
// library, not the one shown. Group 0 is the library on screen.
func (a *App) QueueEngineBatchIn(group int, settings analyst.Settings) {
	if s, ok := a.batchSettings(group, nil, settings); ok {
		a.runLibraryBatch(analysisSpec{group: group, settings: s, kind: jobs.GammonNetMissing})
	}
}

// batchSettings is chosenSettings, a mistake emitted as the batch's error.
func (a *App) batchSettings(group int, matches []int64, settings analyst.Settings) (analyst.Settings, bool) {
	s, err := chosenSettings(settings, true)
	if err != nil {
		if matches == nil {
			matches = []int64{}
		}
		a.emitBatch("gammonnet-batch:error", map[string]any{"message": err.Error(), "engine": settings.Engine, "group": group, "matches": matches})
	}
	return s, err == nil
}

// StartEngineStaleBatch re-runs a chosen engine on the positions whose entries
// of its own are stale at the level asked for; the other engines' stay.
func (a *App) StartEngineStaleBatch(settings analyst.Settings) {
	s, ok := a.batchSettings(0, nil, settings)
	if !ok {
		return
	}
	a.runLibraryBatch(analysisSpec{settings: s, kind: jobs.GammonNetStale, scope: batch.Scope{Cover: batch.Stale}})
}

// StartEngineMatchesBatch is StartEngineBatch scoped to matches: the
// analysis of a match just transcribed, or of the games of a Duel series. One
// batch over all of them, rather than each cancelling the last; progress counts
// across them.
func (a *App) StartEngineMatchesBatch(matchIDs []int64, settings analyst.Settings) {
	ids := append([]int64{}, matchIDs...)
	s, ok := a.batchSettings(0, ids, settings)
	if !ok {
		return
	}
	if len(ids) == 0 {
		return // an empty reach would read as the whole library
	}
	a.runLibraryBatch(analysisSpec{settings: s, kind: jobs.GammonNetMatch, scope: batch.Scope{Matches: ids}})
}

// runLibraryBatch runs an automatic batch: it reports its refusal on the
// batch's error event.
func (a *App) runLibraryBatch(spec analysisSpec) {
	if a.db == nil {
		return
	}
	spec.replaces, spec.priority = true, jobs.Background
	if group, _, err := a.startAnalysis(spec); err != nil {
		a.emitBatch("gammonnet-batch:error", map[string]any{"message": err.Error(), "engine": spec.settings.Engine, "group": group, "matches": spec.matches()})
	}
}

// GammonNetBatchRunning reports whether a batch is in flight, a cancelled one
// still stopping included: starting another would cancel it.
func (a *App) GammonNetBatchRunning() bool {
	a.gnBatchMu.Lock()
	defer a.gnBatchMu.Unlock()
	return a.gnBatchDone != nil
}

// startAnalysis is the shell every batch shares: it owns the task in the
// registry, the single-in-flight bookkeeping of the automatic batches, the
// events and the record of what was done. The batch waits its turn in its
// library's queue, then for any job still holding the library outside the
// registry. A requested task waiting for the library preempts a background
// batch: the run stops at its next position, the batch goes back into the queue
// behind that task and, once its turn comes again, runs anew over what is still
// to do.
//
// It returns the group and the task's id.
func (a *App) startAnalysis(spec analysisSpec) (int, int64, error) {
	settings := spec.settings
	// libs.mu until the batch is registered: a group closed meanwhile finds
	// it to stop.
	a.libs.mu.Lock()
	defer a.libs.mu.Unlock()
	matches := spec.matches()
	var group int
	var db *database.Database
	var err error
	if spec.opening != nil {
		group, db, err = a.borrowOpeningLocked(spec.group, *spec.opening)
	} else {
		group, db, err = a.borrowLibraryLocked(spec.group)
	}
	if err != nil {
		return group, 0, err
	}
	spec.group = group

	a.gnBatchMu.Lock()
	if spec.replaces && a.gnBatchCancel != nil {
		a.gnBatchCancel()
	}
	ctx, cancel := context.WithCancel(a.batchCtx())
	waiting := func(job string) {
		// The status bar follows the batch running: one the user launched
		// behind it waits in the task list alone.
		if spec.replaces {
			a.emitBatch("gammonnet-batch:waiting", map[string]any{"job": job, "engine": settings.Engine, "level": settings.Level, "rollout": spec.rollout, "group": group})
		}
	}
	ctx = database.WaitForDatabase(ctx, waiting)
	if spec.label == "" {
		spec.label = database.ScopeName(ctx, db, spec.scope)
	}
	run := &analysisRun{spec: spec, opening: database.Opening(db)}
	run.record.Restore(spec.record)
	stopTask := func() {
		run.stop.CompareAndSwap(0, stoppedByUser)
		cancel()
	}
	task := a.jobs.Start(jobs.Spec{
		Kind: spec.kind, Label: spec.label, Library: group, Priority: spec.priority,
		Exclusive: true, Pausable: true, Compute: true, Preemptible: true, Cancel: stopTask,
	})
	run.task = task
	a.analyses.add(task.ID(), run)
	task.Describe(0, 0, run.detail())
	stopped := make(chan struct{})
	if spec.replaces {
		a.gnBatchCancel = stopTask
		a.gnBatchDone = stopped
		a.gnBatchGroup = group
	}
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
		a.logStart(ctx, run, db)
		ran, done, total := false, 0, 0
		for {
			if holder, ok := task.Behind(); ok {
				waiting(jobCode(holder))
			}
			if err = task.Turn(ctx); err != nil {
				break
			}
			ran = true
			runCtx, stopRun := context.WithCancel(ctx)
			bt := &batchTask{job: task, preempt: stopRun, preempted: new(atomic.Bool)}
			runCtx = context.WithValue(runCtx, taskKey{}, bt)
			work := spec.work
			if work == nil {
				yield := a.batchYield(runCtx)
				work = func(ctx context.Context, db *database.Database, progress func(done, total int)) (database.GammonNetBatchSummary, error) {
					return database.Analyze(ctx, db, database.AnalysisRun{
						Scope: spec.scope, Resumed: spec.resumed, Settings: settings, Rollout: spec.rolling(), Jobs: goruntime.NumCPU(), Record: &run.record,
						Yield: func() { run.pace.Held(yield) }, Progress: progress, Pace: &run.pace,
					})
				}
			}
			var part database.GammonNetBatchSummary
			// What was evaluated before the batch gave its turn away stays counted.
			before := summary.Evaluated
			part, err = work(runCtx, db, func(d, t int) {
				d, t = before+d, before+t
				done, total = d, t
				task.Describe(d, t, run.detail())
				a.emitBatch("gammonnet-batch:progress", map[string]any{"done": d, "total": t, "engine": settings.Engine, "level": settings.Level, "rollout": spec.rollout, "group": group, "matches": matches})
			})
			stopRun()
			if rate := run.pace.Speeds(); rate != nil {
				a.emitBatch(analysisRateEvent, AnalysisRate{Engine: settings.Engine, Level: spec.rateLevel(), PerSecond: rate})
			}
			summary.Add(part)
			if !bt.preempted.Load() || ctx.Err() != nil {
				break
			}
			task.Requeue()
			err = nil
		}
		if ctx.Err() != nil && err != nil {
			err = context.Canceled
		}
		if run.findErrors(db) {
			task.Describe(done, total, run.detail())
		}
		a.logEnd(run, err, done, total)
		task.Finish(err)
		// A restart that found nothing leaves no row without a number: the task
		// it ran again says it has nothing left.
		nothingLeft := err == nil && spec.restartOf != 0 && total == 0
		if err == nil {
			a.markCovered(run)
		}
		if nothingLeft {
			a.markCaughtUp(spec.restartOf)
			if rerr := a.jobs.Remove(task.ID()); rerr != nil {
				slog.Warn("analysis: unlisting an empty restart failed", "error", rerr)
			}
		}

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
				if ran || spec.replaces {
					a.emitBatch("gammonnet-batch:cancelled", map[string]any{"group": group, "matches": matches})
				}
				return
			}
			a.emitBatch("gammonnet-batch:error", map[string]any{"message": err.Error(), "engine": settings.Engine, "group": group, "matches": matches})
			return
		}
		// Refusals and failures are the record's: a batch that gave its turn
		// away met them twice.
		tally := run.record.Tally()
		// What was done before the interruption counts as done.
		evaluated := summary.Evaluated
		if spec.record != nil {
			evaluated = tally.Evaluated
		}
		a.emitBatch("gammonnet-batch:done", map[string]any{
			"evaluated":  evaluated,
			"caughtUp":   nothingLeft,
			"builtInMet": tally.BuiltInMET,
			"refused":    tally.Refused, "refusedRange": summary.RefusedRange,
			"failed":  tally.Failed,
			"noMove":  tally.NoMove,
			"errors":  tally.Errors,
			"engine":  settings.Engine,
			"rollout": spec.rollout,
			"group":   group,
			"matches": matches,
		})
	}()
	return group, task.ID(), nil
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
