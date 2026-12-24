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

// cubelessPendingKey marks, in metadata, a library whose stored cubeless
// equities the 2.69.0 step has asked to be repaired. Its value is the id of the
// last analysis read (0 before the first page), so an interrupted open resumes
// past the pages it wrote. Never exported (not in issuance.CarriedMetadataKeys).
const cubelessPendingKey = "cubeless_repair_pending"

// cubelessPhase names the pass in the migration progress events.
const cubelessPhase = "cubeless"

// migrate_2_68_0_to_2_69_0 owes the library the cubeless equities of its cube
// analyses: gammonNet and Grebe left them at zero, an XG file's answer to a
// double kept them on the doubler's side, and an XG or gnubg file's double was
// given the no-double one or twice it. The schema does not change.
// finishCubeless writes, after the chain, on the columns ensureAllTablesExist
// guarantees, what the stored chances settle. XG evaluates the double by itself
// and BGBlitz values a match with its own table, which only the file tells: an
// .xg or .bgf file journaled before the step is decoded again when it is
// imported again.
func (d *Database) migrate_2_68_0_to_2_69_0(ctx context.Context) error {
	if _, err := d.db.ExecContext(ctx, `INSERT OR IGNORE INTO metadata (key, value) VALUES (?, '0')`, cubelessPendingKey); err != nil {
		return fmt.Errorf("marking the cubeless equities owed: %w", err)
	}
	present, err := d.columnExists("import_batch_file", "sha256")
	if err != nil || !present {
		return err
	}
	if _, err := d.db.ExecContext(ctx, `INSERT OR IGNORE INTO metadata (key, value)
		SELECT ?, CAST(COALESCE(MAX(id), 0) AS TEXT) FROM import_batch_file`, sqlshared.CubelessImportFloorKey); err != nil {
		return fmt.Errorf("marking the import journal: %w", err)
	}
	return nil
}

// finishCubeless runs the pass the 2.69.0 step owes; one probe when nothing is
// owed. The reader floor is the pass's: raised with the first analysis it writes.
func (d *Database) finishCubeless(ctx context.Context) error {
	var mark string
	err := d.db.QueryRowContext(ctx, `SELECT value FROM metadata WHERE key = ?`, cubelessPendingKey).Scan(&mark)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("probing the cubeless equities owed: %w", err)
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
		n, last, err := sqlite.RepairCubelessPage(ctx, d.db, after)
		if err != nil {
			return fmt.Errorf("repairing the cubeless equities: %w", err)
		}
		changed += n
		if last == after {
			break
		}
		after = last
		if _, err := d.db.ExecContext(ctx, `UPDATE metadata SET value = ? WHERE key = ?`, strconv.FormatInt(last, 10), cubelessPendingKey); err != nil {
			return fmt.Errorf("recording the cubeless equities done: %w", err)
		}
		d.emitMigrationProgress(cubelessPhase, int(last), int(maxID))
	}
	if _, err := d.db.ExecContext(ctx, `DELETE FROM metadata WHERE key = ?`, cubelessPendingKey); err != nil {
		return fmt.Errorf("clearing the cubeless equities owed: %w", err)
	}
	if changed > 0 {
		slog.Info("repaired the cubeless equities of the stored analyses", "analyses", changed)
	}
	return nil
}
