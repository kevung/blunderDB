package ingest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/xgparser/xgparser"
)

// The names are those of the PLAYERLEVEL table XG publishes with its file
// format; every mapper reads a level through it.
func TestXGLevelNames(t *testing.T) {
	for code, want := range map[int]string{
		0: "1-ply", 2: "3-ply", 6: "7-ply", 12: "3-ply", 100: "Rollout",
		998: "Book", 999: "Book", 1000: "XG Roller", 1001: "XG Roller+", 1002: "XG Roller++",
	} {
		checker := buildCheckerAnalysis([]xgparser.CheckerAnalysis{{AnalysisDepth: int16(code)}}, nil, nil)
		cube := buildCubeAnalysisFromText(&xgparser.CubeAnalysis{AnalysisDepth: int32(code)}, "")
		raw := buildRawCubeForNoDouble(&xgparser.EngineStructDoubleAction{Level: int32(code)})
		if a, b, c := checker.CheckerAnalysis.Moves[0].AnalysisDepth, cube.DoublingCubeAnalysis.AnalysisDepth, raw.DoublingCubeAnalysis.AnalysisDepth; a != want || b != want || c != want {
			t.Errorf("level %d: checker %q, cube %q, raw cube %q, want %q", code, a, b, c, want)
		}
	}
}

// XG Roller+ in a single-position file, a play and a cube.
func TestXGLevelOfAPositionFile(t *testing.T) {
	files, err := filepath.Glob("../../../testdata/xgp/*.xgp")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]int{}
	for _, f := range files {
		graphs, err := MapXGPPosition(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range graphs {
			for _, a := range g.Analyses {
				if a.CheckerAnalysis != nil {
					for _, m := range a.CheckerAnalysis.Moves {
						found["checker "+m.AnalysisDepth]++
					}
				}
				if a.DoublingCubeAnalysis != nil {
					found["cube "+a.DoublingCubeAnalysis.AnalysisDepth]++
				}
			}
		}
	}
	if found["checker XG Roller+"] == 0 || found["cube XG Roller+"] == 0 || found["checker XG Roller"]+found["cube XG Roller"] != 0 {
		t.Errorf("levels read: %v", found)
	}
}

// An .xg file journaled before its levels were read right is decoded again,
// once: the file read again under the right names replaces the misnamed
// analyses, "Book" included, and leaves one source.
func TestReimportNamesTheLevelsOnlyTheFileTells(t *testing.T) {
	ctx := context.Background()
	s, err := sqlite.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	path := filepath.Join("..", "..", "..", "testdata", "match_with_comment.xg")
	first := importBatch(t, ctx, s, []string{path}, nil)
	sha := first[0].SHA256
	if _, ok, err := s.ImportBatches().KnownFile(ctx, "", sha); !ok || err != nil {
		t.Fatalf("known without a floor: %v, %v", ok, err)
	}
	if _, err := s.SQLDB().ExecContext(ctx, `INSERT INTO metadata (key, value) SELECT 'xg_levels_import_floor', MAX(id) FROM import_batch_file`); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.ImportBatches().KnownFile(ctx, "", sha); ok || err != nil {
		t.Errorf("known under the floor: %v, %v", ok, err)
	}
	importBatch(t, ctx, s, []string{path}, KnownFiles(ctx, s.ImportBatches(), "", nil))
	if _, ok, err := s.ImportBatches().KnownFile(ctx, "", sha); !ok || err != nil {
		t.Errorf("known once imported again: %v, %v", ok, err)
	}

	for _, tc := range []struct{ stored, file string }{{"Book", "XG Roller"}, {"XG Roller", "XG Roller+"}, {"100", "Rollout"}} {
		s, err := sqlite.Open(ctx, ":memory:", nil)
		if err != nil {
			t.Fatal(err)
		}
		writeGraph(t, s, analysedGraph(tc.stored, 0.20))
		writeGraph(t, s, analysedGraph(tc.file, 0.20))
		a := storedAnalysis(t, s)
		if a.CheckerAnalysis.Moves[0].AnalysisDepth != tc.file || a.DoublingCubeAnalysis.AnalysisDepth != tc.file || a.AllCheckerAnalyses != nil {
			t.Errorf("%s read again as %s: %+v, cube %s, sources %+v", tc.stored, tc.file, a.CheckerAnalysis.Moves[0], a.DoublingCubeAnalysis.AnalysisDepth, a.AllCheckerAnalyses)
		}
		s.Close()
	}
}

// A rollout is kept when the same match comes in again analysed by an XG
// Roller, and replaces it.
func TestARolloutOutranksTheXGRollers(t *testing.T) {
	ctx := context.Background()
	for _, order := range [][2]string{{"Rollout", "XG Roller++"}, {"XG Roller++", "Rollout"}} {
		s, err := sqlite.Open(ctx, ":memory:", nil)
		if err != nil {
			t.Fatal(err)
		}
		writeGraph(t, s, analysedGraph(order[0], 0.20))
		writeGraph(t, s, analysedGraph(order[1], 0.10))
		if a := storedAnalysis(t, s); a.CheckerAnalysis.Moves[0].AnalysisDepth != "Rollout" || a.DoublingCubeAnalysis.AnalysisDepth != "Rollout" {
			t.Errorf("%v: view %s, cube %s", order, a.CheckerAnalysis.Moves[0].AnalysisDepth, a.DoublingCubeAnalysis.AnalysisDepth)
		}
		s.Close()
	}
}

func TestNameSourceXGLevels(t *testing.T) {
	for _, tc := range []struct {
		version string
		pasted  bool
		want    string
	}{{"2.67.0", false, "XG Roller+"}, {"2.67.0", true, "XG Roller"}, {"2.68.0", false, "XG Roller"}, {"?", false, "XG Roller"}} {
		a := domain.PositionAnalysis{DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "XG", AnalysisDepth: "XG Roller"}}
		NameSourceXGLevels(tc.version, &domain.Position{IndividuallyImported: tc.pasted}, &a)
		if got := a.DoublingCubeAnalysis.AnalysisDepth; got != tc.want {
			t.Errorf("source %s, pasted %v: %q, want %q", tc.version, tc.pasted, got, tc.want)
		}
	}
}
