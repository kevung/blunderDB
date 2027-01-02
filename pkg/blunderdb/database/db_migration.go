package database

// Schema migrations for the SQLite .db file.
//
// The chain is a registry, migrationSteps: one entry per schema version,
// naming the version it starts from, the one it produces and the function
// that does the work (in db_migration_v*.go). runMigrationChain walks it from
// the version the file records up to DatabaseVersion, stamping and logging
// each step. The procedure for adding a version is the schema-change
// invariant in CLAUDE.md; TestMigrationSteps_ContinuousChain fails the build
// on a gap, a duplicate or a chain not ending at DatabaseVersion.
//
// A step does the schema or data work only. It must not write
// database_version: the loop stamps `to` after the step returns nil and logs
// the upgrade, so an interrupted step leaves the file at `from` and is
// retried on the next open. Every step is therefore written to be
// re-runnable (CREATE ... IF NOT EXISTS, addColumn for columns) and
// unconditional: the recorded version alone says whether a step applies; a
// table found ahead of its version just means the step has nothing to do.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// migrationStep upgrades a database from schema version from to schema
// version to. run receives the Database whose d.db is the file being
// upgraded and the cancellation context of the open.
type migrationStep struct {
	from, to string
	run      func(d *Database, ctx context.Context) error
}

// migrationSteps is the migration chain, in version order. See the package
// comment at the top of this file for the rules a new entry follows.
var migrationSteps = []migrationStep{
	{"1.0.0", "1.1.0", (*Database).migrate_1_0_0_to_1_1_0},
	{"1.1.0", "1.2.0", (*Database).migrate_1_1_0_to_1_2_0},
	{"1.2.0", "1.3.0", (*Database).migrate_1_2_0_to_1_3_0},
	{"1.3.0", "1.4.0", (*Database).migrate_1_3_0_to_1_4_0},
	{"1.4.0", "1.5.0", (*Database).migrate_1_4_0_to_1_5_0},
	{"1.5.0", "1.6.0", (*Database).migrate_1_5_0_to_1_6_0},
	{"1.6.0", "1.7.0", (*Database).migrate_1_6_0_to_1_7_0},
	{"1.7.0", "1.8.0", (*Database).migrate_1_7_0_to_1_8_0},
	{"1.8.0", "1.9.0", (*Database).migrate_1_8_0_to_1_9_0},
	{"1.9.0", "2.0.0", (*Database).migrate_1_9_0_to_2_0_0},
	{"2.0.0", "2.1.0", (*Database).migrate_2_0_0_to_2_1_0},
	{"2.1.0", "2.2.0", (*Database).migrate_2_1_0_to_2_2_0},
	{"2.2.0", "2.3.0", (*Database).migrate_2_2_0_to_2_3_0},
	{"2.3.0", "2.4.0", (*Database).migrate_2_3_0_to_2_4_0},
	{"2.4.0", "2.5.0", (*Database).migrate_2_4_0_to_2_5_0},
	{"2.5.0", "2.6.0", (*Database).migrate_2_5_0_to_2_6_0},
	{"2.6.0", "2.7.0", (*Database).migrate_2_6_0_to_2_7_0},
	{"2.7.0", "2.8.0", (*Database).migrate_2_7_0_to_2_8_0},
	{"2.8.0", "2.9.0", (*Database).migrate_2_8_0_to_2_9_0},
	{"2.9.0", "2.10.0", (*Database).migrate_2_9_0_to_2_10_0},
	{"2.10.0", "2.11.0", (*Database).migrate_2_10_0_to_2_11_0},
	{"2.11.0", "2.12.0", (*Database).migrate_2_11_0_to_2_12_0},
	{"2.12.0", "2.13.0", (*Database).migrate_2_12_0_to_2_13_0},
	{"2.13.0", "2.14.0", (*Database).migrate_2_13_0_to_2_14_0},
	{"2.14.0", "2.15.0", (*Database).migrate_2_14_0_to_2_15_0},
	{"2.15.0", "2.16.0", (*Database).migrate_2_15_0_to_2_16_0},
	{"2.16.0", "2.17.0", (*Database).migrate_2_16_0_to_2_17_0},
	{"2.17.0", "2.18.0", (*Database).migrate_2_17_0_to_2_18_0},
	{"2.18.0", "2.19.0", (*Database).migrate_2_18_0_to_2_19_0},
	{"2.19.0", "2.20.0", (*Database).migrate_2_19_0_to_2_20_0},
	{"2.20.0", "2.21.0", (*Database).migrate_2_20_0_to_2_21_0},
	{"2.21.0", "2.22.0", (*Database).migrate_2_21_0_to_2_22_0},
	{"2.22.0", "2.23.0", (*Database).migrate_2_22_0_to_2_23_0},
	{"2.23.0", "2.24.0", (*Database).migrate_2_23_0_to_2_24_0},
	{"2.24.0", "2.25.0", (*Database).migrate_2_24_0_to_2_25_0},
	{"2.25.0", "2.26.0", (*Database).migrate_2_25_0_to_2_26_0},
	{"2.26.0", "2.27.0", (*Database).migrate_2_26_0_to_2_27_0},
	{"2.27.0", "2.28.0", (*Database).migrate_2_27_0_to_2_28_0},
	{"2.28.0", "2.29.0", (*Database).migrate_2_28_0_to_2_29_0},
	{"2.29.0", "2.30.0", (*Database).migrate_2_29_0_to_2_30_0},
	{"2.30.0", "2.31.0", (*Database).migrate_2_30_0_to_2_31_0},
	{"2.31.0", "2.32.0", (*Database).migrate_2_31_0_to_2_32_0},
	{"2.32.0", "2.33.0", (*Database).migrate_2_32_0_to_2_33_0},
	{"2.33.0", "2.34.0", (*Database).migrate_2_33_0_to_2_34_0},
	{"2.34.0", "2.35.0", (*Database).migrate_2_34_0_to_2_35_0},
	{"2.35.0", "2.36.0", (*Database).migrate_2_35_0_to_2_36_0},
	{"2.36.0", "2.37.0", (*Database).migrate_2_36_0_to_2_37_0},
	{"2.37.0", "2.38.0", (*Database).migrate_2_37_0_to_2_38_0},
	{"2.38.0", "2.39.0", (*Database).migrate_2_38_0_to_2_39_0},
	{"2.39.0", "2.40.0", (*Database).migrate_2_39_0_to_2_40_0},
	{"2.40.0", "2.41.0", (*Database).migrate_2_40_0_to_2_41_0},
	{"2.41.0", "2.42.0", (*Database).migrate_2_41_0_to_2_42_0},
	{"2.42.0", "2.43.0", (*Database).migrate_2_42_0_to_2_43_0},
	{"2.43.0", "2.44.0", (*Database).migrate_2_43_0_to_2_44_0},
	{"2.44.0", "2.45.0", (*Database).migrate_2_44_0_to_2_45_0},
	{"2.45.0", "2.46.0", (*Database).migrate_2_45_0_to_2_46_0},
	{"2.46.0", "2.47.0", (*Database).migrate_2_46_0_to_2_47_0},
	{"2.47.0", "2.48.0", (*Database).migrate_2_47_0_to_2_48_0},
	{"2.48.0", "2.49.0", (*Database).migrate_2_48_0_to_2_49_0},
	{"2.49.0", "2.50.0", (*Database).migrate_2_49_0_to_2_50_0},
	{"2.50.0", "2.51.0", (*Database).migrate_2_50_0_to_2_51_0},
	{"2.51.0", "2.52.0", (*Database).migrate_2_51_0_to_2_52_0},
	{"2.52.0", "2.53.0", (*Database).migrate_2_52_0_to_2_53_0},
	{"2.53.0", "2.54.0", (*Database).migrate_2_53_0_to_2_54_0},
	{"2.54.0", "2.55.0", (*Database).migrate_2_54_0_to_2_55_0},
	{"2.55.0", "2.56.0", (*Database).migrate_2_55_0_to_2_56_0},
	{"2.56.0", "2.57.0", (*Database).migrate_2_56_0_to_2_57_0},
	{"2.57.0", "2.58.0", (*Database).migrate_2_57_0_to_2_58_0},
	{"2.58.0", "2.59.0", (*Database).migrate_2_58_0_to_2_59_0},
	{"2.59.0", "2.60.0", (*Database).migrate_2_59_0_to_2_60_0},
	{"2.60.0", "2.61.0", (*Database).migrate_2_60_0_to_2_61_0},
	{"2.61.0", "2.62.0", (*Database).migrate_2_61_0_to_2_62_0},
	{"2.62.0", "2.63.0", (*Database).migrate_2_62_0_to_2_63_0},
	{"2.63.0", "2.64.0", (*Database).migrate_2_63_0_to_2_64_0},
	{"2.64.0", "2.65.0", (*Database).migrate_2_64_0_to_2_65_0},
	{"2.65.0", "2.66.0", (*Database).migrate_2_65_0_to_2_66_0},
	{"2.66.0", "2.67.0", (*Database).migrate_2_66_0_to_2_67_0},
	{"2.67.0", "2.68.0", (*Database).migrate_2_67_0_to_2_68_0},
	{"2.68.0", "2.69.0", (*Database).migrate_2_68_0_to_2_69_0},
	{"2.69.0", "2.70.0", (*Database).migrate_2_69_0_to_2_70_0},
}

// findMigrationStep returns the registered step that starts from the given
// schema version.
func findMigrationStep(from string) (migrationStep, bool) {
	for _, s := range migrationSteps {
		if s.from == from {
			return s, true
		}
	}
	return migrationStep{}, false
}

// SetMigrationProgress registers a callback that is invoked during the v2.0.0
// backfill migration to report progress. The GUI wires in a Wails event emitter
// here; the CLI and tests can leave it nil.
func (d *Database) SetMigrationProgress(fn func(phase string, done, total int)) {
	d.migrationProgress = fn
}

// emitMigrationProgress calls the progress callback if one was registered.
func (d *Database) emitMigrationProgress(phase string, done, total int) {
	if d.migrationProgress != nil {
		d.migrationProgress(phase, done, total)
	}
}

// runMigrationChain reads the recorded schema version and applies the
// registered steps (migrationSteps) up to DatabaseVersion, then verifies
// the expected tables and metadata keys exist. It is shared by the GUI/CLI
// Database wrapper (OpenDatabase) and, via the registered storage migrator
// (migrate_hook.go), by the headless storage backend opening a pre-existing
// database. The caller must hold d.mu when d is a shared instance; the
// storage path uses a transient Database, so no lock is needed there.
//
// A database stamped with a version this build does not know is an error,
// unless that version is newer than DatabaseVersion: the schema only ever
// grows, so a file written by a later blunderDB is opened as it is.
func (d *Database) runMigrationChain(ctx context.Context) error {
	var dbVersion string
	err := d.db.QueryRow(`SELECT value FROM metadata WHERE key = 'database_version'`).Scan(&dbVersion)
	if err != nil {
		return err
	}
	if _, err := parseVersion(dbVersion); err != nil {
		return fmt.Errorf("database_version %q: %w", dbVersion, err)
	}
	// Before any step: a binary below the floor would write rows the newer
	// schema never re-derives.
	if err := sqlite.CheckReaderFloor(ctx, d.db); err != nil {
		return err
	}

	for dbVersion != DatabaseVersion {
		step, ok := findMigrationStep(dbVersion)
		if !ok {
			if newer, _ := compareVersions(dbVersion, DatabaseVersion); newer > 0 {
				slog.Warn("database is newer than this build; opening it unchanged",
					"database_version", dbVersion, "supported", DatabaseVersion)
				break
			}
			return fmt.Errorf("no migration step from database version %s", dbVersion)
		}
		if err := step.run(d, ctx); err != nil {
			return fmt.Errorf("migration %s→%s failed: %w", step.from, step.to, err)
		}
		if _, err := d.db.Exec(`UPDATE metadata SET value = ? WHERE key = 'database_version'`, step.to); err != nil {
			return fmt.Errorf("migration %s→%s failed: migrate version bump: %w", step.from, step.to, err)
		}
		dbVersion = step.to
		slog.Info("database upgraded", "from", step.from, "to", step.to)
	}

	// Ensure all required tables and columns exist.
	// This repairs databases that were migrated through versions that skipped
	// creating some tables (e.g. filter_library was missing from some migration paths).
	if err := d.ensureAllTablesExist(); err != nil {
		return err
	}

	// Repair position rows the native .db importer once stored without their
	// Zobrist hash and scalar search columns (see repairPositionsWithoutScalars).
	// No version bump: the schema is unchanged, only the values are restored.
	if err := d.repairPositionsWithoutScalars(ctx); err != nil {
		return fmt.Errorf("repairing positions without scalar columns: %w", err)
	}

	// The rows held before the uuid columns existed get theirs, once the
	// columns and the tables created late are there (see migrate_2_50_0_to_2_51_0),
	// and once the repair above has given every position the hash its identity
	// is derived from.
	if err := sqlite.EnsureObjectUUIDs(ctx, d.db); err != nil {
		return fmt.Errorf("giving the stored objects their uuid: %w", err)
	}

	// Classify every position's phase once, on the open crossing 2.19.0
	// (ADR-0035): here because ensureAllTablesExist just created the column,
	// and the value needs the decoded board, not a SQL expression.
	if d.pendingPhaseBackfill {
		d.pendingPhaseBackfill = false
		n, err := d.recomputeGamePhases(ctx)
		if err != nil {
			return fmt.Errorf("classifying the phase of the stored positions: %w", err)
		}
		if n > 0 {
			slog.Info("classified the phase of the stored positions", "positions", n)
		}
	}

	// On the open crossing 2.23.0 (ADR-0042), after ensureAllTablesExist
	// created `kind`/`key`; it reruns that pass, since the identity index
	// cannot be built while every key is empty.
	if d.pendingAnkiCardKinds {
		d.pendingAnkiCardKinds = false
		if err := d.repairAnkiCardKinds(ctx); err != nil {
			return fmt.Errorf("teaching the anki cards their kind: %w", err)
		}
		if err := d.ensureAllTablesExist(); err != nil {
			return err
		}
	}

	if err := d.finishPlayedDecisions(ctx); err != nil {
		return fmt.Errorf("scoring the decisions of the stored moves: %w", err)
	}

	// The 2.30.0 derived columns, after ensureAllTablesExist created them.
	// Both passes resume where an interrupted open left them, and cost one
	// probe when there is nothing to do; the statistics are refreshed once
	// both have run (finishLargeLibraryWave).
	crossing230, err := d.backfillPositionMatchDates(ctx)
	if err != nil {
		return fmt.Errorf("dating the stored positions by their match: %w", err)
	}
	if err := d.backfillAnalysisProvenance(ctx); err != nil {
		return fmt.Errorf("deriving the provenance of the stored analyses: %w", err)
	}
	// After the provenance pass: it reads analysis_engine to tell gammonNet's
	// verdicts on take/pass rows from the other engines'.
	if err := d.finishAnsweredDoubles(ctx); err != nil {
		return err
	}
	// After the provenance pass and the answered doubles too: the columns
	// are derived from the rows those passes leave.
	if err := d.finishRederivedColumns(ctx); err != nil {
		return err
	}
	if err := d.finishXGLevels(ctx); err != nil {
		return err
	}
	if err := d.finishCubeless(ctx); err != nil {
		return err
	}
	if err := d.finishBestMoveBackfill(ctx); err != nil {
		return err
	}
	// An older shape of match_stats rows is a schema repair, not a fill:
	// readers would sum those rows as they stand. Missing rows are left to
	// the readers that need them and to the stats.matches maintenance line
	// (ADR-0088: opening a library computes nothing). Probed first: an open
	// with nothing to repair writes nothing.
	var olderShape bool
	if err := d.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM match_stats WHERE `+sqlshared.OlderShapeMatchStatsPredicate+`)`).Scan(&olderShape); err != nil {
		return fmt.Errorf("probing per-match statistics of an older shape: %w", err)
	}
	if olderShape {
		if _, err := d.db.ExecContext(ctx, sqlshared.DropOlderShapeMatchStatsSQL); err != nil {
			return fmt.Errorf("dropping per-match statistics of an older shape: %w", err)
		}
	}
	if crossing230 {
		if err := d.finishLargeLibraryWave(ctx); err != nil {
			return fmt.Errorf("refreshing the planner statistics: %w", err)
		}
	}

	if err := sqlite.RaiseReaderFloor(ctx, d.db); err != nil {
		return err
	}

	// The chain has ended at DatabaseVersion (or beyond it): every table the
	// application reads must be there now, whatever the file started as.
	if err := d.requireTables(requiredTables); err != nil {
		return err
	}

	// Check if the required metadata keys exist
	requiredKeys := []string{"database_version"}
	for _, key := range requiredKeys {
		var value string
		err = d.db.QueryRow(`SELECT value FROM metadata WHERE key=?`, key).Scan(&value)
		if err != nil {
			return err
		}
		if value == "" {
			return fmt.Errorf("required metadata key %s does not exist", key)
		}
	}
	return nil
}

// parseVersion and compareVersions are storage's, named here for the
// migration chain's many callers.
func parseVersion(v string) ([3]int, error) { return storage.ParseSchemaVersion(v) }

func compareVersions(a, b string) (int, error) { return storage.CompareSchemaVersions(a, b) }

// requiredTables are the tables the application reads on any database it
// opens, which the chain plus ensureAllTablesExist must have produced. It is
// a post-condition check: a name missing here is a bug in the migrations,
// reported by name rather than as a bare "no rows" from the lookup.
var requiredTables = []string{
	"position", "analysis", "comment", "metadata",
	"command_history", "filter_library", "search_history",
	"match", "game", "move", "move_analysis",
	"collection", "collection_position",
	"tournament",
}

// requireTables returns an error naming the first of names that is not a
// table of the open database.
func (d *Database) requireTables(names []string) error {
	for _, table := range names {
		var found string
		err := d.db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&found)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("required table %s does not exist", table)
		case err != nil:
			return fmt.Errorf("looking up required table %s: %w", table, err)
		}
	}
	return nil
}

// columnExists reports whether table has a column of that name, read from
// pragma_table_info — the same source EnsureSchema reads — rather than from
// the CREATE TABLE text or the driver's error message. Column names are
// case-insensitive in SQLite and are matched so here. A table that does not
// exist has no columns.
func (d *Database) columnExists(table, column string) (bool, error) {
	var n int
	if err := d.db.QueryRow(
		`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ? COLLATE NOCASE`, table, column).Scan(&n); err != nil {
		return false, fmt.Errorf("columns of %s: %w", table, err)
	}
	return n > 0, nil
}

// addColumn adds a column to table unless it is already there, which is what
// a re-run after an interrupted step looks like. definition is the column as
// an ALTER TABLE ... ADD COLUMN clause names it: `name TYPE [constraints]`.
// Presence is decided by columnExists, not by the error text, which the
// driver wraps unpredictably.
func (d *Database) addColumn(table, definition string) error {
	fields := strings.Fields(definition)
	if len(fields) == 0 {
		return fmt.Errorf("addColumn %s: empty column definition", table)
	}
	exists, err := d.columnExists(table, fields[0])
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if _, err := d.db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + definition); err != nil {
		return fmt.Errorf("adding column %s.%s: %w", table, fields[0], err)
	}
	return nil
}

// forEachRow runs query and hands every row to each, then reports the
// iteration error. The rows are closed before it returns, so a batch loop
// never holds a cursor open across iterations. Scan errors are each's
// business: the migrations skip an unreadable row rather than abort.
func (d *Database) forEachRow(query string, args []any, each func(*sql.Rows)) error {
	rows, err := d.db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		each(rows)
	}
	return rows.Err()
}

// CompareVersions orders two schema versions: -1, 0 or 1 as a is older than,
// equal to or newer than b. A reader that refuses a file says which way.
func CompareVersions(a, b string) (int, error) { return compareVersions(a, b) }
