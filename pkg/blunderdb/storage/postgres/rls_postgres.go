package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// configureRLSPool installs pool hooks that bind the `app.tenant_id` GUC to the
// tenant carried in the operation's context (storage.WithTenant). PrepareConn
// receives the Acquire call's context, so a pooled connection is scoped to the
// requesting tenant for the duration it is checked out; AfterRelease clears the
// GUC so the connection cannot leak a tenant to the next borrower. A connection
// acquired without a tenant in context is left with the GUC unset, which the
// fail-closed policies treat as "no rows" — safe for the non-tenant operations
// (the schema version) that touch only the unprotected metadata table.
// Cost: about +74 % on LoadPosition (BenchmarkLoadPosition vs
// BenchmarkLoadPositionRLS).
//
// Not SET LOCAL: it only takes effect inside a transaction, leaving the GUC
// unset for single-statement reads — turning fail-closed into fail-open, the
// one direction tenant isolation must never move in.
func configureRLSPool(cfg *pgxpool.Config) {
	cfg.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		if tenant, ok := storage.TenantFromContext(ctx); ok {
			if _, err := conn.Exec(ctx,
				`SELECT set_config('app.tenant_id', $1, false)`,
				strconv.FormatInt(tenant, 10)); err != nil {
				return false, err // discard the connection rather than leak an unset GUC
			}
		}
		return true, nil
	}
	cfg.AfterRelease = func(conn *pgx.Conn) bool {
		if _, err := conn.Exec(context.Background(), `RESET app.tenant_id`); err != nil {
			return false // drop a connection we could not reset
		}
		return true
	}
}

// rlsTables are the tenant-scoped tables that carry a tenant_id column —
// every table but the two pieces of database infrastructure, `metadata`
// (schema version, issuance) and `schema_migrations`, which hold no
// per-tenant data. purgeOrder (purge_postgres.go) must stay a permutation of
// this list, and both must match the tenant_id tables of the embedded
// migrations (TestPurgeOrderMatchesRLSTables); TestTenantTablesSchemaGuards
// checks that ApplyRLS polices every one of them on the live schema.
var rlsTables = []string{
	"position", "analysis", "comment", "match", "game", "move",
	"move_analysis", "tournament", "collection", "collection_position",
	"filter_library", "command_history", "search_history", "session_state",
	"library_settings", "anki_deck", "anki_card", "anki_review_log",
	"transcription",
	"training_session", "training_item",
	"import_batch", "trash",
	"direction", "direction_event", "direction_pair_member", "rencontre",
	"table_setting", "lesson", "lesson_step",
	"import_batch_file", "player_alias", "event_alias", "match_stats", "match_stats_cell", "match_stats_position",
	"lesson_progress", "match_equity_table", "action_label", "study_mark", "duel", "match_origin",
	"change_log", "position_drawing", "position_derivation", "position_part_fact", "position_source_view", "match_videos",
	"move_verification",
}

// ApplyRLS installs (idempotently) Row-Level Security on every tenant-scoped
// table: it enables and FORCEs RLS — so even the table owner is subject — and
// creates a fail-closed `tenant_isolation` policy that restricts rows to the
// tenant in the `app.tenant_id` GUC. `current_setting(..., true)` returns NULL
// when the GUC is unset, so a connection without a tenant sees no rows and
// cannot insert.
//
// Enforcement also requires the connection to carry the GUC: open the Storage
// with Options.EnableRLS and propagate the tenant via storage.WithTenant.
// Application-level tenant filtering stays in place either way — RLS is a
// second layer, not a replacement.
//
// A table already policed is left alone, and each ALTER waits rlsLockTimeout at
// most: ACCESS EXCLUSIVE queues behind a long query, and every later request of
// the table queues behind it, so a start would freeze the service.
func (s *Storage) ApplyRLS(ctx context.Context) error {
	for _, t := range rlsTables {
		stmts, err := missingRLS(ctx, s.pool, t)
		if err != nil {
			return err
		}
		if len(stmts) == 0 {
			continue
		}
		err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '`+rlsLockTimeout+`'`); err != nil {
				return err
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("postgres: RLS on %s: %w", t, err)
		}
	}
	return s.ApplyLoaderRole(ctx, loaderTenantFromEnv())
}

const rlsLockTimeout = "5s"

// rlsPolicyPredicate maps an unset/reset GUC (custom GUCs reset to ”, not NULL)
// to NULL, so the comparison yields no rows instead of an `”::bigint` cast error:
// fail-closed for a connection without a tenant.
const rlsPolicyPredicate = "tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint"

// rlsPolicyDeparsed is rlsPolicyPredicate as pg_policies shows it. Another server
// spelling only makes the policy be written again.
const rlsPolicyDeparsed = "(tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::bigint)"

// missingRLS returns what table t still needs, without taking its lock.
func missingRLS(ctx context.Context, pool *pgxpool.Pool, t string) ([]string, error) {
	var enabled, forced, policed bool
	err := pool.QueryRow(ctx, `SELECT COALESCE(bool_or(c.relrowsecurity), false), COALESCE(bool_or(c.relforcerowsecurity), false),
		EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = to_regclass($1) AND p.polname = 'tenant_isolation'
			AND pg_get_expr(p.polqual, p.polrelid) = $2 AND pg_get_expr(p.polwithcheck, p.polrelid) = $2)
		FROM pg_class c WHERE c.oid = to_regclass($1)`, t, rlsPolicyDeparsed).Scan(&enabled, &forced, &policed)
	if err != nil {
		return nil, fmt.Errorf("postgres: probe RLS on %s: %w", t, err)
	}
	var stmts []string
	if !enabled {
		stmts = append(stmts, fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, t))
	}
	if !forced {
		stmts = append(stmts, fmt.Sprintf(`ALTER TABLE %s FORCE ROW LEVEL SECURITY`, t))
	}
	if !policed {
		stmts = append(stmts, fmt.Sprintf(`DROP POLICY IF EXISTS tenant_isolation ON %s`, t),
			fmt.Sprintf(`CREATE POLICY tenant_isolation ON %s USING (%s) WITH CHECK (%s)`, t, rlsPolicyPredicate, rlsPolicyPredicate))
	}
	return stmts, nil
}

// DropRLS removes the tenant_isolation policy and disables RLS on every
// tenant-scoped table. Idempotent.
func (s *Storage) DropRLS(ctx context.Context) error {
	return forEachRLSTable(ctx, s.pool, func(t string) []string {
		return []string{
			fmt.Sprintf(`DROP POLICY IF EXISTS tenant_isolation ON %s`, t),
			fmt.Sprintf(`ALTER TABLE %s NO FORCE ROW LEVEL SECURITY`, t),
			fmt.Sprintf(`ALTER TABLE %s DISABLE ROW LEVEL SECURITY`, t),
		}
	})
}

func forEachRLSTable(ctx context.Context, pool *pgxpool.Pool, stmts func(table string) []string) error {
	for _, t := range rlsTables {
		for _, stmt := range stmts(t) {
			if _, err := pool.Exec(ctx, stmt); err != nil {
				return fmt.Errorf("postgres: RLS on %s: %w", t, err)
			}
		}
	}
	return nil
}

// beginner opens a transaction; *pgxpool.Conn, the migration connection, is
// one.
type beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// unforcedLockTimeout bounds the wait for the ACCESS EXCLUSIVE lock that
// lifting FORCE takes: behind a long import the pass gives way instead of
// queueing every tenant request behind its own lock request.
const unforcedLockTimeout = "5s"

// errUnforcedLockTimeout reports that a table to unforce stayed locked past
// unforcedLockTimeout; the pass is left for the next Migrate.
var errUnforcedLockTimeout = errors.New("postgres: table busy, FORCE not lifted")

// inUnforcedTx runs fn in one transaction with FORCE ROW LEVEL SECURITY lifted
// from those of tables that carry it and that the current role owns, and put
// back before the commit. A Go-side pass run by Migrate reads on a connection
// that carries no tenant: under FORCE the fail-closed policy hides every row
// from an owner without BYPASSRLS, so the pass would find nothing and say
// nothing. ALTER TABLE is transactional, so a failed or interrupted pass
// rolls the lift back too — the table is never left unforced.
//
// complete reports whether fn saw every row of every table: false when one
// of them has RLS enabled and the role neither owns it nor bypasses RLS — its
// policy binds whatever FORCE says, and the role cannot lift it. A lock not
// granted within unforcedLockTimeout returns errUnforcedLockTimeout.
func inUnforcedTx(ctx context.Context, conn beginner, tables []string, fn func(tx pgx.Tx) error) (bool, error) {
	return inUnforcedTxSeeing(ctx, conn, tables, func(tx pgx.Tx, _ bool) error { return fn(tx) })
}

// inUnforcedTxSeeing is inUnforcedTx whose fn is told, before it runs,
// whether it sees every row: a pass that must not run twice records its own
// completion inside the transaction, and only when it saw everything.
func inUnforcedTxSeeing(ctx context.Context, conn beginner, tables []string, fn func(tx pgx.Tx, complete bool) error) (bool, error) {
	complete, err := unforcedTx(ctx, conn, tables, fn)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "55P03" { // lock_not_available
		return false, errUnforcedLockTimeout
	}
	return complete, err
}

// rlsBinding reports how table t's row-level security binds the current
// role on a connection with no tenant: forced when FORCE hides the rows of a
// table it owns, which lifting FORCE would show; blind when it neither owns
// the table nor bypasses RLS, so that no lift can show them.
func rlsBinding(ctx context.Context, tx pgx.Tx, t string) (forced, blind bool, err error) {
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(bool_or(c.relforcerowsecurity AND owned AND NOT r.rolbypassrls AND NOT r.rolsuper), false),
		        COALESCE(bool_or(c.relrowsecurity AND NOT owned AND NOT r.rolbypassrls AND NOT r.rolsuper), false)
		   FROM pg_class c CROSS JOIN pg_roles r
		   CROSS JOIN LATERAL (SELECT pg_has_role(c.relowner, 'USAGE') AS owned) o
		  WHERE c.oid = to_regclass($1) AND r.rolname = current_user`, t).Scan(&forced, &blind); err != nil {
		return false, false, fmt.Errorf("postgres: probe RLS on %s: %w", t, err)
	}
	return forced, blind, nil
}

func unforcedTx(ctx context.Context, conn beginner, tables []string, fn func(tx pgx.Tx, complete bool) error) (complete bool, err error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '`+unforcedLockTimeout+`'`); err != nil {
		return false, fmt.Errorf("postgres: set lock_timeout: %w", err)
	}
	complete = true
	var lifted []string
	// The journal triggers of the uuid-bearing tables write change_log under
	// the same policy: a pass that rewrites their rows on a connection with no
	// tenant needs it lifted too.
	for _, t := range append(slices.Clone(tables), "change_log") {
		forced, blind, err := rlsBinding(ctx, tx, t)
		if err != nil {
			return false, err
		}
		if blind {
			complete = false
		}
		// A role that bypasses RLS already sees every row: lifting FORCE
		// would only take an ACCESS EXCLUSIVE lock every tenant waits on.
		if !forced {
			continue
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE `+pgx.Identifier{t}.Sanitize()+` NO FORCE ROW LEVEL SECURITY`); err != nil {
			return false, fmt.Errorf("postgres: lift RLS on %s: %w", t, err)
		}
		lifted = append(lifted, t)
	}
	if err := fn(tx, complete); err != nil {
		return false, err
	}
	for _, t := range lifted {
		if _, err := tx.Exec(ctx, `ALTER TABLE `+pgx.Identifier{t}.Sanitize()+` FORCE ROW LEVEL SECURITY`); err != nil {
			return false, fmt.Errorf("postgres: restore RLS on %s: %w", t, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("postgres: commit: %w", err)
	}
	return complete, nil
}
