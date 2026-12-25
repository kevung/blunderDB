package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/document"

	_ "modernc.org/sqlite"

	"github.com/kevung/blunderdb/pkg/blunderdb/direction/service"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/duel"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite/filelock"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

type Database struct {
	db                *sql.DB
	mu                sync.RWMutex                        // RWMutex allows concurrent reads
	exportMu          sync.Mutex                          // one export at a time: an incremental one writes its cursor under the read lock
	cancelMu          sync.Mutex                          // guards importCancel, gate (held briefly; taken after mu, never before)
	importCancel      context.CancelFunc                  // cancels the in-flight import/migration; nil when idle
	openCancel        *context.CancelFunc                 // cancels the in-flight OpenDatabase from its first line; nil when idle
	searchCancels     map[int]context.CancelFunc          // in-flight searches, guarded by cancelMu
	searchSeq         int                                 // key of the next entry of searchCancels
	gate              *jobGate                            // the library's job slot, shared with borrowed handles; guarded by cancelMu
	borrowed          bool                                // lent by Borrow: Close lets the library go without closing it
	watchWrites       bool                                // the pool is opened watched (WatchWrittenElsewhere); guarded by mu
	exchanging        bool                                // an Exchange is moving the library; guarded by cancelMu
	replacing         bool                                // an Open or Setup is taking another file; guarded by cancelMu
	holds             map[int64]time.Time                 // the writes holding the library (HoldLibrary); guarded by cancelMu
	holdSeq           int64                               // ticket of the last hold; guarded by cancelMu
	migrationProgress func(phase string, done, total int) // optional progress callback (GUI only)
	// convertBatchSize overrides convertBatch, so that a test library of a
	// few hundred rows still spans several transactions of a table pass.
	convertBatchSize int64
	// afterActionColumnDrop, nil outside tests, runs between the DROP and
	// the RENAME of a 2.31 action-column swap, so a test can cut there.
	afterActionColumnDrop func() error
	store                 storage.Storage // the library behind the contract, wraps db
	// importBatchID stamps every match the in-flight import writes, 0 when none
	// runs. One at a time, like importCancel.
	importBatchID int64
	// skipDuplicates makes an exact duplicate a plain skip again, without
	// offering its deeper analyses to the stored positions.
	skipDuplicates atomic.Bool
	// importBatchCounts accumulates what only the writing path sees; the caller
	// that opened the batch adds the unreadable files when it finishes it.
	importBatchCounts domain.ImportReport
	// importJournal is the journal of a resumed batch (ResumeImportBatch),
	// nil for a fresh one.
	importJournal *ingest.Journal
	// positionsSinceStats counts the positions imports have written since the
	// planner statistics were last refreshed (RefreshSearchStatistics).
	positionsSinceStats int
	// pendingPhaseBackfill is raised by the 2.19.0 migration step and cleared
	// by runMigrationChain once EnsureSchema has added position.game_phase.
	// A migration step cannot write a column the schema pass has not created
	// yet, and the phase backfill is the only 2.19.0 change that writes at all.
	pendingPhaseBackfill bool
	// pendingAnkiCardKinds is the same deferral for the 2.23.0 step, whose
	// repair also rebuilds anki_card: ALTER TABLE relaxes no constraint.
	pendingAnkiCardKinds bool
	lock                 *filelock.Lock // single-writer advisory lock on the open file (nil for :memory:/read-only)
	// beforeSwapRename, when set by a test, runs inside the swap gate just
	// before vacuumBySwap renames the copy over the file.
	beforeSwapRename func()
	// openPath is the file open now, read without mu by IsOpenDatabase:
	// a watch loop asks it while an import holds the lock.
	openPath      atomic.Pointer[string]
	readOnly      bool   // opened read-only because another instance holds the write lock
	commentAuthor string // who signs the comments written here (SetCommentAuthor); guarded by mu
	// transcriptSvc is the transcription service over this handle's store
	// (db_transcription.go), holding the open drafts' sessions; transcriptMu
	// guards the pointer.
	transcriptMu  sync.Mutex
	transcriptSvc *transcription.Service
	// transcriptOn is the store transcriptSvc was made on: a service left on
	// a store that has since been replaced is dropped, not used.
	transcriptOn storage.Storage
	// ranking is the ranking of a typed roll's plays under way, which the next
	// gesture ends.
	ranking latest
	// duelSvc is the Arbiter over this handle's store (db_duel.go); duelMu
	// guards the pointer and duelBoard.
	duelMu  sync.Mutex
	duelSvc *duel.Service
	// duelOn is the store duelSvc was made on, as transcriptOn.
	duelOn duel.Store
	// duelBoard is the Duel the desktop shows at the board, 0 for none: the
	// one it suspends when it leaves it. Other open Duels of the library
	// belong to whoever opened them — a daemon, a CLI — and are left running.
	duelBoard int64
	// duelScratch holds, in memory only, the Duel played while no library is
	// open: made on its first Duel, dropped with the Service, never written
	// to any file. Guarded by duelMu.
	duelScratch *duel.Memory
	// directionMem is what the direction service keeps between calls: the clock forecasts and
	// the page catalogue. Per Database, so two open databases never share one language.
	directionMem service.Memory
	// generation counts the files this handle has opened, created or closed;
	// guarded by mu. A background job remembers it at its start and writes
	// nothing once it has moved: its positions belong to the previous file.
	generation uint64

	// storeEpoch counts the Storage values rebuildStore has made; guarded by mu.
	// It moves on every open and also on a vacuum that swaps the file under the
	// same path, which leaves generation alone so the running jobs keep writing
	// but closes the connection the previous Storage borrowed.
	storeEpoch uint64
	// beforeSwitch runs before Open, Setup and Close take mu, so the GUI can
	// stop and wait for the jobs writing the file about to go away (they need
	// mu to finish their last write). Guarded by switchMu.
	switchMu     sync.Mutex
	beforeSwitch func()
	// openGuard refuses a file before Open or Setup touches anything; the
	// desktop refuses there a file another library group holds. Guarded by
	// switchMu.
	openGuard func(path string) error
	// path is the file open here, "" when none; guarded by mu. The desktop
	// refuses to open one file in two library groups by it (OpenPath).
	path string
	// opening numbers the open that brought the file here, across the process;
	// guarded by mu. It travels with the library (Exchange, Borrow), so it tells
	// it from a file created again at the same path (Opening).
	opening uint64
	// recount is the background blunder recount (blunder_recount.go).
	recount blunderRecount
	// statsFill is the background match_stats fill (match_stats_fill.go).
	statsFill matchStatsFill
	// tracker lists the durable work the desktop calls directly on this
	// handle (task_tracker.go); nil outside the desktop.
	tracker atomic.Pointer[TaskTracker]
	// documentProgress receives the progress of AnalyzeDocument (the desktop
	// emits it as an event); see SetDocumentProgress.
	documentProgress atomic.Pointer[func(document.Progress)]
	// documentLive receives the live Relevés of AnalyzeDocument, as JSON
	// text (the desktop emits each as an event); see SetDocumentLive.
	documentLive atomic.Pointer[func(string)]
}

// ErrDatabaseChanged refuses a background job's write once another database
// has been opened (or this one closed) since the job started.
var ErrDatabaseChanged = errors.New("the open database changed while the job ran")

// SetBeforeSwitch registers fn, run before every OpenDatabase, SetupDatabase
// and Close; nil clears it. The GUI stops its batches there.
func (d *Database) SetBeforeSwitch(fn func()) {
	d.switchMu.Lock()
	defer d.switchMu.Unlock()
	d.beforeSwitch = fn
}

// SetOpenGuard registers fn on d, asked before every OpenDatabase and
// SetupDatabase: an error refuses the file and leaves the open one in place.
// nil clears it. A function, not a method, so the Wails binding of *Database
// does not grow: the webview must not be able to clear the guard.
func SetOpenGuard(d *Database, fn func(path string) error) {
	d.switchMu.Lock()
	defer d.switchMu.Unlock()
	d.openGuard = fn
}

func (d *Database) guardOpen(path string) error {
	d.switchMu.Lock()
	fn := d.openGuard
	d.switchMu.Unlock()
	if fn == nil {
		return nil
	}
	return fn(path)
}

// switchFile runs the beforeSwitch hook; the caller then takes mu and calls
// bumpGeneration.
func (d *Database) switchFile() {
	d.switchMu.Lock()
	fn := d.beforeSwitch
	d.switchMu.Unlock()
	if fn != nil {
		fn()
	}
}

// bumpGeneration marks the file about to change; the caller holds mu.
func (d *Database) bumpGeneration() {
	d.generation++
	d.cancelBlunderRecount()
	d.cancelMatchStatsFill(false)
}

// currentGeneration is the generation a background job remembers at its start.
func (d *Database) currentGeneration() uint64 {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.generation
}

// ErrHeldByAnotherInstance refuses a library another blunderDB process holds
// for writing while its schema is not the one this binary reads: that other
// instance, older or newer, is the only one allowed to migrate it, and a
// read-only open cannot read it with today's queries. Closing it lets this
// one open the library for writing.
var ErrHeldByAnotherInstance = errors.New("another blunderDB instance holds this database")

// acquireFileLock takes the single-writer advisory lock before a file-backed
// database is opened. If another instance holds it, d.readOnly is set and the
// caller must open read-only (ADR-0004: never read-write twice). A lock
// infrastructure failure is NON-fatal — the open proceeds unguarded.
// :memory: and the empty path are never locked.
func (d *Database) acquireFileLock(path string) {
	d.releaseFileLock()
	d.readOnly = false
	if path == "" || path == ":memory:" {
		return
	}
	d.openPath.Store(&path)
	lock, ok, err := filelock.TryExclusive(filelock.LockPath(path))
	if err != nil {
		slog.Warn("single-instance lock unavailable; opening without it", "path", path, "err", err)
		return
	}
	if !ok {
		slog.Info("database already open in another instance; opening read-only", "path", path)
		d.readOnly = true
		return
	}
	d.lock = lock
}

// IsOpenDatabase reports whether path names the file this Database has
// open, whatever the spelling — relative, through a symbolic link, a hard
// link. Merging a library into itself is never meant: a watched folder that
// holds the open library must not offer it back.
func (d *Database) IsOpenDatabase(path string) bool {
	open := d.openPath.Load()
	if open == nil || path == "" {
		return false
	}
	a, errA := os.Stat(*open)
	b, errB := os.Stat(path)
	if errA == nil && errB == nil {
		return os.SameFile(a, b)
	}
	return canonicalPath(*open) == canonicalPath(path)
}

func canonicalPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return filepath.Clean(p)
}

// releaseFileLock drops the single-writer lock if held.
func (d *Database) releaseFileLock() {
	d.openPath.Store(nil)
	if d.lock != nil {
		if err := d.lock.Release(); err != nil {
			slog.Warn("releasing single-instance lock failed", "err", err)
		}
		d.lock = nil
	}
}

// IsReadOnly reports whether the current database was opened read-only because
// another instance holds the write lock. The GUI surfaces this as a notice.
func (d *Database) IsReadOnly() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.readOnly
}

// beginCancellableImport creates a fresh cancellable context for an import or
// migration and registers its cancel func so CancelImport can abort it from
// another goroutine (e.g. the Wails frontend) while the operation holds d.mu.
// cancelMu — never d.mu — guards the registration, so CancelImport never blocks
// on the running import. The returned done func must be deferred: it clears the
// registration and releases the context's resources.
func (d *Database) beginCancellableImport() (context.Context, func()) {
	return d.beginCancellableImportFrom(context.Background())
}

// beginCancellableImportFrom is beginCancellableImport under parent: the
// migration of an open inherits the open's own cancellation.
func (d *Database) beginCancellableImportFrom(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	d.cancelMu.Lock()
	if d.exchanging {
		// The handle is about to carry another file: the import must not
		// start on one library and write into the next.
		d.cancelMu.Unlock()
		cancel()
		return ctx, func() {}
	}
	g := d.gateLocked()
	g.mu.Lock()
	if g.job != nil && g.job.name == JobVacuum {
		// The file is being replaced: nothing written now would survive.
		g.mu.Unlock()
		d.cancelMu.Unlock()
		cancel()
		return ctx, func() {}
	}
	g.imports++
	g.mu.Unlock()
	d.importCancel = cancel
	d.cancelMu.Unlock()
	return ctx, func() {
		g.mu.Lock()
		g.imports--
		g.mu.Unlock()
		d.cancelMu.Lock()
		d.importCancel = nil
		d.cancelMu.Unlock()
		cancel()
	}
}

// CancelImport aborts any in-flight import, migration or open started through
// the Database wrapper. It is bound to the Wails frontend. No-op when idle.
func (d *Database) CancelImport() {
	d.cancelMu.Lock()
	cancels := []context.CancelFunc{d.importCancel}
	if d.openCancel != nil {
		cancels = append(cancels, *d.openCancel)
	}
	d.cancelMu.Unlock()
	for _, cancel := range cancels {
		if cancel != nil {
			cancel()
		}
	}
}

// beginOpen makes an open cancellable from its first line: the migration
// context is only created once the file is locked and its pool is up, and a
// cancel arriving before must still stop the open.
func (d *Database) beginOpen(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	slot := &cancel
	d.cancelMu.Lock()
	d.openCancel = slot
	d.cancelMu.Unlock()
	return ctx, func() {
		// A later open may have taken the slot: only this open's own is cleared.
		d.cancelMu.Lock()
		if d.openCancel == slot {
			d.openCancel = nil
		}
		d.cancelMu.Unlock()
		cancel()
	}
}

// beginSearch gives a window, the count or a rank of the browsed search a
// context that CancelSearch can cancel from another goroutine, while it holds
// d.mu. A page of ids and its count run side by side, so every such call in
// flight is registered, not only the last.
// The returned done func must be deferred.
func (d *Database) beginSearch() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	d.cancelMu.Lock()
	if d.searchCancels == nil {
		d.searchCancels = map[int]context.CancelFunc{}
	}
	key := d.searchSeq
	d.searchSeq++
	d.searchCancels[key] = cancel
	d.cancelMu.Unlock()
	return ctx, func() {
		d.cancelMu.Lock()
		delete(d.searchCancels, key)
		d.cancelMu.Unlock()
		cancel()
	}
}

// CancelSearch aborts the browsed search in flight — SearchPositionIDs,
// CountPositionsByFilters, IndexOfPositionByFilters — each returning an error
// wrapping context.Canceled. A whole id list (LoadPositionIDsByFilters) runs
// on: it serves a deck or a session, not the list Escape or a new search
// replaces. It is bound to the Wails frontend. No-op when idle.
func (d *Database) CancelSearch() {
	d.cancelMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(d.searchCancels))
	for _, cancel := range d.searchCancels {
		cancels = append(cancels, cancel)
	}
	d.cancelMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

// rebuildStore (re)creates the SQLite Storage that wraps the current *sql.DB.
// It must be called after SetupDatabase/OpenDatabase replace d.db. The Storage
// borrows the handle (sqlite.New): d.db stays owned by this Database.
func (d *Database) rebuildStore() {
	d.store = sqlite.New(d.db)
	d.storeEpoch++
}

func NewDatabase() *Database {
	return &Database{}
}

// conn returns the underlying *sql.DB handle, nil before Setup/Open.
// Unexported on purpose: *Database is bound wholesale to Wails, so an exported
// method would hand the raw handle to the frontend. Outside callers use RawConn.
func (d *Database) conn() *sql.DB {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.db
}

// RawConn returns d's underlying *sql.DB handle for maintenance scripts and
// tests. A function, not a method, so the Wails binding
// never exposes it. Never call it from GUI-reachable code; add a named method.
func RawConn(d *Database) *sql.DB {
	return d.conn()
}

// Checkpoint truncates the WAL into the main file (wal_checkpoint(TRUNCATE)),
// keeping it bounded during a long batch import. Best-effort: a checkpoint
// blocked by a reader is no reason to fail the import, so the caller logs the
// error.
func (d *Database) Checkpoint() error {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.db == nil {
		return nil
	}
	_, err := d.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// closeHandle stops the store's background work, then closes the handle: a
// read left running would keep the file open past the close.
func (d *Database) closeHandle() error {
	if d.store != nil {
		_ = d.store.Close()
	}
	return d.db.Close()
}

// Close closes the underlying connection and clears it. It is safe to call
// when the connection is already nil or closed.
func (d *Database) Close() error {
	if d.borrowed {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.bumpGeneration()
		d.db, d.store, d.path = nil, nil, ""
		return nil
	}
	d.switchFile()
	d.forgetTranscriptSessions()
	d.forgetDuels()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.bumpGeneration()
	d.path = ""
	d.releaseFileLock()
	wasReadOnly := d.readOnly
	d.readOnly = false
	if d.db == nil {
		return nil
	}
	// PRAGMA optimize before closing, as storage/sqlite's Close does (this
	// wrapper owns its own *sql.DB). Skipped read-only: query_only rejects the
	// write ANALYZE may attempt.
	if !wasReadOnly {
		_, _ = d.db.Exec(`PRAGMA optimize`)
	}
	err := d.closeHandle()
	d.db = nil
	return err
}

func (d *Database) SetupDatabase(path string) error {
	return d.setup(path, false)
}

// RecreateDatabase erases the file at path, if any, and sets a new library up
// there. The file is erased after the refusals of a Setup (a write holding the
// library, HoldLibrary) and once the handle has let the previous library go,
// so that a write never lands in an erased file and a library recreated under
// its own path is never taken for the one erased.
func (d *Database) RecreateDatabase(path string) error {
	if ext := strings.ToLower(filepath.Ext(path)); (ext != ".db" && ext != ".dbx") || !filepath.IsAbs(path) {
		return fmt.Errorf("recreate %q: only an absolute .db or .dbx path", path)
	}
	return d.setup(path, true)
}

func (d *Database) setup(path string, erase bool) (err error) {
	if err := d.guardOpen(path); err != nil {
		return err
	}
	if err := d.beginReplace(); err != nil {
		return err
	}
	defer d.endReplace()
	d.switchFile()
	d.forgetTranscriptSessions()
	d.forgetDuels()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.bumpGeneration()
	d.path = ""

	// Close the currently opened database, if any. Best-effort: the handle is
	// replaced below regardless, but a failure deserves a log line.
	if d.db != nil {
		if err := d.closeHandle(); err != nil {
			slog.Warn("closing the previously open database failed", "err", err)
		}
		// Closed: never left behind for a caller to reach ("sql: database is closed").
		d.db = nil
	}

	// On any error below, roll back to a clean "never opened" state: a leaked
	// lock or handle would wedge every later Setup/Open, and a path left in
	// openPath would claim a library still open. Named return, so each
	// `return err` is covered, the refusals of the lock and the erasure too.
	defer func() {
		if err != nil {
			if d.db != nil {
				_ = d.closeHandle()
				d.db = nil
			}
			d.releaseFileLock()
			return
		}
		d.path, d.opening = path, openings.Add(1)
	}()

	// Creating/erasing a database requires the write lock. If another instance
	// holds it we cannot wipe the file underneath it — refuse rather than open
	// read-only (there is nothing to create read-only).
	d.acquireFileLock(path)
	if d.readOnly {
		d.readOnly = false
		return fmt.Errorf("database %q is open in another instance; close it before creating/replacing it", path)
	}
	// Erased only once its write lock is ours: never under another instance.
	if erase {
		// The journal files go too: a WAL left beside the new file would be replayed into it.
		for _, f := range []string{path, path + "-wal", path + "-shm"} {
			if err = os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("recreate %q: erasing %s: %w", path, filepath.Base(f), err)
			}
		}
		err = nil
	}

	// The PRAGMAs (foreign_keys=ON, busy_timeout, WAL, …) travel in the DSN
	// so the driver replays them on EVERY pooled connection. A PRAGMA run
	// after sql.Open configures only the one connection it lands on; with a
	// pool the others ran with foreign_keys=OFF and DeleteMatch skipped ON
	// DELETE CASCADE, leaving orphans.
	d.db, err = d.openPool(path)
	if err != nil {
		return err
	}

	// Size the connection pool. Critical for ":memory:": each pooled
	// connection is a SEPARATE empty in-memory database, so concurrent reads
	// (RWMutex allows multiple readers) would otherwise hit a fresh connection
	// with no schema -> "no such table". ConfigurePool pins ":memory:" to a
	// single connection; file-backed DBs are allowed to grow.
	sqlite.ConfigurePool(d.db, path)

	// Erase any content in the database
	_, err = d.db.Exec(`
		PRAGMA writable_schema = 1;
		DELETE FROM sqlite_master WHERE type IN ('table', 'index', 'trigger');
		PRAGMA writable_schema = 0;
		VACUUM;
		PRAGMA INTEGRITY_CHECK;
	`)
	if err != nil {
		return err
	}

	// The schema itself lives in one place, storage/sqlite's Bootstrap
	// (schema_sqlite.go): the DDL and the database_version row it writes are
	// exactly what the headless daemon bootstraps, so a database created here
	// (GUI "new database", CLI create, :memory:) cannot drift from one
	// created by sqlite.Open. schema_parity_test.go holds the two to it.
	if err = sqlite.Bootstrap(context.Background(), d.db); err != nil {
		return err
	}

	d.rebuildStore()
	return nil
}

// OpenDatabase opens path on d, migrating it to the current schema. It is
// OpenDatabaseContext without a caller's context; CancelImport stops it.
func (d *Database) OpenDatabase(path string) error {
	return OpenDatabaseContext(d, context.Background(), path, nil)
}

// OpenDatabaseContext is OpenDatabase stopped by ctx as well as by
// CancelImport, with progress, when non-nil, reporting the migration in place
// of the handle's own callback (SetMigrationProgress) for this open only. A
// function, not a method: Wails binds every method of the bound handle, and a
// context does not cross the bridge.
func OpenDatabaseContext(d *Database, ctx context.Context, path string, progress func(phase string, done, total int)) error {
	return d.openDatabase(ctx, path, progress)
}

func (d *Database) openDatabase(ctx context.Context, path string, progress func(phase string, done, total int)) (err error) {
	ctx, openDone := d.beginOpen(ctx)
	defer openDone()
	if err := d.guardOpen(path); err != nil {
		return err
	}
	if err := d.beginReplace(); err != nil {
		return err
	}
	defer d.endReplace()
	d.switchFile()
	d.forgetTranscriptSessions()
	d.forgetDuels()
	d.mu.Lock()
	defer d.mu.Unlock()
	if progress != nil {
		// Under mu, which the migration reads it under: set and restored
		// before any other caller of the handle can see it.
		prev := d.migrationProgress
		d.migrationProgress = progress
		defer func() { d.migrationProgress = prev }()
	}
	d.bumpGeneration()
	d.path = ""

	// Close the currently opened database, if any. Best-effort: the handle is
	// replaced below regardless, but a failure deserves a log line.
	if d.db != nil {
		if err := d.closeHandle(); err != nil {
			slog.Warn("closing the previously open database failed", "err", err)
		}
		// Closed: never left behind for a caller to reach ("sql: database is closed").
		d.db = nil
	}

	// Take the single-writer lock first; if another instance holds it, open
	// read-only rather than race a second writer (ADR-0004).
	d.acquireFileLock(path)
	// Held until this open returns: by then its connections exist, and a
	// swap elsewhere sees them (their -wal) instead of renaming a file
	// they would keep reading and writing as an unlinked inode.
	defer filelock.EnterSwapGate(path)()

	// On any error below, release the lock and handle so a later Setup/Open is
	// not wedged. Named return covers each `return err`; a no-op when the
	// read-only branch already cleaned up.
	defer func() {
		if err != nil {
			if d.db != nil {
				_ = d.closeHandle()
				d.db = nil
			}
			d.releaseFileLock()
			return
		}
		d.path, d.opening = path, openings.Add(1)
		if path != ":memory:" {
			sweepMergeOrphans(filepath.Dir(path))
		}
	}()

	// The PRAGMAs (foreign_keys=ON, busy_timeout, WAL, …) travel in the DSN
	// so the driver replays them on EVERY pooled connection. A PRAGMA run
	// after sql.Open configures only the one connection it lands on; with a
	// pool the others ran with foreign_keys=OFF and DeleteMatch skipped ON
	// DELETE CASCADE, leaving orphans.
	d.db, err = d.openPool(path)
	if err != nil {
		return err
	}

	// Size the connection pool. Critical for ":memory:": each pooled
	// connection is a SEPARATE empty in-memory database, so concurrent reads
	// (RWMutex allows multiple readers) would otherwise hit a fresh connection
	// with no schema -> "no such table". ConfigurePool pins ":memory:" to a
	// single connection; file-backed DBs are allowed to grow.
	sqlite.ConfigurePool(d.db, path)

	// Read-only fallback: one connection, so the per-connection query_only
	// blocks every write. Migration and ANALYZE are left to the writer instance
	// holding the lock, which already brought the schema current.
	if d.readOnly {
		d.db.SetMaxOpenConns(1)
		if _, err = d.db.Exec(`PRAGMA query_only = ON`); err != nil {
			return fmt.Errorf("cannot open database read-only: %w", err)
		}
		// The writer may be an older blunderDB that never migrated the file:
		// this instance cannot migrate it without writing (ADR-0007), and
		// reading an older schema with today's queries would fail table by
		// table, so it refuses up front.
		var onDisk string
		if err = d.db.QueryRow(`SELECT value FROM metadata WHERE key = 'database_version'`).Scan(&onDisk); err != nil {
			return fmt.Errorf("cannot open database read-only: reading its version: %w", err)
		}
		if err = sqlite.CheckReaderFloor(ctx, d.db); err != nil {
			return err
		}
		if cmp, cerr := compareVersions(onDisk, DatabaseVersion); cerr != nil || cmp != 0 {
			return fmt.Errorf("%w for writing and its schema is %s, this blunderDB reads %s; "+
				"close the other blunderDB so this one can open and migrate it", ErrHeldByAnotherInstance, onDisk, DatabaseVersion)
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		d.rebuildStore()
		return nil
	}

	migCtx, migDone := d.beginCancellableImportFrom(ctx)
	defer migDone()
	// A cancel that came before the migration context existed is carried by
	// ctx: the open fails rather than going on as if nothing was asked.
	if err = migCtx.Err(); err != nil {
		return err
	}
	if err := d.runMigrationChain(migCtx); err != nil {
		return err
	}

	d.ensureSearchStats()

	d.rebuildStore()
	return nil
}

// ensureSearchStats runs a one-time ANALYZE when sqlite_stat1 is absent or
// empty. Without stats SQLite plans a non-selective search filter as an index
// scan plus a TEMP B-TREE sort instead of a primary-key scan (~4x slower).
// The stats persist in the file. Non-fatal.
func (d *Database) ensureSearchStats() {
	if d.db == nil {
		return
	}
	var n int
	// Errors (e.g. sqlite_stat1 does not exist yet) count as "no stats".
	if err := d.db.QueryRow(`SELECT count(*) FROM sqlite_stat1`).Scan(&n); err == nil && n > 0 {
		return
	}
	if _, err := d.db.Exec(`ANALYZE`); err != nil {
		slog.Warn("ANALYZE for search statistics failed", "err", err)
	}
}

// statsRefreshMinPositions is how many imported positions it takes before
// RefreshSearchStatistics touches the planner statistics. A batch of a file
// or two barely moves the row-count ratios the planner reads; the count
// carries over from batch to batch, so small batches still add up to a
// refresh.
const statsRefreshMinPositions = 1000

// statsAnalysisLimit bounds how many index rows ANALYZE reads per index
// (PRAGMA analysis_limit): approximate statistics at a cost independent of
// the database size, instead of a scan of every index.
const statsAnalysisLimit = 1000

// RefreshSearchStatistics refreshes the planner statistics after an import
// batch — the stats are stale rather than absent, which ensureSearchStats
// would skip. It does nothing until statsRefreshMinPositions positions have
// been imported since the last refresh, and then runs PRAGMA optimize under
// PRAGMA analysis_limit: only the tables whose size has changed enough are
// analysed, each index sampled rather than scanned. 0x10002 asks optimize to
// consider every table, not only those this connection has queried. The GUI
// and CLI batch imports call it once per batch. Best-effort.
// Takes d.mu exclusively: ANALYZE writes sqlite_stat1/sqlite_stat4.
func (d *Database) RefreshSearchStatistics() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.db == nil || d.positionsSinceStats < statsRefreshMinPositions {
		return
	}
	ctx := context.Background()
	// analysis_limit is per connection: both pragmas run on the same one.
	conn, err := d.db.Conn(ctx)
	if err != nil {
		slog.Warn("planner statistics refresh: no connection", "err", err)
		return
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`PRAGMA analysis_limit=%d`, statsAnalysisLimit)); err != nil {
		slog.Warn("PRAGMA analysis_limit failed", "err", err)
		return
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA optimize=0x10002`); err != nil {
		slog.Warn("PRAGMA optimize for search statistics failed", "err", err)
		return
	}
	d.positionsSinceStats = 0
}
