//go:build postgres

package postgres_test

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	pg "github.com/kevung/blunderdb/pkg/blunderdb/storage/postgres"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// openAsRLSOwner opens a fresh library whose tables belong to a role that is
// neither superuser nor BYPASSRLS — the only owner FORCEd row-level security
// binds, so the only one under which a migration that forgets to lift FORCE
// shows it. RLS is applied before it returns; conn is that owner's own raw
// connection, carrying no tenant, and ownerDSN reaches the same library.
func openAsRLSOwner(t *testing.T) (s *pg.Storage, conn *pgx.Conn, ownerDSN string) {
	t.Helper()
	ctx := context.Background()
	dsn := startPostgres(t)
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer admin.Close(ctx)
	for _, stmt := range []string{
		`CREATE ROLE rls_owner LOGIN PASSWORD 'owner' NOSUPERUSER NOBYPASSRLS`,
		`GRANT USAGE, CREATE ON SCHEMA public TO rls_owner`,
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			t.Fatalf("setup owner (%s): %v", stmt, err)
		}
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	u.User = url.UserPassword("rls_owner", "owner")
	ownerDSN = u.String()

	s, err = pg.Open(ctx, ownerDSN, nil)
	if err != nil {
		t.Fatalf("Open as rls_owner: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	conn, err = pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatalf("owner connect: %v", err)
	}
	t.Cleanup(func() { conn.Close(ctx) })
	return s, conn, ownerDSN
}

// asTenant runs fn on conn with app.tenant_id set to tenant, the GUC the
// tenant_isolation policy reads, and clears it afterwards.
func asTenant(t *testing.T, conn *pgx.Conn, tenant string, fn func()) {
	t.Helper()
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `SELECT set_config('app.tenant_id', $1, false)`, tenant); err != nil {
		t.Fatalf("set tenant %s: %v", tenant, err)
	}
	defer func() {
		if _, err := conn.Exec(ctx, `SELECT set_config('app.tenant_id', '', false)`); err != nil {
			t.Fatalf("clear tenant: %v", err)
		}
	}()
	fn()
}

// execUnforced runs stmts on conn with FORCE lifted from tables, as the
// library owner rewinding its schema.
func execUnforced(t *testing.T, conn *pgx.Conn, tables []string, stmts []string) {
	t.Helper()
	ctx := context.Background()
	var all []string
	// The journal triggers write change_log whatever table is rewound.
	if !slices.Contains(tables, "change_log") {
		tables = append(slices.Clone(tables), "change_log")
	}
	for _, tbl := range tables {
		all = append(all, `ALTER TABLE IF EXISTS `+tbl+` NO FORCE ROW LEVEL SECURITY`)
	}
	all = append(all, stmts...)
	for _, tbl := range tables {
		all = append(all, `ALTER TABLE IF EXISTS `+tbl+` FORCE ROW LEVEL SECURITY`)
	}
	for _, stmt := range all {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

// migrateWithJournalUnforced replays Migrate with change_log's FORCE lifted: an
// old migration replayed on a library that already has the journal triggers
// rewrites rows with no tenant, which the journal's policy refuses. (Real
// upgrades run those migrations before the journal exists; a migration written
// after 055 that rewrites uuid-bearing rows must lift change_log the way
// inUnforcedTx does.)
func migrateWithJournalUnforced(ctx context.Context, s *pg.Storage, conn *pgx.Conn) error {
	if _, err := conn.Exec(ctx, `ALTER TABLE change_log NO FORCE ROW LEVEL SECURITY`); err != nil {
		return err
	}
	err := s.Migrate(ctx)
	if _, ferr := conn.Exec(ctx, `ALTER TABLE change_log FORCE ROW LEVEL SECURITY`); err == nil {
		err = ferr
	}
	return err
}

func assertForced(t *testing.T, conn *pgx.Conn, tables ...string) {
	t.Helper()
	for _, tbl := range tables {
		var forced bool
		if err := conn.QueryRow(context.Background(),
			`SELECT relforcerowsecurity FROM pg_class WHERE oid = to_regclass($1)`, tbl).Scan(&forced); err != nil {
			t.Fatalf("inspect %s: %v", tbl, err)
		}
		if !forced {
			t.Errorf("%s: RLS no longer FORCEd after the migration", tbl)
		}
	}
}

// TestMigrate_034_UnderRLS replays 034 on a two-tenant library whose RLS is
// FORCEd on its owner: every board and every label of both tenants must come
// through, and FORCE must be back on afterwards.
func TestMigrate_034_UnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, ownerDSN := openAsRLSOwner(t)
	ms := s.Matches()

	type seeded struct {
		scope string
		pid   int64
		board domain.Board
		label string
	}
	var rows []seeded
	for i, scope := range []string{"1", "2"} {
		matchID, err := ms.Save(ctx, scope, &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
		if err != nil {
			t.Fatal(err)
		}
		gameID, err := ms.CreateGame(ctx, scope, &domain.Game{MatchID: matchID, GameNumber: 1})
		if err != nil {
			t.Fatal(err)
		}
		// A fixed label and one registered for this tenant alone.
		for j, label := range []string{"Double, Take", "Doppel " + scope} {
			p := domain.InitializePosition()
			p.Board.Points[3+i*5+j].Checkers = 2
			pid, err := s.Positions().Save(ctx, scope, &p)
			if err != nil {
				t.Fatal(err)
			}
			saved, err := s.Positions().Load(ctx, scope, pid)
			if err != nil {
				t.Fatal(err)
			}
			mv := domain.Move{GameID: gameID, MoveNumber: int32(j + 1), MoveType: "cube", PositionID: pid, Player: 1, CubeAction: label}
			if _, err := ms.CreateMove(ctx, scope, &mv); err != nil {
				t.Fatal(err)
			}
			a := domain.PositionAnalysis{AnalysisType: "DoublingCube",
				DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisDepth: "4-ply", BestCubeAction: label}}
			if err := s.Analyses().Save(ctx, scope, pid, &a); err != nil {
				t.Fatal(err)
			}
			rows = append(rows, seeded{scope, pid, saved.Board, label})
		}
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	// The rollback reads the registered labels before it drops action_label.
	execUnforced(t, conn, []string{"position", "move", "analysis"},
		append([]string{`ALTER TABLE action_label NO FORCE ROW LEVEL SECURITY`}, weightWaveRollback()...))

	if err := migrateWithJournalUnforced(ctx, s, conn); err != nil {
		t.Fatalf("Migrate under RLS: %v", err)
	}
	assertForced(t, conn, "position", "move", "analysis", "action_label")
	rls, err := pg.Open(ctx, ownerDSN, &storage.Options{EnableRLS: true})
	if err != nil {
		t.Fatalf("Open with RLS: %v", err)
	}
	defer rls.Close()

	for _, r := range rows {
		asTenant(t, conn, r.scope, func() {
			var cube, best string
			if err := conn.QueryRow(ctx, `SELECT `+sqlshared.TenantActionLabelOrEmptySQL("mv.cube_action")+`,
				        `+sqlshared.TenantActionLabelOrEmptySQL("a.best_cube_action")+`
				   FROM move mv JOIN analysis a ON a.position_id = mv.position_id AND a.tenant_id = mv.tenant_id
				  WHERE mv.position_id = $1`, r.pid).Scan(&cube, &best); err != nil {
				t.Fatalf("tenant %s, position %d: %v", r.scope, r.pid, err)
			}
			if cube != r.label || best != r.label {
				t.Errorf("tenant %s, position %d: labels %q/%q after 034, want %q", r.scope, r.pid, cube, best, r.label)
			}
		})
		n, err := storage.ParseTenant(r.scope)
		if err != nil {
			t.Fatal(err)
		}
		p, err := rls.Positions().Load(storage.WithTenant(ctx, n), r.scope, r.pid)
		if err != nil {
			t.Fatalf("Load %d: %v", r.pid, err)
		}
		if p.Board != r.board {
			t.Errorf("tenant %s, position %d: board after 034 differs from the board before", r.scope, r.pid)
		}
	}
}

// TestMigrate_032_MatchDateUnderRLS replays 032's match_date backfill on a
// library whose RLS is FORCEd on its owner: the position must be dated.
func TestMigrate_032_MatchDateUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	ms := s.Matches()
	date := time.Date(2024, 3, 9, 0, 0, 0, 0, time.UTC)
	matchID, err := ms.Save(ctx, "1", &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7, MatchDate: date})
	if err != nil {
		t.Fatal(err)
	}
	gameID, err := ms.CreateGame(ctx, "1", &domain.Game{MatchID: matchID, GameNumber: 1})
	if err != nil {
		t.Fatal(err)
	}
	p := domain.InitializePosition()
	pid, err := s.Positions().Save(ctx, "1", &p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ms.CreateMove(ctx, "1", &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "checker", PositionID: pid, Player: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	execUnforced(t, conn, []string{"position"}, []string{
		`UPDATE position SET match_date = NULL`,
		`DELETE FROM schema_migrations WHERE version = '032_large_library_wave'`,
	})

	if err := migrateWithJournalUnforced(ctx, s, conn); err != nil {
		t.Fatalf("Migrate under RLS: %v", err)
	}
	assertForced(t, conn, "position", "move", "game", "match")
	asTenant(t, conn, "1", func() {
		var got *time.Time
		if err := conn.QueryRow(ctx, `SELECT match_date FROM position WHERE id = $1`, pid).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got == nil || !got.Equal(date) {
			t.Errorf("position.match_date = %v after 032, want %v", got, date)
		}
	})
}

// TestMigrate_049_UndatedMatchUnderRLS replays 049 on a two-tenant library
// whose RLS is FORCEd on its owner: each tenant's year-1 match must come out
// NULL with its position undated, a dated match untouched, FORCE back on.
func TestMigrate_049_UndatedMatchUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	ms := s.Matches()
	date := time.Date(2024, 3, 9, 0, 0, 0, 0, time.UTC)
	type seeded struct {
		scope      string
		match, pid int64
		dated      bool
	}
	// dice keeps a tenant's two positions apart: one position reached by a
	// dated match would take that date.
	seed := func(scope, name string, d time.Time, die int) seeded {
		t.Helper()
		matchID, err := ms.Save(ctx, scope, &domain.Match{Player1Name: name, Player2Name: "Bob", MatchLength: 7, MatchDate: d})
		if err != nil {
			t.Fatal(err)
		}
		gameID, err := ms.CreateGame(ctx, scope, &domain.Game{MatchID: matchID, GameNumber: 1})
		if err != nil {
			t.Fatal(err)
		}
		p := domain.InitializePosition()
		p.Dice = [2]int{die, 1}
		pid, err := s.Positions().Save(ctx, scope, &p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ms.CreateMove(ctx, scope, &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "checker", PositionID: pid, Player: 1}); err != nil {
			t.Fatal(err)
		}
		return seeded{scope, matchID, pid, !d.IsZero()}
	}
	rows := []seeded{seed("1", "Undated1", time.Time{}, 3), seed("2", "Undated2", time.Time{}, 3), seed("2", "Dated", date, 5)}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	execUnforced(t, conn, []string{"match", "position"}, []string{
		`UPDATE match SET match_date = TIMESTAMPTZ '0001-01-01 00:00:00+00' WHERE match_date IS NULL`,
		`UPDATE position SET match_date = TIMESTAMPTZ '0001-01-01 00:00:00+00' WHERE match_date IS NULL`,
		`DELETE FROM schema_migrations WHERE version = '049_undated_match_null'`,
	})

	if err := migrateWithJournalUnforced(ctx, s, conn); err != nil {
		t.Fatalf("Migrate under RLS: %v", err)
	}
	assertForced(t, conn, "position", "move", "game", "match")
	for _, r := range rows {
		asTenant(t, conn, r.scope, func() {
			var md, pd *time.Time
			if err := conn.QueryRow(ctx, `SELECT match_date FROM match WHERE id = $1`, r.match).Scan(&md); err != nil {
				t.Fatal(err)
			}
			if err := conn.QueryRow(ctx, `SELECT match_date FROM position WHERE id = $1`, r.pid).Scan(&pd); err != nil {
				t.Fatal(err)
			}
			if r.dated {
				if md == nil || !md.Equal(date) || pd == nil || !pd.Equal(date) {
					t.Errorf("tenant %s: dated match %v / position %v after 049, want %v", r.scope, md, pd, date)
				}
			} else if md != nil || pd != nil {
				t.Errorf("tenant %s: undated match %v / position %v after 049, want NULL", r.scope, md, pd)
			}
		})
	}
}

// TestMigrate_052_MultiPlayedUnderRLS replays 052's fill on a two-tenant
// library whose RLS is FORCEd on its owner: the indicator is wiped, the
// migration rerun, and each tenant's position played two ways must come out
// set, the one played one way clear, FORCE back on.
func TestMigrate_052_MultiPlayedUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	ms := s.Matches()
	type seeded struct {
		scope   string
		pid     int64
		twoWays bool
	}
	seed := func(scope string, die int, plays ...string) seeded {
		t.Helper()
		p := domain.InitializePosition()
		p.Dice = [2]int{die, 1}
		pid, err := s.Positions().Save(ctx, scope, &p)
		if err != nil {
			t.Fatal(err)
		}
		for i, play := range plays {
			matchID, err := ms.Save(ctx, scope, &domain.Match{Player1Name: "Ann", Player2Name: "Bob", MatchLength: 7})
			if err != nil {
				t.Fatal(err)
			}
			gameID, err := ms.CreateGame(ctx, scope, &domain.Game{MatchID: matchID, GameNumber: 1})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ms.CreateMove(ctx, scope, &domain.Move{GameID: gameID, MoveNumber: int32(i + 1), MoveType: "checker",
				PositionID: pid, Player: 1, CheckerMove: play}); err != nil {
				t.Fatal(err)
			}
		}
		return seeded{scope, pid, len(plays) > 1 && plays[0] != plays[1]}
	}
	rows := []seeded{
		seed("1", 3, "13/11 24/23", "13/11 6/4"),
		seed("2", 3, "13/11 24/23", "13/11 6/4"),
		seed("2", 5, "8/5 6/5", "8/5 6/5"),
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	execUnforced(t, conn, []string{"position"}, []string{
		`UPDATE position SET multi_played = NOT multi_played`,
		`DELETE FROM schema_migrations WHERE version = '052_multi_played'`,
	})

	if err := migrateWithJournalUnforced(ctx, s, conn); err != nil {
		t.Fatalf("Migrate under RLS: %v", err)
	}
	assertForced(t, conn, "position", "move")
	for _, r := range rows {
		asTenant(t, conn, r.scope, func() {
			var got bool
			if err := conn.QueryRow(ctx, `SELECT multi_played FROM position WHERE id = $1`, r.pid).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != r.twoWays {
				t.Errorf("tenant %s position %d: multi_played = %v after 052, want %v", r.scope, r.pid, got, r.twoWays)
			}
		})
	}
}

// TestMETForeignKeyRejectsCrossTenant: analysis.met_id names a match equity
// table of the analysis's own tenant, and deleting that table clears met_id
// alone.
func TestMETForeignKeyRejectsCrossTenant(t *testing.T) {
	ctx := context.Background()
	dsn := migratedPostgres(t)
	s, err := pg.Open(ctx, dsn, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)

	var metID int64
	if err := conn.QueryRow(ctx, `INSERT INTO match_equity_table (tenant_id, name, digest, source)
		VALUES (1, 'Kazaross', 'd1', 'k.met') RETURNING id`).Scan(&metID); err != nil {
		t.Fatal(err)
	}
	analysed := map[string]int64{}
	for _, scope := range []string{"1", "2"} {
		p := domain.InitializePosition()
		pid, err := s.Positions().Save(ctx, scope, &p)
		if err != nil {
			t.Fatal(err)
		}
		a := domain.PositionAnalysis{AnalysisType: "DoublingCube",
			DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisDepth: "4-ply", BestCubeAction: "No Double"}}
		if err := s.Analyses().Save(ctx, scope, pid, &a); err != nil {
			t.Fatal(err)
		}
		analysed[scope] = pid
	}

	_, err = conn.Exec(ctx, `UPDATE analysis SET met_id = $1 WHERE tenant_id = 2 AND position_id = $2`, metID, analysed["2"])
	if err == nil || !strings.Contains(err.Error(), "foreign key") {
		t.Fatalf("tenant 2 analysis pointing at tenant 1's MET: err = %v, want a foreign key violation", err)
	}

	if _, err := conn.Exec(ctx, `UPDATE analysis SET met_id = $1 WHERE tenant_id = 1 AND position_id = $2`, metID, analysed["1"]); err != nil {
		t.Fatalf("same-tenant met_id: %v", err)
	}
	if _, err := conn.Exec(ctx, `DELETE FROM match_equity_table WHERE id = $1`, metID); err != nil {
		t.Fatalf("delete MET: %v", err)
	}
	var got *int64
	var tenant int64
	if err := conn.QueryRow(ctx, `SELECT met_id, tenant_id FROM analysis WHERE tenant_id = 1 AND position_id = $1`, analysed["1"]).Scan(&got, &tenant); err != nil {
		t.Fatalf("analysis after the MET's deletion: %v", err)
	}
	if got != nil || tenant != 1 {
		t.Errorf("after deleting the MET: met_id = %v, tenant_id = %d; want NULL, 1", got, tenant)
	}
}

// TestActionLabelReadStaysInTenant: a move whose code names a label another
// tenant registered reads as no label, never as that tenant's text.
func TestActionLabelReadStaysInTenant(t *testing.T) {
	ctx := context.Background()
	dsn := migratedPostgres(t)
	s, err := pg.Open(ctx, dsn, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)

	ms := s.Matches()
	pids := map[string]int64{}
	for _, scope := range []string{"1", "2"} {
		matchID, err := ms.Save(ctx, scope, &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
		if err != nil {
			t.Fatal(err)
		}
		gameID, err := ms.CreateGame(ctx, scope, &domain.Game{MatchID: matchID, GameNumber: 1})
		if err != nil {
			t.Fatal(err)
		}
		p := domain.InitializePosition()
		pid, err := s.Positions().Save(ctx, scope, &p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ms.CreateMove(ctx, scope, &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "cube",
			PositionID: pid, Player: 1, CubeAction: "Secret of " + scope}); err != nil {
			t.Fatal(err)
		}
		pids[scope] = pid
	}
	var code int64
	if err := conn.QueryRow(ctx, `SELECT code FROM action_label WHERE tenant_id = 1 AND label = 'Secret of 1'`).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `UPDATE move SET cube_action = $1 WHERE tenant_id = 2`, code); err != nil {
		t.Fatal(err)
	}

	got, err := ms.MovesByPositions(ctx, "2", []int64{pids["2"]})
	if err != nil {
		t.Fatal(err)
	}
	for _, mvs := range got {
		for _, mv := range mvs {
			if mv.CubeAction != "" {
				t.Errorf("tenant 2 reads cube action %q through tenant 1's code, want none", mv.CubeAction)
			}
		}
	}
	if len(got) != 1 {
		t.Fatalf("read moves for %d positions, want 1", len(got))
	}
}

// TestMigrate_GoBackfillsUnderRLS runs the Go-side passes of Migrate on a
// two-tenant library whose RLS is FORCEd on an owner without BYPASSRLS: the
// provenance backfill must reach every analysis of both tenants and drop the
// match stats it invalidates, the match_stats repair must drop the rows of
// an older shape, and FORCE must be back on afterwards.
func TestMigrate_GoBackfillsUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, ownerDSN := openAsRLSOwner(t)
	ms := s.Matches()
	var seed []string
	for i, scope := range []string{"1", "2"} {
		matchID, err := ms.Save(ctx, scope, &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
		if err != nil {
			t.Fatal(err)
		}
		gameID, err := ms.CreateGame(ctx, scope, &domain.Game{MatchID: matchID, GameNumber: 1})
		if err != nil {
			t.Fatal(err)
		}
		idle, err := ms.Save(ctx, scope, &domain.Match{Player1Name: "Carol", Player2Name: "Dan", MatchLength: 5})
		if err != nil {
			t.Fatal(err)
		}
		p := domain.InitializePosition()
		p.Board.Points[4+i].Checkers = 2
		pid, err := s.Positions().Save(ctx, scope, &p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ms.CreateMove(ctx, scope, &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "cube", PositionID: pid, Player: 1}); err != nil {
			t.Fatal(err)
		}
		a := domain.PositionAnalysis{AnalysisType: "DoublingCube",
			DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisDepth: "4-ply", BestCubeAction: "No Double, Take"}}
		if err := s.Analyses().Save(ctx, scope, pid, &a); err != nil {
			t.Fatal(err)
		}
		// A current-shape row on the analysed match, an older-shape row
		// (checker_moves NULL) on the match without analysis.
		seed = append(seed,
			`INSERT INTO match_stats (tenant_id, match_id, seat, checker_moves) VALUES (`+scope+`, `+strconv.FormatInt(matchID, 10)+`, 1, 0)`,
			`INSERT INTO match_stats (tenant_id, match_id, seat) VALUES (`+scope+`, `+strconv.FormatInt(idle, 10)+`, 1)`)
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	tables := []string{"analysis", "move", "game", "match_stats", "match_stats_cell"}
	execUnforced(t, conn, tables, append(seed,
		`UPDATE analysis SET analysis_engine = NULL, analysis_depth = NULL, creation_date = NULL`,
		`DELETE FROM metadata WHERE key = 'go_backfills'`))

	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate under RLS: %v", err)
	}
	assertForced(t, conn, tables...)
	for _, scope := range []string{"1", "2"} {
		asTenant(t, conn, scope, func() {
			var analyses, unset, stats int
			if err := conn.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE analysis_engine IS NULL),
				        (SELECT count(*) FROM match_stats) FROM analysis`).Scan(&analyses, &unset, &stats); err != nil {
				t.Fatal(err)
			}
			if analyses == 0 || unset != 0 {
				t.Errorf("tenant %s: %d of %d analyses without provenance after Migrate", scope, unset, analyses)
			}
			if stats != 0 {
				t.Errorf("tenant %s: %d match_stats rows survive Migrate, want the invalidated and the older-shape rows dropped", scope, stats)
			}
		})
	}
	var marker string
	if err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = 'go_backfills'`).Scan(&marker); err != nil {
		t.Fatalf("go_backfills not recorded after a complete pass: %v", err)
	}

	// Once recorded, Migrate lifts FORCE on nothing: behind a transaction
	// holding analysis, it returns well before the lock timeout.
	holder, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close(ctx)
	hold := func() pgx.Tx {
		tx, err := holder.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `LOCK TABLE analysis IN ACCESS SHARE MODE`); err != nil {
			t.Fatal(err)
		}
		return tx
	}
	tx := hold()
	start := time.Now()
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("second Migrate took %v behind a reader of analysis: it waited for a lock", d)
	}
	_ = tx.Rollback(ctx)

	// Without the record, a busy table defers the pass instead of failing
	// Migrate, and the record stays unwritten.
	if _, err := conn.Exec(ctx, `DELETE FROM metadata WHERE key = 'go_backfills'`); err != nil {
		t.Fatal(err)
	}
	tx = hold()
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate behind a busy table: %v", err)
	}
	_ = tx.Rollback(ctx)
	var n int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM metadata WHERE key = 'go_backfills'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Error("go_backfills recorded although the pass gave way to a busy table")
	}
	assertForced(t, conn, tables...)
}

// TestMigrate_DecisionRecountUnderRLS runs the decision recount of Migrate on
// a two-tenant library whose RLS is FORCEd on an owner without BYPASSRLS, as
// an upgrade from generation 1 meets it: the moves of both tenants lost their
// own error, an analysis column holds a value of the old rules, and a
// match_stats row survived the tenant-less DELETE of 042 and 043. Every
// tenant must come out scored, its stale row dropped, FORCE back on.
func TestMigrate_DecisionRecountUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	ms := s.Matches()
	var seed []string
	for i, scope := range []string{"1", "2"} {
		matchID, err := ms.Save(ctx, scope, &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
		if err != nil {
			t.Fatal(err)
		}
		gameID, err := ms.CreateGame(ctx, scope, &domain.Game{MatchID: matchID, GameNumber: 1})
		if err != nil {
			t.Fatal(err)
		}
		p := domain.InitializePosition()
		p.DecisionType = domain.CubeAction
		p.Board.Points[4+i].Checkers = 2
		pid, err := s.Positions().Save(ctx, scope, &p)
		if err != nil {
			t.Fatal(err)
		}
		a := domain.PositionAnalysis{AnalysisType: "DoublingCube", DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{
			CubefulNoDoubleEquity: 0.500, CubefulNoDoubleError: 0.300,
			CubefulDoubleTakeEquity: 0.800, CubefulDoublePassEquity: 1.000, CubefulDoublePassError: 0.200}}
		if err := s.Analyses().Save(ctx, scope, pid, &a); err != nil {
			t.Fatal(err)
		}
		if _, err := ms.CreateMove(ctx, scope, &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "cube",
			PositionID: pid, Player: 1, CubeAction: "No Double"}); err != nil {
			t.Fatal(err)
		}
		seed = append(seed,
			`INSERT INTO match_stats (tenant_id, match_id, seat, checker_moves) VALUES (`+scope+`, `+strconv.FormatInt(matchID, 10)+`, 1, 0)`)
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	tables := []string{"analysis", "move", "match_stats"}
	execUnforced(t, conn, tables, append(seed,
		`UPDATE move SET decision_error_mp = NULL, is_close_cube = 0`,
		`UPDATE analysis SET is_close_cube = FALSE`,
		`UPDATE metadata SET value = '1' WHERE key = 'go_backfills'`))

	if err := migrateWithJournalUnforced(ctx, s, conn); err != nil {
		t.Fatalf("Migrate under RLS: %v", err)
	}
	assertForced(t, conn, tables...)
	for _, scope := range []string{"1", "2"} {
		asTenant(t, conn, scope, func() {
			var errMP *int64
			var moveClose int
			var analysisClose bool
			var stats int
			if err := conn.QueryRow(ctx, `SELECT mv.decision_error_mp, mv.is_close_cube, a.is_close_cube,
				        (SELECT count(*) FROM match_stats)
				   FROM move mv JOIN analysis a ON a.position_id = mv.position_id`).Scan(&errMP, &moveClose, &analysisClose, &stats); err != nil {
				t.Fatal(err)
			}
			if errMP == nil || *errMP != 300 || moveClose != 1 {
				t.Errorf("tenant %s: move scored %v, close %d after Migrate; want 300, 1", scope, errMP, moveClose)
			}
			if !analysisClose {
				t.Errorf("tenant %s: analysis.is_close_cube not recomputed", scope)
			}
			if stats != 0 {
				t.Errorf("tenant %s: %d match_stats rows survive Migrate, want them dropped", scope, stats)
			}
		})
	}
}

// TestMigrate_AnsweredDoublesUnderRLS upgrades a two-tenant library of
// generation 2 whose transcribed takes stand on the answerer's own redouble
// row: each tenant's take must land on the ownerless cube, and a row that
// tenant still holds by a comment must survive the purge — a retention
// check that cannot see the tenant's rows would drop it.
func TestMigrate_AnsweredDoublesUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	ms := s.Matches()
	takes := map[string]int64{}
	owned := map[string]int64{}
	for i, scope := range []string{"1", "2"} {
		matchID, err := ms.Save(ctx, scope, &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
		if err != nil {
			t.Fatal(err)
		}
		gameID, err := ms.CreateGame(ctx, scope, &domain.Game{MatchID: matchID, GameNumber: 1})
		if err != nil {
			t.Fatal(err)
		}
		p := domain.InitializePosition()
		p.DecisionType = domain.CubeAction
		p.Board.Points[4+i].Checkers = 2
		p.PlayerOnRoll = domain.Black
		p.Cube = domain.Cube{Owner: domain.Black, Value: 1}
		pid, err := s.Positions().Save(ctx, scope, &p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Comments().Add(ctx, scope, pid, "redouble"); err != nil {
			t.Fatal(err)
		}
		// The opponent's Double precedes the answer, as a transcription
		// records it.
		d := p
		d.Board.Points[14].Checkers = 1
		d.PlayerOnRoll, d.Cube = domain.White, domain.Cube{Owner: domain.None}
		did, err := s.Positions().Save(ctx, scope, &d)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ms.CreateMove(ctx, scope, &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "cube",
			PositionID: did, Player: 1, CubeAction: "Double"}); err != nil {
			t.Fatal(err)
		}
		mv, err := ms.CreateMove(ctx, scope, &domain.Move{GameID: gameID, MoveNumber: 2, MoveType: "cube",
			PositionID: pid, Player: -1, CubeAction: "Take"})
		if err != nil {
			t.Fatal(err)
		}
		takes[scope], owned[scope] = mv, pid
		// Response rows: gammonNet's verdict goes, XG's stays.
		for j, label := range []string{"gammonNet v1.6.0", "XG"} {
			r := p
			r.Board.Points[10+j].Checkers = 1
			r.Cube.Owner = domain.None
			rid, err := s.Positions().Save(ctx, scope, &r)
			if err != nil {
				t.Fatal(err)
			}
			a := domain.PositionAnalysis{AnalysisType: "DoublingCube", AnalysisEngineVersion: label,
				DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisDepth: "0-ply", AnalysisEngine: label}}
			if err := s.Analyses().Save(ctx, scope, rid, &a); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	// Back to a library from before the drop.
	execUnforced(t, conn, nil, []string{`UPDATE metadata SET value = '2' WHERE key = 'go_backfills'`,
		`DELETE FROM metadata WHERE key = 'gammonnet_response_analyses_dropped'`})

	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate under RLS: %v", err)
	}
	assertForced(t, conn, "position", "move", "comment")
	for _, scope := range []string{"1", "2"} {
		asTenant(t, conn, scope, func() {
			var owner int
			var held int
			if err := conn.QueryRow(ctx, `SELECT p.cube_owner, (SELECT count(*) FROM position WHERE id = $2)
				   FROM move mv JOIN position p ON p.id = mv.position_id WHERE mv.id = $1`,
				takes[scope], owned[scope]).Scan(&owner, &held); err != nil {
				t.Fatal(err)
			}
			if owner != int(domain.None) {
				t.Errorf("tenant %s: take stands on cube owner %d, want none", scope, owner)
			}
			if held != 1 {
				t.Errorf("tenant %s: the commented redouble row was purged", scope)
			}
			var engines string
			if err := conn.QueryRow(ctx, `SELECT string_agg(a.analysis_engine, ',') FROM analysis a
				JOIN position p ON p.id = a.position_id WHERE p.cube_owner = -1`).Scan(&engines); err != nil {
				t.Fatal(err)
			}
			if engines != "XG" {
				t.Errorf("tenant %s: analyses left on response rows %q, want XG's alone", scope, engines)
			}
		})
	}
}

// TestMigrate_ResponseAnalysesDroppedOnce: gammonNet's verdicts on take/pass
// rows are dropped once per library. One given after the drop is the
// doubler's, so a later generation of the Go-side passes leaves it.
func TestMigrate_ResponseAnalysesDroppedOnce(t *testing.T) {
	ctx := context.Background()
	s, dsn := openMatchStore(t)
	r := domain.InitializePosition()
	r.DecisionType = domain.CubeAction
	r.PlayerOnRoll, r.Cube = domain.White, domain.Cube{Owner: domain.None, Value: 1}
	rid, err := s.Positions().Save(ctx, "", &r)
	if err != nil {
		t.Fatal(err)
	}
	a := domain.PositionAnalysis{AnalysisType: "DoublingCube", AnalysisEngineVersion: "gammonNet v1.7.0",
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisDepth: "0-ply", AnalysisEngine: "gammonNet v1.7.0"}}
	if err := s.Analyses().Save(ctx, "", rid, &a); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `UPDATE metadata SET value = '2' WHERE key = 'go_backfills'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if _, err := s.Analyses().Load(ctx, "", rid); err != nil {
		t.Errorf("gammonNet's verdict given after the drop was dropped again: %v", err)
	}
}

// TestMigrate_ResponseAnalysesDropWaitsForAFullView: a role that neither
// owns the tables nor bypasses RLS sees one tenant at most. Its Migrate drops
// none of gammonNet's verdicts on take/pass rows and leaves the drop's key
// unwritten, so a start that sees every tenant drops them all at once.
func TestMigrate_ResponseAnalysesDropWaitsForAFullView(t *testing.T) {
	ctx := context.Background()
	s, conn, ownerDSN := openAsRLSOwner(t)
	for i, scope := range []string{"1", "2"} {
		r := domain.InitializePosition()
		r.DecisionType = domain.CubeAction
		r.Board.Points[10+i].Checkers = 1
		r.Cube = domain.Cube{Owner: domain.None, Value: 1}
		rid, err := s.Positions().Save(ctx, scope, &r)
		if err != nil {
			t.Fatal(err)
		}
		a := domain.PositionAnalysis{AnalysisType: "DoublingCube", AnalysisEngineVersion: "gammonNet v1.6.0",
			DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisDepth: "0-ply", AnalysisEngine: "gammonNet v1.6.0"}}
		if err := s.Analyses().Save(ctx, scope, rid, &a); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	u, err := url.Parse(ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("test", "test")
	admin, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE ROLE rls_app LOGIN PASSWORD 'app' NOSUPERUSER NOBYPASSRLS`,
		`GRANT USAGE, CREATE ON SCHEMA public TO rls_app`,
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	admin.Close(ctx)
	execUnforced(t, conn, nil, []string{
		`UPDATE metadata SET value = '2' WHERE key = 'go_backfills'`,
		`DELETE FROM metadata WHERE key = 'gammonnet_response_analyses_dropped'`,
		`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO rls_app`,
		`GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO rls_app`,
	})
	u.User = url.UserPassword("rls_app", "app")
	app, err := pg.Open(ctx, u.String(), nil)
	if err != nil {
		t.Fatalf("Open as rls_app: %v", err)
	}
	defer func() { _ = app.Close() }()
	if err := app.Migrate(ctx); err != nil {
		t.Fatalf("Migrate as rls_app: %v", err)
	}
	var keys, verdicts int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM metadata WHERE key = 'gammonnet_response_analyses_dropped'`).Scan(&keys); err != nil {
		t.Fatal(err)
	}
	if keys != 0 {
		t.Error("the drop's key was written by a role that sees part of the rows")
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE analysis NO FORCE ROW LEVEL SECURITY`); err != nil {
		t.Fatal(err)
	}
	err = conn.QueryRow(ctx, `SELECT count(*) FROM analysis WHERE analysis_engine LIKE 'gammonNet%'`).Scan(&verdicts)
	if _, rerr := conn.Exec(ctx, `ALTER TABLE analysis FORCE ROW LEVEL SECURITY`); rerr != nil {
		t.Fatal(rerr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if verdicts != 2 {
		t.Errorf("%d of gammonNet's two verdicts on take/pass rows left, want both", verdicts)
	}
}

// TestMigrate_CheckerSourcesRescoreUnderRLS runs the deferred rescore over a
// two-tenant library whose plays at a position with two sources were scored
// across engines: each tenant's play is scored again within XG, its
// match_stats dropped, the floor raised, nothing journalled, and the
// completion key written only once every tenant was reached.
func TestMigrate_CheckerSourcesRescoreUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	ms := s.Matches()
	var seed []string
	for i, scope := range []string{"1", "2"} {
		matchID, err := ms.Save(ctx, scope, &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
		if err != nil {
			t.Fatal(err)
		}
		gameID, err := ms.CreateGame(ctx, scope, &domain.Game{MatchID: matchID, GameNumber: 1})
		if err != nil {
			t.Fatal(err)
		}
		p := domain.InitializePosition()
		p.DecisionType = domain.CheckerAction
		p.Board.Points[4+i].Checkers = 2
		pid, err := s.Positions().Save(ctx, scope, &p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ms.CreateMove(ctx, scope, &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "checker",
			PositionID: pid, Player: 1, CheckerMove: "24/21"}); err != nil {
			t.Fatal(err)
		}
		// XG leaves 24/21 at 1-ply; gammonNet's 2-ply outranks that label:
		// across engines 500 mp, within XG 200.
		for _, moves := range [][]domain.CheckerMove{{
			{Move: "13/11 24/23", AnalysisEngine: "XG", AnalysisDepth: "4-ply", Equity: 0.30},
			{Move: "24/21", AnalysisEngine: "XG", AnalysisDepth: "1-ply", Equity: 0.10},
		}, {
			{Move: "13/11 24/23", AnalysisEngine: "gammonNet", AnalysisDepth: "2-ply", Equity: 0.40},
			{Move: "24/21", AnalysisEngine: "gammonNet", AnalysisDepth: "2-ply", Equity: -0.20},
		}} {
			incoming := domain.PositionAnalysis{AnalysisType: "CheckerMove", CheckerAnalysis: &domain.CheckerAnalysis{Moves: moves}}
			if _, err := s.Analyses().Merge(ctx, scope, pid, nil, func(existing *domain.PositionAnalysis) *domain.PositionAnalysis {
				m := storage.MergeSavedAnalysis(existing, incoming)
				return &m
			}); err != nil {
				t.Fatal(err)
			}
		}
		seed = append(seed,
			`INSERT INTO match_stats (tenant_id, match_id, seat, checker_moves) VALUES (`+scope+`, `+strconv.FormatInt(matchID, 10)+`, 1, 0)`)
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	tables := []string{"analysis", "move", "match_stats"}
	execUnforced(t, conn, tables, append(seed,
		`UPDATE move SET decision_error_mp = 500`,
		`UPDATE analysis SET best_move_equity_error = 500`,
		`DELETE FROM metadata WHERE key IN ('checker_sources_rescored', 'checker_sources_rescore_pending')`,
		`INSERT INTO metadata (key, value) VALUES ('min_reader_version', '2.58.0') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`,
		`DELETE FROM schema_migrations WHERE version = '081_checker_sources_rescore'`))
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	floorIs := func(want string) {
		t.Helper()
		var floor string
		if err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = 'min_reader_version'`).Scan(&floor); err != nil || floor != want {
			t.Errorf("reader floor = %q, %v; want %q", floor, err, want)
		}
	}
	// Raised by the step alone, before any page: a 2.58-2.63 daemon still
	// running would score these plays across engines again.
	floorIs(domain.CheckerScoringReaderVersion)
	journal := func() int {
		total := 0
		for _, scope := range []string{"1", "2"} {
			asTenant(t, conn, scope, func() {
				var n int
				if err := conn.QueryRow(ctx, `SELECT COALESCE(max(seq), 0) FROM change_log`).Scan(&n); err != nil {
					t.Fatal(err)
				}
				total += n
			})
		}
		return total
	}
	before := journal()
	scored := func(scope string) (moveErr, colErr *int64, stats int) {
		asTenant(t, conn, scope, func() {
			if err := conn.QueryRow(ctx, `SELECT mv.decision_error_mp, a.best_move_equity_error, (SELECT count(*) FROM match_stats)
				   FROM move mv JOIN analysis a ON a.position_id = mv.position_id`).Scan(&moveErr, &colErr, &stats); err != nil {
				t.Fatal(err)
			}
		})
		return
	}
	done := func() bool {
		var n int
		if err := conn.QueryRow(ctx, `SELECT count(*) FROM metadata WHERE key = 'checker_sources_rescored'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}

	// One page: tenant 1 only. The pass is not over, and must not say it is.
	if ended, err := pg.BackfillCheckerSources(ctx, s, 1); err != nil || ended {
		t.Fatalf("first page: ended %v, %v; want more to do", ended, err)
	}
	if done() {
		t.Error("the completion key is written before every tenant was reached")
	}
	if mv, _, _ := scored("2"); mv == nil || *mv != 500 {
		t.Errorf("tenant 2 scored %v after one page of tenant 1", mv)
	}
	if ended, err := pg.BackfillCheckerSources(ctx, s, 0); err != nil || !ended {
		t.Fatalf("rest of the pass: ended %v, %v", ended, err)
	}
	assertForced(t, conn, tables...)
	for _, scope := range []string{"1", "2"} {
		moveErr, colErr, stats := scored(scope)
		if moveErr == nil || *moveErr != 200 || colErr == nil || *colErr != 200 {
			t.Errorf("tenant %s: move %v, analysis column %v; want 200 within XG", scope, moveErr, colErr)
		}
		if stats != 0 {
			t.Errorf("tenant %s: %d match_stats rows survive, want them dropped", scope, stats)
		}
	}
	if !done() {
		t.Error("the pass ended without recording it")
	}
	if after := journal(); after != before {
		t.Errorf("the rescore journalled %d changes; a derived column dates nothing", after-before)
	}
	floorIs(domain.CheckerScoringReaderVersion)
}

// A library that never stored per-source evaluations (its floor under
// 2.58.0) keeps its floor through 081 and the pass.
func TestMigrate_CheckerSourcesRescoreKeepsTheFloorWithoutSources(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	p := domain.InitializePosition()
	p.DecisionType = domain.CheckerAction
	pid, err := s.Positions().Save(ctx, "1", &p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Analyses().Save(ctx, "1", pid, &domain.PositionAnalysis{AnalysisType: "CheckerMove", CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
		{Move: "13/11 24/23", AnalysisEngine: "XG", AnalysisDepth: "3-ply", Equity: 0.30},
	}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	execUnforced(t, conn, []string{"analysis"}, []string{
		`DELETE FROM metadata WHERE key IN ('checker_sources_rescored', 'checker_sources_rescore_pending')`,
		`INSERT INTO metadata (key, value) VALUES ('min_reader_version', '2.50.0') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`,
		`DELETE FROM schema_migrations WHERE version = '081_checker_sources_rescore'`})
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if ended, err := pg.BackfillCheckerSources(ctx, s, 0); err != nil || !ended {
		t.Fatalf("pass: ended %v, %v", ended, err)
	}
	var floor string
	if err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = 'min_reader_version'`).Scan(&floor); err != nil || floor != "2.50.0" {
		t.Errorf("reader floor = %q, %v; want 2.50.0 kept", floor, err)
	}

	// An unreadable cursor is not an empty one: the pass must not record
	// itself done with nothing rescored.
	if _, err := conn.Exec(ctx, `DELETE FROM metadata WHERE key = 'checker_sources_rescored'`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO metadata (key, value) VALUES ('checker_sources_rescore_pending', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.BackfillCheckerSources(ctx, s, 0); err != nil {
		t.Fatalf("pass over an unreadable cursor: %v", err)
	}
	var keys []string
	rows, err := conn.Query(ctx, `SELECT key FROM metadata WHERE key LIKE 'checker_sources_%' ORDER BY key`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0] != "checker_sources_rescore_pending" {
		t.Errorf("metadata after an unreadable cursor: %v; want the pending key alone", keys)
	}
}

// TestMigrate_UnscoredPlaysRescoreUnderRLS runs the deferred pass 084 leaves
// over a two-tenant library whose .mat bear-offs ("6/2 2/0") have no error:
// each tenant's is scored from its stored analysis and its match_stats
// dropped, while an error already stored stays, and nothing is journalled.
func TestMigrate_UnscoredPlaysRescoreUnderRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	ms := s.Matches()
	var seed []string
	for i, scope := range []string{"1", "2"} {
		for j, played := range []string{"6/2 2/0", "6/4 6/2"} {
			matchID, err := ms.Save(ctx, scope, &domain.Match{Player1Name: "Alice", Player2Name: "Bob" + strconv.Itoa(j), MatchLength: 7})
			if err != nil {
				t.Fatal(err)
			}
			gameID, err := ms.CreateGame(ctx, scope, &domain.Game{MatchID: matchID, GameNumber: 1})
			if err != nil {
				t.Fatal(err)
			}
			p := domain.InitializePosition()
			p.Board = domain.Board{}
			p.Board.Points[6] = domain.Point{Checkers: 2, Color: domain.Black}
			p.Board.Points[2] = domain.Point{Checkers: 2 + i + 2*j, Color: domain.Black}
			p.Board.Points[24] = domain.Point{Checkers: 2, Color: domain.White}
			p.Board.Bearoff = [2]int{11 - i - 2*j, 13}
			p.Dice = [2]int{4, 2}
			pid, err := s.Positions().Save(ctx, scope, &p)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ms.CreateMove(ctx, scope, &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "checker",
				PositionID: pid, Player: 1, CheckerMove: played}); err != nil {
				t.Fatal(err)
			}
			e := 0.123
			if err := s.Analyses().Save(ctx, scope, pid, &domain.PositionAnalysis{AnalysisType: "CheckerMove", CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
				{Move: "6/4 6/2", AnalysisEngine: "XG", AnalysisDepth: "3-ply", Equity: 0.2},
				{Move: "6/off", AnalysisEngine: "XG", AnalysisDepth: "3-ply", Equity: 0.077, EquityError: &e, Index: 1},
			}}}); err != nil {
				t.Fatal(err)
			}
			seed = append(seed,
				`INSERT INTO match_stats (tenant_id, match_id, seat, checker_moves, mwc_games) VALUES (`+scope+`, `+strconv.FormatInt(matchID, 10)+`, 1, 0, 0)`)
		}
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	tables := []string{"analysis", "move", "match_stats"}
	execUnforced(t, conn, tables, append(seed,
		`UPDATE analysis a SET best_move_equity_error = CASE WHEN m.checker_move LIKE '%/0' THEN NULL ELSE 777 END FROM move m WHERE m.position_id = a.position_id AND m.tenant_id = a.tenant_id`,
		`UPDATE move SET decision_error_mp = CASE WHEN checker_move LIKE '%/0' THEN NULL ELSE 777 END`,
		`DELETE FROM metadata WHERE key IN ('unscored_plays_rescored', 'unscored_plays_rescore_pending')`,
		`DELETE FROM schema_migrations WHERE version = '084_unscored_plays_rescore'`))
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// state is what one tenant sees: each play's error, its position's column,
	// the statistics left, and the journal's last entry.
	state := func(scope string) (plays string, stats, seq int) {
		asTenant(t, conn, scope, func() {
			if err := conn.QueryRow(ctx, `SELECT string_agg(mv.checker_move || ' ' || COALESCE(mv.decision_error_mp::text, 'NULL') || ' ' || COALESCE(a.best_move_equity_error::text, 'NULL'), ', ' ORDER BY mv.id),
				(SELECT count(*) FROM match_stats), (SELECT COALESCE(max(seq), 0) FROM change_log)
				FROM move mv JOIN analysis a ON a.position_id = mv.position_id`).Scan(&plays, &stats, &seq); err != nil {
				t.Fatal(err)
			}
		})
		return
	}
	_, _, seq1 := state("1")
	_, _, seq2 := state("2")
	const before, after = "6/2 2/0 NULL NULL, 6/4 6/2 777 777", "6/2 2/0 123 123, 6/4 6/2 777 777"
	if ended, err := pg.BackfillUnscoredPlays(ctx, s, 1); err != nil || ended {
		t.Fatalf("first page: ended %v, %v; want more to do", ended, err)
	}
	if got, _, _ := state("2"); got != before {
		t.Errorf("tenant 2 after one page of tenant 1: %s", got)
	}
	for range 2 {
		// The second run finds the cursor gone and writes nothing.
		if ended, err := pg.BackfillUnscoredPlays(ctx, s, 0); err != nil || !ended {
			t.Fatalf("rest of the pass: ended %v, %v", ended, err)
		}
	}
	assertForced(t, conn, tables...)
	for scope, seq := range map[string]int{"1": seq1, "2": seq2} {
		if got, stats, now := state(scope); got != after || stats != 1 || now != seq {
			t.Errorf("tenant %s: %s, %d match_stats, journal %d -> %d; want %s, 1, unchanged", scope, got, stats, seq, now, after)
		}
	}
}
