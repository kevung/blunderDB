package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"time"

	sqlitedriver "modernc.org/sqlite"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// execer is satisfied by both *sql.DB (autocommit) and *sql.Tx
// (transactional), so every store method is written once and works in either
// mode.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// binder provides the per-family accessors over an execer. Storage embeds
// it bound to a *sql.DB; txImpl embeds it bound to a stmtTx over a *sql.Tx.
type binder struct {
	db execer
	// probe remembers the handle's query_only answer; nil on a binder over a
	// transaction or a borrowed connection, which asks that connection.
	probe *writeProbe
	// stmts is nil on a binder over a transaction, where stmtTx prepares.
	stmts *poolStmts
	// cols is nil on a binder over a transaction, which asks each time.
	cols *columnProbe
	// bg is the library's background work, stopped by Close; nil on a
	// binder over a transaction.
	bg *sqlshared.Background
}

func (b binder) Positions() storage.PositionStore     { return &positionStore{b.db, b.shared(), b.stmts} }
func (b binder) Analyses() storage.AnalysisStore      { return &analysisStore{db: b.db, stmts: b.stmts} }
func (b binder) Matches() storage.MatchStore          { return &matchStore{b.db, b.cols} }
func (b binder) Comments() storage.CommentStore       { return &sqlshared.CommentStore{DB: b.shared()} }
func (b binder) Collections() storage.CollectionStore { return &collectionStore{b.db} }
func (b binder) Tournaments() storage.TournamentStore { return &tournamentStore{b.db, b.cols} }
func (b binder) Anki() storage.AnkiStore {
	return &ankiStore{&sqlshared.AnkiStore{DB: b.shared(), Positions: b.Positions()}}
}
func (b binder) Filters() storage.FilterStore  { return &sqlshared.FilterStore{DB: b.shared()} }
func (b binder) Session() storage.SessionStore { return &sqlshared.SessionStore{DB: b.shared()} }
func (b binder) Search() storage.SearchStore   { return &sqlshared.SearchStore{DB: b.shared()} }
func (b binder) SearchHistory() storage.SearchHistoryStore {
	return &sqlshared.SearchHistoryStore{DB: b.shared()}
}
func (b binder) Stats() storage.StatsStore { return &statsStore{&sqlshared.StatsStore{DB: b.shared()}} }
func (b binder) History() storage.CommandHistoryStore {
	return &sqlshared.CommandHistoryStore{DB: b.shared()}
}
func (b binder) Metadata() storage.MetadataStore { return &sqlshared.MetadataStore{DB: b.shared()} }
func (b binder) ImportBatches() storage.ImportBatchStore {
	return &sqlshared.ImportBatchStore{DB: b.shared()}
}
func (b binder) Trash() storage.TrashStore { return &sqlshared.TrashStore{DB: b.shared()} }
func (b binder) LibrarySettings() storage.LibrarySettingsStore {
	return &sqlshared.LibrarySettingsStore{DB: b.shared()}
}
func (b binder) Lessons() storage.LessonStore { return &sqlshared.LessonStore{DB: b.shared()} }
func (b binder) MatchEquityTables() storage.MatchEquityTableStore {
	return &sqlshared.MatchEquityTableStore{DB: b.shared()}
}
func (b binder) Rencontres() storage.RencontreStore {
	return &sqlshared.RencontreStore{DB: b.shared()}
}
func (b binder) Directions() storage.DirectionStore {
	return &sqlshared.DirectionStore{DB: b.shared()}
}
func (b binder) Transcriptions() storage.TranscriptionStore {
	return &sqlshared.TranscriptionStore{DB: b.shared()}
}
func (b binder) Duels() storage.DuelStore {
	return &sqlshared.DuelStore{DB: b.shared()}
}
func (b binder) Aliases() storage.AliasStore { return &sqlshared.AliasStore{DB: b.shared()} }
func (b binder) ChangeJournal() storage.ChangeJournalStore {
	return &sqlshared.ChangeJournalStore{DB: b.shared()}
}
func (b binder) AnkiStates() storage.AnkiStateStore {
	return &sqlshared.AnkiStateStore{DB: b.shared()}
}
func (b binder) ObjectUUIDs() storage.ObjectUUIDStore {
	return &sqlshared.ObjectUUIDStore{DB: b.shared()}
}
func (b binder) PositionDerivations() storage.DerivationStore {
	return &sqlshared.DerivationStore{DB: b.shared()}
}
func (b binder) PositionDrawings() storage.DrawingStore {
	return &sqlshared.DrawingStore{DB: b.shared()}
}
func (b binder) PositionSourceViews() storage.SourceViewStore {
	return &sqlshared.SourceViewStore{DB: b.shared()}
}
func (b binder) MoveVerifications() storage.MoveVerificationStore {
	return &sqlshared.MoveVerificationStore{DB: b.shared()}
}
func (b binder) PositionListFields() storage.ListFieldsStore {
	return &sqlshared.ListFieldsStore{DB: b.shared()}
}
func (b binder) PublicIDs() storage.PublicIDStore {
	return &sqlshared.PublicIDStore{DB: b.shared()}
}
func (b binder) Training() storage.TrainingStore {
	return &sqlshared.TrainingStore{DB: b.shared()}
}

// withTx runs fn atomically over db. When db is a *sql.DB it opens a
// transaction on one pooled connection and commits (or rolls back) around fn;
// when db is already a transaction — the store is reached through a caller's
// transaction — fn runs directly and that outer transaction provides
// atomicity.
//
// The transaction takes the write lock at BEGIN (BEGIN IMMEDIATE): every
// caller writes, and a deferred transaction that reads and then writes
// cannot wait for the lock when another writer committed since its read
// began — SQLite fails it with SQLITE_BUSY at once, busy_timeout
// notwithstanding. Taken at BEGIN, the lock is waited for like any write.
// database/sql's BeginTx has no IMMEDIATE, hence the statements.
func withTx(ctx context.Context, db execer, fn func(execer) error) error {
	sqlDB, ok := db.(*sql.DB)
	if !ok {
		return fn(db)
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return busyErr(err)
	}
	// COMMIT and ROLLBACK run even when ctx is cancelled: the write lock must
	// not outlive the call that took it.
	end := context.WithoutCancel(ctx)
	rollback := func() {
		if _, err := conn.ExecContext(end, "ROLLBACK"); err != nil && !strings.Contains(err.Error(), "no transaction is active") {
			// A connection whose transaction could not end must not go
			// back to the pool still inside it.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}
	if err := fn(conn); err != nil {
		rollback()
		return busyErr(err)
	}
	if _, err := conn.ExecContext(end, "COMMIT"); err != nil {
		rollback()
		return busyErr(err)
	}
	return nil
}

// withDeferredTx is withTx with a deferred BEGIN, for a transaction that may
// only read: it takes the write lock only at its first write, and then
// cannot wait for it (see withTx).
func withDeferredTx(ctx context.Context, db execer, fn func(execer) error) error {
	sqlDB, ok := db.(*sql.DB)
	if !ok {
		return fn(db)
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return busyErr(err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return busyErr(err)
	}
	return busyErr(tx.Commit())
}

// busyErr marks a write lost to another writer as storage.ErrBusy: nothing
// was written and the caller may retry, which a daemon client is told.
func busyErr(err error) error {
	if err == nil || !isBusyErr(err) || errors.Is(err, storage.ErrBusy) {
		return err
	}
	return fmt.Errorf("%w: %w", storage.ErrBusy, err)
}

// queryInt64s runs a single-column query and returns every value, with the
// cursor closed before it returns. Most stores read a list of ids and then
// write on the same connection: the cursor has to be gone by then, and a
// defer in the caller would keep it open across those writes.
func queryInt64s(ctx context.Context, db execer, query string, args ...any) ([]int64, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// sqliteBusyCode is SQLite's SQLITE_BUSY result code (the writer lock could
// not be acquired within busy_timeout). https://www.sqlite.org/rescode.html#busy
const sqliteBusyCode = 5

// isBusyErr reports whether err is (or wraps) a SQLITE_BUSY error from the
// modernc.org/sqlite driver.
func isBusyErr(err error) bool {
	var sqliteErr *sqlitedriver.Error
	// The driver reports extended codes: SQLITE_BUSY_SNAPSHOT (517), a
	// deferred transaction whose snapshot another writer outdated, is busy
	// too.
	return errors.As(err, &sqliteErr) && sqliteErr.Code()&0xff == sqliteBusyCode
}

// busyRetryAttempts bounds retryOnBusy: enough to ride out a burst of
// contending writers without turning a real deadlock or a stuck lock into a
// long hang.
const busyRetryAttempts = 5

// busyBackoff is a short, bounded exponential backoff between busy retries:
// 10ms, 20ms, 40ms, 80ms, capped at 160ms.
func busyBackoff(attempt int) time.Duration {
	d := 10 * time.Millisecond << attempt
	if d > 160*time.Millisecond {
		d = 160 * time.Millisecond
	}
	return d
}

// retryOnBusy runs fn, retrying up to busyRetryAttempts times with
// busyBackoff between attempts whenever fn fails with SQLITE_BUSY, which a
// burst of concurrent writers can still produce past busy_timeout (more often
// on Windows). fn must be idempotent: retryOnBusy has no transaction to roll
// back.
func retryOnBusy(fn func() error) error {
	var err error
	for attempt := 0; attempt < busyRetryAttempts; attempt++ {
		err = fn()
		if err == nil || !isBusyErr(err) {
			return err
		}
		time.Sleep(busyBackoff(attempt))
	}
	return err
}

// forEachIn runs `prefix (?,?,…) suffix` over ids in chunks that stay under
// SQLite's parameter limit (32766 by default — a real selection runs to tens
// of thousands of positions) and hands every row to scan. The chunk size
// leaves room for the arguments a caller's prefix may carry.
func forEachIn(ctx context.Context, db execer, ids []int64, prefix, suffix string, scan func(*sql.Rows) error) error {
	const chunk = 900
	for start := 0; start < len(ids); start += chunk {
		batch := ids[start:min(start+chunk, len(ids))]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
		args := make([]any, len(batch))
		for i, id := range batch {
			args[i] = id
		}
		if err := func() error {
			rows, err := db.QueryContext(ctx, prefix+`(`+placeholders+`)`+suffix, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				if err := scan(rows); err != nil {
					return err
				}
			}
			return rows.Err()
		}(); err != nil {
			return err
		}
	}
	return nil
}
