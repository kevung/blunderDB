package database

import (
	"context"
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// A second engine runs the batch, is found stale and is recorded by the code
// gammonNet runs through, and neither engine ever outdates the other's rows.
func TestSecondEngineThroughTheBatch(t *testing.T) {
	fake := analysttest.Register(t, &analysttest.Fake{})
	d := newBatchTestDB(t)
	ctx := context.Background()
	save := func(white int) int64 {
		p := racePosition(white, 25-white, domain.White)
		id, err := d.SavePosition(&p)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	label := func(id int64) (string, string) {
		a, err := d.LoadAnalysis(id)
		if err != nil {
			t.Fatal(err)
		}
		if a.AnalysisEngineVersion != a.DoublingCubeAnalysis.AnalysisEngine {
			t.Errorf("position %d: row signed %q, verdict by %q", id, a.AnalysisEngineVersion, a.DoublingCubeAnalysis.AnalysisEngine)
		}
		return a.DoublingCubeAnalysis.AnalysisEngine, a.DoublingCubeAnalysis.AnalysisDepth
	}

	ours := save(6)
	if _, err := d.AnalyzeMissingWithGammonNet(ctx, 0, 0, 0, 1, nil, nil); err != nil {
		t.Fatal(err)
	}
	theirs := save(8)
	quick := analyst.Settings{Engine: analysttest.Name, Level: "Quick"}
	if sum, err := AnalyzeMissing(ctx, d, quick, 1, nil, nil); err != nil || sum.Evaluated != 1 {
		t.Fatalf("filling the gap with the second engine: %+v, %v", sum, err)
	}
	if e, depth := label(theirs); e != "Fake 1" || depth != "fake shallow" {
		t.Fatalf("stored under %q %q", e, depth)
	}

	// Another level outdates the engine's own row, and only it; so does
	// another depth of gammonNet.
	smart := analyst.Settings{Engine: analysttest.Name, Level: "Smart"}
	for _, tc := range []struct {
		s    analyst.Settings
		want []int64
	}{
		{quick, nil},
		{smart, []int64{theirs}},
		{analyst.AtPly(0, 0, 0), nil},
		{analyst.AtPly(1, 0, 0), []int64{ours}},
	} {
		got, err := StaleAnalysisIDs(d, tc.s)
		if err != nil || len(got) != len(tc.want) || (len(got) == 1 && got[0] != tc.want[0]) {
			t.Errorf("stale for %+v = %v, %v; want %v", tc.s, got, err, tc.want)
		}
	}
	fake.Version = "2"
	if sum, err := AnalyzeStale(ctx, d, quick, 1, nil, nil); err != nil || sum.Evaluated != 1 {
		t.Fatalf("a new version: %+v, %v", sum, err)
	}
	if e, _ := label(theirs); e != "Fake 2" {
		t.Errorf("re-analysed row signed %q", e)
	}
	if e, _ := label(ours); e != gammonnet.EngineVersion {
		t.Errorf("gammonNet's row signed %q", e)
	}
	if fake.GivenMET.Load() {
		t.Error("an engine with its own table was handed the library's")
	}

	fake.Refuse = true
	save(9)
	if sum, err := AnalyzeMissing(ctx, d, quick, 1, nil, nil); err != nil || sum.Refused != 1 {
		t.Errorf("a refusal: %+v, %v", sum, err)
	}
	if _, err := AnalyzeMissing(ctx, d, analyst.Settings{Engine: analysttest.Name, Level: "2-ply"}, 1, nil, nil); err == nil {
		t.Error("a level the engine does not have was accepted")
	}
}

// An unknown engine or level is an error even when no position is left to
// analyse: a silent success would hide the mistake until one is.
func TestBatchRefusesUnknownSettingsWithoutAGap(t *testing.T) {
	d := newBatchTestDB(t)
	for _, s := range []analyst.Settings{{Engine: "nobody", Level: "2-ply"}, {Level: "nothing"}} {
		if _, err := AnalyzeMissing(context.Background(), d, s, 1, nil, nil); err == nil {
			t.Errorf("%+v accepted on an empty library", s)
		}
	}
}

// Cancelling a batch of a second engine leaves the position in hand unwritten
// and counts it as nothing: it is still a gap for the next run.
func TestCancelSecondEngineBatch(t *testing.T) {
	fake := analysttest.Register(t, &analysttest.Fake{})
	d := newBatchTestDB(t)
	for _, white := range []int{6, 8, 9} {
		p := racePosition(white, 25-white, domain.White)
		if _, err := d.SavePosition(&p); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	searches := 0
	fake.OnSearch = func() {
		if searches++; searches == 2 {
			cancel()
		}
	}
	sum, err := AnalyzeMissing(ctx, d, analyst.Settings{Engine: analysttest.Name, Level: "Smart"}, 1, nil, nil)
	if !errors.Is(err, context.Canceled) || sum != (GammonNetBatchSummary{Evaluated: 1}) || searches != 2 {
		t.Errorf("cancelled in the second search: %+v, %v after %d searches", sum, err, searches)
	}
	if left, err := d.CountPositionsWithoutAnalysis(); err != nil || left != 2 {
		t.Errorf("%d positions left to analyse, %v; want 2", left, err)
	}
}

// The verdict on screen is recorded under the engine that gave it, and one
// valued without the library's table is written whatever that table is.
func TestSaveDisplayedEvaluationSignsWithItsEngine(t *testing.T) {
	analysttest.Register(t, &analysttest.Fake{})
	d := newBatchTestDB(t)
	table, err := d.ImportMET("pkg/blunderdb/engine/testdata/met/Rockwell-Kazaross.xml")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetCurrentMET(table.ID); err != nil {
		t.Fatal(err)
	}
	p := racePosition(6, 19, domain.White)
	posID, err := d.SavePosition(&p)
	if err != nil {
		t.Fatal(err)
	}
	s := analyst.Settings{Engine: analysttest.Name, Level: "Quick"}
	ev, err := s.NewEvaluator(analyst.Budget{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := analyst.Analyze(ev, p, nil, s)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := d.SaveDisplayedEvaluation(posID, *a, table.ID); err != nil || got != EvaluationMETChanged {
		t.Errorf("a verdict claiming the library's table: %q, %v", got, err)
	}
	if got, err := d.SaveDisplayedEvaluation(posID, *a, 0); err != nil || got != EvaluationWritten {
		t.Fatalf("saving: %q, %v", got, err)
	}
	stored, err := d.LoadAnalysis(posID)
	if err != nil || stored.AnalysisEngineVersion != "Fake 1" {
		t.Errorf("stored: %+v, %v", stored, err)
	}
}
