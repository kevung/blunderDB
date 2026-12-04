// Package sqlshared holds the store implementations that are the same SQL on
// both backends, written once against a small adapter instead of twice against
// *sql.DB and pgx.
//
// Each backend keeps only what really differs: how to reach the database
// (Execer) and the dialect facts the shared SQL asks about (Dialect).
//
// What stays in the backends: the families whose statements differ in shape
// (RETURNING, ON CONFLICT targets, tenant_id on every insert — positions,
// analyses, matches, collections, tournaments) and the one-off methods a
// backend shadows on an embedded shared store (AnkiStore.Forecast,
// StatsStore.DateRange).
//
// Every query in this package is written with '?' placeholders; the PostgreSQL
// adapter rebinds them to '$N' before execution. No query here contains a
// string literal with a '?' in it, so the sequential substitution is safe.
package sqlshared

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// ErrNoRows is what Row.Scan returns when the query matched nothing. The
// adapters translate their driver's sentinel (sql.ErrNoRows, pgx.ErrNoRows) to
// this one so the shared stores test a single error.
var ErrNoRows = errors.New("sqlshared: no rows in result set")

// Rows is the cursor returned by Execer.Query — the database/sql shape, which
// pgx.Rows also satisfies once Close is given an error return.
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

// Row is a single-row result; Scan returns ErrNoRows when nothing matched.
type Row interface {
	Scan(dest ...any) error
}

// Execer is the query surface a shared store runs against. Both backends
// implement it over their autocommit handle and over an open transaction, so a
// store works in either binding. The embedded Dialect answers the questions
// the shared SQL has to ask about the backend.
type Execer interface {
	Dialect

	// Exec runs a statement and reports the number of rows it affected.
	Exec(ctx context.Context, query string, args ...any) (rowsAffected int64, err error)
	// Query runs a statement that returns rows.
	Query(ctx context.Context, query string, args ...any) (Rows, error)
	// QueryRow runs a statement expected to return at most one row.
	QueryRow(ctx context.Context, query string, args ...any) Row
	// Insert runs an INSERT (written without RETURNING) and reports the id of
	// the new row: LastInsertId on SQLite, RETURNING id on PostgreSQL.
	Insert(ctx context.Context, query string, args ...any) (id int64, err error)
	// Transact runs fn atomically. Bound to an autocommit handle it opens a
	// transaction around fn; bound to a transaction already, it lets that
	// transaction (or a savepoint under it) provide the atomicity.
	Transact(ctx context.Context, fn func(Execer) error) error
}

// Preparer is implemented by an Execer that compiles a statement once for
// many executions. A write that runs one statement text many times in a
// transaction prepares it through prepareExec, which falls back to Exec on an
// Execer without it: pgx already keeps a per-connection cache of every
// statement text, while database/sql over SQLite recompiles each Exec.
type Preparer interface {
	Prepare(ctx context.Context, query string) (Stmt, error)
}

// Stmt is a prepared statement; Close releases it.
type Stmt interface {
	Exec(ctx context.Context, args ...any) error
	Close() error
}

// prepareExec returns a function running query with its arguments, compiled
// once when db is a Preparer, and the function that releases it.
func prepareExec(ctx context.Context, db Execer, query string) (exec func(args ...any) error, release func(), err error) {
	if p, ok := db.(Preparer); ok {
		st, err := p.Prepare(ctx, query)
		if err != nil {
			return nil, nil, err
		}
		return func(args ...any) error { return st.Exec(ctx, args...) }, func() { _ = st.Close() }, nil
	}
	return func(args ...any) error { _, err := db.Exec(ctx, query, args...); return err }, func() {}, nil
}

// Dialect is the set of facts in which the two backends' SQL actually differs.
// It is deliberately small: anything that can be written the same way on both
// (ON CONFLICT upserts, CAST(x AS INTEGER), CURRENT_TIMESTAMP) is written the
// same way in the shared stores rather than abstracted here.
type Dialect interface {
	// Name is the backend's name, used as the prefix of every error message
	// ("sqlite: …", "postgres: …") so a log line still says which store failed.
	Name() string

	// ScopeColumn and ScopeArg describe the per-scope column of the tables
	// that carry one in both schemas (command_history, search_history,
	// filter_library): the SQLite schema stores the scope string in a `scope`
	// column, PostgreSQL the numeric tenant in `tenant_id`.
	ScopeColumn() string
	ScopeArg(scope string) any

	// LibrarySettingsTable names the table holding the library's own
	// settings (ADR-0046) and says whether it is confined by ScopeColumn.
	// SQLite keeps them in its metadata table (the file is the library);
	// PostgreSQL's metadata is shared by every tenant and read-only, so the
	// settings get a tenant-scoped table of their own.
	LibrarySettingsTable() (table string, scoped bool)

	// TenantFilter renders the predicate that confines a domain table
	// (position, match, comment, …) to the scope's tenant, qualified by alias
	// when one is given. The SQLite schema has no tenant column on those
	// tables — a private database is its own single tenant — so it returns
	// the constant TRUE and no argument; PostgreSQL returns
	// "alias.tenant_id = ?" with the tenant id. Callers put the predicate
	// first in the WHERE clause and its arguments first in the argument list,
	// so the '?' placeholders line up after rebinding.
	TenantFilter(alias, scope string) (pred string, args []any)

	// TenantColumns is TenantFilter's INSERT counterpart: the columns (and
	// their values) an insert into a domain table must carry to land in the
	// scope's tenant — none on SQLite, tenant_id on PostgreSQL. Callers put
	// them first in the column list and the argument list.
	TenantColumns(scope string) (cols []string, args []any)

	// SameTenant renders the predicate that two aliased domain rows belong to
	// the same tenant, for a join condition: "" on SQLite (no tenant column),
	// "left.tenant_id = right.tenant_id" on PostgreSQL. Its keys lead with
	// tenant_id, so a join on an id alone walks every tenant's entries of the
	// index unless row-level security adds the tenant; with this predicate
	// the planner carries the WHERE clause's tenant across the join.
	SameTenant(left, right string) string

	// Bool renders the predicate "col is v". The SQLite schema stores its
	// flags as INTEGER 0/1 and declares partial indexes on `col = 1`, which
	// the planner only matches textually, so the literal has to stay 1/0
	// there; PostgreSQL's BOOLEAN columns take TRUE/FALSE.
	Bool(col string, v bool) string

	// AnalysisHolds renders pred over the analysis of the position aliased
	// pos, that analysis being joined as a; pred receives the alias to
	// qualify its columns with. PostgreSQL tests the joined row. SQLite
	// tests it in a correlated probe by position_id (one analysis per
	// position, idx_analysis_position): there, a column stored after the
	// analysis blob read on the joined row costs about 35 s over one
	// player's 150 000 decisions of a 10-million-decision library, the same
	// test in the probe about 2 s.
	AnalysisHolds(a, pos string, pred func(alias string) string) string

	// BoolAsInt renders a boolean-shaped column in a SELECT list so the same
	// Go int destination scans it on both backends: unchanged on SQLite
	// (already INTEGER 0/1), a CASE on PostgreSQL (native BOOLEAN).
	BoolAsInt(col string) string

	// BoolArg converts v into the argument a boolean-shaped column's INSERT/
	// UPDATE wants bound: SQLite stores its flags as INTEGER 0/1 (see Bool),
	// so this returns 0/1; PostgreSQL's BOOLEAN column takes v unchanged.
	BoolArg(v bool) any

	// Bigint wraps an aggregate so it scans into an int64: SUM over BIGINT is
	// NUMERIC in PostgreSQL (cast back), plain integer in SQLite (unchanged).
	Bigint(expr string) string

	// BitsSet is an integer expression counting the bits lo to hi set in
	// the integer expression expr: PostgreSQL has bit_count, SQLite adds
	// the bits one by one.
	BitsSet(expr string, lo, hi int) string

	// ILike is the case-insensitive LIKE operator: LIKE in SQLite (already
	// case-insensitive for ASCII), ILIKE in PostgreSQL.
	ILike() string
	// IDsIn writes "expr is one of ids", ids being parsed integers in decimal. A long list
	// costs the database its parse tree in every session running it, unless bound whole.
	IDsIn(expr string, ids []string) (string, []any)

	// ForUpdate is the suffix of a SELECT whose rows the transaction is about
	// to rewrite: " FOR UPDATE" on PostgreSQL, so a concurrent writer waits
	// instead of being overwritten; "" on SQLite. That no-op is sound only
	// when the transaction has already written before it reads: a deferred
	// SQLite transaction takes the write lock at its first write, and from
	// then on no other writer can commit between its read and its rewrite. A
	// read made before any write holds nothing.
	ForUpdate() string

	// Guard renders the statement taking, until the enclosing transaction
	// ends, the guard named key — the lock storage.BeginGuarded takes for the
	// same key: pg_advisory_xact_lock on PostgreSQL; "" on SQLite, under the
	// same condition as ForUpdate — the transaction has already written.
	Guard(key string) (query string, args []any)

	// LimitOffset renders a ListOpts as the trailing clause of a SELECT
	// already carrying its ORDER BY, and the placeholder arguments it needs —
	// "", nil when both are zero (no bound, today's behaviour). PostgreSQL
	// accepts a bare OFFSET with no LIMIT; SQLite's grammar requires a LIMIT
	// whenever OFFSET is given, so an offset with no limit asks SQLite for an
	// explicit unbounded one (LIMIT -1) instead.
	LimitOffset(limit, offset int) (clause string, args []any)

	// TimestampArg is the placeholder for a match_date bound as a string:
	// "?" in SQLite (match_date is TEXT), "?::timestamptz" in PostgreSQL.
	TimestampArg() string

	// InstantArg binds an instant compared with position.match_date (and any
	// other column ADR-0071 stores as an instant): Unix seconds in SQLite,
	// a TIMESTAMPTZ in PostgreSQL.
	InstantArg(t time.Time) (placeholder string, arg any)

	// DateText renders a match_date column as a text day (YYYY-MM-DD, '' for
	// NULL) and TimestampText a created_at/modified_at column as text
	// ('' for NULL). SQLite cuts the driver's time.String text to its day,
	// which a WebKit Date cannot parse whole; PostgreSQL formats its
	// TIMESTAMPTZ in UTC.
	DateText(col string) string
	TimestampText(col string) string

	// TimestampTextArg is TimestampText's inverse: the placeholder that
	// writes such a text ("YYYY-MM-DD HH:MM:SS", UTC) back into a
	// created_at/updated_at column — "?" in SQLite, which stores the text,
	// a UTC cast in PostgreSQL, which would otherwise read it in the
	// session's zone.
	TimestampTextArg() string

	// Referenced maps the backend's FOREIGN KEY violation onto
	// storage.ErrNotFound (the row the caller pointed at does not exist) and
	// passes any other error through.
	Referenced(err error) error
}

// Rebind rewrites a query built with positional '?' placeholders into the
// PostgreSQL '$1, $2, …' form. The queries in this package contain no string
// literal with a '?', so a straight sequential substitution is correct.
func Rebind(query string) string {
	if !strings.Contains(query, "?") {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	n := 0
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteByte(query[i])
	}
	return b.String()
}

// Placeholders returns n comma-separated '?' placeholders for an IN list.
func Placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// errf wraps err with the backend's name and what was being done, so every
// error out of a shared store reads "sqlite: save filter "x": …".
func errf(d Dialect, what string, err error) error {
	return fmt.Errorf("%s: %s: %w", d.Name(), what, err)
}

// RequireOwned returns storage.ErrNotFound unless table holds a row with this
// id in the scope's tenant. A write that attaches a row to a parent calls it
// first when the database alone would not answer the same way for every
// foreign id: a plain foreign key (parent_id alone) only proves the parent
// exists in some tenant — ids come from one sequence shared by every tenant,
// and foreign-key checks bypass row-level security — and an ON CONFLICT on a
// unique index without tenant_id tells "already there" from "absent" before
// any key is checked. A backend with no tenant column (SQLite: the file is
// its single tenant) has nothing to check and keeps its foreign keys as the
// only guard. table is a constant of the caller, never user input.
func RequireOwned(ctx context.Context, db Execer, scope, table string, id int64) error {
	tenant, targs := db.TenantFilter("", scope)
	if len(targs) == 0 {
		return nil
	}
	var one int
	err := db.QueryRow(ctx, `SELECT 1 FROM `+table+` WHERE `+tenant+` AND id = ?`,
		append(targs, id)...).Scan(&one)
	if errors.Is(err, ErrNoRows) {
		return fmt.Errorf("%s: %s %d not held by this tenant: %w", db.Name(), table, id, storage.ErrNotFound)
	}
	if err != nil {
		return errf(db, "check "+table+" ownership", err)
	}
	return nil
}
