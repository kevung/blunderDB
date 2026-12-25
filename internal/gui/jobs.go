package gui

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// The registry of durable tasks (ADR-0115): every task that outlives a click
// is listed in a.jobs, and the frontend follows it on one stream:
//
//	jobs:changed jobs.Info, when a task is registered or changes
//	jobs:removed {id}, when a task is no longer listed
//	jobs:cores   JobCores, when the engine's cores in use change
//
// Each task also sends its own events (gammonnet-batch:*, rollout:*,
// rollout-batch:*, maintenance:*, the import progress, bearoff:*,
// sync:status), which the panels of that task read.

// errTaskPanicked ends a task whose goroutine panicked: its library goes to
// the next task in the queue.
var errTaskPanicked = errors.New("the task stopped on an internal error")

// ListJobs returns every task listed, running, waiting or finished.
func (a *App) ListJobs() []jobs.Info { return a.jobs.List() }

// CancelJob stops a task; it reports its end on jobs:changed.
func (a *App) CancelJob(id int64) error { return a.jobs.Cancel(id) }

// PauseJob stops a task at its next checkpoint, or keeps a waiting one from
// taking its turn.
func (a *App) PauseJob(id int64) error { return a.jobs.Pause(id) }

// ResumeJob lets a paused task go on.
func (a *App) ResumeJob(id int64) error { return a.jobs.Resume(id) }

// MoveJob puts a waiting task at index (0 first) of its library's queue.
func (a *App) MoveJob(id int64, index int) error { return a.jobs.Move(id, index) }

// RemoveJob unlists a finished task, or takes a waiting one off its queue.
func (a *App) RemoveJob(id int64) error { return a.jobs.Remove(id) }

// jobsCoresEvent carries the JobCores of the engine's process budget.
const jobsCoresEvent = "jobs:cores"

// JobCores is the engine's core budget (ADR-0093): the tokens taken by the
// searches running, of the process total.
type JobCores struct {
	Used  int `json:"used"`
	Total int `json:"total"`
}

func coresOf(c *gammonnet.Cores) JobCores { return JobCores{Used: c.InUse(), Total: c.Cap()} }

// JobCores returns the engine's cores in use now; jobs:cores follows them.
func (a *App) JobCores() JobCores { return coresOf(gammonnet.ProcessCores()) }

// coresEmitGap bounds the rate of jobs:cores: a search takes and gives back
// tokens many times a second, and the panel only shows the count.
const coresEmitGap = 250 * time.Millisecond

// watchCores sends the cores in use after every change of c, at most once
// per gap, until ctx is done. It waits on the budget's signal, never polls.
func watchCores(ctx context.Context, c *gammonnet.Cores, gap time.Duration, emit func(JobCores)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.Changed():
		}
		emit(coresOf(c))
		select {
		case <-ctx.Done():
			return
		case <-time.After(gap):
		}
	}
}

func (a *App) watchJobCores(ctx context.Context) {
	watchCores(ctx, gammonnet.ProcessCores(), coresEmitGap, func(c JobCores) { a.emitBatch(jobsCoresEvent, c) })
}

// beginVisibleComputation marks a computation whose result is on screen —
// the evaluation, the maps of rolls and of scores — as running until end is
// called: the durable tasks of lower priority yield to it at their
// checkpoints, without polling, and the batch's searches park at their next
// roll to lend it their cores (Cores.Claim).
func (a *App) beginVisibleComputation() (end func()) {
	exit := a.jobs.EnterVisible()
	release := gammonnet.ProcessCores().Claim()
	return func() {
		release()
		exit()
	}
}

// jobCode is the job code of the database's BusyError for a task's kind: the
// one the frontend already names in gammonnet-batch:waiting.
func jobCode(k jobs.Kind) string {
	switch k {
	case jobs.GammonNetMissing, jobs.GammonNetStale, jobs.GammonNetMatch, jobs.Analysis:
		return database.JobGammonNet
	case jobs.Rollout, jobs.RolloutBatch:
		return database.JobRollout
	case jobs.Maintenance, jobs.MatchStatsFill:
		return database.JobMaintenance
	}
	return string(k)
}

// stopRegisteredJobs cancels the tasks of group (0: every library) and waits
// for them, until deadline.
func (a *App) stopRegisteredJobs(deadline context.Context, group int, grace time.Duration) {
	a.analyses.closing(group)
	for _, late := range a.jobs.Stop(deadline, group) {
		slog.Warn("a job writing the database did not stop within the grace period; going ahead",
			"job", string(late.Kind), "id", late.ID, "grace", grace)
	}
}

// trackDirectTask lists the work the frontend calls directly on the bound
// handle — the import of one file or of a library, a repair — as a task of
// the library on screen (database.TaskTracker).
func (a *App) trackDirectTask(kind, label string, cancel func()) func(err error) {
	task := a.jobs.Start(jobs.Spec{
		Kind: jobs.Kind(kind), Label: label, Library: a.shownGroup(), Priority: jobs.Requested, Cancel: cancel,
	})
	return task.Finish
}
