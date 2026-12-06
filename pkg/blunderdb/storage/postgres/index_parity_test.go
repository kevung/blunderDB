// TestIndexParityWithSQLite never touches a database: it reads the SQLite
// backend's schema source and this package's embedded migrations, and compares
// the indexes the two declare — by name, by uniqueness and by the columns each
// one covers.
//
// Nothing else ties the two index lists together, and a name match misses an
// index over different columns, so the columns are compared too — as a SET,
// deliberately:
//
//   - `tenant_id` leads every composite index here and exists nowhere in
//     SQLite, so it is dropped before comparing;
//   - a boolean column sits in the KEY on the SQLite side (`ON position
//     (individually_imported) WHERE individually_imported = 1`) and in the
//     PREDICATE here (`ON position (tenant_id) WHERE individually_imported`),
//     so predicate columns are folded in with the key columns;
//   - what is left is which columns the index covers, which is the fact that
//     must not drift. Column ORDER legitimately differs once tenant_id leads
//     one side, so it is not compared.
package postgres

import (
	"io/fs"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// sqliteSchemaSource is the SQLite backend's bootstrap DDL, read from disk
// relative to this package directory (go test runs with cwd = package dir).
const sqliteSchemaSource = "../sqlite/schema_sqlite.go"

// sqliteOnlyIndexes are declared by SQLite and deliberately absent here.
// The *_scope indexes serve the SQLite `scope` column that partitions
// history/filter rows per database file; PostgreSQL has no such column —
// tenant_id plays that role, and those tables are tiny.
// idx_match_stats_cell_match serves the cascade from match_stats on SQLite,
// whose cell key leads with the kind; the PostgreSQL key leads with
// (tenant_id, match_id, seat) and serves it already.
var sqliteOnlyIndexes = []string{
	// PostgreSQL's analysis key leads with the tenant: idx_analysis_tenant_position.
	"idx_analysis_position",
	// PostgreSQL reads a position's moves from idx_move_plays_game, which it leads and
	// which covers the plays a move-error search re-scores and the game a match walk asks.
	"idx_move_position",
	// PostgreSQL covers it with idx_move_game_position, for row-level security.
	"idx_move_game",
	// PostgreSQL reads the win rates from idx_analysis_win1/2, five times lighter for the same
	// search; SQLite has no tenant in the key and keeps the covering form.
	"idx_analysis_win_gammon_covering",
	"idx_analysis_win_gammon2_covering",
	"idx_command_history_scope",
	"idx_filter_library_scope_name",
	"idx_match_stats_cell_match",
	"idx_search_history_scope",
	// PostgreSQL reads pips from idx_position_pip_order, which it leads.
	"idx_position_pip_1",
}

// postgresOnlyIndexes are declared here and deliberately absent from SQLite.
// Add an entry (with a reason) rather than loosening the test.
var postgresOnlyIndexes = []string{
	// See idx_analysis_position above.
	"idx_analysis_tenant_position_key",
	"idx_position_structure_walk",
	// The covering indexes kept by SQLite, narrowed here (see above).
	"idx_analysis_win1",
	// The move-pattern search narrows by it under RLS; SQLite reads the joined row.
	"idx_analysis_best_move",
	"idx_analysis_win2",
	// SQLite has no row-level security to read the tenant for.
	"idx_move_game_position",
	// See idx_move_position above.
	"idx_move_plays_game",
	// An away score read alone, or for a list of ids, from the index: SQLite
	// sorts a private file of matching rows in the time they would save.
	"idx_position_score_1",
	"idx_position_score_2",
	"idx_position_score_walk",
	// SQLite's change_log is keyed by its seq (INTEGER PRIMARY KEY): the
	// primary key is the index.
	"idx_change_log_seq",
	// The read order of PostgreSQL's journal (xid, seq): SQLite has no xid.
	"idx_change_log_xid",
	// SQLite drives the `tm` filter from the positions and reaches each one's
	// moves by idx_move_position; it never picks an index of the timed moves.
	"idx_move_timed",
	// The rare blot counts. SQLite has no bit_count to write their predicate
	// with, and a private file is walked in the time the index would save.
	"idx_position_blot_j1",
	"idx_position_blot_j2",
	"idx_position_blot_o1",
	"idx_position_blot_o2",
	// A pip sort read in order with the masks beside it: a private SQLite
	// file sorts its matching rows in the time the index would save.
	"idx_position_pip_order",
	"idx_position_pip_order_desc",
	// The same read for a structure in ascending pips, by bands of black's farthest checker.
	"idx_position_pip_band_02",
	"idx_position_pip_band_03",
	"idx_position_pip_band_04",
	"idx_position_pip_band_05",
	"idx_position_pip_band_06",
	"idx_position_pip_band_07",
	"idx_position_pip_band_08",
	"idx_position_pip_band_09",
	"idx_position_pip_band_10",
	"idx_position_pip_band_11",
	"idx_position_pip_band_12",
	"idx_position_pip_band_13",
	"idx_position_pip_band_14",
	"idx_position_pip_band_15",
	"idx_position_pip_band_16",
	"idx_position_pip_band_17",
	"idx_position_pip_band_18",
	"idx_position_pip_band_19",
	"idx_position_pip_band_20",
	"idx_position_pip_band_21",
	"idx_position_pip_band_22",
	"idx_position_pip_band_23",
	"idx_position_pip_band_24",
	"idx_position_pip_band_25",
	"idx_position_pip_band_26",
}

// indexDecl is one CREATE INDEX statement, normalised for comparison.
type indexDecl struct {
	name    string
	unique  bool
	table   string
	columns []string // key columns and predicate columns, tenant_id dropped, sorted
}

// dropIndexRE finds the indexes a migration drops.
var dropIndexRE = regexp.MustCompile(`(?im)^\s*DROP\s+INDEX\s+(?:CONCURRENTLY\s+)?(?:IF\s+EXISTS\s+)?(\w+)`)

var createIndexRE = regexp.MustCompile(
	`CREATE\s+(UNIQUE\s+)?INDEX\s+(?:CONCURRENTLY\s+)?IF\s+NOT\s+EXISTS\s+(idx_\w+)\s+ON\s+(\w+)\s*\(([^)]*)\)([^;` + "`" + `]*)`)

// wordRE picks the identifiers out of a partial index's WHERE clause, so that
// `WHERE individually_imported = 1` and `WHERE individually_imported` fold to
// the same column.
var wordRE = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

var predicateKeywords = map[string]bool{
	"where": true, "and": true, "or": true, "not": true,
	"true": true, "false": true, "null": true, "is": true,
}

// parseIndexes returns the indexes declared by src, keyed by name. A name
// declared more than once (a migration that drops and rebuilds an index) keeps
// the LAST declaration, which is the one a database ends up with. Comment
// lines (prefix `--` for SQL, `//` for Go) are skipped so that prose mentioning
// a dropped index does not count as a declaration.
func parseIndexes(src string, commentPrefix string) map[string]indexDecl {
	out := map[string]indexDecl{}
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), commentPrefix) {
			continue
		}
		for _, m := range createIndexRE.FindAllStringSubmatch(line, -1) {
			d := indexDecl{
				name:   m[2],
				unique: strings.TrimSpace(m[1]) != "",
				table:  strings.ToLower(m[3]),
			}
			seen := map[string]bool{}
			add := func(col string) {
				col = strings.ToLower(strings.TrimSpace(col))
				if col == "" || col == "tenant_id" || seen[col] {
					return
				}
				seen[col] = true
				d.columns = append(d.columns, col)
			}
			for _, col := range strings.Split(m[4], ",") {
				add(col)
			}
			for _, w := range wordRE.FindAllString(strings.ToLower(m[5]), -1) {
				if !predicateKeywords[w] {
					add(w)
				}
			}
			sort.Strings(d.columns)
			out[d.name] = d
		}
	}
	return out
}

func names(decls map[string]indexDecl) []string {
	out := make([]string, 0, len(decls))
	for name := range decls {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func TestIndexParityWithSQLite(t *testing.T) {
	src, err := os.ReadFile(sqliteSchemaSource)
	if err != nil {
		t.Fatalf("read %s: %v", sqliteSchemaSource, err)
	}
	sqliteIdx := parseIndexes(string(src), "//")
	if len(sqliteIdx) == 0 {
		t.Fatalf("no CREATE INDEX found in %s — did the DDL move?", sqliteSchemaSource)
	}

	pgIdx := map[string]indexDecl{}
	var files []string
	err = fs.WalkDir(migrationsFS, "migrations", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".sql") {
			return err
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		t.Fatalf("walk migrations: %v", err)
	}
	// Numeric order: a later migration's declaration wins over the baseline's.
	slices.Sort(files)
	for _, path := range files {
		b, err := migrationsFS.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		declared := parseIndexes(string(b), "--")
		for name, decl := range declared {
			pgIdx[name] = decl
		}
		// A migration that drops an index without rebuilding it retires it.
		for _, m := range dropIndexRE.FindAllStringSubmatch(string(b), -1) {
			if _, rebuilt := declared[m[1]]; !rebuilt {
				delete(pgIdx, m[1])
			}
		}
	}
	if len(pgIdx) == 0 {
		t.Fatal("no CREATE INDEX found in the embedded migrations")
	}
	// Built by BackfillDeferred outside the chain, CONCURRENTLY (ensureBestMoveIndex).
	for name, decl := range parseIndexes(strings.Replace(bestMoveIndexSQL, "CONCURRENTLY ", "", 1), "--") {
		pgIdx[name] = decl
	}

	// Each direction: names declared on one side, absent on the other, minus
	// the justified exceptions.
	for _, name := range names(sqliteIdx) {
		if _, ok := pgIdx[name]; !ok && !slices.Contains(sqliteOnlyIndexes, name) {
			t.Errorf("%s is declared in %s but in no PostgreSQL migration — add a migration (see migrations/README.md) or list it in sqliteOnlyIndexes with a reason", name, sqliteSchemaSource)
		}
	}
	for _, name := range names(pgIdx) {
		if _, ok := sqliteIdx[name]; !ok && !slices.Contains(postgresOnlyIndexes, name) {
			t.Errorf("%s is declared in a PostgreSQL migration but not in %s — add it there or list it in postgresOnlyIndexes with a reason", name, sqliteSchemaSource)
		}
	}

	// Same name on both sides: same table, same uniqueness, same columns.
	for _, name := range names(sqliteIdx) {
		want, ok := pgIdx[name]
		if !ok {
			continue
		}
		got := sqliteIdx[name]
		if got.table != want.table {
			t.Errorf("%s: SQLite indexes %s, PostgreSQL indexes %s", name, got.table, want.table)
		}
		if got.unique != want.unique {
			t.Errorf("%s: UNIQUE is %v in %s and %v in the PostgreSQL migrations",
				name, got.unique, sqliteSchemaSource, want.unique)
		}
		if !slices.Equal(got.columns, want.columns) {
			t.Errorf("%s covers %v in %s and %v in the PostgreSQL migrations (tenant_id dropped, partial-index predicate columns folded in, order not compared)",
				name, got.columns, sqliteSchemaSource, want.columns)
		}
	}

	// The allow-lists must stay honest: an entry that no longer describes a
	// real asymmetry is stale and must go.
	for _, name := range sqliteOnlyIndexes {
		_, inSQLite := sqliteIdx[name]
		_, inPG := pgIdx[name]
		if !inSQLite || inPG {
			t.Errorf("sqliteOnlyIndexes lists %s, which is no longer SQLite-only — remove it", name)
		}
	}
	for _, name := range postgresOnlyIndexes {
		_, inSQLite := sqliteIdx[name]
		_, inPG := pgIdx[name]
		if !inPG || inSQLite {
			t.Errorf("postgresOnlyIndexes lists %s, which is no longer PostgreSQL-only — remove it", name)
		}
	}
}
