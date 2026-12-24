//go:build postgres

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	pg "github.com/kevung/blunderdb/pkg/blunderdb/storage/postgres"
)

// TestMigrate_XGLevelsUnderRLS runs the deferred pass 085 leaves over a
// two-tenant library: each tenant's XG levels get the names XG gives them,
// but for a position the user pasted and an analysis imported while the pass
// was pending; nothing is journalled, and the .xg files journaled before are
// decoded again on import.
func TestMigrate_XGLevelsUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	type seed struct {
		label  string
		rank   int // as the former rule stored it
		pasted bool
		late   bool
		want   string
		wantAt int
	}
	seeds := []seed{
		{"100", 100, false, false, "Rollout", 200},
		{"XG Roller", 101, false, false, "XG Roller+", 101},
		{"XG Roller", 101, true, false, "XG Roller", 100},
		{"XG Roller", 100, false, true, "XG Roller", 100},
		{"Book", 100, false, false, "Book", 99},
		{"3-ply", 3, false, false, "3-ply", 3},
	}
	ids := map[string][]int64{}
	for _, scope := range []string{"1", "2"} {
		for i, sd := range seeds {
			p := domain.InitializePosition()
			p.Score = [2]int{5, 1 + i}
			p.IndividuallyImported = sd.pasted
			pid, err := s.Positions().Save(ctx, scope, &p)
			if err != nil {
				t.Fatal(err)
			}
			a := domain.PositionAnalysis{AnalysisType: "CheckerMove", AnalysisEngineVersion: "XG", LastModifiedDate: time.Now().Add(-time.Hour),
				CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{{Move: "8/5 6/5", AnalysisEngine: "XG", AnalysisDepth: sd.label, Equity: 0.2}}}}
			if sd.late {
				a.LastModifiedDate = time.Now().Add(time.Hour)
			}
			if err := s.Analyses().Save(ctx, scope, pid, &a); err != nil {
				t.Fatal(err)
			}
			ids[scope] = append(ids[scope], pid)
		}
	}
	batch, err := s.ImportBatches().Begin(ctx, "1", "a", "mixed")
	if err != nil {
		t.Fatal(err)
	}
	matchID, err := s.Matches().Save(ctx, "1", &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ImportBatches().RecordFiles(ctx, "1", batch, []domain.ImportFileEntry{
		{Path: "a.XG", SHA256: "aa", Outcome: domain.JournalNew, MatchID: matchID},
		{Path: "b.sgf", SHA256: "bb", Outcome: domain.JournalNew, MatchID: matchID},
	}); err != nil {
		t.Fatal(err)
	}
	// Asked before RLS confines this store, which binds no tenant.
	if _, err := conn.Exec(ctx, `INSERT INTO metadata (key, value) VALUES ('xg_levels_import_floor', '2') ON CONFLICT (key) DO UPDATE SET value = '2'`); err != nil {
		t.Fatal(err)
	}
	for sha, want := range map[string]bool{"aa": false, "bb": true} {
		if _, ok, err := s.ImportBatches().KnownFile(ctx, "1", sha); err != nil || ok != want {
			t.Errorf("file %s known = %v, %v; want %v", sha, ok, err, want)
		}
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	execUnforced(t, conn, []string{"analysis"}, []string{
		`UPDATE analysis SET analysis_depth = CASE analysis_depth WHEN 99 THEN 100 WHEN 100 THEN 101 ELSE analysis_depth END`,
		`DELETE FROM metadata WHERE key LIKE 'xg_levels%'`,
		`DELETE FROM schema_migrations WHERE version = '085_xg_levels'`})
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	var journalFloor string
	if err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = 'xg_levels_import_floor'`).Scan(&journalFloor); err != nil || journalFloor != "2" {
		t.Errorf("journal floor %q, %v; want 2, the last line written", journalFloor, err)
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
	if ended, err := pg.BackfillXGLevels(ctx, s, 1); err != nil || ended {
		t.Fatalf("first page: ended %v, %v; want more to do", ended, err)
	}
	for range 2 {
		// The second run finds the cursor gone and writes nothing.
		if ended, err := pg.BackfillXGLevels(ctx, s, 0); err != nil || !ended {
			t.Fatalf("rest of the pass: ended %v, %v", ended, err)
		}
	}
	assertForced(t, conn, "analysis")
	for scope, positions := range ids {
		asTenant(t, conn, scope, func() {
			for i, sd := range seeds {
				var blob []byte
				var depth int
				var best string
				if err := conn.QueryRow(ctx, `SELECT data, analysis_depth, COALESCE(best_move, 'NULL') FROM analysis WHERE position_id = $1`, positions[i]).Scan(&blob, &depth, &best); err != nil {
					t.Fatal(err)
				}
				a, err := engine.DecodeAnalysisFromStorage(blob)
				if err != nil {
					t.Fatal(err)
				}
				if got := a.CheckerAnalysis.Moves[0].AnalysisDepth; got != sd.want || depth != sd.wantAt || best != "8/5 6/5" {
					t.Errorf("tenant %s, %+v: label %q, rank %d, best move %q", scope, sd, got, depth, best)
				}
			}
		})
		if now := seq(scope); now != before[scope] {
			t.Errorf("tenant %s: journal %d -> %d", scope, before[scope], now)
		}
	}
	var floor string
	if err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = 'min_reader_version'`).Scan(&floor); err != nil || floor != domain.XGLevelsReaderVersion {
		t.Errorf("reader floor %q, %v; want %q", floor, err, domain.XGLevelsReaderVersion)
	}
}
