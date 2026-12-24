package database

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// scopeLibrary holds four races: bare, the other three by XG, gammonNet, and
// both XG and the engine under test. xg and bare are played in a match.
func scopeLibrary(t *testing.T) (d *Database, quick analyst.Settings, ids map[string]int64) {
	t.Helper()
	analysttest.Register(t, &analysttest.Fake{})
	d = newBatchTestDB(t)
	quick = analyst.Settings{Engine: analysttest.Name, Level: "Quick"}
	ids = map[string]int64{}
	save := func(name string, white int) {
		p := racePosition(white, 25-white, domain.White)
		id, err := d.SavePosition(&p)
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	xg := func(name string) {
		if err := d.SaveAnalysis(ids[name], PositionAnalysis{
			AnalysisType: "DoublingCube", AnalysisEngineVersion: "XG 2.19",
			DoublingCubeAnalysis: &DoublingCubeAnalysis{
				AnalysisEngine: "XG 2.19", AnalysisDepth: "XG Roller++", BestCubeAction: "No Double",
				CubefulNoDoubleEquity: 0.1, CubefulDoubleTakeEquity: -0.2, CubefulDoublePassEquity: 1,
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	save("ours", 6)
	if _, err := d.AnalyzeMissingWithGammonNet(context.Background(), 0, 0, 0, 1, nil, nil); err != nil {
		t.Fatal(err)
	}
	save("both", 7)
	xg("both")
	if _, err := Analyze(context.Background(), d, AnalysisRun{Scope: batch.Scope{Positions: []int64{ids["both"]}, Cover: batch.Other}, Settings: quick}); err != nil {
		t.Fatal(err)
	}
	save("xg", 8)
	xg("xg")
	save("bare", 9)
	return d, quick, ids
}

// Each reach meets each cover, and what a scope counts is what it runs.
func TestAnalysisScopes(t *testing.T) {
	d, quick, ids := scopeLibrary(t)
	ctx := context.Background()
	match := linkPositionToMatch(t, d, "a", ids["xg"], ids["bare"])
	// A comma between two match ids reads as a range: the match between must stay out.
	between := linkPositionToMatch(t, d, "b", ids["ours"])
	last := linkPositionToMatch(t, d, "c", ids["both"])
	if between != match+1 || last != match+2 {
		t.Fatalf("matches %d, %d, %d are not consecutive", match, between, last)
	}
	for _, tc := range []struct {
		name  string
		scope batch.Scope
		want  []string
	}{
		{"library", batch.Scope{}, []string{"bare"}},
		{"library, other sources", batch.Scope{Cover: batch.Other}, []string{"ours", "xg", "bare"}},
		{"match", batch.Scope{Matches: []int64{match}}, []string{"bare"}},
		{"match, other sources", batch.Scope{Matches: []int64{match}, Cover: batch.Other}, []string{"xg", "bare"}},
		{"two matches", batch.Scope{Matches: []int64{match, last}, Cover: batch.Other}, []string{"xg", "bare"}},
		{"match, another deleted since", batch.Scope{Matches: []int64{999, match}}, []string{"bare"}},
		{"analysed match", batch.Scope{Matches: []int64{between}}, nil},
		{"positions", batch.Scope{Positions: []int64{ids["bare"], ids["ours"], 12345}}, []string{"bare"}},
		{"positions, other sources", batch.Scope{Positions: []int64{ids["bare"], ids["ours"], ids["both"], 12345}, Cover: batch.Other}, []string{"ours", "bare"}},
		{"query", batch.Scope{Query: ptr("ma1"), Cover: batch.Other}, []string{"xg", "bare"}},
	} {
		var want []int64
		for _, name := range tc.want {
			want = append(want, ids[name])
		}
		got, err := GatherAnalysis(ctx, d, tc.scope, quick)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v, %v; want %v (%v)", tc.name, got, err, tc.want, want)
		}
	}
	for name, bad := range map[string]batch.Scope{
		"two reaches":   {Matches: []int64{1}, Positions: []int64{1}},
		"no match id":   {Matches: []int64{0}},
		"unknown cover": {Cover: "all"},
		"unknown token": {Query: ptr("nonsense!!")},
		// Each of these would be the whole library, read as no reach at all.
		"empty match list":      {Matches: []int64{}},
		"empty tournament list": {Tournaments: []int64{}},
		"empty position list":   {Positions: []int64{}},
		"empty query":           {Query: ptr(" ")},
	} {
		if _, err := GatherAnalysis(ctx, d, bad, quick); !errors.Is(err, storage.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	// What is not there has nothing left to analyse, which is not the same as
	// being analysed already.
	for name, absent := range map[string]batch.Scope{
		"matches": {Matches: []int64{998, 999}}, "tournament": {Tournaments: []int64{999}}, "positions": {Positions: []int64{12345}},
	} {
		if _, err := GatherAnalysis(ctx, d, absent, quick); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("absent %s: %v, want ErrNotFound", name, err)
		}
	}
}

// Another source keeps its analysis, and the engine's stands beside it.
func TestAnalysisBesideAnotherSource(t *testing.T) {
	d, quick, ids := scopeLibrary(t)
	ctx := context.Background()
	var rec batch.Record
	run := AnalysisRun{Scope: batch.Scope{Cover: batch.Other}, Settings: quick, Record: &rec}
	if sum, err := Analyze(ctx, d, run); err != nil || sum.Evaluated != 3 {
		t.Fatalf("%+v, %v; want 3 evaluated", sum, err)
	}
	a, err := d.LoadAnalysis(ids["xg"])
	if err != nil {
		t.Fatal(err)
	}
	engines := map[string]string{}
	for _, c := range a.AllCubeAnalyses {
		engines[c.AnalysisEngine] = c.AnalysisDepth
	}
	if engines["XG 2.19"] != "XG Roller++" || engines["Fake 1"] == "" {
		t.Errorf("sources after the batch: %v, want XG's and the engine's", engines)
	}
	if got := rec.IDs(batch.PartEvaluated); len(got) != 3 || rec.Tally().Evaluated != 3 {
		t.Errorf("recorded %v, %+v", got, rec.Tally())
	}
	if left, err := GatherAnalysis(ctx, d, run.Scope, quick); err != nil || len(left) != 0 {
		t.Errorf("left after the batch: %v, %v; want none", left, err)
	}
}

// A play whose analysis mixes engines without their sources is refused, and comes
// out of the batch and of the Eval panel as it went in.
func TestAnalysisLeavesMixedEnginesAlone(t *testing.T) {
	d, quick, _ := scopeLibrary(t)
	p := racePosition(5, 20, domain.White)
	p.DecisionType, p.Dice = domain.CheckerAction, [2]int{3, 1}
	id, err := d.SavePosition(&p)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SaveAnalysis(id, PositionAnalysis{AnalysisType: "CheckerMove", AnalysisEngineVersion: "XG", CheckerAnalysis: &CheckerAnalysis{Moves: []CheckerMove{
		{Move: "6/3 6/5", Equity: 0.5, AnalysisEngine: "XG", AnalysisDepth: "1-ply"},
		{Move: "6/2", Equity: 0.4, AnalysisEngine: "GNUbg", AnalysisDepth: "2-ply"},
	}}}); err != nil {
		t.Fatal(err)
	}
	before, err := d.LoadAnalysis(id)
	if err != nil {
		t.Fatal(err)
	}
	var rec batch.Record
	sum, err := Analyze(context.Background(), d, AnalysisRun{Scope: batch.Scope{Positions: []int64{id}, Cover: batch.Other}, Settings: quick, Record: &rec})
	if err != nil || sum.Refused != 1 || rec.Tally().RefusedMixed != 1 {
		t.Errorf("%+v, %+v, %v; want one refusal, for its mixed sources", sum, rec.Tally(), err)
	}
	verdict := PositionAnalysis{CheckerAnalysis: &CheckerAnalysis{Moves: []CheckerMove{{Move: "6/2", Equity: 0.9, AnalysisEngine: "Fake 1", AnalysisDepth: "1-ply"}}}}
	if got, err := d.SaveDisplayedEvaluation(id, verdict, 0); err != nil || got != EvaluationKept {
		t.Errorf("the Eval saved: %s, %v; want %s", got, err, EvaluationKept)
	}
	if after, err := d.LoadAnalysis(id); err != nil || !reflect.DeepEqual(after, before) {
		t.Errorf("%+v, %v; was %+v", after, err, before)
	}
}

// Where another source answers, an engine that declines leaves the position to
// it, even when no one chose the engine: the recourse fills gaps only.
func TestRecourseLeavesAnalysedPositionsAlone(t *testing.T) {
	w := batch.Work{}
	s := analyst.Settings{Unchosen: true}
	if !w.SettingsFor(1, s).Unchosen {
		t.Error("a position no source evaluated keeps the recourse")
	}
	d, quick, ids := scopeLibrary(t)
	quick.Unchosen = true
	work, err := batch.Gather(context.Background(), d.store, "", batch.Scope{Cover: batch.Other}, quick)
	if err != nil {
		t.Fatal(err)
	}
	for name, unchosen := range map[string]bool{"bare": true, "xg": false, "ours": false} {
		if got := work.SettingsFor(ids[name], quick).Unchosen; got != unchosen {
			t.Errorf("%s: unchosen = %v, want %v", name, got, unchosen)
		}
	}
}
