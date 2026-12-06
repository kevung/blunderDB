package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

// migrationsFS holds the forward migration files. 001 is the bootstrap baseline
// applied by bootstrap() on a fresh database; 002+ are forward migrations applied
// by migrateForward() to bring an existing database up to the current schema.
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

// migrationVersionRE is the shape of a migration's name, which migrateForward
// writes into its batch as a literal.
var migrationVersionRE = regexp.MustCompile(`^[0-9]{3}_[a-z0-9_]+$`)

// migrateForward applies every forward migration (002+) that has not yet been
// recorded in schema_migrations, in numeric order. Each migration is idempotent
// (ADD COLUMN IF NOT EXISTS, CREATE INDEX IF NOT EXISTS, …), so applying one to a
// freshly bootstrapped database — whose baseline already contains the change — is
// harmless; it is simply recorded as applied so it is not replayed on later opens.
//
// The v2.7.0 baseline (001) is never replayed here.
//
// db is an execer rather than the pool directly: Migrate (postgres.go) calls
// this over one connection held for the whole migration, the same connection
// pg_advisory_lock was taken on, so schema changes and the lock live and die
// together.
func migrateForward(ctx context.Context, db execer) error {
	if _, err := db.Exec(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("postgres: ensure schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("postgres: read migrations dir: %w", err)
	}

	var files []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") || strings.HasPrefix(name, "001_") {
			continue // skip the bootstrap baseline and non-SQL files
		}
		files = append(files, name)
	}
	sort.Strings(files)

	for _, name := range files {
		version := strings.TrimSuffix(name, ".sql")

		var applied bool
		if err := db.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&applied); err != nil {
			return fmt.Errorf("postgres: check migration %s: %w", version, err)
		}
		if applied {
			continue
		}

		stmt, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("postgres: read migration %s: %w", name, err)
		}
		// Run as one batch via the simple query protocol (Exec with no bound
		// arguments), which permits the multiple semicolon-separated statements
		// and runs them as one implicit transaction. The schema_migrations row
		// is the batch's last statement, so a migration and its record commit
		// together: a data migration that is not idempotent (028) is never
		// applied without being recorded, nor recorded without being applied.
		if !migrationVersionRE.MatchString(version) {
			return fmt.Errorf("postgres: migration name %q is not a plain identifier", version)
		}
		record := "INSERT INTO schema_migrations (version) VALUES ('" + version + "') ON CONFLICT DO NOTHING"
		if strings.HasPrefix(string(stmt), noTransactionMarker) {
			if err := applyConcurrently(ctx, db, string(stmt)); err != nil {
				return fmt.Errorf("postgres: apply migration %s: %w", version, err)
			}
			if _, err := db.Exec(ctx, record); err != nil {
				return fmt.Errorf("postgres: record migration %s: %w", version, err)
			}
			continue
		}
		if _, err := db.Exec(ctx, string(stmt)+"\n;\n"+record+";\n"); err != nil {
			return fmt.Errorf("postgres: apply migration %s: %w", version, err)
		}
	}
	return nil
}

// noTransactionMarker opens a migration whose statements run one by one,
// outside any transaction: CREATE INDEX CONCURRENTLY builds an index while
// writes go on, which no transaction block allows. Such a file holds only
// idempotent index statements, so a run cut short is simply run again.
const noTransactionMarker = "-- blunderdb:no-transaction\n"

var concurrentIndexRE = regexp.MustCompile(`(?i)CREATE\s+INDEX\s+CONCURRENTLY\s+IF\s+NOT\s+EXISTS\s+([a-z0-9_]+)`)

// applyConcurrently runs a no-transaction migration statement by statement.
// A concurrent build cut short leaves an invalid index under its name, which
// IF NOT EXISTS would then keep forever: it is dropped first and rebuilt.
func applyConcurrently(ctx context.Context, db execer, file string) error {
	var names []string
	for _, m := range concurrentIndexRE.FindAllStringSubmatch(file, -1) {
		names = append(names, m[1])
	}
	var invalid []string
	if err := db.QueryRow(ctx, `SELECT coalesce(array_agg(c.relname::text), '{}') FROM pg_index i
		JOIN pg_class c ON c.oid = i.indexrelid
		WHERE NOT i.indisvalid AND c.relname = ANY($1) AND pg_catalog.pg_table_is_visible(i.indrelid)`, names).Scan(&invalid); err != nil {
		return fmt.Errorf("find invalid indexes: %w", err)
	}
	for _, name := range invalid {
		if _, err := db.Exec(ctx, "DROP INDEX CONCURRENTLY IF EXISTS "+name); err != nil {
			return fmt.Errorf("drop invalid index %s: %w", name, err)
		}
	}
	for _, stmt := range strings.Split(sqlWithoutComments(file), ";") {
		if stmt = strings.TrimSpace(stmt); stmt == "" {
			continue
		}
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func sqlWithoutComments(file string) string {
	var b strings.Builder
	for line := range strings.Lines(file) {
		if !strings.HasPrefix(strings.TrimSpace(line), "--") {
			b.WriteString(line)
		}
	}
	return b.String()
}
