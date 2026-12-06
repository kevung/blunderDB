package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/issuance"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite/filelock"
)

// MergeFile merges the library stored at path into this one by TransferTo
// (ADR-0125): what opts selects in the file, families left behind included,
// as `transfer --from <path>` would copy it. The file is never written. At
// this build's schema or a newer one it is read where it lies, read-only;
// older, it is first copied (VACUUM INTO) into a working folder beside the
// open library, and the copy migrated. A protected copy (.dbx) is decrypted
// with password into that folder, never beside the file. The working folder
// holds every file the merge writes, the transfer's own included, and is
// removed whatever the outcome: the system's temporary folder is often too
// small for a library. The whole merge runs under this library's
// cancellable import, so CancelImport stops it at any step — the decryption
// of a protected copy excepted, which it waits for — and nothing is
// committed. The desktop's task tracker lists it.
func (d *Database) MergeFile(ctx context.Context, path, password string, opts ExportOptions) (ingest.TransferReport, error) {
	return tracked(d, TaskImport, path, d.CancelImport, func() (ingest.TransferReport, error) {
		return d.mergeFile(ctx, path, password, opts)
	})
}

// mergeWorking, when a test sets it, runs inside the merge's import
// transaction with the working folder, while every file the merge wrote is
// still in it.
var mergeWorking atomic.Pointer[func(dir string)]

// mergeSourceOpen, when a test sets it, runs once the file is open for
// reading, before anything of it is read.
var mergeSourceOpen atomic.Pointer[func()]

// mergeSnapshotting, when a test sets it, runs as the merge starts to copy
// the file it reads.
var mergeSnapshotting atomic.Pointer[func()]

func (d *Database) mergeFile(ctx context.Context, path, password string, opts ExportOptions) (ingest.TransferReport, error) {
	if d.IsOpenDatabase(path) {
		return ingest.TransferReport{}, ErrImportIsOpenDatabase
	}
	ctx, done := d.beginCancellableImportFrom(ctx)
	defer done()
	dir, release, err := d.mergeWorkDir()
	if err != nil {
		return ingest.TransferReport{}, err
	}
	defer func() {
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			slog.Warn("merge: removing the working folder", "dir", dir, "err", rmErr)
		}
	}()
	defer release()
	src, closeSrc, err := openMergeSource(ctx, path, password, dir, true)
	if err != nil {
		return ingest.TransferReport{}, err
	}
	defer closeSrc()
	if hook := mergeSourceOpen.Load(); hook != nil {
		(*hook)()
	}
	var beforeCommit func(context.Context, storage.Tx, ingest.Summary) error
	if hook := mergeWorking.Load(); hook != nil {
		beforeCommit = func(context.Context, storage.Tx, ingest.Summary) error { (*hook)(dir); return nil }
	}
	return src.transferWith(ctx, d, opts, dir, nil, beforeCommit)
}

// mergeWorkDir creates the merge's working folder beside the open library,
// on the disk that holds it and so has room for its like; the system's
// temporary folder only for a library with no file. The folder holds a lock
// for as long as the merge runs (release), so that the sweep of an instance
// that opens a library beside it (sweepMergeOrphans) leaves it alone.
func (d *Database) mergeWorkDir() (dir string, release func(), err error) {
	parent := ""
	if open := d.openPath.Load(); open != nil && *open != "" && *open != ":memory:" {
		parent = filepath.Dir(*open)
	}
	dir, err = os.MkdirTemp(parent, mergeDirPattern)
	if err != nil {
		return "", nil, fmt.Errorf("merge: create a working folder: %w", err)
	}
	lock, ok, err := filelock.TryExclusive(filepath.Join(dir, mergeLockName))
	if err == nil && !ok {
		err = errors.New("held by another process")
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, fmt.Errorf("merge: lock the working folder %s: %w", dir, err)
	}
	return dir, func() { _ = lock.Release() }, nil
}

const (
	mergeDirPattern = ".blunderdb-merge-*"
	mergeLockName   = "lock"
	// mergeOrphanAge spares a folder a merge has just created and not yet
	// locked.
	mergeOrphanAge = time.Minute
)

// sweepMergeOrphans removes the merge working folders in dir that no merge
// holds: a crash leaves them, with a copy of a library and perhaps the clear
// content of a protected one. A folder another merge locks — of this
// process or another instance — is left.
func sweepMergeOrphans(dir string) {
	found, err := filepath.Glob(filepath.Join(dir, mergeDirPattern))
	if err != nil {
		return
	}
	for _, work := range found {
		info, err := os.Stat(work)
		if err != nil || !info.IsDir() || time.Since(info.ModTime()) < mergeOrphanAge {
			continue
		}
		lockPath := filepath.Join(work, mergeLockName)
		if _, err := os.Stat(lockPath); err == nil {
			lock, ok, err := filelock.TryExclusive(lockPath)
			if err != nil || !ok {
				continue
			}
			_ = lock.Release()
		}
		if err := os.RemoveAll(work); err != nil {
			slog.Warn("merge: removing a working folder left by a crash", "dir", work, "err", err)
		}
	}
}

// openMergeSource opens the library a merge reads, without writing to path.
// oneSnapshot reads a file left where it lies in a single read transaction
// (sqlite.Storage.ReadOneSnapshot). The returned func closes it.
func openMergeSource(ctx context.Context, path, password, dir string, oneSnapshot bool) (*Database, func(), error) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, nil, fmt.Errorf("database file not found: %s", path)
	}
	if IsProtectedCopy(path) {
		// The decryption itself cannot be interrupted: a cancel waits for it.
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		plain := filepath.Join(dir, "source.db")
		if _, err := issuance.UnwrapContainer(path, plain, password); err != nil {
			return nil, nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		return openWorkingCopy(ctx, path, plain)
	}
	st, err := sqlite.OpenReadOnlyLive(ctx, path)
	if err != nil && sqlite.IsReadOnlyFolder(path, err) {
		if walHolds(path) {
			// The log holds rows the main file lacks, and the folder refuses
			// what reading it needs: copied, the pair reads whole.
			return copyThenOpen(ctx, path, dir)
		}
		st, err = sqlite.OpenReadOnly(ctx, path)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("merge: open %s: %w", path, err)
	}
	version, err := st.Version(ctx)
	if err != nil {
		st.Close()
		return nil, nil, fmt.Errorf("merge: open %s: %w", path, err)
	}
	cmp, err := CompareVersions(version, domain.DatabaseVersion)
	if err != nil {
		st.Close()
		return nil, nil, fmt.Errorf("merge: %s: unreadable database version %q: %w", path, version, err)
	}
	if cmp >= 0 {
		// Read as it stands, as an open leaves a newer library unchanged, in
		// one snapshot: another instance may write to it meanwhile.
		if oneSnapshot {
			if err := st.ReadOneSnapshot(ctx); err != nil {
				st.Close()
				return nil, nil, fmt.Errorf("merge: read %s: %w", path, err)
			}
		}
		src := &Database{db: st.SQLDB(), store: st, path: path, readOnly: true}
		src.openPath.Store(&path)
		return src, func() { st.Close() }, nil
	}
	// Older: the migration is a write, made on a copy.
	snapshot := filepath.Join(dir, "source.db")
	if hook := mergeSnapshotting.Load(); hook != nil {
		(*hook)()
	}
	err = st.SnapshotInto(ctx, snapshot)
	st.Close()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, nil, ctxErr
		}
		return nil, nil, fmt.Errorf("merge: read %s: %w", path, err)
	}
	return openWorkingCopy(ctx, path, snapshot)
}

// openWorkingCopy opens a copy of path in the working folder as a library,
// migrating it when it is older than this build.
func openWorkingCopy(ctx context.Context, path, working string) (*Database, func(), error) {
	src := NewDatabase()
	if err := OpenDatabaseContext(src, ctx, working, nil); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, nil, ctxErr
		}
		return nil, nil, fmt.Errorf("merge: open %s: %w", path, err)
	}
	return src, func() { _ = src.Close() }, nil
}

// copyThenOpen copies path and its write-ahead log into dir, byte for byte,
// and opens the copy.
func copyThenOpen(ctx context.Context, path, dir string) (*Database, func(), error) {
	copyPath := filepath.Join(dir, "source.db")
	if hook := mergeSnapshotting.Load(); hook != nil {
		(*hook)()
	}
	for _, suffix := range []string{"", "-wal"} {
		if err := copyFileCtx(ctx, path+suffix, copyPath+suffix); err != nil {
			return nil, nil, err
		}
	}
	return openWorkingCopy(ctx, path, copyPath)
}

func copyFileCtx(ctx context.Context, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return fmt.Errorf("merge: read %s: %w", from, err)
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return fmt.Errorf("merge: copy %s: %w", from, err)
	}
	if _, err := io.Copy(out, ctxReader{ctx, in}); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// ctxReader stops a copy once ctx is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// walHolds reports whether path has a write-ahead log with frames in it.
func walHolds(path string) bool {
	info, err := os.Stat(path + "-wal")
	return err == nil && info.Size() > 0
}

// MergeFileWithout is MergeFile for the desktop: the merge's default
// families (WholeFileMerge) but those keyed in without, told in the figures
// of the preview (AnalyzeMergeFile) so that its account reads against it:
// added, merged (held, and completed by the file) and skipped (held, left as
// it was). password opens a protected copy, "" for an ordinary file.
func (d *Database) MergeFileWithout(path, password string, without []string) (map[string]interface{}, error) {
	opts, err := WithoutFamilies(WholeFileMerge(), without)
	if err != nil {
		return nil, err
	}
	rep, err := d.MergeFile(context.Background(), path, password, opts)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, wrapImportCancelled(err)
		}
		return nil, err
	}
	d.RefreshSearchStatistics()
	im := rep.Imported
	return map[string]interface{}{
		"added":                     len(im.CreatedPositions),
		"merged":                    im.MergedPositions,
		"skipped":                   im.UnchangedPositions,
		"total":                     rep.Exported.Positions,
		"analysesSkipped":           im.AnalysesSkipped,
		"matches":                   im.Matches,
		"matchesKnown":              im.SkippedDuplicates,
		"tournaments":               im.Tournaments,
		"directions":                im.Directions,
		"rencontres":                im.Rencontres,
		"transcriptions":            im.Transcriptions,
		"aliases":                   im.Aliases,
		"unreadable":                im.Unreadable,
		"collections":               im.Collections,
		"livingCollectionsFrozen":   im.LivingCollectionsFrozen,
		"livingCollectionsOnManual": im.LivingCollectionsOnManual,
		"lessons":                   im.Lessons,
		"decks":                     im.Decks,
		"filters":                   im.Filters,
		"filtersLeftInFile":         im.FiltersLeftInFile,
		"createdPositionIDs":        im.CreatedPositions,
	}, nil
}

// AnalyzeMergeFile is the preview of MergeFileWithout (AnalyzeImportDatabase)
// for a file opened as the merge opens it (openMergeSource): never written,
// read where it lies or copied into a working folder beside the open library,
// a protected copy decrypted with password there; the folder is removed.
func (d *Database) AnalyzeMergeFile(path, password string) (map[string]interface{}, error) {
	if d.IsOpenDatabase(path) {
		return nil, ErrImportIsOpenDatabase
	}
	ctx := context.Background()
	dir, release, err := d.mergeWorkDir()
	if err != nil {
		return nil, err
	}
	defer func() {
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			slog.Warn("merge preview: removing the working folder", "dir", dir, "err", rmErr)
		}
	}()
	defer release()
	// No single snapshot: the preview reads a row set while it looks up
	// others, which one connection cannot serve; it is an estimate.
	src, closeSrc, err := openMergeSource(ctx, path, password, dir, false)
	if err != nil {
		return nil, err
	}
	defer closeSrc()
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	return d.analyzeImportFrom(src.db, path)
}
