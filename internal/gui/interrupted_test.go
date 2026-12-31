package gui

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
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
	a.interrupted.dir = t.TempDir()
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
	if list := interruptedOf(t, a); len(list) != 1 {
		t.Fatalf("the library open again in this instance: %+v", list)
	}

	next := NewApp(a.db)
	next.interrupted.dir = a.interrupted.dir
	list := interruptedOf(t, next)
	if len(list) != 1 || list[0].Detail.Engine != fakeQuick.Engine || list[0].Detail.ReachCount != len(some) {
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

// Taken up after a closing, an analysis reports what it had done before as well,
// and the offer says how many positions are left.
func TestResumedAnalysisReportsTheWhole(t *testing.T) {
	a, some := analysedApp(t)
	a.interrupted.dir = t.TempDir()
	scope := batch.Scope{Positions: some, Cover: batch.Other}
	all, err := a.AnalysisScopeIDs(AnalysisRequest{Scope: scope, Settings: fakeQuick})
	if err != nil {
		t.Fatal(err)
	}
	part := all[:3]
	started := make(chan struct{})
	work := func(ctx context.Context, db *database.Database, progress func(int, int)) (database.GammonNetBatchSummary, error) {
		r, err := a.analyses.get(a.ListJobs()[0].ID)
		if err != nil {
			return database.GammonNetBatchSummary{}, err
		}
		sum, err := database.Analyze(ctx, db, database.AnalysisRun{Scope: batch.Scope{Positions: part, Cover: batch.Other}, Settings: fakeQuick, Record: &r.record})
		if err != nil {
			return sum, err
		}
		progress(len(part), len(all))
		close(started)
		<-ctx.Done()
		return sum, ctx.Err()
	}
	if _, err := a.launch(analysisSpec{settings: fakeQuick, kind: jobs.Analysis, scope: scope, work: work}); err != nil {
		t.Fatal(err)
	}
	<-started
	a.stopGroupJobs(0, 10*time.Second)

	next := NewApp(a.db)
	next.interrupted.dir = a.interrupted.dir
	list := interruptedOf(t, next)
	if len(list) != 1 || list[0].Left != len(all)-len(part) {
		t.Fatalf("%+v, want %d left", list, len(all)-len(part))
	}
	id, err := next.ResumeAnalysis(list[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	info, detail := ended(t, next, id)
	if info.State != jobs.Done || detail.Evaluated != len(all) {
		t.Fatalf("%+v %+v, want %d evaluated", info, detail, len(all))
	}
	got, err := next.AnalysisIDs(id, string(batch.PartEvaluated))
	if err != nil || !slices.Equal(got, all) {
		t.Errorf("opens %v, %v; want %v", got, err, all)
	}
}

// Cancelled by the user, an analysis is not offered again; what is offered can
// be put aside.
func TestCancelledAnalysisIsNotInterrupted(t *testing.T) {
	a, some := analysedApp(t)
	a.interrupted.dir = t.TempDir()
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

// libraryAt opens a library at path, a new one when none is there.
func libraryAt(t *testing.T, path string) *database.Database {
	t.Helper()
	db := database.NewDatabase()
	open := db.OpenDatabase
	if _, err := os.Stat(path); err != nil {
		open = db.SetupDatabase
	}
	if err := open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func importInto(t *testing.T, db *database.Database, file string) {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", file)
	imported := db.ImportXGMatch
	if filepath.Ext(file) == ".mat" {
		imported = db.ImportGnuBGMatch
	}
	if _, err := imported(path); err != nil {
		t.Fatal(err)
	}
}

// importShort imports a match of a few decisions that starts with dice: a whole
// match takes the race detector a minute.
func importShort(t *testing.T, db *database.Database, dice int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "short.mat")
	text := fmt.Sprintf(" 3 point match\n\n Game 1\n Ann : 0                  Bob : 0\n"+
		"  1) %d: 24/20 24/22          42: 8/4 6/4\n  2) 65: 13/7 13/8          61: 13/7 8/7\n      Wins 1 point\n", dice)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ImportGnuBGMatch(path); err != nil {
		t.Fatal(err)
	}
}

func allIDs(t *testing.T, db *database.Database) []int64 {
	t.Helper()
	ids, err := db.ListPositionIDs(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// Another library at the same path is never offered an analysis, nor given it:
// one made anew from the same first match, or an older copy put back, whether or
// not it has grown since. The library itself, grown, still is.
func TestInterruptedAnalysisStaysWithItsLibrary(t *testing.T) {
	analysttest.Register(t, &analysttest.Fake{})
	const first, second, other = 42, 31, 64
	for name, tc := range map[string]struct {
		change func(t *testing.T, path string, copied []byte)
		same   bool
	}{
		"grown": {func(t *testing.T, path string, _ []byte) {
			db := libraryAt(t, path)
			importShort(t, db, other)
			db.Close()
		}, true},
		"older copy": {func(t *testing.T, path string, copied []byte) {
			if err := os.WriteFile(path, copied, 0o600); err != nil {
				t.Fatal(err)
			}
		}, false},
		"older copy grown another way": {func(t *testing.T, path string, copied []byte) {
			if err := os.WriteFile(path, copied, 0o600); err != nil {
				t.Fatal(err)
			}
			db := libraryAt(t, path)
			importShort(t, db, other)
			db.Close()
		}, false},
		"made anew": {func(t *testing.T, path string, _ []byte) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			db := libraryAt(t, path)
			importShort(t, db, first)
			importShort(t, db, other)
			db.Close()
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "lib.db")
			db := libraryAt(t, path)
			importShort(t, db, first)
			db.Close()
			copied, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			db = libraryAt(t, path)
			importShort(t, db, second)
			a := NewApp(db)
			dir := t.TempDir()
			a.interrupted.dir = dir
			ids := allIDs(t, db)
			a.logStart(context.Background(), &analysisRun{spec: analysisSpec{scope: batch.Scope{Positions: ids[len(ids)-3:]}, settings: fakeQuick, kind: jobs.Analysis}}, db)
			db.Close()
			tc.change(t, path, copied)

			a = NewApp(libraryAt(t, path))
			a.interrupted.dir = dir
			kept := a.interrupted.entries()
			if len(kept) != 1 {
				t.Fatalf("%d kept", len(kept))
			}
			if list := interruptedOf(t, a); (len(list) == 1) != tc.same {
				t.Errorf("offered: %+v", list)
			}
			id, err := a.ResumeAnalysis(kept[0].ID)
			if tc.same {
				if err != nil {
					t.Fatal(err)
				}
				ended(t, a, id)
				return
			}
			if !errors.Is(err, ErrAnotherLibrary) || len(a.ListJobs()) != 0 {
				t.Errorf("resumed: %v", err)
			}
			if err := a.ForgetAnalysis(kept[0].ID); err != nil || len(a.interrupted.entries()) != 0 {
				t.Errorf("not forgotten: %v", err)
			}
		})
	}
}

// keep writes down an analysis of scope the application was killed in.
func keep(t *testing.T, a *App, scope batch.Scope) int64 {
	t.Helper()
	print, err := database.FingerprintOf(context.Background(), a.db, scope)
	if err != nil {
		t.Fatal(err)
	}
	return keepWith(t, a, scope, print)
}

func keepWith(t *testing.T, a *App, scope batch.Scope, print database.Fingerprint) int64 {
	t.Helper()
	id, err := a.interrupted.add(interruptedAnalysis{Library: libraryFile(a.db), Print: print, Scope: scope, Settings: fakeQuick, Kind: jobs.Analysis})
	if err != nil {
		t.Fatal(err)
	}
	a.interrupted.release(id)
	return id
}

// Every id of the scope is verified before anything is written, those the newest
// objects of the library say nothing of included.
func TestResumeVerifiesTheScope(t *testing.T) {
	a, some := analysedApp(t)
	a.interrupted.dir = t.TempDir()
	for name, scope := range map[string]batch.Scope{"positions": {Positions: some}, "match": {Matches: []int64{1}}} {
		print, err := database.FingerprintOf(context.Background(), a.db, scope)
		if err != nil {
			t.Fatal(err)
		}
		print.Named[0]++
		id := keepWith(t, a, scope, print)
		if list := interruptedOf(t, a); len(list) != 0 {
			t.Errorf("%s: offered: %+v", name, list)
		}
		if _, err := a.ResumeAnalysis(id); !errors.Is(err, ErrAnotherLibrary) || len(a.ListJobs()) != 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An older copy differs by the newest position alone when no match came in since;
// a library without a match is told by that one too.
func TestOlderCopyWithoutTheNewestPosition(t *testing.T) {
	a, _ := analysedApp(t)
	print, err := database.FingerprintOf(context.Background(), a.db, batch.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	print.Position.ID++
	print.Position.UUID = "since"
	a.interrupted.dir = t.TempDir()
	id := keepWith(t, a, batch.Scope{}, print)
	if list := interruptedOf(t, a); len(list) != 0 {
		t.Errorf("offered: %+v", list)
	}
	if _, err := a.ResumeAnalysis(id); !errors.Is(err, ErrAnotherLibrary) {
		t.Error(err)
	}
}

// A scope is worked on again over the matches still there, whichever was
// deleted, the newest of the library included; offered no more without any.
func TestInterruptedAnalysisOfDeletedMatches(t *testing.T) {
	analysttest.Register(t, &analysttest.Fake{})
	for _, deleted := range []int64{1, 2} {
		db := libraryAt(t, filepath.Join(t.TempDir(), "lib.db"))
		importInto(t, db, "gnubg_roll_then_resign_1p.mat")
		importShort(t, db, 42)
		a := NewApp(db)
		a.interrupted.dir = t.TempDir()
		scope := batch.Scope{Matches: []int64{1, 2}, Cover: batch.Other}
		kept := keep(t, a, scope)
		if err := db.DeleteMatch(deleted); err != nil {
			t.Fatal(err)
		}
		if list := interruptedOf(t, a); len(list) != 1 {
			t.Fatalf("match %d deleted: %+v", deleted, list)
		}
		id, err := a.ResumeAnalysis(kept)
		if err != nil {
			t.Fatal(err)
		}
		if info, detail := ended(t, a, id); info.State != jobs.Done || detail.Evaluated == 0 {
			t.Errorf("match %d deleted: %+v %+v", deleted, info, detail)
		}
		kept = keep(t, a, scope)
		if err := db.DeleteMatch(3 - deleted); err != nil {
			t.Fatal(err)
		}
		if list := interruptedOf(t, a); len(list) != 0 {
			t.Errorf("nothing left of the scope: %+v", list)
		}
		if _, err := a.ResumeAnalysis(kept); !errors.Is(err, ErrAnotherLibrary) {
			t.Errorf("nothing left of the scope: %v", err)
		}
	}
}

// An analysis under way, or just over, is in the list at no instant.
func TestRunningAnalysisIsNeverOffered(t *testing.T) {
	a, some := analysedApp(t)
	a.interrupted.dir = t.TempDir()
	stop, watched, listed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watched)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if list, err := a.InterruptedAnalyses(); err != nil || len(list) != 0 {
				t.Errorf("offered: %+v, %v", list, err)
			}
			select {
			case listed <- struct{}{}:
			default:
			}
		}
	}()
	scope := batch.Scope{Positions: some}
	work := func(context.Context, *database.Database, func(int, int)) (database.GammonNetBatchSummary, error) {
		<-listed
		<-listed // one list at least read from here
		return database.GammonNetBatchSummary{}, nil
	}
	for range 20 {
		id, err := a.launch(analysisSpec{settings: fakeQuick, kind: jobs.Analysis, scope: scope, work: work})
		if err != nil {
			t.Fatal(err)
		}
		ended(t, a, id)
	}
	close(stop)
	<-watched
}

// Killed at any time after Resume, the application offers the analysis again.
func TestResumedAnalysisStaysWrittenDown(t *testing.T) {
	a, some := analysedApp(t)
	a.interrupted.dir = t.TempDir()
	scope := batch.Scope{Positions: some, Cover: batch.Other}
	started := make(chan struct{})
	first, err := a.launch(analysisSpec{settings: fakeQuick, kind: jobs.Analysis, scope: scope, work: analyzeSome(started, scope)})
	if err != nil {
		t.Fatal(err)
	}
	<-started // it holds the library: the resumed one waits
	kept := keep(t, a, scope)
	id, err := a.ResumeAnalysis(kept)
	if err != nil {
		t.Fatal(err)
	}
	killed := analysisLog{dir: a.interrupted.dir}
	if !slices.ContainsFunc(killed.entries(), func(e interruptedAnalysis) bool { return e.ID == kept }) {
		t.Error("the resumed analysis is written down no more")
	}
	if list := interruptedOf(t, a); len(list) != 0 {
		t.Errorf("a resumed analysis is offered: %+v", list)
	}
	if _, err := a.ResumeAnalysis(kept); !errors.Is(err, jobs.ErrUnknown) {
		t.Errorf("resumed twice: %v", err)
	}
	if err := a.CancelJob(first); err != nil {
		t.Fatal(err)
	}
	ended(t, a, id)
	if left := killed.entries(); len(left) != 0 {
		t.Errorf("left: %+v", left)
	}
}

// The launch reads no move, so its cost does not follow the matches' length, and
// a closing does not wait for it.
func TestFingerprintOfManyMatches(t *testing.T) {
	const matches = 4000
	db := libraryAt(t, filepath.Join(t.TempDir(), "lib.db"))
	importInto(t, db, "test.xg")
	path := libraryFile(db)
	db.Close()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`WITH RECURSIVE n(i) AS (SELECT 2 UNION ALL SELECT i+1 FROM n WHERE i < ?1)
			INSERT INTO match (id, player1_name, player2_name, match_length) SELECT i, 'a', 'b', 1 FROM n`,
		`INSERT INTO game (id, match_id, game_number) SELECT 1000000 + id, id, 1 FROM match WHERE id BETWEEN 2 AND ?1`,
		`INSERT INTO move (game_id, move_number, move_type, position_id, player)
			SELECT g.id, p.id, 'checker', p.id, 0 FROM game g JOIN (SELECT id FROM position ORDER BY id LIMIT 20) p
			WHERE g.id > 1000000 AND ?1 > 0`,
	} {
		if _, err := raw.Exec(q, matches); err != nil {
			t.Fatal(err)
		}
	}
	raw.Close()
	db = libraryAt(t, path)
	scope := batch.Scope{}
	for id := range int64(matches) {
		scope.Matches = append(scope.Matches, id+1)
	}
	start := time.Now()
	print, err := database.FingerprintOf(context.Background(), db, scope)
	took := time.Since(start)
	t.Logf("%d matches: %v", matches, took)
	if err != nil || took > 5*time.Second { // far above the race detector's, below a scan per match
		t.Errorf("%v, %v", took, err)
	}
	if same, err := database.SameWork(context.Background(), db, scope, print); err != nil || !same {
		t.Errorf("%v %v", same, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := database.FingerprintOf(ctx, db, scope); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

// What is kept names nobody; the players are read again in the library.
func TestInterruptedAnalysisNamesNobody(t *testing.T) {
	a, _ := analysedApp(t)
	a.interrupted.dir = t.TempDir()
	m, err := a.db.GetMatchByID(1)
	if err != nil {
		t.Fatal(err)
	}
	name := m.Player1Name + " – " + m.Player2Name
	a.logStart(context.Background(), &analysisRun{spec: analysisSpec{scope: batch.Scope{Matches: []int64{1}}, settings: fakeQuick, kind: jobs.Analysis, label: name}}, a.db)
	a.interrupted.running = nil // the application was killed
	raw, err := os.ReadFile(a.interrupted.file(a.interrupted.entries()[0].ID))
	if err != nil {
		t.Fatal(err)
	}
	for _, player := range []string{m.Player1Name, m.Player2Name} {
		if bytes.Contains(raw, []byte(player)) {
			t.Errorf("%s is in the file", player)
		}
	}
	if list := interruptedOf(t, a); len(list) != 1 || list[0].Label != name {
		t.Errorf("%+v, want %q", list, name)
	}
}

// Two instances keep their analyses side by side.
func TestInterruptedLogSharedByTwoInstances(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 2 {
		l := &analysisLog{dir: dir}
		wg.Go(func() {
			for range 10 {
				if _, err := l.add(interruptedAnalysis{Library: "x"}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	other := analysisLog{dir: dir}
	if n := len(other.entries()); n != 20 {
		t.Errorf("%d kept of 20", n)
	}
}

// A damaged file or one of a later version hides nothing and is left as it is.
func TestInterruptedLogLeavesWhatItCannotRead(t *testing.T) {
	l := analysisLog{dir: t.TempDir()}
	strange := map[int64]string{1: "{", 2: `{"format":3,"library":"x"}`}
	for id, raw := range strange {
		if err := os.WriteFile(l.file(id), []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range keepInterrupted + 3 {
		id, err := l.add(interruptedAnalysis{Library: "x"})
		if err != nil {
			t.Fatal(err)
		}
		l.release(id)
	}
	all := l.entries()
	if len(all) != keepInterrupted {
		t.Errorf("%d kept, want %d", len(all), keepInterrupted)
	}
	if err := l.drop(all[0].ID); err != nil || len(l.entries()) != keepInterrupted-1 {
		t.Errorf("not struck out: %v", err)
	}
	for id, raw := range strange {
		if got, err := os.ReadFile(l.file(id)); err != nil || string(got) != raw {
			t.Errorf("file %d: %q %v", id, got, err)
		}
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
