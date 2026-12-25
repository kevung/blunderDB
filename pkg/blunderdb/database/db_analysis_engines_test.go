package database

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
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
	keepTable(t, d, table.ID)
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

// gammonNet and Grebe stand side by side on one position, a cube and a
// checker play: each goes stale and is replaced alone, whichever of the two
// the row's columns speak for, and an imported analysis still outranks both.
func TestGrebeAndGammonNetSideBySide(t *testing.T) {
	d := newBatchTestDB(t)
	ctx := context.Background()
	quick := analyst.Settings{Engine: "Grebe", Level: "Quick"}
	ev, err := quick.NewEvaluator(analyst.Budget{})
	if err != nil {
		t.Fatal(err)
	}
	cube := domain.InitializePosition()
	cube.DecisionType, cube.Dice, cube.Score = domain.CubeAction, [2]int{}, [2]int{-1, -1}
	play := domain.InitializePosition()
	play.Dice, play.Score = [2]int{4, 1}, [2]int{-1, -1}
	ids := make([]int64, 2)
	for i, p := range []*Position{&cube, &play} {
		if ids[i], err = d.SavePosition(p); err != nil {
			t.Fatal(err)
		}
	}
	if sum, err := AnalyzeMissing(ctx, d, analyst.AtPly(0, 0, 0), 1, nil, nil); err != nil || sum.Evaluated != 2 {
		t.Fatalf("gammonNet: %+v, %v", sum, err)
	}
	for i, p := range []Position{cube, play} {
		a, err := analyst.Analyze(ev, p, nil, quick)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := d.SaveDisplayedEvaluation(ids[i], *a, 0); err != nil || got != EvaluationWritten {
			t.Fatalf("Grebe beside gammonNet: %q, %v", got, err)
		}
		if got, err := d.SaveDisplayedEvaluation(ids[i], *a, 0); err != nil || got != EvaluationKept {
			t.Errorf("Grebe again: %q, %v", got, err)
		}
	}
	sources := func(id int64) map[string]string {
		a, err := d.LoadAnalysis(id)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, s := range a.AllCheckerAnalyses {
			out[s.AnalysisEngine] = s.AnalysisDepth
		}
		for _, c := range a.AllCubeAnalyses {
			out[c.AnalysisEngine] = c.AnalysisDepth
		}
		return out
	}
	expect := func(when, ply string) {
		t.Helper()
		for _, id := range ids {
			got := sources(id)
			if len(got) != 2 || got[gammonnet.EngineVersion] != ply || got[analyst.GrebeIdentity.Version] != "Quick" {
				t.Errorf("%s, position %d: %v", when, id, got)
			}
		}
	}
	stale := func(s analyst.Settings) int {
		t.Helper()
		got, err := StaleAnalysisIDs(d, s)
		if err != nil {
			t.Fatal(err)
		}
		return len(got)
	}
	expect("side by side", "0-ply")
	if n := stale(analyst.AtPly(0, 0, 0)) + stale(quick); n != 0 {
		t.Errorf("%d stale, want none", n)
	}
	if n := stale(analyst.AtPly(1, 0, 0)); n != 2 {
		t.Errorf("gammonNet at 1 ply: %d stale, want 2", n)
	}
	if sum, err := AnalyzeStale(ctx, d, analyst.AtPly(1, 0, 0), 1, nil, nil); err != nil || sum.Evaluated != 2 {
		t.Fatalf("gammonNet again: %+v, %v", sum, err)
	}
	expect("after gammonNet's refresh", "1-ply")
	if n := stale(quick); n != 0 {
		t.Errorf("gammonNet's refresh outdated %d of Grebe's", n)
	}

	// Entries of an older Grebe, wherever they stand in the row.
	for _, id := range ids {
		a, err := d.LoadAnalysis(id)
		if err != nil {
			t.Fatal(err)
		}
		relabel := func(l *string) {
			if *l == analyst.GrebeIdentity.Version {
				*l = "Grebe old"
			}
		}
		for i := range a.AllCheckerAnalyses {
			relabel(&a.AllCheckerAnalyses[i].AnalysisEngine)
			for j := range a.AllCheckerAnalyses[i].Moves {
				relabel(&a.AllCheckerAnalyses[i].Moves[j].AnalysisEngine)
			}
		}
		for i := range a.AllCubeAnalyses {
			relabel(&a.AllCubeAnalyses[i].AnalysisEngine)
		}
		if a.CheckerAnalysis != nil {
			for i := range a.CheckerAnalysis.Moves {
				relabel(&a.CheckerAnalysis.Moves[i].AnalysisEngine)
			}
		}
		if err := d.store.Analyses().Save(ctx, "", id, a); err != nil {
			t.Fatal(err)
		}
	}
	if n := stale(analyst.AtPly(1, 0, 0)); n != 0 {
		t.Errorf("an old Grebe outdated %d of gammonNet's", n)
	}
	if sum, err := AnalyzeStale(ctx, d, quick, 1, nil, nil); err != nil || sum.Evaluated != 2 {
		t.Fatalf("Grebe again: %+v, %v", sum, err)
	}
	expect("after Grebe's refresh", "1-ply")

	// An XG analysis pasted on the row leaves both, and shuts both sweeps.
	for i, a := range []PositionAnalysis{
		{AnalysisType: "DoublingCube", DoublingCubeAnalysis: &DoublingCubeAnalysis{AnalysisEngine: "XG", AnalysisDepth: "3-ply", BestCubeAction: "No Double"}},
		{AnalysisType: "CheckerMove", CheckerAnalysis: &CheckerAnalysis{Moves: []CheckerMove{{Move: "13/9 6/5", AnalysisEngine: "XG", AnalysisDepth: "3-ply"}}}},
	} {
		if err := d.SaveAnalysis(ids[i], a); err != nil {
			t.Fatal(err)
		}
		got := sources(ids[i])
		if len(got) != 3 || got[gammonnet.EngineVersion] != "1-ply" || got[analyst.GrebeIdentity.Version] != "Quick" {
			t.Errorf("after the paste: %v", got)
		}
	}
	if n := stale(analyst.AtPly(2, 0, 0)); n != 0 {
		t.Errorf("%d rows an import stands on are stale", n)
	}
}

// setLibraryTable makes the Rockwell-Kazaross table current, as a library
// chosen under an earlier version may have it.
func setLibraryTable(t *testing.T, d *Database) int64 {
	t.Helper()
	table, err := d.ImportMET("pkg/blunderdb/engine/testdata/met/Rockwell-Kazaross.xml")
	if err != nil {
		t.Fatal(err)
	}
	keepTable(t, d, table.ID)
	return table.ID
}

// keepTable makes the table id current past the refusal a user meets.
func keepTable(t *testing.T, d *Database, id int64) {
	t.Helper()
	if err := d.store.MatchEquityTables().SetCurrent(context.Background(), "", id); err != nil {
		t.Fatal(err)
	}
}

// Under another match equity table Grebe values everything with its own, and
// its verdicts name no table: a match score, a beaver, a cube beyond 64. The
// passes end. No table but the built-in one can be made current.
func TestBatchUnderAnotherTable(t *testing.T) {
	ctx := context.Background()
	d := newBatchTestDB(t)
	match := racePosition(6, 18, domain.White)
	match.Score = [2]int{3, 5}
	beaver, err := domain.DecodeXGID("XGID=-a----E-C----E---bbbbbbbB-:0:0:1:00:0:0:0:0:10")
	if err != nil {
		t.Fatal(err)
	}
	beaver.HasBeaver = 1
	high := racePosition(6, 17, domain.White)
	high.Cube = domain.Cube{Owner: high.PlayerOnRoll, Value: 7}
	money := racePosition(6, 19, domain.White)
	var ids []int64
	for _, p := range []*Position{&money, &match, &beaver, &high} {
		id, err := d.SavePosition(p)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	table := setLibraryTable(t, d)

	quick := analyst.Settings{Engine: "Grebe", Level: "Quick"}
	smart := analyst.Settings{Engine: "Grebe", Level: "Smart"}
	for _, pass := range []struct {
		name string
		run  func(context.Context, *Database, analyst.Settings, int, func(), func(int, int)) (GammonNetBatchSummary, error)
		s    analyst.Settings
		want int // of them, one at a match score
	}{{"missing", AnalyzeMissing, quick, 4}, {"missing again", AnalyzeMissing, quick, 0}, {"stale", AnalyzeStale, smart, 4}, {"stale again", AnalyzeStale, smart, 0}} {
		if got, err := pass.run(ctx, d, pass.s, 2, nil, nil); err != nil || got != (GammonNetBatchSummary{Evaluated: pass.want, BuiltInMET: min(pass.want, 1)}) {
			t.Errorf("%s: %+v, %v; want %d evaluated", pass.name, got, err, pass.want)
		}
	}
	for _, id := range ids {
		a, err := d.LoadAnalysis(id)
		if err != nil {
			t.Fatal(err)
		}
		met, err := d.store.MatchEquityTables().OfAnalysis(ctx, "", id)
		if err != nil || met != 0 || a.AnalysisEngineVersion != analyst.GrebeIdentity.Version {
			t.Errorf("position %d: by %s, under table %d, %v", id, a.AnalysisEngineVersion, met, err)
		}
	}

	if err := d.SetCurrentMET(table); !errors.Is(err, mets.ErrFixedTable) || !errors.Is(err, storage.ErrInvalid) {
		t.Errorf("another table made current: %v", err)
	}
	if err := d.SetCurrentMET(0); err != nil {
		t.Errorf("back to the built-in table: %v", err)
	}
}

// Analysing again what gammonNet analysed, under whatever table, puts Grebe
// first and keeps gammonNet beside it, once: filling the gaps leaves the
// position alone, and saving the board never moves its source.
func TestRelaunchOverGammonNet(t *testing.T) {
	ctx := context.Background()
	quick := analyst.Settings{Engine: "Grebe", Level: "Quick"}
	play := domain.InitializePosition()
	play.DecisionType, play.Dice, play.Score = domain.CheckerAction, [2]int{4, 1}, [2]int{3, 5}
	cube := domain.InitializePosition()
	cube.DecisionType, cube.Dice, cube.Score = domain.CubeAction, [2]int{}, [2]int{3, 5}
	for _, other := range []bool{false, true} {
		t.Run(fmt.Sprintf("another table %v", other), func(t *testing.T) {
			d := newBatchTestDB(t)
			table := int64(0)
			if other {
				table = setLibraryTable(t, d)
			}
			ids := make([]int64, 2)
			for i, p := range []Position{play, cube} {
				var err error
				if ids[i], err = d.SavePosition(&p); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := AnalyzeMissing(ctx, d, analyst.AtPly(0, 0, 3), 1, nil, nil); err != nil {
				t.Fatal(err)
			}
			main := func() (out []string) {
				t.Helper()
				for _, id := range ids {
					a, err := d.LoadAnalysis(id)
					if err != nil {
						t.Fatal(err)
					}
					if a.DoublingCubeAnalysis != nil {
						out = append(out, a.DoublingCubeAnalysis.AnalysisEngine)
					} else {
						out = append(out, a.CheckerAnalysis.Moves[0].AnalysisEngine)
					}
					if !gammonnet.Identity.Holds(a) {
						t.Errorf("position %d: gammonNet's analysis is gone", id)
					}
				}
				return out
			}
			old := []string{gammonnet.EngineVersion, gammonnet.EngineVersion}
			if got, err := AnalyzeMissing(ctx, d, quick, 1, nil, nil); err != nil || got.Processed() != 0 || !slices.Equal(main(), old) {
				t.Errorf("filling the gaps: %+v, %v, %v", got, err, main())
			}
			if got, err := AnalyzeStale(ctx, d, quick, 1, nil, nil); err != nil || got.Processed() != 0 {
				t.Errorf("the stale pass: %+v, %v", got, err)
			}
			want := EvaluationWritten
			if other {
				want = EvaluationKept
			}
			for i, p := range []Position{play, cube} {
				a, err := analyst.Analyze(nil, p, nil, quick)
				if err != nil {
					t.Fatal(err)
				}
				if got, err := d.SaveDisplayedEvaluation(ids[i], *a, 0); err != nil || got != want {
					t.Errorf("saving the board: %q, %v; want %q", got, err, want)
				}
			}
			if got := main(); !slices.Equal(got, old) {
				t.Errorf("saving the board put first %v", got)
			}
			for i, id := range ids {
				if met, err := d.store.MatchEquityTables().OfAnalysis(ctx, "", id); err != nil || met != table {
					t.Errorf("position %d is tagged %d, %v; want %d", i, met, err, table)
				}
			}

			run := AnalysisRun{Scope: batch.Scope{Positions: ids, Cover: batch.Other}, Settings: quick, Jobs: 1}
			for pass, want := range []int{2, 0} {
				sum := GammonNetBatchSummary{Evaluated: want}
				if other {
					sum.BuiltInMET = want
				}
				if got, err := Analyze(ctx, d, run); err != nil || got != sum {
					t.Errorf("relaunched, pass %d: %+v, %v", pass, got, err)
				}
			}
			if got, want := main(), []string{analyst.GrebeIdentity.Version, analyst.GrebeIdentity.Version}; !slices.Equal(got, want) {
				t.Errorf("relaunched: %v lead", got)
			}
			for i, id := range ids {
				if met, err := d.store.MatchEquityTables().OfAnalysis(ctx, "", id); err != nil || met != 0 {
					t.Errorf("position %d is tagged %d, %v; Grebe has no table but the built-in one", i, met, err)
				}
			}
			if ids, err := StaleAnalysisIDs(d, quick); err != nil || len(ids) != 0 {
				t.Errorf("stale once relaunched: %v, %v", ids, err)
			}
		})
	}
}

// The first answer of a progressive evaluation is never stored.
func TestProvisionalEvaluationIsNotSaved(t *testing.T) {
	d := newBatchTestDB(t)
	p := racePosition(6, 19, domain.White)
	id, err := d.SavePosition(&p)
	if err != nil {
		t.Fatal(err)
	}
	instant := analyst.Settings{Engine: "Grebe", Level: analyst.InstantLevel}
	ev, err := instant.NewEvaluator(analyst.Budget{})
	if err != nil {
		t.Fatal(err)
	}
	v, err := ev.Evaluate(p, nil, instant)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := d.SaveDisplayedEvaluation(id, PositionAnalysis{DoublingCubeAnalysis: v.Cube}, 0); err != nil || got != EvaluationProvisional {
		t.Errorf("%q, %v", got, err)
	}
	if _, err := d.LoadAnalysis(id); err == nil {
		t.Error("a provisional answer was stored")
	}
}

// A play still at the instant level makes the list provisional wherever it
// ranks; plays taken to different depths by targeted searches do not.
func TestPartlyProvisionalMovesAreNotSaved(t *testing.T) {
	d := newBatchTestDB(t)
	p := racePosition(6, 19, domain.White)
	id, err := d.SavePosition(&p)
	if err != nil {
		t.Fatal(err)
	}
	moves := func(depths ...string) PositionAnalysis {
		c := &CheckerAnalysis{}
		for i, depth := range depths {
			c.Moves = append(c.Moves, CheckerMove{Index: i, Move: fmt.Sprintf("%d/%d", 13-i, 7-i), AnalysisEngine: analyst.GrebeIdentity.Version, AnalysisDepth: depth})
		}
		return PositionAnalysis{CheckerAnalysis: c}
	}
	if got, err := d.SaveDisplayedEvaluation(id, moves("Smart", "Quick", "Instant"), 0); err != nil || got != EvaluationProvisional {
		t.Errorf("one instant play: %q, %v", got, err)
	}
	if got, err := d.SaveDisplayedEvaluation(id, moves("Smart", "Quick"), 0); err != nil || got != EvaluationWritten {
		t.Errorf("mixed depths: %q, %v", got, err)
	}
}

// A row two engines share is refreshed only under the table that valued it: one
// view never ranks equities of two tables.
func TestStaleSweepKeepsOneTablePerRow(t *testing.T) {
	d := newBatchTestDB(t)
	ctx := context.Background()
	p := racePosition(6, 19, domain.White)
	p.Score = [2]int{3, 5}
	shared, err := d.SavePosition(&p)
	if err != nil {
		t.Fatal(err)
	}
	quick := analyst.Settings{Engine: "Grebe", Level: "Quick"}
	if _, err := AnalyzeMissing(ctx, d, quick, 1, nil, nil); err != nil {
		t.Fatal(err)
	}
	a, err := analyst.Analyze(nil, p, nil, analyst.AtPly(1, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := d.SaveDisplayedEvaluation(shared, *a, 0); err != nil || got != EvaluationWritten {
		t.Fatalf("%q, %v", got, err)
	}
	other := racePosition(8, 17, domain.White)
	other.Score = p.Score
	alone, err := d.SavePosition(&other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AnalyzeMissing(ctx, d, analyst.AtPly(1, 0, 0), 1, nil, nil); err != nil {
		t.Fatal(err)
	}
	table, err := d.ImportMET("pkg/blunderdb/engine/testdata/met/Rockwell-Kazaross.xml")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		met  int64
		want []int64
	}{{table.ID, []int64{alone}}, {0, []int64{shared, alone}}} {
		keepTable(t, d, tc.met)
		if got, err := StaleAnalysisIDs(d, analyst.AtPly(2, 0, 0)); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("under table %d: %v, %v; want %v", tc.met, got, err, tc.want)
		}
	}
}

// Every checker decision of an analysed match is scored, the played move past
// the candidates and past Grebe's filter included, by a first pass and by a
// stale one, bear-offs as a MAT file writes them ("2/0") included. A play the
// record does not say ("???") has no error, and is counted apart.
func TestBatchScoresEveryPlayedMove(t *testing.T) {
	d := newBatchTestDB(t)
	ctx := context.Background()
	if _, err := d.ImportGnuBGMatch("testdata/test.mat"); err != nil {
		t.Fatal(err)
	}
	unscored := func() (n, scored int) {
		t.Helper()
		if err := d.db.QueryRow(`SELECT COALESCE(SUM(a.best_move_equity_error IS NULL), 0), COALESCE(SUM(a.best_move_equity_error > 0), 0)
			FROM analysis a WHERE a.data IS NOT NULL AND EXISTS (SELECT 1 FROM move m WHERE m.position_id = a.position_id AND m.checker_move <> '')
			AND a.analysis_depth <> ''
			AND NOT EXISTS (SELECT 1 FROM move m WHERE m.position_id = a.position_id AND m.checker_move = '???')`).Scan(&n, &scored); err != nil {
			t.Fatal(err)
		}
		return n, scored
	}
	// Per move rather than per position: how many bear off as "2/0", and how
	// many of the analysed ones have no error, the unrecorded plays apart.
	moves := func() (bearoffs, unscored, unrecorded int) {
		t.Helper()
		if err := d.db.QueryRow(`SELECT SUM(checker_move LIKE '%/0%'), SUM(checker_move <> '???' AND decision_error_mp IS NULL), SUM(checker_move = '???')
			FROM move m JOIN position p ON p.id = m.position_id WHERE p.decision_type = 0 AND m.checker_move <> 'Cannot Move'`).Scan(&bearoffs, &unscored, &unrecorded); err != nil {
			t.Fatal(err)
		}
		return bearoffs, unscored, unrecorded
	}
	for _, step := range []struct {
		name string
		run  func(context.Context, *Database, analyst.Settings, int, func(), func(done, total int)) (GammonNetBatchSummary, error)
		s    analyst.Settings
		// The least the step must evaluate, and find an error in.
		evaluated, scored int
	}{
		{"missing", AnalyzeMissing, analyst.Settings{Engine: "Grebe", Level: "Quick"}, 200, 50},
		{"Grebe, stale", AnalyzeStale, analyst.Settings{Engine: "Grebe", Level: "Smart"}, 1, 1},
		{"missing, cut", AnalyzeMissing, analyst.AtPly(0, 0, 3), 200, 50},
		{"stale, cut", AnalyzeStale, analyst.AtPly(1, 0, 3), 20, 5},
	} {
		switch step.name {
		case "Grebe, stale":
			// One decision is enough of a level this slow: the play Quick's filter drops with the dearest error.
			if _, err := d.db.Exec(`DELETE FROM analysis WHERE position_id <> 122`); err != nil {
				t.Fatal(err)
			}
		case "stale, cut":
			if _, err := d.db.Exec(`DELETE FROM analysis WHERE position_id NOT BETWEEN 100 AND 140`); err != nil {
				t.Fatal(err)
			}
		case "missing, cut":
			if _, err := d.db.Exec(`DELETE FROM analysis`); err != nil {
				t.Fatal(err)
			}
		}
		sum, err := step.run(ctx, d, step.s, 0, nil, nil)
		if err != nil || sum.Evaluated < step.evaluated {
			t.Fatalf("%s: %+v, %v", step.name, sum, err)
		}
		if n, scored := unscored(); n != 0 || scored < step.scored {
			t.Errorf("%s: %d played moves unscored, %d with an error", step.name, n, scored)
		}
		if step.name == "missing" {
			if b, n, q := moves(); b != 40 || n != 0 || q != 3 {
				t.Errorf("%d bear-offs as n/0, %d readable plays without an error, %d unrecorded; want 40, 0, 3", b, n, q)
			}
		}
	}
}

// A gap filled under another table takes its match out of the statistics, and
// the batch counts it; the remedy it names, the built-in table and a pass beside
// the other sources, brings the match back.
func TestBuiltInTableIsCountedAndMended(t *testing.T) {
	d := newBatchTestDB(t)
	ctx := context.Background()
	if _, err := d.ImportGnuBGMatch("testdata/gnubg_selfplay_drops_7p.mat"); err != nil {
		t.Fatal(err)
	}
	setLibraryTable(t, d)
	players := func() int {
		t.Helper()
		rows, err := d.GetPlayerTable(StatsFilter{DecisionType: -1})
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	if _, err := AnalyzeMissing(ctx, d, analyst.AtPly(0, 0, 0), 0, nil, nil); err != nil {
		t.Fatal(err)
	}
	if players() != 2 {
		t.Fatalf("%d players analysed under the library's table, want 2", players())
	}
	var gap int64
	if err := d.db.QueryRow(`SELECT MIN(position_id) FROM analysis WHERE met_id IS NOT NULL`).Scan(&gap); err != nil {
		t.Fatal(err)
	}
	if err := d.store.Analyses().Delete(ctx, "", gap); err != nil {
		t.Fatal(err)
	}

	quick := analyst.Settings{Engine: "Grebe", Level: "Quick"}
	var record batch.Record
	sum, err := Analyze(ctx, d, AnalysisRun{Scope: batch.Scope{Cover: batch.Missing}, Settings: quick, Record: &record})
	if err != nil || sum.Evaluated != 1 || sum.BuiltInMET != 1 {
		t.Fatalf("the gap: %+v, %v", sum, err)
	}
	if got := record.IDs(batch.PartBuiltInMET); !slices.Equal(got, []int64{gap}) || record.Tally().BuiltInMET != 1 {
		t.Errorf("recorded %v, %+v; want position %d", got, record.Tally(), gap)
	}
	if players() != 0 {
		t.Errorf("%d players over two tables", players())
	}

	if err := d.SetCurrentMET(0); err != nil {
		t.Fatal(err)
	}
	sum, err = Analyze(ctx, d, AnalysisRun{Scope: batch.Scope{Cover: batch.Other}, Settings: quick})
	if err != nil || sum.Evaluated == 0 || sum.BuiltInMET != 0 {
		t.Errorf("beside the other sources: %+v, %v", sum, err)
	}
	if players() != 2 {
		t.Errorf("%d players once mended, want 2", players())
	}
}

// What a pass refused, the next one finds without an analysis still: it neither
// searches it nor gives the reason as news, on a borrowed handle too, and
// another level asks again.
func TestRefusalIsSaidOnce(t *testing.T) {
	d := newBatchTestDB(t)
	ctx := context.Background()
	p := racePosition(6, 19, domain.White)
	p.Score = [2]int{1, 60}
	if _, err := d.SavePosition(&p); err != nil {
		t.Fatal(err)
	}
	lent, err := Borrow(d)
	if err != nil {
		t.Fatal(err)
	}
	quick := analyst.Settings{Engine: "Grebe", Level: "Quick"}
	news := GammonNetBatchSummary{Refused: 1, Refusals: analyst.Refusals{RefusedRange: 1}}
	for _, pass := range []struct {
		name string
		on   *Database
		s    analyst.Settings
		want GammonNetBatchSummary
	}{
		{"first", d, quick, news},
		{"again", d, quick, GammonNetBatchSummary{Refused: 1}},
		{"on a borrowed handle", lent, quick, GammonNetBatchSummary{Refused: 1}},
		{"at another level", lent, analyst.Settings{Engine: "Grebe", Level: "Smart"}, news},
	} {
		if got, err := AnalyzeMissing(ctx, pass.on, pass.s, 1, nil, nil); err != nil || got != pass.want {
			t.Errorf("%s: %+v, %v; want %+v", pass.name, got, err, pass.want)
		}
	}
}
