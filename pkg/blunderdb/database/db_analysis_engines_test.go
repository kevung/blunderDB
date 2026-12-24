package database

import (
	"context"
	"errors"
	"slices"
	"strings"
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

// Under another match equity table, an engine that has only its own refuses
// the match scores by name, and its verdict never joins one that table valued.
func TestGrebeRefusesTheLibrarysTable(t *testing.T) {
	d := newBatchTestDB(t)
	p := racePosition(6, 19, domain.White)
	p.Score = [2]int{3, 5}
	posID, err := d.SavePosition(&p)
	if err != nil {
		t.Fatal(err)
	}
	table, err := d.ImportMET("pkg/blunderdb/engine/testdata/met/Rockwell-Kazaross.xml")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetCurrentMET(table.ID); err != nil {
		t.Fatal(err)
	}
	quick := analyst.Settings{Engine: "Grebe", Level: "Quick"}
	if got, err := AnalyzeMissing(context.Background(), d, quick, 1, nil, nil); err != nil || got.Refused != 1 || got.RefusedTable != 1 {
		t.Errorf("the batch: %+v, %v", got, err)
	}
	if _, err := AnalyzeMissing(context.Background(), d, analyst.AtPly(0, 0, 0), 1, nil, nil); err != nil {
		t.Fatal(err)
	}
	a, err := analyst.Analyze(nil, p, nil, quick)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := d.SaveDisplayedEvaluation(posID, *a, 0); err != nil || got != EvaluationKept {
		t.Errorf("beside a verdict of another table: %q, %v", got, err)
	}
	if id, err := d.store.MatchEquityTables().OfAnalysis(context.Background(), "", posID); err != nil || id != table.ID {
		t.Errorf("gammonNet's verdict is tagged %d, %v; want %d", id, err, table.ID)
	}
}

// What Grebe declines, gammonNet evaluates under its own name and table when no
// one chose Grebe, and is counted apart; a chosen Grebe refuses it by reason. A
// further pass finds nothing to do again, nor to say again.
func TestBatchRecourse(t *testing.T) {
	ctx := context.Background()
	money := racePosition(6, 19, domain.White)
	match := racePosition(6, 18, domain.White)
	match.Score = [2]int{3, 5}
	beaver, err := domain.DecodeXGID("XGID=-a----E-C----E---bbbbbbbB-:0:0:1:00:0:0:0:0:10")
	if err != nil {
		t.Fatal(err)
	}
	beaver.HasBeaver = 1
	high := racePosition(6, 17, domain.White)
	high.Cube = domain.Cube{Owner: high.PlayerOnRoll, Value: 7}
	open := func(t *testing.T) (*Database, map[int64]string, int64) {
		d := newBatchTestDB(t)
		by := map[int64]string{}
		for _, p := range []struct {
			pos Position
			by  string
		}{{money, "Grebe"}, {match, "gammonNet"}, {beaver, "gammonNet"}, {high, "gammonNet"}} {
			id, err := d.SavePosition(&p.pos)
			if err != nil {
				t.Fatal(err)
			}
			by[id] = p.by
		}
		table, err := d.ImportMET("pkg/blunderdb/engine/testdata/met/Rockwell-Kazaross.xml")
		if err != nil {
			t.Fatal(err)
		}
		if err := d.SetCurrentMET(table.ID); err != nil {
			t.Fatal(err)
		}
		return d, by, table.ID
	}
	unchosen, err := analyst.Choice{Level: "Quick", Batch: true}.Choose(2, 0)
	if err != nil || !unchosen.Unchosen {
		t.Fatalf("%+v, %v", unchosen, err)
	}
	chosen := unchosen
	chosen.Unchosen = false
	smart := unchosen
	smart.Level = "Smart"

	t.Run("no engine chosen", func(t *testing.T) {
		d, by, table := open(t)
		got, err := AnalyzeMissing(ctx, d, unchosen, 2, nil, nil)
		if err != nil || got != (GammonNetBatchSummary{Evaluated: 4, Recourse: 3}) {
			t.Fatalf("%+v, %v", got, err)
		}
		for id, want := range by {
			a, err := d.LoadAnalysis(id)
			if err != nil {
				t.Fatal(err)
			}
			if name := analyst.Author(a).Identity().Name; name != want || !strings.HasPrefix(a.AnalysisEngineVersion, want) {
				t.Errorf("position %d is by %s (%s), want %s", id, name, a.AnalysisEngineVersion, want)
			}
			met, err := d.store.MatchEquityTables().OfAnalysis(ctx, "", id)
			if wantMET := map[string]int64{"Grebe": 0, "gammonNet": table}[want]; err != nil || met != wantMET {
				t.Errorf("position %d is tagged %d, %v; want %d", id, met, err, wantMET)
			}
		}
		if got, err := AnalyzeMissing(ctx, d, unchosen, 2, nil, nil); err != nil || got.Processed() != 0 {
			t.Errorf("a second pass: %+v, %v", got, err)
		}
		if got, err := AnalyzeStale(ctx, d, smart, 2, nil, nil); err != nil || got != (GammonNetBatchSummary{Evaluated: 1}) {
			t.Errorf("a stale pass: %+v, %v", got, err)
		}
	})
	t.Run("Grebe chosen", func(t *testing.T) {
		d, _, _ := open(t)
		got, err := AnalyzeMissing(ctx, d, chosen, 2, nil, nil)
		if err != nil || got != (GammonNetBatchSummary{Evaluated: 1, Refused: 3, Refusals: analyst.Refusals{RefusedBeaver: 1, RefusedTable: 1, RefusedRange: 1}}) {
			t.Fatalf("%+v, %v", got, err)
		}
		lent, err := Borrow(d)
		if err != nil {
			t.Fatal(err)
		}
		for name, h := range map[string]*Database{"the library": d, "a borrowed handle": lent} {
			if got, err := AnalyzeMissing(ctx, h, chosen, 2, nil, nil); err != nil || got != (GammonNetBatchSummary{Refused: 3}) {
				t.Errorf("a second pass on %s says it again: %+v, %v", name, got, err)
			}
		}
		if got, err := AnalyzeMissing(ctx, d, unchosen, 2, nil, nil); err != nil || got.Evaluated != 3 {
			t.Errorf("then no engine chosen: %+v, %v", got, err)
		}
	})
	// Grebe's own entries turned out of its reach: the pass that refreshes them
	// ends, whatever the reason.
	t.Run("stale", func(t *testing.T) {
		d, by, _ := open(t)
		for id := range by {
			old := PositionAnalysis{AnalysisType: "DoublingCube", AnalysisEngineVersion: "Grebe old", DoublingCubeAnalysis: &DoublingCubeAnalysis{
				AnalysisEngine: "Grebe old", AnalysisDepth: "Quick", BestCubeAction: "No Double"}}
			if err := d.saveAnalysisAt(d.currentGeneration(), id, old, 0); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := AnalyzeStale(ctx, d, unchosen, 2, nil, nil); err != nil || got != (GammonNetBatchSummary{Evaluated: 3, Recourse: 2}) {
			t.Errorf("the match score is left to its table: %+v, %v", got, err)
		}
		if ids, err := StaleAnalysisIDs(d, unchosen); err != nil || len(ids) != 0 {
			t.Errorf("still stale: %v, %v", ids, err)
		}
		if err := d.SetCurrentMET(0); err != nil {
			t.Fatal(err)
		}
		if ids, err := StaleAnalysisIDs(d, unchosen); err != nil || len(ids) != 1 {
			t.Errorf("under its own table: %v, %v", ids, err)
		}
		for pass, want := range []GammonNetBatchSummary{{Evaluated: 1}, {}} {
			if got, err := AnalyzeStale(ctx, d, unchosen, 2, nil, nil); err != nil || got != want {
				t.Errorf("pass %d under its own table: %+v, %v", pass, got, err)
			}
		}
	})
}

// Under one table for both engines, only the retired entry of the engine asked
// for keeps a row the recourse valued from being stale again.
func TestStaleSweepEndsOnTheRecourse(t *testing.T) {
	ctx := context.Background()
	d := newBatchTestDB(t)
	p, err := domain.DecodeXGID("XGID=-a----E-C----E---bbbbbbbB-:0:0:1:00:0:0:0:0:10")
	if err != nil {
		t.Fatal(err)
	}
	p.HasBeaver = 1
	id, err := d.SavePosition(&p)
	if err != nil {
		t.Fatal(err)
	}
	old := PositionAnalysis{AnalysisType: "DoublingCube", AnalysisEngineVersion: "Grebe old", DoublingCubeAnalysis: &DoublingCubeAnalysis{
		AnalysisEngine: "Grebe old", AnalysisDepth: "Quick", BestCubeAction: "No Double"}}
	if err := d.saveAnalysisAt(d.currentGeneration(), id, old, 0); err != nil {
		t.Fatal(err)
	}
	unchosen := analyst.Settings{Engine: "Grebe", Level: "Quick", Unchosen: true}
	for pass, want := range []GammonNetBatchSummary{{Evaluated: 1, Recourse: 1}, {}} {
		if got, err := AnalyzeStale(ctx, d, unchosen, 1, nil, nil); err != nil || got != want {
			t.Errorf("pass %d: %+v, %v", pass, got, err)
		}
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
	a, err := analyst.Analyze(nil, p, nil, analyst.AtPly(0, 0, 0))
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
	if _, err := AnalyzeMissing(ctx, d, analyst.AtPly(0, 0, 0), 1, nil, nil); err != nil {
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
		if err := d.SetCurrentMET(tc.met); err != nil {
			t.Fatal(err)
		}
		if got, err := StaleAnalysisIDs(d, analyst.AtPly(1, 0, 0)); err != nil || !slices.Equal(got, tc.want) {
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
