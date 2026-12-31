package storagetest

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testVerdictOnMixedEngines: a view merged from several engines whose sources
// were not kept (ADR-0124) comes out of any verdict of this build as it went in,
// and everything read from it too; a batch says it refuses the position. The
// cube, whose analyses are one per engine, takes the verdict beside.
func testVerdictOnMixedEngines(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	for _, other := range []string{"GNUbg", "BGBlitz"} {
		t.Run(other, func(t *testing.T) {
			matchID, ids := besideFixture(t, s, "XG")
			t.Cleanup(func() {
				if err := s.Matches().DeleteCascade(ctx, "", matchID); err != nil {
					t.Fatal(err)
				}
			})
			mixed := besideAnalyses("XG", "3-ply", 0)[0]
			mixed.CreationDate = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			mixed.PlayedMoves = []string{"13/11 6/4"}
			mixed.CheckerAnalysis.Moves[1].AnalysisEngine = other
			if err := s.Analyses().Save(ctx, "", ids[0], &mixed); err != nil {
				t.Fatal(err)
			}
			stored := func() *domain.PositionAnalysis {
				t.Helper()
				a, err := s.Analyses().Load(ctx, "", ids[0])
				if err != nil {
					t.Fatal(err)
				}
				a.LastModifiedDate = mixed.LastModifiedDate
				return a
			}
			row, before := stored(), besideState(t, s, matchID, ids)
			if row.AllCheckerAnalyses != nil {
				t.Fatalf("the fixture keeps sources: %+v", row.AllCheckerAnalyses)
			}

			for _, e := range analyst.EngineNames() {
				settings, err := analyst.Choice{Engine: e, Batch: true}.Choose()
				if err != nil {
					t.Fatal(err)
				}
				work, err := batch.Gather(ctx, s, "", batch.Scope{Positions: ids[:], Cover: batch.Other}, settings)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(work.IDs, ids[0]) {
					t.Errorf("%s: the mixed position is left out of %v without a word", e, work.IDs)
				}
				if why, refused := work.Refuses(ids[0]); !refused || why != analyst.ReasonMixed {
					t.Errorf("%s: the batch would evaluate the mixed position (%q)", e, why)
				}
				if _, refused := work.Refuses(ids[1]); refused {
					t.Errorf("%s: the batch refuses the cube", e)
				}
				if slices.Contains(work.Evaluates(), ids[0]) {
					t.Errorf("%s: the mixed position is announced as work: %v", e, work.Evaluates())
				}
			}

			// An analysis saved or pasted, whatever its engine, leaves the
			// view as the verdicts do: it could only stand among the moves the
			// errors are measured in, in place of an imported evaluation.
			for _, label := range []string{analyst.GrebeIdentity.Version, engine.GammonNetVersion, "XG"} {
				pasted := besideAnalyses(label, "4-ply", 0.15)[0]
				if err := storage.SaveMergedAnalysis(ctx, s.Analyses(), "", ids[0], pasted); err != nil {
					t.Fatal(err)
				}
				if got := stored(); !reflect.DeepEqual(got, row) {
					t.Errorf("%s saved: the row is %+v, was %+v", label, got, row)
				}
			}

			for _, label := range []string{analyst.GrebeIdentity.Version, engine.GammonNetVersion} {
				for i, a := range besideAnalyses(label, "4-ply", 0.15) {
					if err := rollouts.SaveValuedAnalysis(ctx, s, "", ids[i], &a, 0); err != nil {
						t.Fatal(err)
					}
				}
				if got := stored(); !reflect.DeepEqual(got, row) {
					t.Errorf("%s verdict: the row is %+v, was %+v", label, got, row)
				}
				for name, was := range before {
					if got := besideState(t, s, matchID, ids)[name]; !reflect.DeepEqual(got, was) {
						t.Errorf("%s verdict, %s: %+v, was %+v", label, name, got, was)
					}
				}
			}
			cube, err := s.Analyses().Load(ctx, "", ids[1])
			if err != nil {
				t.Fatal(err)
			}
			if len(cube.AllCubeAnalyses) != 3 {
				t.Errorf("%d sources of the cube, want 3", len(cube.AllCubeAnalyses))
			}
		})
	}
}
