//go:build postgres

package postgres_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	pg "github.com/kevung/blunderdb/pkg/blunderdb/storage/postgres"
)

// TestMigrate_CubelessUnderRLS runs the deferred pass 086 leaves over a
// two-tenant library: the equities the stored chances settle are written, those
// of a pasted analysis are not; a row written while the pass was pending is not
// skipped, but keeps a double that a current import may have stated so; nothing
// is journalled.
func TestMigrate_CubelessUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	xg := func(nd, double float64) domain.DoublingCubeAnalysis {
		return domain.DoublingCubeAnalysis{AnalysisEngine: "XG", AnalysisDepth: "3-ply", PlayerWinChances: 66.65, PlayerGammonChances: 41.35,
			PlayerBackgammonChances: 1.87, OpponentWinChances: 33.35, OpponentGammonChances: 8.60, OpponentBackgammonChances: 0.55,
			CubelessNoDoubleEquity: nd, CubelessDoubleEquity: double}
	}
	gammon := xg(0, 0)
	gammon.AnalysisEngine = "gammonNet v1.9.0"
	seeds := []struct {
		d            domain.DoublingCubeAnalysis
		pasted, late bool
		nd, double   float64
	}{
		{gammon, false, false, 0.680, 1.462},
		{xg(0.680, 0.680), false, false, 0.680, 1.462},
		{xg(0.680, 1.360), false, false, 0.680, 1.462},
		{xg(0.680, 0.680), true, false, 0.680, 0.680},
		{xg(0.680, 0.680), false, true, 0.680, 1.462},
		{xg(0.680, 1.360), false, true, 0.680, 1.360},
	}
	ids := map[string][]int64{}
	for _, scope := range []string{"1", "2"} {
		for i, sd := range seeds {
			p := domain.InitializePosition()
			p.DecisionType, p.PlayerOnRoll, p.Score = domain.CubeAction, domain.Black, [2]int{7, 5}
			p.Dice = [2]int{0, 0}
			p.Board.Points[24].Checkers -= i % 3
			p.Board.Points[23].Checkers, p.Board.Points[23].Color = i%3, p.Board.Points[24].Color
			if i >= 3 {
				p.Board.Points[6].Checkers--
				p.Board.Points[4].Checkers, p.Board.Points[4].Color = 1, p.Board.Points[6].Color
			}
			pid, err := s.Positions().Save(ctx, scope, &p)
			if err != nil {
				t.Fatal(err)
			}
			a := domain.PositionAnalysis{AnalysisType: "DoublingCube", LastModifiedDate: time.Now().Add(-time.Hour), DoublingCubeAnalysis: &sd.d}
			if sd.pasted {
				a.XGID = "XGID=pasted"
			}
			if sd.late {
				a.LastModifiedDate = time.Now().Add(time.Hour)
			}
			if err := s.Analyses().Save(ctx, scope, pid, &a); err != nil {
				t.Fatal(err)
			}
			ids[scope] = append(ids[scope], pid)
		}
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM metadata WHERE key LIKE 'cubeless%'`,
		`DELETE FROM schema_migrations WHERE version = '086_cubeless_equities'`,
	} {
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	seq := func(scope string) (n int64) {
		asTenant(t, conn, scope, func() {
			if err := conn.QueryRow(ctx, `SELECT COALESCE(max(seq), 0) FROM change_log`).Scan(&n); err != nil {
				t.Fatal(err)
			}
		})
		return n
	}
	before := map[string]int64{"1": seq("1"), "2": seq("2")}
	if ended, err := pg.BackfillCubeless(ctx, s, 1); err != nil || ended {
		t.Fatalf("first page: ended %v, %v; want more to do", ended, err)
	}
	for range 2 {
		// The second run finds the cursor gone and writes nothing.
		if ended, err := pg.BackfillCubeless(ctx, s, 0); err != nil || !ended {
			t.Fatalf("rest of the pass: ended %v, %v", ended, err)
		}
	}
	assertForced(t, conn, "analysis")
	for scope, positions := range ids {
		asTenant(t, conn, scope, func() {
			for i, sd := range seeds {
				var blob []byte
				var best string
				if err := conn.QueryRow(ctx, `SELECT data, COALESCE(best_move, 'NULL') FROM analysis WHERE position_id = $1`, positions[i]).Scan(&blob, &best); err != nil {
					t.Fatal(err)
				}
				a, err := engine.DecodeAnalysisFromStorage(blob)
				if err != nil {
					t.Fatal(err)
				}
				got := a.DoublingCubeAnalysis
				if math.Abs(got.CubelessNoDoubleEquity-sd.nd) > 0.0011 || math.Abs(got.CubelessDoubleEquity-sd.double) > 0.0011 || best == "NULL" {
					t.Errorf("tenant %s, seed %d: %v %v, best move %q", scope, i, got.CubelessNoDoubleEquity, got.CubelessDoubleEquity, best)
				}
			}
		})
		if now := seq(scope); now != before[scope] {
			t.Errorf("tenant %s: journal %d -> %d", scope, before[scope], now)
		}
	}
	var floor string
	if err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = 'min_reader_version'`).Scan(&floor); err != nil || floor != domain.CubelessReaderVersion {
		t.Errorf("reader floor %q, %v; want %q", floor, err, domain.CubelessReaderVersion)
	}
}
