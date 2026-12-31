package gui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// runBatch runs run as an automatic batch of the library on screen.
func runBatch(a *App, settings analyst.Settings, kind jobs.Kind, run batchRun) {
	a.runLibraryBatch(analysisSpec{settings: settings, kind: kind, work: run})
}

// matchLibrary is the file of a library holding one XG match, imported once for
// every test that wants one.
var matchLibrary = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "blunderdb-analyses")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "lib.db")
	db := database.NewDatabase()
	if err := db.SetupDatabase(path); err != nil {
		return nil, err
	}
	_, err = db.ImportXGMatch(filepath.Join("..", "..", "testdata", "test.xg"))
	if err := errors.Join(err, db.Close()); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
})

// analysedApp is an app on a file library holding one XG match, and a few of
// its positions, errors among them: a whole match is a minute's writing under
// the race detector.
func analysedApp(t *testing.T) (*App, []int64) {
	t.Helper()
	analysttest.Register(t, &analysttest.Fake{})
	file, err := matchLibrary()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "lib.db")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	db := database.NewDatabase()
	if err := db.OpenDatabase(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a := NewApp(db)
	all, err := a.AnalysisScopeIDs(AnalysisRequest{Scope: batch.Scope{Cover: batch.Other}, Settings: fakeQuick})
	if err != nil {
		t.Fatal(err)
	}
	errs, err := database.ErrorsAmong(context.Background(), db, all)
	if err != nil || len(errs) < 2 || len(all) < 8 {
		t.Fatalf("%d positions, %d errors, %v", len(all), len(errs), err)
	}
	some := append(slices.Clone(errs[:2]), all[:6]...)
	slices.Sort(some)
	return a, slices.Compact(some)
}

// unlisted waits for the task to leave the list.
func unlisted(t *testing.T, a *App, id int64) {
	t.Helper()
	deadline := time.After(30 * time.Second)
	for slices.ContainsFunc(a.ListJobs(), func(j jobs.Info) bool { return j.ID == id }) {
		select {
		case <-deadline:
			t.Fatal("the task stayed listed")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// ended waits for the task and returns it as listed.
func ended(t *testing.T, a *App, id int64) (jobs.Info, AnalysisDetail) {
	t.Helper()
	deadline := time.After(30 * time.Second)
	for {
		for _, j := range a.ListJobs() {
			if j.ID == id && j.State.Finished() {
				d, _ := j.Detail.(AnalysisDetail)
				return j, d
			}
		}
		select {
		case <-deadline:
			t.Fatal("the analysis never ended")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

var fakeQuick = analyst.Settings{Engine: analysttest.Name, Level: "Quick"}

// An analysis of a match counts beforehand what it evaluates, names its engine
// from the start, and opens afterwards what it evaluated and the errors there;
// run again, nothing is left.
func TestAnalysisLeadsToItsResult(t *testing.T) {
	a, some := analysedApp(t)
	req := AnalysisRequest{Scope: batch.Scope{Positions: some, Cover: batch.Other}, Settings: fakeQuick, Label: "A – B"}
	announced, err := a.AnalysisScopeIDs(req)
	if err != nil || len(announced) == 0 {
		t.Fatalf("announced %v, %v", announced, err)
	}
	id, err := a.StartAnalysis(req)
	if err != nil {
		t.Fatal(err)
	}
	if first := a.ListJobs()[0]; first.Label != "A – B" || first.Kind != jobs.Analysis || first.Detail.(AnalysisDetail).Engine != analysttest.Name {
		t.Errorf("listed as %+v", first)
	}
	info, detail := ended(t, a, id)
	if info.State != jobs.Done || detail.Evaluated != len(announced) || detail.Errors == 0 {
		t.Fatalf("%+v", info)
	}
	done, err := a.AnalysisIDs(id, string(batch.PartEvaluated))
	if err != nil || !slices.Equal(done, announced) {
		t.Errorf("evaluated %v, %v; announced %v", done, err, announced)
	}
	errs, err := a.AnalysisIDs(id, string(batch.PartErrors))
	if err != nil || len(errs) != detail.Errors {
		t.Errorf("errors %v, %v; counted %d", errs, err, detail.Errors)
	}
	// Run again with nothing left: no row without a number stays, and the task
	// says it has nothing left.
	again, err := a.RestartAnalysis(id)
	if err != nil {
		t.Fatal(err)
	}
	unlisted(t, a, again)
	if _, detail := ended(t, a, id); !detail.CaughtUp {
		t.Errorf("still offered to run again: %+v", detail)
	}
	if err := a.RemoveJob(id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AnalysisIDs(id, string(batch.PartEvaluated)); !errors.Is(err, jobs.ErrUnknown) {
		t.Errorf("a task no longer listed: %v", err)
	}
}

// What a stopped analysis did stays open to the user, whatever stopped it, and
// running it again resumes.
func TestStoppedAnalysisKeepsWhatItDid(t *testing.T) {
	for name, stop := range map[string]error{"cancelled": context.Canceled, "error": errors.New("disk full")} {
		t.Run(name, func(t *testing.T) {
			a, some := analysedApp(t)
			spec := analysisSpec{scope: batch.Scope{Positions: some, Cover: batch.Other}, settings: fakeQuick, kind: jobs.Analysis, label: "x"}
			all, err := a.AnalysisScopeIDs(AnalysisRequest{Scope: spec.scope, Settings: fakeQuick})
			if err != nil {
				t.Fatal(err)
			}
			part := all[:3]
			spec.work = func(ctx context.Context, db *database.Database, _ func(int, int)) (database.GammonNetBatchSummary, error) {
				r, err := a.analyses.get(a.ListJobs()[0].ID)
				if err != nil {
					return database.GammonNetBatchSummary{}, err
				}
				sum, err := database.Analyze(ctx, db, database.AnalysisRun{Scope: batch.Scope{Positions: part, Cover: batch.Other}, Settings: fakeQuick, Record: &r.record})
				if err != nil {
					return sum, err
				}
				return sum, stop
			}
			id, err := a.launch(spec)
			if err != nil {
				t.Fatal(err)
			}
			info, detail := ended(t, a, id)
			if string(info.State) != name || (name == "error") != (info.Error == "disk full") {
				t.Errorf("ended as %s, %q", info.State, info.Error)
			}
			if got, err := a.AnalysisIDs(id, string(batch.PartEvaluated)); err != nil || !slices.Equal(got, part) || detail.Evaluated != len(part) {
				t.Errorf("kept %v, %v, counted %d; want %v", got, err, detail.Evaluated, part)
			}
			r, err := a.analyses.get(id)
			if err != nil {
				t.Fatal(err)
			}
			r.spec.work = nil
			again, err := a.RestartAnalysis(id)
			if err != nil {
				t.Fatal(err)
			}
			if _, detail := ended(t, a, again); detail.Evaluated != len(all)-len(part) {
				t.Errorf("run again: %+v, want the %d left", detail, len(all)-len(part))
			}
			// The run that caught up leaves nothing for the first one to do.
			deadline := time.After(10 * time.Second)
			for _, d := ended(t, a, id); !d.CaughtUp; _, d = ended(t, a, id) {
				select {
				case <-deadline:
					t.Fatalf("still offered to run again: %+v", d)
				case <-time.After(5 * time.Millisecond):
				}
			}
		})
	}
}

// The ids of a task name positions of the file it worked on: once its group
// has opened another, they open nothing and the task does not restart there.
func TestAnalysisOfALibraryLeft(t *testing.T) {
	a, some := analysedApp(t)
	id, err := a.StartAnalysis(AnalysisRequest{Scope: batch.Scope{Positions: some, Cover: batch.Other}, Settings: fakeQuick})
	if err != nil {
		t.Fatal(err)
	}
	ended(t, a, id)
	// Created again under the same name: the ids name nothing there.
	if err := a.db.SetupDatabase(database.OpenPath(a.db)); err != nil {
		t.Fatal(err)
	}
	if ids, err := a.AnalysisIDs(id, string(batch.PartEvaluated)); !errors.Is(err, ErrAnotherLibrary) {
		t.Errorf("%v, %v; want ErrAnotherLibrary", ids, err)
	}
	if _, err := a.RestartAnalysis(id); !errors.Is(err, ErrAnotherLibrary) {
		t.Errorf("restart: %v, want ErrAnotherLibrary", err)
	}
}

// The user's analyses queue one behind the other; only automatic batches
// replace each other, and none of them stops an analysis asked for.
func TestAnalysesQueueInsteadOfReplacing(t *testing.T) {
	a := memoryApp(t)
	release := make(chan struct{})
	hold := func(ctx context.Context, _ *database.Database, _ func(int, int)) (database.GammonNetBatchSummary, error) {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return database.GammonNetBatchSummary{}, ctx.Err()
	}
	var ids []int64
	for range 2 {
		id, err := a.launch(analysisSpec{settings: fakeQuick, kind: jobs.Analysis, work: hold})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	runBatch(a, fakeQuick, jobs.GammonNetMissing, hold)
	runBatch(a, fakeQuick, jobs.GammonNetMissing, hold)
	close(release)
	for _, id := range ids {
		if info, _ := ended(t, a, id); info.State != jobs.Done {
			t.Errorf("task %d ended as %s", id, info.State)
		}
	}
}

// Its match deleted, a task counts what its lists still open.
func TestAnalysisOfAMatchDeleted(t *testing.T) {
	a, some := analysedApp(t)
	id, err := a.StartAnalysis(AnalysisRequest{Scope: batch.Scope{Positions: some, Cover: batch.Other}, Settings: fakeQuick})
	if err != nil {
		t.Fatal(err)
	}
	if _, detail := ended(t, a, id); detail.Evaluated == 0 {
		t.Fatalf("%+v", detail)
	}
	matches, err := a.db.GetAllMatches()
	if err != nil || len(matches) != 1 {
		t.Fatal(matches, err)
	}
	if err := a.db.DeleteMatch(matches[0].ID); err != nil {
		t.Fatal(err)
	}
	ids, err := a.AnalysisIDs(id, string(batch.PartEvaluated))
	if err != nil {
		t.Fatal(err)
	}
	if info, detail := ended(t, a, id); detail.Evaluated != len(ids) || len(ids) == len(some) || detail.Errors != 0 || info.Done != info.Total {
		t.Errorf("%d listed, counted %+v of %+v", len(ids), detail, info)
	}
}

// The rolls without a legal play a deleted match took with it leave the counts too.
func TestNoMoveOfAMatchDeleted(t *testing.T) {
	a, some := analysedApp(t)
	id, err := a.launch(analysisSpec{settings: fakeQuick, kind: jobs.Analysis, scope: batch.Scope{Positions: some}, work: func(context.Context, *database.Database, func(int, int)) (database.GammonNetBatchSummary, error) {
		return database.GammonNetBatchSummary{}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	ended(t, a, id)
	run, err := a.analyses.get(id)
	if err != nil {
		t.Fatal(err)
	}
	const gone = 1 << 40
	run.record.Note(gone, batch.Refused, analyst.ReasonNoMove)
	if ids, err := a.AnalysisIDs(id, string(batch.PartNoMove)); err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
	if n := run.record.Tally().NoMove; n != 0 {
		t.Errorf("%d still counted", n)
	}
}

// A choice made while the last one is still being read stops that reading; the
// other cover's goes on.
func TestScopeReadsKeepTheLastOfACover(t *testing.T) {
	var r scopeReads
	missing, doneMissing := r.begin(context.Background(), batch.Missing)
	first, doneFirst := r.begin(context.Background(), batch.Other)
	second, _ := r.begin(context.Background(), batch.Other)
	if first.Err() == nil || second.Err() != nil || missing.Err() != nil {
		t.Fatalf("first %v, second %v, missing %v", first.Err(), second.Err(), missing.Err())
	}
	doneFirst()
	doneMissing()
	if r.cancel(); second.Err() == nil {
		t.Error("the end of the first reading lost hold of the second")
	}
}
