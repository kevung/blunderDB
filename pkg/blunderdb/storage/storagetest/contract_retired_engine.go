package storagetest

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testRetiredEngine: in a library XG, gammonNet, Grebe and entries without a
// label share, gammonNet's stay its own and no batch started for something else
// writes on them. Analysed again on demand they give Grebe the first place, in
// all that is derived from the row, and stay beside it.
func testRetiredEngine(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	grebe := analyst.GrebeIdentity.Version
	type match struct {
		id  int64
		ids [2]int64
	}
	library := map[string]match{}
	for i, label := range []string{"XG", "gammonNet v1.2.1", gammonnet.EngineVersion, "", grebe, "Grebe old"} {
		id, ids := besideFixtureAt(t, s, label, 2*i)
		library[label] = match{id, ids}
		defer func() {
			if err := s.Matches().DeleteCascade(ctx, "", id); err != nil {
				t.Error(err)
			}
		}()
	}
	load := func(id int64) *domain.PositionAnalysis {
		t.Helper()
		a, err := s.Analyses().Load(ctx, "", id)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	save := func(write func(context.Context, storage.Storage, string, int64, *domain.PositionAnalysis, int64) error, m match) {
		t.Helper()
		for i, a := range besideAnalyses(grebe, "Smart", 0.15) {
			if err := write(ctx, s, "", m.ids[i], &a, 0); err != nil {
				t.Fatal(err)
			}
		}
	}

	owner := map[string]string{"gammonNet v1.2.1": "gammonNet", gammonnet.EngineVersion: "gammonNet", "": "gammonNet", grebe: "Grebe", "Grebe old": "Grebe"}
	rows := map[int64]*domain.PositionAnalysis{}
	for label, m := range library {
		for i, id := range m.ids {
			a := load(id)
			rows[id] = a
			if want, ours := owner[label]; ours && analyst.Author(a).Identity().Name != want {
				t.Errorf("%q, decision %d: by %s, want %s", label, i, analyst.Author(a).Identity().Name, want)
			}
			if want := label == "XG" || label == ""; analyst.IsImported(a) != want {
				t.Errorf("%q, decision %d: imported %v", label, i, !want)
			}
		}
	}

	gather := func(c batch.Cover, level string) []int64 {
		t.Helper()
		var all []int64
		for _, m := range library {
			all = append(all, m.ids[:]...)
		}
		w, err := batch.Gather(ctx, s, "", batch.Scope{Positions: all, Cover: c}, analyst.Settings{Engine: "Grebe", Level: level})
		if err != nil {
			t.Fatal(err)
		}
		return w.IDs
	}
	if got := gather(batch.Missing, "Smart"); len(got) != 0 {
		t.Errorf("without an analysis: %v", got)
	}
	// "3-ply" is no level of Grebe's: both its rows are outdated.
	kept, old := library[grebe].ids, library["Grebe old"].ids
	want := slices.Concat(kept[:], old[:])
	slices.Sort(want)
	if got := gather(batch.Stale, "Smart"); !slices.Equal(got, want) {
		t.Errorf("stale: %v, want Grebe's alone, %v", got, want)
	}
	save(rollouts.SaveRelaunchedAnalysis, library[grebe])
	save(rollouts.SaveRelaunchedAnalysis, library["Grebe old"])
	if got := gather(batch.Stale, "Smart"); len(got) != 0 {
		t.Errorf("stale once refreshed: %v", got)
	}
	for _, label := range []string{"XG", "gammonNet v1.2.1", gammonnet.EngineVersion, ""} {
		for _, id := range library[label].ids {
			if got := load(id); !reflect.DeepEqual(got, rows[id]) {
				t.Errorf("%q: the row reads %+v, was %+v", label, got, rows[id])
			}
		}
	}

	for _, label := range []string{"gammonNet v1.2.1", gammonnet.EngineVersion} {
		m := library[label]
		before := besideState(t, s, m.id, m.ids)
		save(rollouts.SaveValuedAnalysis, m)
		if got := besideState(t, s, m.id, m.ids); !reflect.DeepEqual(got, before) {
			t.Errorf("%s, a verdict saved beside: %+v, was %+v", label, got, before)
		}
		if got := gather(batch.Other, "Smart"); !slices.Contains(got, m.ids[0]) || !slices.Contains(got, m.ids[1]) {
			t.Errorf("%s leads and is left out of %v", label, got)
		}
		save(rollouts.SaveRelaunchedAnalysis, m)
		if got := gather(batch.Other, "Smart"); slices.Contains(got, m.ids[0]) || slices.Contains(got, m.ids[1]) {
			t.Errorf("%s relaunched is still among %v", label, got)
		}
		play, cube := load(m.ids[0]), load(m.ids[1])
		if len(play.AllCheckerAnalyses) != 2 || play.AllCheckerAnalyses[0].AnalysisEngine != grebe || play.AllCheckerAnalyses[1].AnalysisEngine != label ||
			play.CheckerAnalysis.Moves[0].AnalysisEngine != grebe {
			t.Errorf("%s, the play: %+v", label, play)
		}
		if len(cube.AllCubeAnalyses) != 2 || cube.DoublingCubeAnalysis.AnalysisEngine != grebe || !slices.ContainsFunc(cube.AllCubeAnalyses, func(c domain.DoublingCubeAnalysis) bool { return c.AnalysisEngine == label }) {
			t.Errorf("%s, the cube: %+v", label, cube)
		}
		after := besideState(t, s, m.id, m.ids)

		// The numbers are those of the match Grebe alone analysed.
		for i, a := range besideAnalyses(grebe, "Smart", 0.15) {
			a.PlayedMoves, a.PlayedCubeActions = play.PlayedMoves, nil
			if i == 1 {
				a.PlayedMoves, a.PlayedCubeActions = nil, cube.PlayedCubeActions
			}
			if err := s.Analyses().Save(ctx, "", m.ids[i], &a); err != nil {
				t.Fatal(err)
			}
		}
		alone := besideState(t, s, m.id, m.ids)
		for name, want := range alone {
			if name != "engines" && !reflect.DeepEqual(after[name], want) {
				t.Errorf("%s relaunched, %s: %+v, Grebe alone %+v", label, name, after[name], want)
			}
		}
		if reflect.DeepEqual(after["losses"], before["losses"]) {
			t.Errorf("%s relaunched: the losses did not move from %+v", label, before["losses"])
		}
	}
}
