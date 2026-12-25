package database

import (
	"context"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

var (
	grebeQuick = analyst.Settings{Engine: "Grebe", Level: "Quick"}
	grebeSmart = analyst.Settings{Engine: "Grebe", Level: "Smart"}
)

// AnalyzeMissing, AnalyzeStale and AnalyzeMatch are Analyze over the three scopes the
// interfaces ask for.
func AnalyzeMissing(ctx context.Context, d *Database, settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return Analyze(ctx, d, AnalysisRun{Settings: settings, Jobs: jobs, Yield: yield, Progress: onProgress})
}

func AnalyzeStale(ctx context.Context, d *Database, settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return Analyze(ctx, d, AnalysisRun{Scope: batch.Scope{Cover: batch.Stale}, Settings: settings, Jobs: jobs, Yield: yield, Progress: onProgress})
}

func AnalyzeMatch(ctx context.Context, d *Database, matchID int64, settings analyst.Settings, jobs int, yield func(), onProgress func(done, total int)) (GammonNetBatchSummary, error) {
	return Analyze(ctx, d, AnalysisRun{Scope: batch.Scope{Matches: []int64{matchID}}, Settings: settings, Jobs: jobs, Yield: yield, Progress: onProgress})
}

func countStale(d *Database, s analyst.Settings) (int, error) {
	ids, err := StaleAnalysisIDs(d, s)
	return len(ids), err
}

// signedByGammonNet is a verdict on p as a version whose batch ran gammonNet
// stored it: its label, its depth, and numbers that are Grebe's, whose value no
// rule on a retired engine's entries looks at.
func signedByGammonNet(t *testing.T, p Position, depth string) PositionAnalysis {
	t.Helper()
	a, err := analyst.Analyze(nil, p, nil, analyst.Settings{Engine: "Grebe", Level: "Quick"})
	if err != nil {
		t.Fatal(err)
	}
	a.AnalysisEngineVersion = engine.GammonNetVersion
	if c := a.CheckerAnalysis; c != nil {
		for i := range c.Moves {
			c.Moves[i].AnalysisEngine, c.Moves[i].AnalysisDepth = engine.GammonNetVersion, depth
		}
	}
	if c := a.DoublingCubeAnalysis; c != nil {
		c.AnalysisEngine, c.AnalysisDepth = engine.GammonNetVersion, depth
	}
	return *a
}

// fillWithGammonNet leaves the unanalysed positions of d as gammonNet's batch
// did, tagged with the library's current table.
func fillWithGammonNet(t *testing.T, d *Database, depth string) {
	t.Helper()
	ids, err := GatherAnalysis(context.Background(), d, batch.Scope{}, grebeQuick)
	if err != nil {
		t.Fatal(err)
	}
	positions, err := d.LoadPositionsByIDs(ids)
	if err != nil {
		t.Fatal(err)
	}
	metID, _, err := CurrentMETWithID(d)
	if err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range positions {
		if err := d.saveAnalysisLocked(p.ID, signedByGammonNet(t, p, depth), &metID, analyst.Supersede); err != nil {
			t.Fatal(err)
		}
	}
}

// racePosition mirrors internal/gui/gammonnet_eval_test.go's helper: enough
// structure for a legal search without the full opening board.
func racePosition(whitePoint, blackPoint int, onRoll int) Position {
	var p Position
	p.Board.Points[whitePoint] = domain.Point{Checkers: 15, Color: domain.White}
	p.Board.Points[blackPoint] = domain.Point{Checkers: 15, Color: domain.Black}
	p.PlayerOnRoll = onRoll
	p.Dice = [2]int{0, 0}
	p.Score = [2]int{-1, -1} // money
	p.Cube = domain.Cube{Owner: domain.None, Value: 0}
	return p
}

func newBatchTestDB(t *testing.T) *Database {
	t.Helper()
	d := NewDatabase()
	if err := d.SetupDatabase(":memory:"); err != nil {
		t.Fatalf("SetupDatabase: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

// TestAnalyzeMissingFillsOnlyTheGap covers ADR-0013's rule: a
// position that already has ANY analysis is left alone, and one with none
// gets one written.
func TestAnalyzeMissingFillsOnlyTheGap(t *testing.T) {
	t.Parallel()
	d := newBatchTestDB(t)

	analysed := racePosition(6, 19, domain.White)
	analysedID, err := d.SavePosition(&analysed)
	if err != nil {
		t.Fatalf("SavePosition: %v", err)
	}
	if err := d.SaveAnalysis(analysedID, PositionAnalysis{
		PositionID:            int(analysedID),
		AnalysisType:          "DoublingCube",
		AnalysisEngineVersion: "XG",
		DoublingCubeAnalysis:  &DoublingCubeAnalysis{AnalysisDepth: "4-ply", AnalysisEngine: "XG", BestCubeAction: "No Double"},
	}); err != nil {
		t.Fatalf("SaveAnalysis (pre-existing XG): %v", err)
	}

	unanalysed := racePosition(8, 17, domain.White)
	unanalysedID, err := d.SavePosition(&unanalysed)
	if err != nil {
		t.Fatalf("SavePosition: %v", err)
	}

	n, err := d.CountPositionsWithoutAnalysis()
	if err != nil {
		t.Fatalf("CountPositionsWithoutAnalysis: %v", err)
	}
	if n != 1 {
		t.Fatalf("CountPositionsWithoutAnalysis = %d, want 1 (the XG-analysed position must not count)", n)
	}

	var progressCalls [][2]int
	summary, err := AnalyzeMissing(context.Background(), d, grebeQuick, 0, nil, func(done, total int) {
		progressCalls = append(progressCalls, [2]int{done, total})
	})
	if err != nil {
		t.Fatalf("AnalyzeMissing: %v", err)
	}
	if len(progressCalls) != 2 || progressCalls[0] != [2]int{0, 1} || progressCalls[1] != [2]int{1, 1} {
		t.Errorf("progress calls = %v, want {0,1} then {1,1}", progressCalls)
	}
	if summary.Evaluated != 1 || summary.Refused != 0 || summary.Failed != 0 {
		t.Errorf("summary = %+v, want {Evaluated:1 Refused:0 Failed:0}", summary)
	}

	// The pre-existing XG analysis is untouched.
	got, err := d.LoadAnalysis(analysedID)
	if err != nil {
		t.Fatalf("LoadAnalysis(analysed): %v", err)
	}
	if got.DoublingCubeAnalysis == nil || got.DoublingCubeAnalysis.AnalysisEngine != "XG" {
		t.Errorf("pre-existing XG analysis was overwritten: %+v", got.DoublingCubeAnalysis)
	}

	// The gap is filled, by the engine and at the level asked for.
	got2, err := d.LoadAnalysis(unanalysedID)
	if err != nil {
		t.Fatalf("LoadAnalysis(unanalysed): %v", err)
	}
	if got2.DoublingCubeAnalysis == nil {
		t.Fatal("expected a cube decision written for the previously-unanalysed position")
	}
	if got2.DoublingCubeAnalysis.AnalysisEngine != analyst.GrebeIdentity.Version {
		t.Errorf("AnalysisEngine = %q, want %q", got2.DoublingCubeAnalysis.AnalysisEngine, analyst.GrebeIdentity.Version)
	}
	if got2.DoublingCubeAnalysis.AnalysisDepth != "Quick" {
		t.Errorf("AnalysisDepth = %q, want Quick", got2.DoublingCubeAnalysis.AnalysisDepth)
	}

	n2, err := d.CountPositionsWithoutAnalysis()
	if err != nil {
		t.Fatalf("CountPositionsWithoutAnalysis (after): %v", err)
	}
	if n2 != 0 {
		t.Errorf("CountPositionsWithoutAnalysis after the run = %d, want 0", n2)
	}
}

// TestAnalyzeMissingRefusesBeyondMET: a position
// board.ErrNotEvaluable declines to answer — here, a match score past
// the MET's away-score horizon (engine.MaxScore = 64) — is counted as
// Refused, never Failed: the same score is refused every time, so retrying
// it as a failure would loop forever.
func TestAnalyzeMissingRefusesBeyondMET(t *testing.T) {
	t.Parallel()
	d := newBatchTestDB(t)

	pos := racePosition(8, 17, domain.White)
	pos.Dice = [2]int{0, 0} // a cube decision, not a checker one
	pos.Score = [2]int{100, 100}
	if _, err := d.SavePosition(&pos); err != nil {
		t.Fatalf("SavePosition: %v", err)
	}

	summary, err := AnalyzeMissing(context.Background(), d, grebeQuick, 1, nil, nil)
	if err != nil {
		t.Fatalf("AnalyzeMissing: %v", err)
	}
	if summary.Refused != 1 || summary.Evaluated != 0 || summary.Failed != 0 {
		t.Errorf("summary = %+v, want {Evaluated:0 Refused:1 Failed:0}", summary)
	}

	// A refused position is exactly like a missing one afterwards: nothing
	// was written, and it is still reported as needing analysis.
	n, err := d.CountPositionsWithoutAnalysis()
	if err != nil {
		t.Fatalf("CountPositionsWithoutAnalysis: %v", err)
	}
	if n != 1 {
		t.Errorf("CountPositionsWithoutAnalysis = %d, want 1 (nothing was written for the refused position)", n)
	}
}

// TestAnalyzeStaleRerunsDepthOnlyChange: a position
// analysed once at Quick is neither missing (AnalyzeMissing
// leaves it alone) nor stale AT THE SAME DEPTH, but IS reported and
// re-analysed by AnalyzeStale once the caller asks for a different
// depth; the engine's version does not change with the requested depth.
func TestAnalyzeStaleRerunsDepthOnlyChange(t *testing.T) {
	t.Parallel()
	d := newBatchTestDB(t)

	pos := racePosition(8, 17, domain.White)
	id, err := d.SavePosition(&pos)
	if err != nil {
		t.Fatalf("SavePosition: %v", err)
	}

	summary, err := AnalyzeMissing(context.Background(), d, grebeQuick, 1, nil, nil)
	if err != nil {
		t.Fatalf("AnalyzeMissing (Quick pass): %v", err)
	}
	if summary.Evaluated != 1 {
		t.Fatalf("first pass summary = %+v, want Evaluated=1", summary)
	}

	got, err := d.LoadAnalysis(id)
	if err != nil {
		t.Fatalf("LoadAnalysis: %v", err)
	}
	if got.DoublingCubeAnalysis == nil || got.DoublingCubeAnalysis.AnalysisDepth != "Quick" {
		t.Fatalf("expected a Quick cube analysis, got %+v", got.DoublingCubeAnalysis)
	}

	if n, err := countStale(d, grebeQuick); err != nil || n != 0 {
		t.Errorf("stale at Quick = %d (err=%v), want 0 (same depth as stored)", n, err)
	}
	if n, err := countStale(d, grebeSmart); err != nil || n != 1 {
		t.Errorf("stale at Smart = %d (err=%v), want 1 (depth-only staleness)", n, err)
	}

	staleSummary, err := AnalyzeStale(context.Background(), d, grebeSmart, 1, nil, nil)
	if err != nil {
		t.Fatalf("AnalyzeStale: %v", err)
	}
	if staleSummary.Evaluated != 1 {
		t.Errorf("AnalyzeStale summary = %+v, want Evaluated=1", staleSummary)
	}

	got2, err := d.LoadAnalysis(id)
	if err != nil {
		t.Fatalf("LoadAnalysis (after re-analysis): %v", err)
	}
	if got2.DoublingCubeAnalysis == nil || got2.DoublingCubeAnalysis.AnalysisDepth != "Smart" {
		t.Errorf("expected the position re-analysed at Smart, got %+v", got2.DoublingCubeAnalysis)
	}

	if n, err := countStale(d, grebeSmart); err != nil || n != 0 {
		t.Errorf("stale at Smart after re-analysis = %d (err=%v), want 0", n, err)
	}
}

// TestAnalyzeMissingResumeIsIdempotent: a cancelled run leaves
// already-written positions alone, and a second call only ever sees what is
// still missing — the resume mechanism ADR-0013 asks for, with no journal.
func TestAnalyzeMissingResumeIsIdempotent(t *testing.T) {
	t.Parallel()
	d := newBatchTestDB(t)

	var ids []int64
	for i, pt := range []int{8, 17, 20} {
		pos := racePosition(pt, pt+2, domain.White)
		id, err := d.SavePosition(&pos)
		if err != nil {
			t.Fatalf("SavePosition %d: %v", i, err)
		}
		ids = append(ids, id)
	}

	ctx, cancel := context.WithCancel(context.Background())
	seen := 0
	// jobs=1: the cancellation this test pins down is "abort between two
	// positions", which only a single-goroutine batch expresses exactly.
	// TestAnalyzeParallelCancellation covers the parallel form.
	_, err := AnalyzeMissing(ctx, d, grebeQuick, 1, func() {
		seen++
		if seen == 2 {
			cancel() // abort after the first position is written, before the second starts
		}
	}, nil)
	if err == nil {
		t.Fatal("expected context.Canceled from the aborted run")
	}

	n, err := d.CountPositionsWithoutAnalysis()
	if err != nil {
		t.Fatalf("CountPositionsWithoutAnalysis: %v", err)
	}
	if n == 0 || n == len(ids) {
		t.Fatalf("CountPositionsWithoutAnalysis after cancel = %d, want strictly between 0 and %d", n, len(ids))
	}

	// Resume: a fresh call with no cancellation finishes the rest.
	if _, err := AnalyzeMissing(context.Background(), d, grebeQuick, 1, nil, nil); err != nil {
		t.Fatalf("resume AnalyzeMissing: %v", err)
	}
	n2, err := d.CountPositionsWithoutAnalysis()
	if err != nil {
		t.Fatalf("CountPositionsWithoutAnalysis (final): %v", err)
	}
	if n2 != 0 {
		t.Errorf("CountPositionsWithoutAnalysis after resume = %d, want 0", n2)
	}
}

// TestAnalyzeMissingYieldGatesEachPosition: a blocking yield
// must genuinely stall the loop before the next position (internal/gui's
// TestWaitForInteractiveEvaluation* covers the GUI's signal). jobs=1 here;
// the parallel form is TestAnalyzeParallelYieldGates.
func TestAnalyzeMissingYieldGatesEachPosition(t *testing.T) {
	t.Parallel()
	d := newBatchTestDB(t)

	for i, pt := range []int{8, 17} {
		pos := racePosition(pt, pt+2, domain.White)
		if _, err := d.SavePosition(&pos); err != nil {
			t.Fatalf("SavePosition %d: %v", i, err)
		}
	}

	release := make(chan struct{})
	var processedBeforeRelease int
	done := make(chan error, 1)
	// `blocked` dit que le second yield est ENTRÉ : on l'attend plutôt que de
	// parier sur la vitesse de la machine.
	blocked := make(chan struct{}, 1)

	go func() {
		calls := 0
		_, err := AnalyzeMissing(context.Background(), d, grebeQuick, 1, func() {
			calls++
			if calls == 2 {
				blocked <- struct{}{}
				<-release // the second position's yield blocks until told to proceed
			}
		}, nil)
		done <- err
	}()

	// While the second position's yield is blocked, only the first must have
	// been written — the loop must not have raced ahead of its own gate.
	//
	// `blocked` says the second yield is ENTERED, so the worker will take no
	// further position; but the WRITE is done by the goroutine draining
	// `results`, not by the worker, so the first analysis may still be in
	// flight at that instant. Hence: wait for the count to reach 1, bounded.
	// Once the yield is held, 1 is where the count stays, so this waits for a
	// state rather than sleeping.
	<-blocked
	deadline := time.Now().Add(10 * time.Second)
	var n int
	for {
		var err error
		n, err = d.CountPositionsWithoutAnalysis()
		if err != nil {
			t.Fatalf("CountPositionsWithoutAnalysis (mid-block): %v", err)
		}
		if n == 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	processedBeforeRelease = 2 - n
	if processedBeforeRelease != 1 {
		t.Fatalf("positions processed while yield was blocked = %d, want exactly 1 (the yield did not gate the second position)", processedBeforeRelease)
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatalf("AnalyzeMissing: %v", err)
	}
	if n2, _ := d.CountPositionsWithoutAnalysis(); n2 != 0 {
		t.Errorf("CountPositionsWithoutAnalysis after release = %d, want 0", n2)
	}
}

// TestAnalyzeStaleConvergesToAShallowerDepth: a sweep at a depth
// below the stored one rewrites the engine's own checker entries at the depth
// asked for, so a second sweep with the same options finds nothing. Merging
// by "the deeper entry wins" kept the stored moves and left the position
// stale forever.
func TestAnalyzeStaleConvergesToAShallowerDepth(t *testing.T) {
	t.Parallel()
	d := newBatchTestDB(t)

	pos := racePosition(8, 17, domain.White)
	pos.Dice = [2]int{6, 5}
	id, err := d.SavePosition(&pos)
	if err != nil {
		t.Fatalf("SavePosition: %v", err)
	}
	if s, err := AnalyzeMissing(context.Background(), d, grebeSmart, 1, nil, nil); err != nil || s.Evaluated != 1 {
		t.Fatalf("AnalyzeMissing (Smart) = %+v, %v; want Evaluated=1", s, err)
	}
	if n, err := countStale(d, grebeQuick); err != nil || n != 1 {
		t.Fatalf("stale at Quick = %d (err=%v), want 1", n, err)
	}

	if s, err := AnalyzeStale(context.Background(), d, grebeQuick, 1, nil, nil); err != nil || s.Evaluated != 1 {
		t.Fatalf("AnalyzeStale (Quick) = %+v, %v; want Evaluated=1", s, err)
	}
	if n, err := countStale(d, grebeQuick); err != nil || n != 0 {
		t.Errorf("stale at Quick after the sweep = %d (err=%v), want 0", n, err)
	}
	got, err := d.LoadAnalysis(id)
	if err != nil {
		t.Fatalf("LoadAnalysis: %v", err)
	}
	if got.CheckerAnalysis == nil || len(got.CheckerAnalysis.Moves) == 0 {
		t.Fatal("expected a checker analysis")
	}
	for _, m := range got.CheckerAnalysis.Moves {
		if m.AnalysisDepth != "Quick" {
			t.Errorf("move %s kept depth %q, want every entry at Quick", m.Move, m.AnalysisDepth)
		}
	}
}

// A deep batch stops inside the search when its context is cancelled: the
// call returns at once, writes nothing for the interrupted positions and does
// not count them as failures.
func TestAnalyzeMissingCancelInterruptsDeepSearch(t *testing.T) {
	t.Parallel()
	d := newBatchTestDB(t)

	dp, err := domain.DecodeXGID("XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10")
	if err != nil {
		t.Fatalf("DecodeXGID: %v", err)
	}
	dp.Dice = [2]int{1, 1} // the roll with the most plays to search
	if _, err := d.SavePosition(&dp); err != nil {
		t.Fatalf("SavePosition: %v", err)
	}

	// Loading the engine's tables would use up the deadline before the search begins.
	if _, err := analyst.Analyze(nil, dp, nil, grebeQuick); err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	summary, err := AnalyzeMissing(ctx, d, grebeSmart, 1, nil, nil)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("the search finished within 20ms: the test no longer cancels anything")
	}
	if elapsed > 3*time.Second {
		t.Fatalf("cancelled batch returned after %v", elapsed)
	}
	if summary.Processed() != 0 {
		t.Fatalf("summary %+v, want nothing processed", summary)
	}
	if n, _ := d.CountPositionsWithoutAnalysis(); n != 1 {
		t.Fatalf("CountPositionsWithoutAnalysis = %d, want 1", n)
	}
}

// The batch reports 0/total before its first position, which a deep search
// can hold for minutes.
func TestAnalyzeMissingReportsZeroFirst(t *testing.T) {
	t.Parallel()
	d := newBatchTestDB(t)
	for _, pt := range []int{8, 17} {
		pos := racePosition(pt, pt+2, domain.White)
		if _, err := d.SavePosition(&pos); err != nil {
			t.Fatalf("SavePosition: %v", err)
		}
	}
	var seen [][2]int
	if _, err := AnalyzeMissing(context.Background(), d, grebeQuick, 1, nil, func(done, total int) {
		seen = append(seen, [2]int{done, total})
	}); err != nil {
		t.Fatalf("AnalyzeMissing: %v", err)
	}
	if len(seen) != 3 || seen[0] != [2]int{0, 2} || seen[2] != [2]int{2, 2} {
		t.Fatalf("progress %v, want 0/2 then up to 2/2", seen)
	}
}
