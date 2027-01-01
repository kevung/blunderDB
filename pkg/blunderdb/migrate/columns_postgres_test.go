//go:build postgres

package migrate_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/migrate"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// analysisColumnsSQL lists, per position hash, every scalar column of its
// analysis as one comparable string; label is the dialect's action-label
// reader, boolean the cast PostgreSQL's BOOLEAN flags need to read as 0/1.
func analysisColumnsSQL(label func(string) string, boolean string) string {
	return `SELECT p.zobrist_hash, ` + label("a.best_cube_action") + `, COALESCE(a.cube_error, -1),
		COALESCE(a.best_move_equity_error, -1), COALESCE(a.player1_win_rate, -1), COALESCE(a.player1_gammon_rate, -1),
		COALESCE(a.player1_backgammon_rate, -1), COALESCE(a.player2_win_rate, -1), COALESCE(a.player2_gammon_rate, -1),
		COALESCE(a.player2_backgammon_rate, -1), a.is_forced` + boolean + `, a.is_close_cube` + boolean + `,
		COALESCE(a.analysis_engine, ''), COALESCE(a.analysis_depth, -1), COALESCE(a.best_move, '')
		FROM analysis a JOIN position p ON p.id = a.position_id`
}

type rowScanner interface {
	Next() bool
	Scan(...any) error
	Err() error
}

// readAnalysisColumns returns the rows by position hash, and how many score a
// played move above zero.
func readAnalysisColumns(t *testing.T, rows rowScanner) (map[int64]string, int) {
	t.Helper()
	out, scored := map[int64]string{}, 0
	for rows.Next() {
		var hash, cubeErr, moveErr, w1, g1, b1, w2, g2, b2, forced, close, depth int64
		var cube, eng, best string
		if err := rows.Scan(&hash, &cube, &cubeErr, &moveErr, &w1, &g1, &b1, &w2, &g2, &b2, &forced, &close, &eng, &depth, &best); err != nil {
			t.Fatal(err)
		}
		if moveErr > 0 {
			scored++
		}
		out[hash] = fmt.Sprintf("cube=%q cube_error=%d best_move_equity_error=%d rates=%d/%d/%d/%d/%d/%d forced=%d close=%d engine=%q depth=%d best_move=%q",
			cube, cubeErr, moveErr, w1, g1, b1, w2, g2, b2, forced, close, eng, depth, best)
	}
	return out, scored
}

// TestMigrateKeepsAnalysisColumns_Postgres pins every scalar analysis column
// of a migrated tenant to the SQLite source's, on analyses that, as an
// internal engine's, do not name the move played: the error of the play is
// then read from the match, which the migration copies after the analyses.
func TestMigrateKeepsAnalysisColumns_Postgres(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "src.db")
	db := database.NewDatabase()
	if err := db.SetupDatabase(dbPath); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ImportXGMatch(filepath.Join("..", "..", "..", "testdata", "charlot1-charlot2_7p_2025-11-08-2305.xg")); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()

	src, err := sqlite.Open(ctx, dbPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { src.Close() })
	var recs []storage.AnalysisRecord
	for rec, err := range src.Analyses().WithEngine(ctx, "", "") {
		if err != nil {
			t.Fatal(err)
		}
		recs = append(recs, rec)
	}
	if len(recs) == 0 {
		t.Fatal("the seed holds no analysis")
	}
	for _, rec := range recs {
		a := rec.Analysis
		a.PlayedMove, a.PlayedCubeAction, a.PlayedMoves, a.PlayedCubeActions = "", "", nil, nil
		if err := src.Analyses().Save(ctx, "", rec.PositionID, a); err != nil {
			t.Fatal(err)
		}
	}

	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	srcRows, err := raw.QueryContext(ctx, analysisColumnsSQL(sqlshared.ActionLabelSQL, ""))
	if err != nil {
		t.Fatal(err)
	}
	defer srcRows.Close()
	want, scored := readAnalysisColumns(t, srcRows)
	if err := srcRows.Err(); err != nil {
		t.Fatal(err)
	}
	if scored == 0 {
		t.Fatal("no source analysis scores a played move: the test would not bite")
	}

	dsn := startPostgres(t)
	dst := openPG(t, dsn)
	if _, err := migrate.Run(ctx, src, dst, "1", migrate.Options{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	dstSQL := analysisColumnsSQL(sqlshared.TenantActionLabelSQL, "::int") + ` WHERE a.tenant_id = 1`
	sameColumns(t, "after migrate", want, conn, dstSQL)

	// A library migrated before the rescore is repaired at its next start:
	// the Go-side backfills run again over it.
	if _, err := conn.Exec(ctx, `UPDATE analysis SET best_move_equity_error = 0 WHERE tenant_id = 1 AND best_move_equity_error IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `UPDATE metadata SET value = '5' WHERE key = 'go_backfills'`); err != nil {
		t.Fatal(err)
	}
	if err := dst.Migrate(ctx); err != nil {
		t.Fatalf("restart: %v", err)
	}
	sameColumns(t, "after the restart of a library migrated unscored", want, conn, dstSQL)
}

func sameColumns(t *testing.T, when string, want map[int64]string, conn *pgx.Conn, query string) {
	t.Helper()
	rows, err := conn.Query(context.Background(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got, _ := readAnalysisColumns(t, rows)
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("%s: %d analyses, source holds %d", when, len(got), len(want))
	}
	diff := 0
	for hash, w := range want {
		if got[hash] != w {
			diff++
			if diff <= 5 {
				t.Errorf("%s, position %d:\n source   %s\n migrated %s", when, hash, w, got[hash])
			}
		}
	}
	if diff > 0 {
		t.Errorf("%s: %d of %d analyses differ from the source", when, diff, len(want))
	}
}
