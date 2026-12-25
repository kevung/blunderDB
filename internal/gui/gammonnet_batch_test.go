package gui

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// batchStep runs one position's yield of a batch registered as task, and
// closes the returned channel once the batch may analyse it.
func batchStep(a *App, task *jobs.Job) <-chan struct{} {
	ctx := context.WithValue(context.Background(), taskKey{},
		&batchTask{job: task, preempt: func() {}, preempted: &atomic.Bool{}})
	passed := make(chan struct{})
	go func() { a.batchYield(ctx)(); close(passed) }()
	return passed
}

// Every search on screen — the panel's evaluation, the roll map, the score
// map — holds a background batch before its next position, and lets it go
// on once it ends; a superseded search no longer holds it, the newer does.
func TestInteractiveSearch_HoldsTheBackgroundBatchUntilItEnds(t *testing.T) {
	a := NewApp(nil)
	task := a.jobs.Start(jobs.Spec{Kind: jobs.GammonNetMissing, Library: 1, Priority: jobs.Background, Compute: true, Pausable: true})
	defer task.Finish(nil)

	held := func(passed <-chan struct{}) {
		t.Helper()
		select {
		case <-passed:
			t.Fatal("the batch went on under a visible computation")
		case <-time.After(30 * time.Millisecond):
		}
	}
	released := func(passed <-chan struct{}) {
		t.Helper()
		select {
		case <-passed:
		case <-time.After(5 * time.Second):
			t.Fatal("the batch stayed held once the visible computation ended")
		}
	}

	for _, owner := range []*uint64{nil, &a.gnRollMapSeq, &a.gnScoreMapSeq} {
		_, end := a.beginInteractiveSearch(owner)
		passed := batchStep(a, task)
		held(passed)
		end()
		end() // a deferred end after the explicit one releases nothing twice
		released(passed)
	}

	_, endOld := a.beginEvaluationAtRest()
	_, endNew := a.beginInteractiveSearch(&a.gnRollMapSeq)
	if !endOld() {
		t.Fatal("the superseded search was not cancelled")
	}
	passed := batchStep(a, task)
	held(passed)
	endNew()
	released(passed)
}

// A search whose goroutine panics still gives the batch back: end is
// deferred before the recovery.
func TestInteractiveSearch_PanicReleasesTheBatch(t *testing.T) {
	a := NewApp(nil)
	task := a.jobs.Start(jobs.Spec{Kind: jobs.GammonNetMissing, Library: 1, Priority: jobs.Background, Compute: true, Pausable: true})
	defer task.Finish(nil)

	_, end := a.beginEvaluationAtRest()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = recover() }()
		defer end()
		panic("search broke")
	}()
	<-done
	select {
	case <-batchStep(a, task):
	case <-time.After(5 * time.Second):
		t.Fatal("a panicked search kept the batch held")
	}
}

// TestStartEngineBatchNoopWithoutDatabase: NewApp(nil) must never panic.
func TestStartEngineBatchNoopWithoutDatabase(t *testing.T) {
	a := NewApp(nil)
	a.ctx = context.Background()
	a.StartEngineBatch(analyst.Settings{Engine: "Grebe", Level: "Smart"}) // must return without panicking, nothing to assert on
	a.CancelGammonNetBatch()                                              // likewise: no batch in flight, must be a quiet no-op
}

// parkedBatch starts, in the group on screen, a batch whose searches yield
// like the real one's (a token held with HoldBackground, an evaluator bound to
// the batch's context that yields to the process budget), opens a visible
// computation once it searches, and returns when the batch is parked behind
// it. ended closes once the batch's run has returned, its goroutine gone.
func parkedBatch(t *testing.T, a *App) (ended <-chan struct{}, endVisible func() bool) {
	t.Helper()
	pos, err := domain.DecodeXGID(mapsOpeningXGID)
	if err != nil {
		t.Fatal(err)
	}
	// The first search of the process loads the engine's tables, a step it does not
	// park in.
	if _, err := analyst.Analyze(nil, pos, nil, analyst.Settings{Engine: "Grebe", Level: "Quick"}); err != nil {
		t.Fatal(err)
	}
	cores := cores.Process()
	searching := make(chan struct{})
	done := make(chan struct{})
	runBatch(a, analyst.Settings{Engine: "Grebe", Level: "Smart"}, jobs.GammonNetMissing, func(ctx context.Context, _ *database.Database, _ func(int, int)) (database.GammonNetBatchSummary, error) {
		defer close(done)
		smart := analyst.Settings{Engine: "Grebe", Level: "Smart"}
		ev, err := smart.NewEvaluator(analyst.Budget{Yields: true})
		if err != nil {
			return database.GammonNetBatchSummary{}, err
		}
		defer ev.Bind(ctx)()
		var once sync.Once
		for {
			release, err := cores.HoldBackground(ctx)
			if err != nil {
				return database.GammonNetBatchSummary{}, err
			}
			once.Do(func() { close(searching) })
			_, err = ev.Evaluate(pos, nil, smart)
			release()
			if err != nil {
				return database.GammonNetBatchSummary{}, err
			}
		}
	})
	<-searching
	_, endVisible = a.beginInteractiveSearch(&a.gnRollMapSeq)
	// Left open by a failure, the claim would hang every later test.
	t.Cleanup(func() { endVisible() })
	deadline := time.After(time.Minute)
	for {
		// Parked inside a search, where the goroutine waiting for its helpers keeps
		// its token, or barred between two positions, holding none.
		if held, parked, _ := cores.Counts(); parked > 0 || held == 0 {
			break
		}
		select {
		case <-cores.Changed():
		case <-deadline:
			t.Fatalf("the batch never parked behind the visible computation (in use %d)", cores.InUse())
		}
	}
	return done, endVisible
}

// Stopping a library's tasks while its batch is parked behind a visible
// computation stops the batch at once, the map still on screen: the park
// wakes on the batch's context, not only when the claim ends.
func TestStopGroupJobs_StopsABatchParkedBehindAVisibleComputation(t *testing.T) {
	for _, path := range []string{"switch", "close"} {
		t.Run(path, func(t *testing.T) {
			a, _ := twoGroups(t)
			ended, endVisible := parkedBatch(t, a)
			defer endVisible()
			start := time.Now()
			switch path {
			case "switch": // what the database's before-switch hook runs
				a.stopGroupJobs(a.shownGroup(), shutdownJobGrace)
			case "close":
				if err := a.ActivateLibraryGroup(2); err != nil {
					t.Fatal(err)
				}
				if err := a.CloseLibraryGroup(1); err != nil {
					t.Fatal(err)
				}
			}
			elapsed := time.Since(start)
			select {
			case <-ended:
			default:
				t.Fatalf("the batch survived the stop (after %s)", elapsed)
			}
			if elapsed > shutdownJobGrace/5 {
				t.Fatalf("stopping took %s, the grace is %s", elapsed, shutdownJobGrace)
			}
		})
	}
}

// A batch is running from the moment Start returns, not once its goroutine
// is scheduled; a batch over nothing may already have ended by then, so the
// run is held open.
func TestGammonNetBatch_RunsFromTheReturnOfStart(t *testing.T) {
	a := memoryApp(t)
	release := make(chan struct{})
	runBatch(a, analyst.Settings{Engine: "Grebe", Level: "Smart"}, jobs.GammonNetMissing, func(ctx context.Context, _ *database.Database, _ func(int, int)) (database.GammonNetBatchSummary, error) {
		<-release
		return database.GammonNetBatchSummary{}, nil
	})
	if !a.GammonNetBatchRunning() {
		t.Error("a batch just started is not running")
	}
	close(release)
}

// A batch scoped to Matches names them in every event, so a caller waiting
// on its own Matches tells them from a batch started elsewhere; while it
// runs, and a library batch names none.
func TestGammonNetBatch_EventsNameTheirMatches(t *testing.T) {
	a := memoryApp(t)
	events := recordEvents(a, nil)
	ids := []int64{11, 12}
	a.StartEngineMatchesBatch(ids, analyst.Settings{Engine: "Grebe", Level: "Smart"})
	for {
		e, seen := lastEvent(t, events)
		if !strings.HasPrefix(e.name, "gammonnet-batch:") || e.name == "gammonnet-batch:waiting" {
			continue
		}
		p, ok := e.payload.(map[string]any)
		if !ok {
			t.Fatalf("%s payload %T, want a map", e.name, e.payload)
		}
		if got, _ := p["matches"].([]int64); !slices.Equal(got, ids) {
			t.Errorf("%s names matches %v, want %v", e.name, p["matches"], ids)
		}
		if e.name == "gammonnet-batch:progress" {
			continue
		}
		if e.name != "gammonnet-batch:done" && e.name != "gammonnet-batch:error" {
			t.Fatalf("events %v ended with %s", seen, e.name)
		}
		break
	}
	waitIdle := time.After(10 * time.Second)
	for a.GammonNetBatchRunning() {
		select {
		case <-waitIdle:
			t.Fatal("the batch ended but still runs")
		case <-time.After(time.Millisecond):
		}
	}

	a.StartEngineBatch(analyst.Settings{Engine: "Grebe", Level: "Smart"})
	for {
		e, _ := lastEvent(t, events)
		if e.name == "gammonnet-batch:done" || e.name == "gammonnet-batch:error" || e.name == "gammonnet-batch:cancelled" {
			if got, _ := e.payload.(map[string]any)["matches"].([]int64); got == nil || len(got) != 0 {
				t.Errorf("a library batch names matches %v, want none", got)
			}
			return
		}
	}
}
