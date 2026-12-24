package ingest

import (
	"context"
	"math"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// eachCubeAnalysis calls fn on every cube analysis of g, with the position its
// chances are of: a play that follows a double carries the analysis of the
// double, made with the cube one level lower.
func eachCubeAnalysis(g *MatchGraph, fn func(prev, mv *MoveGraph, d *domain.DoublingCubeAnalysis)) {
	for _, game := range g.Games {
		var prev *MoveGraph
		for i := range game.Moves {
			mv := &game.Moves[i]
			for _, a := range mv.Analyses {
				if a != nil && a.DoublingCubeAnalysis != nil && a.DoublingCubeAnalysis.PlayerWinChances+a.DoublingCubeAnalysis.OpponentWinChances > 0 {
					fn(prev, mv, a.DoublingCubeAnalysis)
				}
			}
			prev = mv
		}
	}
}

// Each source's cubeless equities are those its own chances make at the score,
// on the side of the player on roll: XG's to its rounding, its double aside,
// which it evaluates apart; gnubg's exactly; BGBlitz's to what separates its
// match equity table from ours.
func TestEverySourceGivesTheCubelessEquitiesOfThePlayerOnRoll(t *testing.T) {
	const dir = "../../../testdata/"
	for _, tc := range []struct {
		file       string
		load       func(string) (*MatchGraph, error)
		nd, double float64
	}{
		{"charlot1-charlot2_7p_2025-11-08-2305.xg", MapXG, 0.002, 0.05},
		{"charlot1-charlot2_7p_2025-11-08-2305.sgf", MapGnuBG, 0.002, 0.004},
		{"test.sgf", MapGnuBG, 0.002, 0.004},
		{"TachiAI_V_player_Nov_2__2025__16_55.bgf", MapBGF, 0.08, 0.16},
	} {
		t.Run(tc.file, func(t *testing.T) {
			g, err := tc.load(dir + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			seen, answers, off := 0, 0, 0
			eachCubeAnalysis(g, func(prev, mv *MoveGraph, d *domain.DoublingCubeAnalysis) {
				near := func(pos *domain.Position) bool {
					nd, double, ok := cubeless.Of(d, pos, nil)
					return ok && math.Abs(d.CubelessNoDoubleEquity-nd) <= tc.nd && math.Abs(d.CubelessDoubleEquity-double) <= tc.double
				}
				seen++
				if domain.IsResponsePosition(mv.Position) {
					answers++
				}
				before := *mv.Position
				before.Cube.Value--
				if !near(mv.Position) && (mv.Position.DecisionType != domain.CheckerAction || !near(&before)) {
					off++
					t.Errorf("score %v cube %v decision %d, win %.2f: %.4f %.4f", mv.Position.Score, mv.Position.Cube, mv.Position.DecisionType, d.PlayerWinChances, d.CubelessNoDoubleEquity, d.CubelessDoubleEquity)
				}
			})
			if seen == 0 || tc.nd == 0.002 && answers == 0 && filepath.Ext(tc.file) == ".xg" {
				t.Errorf("%d analyses, %d answers: the file proves nothing", seen, answers)
			}
		})
	}
}

// XG prints the double from its evaluation of the doubled position, which its
// no-double chances do not make: the file's own value is the one stored.
func TestXGDoubleIsItsOwnEvaluation(t *testing.T) {
	g, err := MapXG("../../../testdata/charlot1-charlot2_7p_2025-11-08-2305.xg")
	if err != nil {
		t.Fatal(err)
	}
	apart := 0
	eachCubeAnalysis(g, func(_, mv *MoveGraph, d *domain.DoublingCubeAnalysis) {
		if mv.Position.DecisionType != domain.CubeAction || domain.IsResponsePosition(mv.Position) {
			return
		}
		if _, double, ok := cubeless.Of(d, mv.Position, nil); ok && math.Abs(double-d.CubelessDoubleEquity) > 0.002 {
			apart++
		}
	})
	if apart == 0 {
		t.Error("every double is derived from the no-double chances")
	}
}

// A match stored with the former equities takes the file's when it comes in
// again: same engine, depth and chances, so nothing else tells them apart.
func TestReimportBringsTheCubelessEquities(t *testing.T) {
	ctx := context.Background()
	s, err := sqlite.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	graph := func(nd, double, win float64) *MatchGraph {
		g := analysedGraph("3-ply", 0.20)
		d := g.Games[0].Moves[0].Analyses[0].DoublingCubeAnalysis
		d.PlayerWinChances, d.OpponentWinChances = win, 100-win
		d.CubelessNoDoubleEquity, d.CubelessDoubleEquity = nd, double
		return g
	}
	stored := func() (float64, float64) {
		d := storedAnalysis(t, s).DoublingCubeAnalysis
		return d.CubelessNoDoubleEquity, d.CubelessDoubleEquity
	}
	writeGraph(t, s, graph(0.3, 0.3, 60))
	writeGraph(t, s, graph(0.9, 0.9, 80))
	if nd, double := stored(); nd != 0.3 || double != 0.3 {
		t.Errorf("another evaluation of the same depth replaced the stored one: %v %v", nd, double)
	}
	writeGraph(t, s, graph(0.3, 0.62, 60))
	if nd, double := stored(); nd != 0.3 || double != 0.62 {
		t.Errorf("read again: %v %v, want 0.3 0.62", nd, double)
	}
}

// A BGBlitz file journaled before its equities were read right is decoded
// again, once.
func TestKnownFileUnderTheCubelessFloor(t *testing.T) {
	ctx := context.Background()
	s, err := sqlite.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	dir := filepath.Join("..", "..", "..", "testdata")
	paths := []string{filepath.Join(dir, "TachiAI_V_player_Nov_2__2025__16_55.bgf"), filepath.Join(dir, "test.sgf")}
	files := importBatch(t, ctx, s, paths, nil)
	if _, err := s.SQLDB().ExecContext(ctx, `INSERT INTO metadata (key, value) SELECT 'cubeless_import_floor', MAX(id) FROM import_batch_file`); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{false, true} {
		if _, ok, err := s.ImportBatches().KnownFile(ctx, "", files[i].SHA256); ok != want || err != nil {
			t.Errorf("%s known = %v, %v; want %v", filepath.Base(paths[i]), ok, err, want)
		}
	}
	importBatch(t, ctx, s, paths[:1], KnownFiles(ctx, s.ImportBatches(), "", nil))
	if _, ok, err := s.ImportBatches().KnownFile(ctx, "", files[0].SHA256); !ok || err != nil {
		t.Errorf("known once imported again: %v, %v", ok, err)
	}
}

// A library brought in is repaired as an opened one is, unless its schema says
// its equities are already right.
func TestRepairSourceCubeless(t *testing.T) {
	pos := &domain.Position{DecisionType: domain.CubeAction, Score: [2]int{7, 5}, Cube: domain.Cube{Owner: domain.None}}
	for version, want := range map[string]bool{"2.68.0": true, "2.69.0": false, "?": false} {
		a := &domain.PositionAnalysis{DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "gammonNet v1.9.0", PlayerWinChances: 60, OpponentWinChances: 40}}
		RepairSourceCubeless(version, pos, a, nil, 0)
		if got := a.DoublingCubeAnalysis.CubelessDoubleEquity != 0; got != want {
			t.Errorf("source %s repaired = %v, want %v", version, got, want)
		}
	}
	RepairSourceCubeless("2.68.0", pos, nil, nil, 0)
}
