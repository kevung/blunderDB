// Package sqlite is the SQLite-backed implementation of storage.Storage. It
// uses the pure-Go modernc.org/sqlite driver (no CGO).
//
// Two constructors are exposed:
//
//   - Open creates/opens a database at a DSN and owns the *sql.DB: Close
//     closes it. This is the standalone library/CLI entry point.
//   - New wraps an existing *sql.DB handle without taking ownership: Close is
//     a no-op. The Database wrapper uses this so it keeps owning its handle
//     (in-memory GUI database, load/save to file).
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite/filelock"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// Storage is the SQLite implementation of storage.Storage.
type Storage struct {
	binder
	sqlDB  *sql.DB
	ownsDB bool
	// migrationProgress is Options.MigrationProgress, captured at Open time
	// (Migrate's signature is fixed by the storage.Storage interface, so it
	// cannot take one directly) and forwarded to the registered Migrator.
	migrationProgress func(phase string, done, total int)
	// sizeOf reads a file's size for Vacuum; nil means fileSize. A test
	// substitutes it to stand for a truncation the platform refused.
	sizeOf func(path string) (int64, error)
}

var _ storage.Storage = (*Storage)(nil)

// Open opens (or creates) the SQLite database at dsn and returns a Storage
// that owns the connection. dsn ":memory:" yields an in-memory database.
// The pool is not watched (WrittenElsewhere reports nothing): the watch is for
// the desktop, which opens its libraries through OpenDB.
func Open(ctx context.Context, dsn string, opts *storage.Options) (*Storage, error) {
	return open(ctx, dsn, opts, false)
}

// dsnFilePath is the file a DSN names, the key of its locks: a URI
// (file:/x.db?mode=rwc, file:///x.db, file:x.db) gives its path, so the serve
// daemon handed one waits at the gate a vacuum takes under the bare path.
// An in-memory URI names no file: "".
func dsnFilePath(dsn string) string {
	if !strings.HasPrefix(dsn, "file:") {
		return dsn
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return strings.TrimPrefix(dsn, "file:")
	}
	if u.Query().Get("mode") == "memory" {
		return ""
	}
	// u.Path comes decoded; u.Opaque (file:x.db, file:/x.db) does not.
	p := u.Path
	if u.Opaque != "" {
		p = u.Opaque
		if dec, err := url.PathUnescape(p); err == nil {
			p = dec
		}
	}
	if p == ":memory:" || p == "" {
		return ""
	}
	// file:///C:/x.db: the drive follows the slash of an empty authority.
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

// open is Open, with a pool opened by OpenDB when watch.
func open(ctx context.Context, dsn string, opts *storage.Options, watch bool) (*Storage, error) {
	// Encode the PRAGMAs into the DSN so the driver applies them to *every*
	// connection the pool opens; a post-Open `PRAGMA` configures only one.
	// Held until this open returns: by then a connection exists and its -wal
	// tells a vacuum elsewhere not to rename a new file over this one, which
	// would leave the pool reading and writing an unlinked inode.
	defer filelock.EnterSwapGate(dsnFilePath(dsn))()
	var db *sql.DB
	var err error
	if watch {
		db, err = OpenDB(dsn)
	} else {
		db, err = sql.Open("sqlite", DSN(dsn))
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %q: %w", dsn, err)
	}
	ConfigurePool(db, dsn)
	if opts != nil && opts.MaxConns > 0 && dsn != ":memory:" {
		db.SetMaxOpenConns(opts.MaxConns)
		db.SetMaxIdleConns(opts.MaxConns)
	}
	fresh, err := isFreshDB(ctx, db)
	if err != nil {
		db.Close()
		return nil, err
	}
	if fresh {
		if err := Bootstrap(ctx, db); err != nil {
			db.Close()
			return nil, err
		}
	}
	var progress func(phase string, done, total int)
	if opts != nil {
		progress = opts.MigrationProgress
	}
	st := &Storage{binder: binder{db: db, probe: &writeProbe{}, stmts: &poolStmts{db: db}, cols: &columnProbe{}, bg: sqlshared.NewBackground()}, sqlDB: db, ownsDB: true, migrationProgress: progress}
	if !fresh {
		// Before the first write of the open: a database above the floor is
		// left exactly as it was.
		if err := CheckReaderFloor(ctx, db); err != nil {
			db.Close()
			return nil, err
		}
		if err := st.restoreBulkIndexes(ctx); err != nil {
			db.Close()
			return nil, err
		}
	}
	return st, nil
}

// restoreBulkIndexes recreates the secondary indexes a bulk import dropped
// and was cut before it rebuilt, on a database already at the current schema.
// The daemon and the migration open a file without EnsureSchema, which is what
// repairs this for the desktop; an older database is left to Migrate.
func (s *Storage) restoreBulkIndexes(ctx context.Context) error {
	if v, err := s.Version(ctx); err != nil || v != domain.DatabaseVersion {
		return nil
	}
	have, err := indexNames(ctx, s.sqlDB)
	if err != nil {
		return err
	}
	for name, stmt := range bulkDroppableIndexes() {
		if have[name] {
			continue
		}
		slog.Warn("sqlite: rebuilding an index a cut bulk import left out", "index", name)
		if _, err := s.sqlDB.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("sqlite: rebuild index %s: %w", name, err)
		}
	}
	return nil
}

// New wraps an existing *sql.DB handle. The returned Storage does not own the
// connection: Close is a no-op and the caller stays responsible for closing
// db. Used by the Database wrapper.
func New(db *sql.DB) *Storage {
	return &Storage{binder: binder{db: db, probe: &writeProbe{}, stmts: &poolStmts{db: db}, cols: &columnProbe{}, bg: sqlshared.NewBackground()}, sqlDB: db, ownsDB: false}
}

// perConnPragmas are the connection-scoped PRAGMAs every SQLite connection
// must carry, encoded into the DSN (see DSN) so the driver replays them on
// every pooled connection; deliberately no "apply to an open handle" helper,
// which would configure one connection only.
// busy_timeout makes a contending writer wait up to 10 s for the write lock
// instead of failing with SQLITE_BUSY: no global lock serializes writers.
// 10 s because Windows file locking is slower under concurrent writers;
// positionStore Save also retries with backoff (see its doc comment).
var perConnPragmas = [][2]string{
	{"busy_timeout", "10000"},
	{"foreign_keys", "ON"},
	{"synchronous", "NORMAL"},
	{"cache_size", "-65536"},
	{"temp_store", "MEMORY"},
	{"mmap_size", mmapSizeFor(runtime.GOOS)},
}

// mmapSizeFor is the mmap_size of every connection on goos. Windows refuses
// to truncate a file that any connection, of this process or another, has
// mapped, and SQLite ignores the refusal: an in-place VACUUM would rewrite
// the pages and leave the file its old size. The daemon's pool alone keeps
// several connections open, so the mapping is left off there rather than
// lifted around each VACUUM. Elsewhere truncating a mapped file is allowed.
func mmapSizeFor(goos string) string {
	if goos == "windows" {
		return "0"
	}
	return "268435456"
}

// DSN augments a SQLite path/DSN with the per-connection PRAGMAs (and, for a
// file-backed database, WAL journal mode) encoded as `_pragma` query params.
// The driver runs these on every connection it opens. WAL is omitted for
// ":memory:". Every sql.Open("sqlite", …) in blunderDB goes through here.
//
// The driver splits its DSN at the first '?' and hands the left part to
// SQLite verbatim — no percent-decoding — so a plain path (spaces, accents,
// Windows drive letters and backslashes) is passed through untouched. Three
// shapes are told apart:
//
//   - ":memory:" or a path without '?': the path is used as is.
//   - a "file:" URI supplied by the caller (it may already carry a query such
//     as mode=ro): the PRAGMAs are appended to its query.
//   - a bare path containing '?': the driver would truncate it at the '?'
//     and open a different file, so it is rewritten as a percent-encoded
//     "file:" URI (SQLITE_OPEN_URI is set by the driver). Windows forbids
//     '?' in file names, so this only ever happens on Unix.
func DSN(path string) string {
	return dsn(path, path != ":memory:", true)
}

// watchDSN is the DSN of the watch of WrittenElsewhere, a connection that
// must never write: no switch to WAL, and no busy wait, since it reads under
// the watch's lock (in a commit hook, in the desktop's poll); a read refused
// at once only costs a change reported too many.
func watchDSN(path string) string {
	return dsn(path, false, false)
}

// dsn is DSN, with the switch to WAL only when wal and busy_timeout 0 unless
// busyWait.
func dsn(path string, wal, busyWait bool) string {
	q := url.Values{}
	for _, p := range perConnPragmas {
		v := p[1]
		if p[0] == "busy_timeout" && !busyWait {
			v = "0"
		}
		q.Add("_pragma", p[0]+"("+v+")")
	}
	if wal {
		q.Add("_pragma", "journal_mode(WAL)")
	}
	base, sep := path, "?"
	switch {
	case strings.HasPrefix(path, "file:"):
		if strings.Contains(path, "?") {
			sep = "&"
		}
	case strings.Contains(path, "?"):
		base = fileURI(path)
	}
	return base + sep + q.Encode()
}

// fileURI turns a bare filesystem path into a SQLite "file:" URI, escaping
// every path segment so that '?', '#', '%' and non-ASCII bytes survive the
// driver's DSN split and SQLite's own URI decoding. An absolute path becomes
// "file:///…" (a Windows drive letter is given the leading slash SQLite
// expects); a relative one "file:rel/ative.db", which SQLite resolves against
// the working directory exactly like the bare path would be.
func fileURI(path string) string {
	segs := strings.Split(filepath.ToSlash(path), "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	enc := strings.Join(segs, "/")
	if filepath.IsAbs(path) {
		if !strings.HasPrefix(enc, "/") {
			enc = "/" + enc
		}
		return "file://" + enc
	}
	return "file:" + enc
}

// ConfigurePool sizes the *sql.DB connection pool for the given DSN.
//
// An ":memory:" database lives inside a single connection — each pooled
// connection would be a separate, empty database — so the pool is pinned to a
// single connection. A file-backed database is shared across connections, so
// the pool is allowed to grow (SQLite still serializes writers; busy_timeout
// makes contending writers wait rather than error).
func ConfigurePool(db *sql.DB, dsn string) {
	if dsn == ":memory:" {
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		return
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)
}

// Close closes the connection when this Storage owns it (Open); it is a no-op
// for a borrowed handle (New).
func (s *Storage) Close() error {
	s.bg.Stop()
	s.stmts.close()
	if !s.ownsDB || s.sqlDB == nil {
		return nil
	}
	// PRAGMA optimize (SQLite docs: run before closing a long-lived
	// connection) is a cheap targeted ANALYZE. Best-effort: a failure must
	// not turn a normal shutdown into an error.
	_, _ = s.sqlDB.Exec(`PRAGMA optimize`)
	return s.sqlDB.Close()
}

// writeLockSQL writes nothing yet takes the database's write lock.
const writeLockSQL = `DELETE FROM metadata WHERE 0`

// BeginTx starts a transaction whose family accessors run inside it.
func (s *Storage) BeginTx(ctx context.Context) (storage.Tx, error) {
	// Asked before the transaction holds a connection: a one-connection pool
	// (":memory:", the read-only fallback) would have none left to ask on.
	readOnly := shared(s.binder).RefusesWrites(ctx)
	tx, err := s.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("sqlite: begin tx: %w", busyErr(err))
	}
	// Every caller writes, most after a read (an import looks its rows up
	// first). A write as the first statement takes the lock while busy_timeout
	// still applies — BEGIN IMMEDIATE by other means, which database/sql's
	// BeginTx cannot ask for; a read first would have the later write fail at
	// once when another writer committed meanwhile.
	if readOnly {
		return newTxImpl(tx), nil
	}
	if _, err := tx.ExecContext(ctx, writeLockSQL); err != nil && !strings.Contains(err.Error(), "no such table") {
		_ = tx.Rollback()
		return nil, fmt.Errorf("sqlite: begin tx: %w", busyErr(err))
	}
	return newTxImpl(tx), nil
}

// TableExists reports whether the database holds table name. An import reads a
// source of any older schema through the current code, so it asks before it
// reads a family the source's version may not have.
func TableExists(ctx context.Context, db *sql.DB, name string) bool {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&n)
	return err == nil && n > 0
}

// HasTable is TableExists on this Storage's own connection.
func (s *Storage) HasTable(ctx context.Context, name string) bool {
	return TableExists(ctx, s.sqlDB, name)
}

// Version reports the schema version recorded in the metadata table.
func (s *Storage) Version(ctx context.Context) (string, error) {
	return s.Metadata().Version(ctx, "")
}

// Migrate brings the database up to the current schema version. A fresh
// database is bootstrapped to the current schema; a pre-existing database is
// upgraded in place through the registered legacy migration chain. With no
// migrator registered (a consumer that never imports package database), a
// database that is not current is an error, never silently left un-migrated.
func (s *Storage) Migrate(ctx context.Context) error {
	fresh, err := isFreshDB(ctx, s.sqlDB)
	if err != nil {
		return err
	}
	if fresh {
		return Bootstrap(ctx, s.sqlDB)
	}
	if registeredMigrator != nil {
		return registeredMigrator(ctx, s.sqlDB, s.migrationProgress)
	}
	version, err := s.Metadata().Version(ctx, "")
	if err != nil {
		return fmt.Errorf("sqlite: read schema version of non-fresh database: %w", err)
	}
	if err := CheckReaderFloor(ctx, s.sqlDB); err != nil {
		return err
	}
	if version == domain.DatabaseVersion {
		// The layout of the derived tables is not tied to the version: the
		// wrapper repairs it on every open, so an embedder must get it too.
		if err := EnsureSchema(ctx, s.sqlDB); err != nil {
			return err
		}
		if err := EnsureObjectUUIDs(ctx, s.sqlDB); err != nil {
			return err
		}
		return RaiseReaderFloor(ctx, s.sqlDB)
	}
	return fmt.Errorf("sqlite: database is at schema version %q, need %q, and no migrator is registered (blank-import package database, e.g. `_ \"github.com/kevung/blunderdb/pkg/blunderdb/database\"`, to enable migrating older databases)", version, domain.DatabaseVersion)
}

// RescorePlayedDecisions scores every move of db by its position's analysis
// (sqlshared.RescoreAllPlayedDecisions): the migration step that adds the
// per-move columns runs it on the raw handle.
func RescorePlayedDecisions(ctx context.Context, db *sql.DB) (int, error) {
	return sqlshared.RescoreAllPlayedDecisions(ctx, binder{db: db}.shared(), "")
}

// RescoreCheckerSources rescores the checker positions that keep several
// sources against their reference source (sqlshared.RescoreCheckerSources):
// the migration step that changes where a play's error is measured runs it
// on the raw handle.
func RescoreCheckerSources(ctx context.Context, db *sql.DB) (int, error) {
	return sqlshared.RescoreCheckerSources(ctx, binder{db: db}.shared(), "")
}

// RepairCubelessPage writes again, one page past analysis id after, the
// cubeless equities stored wrong (sqlshared.RepairCubelessPage), on the raw
// handle the migration holds.
func RepairCubelessPage(ctx context.Context, db *sql.DB, after int64) (changed int, last int64, err error) {
	return sqlshared.RepairCubelessPage(ctx, binder{db: db}.shared(), "", after, time.Time{})
}

// RepairXGLevelsPage names again, one page past analysis id after, the XG
// levels importers misnamed (sqlshared.RepairXGLevelsPage), on the raw handle
// of a library being migrated.
func RepairXGLevelsPage(ctx context.Context, db *sql.DB, after int64) (changed int, last int64, err error) {
	return sqlshared.RepairXGLevelsPage(ctx, binder{db: db}.shared(), "", after, time.Time{})
}

// RescoreUnscoredPlays looks again for the plays left without an error
// (sqlshared.RescoreUnscoredPlays): the migration step that follows the
// reading of more spellings runs it on the raw handle.
func RescoreUnscoredPlays(ctx context.Context, db *sql.DB) (int, error) {
	return sqlshared.RescoreUnscoredPlays(ctx, binder{db: db}.shared(), "")
}

// DropGammonNetResponseAnalyses empties the gammonNet verdicts stored on
// take/pass positions (sqlshared.DropGammonNetResponseAnalyses): the
// migration step that moves the transcribed answers runs it on the raw
// handle.
func DropGammonNetResponseAnalyses(ctx context.Context, db *sql.DB) (int, error) {
	return sqlshared.DropGammonNetResponseAnalyses(ctx, binder{db: db}.shared(), "")
}

// DropOwnedCubeAnswerMatchStats drops the statistics of the matches holding
// a take or a pass on an owned cube (sqlshared.DropOwnedCubeAnswerMatchStats).
func DropOwnedCubeAnswerMatchStats(ctx context.Context, db *sql.DB) error {
	return sqlshared.DropOwnedCubeAnswerMatchStats(ctx, binder{db: db}.shared(), "")
}

// IDsVisibleInOrder reports that SQLite's identifiers become visible in the
// order they are allocated: its single writer commits one transaction before
// the next can take an identifier, so a mark read now never passes a row
// that appears later (ingest.OrderedIDs, ADR-0096).
func (s *Storage) IDsVisibleInOrder() bool { return true }

// OpenReadOnly opens an existing database file for reading only (mode=ro):
// no WAL switch, no bootstrap, no index repair — nothing is written to it,
// not even a -wal file. A file in a folder that cannot be written (a share, a
// key, a read-only mount) cannot get its -shm file either: it is then opened
// immutable, which takes no lock and reads the main file as it stands. A file
// that is not a blunderDB database is refused.
func OpenReadOnly(ctx context.Context, path string) (*Storage, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("sqlite: %s: %w", path, err)
	}
	st, err := openReadOnlyMode(ctx, abs, path, false)
	if err != nil && isReadOnlyErr(err) {
		if st2, err2 := openReadOnlyMode(ctx, abs, path, true); err2 == nil {
			return st2, nil
		}
	}
	return st, err
}

// OpenReadOnlyLive is OpenReadOnly without its immutable fallback: it reads
// the write-ahead log with the file, and fails when the folder refuses the
// -shm file that reading needs (IsReadOnlyFolder), where immutable would read
// the main file alone and miss what the log holds.
func OpenReadOnlyLive(ctx context.Context, path string) (*Storage, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("sqlite: %s: %w", path, err)
	}
	return openReadOnlyMode(ctx, abs, path, false)
}

// IsReadOnlyFolder tells the failure of OpenReadOnlyLive on the file at path
// whose folder cannot be written. SQLite says it two ways: a read-only
// database when the -shm file exists but cannot be written, and "unable to
// open" (SQLITE_CANTOPEN) when a non-empty -wal needs a -shm the folder
// refuses to create.
func IsReadOnlyFolder(path string, err error) bool {
	if isReadOnlyErr(err) {
		return true
	}
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unable to open database file") &&
		!folderWritable(filepath.Dir(path))
}

// SnapshotInto writes a consistent copy of the file s reads to out, its
// write-ahead log folded in (VACUUM INTO), without writing to that file.
// ctx interrupts the copy.
func (s *Storage) SnapshotInto(ctx context.Context, out string) error {
	conn, err := s.sqlDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// query_only refuses VACUUM INTO, which writes another file; mode=ro
	// still keeps this one from being written. query_only is set back before
	// the connection returns to the pool.
	if _, err := conn.ExecContext(ctx, `PRAGMA query_only = 0`); err != nil {
		return err
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `PRAGMA query_only = 1`) }()
	_, err = conn.ExecContext(ctx, `VACUUM INTO ?`, out)
	return err
}

// ReadOneSnapshot makes every later read of s see the file as it stands
// now, whatever another process commits meanwhile: the pool is pinned to one
// connection, which opens a read transaction and takes its WAL snapshot at
// once. Reads that interleave (a row set still open while another query
// runs) wait on that connection: s must be read one statement at a time.
// Close ends the transaction. A statement cancelled by ctx drops the
// connection and its snapshot: s is then for closing, not reading.
func (s *Storage) ReadOneSnapshot(ctx context.Context) error {
	s.sqlDB.SetMaxOpenConns(1)
	s.sqlDB.SetMaxIdleConns(1)
	s.sqlDB.SetConnMaxLifetime(0)
	s.sqlDB.SetConnMaxIdleTime(0)
	if _, err := s.sqlDB.ExecContext(ctx, `BEGIN`); err != nil {
		return fmt.Errorf("sqlite: begin a read snapshot: %w", err)
	}
	// BEGIN is deferred: the snapshot is taken by the first read.
	var n int
	if err := s.sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master`).Scan(&n); err != nil {
		return fmt.Errorf("sqlite: begin a read snapshot: %w", err)
	}
	return nil
}

// SQLDB is the connection pool s reads through.
func (s *Storage) SQLDB() *sql.DB { return s.sqlDB }

// isReadOnlyErr tells the failure to create the -shm file of a database in a
// read-only folder from an unreadable file.
func isReadOnlyErr(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "readonly database")
}

func openReadOnlyMode(ctx context.Context, abs, path string, immutable bool) (*Storage, error) {
	q := url.Values{}
	q.Add("mode", "ro")
	if immutable {
		q.Add("immutable", "1")
	}
	for _, p := range perConnPragmas {
		q.Add("_pragma", p[0]+"("+p[1]+")")
	}
	// query_only is how RefusesWrites sees a mode=ro connection.
	q.Add("_pragma", "query_only(1)")
	dsn := fileURI(abs) + "?" + q.Encode()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %s: %w", path, err)
	}
	ConfigurePool(db, dsn)
	fresh, err := isFreshDB(ctx, db)
	if err != nil {
		db.Close()
		if isReadOnlyErr(err) {
			return nil, fmt.Errorf("cannot read %s: its folder is read-only and the file needs a write there: %w", path, err)
		}
		if strings.Contains(err.Error(), "not a database") {
			return nil, fmt.Errorf("%s is not a blunderDB database: %w", path, err)
		}
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	if fresh {
		db.Close()
		return nil, fmt.Errorf("%s is not a blunderDB database (empty, or no metadata table)", path)
	}
	// Read only, yet still refused: rows a newer schema wrote can mean
	// something this binary would misread, and the file is read to be copied.
	if err := CheckReaderFloor(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &Storage{binder: binder{db: db, probe: &writeProbe{}, stmts: &poolStmts{db: db}, cols: &columnProbe{}, bg: sqlshared.NewBackground()}, sqlDB: db, ownsDB: true}, nil
}

// FileComments is Comments over a file read as it stands, never migrated —
// the source of an import. A column the file predates (signature since 2.47.0,
// origin and author since 2.19.0) reads as its default instead of failing.
func (s *Storage) FileComments(ctx context.Context) storage.CommentStore {
	have, err := columnNames(ctx, s.sqlDB, "comment")
	return &sqlshared.CommentStore{
		DB:       s.shared(),
		Unsigned: err != nil || !have["signature"],
		NoOrigin: err != nil || !have["origin"],
		NoAuthor: err != nil || !have["author"],
	}
}
