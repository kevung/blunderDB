package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// errGameTypesHidden reports that the relabelling role cannot list every
// tenant's rows: the metadata row is shared by the tenants, so recording the
// current rules after a partial pass would leave the hidden rows stale for
// good.
var errGameTypesHidden = errors.New("postgres: plans of play: this role does not see every tenant's rows; the rules stay unrecorded")

// gameTypePendingKey is the metadata row of an unfinished relabelling: the
// rules it relabels to, the id reached in the first tenant listed, then the
// tenants left. Each lot moves it in its own transaction, so an interrupted
// pass resumes at the lot it lost. A cache derived from the library's own
// rows, never exported (not in issuance.CarriedMetadataKeys).
const gameTypePendingKey = "game_type_relabel_pending"

// gameTypeListLockTimeout bounds the wait for the ACCESS EXCLUSIVE lock the
// tenant listing takes when FORCE hides the rows from their owner: every read
// of position queues behind that request while it waits, so it gives way
// within a few milliseconds and tries again later.
const gameTypeListLockTimeout = "20ms"

// gameTypeListAttempts and gameTypeListBackoff pace the listing's retries
// behind a busy table: backoffs doubling from 50 ms, capped at 20 s, about
// 65 s of waiting over the attempts. Variables for the tests.
var (
	gameTypeListAttempts = 12
	gameTypeListBackoff  = 50 * time.Millisecond
)

// gameTypeListLockKey serializes the tenant listings of concurrent passes.
const gameTypeListLockKey int64 = 0x5f67616d65747970 // "_gametyp"

// gameTypeLogEvery is how many lots pass between two progress lines.
const gameTypeLogEvery = 200

// gameTypeCursor is the value of gameTypePendingKey.
type gameTypeCursor struct {
	rules string
	bestMoveCursor
}

func parseGameTypeCursor(v string) (gameTypeCursor, error) {
	rules, rest, _ := strings.Cut(strings.TrimSpace(v), " ")
	c, err := parseBestMoveCursor(rest)
	return gameTypeCursor{rules: rules, bestMoveCursor: c}, err
}

func (c gameTypeCursor) String() string { return c.rules + " " + c.bestMoveCursor.String() }

// ReclassifyStaleGameTypes relabels every tenant's plans of play when they
// were written by other rules than this binary's (the PostgreSQL form of
// sqlshared.ReclassifyStaleGameTypes, labelling each row the same way).
//
// Tenant by tenant, each lot a range of the (tenant_id, id) key read and
// rewritten in one transaction bound to its tenant: FORCEd RLS shows those
// rows without being lifted, and a lot takes no lock a reader waits on. The
// lot moves the cursor (gameTypePendingKey) in the same transaction, so an
// interrupted pass resumes where it stopped. Only the tenant listing, once per
// pass, may lift FORCE on position (listGameTypeTenants). The lot that finds
// no tenant left records the rules.
func (s *Storage) ReclassifyStaleGameTypes(ctx context.Context, progress func(done, total int)) (int, error) {
	stale, err := sqlshared.GameTypesStale(ctx, s.shared())
	if err != nil || !stale {
		return 0, err
	}
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("postgres: acquire the plan-of-play connection: %w", err)
	}
	defer conn.Release()

	tenants, err := ensureGameTypeCursor(ctx, conn)
	if err != nil {
		return 0, err
	}
	total := 0
	if progress != nil {
		if total, err = countTenantPositions(ctx, conn, tenants); err != nil {
			return 0, err
		}
	}
	done, changed, lots := 0, 0, 0
	start := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return changed, err
		}
		var lot gameTypeLot
		_, _, err := retryTransient(ctx, "plans of play", func() (int, bool, error) {
			var err error
			lot, err = gameTypeLotPass(ctx, conn)
			return 0, false, err
		})
		if err != nil {
			return changed, err
		}
		if lot.finished {
			break
		}
		changed += lot.changed
		done += lot.read
		lots++
		if progress != nil {
			progress(min(done, total), total)
		}
		if lots%gameTypeLogEvery == 0 {
			slog.Info("plans of play: relabelling", "tenant", lot.tenant, "read", done, "changed", changed,
				"elapsed", time.Since(start).Round(time.Second))
		}
	}
	if changed > 0 {
		slog.Info("plans of play relabelled with the current rules", "read", done, "changed", changed,
			"elapsed", time.Since(start).Round(time.Millisecond))
	}
	return changed, nil
}

// ensureGameTypeCursor returns the tenants the pass has left, listing them
// when no cursor names this binary's rules. A tenant created after the
// listing writes its rows with this binary's rules: it has nothing to
// relabel.
func ensureGameTypeCursor(ctx context.Context, conn beginner) ([]int64, error) {
	if cur, ok, err := readGameTypeCursor(ctx, conn); err != nil || ok {
		return cur.tenants, err
	}
	for attempt := 0; ; attempt++ {
		tenants, err := listGameTypeTenants(ctx, conn)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "55P03" { // lock_not_available
			return tenants, err
		}
		if attempt+1 >= gameTypeListAttempts {
			slog.Warn("plans of play: position stayed busy; the relabelling waits for the next start",
				"lock_timeout", gameTypeListLockTimeout, "attempts", attempt+1)
			return nil, errUnforcedLockTimeout
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(min(gameTypeListBackoff<<attempt, 20*time.Second)):
		}
	}
}

func readGameTypeCursor(ctx context.Context, conn beginner) (gameTypeCursor, bool, error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return gameTypeCursor{}, false, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var raw string
	switch err := tx.QueryRow(ctx, `SELECT value FROM metadata WHERE key = $1`, gameTypePendingKey).Scan(&raw); {
	case errors.Is(err, pgx.ErrNoRows):
		return gameTypeCursor{}, false, nil
	case err != nil:
		return gameTypeCursor{}, false, fmt.Errorf("postgres: read %s: %w", gameTypePendingKey, err)
	}
	cur, err := parseGameTypeCursor(raw)
	return cur, err == nil && cur.rules == engine.GameTypeRulesVersion, nil
}

// listGameTypeTenants lists the tenants holding positions, a skip scan of
// position_tenant_id_key, and writes the cursor that starts the pass. A role
// that bypasses RLS reads them as they are. An owner FORCE binds has FORCE
// lifted on position alone, for the listing only, under a lock_timeout of a
// few milliseconds; a role that neither owns position nor bypasses RLS
// cannot list them (errGameTypesHidden).
func listGameTypeTenants(ctx context.Context, conn beginner) ([]int64, error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	// Two passes of one start (the statistics fill and the deferred
	// backfills) may both find no cursor: the second to list waits for the
	// first, then takes its cursor, or finds the rules already recorded,
	// instead of starting the library over.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, gameTypeListLockKey); err != nil {
		return nil, fmt.Errorf("postgres: serialize the tenant listing: %w", err)
	}
	if stale, err := sqlshared.GameTypesStale(ctx, shared{tx}); err != nil || !stale {
		return nil, err
	}
	var raw string
	switch err := tx.QueryRow(ctx, `SELECT value FROM metadata WHERE key = $1`, gameTypePendingKey).Scan(&raw); {
	case err == nil:
		if cur, perr := parseGameTypeCursor(raw); perr == nil && cur.rules == engine.GameTypeRulesVersion {
			return cur.tenants, nil
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("postgres: read %s: %w", gameTypePendingKey, err)
	}
	forced, blind, err := rlsBinding(ctx, tx, "position")
	if err != nil {
		return nil, err
	}
	if blind {
		return nil, errGameTypesHidden
	}
	if forced {
		if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '`+gameTypeListLockTimeout+`'`); err != nil {
			return nil, fmt.Errorf("postgres: set lock_timeout: %w", err)
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE position NO FORCE ROW LEVEL SECURITY`); err != nil {
			return nil, fmt.Errorf("postgres: lift RLS on position: %w", err)
		}
	}
	rows, err := tx.Query(ctx, `WITH RECURSIVE t(id) AS (
		    (SELECT tenant_id FROM position ORDER BY tenant_id LIMIT 1)
		  UNION ALL
		    SELECT (SELECT p.tenant_id FROM position p WHERE p.tenant_id > t.id ORDER BY p.tenant_id LIMIT 1)
		      FROM t WHERE t.id IS NOT NULL)
		SELECT id FROM t WHERE id IS NOT NULL ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("postgres: list tenants with positions: %w", err)
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("postgres: list tenants with positions: %w", err)
	}
	if forced {
		if _, err := tx.Exec(ctx, `ALTER TABLE position FORCE ROW LEVEL SECURITY`); err != nil {
			return nil, fmt.Errorf("postgres: restore RLS on position: %w", err)
		}
	}
	cur := gameTypeCursor{rules: engine.GameTypeRulesVersion, bestMoveCursor: bestMoveCursor{tenants: tenants}}
	if _, err := tx.Exec(ctx,
		`INSERT INTO metadata (key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`,
		gameTypePendingKey, cur.String()); err != nil {
		return nil, fmt.Errorf("postgres: write %s: %w", gameTypePendingKey, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("postgres: commit the tenant listing: %w", err)
	}
	return tenants, nil
}

// countTenantPositions is the total a pass reports its progress against,
// each tenant counted bound to it.
func countTenantPositions(ctx context.Context, conn beginner, tenants []int64) (int, error) {
	total := 0
	for _, tenant := range tenants {
		err := inTenantTx(ctx, conn, tenant, func(tx pgx.Tx) error {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM position WHERE tenant_id = $1`, tenant).Scan(&n); err != nil {
				return fmt.Errorf("postgres: count the positions of tenant %d: %w", tenant, err)
			}
			total += n
			return nil
		})
		if err != nil {
			return 0, err
		}
	}
	return total, nil
}

// inTenantTx runs fn in one transaction bound to tenant.
func inTenantTx(ctx context.Context, conn beginner, tenant int64, fn func(pgx.Tx) error) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, strconv.FormatInt(tenant, 10)); err != nil {
		return fmt.Errorf("postgres: bind tenant %d: %w", tenant, err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// gameTypeLot is what one lot of the relabelling did.
type gameTypeLot struct {
	tenant        int64
	read, changed int
	finished      bool // no tenant was left: the rules are recorded
}

// gameTypeLotPass relabels one lot of the cursor's first tenant, bound to it:
// up to sqlshared.GameTypeLot positions past the cursor's id, read in the
// order of position_tenant_id_key and rewritten in one statement. A lot that
// changes rows drops the tenant's match statistics in the same transaction,
// since the plan of play is one of their dimensions: an interrupted pass
// leaves none computed under the older plans. The cursor row, locked first,
// keeps two passes from relabelling the same lot.
func gameTypeLotPass(ctx context.Context, conn beginner) (gameTypeLot, error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return gameTypeLot{}, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var raw string
	switch err := tx.QueryRow(ctx, `SELECT value FROM metadata WHERE key = $1 FOR UPDATE`, gameTypePendingKey).Scan(&raw); {
	case errors.Is(err, pgx.ErrNoRows):
		// Another pass finished it: it recorded the rules with the row's
		// deletion.
		return gameTypeLot{finished: true}, nil
	case err != nil:
		return gameTypeLot{}, fmt.Errorf("postgres: read %s: %w", gameTypePendingKey, err)
	}
	cur, err := parseGameTypeCursor(raw)
	if err != nil || cur.rules != engine.GameTypeRulesVersion {
		return gameTypeLot{}, fmt.Errorf("postgres: %s %q is not this binary's pass", gameTypePendingKey, raw)
	}
	if len(cur.tenants) == 0 {
		if err := sqlshared.FinishGameTypeRules(ctx, shared{tx}); err != nil {
			return gameTypeLot{}, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM metadata WHERE key = $1`, gameTypePendingKey); err != nil {
			return gameTypeLot{}, fmt.Errorf("postgres: close %s: %w", gameTypePendingKey, err)
		}
		return gameTypeLot{finished: true}, commitGameTypeLot(ctx, tx)
	}
	tenant := cur.tenants[0]
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, strconv.FormatInt(tenant, 10)); err != nil {
		return gameTypeLot{}, fmt.Errorf("postgres: bind the plan-of-play lot: %w", err)
	}
	lot, last, err := relabelGameTypeRange(ctx, tx, tenant, cur.after)
	if err != nil {
		return gameTypeLot{}, err
	}
	if lot.read == sqlshared.GameTypeLot {
		cur.after = last
	} else {
		cur.bestMoveCursor = bestMoveCursor{tenants: cur.tenants[1:]}
	}
	if _, err := tx.Exec(ctx, `UPDATE metadata SET value = $2 WHERE key = $1`, gameTypePendingKey, cur.String()); err != nil {
		return gameTypeLot{}, fmt.Errorf("postgres: move %s: %w", gameTypePendingKey, err)
	}
	return lot, commitGameTypeLot(ctx, tx)
}

func commitGameTypeLot(ctx context.Context, tx pgx.Tx) error {
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit the plan-of-play lot: %w", err)
	}
	return nil
}

// relabelGameTypeRange relabels the tenant's positions past after, up to
// sqlshared.GameTypeLot of them, and returns the last id read. The write is
// guarded by what the labels are computed from, state and player on roll: a
// row whose other columns a writer changed meanwhile (is_cube_response,
// flagged, multi_played…) is still relabelled once that writer commits, and
// only a row whose state changed keeps the labels its writer gave it.
func relabelGameTypeRange(ctx context.Context, tx pgx.Tx, tenant, after int64) (gameTypeLot, int64, error) {
	lot := gameTypeLot{tenant: tenant}
	rows, err := tx.Query(ctx,
		`SELECT id, state, player_on_roll, game_phase, game_type FROM position
		  WHERE tenant_id = $1 AND id > $2 ORDER BY tenant_id, id LIMIT $3`,
		tenant, after, sqlshared.GameTypeLot)
	if err != nil {
		return lot, 0, fmt.Errorf("postgres: read the positions to relabel: %w", err)
	}
	var last int64
	var ids []int64
	var states [][]byte
	var onRolls []*int64
	var phases, types []int32
	for rows.Next() {
		var id int64
		var state []byte
		var onRoll *int64
		var storedPhase, storedType int64
		if err := rows.Scan(&id, &state, &onRoll, &storedPhase, &storedType); err != nil {
			rows.Close()
			return lot, 0, fmt.Errorf("postgres: scan a position to relabel: %w", err)
		}
		lot.read++
		last = id
		phase, gt := sqlshared.GameTypeLabels(string(state), onRoll)
		if int64(phase) != storedPhase || int64(gt) != storedType {
			ids, states, onRolls = append(ids, id), append(states, state), append(onRolls, onRoll)
			phases, types = append(phases, int32(phase)), append(types, int32(gt))
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return lot, 0, fmt.Errorf("postgres: read the positions to relabel: %w", err)
	}
	if len(ids) == 0 {
		return lot, last, nil
	}
	// In id order, which the join over unnest follows: two writers of the
	// same rows lock them in one order instead of deadlocking.
	tag, err := tx.Exec(ctx,
		`UPDATE position p SET game_phase = v.ph, game_type = v.gt
		   FROM unnest($2::bigint[], $3::bytea[], $4::bigint[], $5::int[], $6::int[]) AS v(id, st, on_roll, ph, gt)
		  WHERE p.tenant_id = $1 AND p.id = v.id
		    AND p.state = v.st AND p.player_on_roll IS NOT DISTINCT FROM v.on_roll`,
		tenant, ids, states, onRolls, phases, types)
	if err != nil {
		return lot, 0, fmt.Errorf("postgres: relabel the positions: %w", err)
	}
	lot.changed = int(tag.RowsAffected())
	if _, err := tx.Exec(ctx, `DELETE FROM match_stats WHERE tenant_id = $1`, tenant); err != nil {
		return lot, 0, fmt.Errorf("postgres: invalidate match stats: %w", err)
	}
	return lot, last, nil
}
