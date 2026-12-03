//go:build postgres

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	pg "github.com/kevung/blunderdb/pkg/blunderdb/storage/postgres"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

const gameTypePendingKey = "game_type_relabel_pending"

// seedStaleGameTypes gives each tenant varied positions, copied perTenant
// times over, every label scrambled and the rules marked older, the way a
// library looks when a binary with new rules first opens it.
func seedStaleGameTypes(t *testing.T, s *pg.Storage, conn *pgx.Conn, tenants []string, perTenant int) {
	t.Helper()
	ctx := context.Background()
	for i, scope := range tenants {
		for j := range 12 {
			p := domain.InitializePosition()
			p.Board.Points[1+(i+j)%20].Checkers = 1 + j%4
			p.Board.Points[24-j].Checkers = 2
			p.PlayerOnRoll = j % 2
			if _, err := s.Positions().Save(ctx, scope, &p); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	for _, scope := range tenants {
		asTenant(t, conn, scope, func() {
			for _, stmt := range []string{
				`INSERT INTO position (tenant_id, state, player_on_roll, decision_type, dice_1, dice_2, cube_value)
				 SELECT p.tenant_id, p.state, p.player_on_roll, p.decision_type, p.dice_1, p.dice_2, p.cube_value
				   FROM position p CROSS JOIN generate_series(1, ` + strconv.Itoa(perTenant/12) + `) g
				  WHERE p.tenant_id = ` + scope,
				// Scrambled: some rows keep a label the rules give, most do not.
				fmt.Sprintf(`UPDATE position SET game_type = CASE WHEN id %% 3 = 0 THEN game_type ELSE %d END,
				                                 game_phase = CASE WHEN id %% 5 = 0 THEN game_phase ELSE 0 END
				              WHERE tenant_id = %s`, domain.TypeBlitz, scope),
			} {
				if _, err := conn.Exec(ctx, stmt); err != nil {
					t.Fatalf("seed tenant %s: %v", scope, err)
				}
			}
		})
	}
	if _, err := conn.Exec(ctx, `INSERT INTO metadata (key, value) VALUES ($1, 'heuristique_v1')
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, sqlshared.GameTypeRulesKey); err != nil {
		t.Fatal(err)
	}
}

// wrongLabels counts the tenant's rows whose labels differ from the ones the
// rules give their state: what the former pass, a row at a time, would have
// left once done.
func wrongLabels(t *testing.T, conn *pgx.Conn, scope string, below int64) int {
	t.Helper()
	wrong := 0
	asTenant(t, conn, scope, func() {
		rows, err := conn.Query(context.Background(),
			`SELECT state, player_on_roll, game_phase, game_type FROM position WHERE id <= $1`, below)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var state []byte
			var onRoll *int64
			var phase, gt int
			if err := rows.Scan(&state, &onRoll, &phase, &gt); err != nil {
				t.Fatal(err)
			}
			if p, g := sqlshared.GameTypeLabels(string(state), onRoll); p != phase || g != gt {
				wrong++
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	})
	return wrong
}

const allIDs = int64(1) << 62

// TestReclassifyGameTypes_SameLabelsAsOneRowAtATime: every row of every
// tenant ends with the labels the rules give its state, the rules are
// recorded, the statistics dropped and no cursor is left.
func TestReclassifyGameTypes_SameLabelsAsOneRowAtATime(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	tenants := []string{"1", "2", "3"}
	seedStaleGameTypes(t, s, conn, tenants, 6000)
	before := 0
	for _, scope := range tenants {
		before += wrongLabels(t, conn, scope, allIDs)
	}
	if before == 0 {
		t.Fatal("the seed left nothing to relabel")
	}

	n, err := s.ReclassifyStaleGameTypes(ctx, nil)
	if err != nil {
		t.Fatalf("ReclassifyStaleGameTypes: %v", err)
	}
	if n != before {
		t.Fatalf("relabelled %d rows, want the %d that were wrong", n, before)
	}
	for _, scope := range tenants {
		if w := wrongLabels(t, conn, scope, allIDs); w != 0 {
			t.Fatalf("tenant %s: %d row(s) still wrongly labelled", scope, w)
		}
	}
	var rules string
	if err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = $1`, sqlshared.GameTypeRulesKey).Scan(&rules); err != nil || rules != engine.GameTypeRulesVersion {
		t.Fatalf("rules recorded %q (%v), want %q", rules, err, engine.GameTypeRulesVersion)
	}
	if c := count(t, conn, `SELECT count(*) FROM metadata WHERE key = $1`, gameTypePendingKey); c != 0 {
		t.Fatalf("cursor left behind a finished pass")
	}
}

// TestReclassifyGameTypes_ResumesAtTheCursor: a pass stopped after its first
// lot leaves a cursor past that lot; the next pass starts there. A row behind
// the cursor relabelled wrong again in between proves it: the resumed pass
// never reads it.
func TestReclassifyGameTypes_ResumesAtTheCursor(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	seedStaleGameTypes(t, s, conn, []string{"1", "2"}, 12000)

	stop, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, err := s.ReclassifyStaleGameTypes(stop, func(int, int) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted pass ended with %v, want context.Canceled", err)
	}
	var raw string
	if err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = $1`, gameTypePendingKey).Scan(&raw); err != nil {
		t.Fatalf("no cursor after an interrupted pass: %v", err)
	}
	f := strings.Fields(raw)
	if len(f) != 4 || f[0] != engine.GameTypeRulesVersion || f[2] != "1" || f[3] != "2" {
		t.Fatalf("cursor %q, want rules, the id reached, then tenants 1 and 2", raw)
	}
	reached, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil || reached == 0 {
		t.Fatalf("cursor %q names no id", raw)
	}
	if w := wrongLabels(t, conn, "1", reached); w != 0 {
		t.Fatalf("%d row(s) of the first lot still wrongly labelled", w)
	}
	asTenant(t, conn, "1", func() {
		if _, err := conn.Exec(ctx, fmt.Sprintf(`UPDATE position SET game_type = %d WHERE id = (
			SELECT min(id) FROM position WHERE tenant_id = 1)`, domain.TypeBlitz)); err != nil {
			t.Fatal(err)
		}
	})

	if _, err := s.ReclassifyStaleGameTypes(ctx, nil); err != nil {
		t.Fatalf("resumed pass: %v", err)
	}
	if w := wrongLabels(t, conn, "1", reached); w != 1 {
		t.Fatalf("%d row(s) behind the cursor wrongly labelled, want the 1 the resumed pass never reads", w)
	}
	if w := wrongLabels(t, conn, "1", allIDs) + wrongLabels(t, conn, "2", allIDs); w != 1 {
		t.Fatalf("%d row(s) wrongly labelled past the cursor", w-1)
	}
}

// TestReclassifyGameTypes_ReadersNeverWait: while the lots run, a reader of
// every table a lot touches, with a lock_timeout of a few milliseconds, is
// never refused, and no ACCESS EXCLUSIVE lock appears on them. The cursor is
// written beforehand, so only lots run.
func TestReclassifyGameTypes_ReadersNeverWait(t *testing.T) {
	ctx := context.Background()
	s, conn, ownerDSN := openAsRLSOwner(t)
	seedStaleGameTypes(t, s, conn, []string{"1", "2"}, 30000)
	if _, err := conn.Exec(ctx, `INSERT INTO metadata (key, value) VALUES ($1, $2)`,
		gameTypePendingKey, engine.GameTypeRulesVersion+" 0 1 2"); err != nil {
		t.Fatal(err)
	}

	reader, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close(ctx)
	if _, err := reader.Exec(ctx, `SELECT set_config('app.tenant_id', '1', false), set_config('lock_timeout', '5ms', false)`); err != nil {
		t.Fatal(err)
	}
	watcher, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close(ctx)

	done := make(chan struct{})
	var passErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(done)
		_, passErr = s.ReclassifyStaleGameTypes(ctx, nil)
	})
	reads, refused, exclusive := 0, 0, 0
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		_, err := reader.Exec(ctx, `BEGIN; LOCK TABLE position, match_stats, match_stats_cell, change_log IN ACCESS SHARE MODE;
			SELECT count(*) FROM position WHERE tenant_id = 1; COMMIT`)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			refused++
			if _, err := reader.Exec(ctx, `ROLLBACK`); err != nil {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatalf("reader: %v", err)
		}
		reads++
		exclusive += count(t, watcher, `SELECT count(*) FROM pg_locks
			WHERE mode = 'AccessExclusiveLock' AND relation IN (
			  to_regclass('position'), to_regclass('match_stats'), to_regclass('match_stats_cell'), to_regclass('change_log'))`)
	}
	wg.Wait()
	if passErr != nil {
		t.Fatalf("ReclassifyStaleGameTypes: %v", passErr)
	}
	if refused > 0 || exclusive > 0 {
		t.Fatalf("over %d reads: %d refused past 5 ms, %d ACCESS EXCLUSIVE lock(s) seen", reads, refused, exclusive)
	}
	if reads < 3 {
		t.Fatalf("only %d reads beside the pass: it proves nothing", reads)
	}
}

// TestReclassifyGameTypes_RelabelsARowAnotherWriterTouched: a writer that
// changes a column the labels do not depend on, between the lot's read and
// its write, does not make the lot skip the row: once it commits, the row is
// relabelled.
func TestReclassifyGameTypes_RelabelsARowAnotherWriterTouched(t *testing.T) {
	ctx := context.Background()
	s, conn, ownerDSN := openAsRLSOwner(t)
	seedStaleGameTypes(t, s, conn, []string{"1"}, 120)
	// Listed beforehand: the listing would give way to the writer's lock.
	if _, err := conn.Exec(ctx, `INSERT INTO metadata (key, value) VALUES ($1, $2)`,
		gameTypePendingKey, engine.GameTypeRulesVersion+" 0 1"); err != nil {
		t.Fatal(err)
	}
	var id int64
	asTenant(t, conn, "1", func() {
		if err := conn.QueryRow(ctx, `SELECT min(id) FROM position WHERE game_type = $1`, int(domain.TypeBlitz)).Scan(&id); err != nil {
			t.Fatal(err)
		}
	})

	writer, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close(ctx)
	if _, err := writer.Exec(ctx, `SELECT set_config('app.tenant_id', '1', false)`); err != nil {
		t.Fatal(err)
	}
	wtx, err := writer.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer wtx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op
	if _, err := wtx.Exec(ctx, `UPDATE position SET is_cube_response = NOT is_cube_response WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := s.ReclassifyStaleGameTypes(ctx, nil)
		done <- err
	}()
	// The lot has read the row and now waits on the writer's row lock.
	deadline := time.Now().Add(20 * time.Second)
	for count(t, conn, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query LIKE '%game_phase = v.ph%'`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the lot never waited on the writer")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := wtx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("ReclassifyStaleGameTypes: %v", err)
	}
	if w := wrongLabels(t, conn, "1", allIDs); w != 0 {
		t.Fatalf("%d row(s) wrongly labelled; the row the writer touched was skipped", w)
	}
}

// TestReclassifyGameTypes_ListingGivesWayToALongQuery: behind a long query on
// position, the tenant listing gives way every few milliseconds, so a reader
// never waits on it much longer; once its attempts are spent the pass returns
// ErrUnforcedLockTimeout, and the next pass lists and relabels.
func TestReclassifyGameTypes_ListingGivesWayToALongQuery(t *testing.T) {
	defer pg.SetGameTypeListPace(3, 30*time.Millisecond)()
	ctx := context.Background()
	s, conn, ownerDSN := openAsRLSOwner(t)
	seedStaleGameTypes(t, s, conn, []string{"1"}, 120)

	holder, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close(ctx)
	long, err := holder.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer long.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op
	if _, err := long.Exec(ctx, `LOCK TABLE position IN ACCESS SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	reader, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close(ctx)
	if _, err := reader.Exec(ctx, `SELECT set_config('app.tenant_id', '1', false)`); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := s.ReclassifyStaleGameTypes(ctx, nil)
		done <- err
	}()
	var passErr error
	var worst time.Duration
	reads := 0
	for running := true; running; {
		select {
		case passErr = <-done:
			running = false
			continue
		default:
		}
		t0 := time.Now()
		if _, err := reader.Exec(ctx, `SELECT count(*) FROM position WHERE tenant_id = 1`); err != nil {
			t.Fatalf("reader: %v", err)
		}
		worst = max(worst, time.Since(t0))
		reads++
	}
	elapsed := time.Since(start)
	if !errors.Is(passErr, pg.ErrUnforcedLockTimeout) {
		t.Fatalf("pass behind a long query ended with %v, want ErrUnforcedLockTimeout", passErr)
	}
	if elapsed < 90*time.Millisecond {
		t.Fatalf("pass gave up after %s: it did not wait between its 3 attempts", elapsed)
	}
	if worst > 60*time.Millisecond {
		t.Fatalf("a reader waited %s on the listing over %d reads, want about 20 ms at most", worst, reads)
	}
	if c := count(t, conn, `SELECT count(*) FROM metadata WHERE key = $1`, gameTypePendingKey); c != 0 {
		t.Fatal("a listing that never ran left a cursor")
	}

	if err := long.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReclassifyStaleGameTypes(ctx, nil); err != nil {
		t.Fatalf("pass once the query ended: %v", err)
	}
	if w := wrongLabels(t, conn, "1", allIDs); w != 0 {
		t.Fatalf("%d row(s) still wrongly labelled", w)
	}
}

// TestMeasureReclassify reports, with BLUNDERDB_RECLASSIFY_MEASURE=rows set,
// the time per lot and the longest wait of a concurrent reader over a pass
// on that many positions of three tenants.
func TestMeasureReclassify(t *testing.T) {
	rows, err := strconv.Atoi(os.Getenv("BLUNDERDB_RECLASSIFY_MEASURE"))
	if err != nil || rows <= 0 {
		t.Skip("BLUNDERDB_RECLASSIFY_MEASURE unset")
	}
	ctx := context.Background()
	s, conn, ownerDSN := openAsRLSOwner(t)
	tenants := []string{"1", "2", "3"}
	seedStaleGameTypes(t, s, conn, tenants, rows/len(tenants))
	if _, err := conn.Exec(ctx, `ANALYZE position`); err != nil {
		t.Fatal(err)
	}
	reader, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close(ctx)
	if _, err := reader.Exec(ctx, `SELECT set_config('app.tenant_id', '1', false)`); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var lots []time.Duration
	last := time.Now()
	start := last
	var n int
	var passErr error
	go func() {
		defer close(done)
		n, passErr = s.ReclassifyStaleGameTypes(ctx, func(int, int) {
			now := time.Now()
			lots = append(lots, now.Sub(last))
			last = now
		})
	}()
	var worst time.Duration
	reads := 0
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		t0 := time.Now()
		if _, err := reader.Exec(ctx, `SELECT id FROM position WHERE tenant_id = 1 ORDER BY id DESC LIMIT 1`); err != nil {
			t.Fatalf("reader: %v", err)
		}
		worst = max(worst, time.Since(t0))
		reads++
		time.Sleep(2 * time.Millisecond)
	}
	if passErr != nil {
		t.Fatalf("pass: %v", passErr)
	}
	var sum, top time.Duration
	for _, d := range lots {
		sum += d
		top = max(top, d)
	}
	if len(lots) == 0 {
		t.Fatal("no lot")
	}
	t.Logf("rows=%d changed=%d lots=%d total=%s mean/lot=%s max/lot=%s reads=%d worst read=%s",
		rows, n, len(lots), time.Since(start).Round(time.Millisecond), (sum / time.Duration(len(lots))).Round(time.Microsecond),
		top.Round(time.Microsecond), reads, worst.Round(time.Microsecond))
}
