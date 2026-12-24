package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// xgLevelsPendingKey marks, in metadata, a library whose XG levels the 2.68.0
// step has asked to be named again. Its value is the id of the last analysis
// read (0 before the first page), so an interrupted open resumes past the
// pages it wrote. Never exported (not in issuance.CarriedMetadataKeys).
const xgLevelsPendingKey = "xg_levels_repair_pending"

// xgLevelsPhase names the pass in the migration progress events.
const xgLevelsPhase = "xg_levels"

// migrate_2_67_0_to_2_68_0 owes the library the names XG gives its levels: a
// rollout was stored as its bare code "100", XG Roller+ as "XG Roller", XG
// Roller as "Book". The schema does not change. finishXGLevels renames after
// the chain, on the columns ensureAllTablesExist guarantees, what the stored
// analysis settles; "Book" stays, as only the source file tells the opening
// book from XG Roller. An .xg file journaled before the step is therefore
// decoded again when it is imported again.
func (d *Database) migrate_2_67_0_to_2_68_0(ctx context.Context) error {
	if _, err := d.db.ExecContext(ctx, `INSERT OR IGNORE INTO metadata (key, value) VALUES (?, '0')`, xgLevelsPendingKey); err != nil {
		return fmt.Errorf("marking the XG levels owed: %w", err)
	}
	present, err := d.columnExists("import_batch_file", "sha256")
	if err != nil || !present {
		return err
	}
	if _, err := d.db.ExecContext(ctx, `INSERT OR IGNORE INTO metadata (key, value)
		SELECT ?, CAST(COALESCE(MAX(id), 0) AS TEXT) FROM import_batch_file`, sqlshared.XGLevelsImportFloorKey); err != nil {
		return fmt.Errorf("marking the import journal: %w", err)
	}
	return nil
}

// finishXGLevels runs the pass the 2.68.0 step owes; one probe when nothing
// is owed. The reader floor is the pass's: raised with the first "XG Roller+"
// it writes.
func (d *Database) finishXGLevels(ctx context.Context) error {
	var mark string
	err := d.db.QueryRowContext(ctx, `SELECT value FROM metadata WHERE key = ?`, xgLevelsPendingKey).Scan(&mark)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("probing the XG levels owed: %w", err)
	}
	after, err := strconv.ParseInt(mark, 10, 64)
	if err != nil {
		after = 0 // an unreadable mark owes the whole pass
	}
	var maxID int64
	if err := d.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM analysis`).Scan(&maxID); err != nil {
		return fmt.Errorf("probing the analyses: %w", err)
	}
	changed := 0
	for {
		n, last, err := sqlite.RepairXGLevelsPage(ctx, d.db, after)
		if err != nil {
			return fmt.Errorf("naming the XG levels: %w", err)
		}
		changed += n
		if last == after {
			break
		}
		after = last
		if _, err := d.db.ExecContext(ctx, `UPDATE metadata SET value = ? WHERE key = ?`, strconv.FormatInt(last, 10), xgLevelsPendingKey); err != nil {
			return fmt.Errorf("recording the XG levels done: %w", err)
		}
		d.emitMigrationProgress(xgLevelsPhase, int(last), int(maxID))
	}
	if _, err := d.db.ExecContext(ctx, `DELETE FROM metadata WHERE key = ?`, xgLevelsPendingKey); err != nil {
		return fmt.Errorf("clearing the XG levels owed: %w", err)
	}
	if changed > 0 {
		slog.Info("named again the XG levels of the stored analyses", "analyses", changed)
	}
	return nil
}
