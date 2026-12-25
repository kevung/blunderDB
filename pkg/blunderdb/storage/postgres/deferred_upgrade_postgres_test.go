//go:build postgres

package postgres_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	pg "github.com/kevung/blunderdb/pkg/blunderdb/storage/postgres"
)

// TestDeferredUpgrade_WindowOfAMigration follows a library between the 085 and
// 086 migrations and the passes they leave. An analysis they have not reached
// reads as upgraded, and stays so once another is merged into it. A right one
// brought in meanwhile, older than the migrations by its own date and looking
// like a fault, goes through untouched.
func TestDeferredUpgrade_WindowOfAMigration(t *testing.T) {
	ctx := context.Background()
	const scope = "1"
	s, conn, _ := openAsRLSOwner(t)
	at := time.Now().Add(-48 * time.Hour)
	former := func(double float64) *domain.PositionAnalysis {
		return &domain.PositionAnalysis{AnalysisType: "DoublingCube", AnalysisEngineVersion: "XG", CreationDate: at, LastModifiedDate: at,
			DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "XG", AnalysisDepth: "XG Roller", PlayerWinChances: 66.65, PlayerGammonChances: 41.35,
				PlayerBackgammonChances: 1.87, OpponentWinChances: 33.35, OpponentGammonChances: 8.60, OpponentBackgammonChances: 0.55,
				CubelessNoDoubleEquity: 0.680, CubelessDoubleEquity: double},
			CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{{Move: "8/5 6/5", AnalysisEngine: "XG", AnalysisDepth: "XG Roller", Equity: 0.2}}}}
	}
	position := func(n int) int64 {
		p := domain.InitializePosition()
		p.DecisionType, p.PlayerOnRoll, p.Score, p.Dice = domain.CubeAction, domain.Black, [2]int{7, 5}, [2]int{0, 0}
		p.Board.Points[6].Checkers -= n
		p.Board.Points[4].Checkers, p.Board.Points[4].Color = n, p.Board.Points[6].Color
		id, err := s.Positions().Save(ctx, scope, &p)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	save := func(id int64, a *domain.PositionAnalysis) {
		if err := s.Analyses().Save(ctx, scope, id, a); err != nil {
			t.Fatal(err)
		}
	}
	untouched, merged, resaved, received := position(1), position(2), position(3), position(4)
	for _, id := range []int64{untouched, merged, resaved} {
		save(id, former(0.680))
	}
	for _, q := range []string{
		`DELETE FROM metadata WHERE key LIKE 'cubeless%' OR key LIKE 'xg_levels%'`,
		`DELETE FROM schema_migrations WHERE version IN ('085_xg_levels', '086_cubeless_equities')`,
	} {
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	check := func(when string, id int64, level string, double float64) {
		t.Helper()
		one, err := s.Analyses().Load(ctx, scope, id)
		if err != nil {
			t.Fatal(err)
		}
		many, err := s.Analyses().LoadMany(ctx, scope, []int64{id})
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range []*domain.PositionAnalysis{one, many[id]} {
			d := a.DoublingCubeAnalysis
			for i := range a.AllCubeAnalyses {
				if a.AllCubeAnalyses[i].AnalysisEngine == "XG" {
					d = &a.AllCubeAnalyses[i]
				}
			}
			if d.AnalysisDepth != level || a.CheckerAnalysis.Moves[0].AnalysisDepth != level || math.Abs(d.CubelessDoubleEquity-double) > 0.0015 {
				t.Errorf("%s: %s, play %s, double %v; want %s %v", when, d.AnalysisDepth, a.CheckerAnalysis.Moves[0].AnalysisDepth, d.CubelessDoubleEquity, level, double)
			}
		}
	}
	check("pending, not reached", untouched, "XG Roller+", 1.462)
	for rec, err := range s.Analyses().WithEngine(ctx, scope, "XG") {
		if err != nil {
			t.Fatal(err)
		}
		if got := rec.Analysis.DoublingCubeAnalysis.AnalysisDepth; got != "XG Roller+" {
			t.Errorf("walked: %s", got)
		}
	}

	if _, err := s.Analyses().Merge(ctx, scope, merged, nil, func(a *domain.PositionAnalysis) *domain.PositionAnalysis {
		own := *a.DoublingCubeAnalysis
		own.AnalysisEngine, own.AnalysisDepth, own.CubelessDoubleEquity = "GNUbg", "2-ply", 1.462
		a.AllCubeAnalyses = []domain.DoublingCubeAnalysis{*a.DoublingCubeAnalysis, own}
		a.LastModifiedDate = time.Now()
		return a
	}); err != nil {
		t.Fatal(err)
	}
	a, err := s.Analyses().Load(ctx, scope, resaved)
	if err != nil {
		t.Fatal(err)
	}
	save(resaved, a)
	right := former(1.360)
	save(received, right)

	for _, pass := range []func(context.Context, *pg.Storage, int) (bool, error){pg.BackfillXGLevels, pg.BackfillCubeless} {
		if ended, err := pass(ctx, s, 0); err != nil || !ended {
			t.Fatalf("pass: ended %v, %v", ended, err)
		}
	}
	check("reached by the pass", untouched, "XG Roller+", 1.462)
	check("merged before it", merged, "XG Roller+", 1.462)
	check("saved back before it", resaved, "XG Roller+", 1.462)
	check("received right", received, "XG Roller", 1.360)

	// Nothing is owed any more: what comes in keeps its own date.
	later := former(1.360)
	save(received, later)
	if a, err := s.Analyses().Load(ctx, scope, received); err != nil || !a.LastModifiedDate.Equal(at.Truncate(time.Second)) && !a.LastModifiedDate.Equal(at) {
		t.Errorf("dated %v, %v; want %v", a.LastModifiedDate, err, at)
	}
}
