package gui

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// analyzeSome is a batch stopped by nothing but its context, after one position
// written: what a closing finds.
func analyzeSome(started chan<- struct{}, scope batch.Scope) batchRun {
	return func(ctx context.Context, db *database.Database, progress func(int, int)) (database.GammonNetBatchSummary, error) {
		one := batch.Scope{Positions: scope.Positions[:1], Cover: scope.Cover}
		sum, err := database.Analyze(ctx, db, database.AnalysisRun{Scope: one, Settings: fakeQuick, Progress: progress})
		if err != nil {
			return sum, err
		}
		close(started)
		<-ctx.Done()
		return sum, ctx.Err()
	}
}

func interruptedOf(t *testing.T, a *App) []InterruptedAnalysis {
	t.Helper()
	list, err := a.InterruptedAnalyses()
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// An analysis the closing cut short is offered once the library is open again,
// and evaluates only what was left.
func TestInterruptedAnalysisResumes(t *testing.T) {
	a, some := analysedApp(t)
	a.interrupted.path = filepath.Join(t.TempDir(), "analyses.json")
	scope := batch.Scope{Positions: some, Cover: batch.Other}
	started := make(chan struct{})
	if _, err := a.launch(analysisSpec{settings: fakeQuick, kind: jobs.Analysis, label: "Ann", scope: scope, work: analyzeSome(started, scope)}); err != nil {
		t.Fatal(err)
	}
	<-started
	if list := interruptedOf(t, a); len(list) != 0 {
		t.Fatalf("a running analysis is offered: %+v", list)
	}
	a.stopGroupJobs(0, 10*time.Second)

	next := NewApp(a.db)
	next.interrupted.path = a.interrupted.path
	list := interruptedOf(t, next)
	if len(list) != 1 || list[0].Label != "Ann" || list[0].Detail.Engine != fakeQuick.Engine || list[0].Detail.ReachCount != len(some) {
		t.Fatalf("%+v", list)
	}
	id, err := next.ResumeAnalysis(list[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if info, detail := ended(t, next, id); info.State != jobs.Done || info.Total != len(some)-1 || detail.Evaluated != len(some)-1 {
		t.Errorf("%+v %+v", info, detail)
	}
	if list := interruptedOf(t, next); len(list) != 0 {
		t.Errorf("a finished analysis is still offered: %+v", list)
	}
}

// Cancelled by the user, an analysis is not offered again; what is offered can
// be put aside.
func TestCancelledAnalysisIsNotInterrupted(t *testing.T) {
	a, some := analysedApp(t)
	a.interrupted.path = filepath.Join(t.TempDir(), "analyses.json")
	scope := batch.Scope{Positions: some, Cover: batch.Other}
	run := func() int64 {
		started := make(chan struct{})
		id, err := a.launch(analysisSpec{settings: fakeQuick, kind: jobs.Analysis, scope: scope, work: analyzeSome(started, scope)})
		if err != nil {
			t.Fatal(err)
		}
		<-started
		return id
	}
	id := run()
	if err := a.CancelJob(id); err != nil {
		t.Fatal(err)
	}
	a.stopGroupJobs(0, 10*time.Second) // the closing comes second
	ended(t, a, id)
	if list := interruptedOf(t, a); len(list) != 0 {
		t.Fatalf("%+v", list)
	}
}

// Another library at the same path is never offered an analysis, nor given it.
func TestInterruptedAnalysisStaysWithItsLibrary(t *testing.T) {
	a, some := analysedApp(t)
	a.interrupted.path = filepath.Join(t.TempDir(), "analyses.json")
	print, err := database.FingerprintOf(context.Background(), a.db)
	if err != nil {
		t.Fatal(err)
	}
	for id := range print {
		print[id]++
		break
	}
	id, err := a.interrupted.add(interruptedAnalysis{Library: libraryFile(a.db), Print: print, Scope: batch.Scope{Positions: some}, Settings: fakeQuick, Kind: jobs.Analysis})
	if err != nil {
		t.Fatal(err)
	}
	if list := interruptedOf(t, a); len(list) != 0 {
		t.Errorf("offered: %+v", list)
	}
	if _, err := a.ResumeAnalysis(id); !errors.Is(err, ErrAnotherLibrary) {
		t.Errorf("resumed: %v", err)
	}
	if err := a.ForgetAnalysis(id); err != nil || len(a.interrupted.entries()) != 0 {
		t.Errorf("not forgotten: %v", err)
	}
}

// Paused, an analysis lets the next one through; resumed, it does what is left
// and counts all it did.
func TestPausedAnalysisLetsTheNextThrough(t *testing.T) {
	a, some := analysedApp(t)
	reached, goOn := make(chan struct{}), make(chan struct{})
	first := true
	work := func(ctx context.Context, db *database.Database, progress func(int, int)) (database.GammonNetBatchSummary, error) {
		if first {
			first = false
			close(reached)
			<-goOn
			a.batchYield(ctx)()
			return database.GammonNetBatchSummary{Evaluated: 3}, ctx.Err()
		}
		progress(2, 2)
		return database.GammonNetBatchSummary{Evaluated: 2}, nil
	}
	paused, err := a.launch(analysisSpec{settings: fakeQuick, kind: jobs.Analysis, work: work})
	if err != nil {
		t.Fatal(err)
	}
	<-reached
	if err := a.PauseJob(paused); err != nil {
		t.Fatal(err)
	}
	close(goOn)
	next, err := a.StartAnalysis(AnalysisRequest{Scope: batch.Scope{Positions: some, Cover: batch.Other}, Settings: fakeQuick})
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := ended(t, a, next); info.State != jobs.Done {
		t.Fatalf("the next analysis: %+v", info)
	}
	for _, info := range a.ListJobs() {
		if info.ID == paused && info.State != jobs.Paused {
			t.Errorf("the paused one is %s", info.State)
		}
	}
	if err := a.ResumeJob(paused); err != nil {
		t.Fatal(err)
	}
	if info, _ := ended(t, a, paused); info.State != jobs.Done || info.Done != 5 || info.Total != 5 {
		t.Errorf("%+v", info)
	}
}
