package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/issuance"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite/filelock"
)

// richFile writes a seeded library to a file of its own and returns its path.
func richFile(t *testing.T) string {
	t.Helper()
	src, path := openTemp(t, "source.db")
	seedRichLibrary(t, src)
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// listTree lists the files under dir, relative to it.
func listTree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// workDirs lists the merge working folders left in dir.
func workDirs(t *testing.T, dir string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, ".blunderdb-merge-*"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func setHook[T any](t *testing.T, p interface{ Store(*T) }, f T) {
	t.Helper()
	p.Store(&f)
	t.Cleanup(func() { p.Store(nil) })
}

func positionCount(t *testing.T, d *Database) int {
	t.Helper()
	var n int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM position`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Every file a merge writes — here the transfer's own — lies in a working
// folder beside the open library, never in the system's temporary folder,
// and the folder is gone once the merge is done.
func TestMergeFile_WorksBesideTheLibraryAndCleansUp(t *testing.T) {
	srcPath := richFile(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	dst, dstPath := openTemp(t, "dst.db")
	var seen []string
	setHook(t, &mergeWorking, func(dir string) {
		if filepath.Dir(dir) != filepath.Dir(dstPath) {
			t.Errorf("working folder %s is not beside %s", dir, dstPath)
		}
		seen = listTree(t, dir)
		if left := listTree(t, tmp); len(left) != 0 {
			t.Errorf("the merge wrote to the temporary folder: %v", left)
		}
	})
	if _, err := dst.MergeFile(context.Background(), srcPath, "", WholeFileMerge()); err != nil {
		t.Fatalf("MergeFile: %v", err)
	}
	if !slices.ContainsFunc(seen, func(f string) bool { return strings.HasSuffix(f, "transfer.db") }) {
		t.Errorf("the transfer's file is not in the working folder: %v", seen)
	}
	if left := workDirs(t, filepath.Dir(dstPath)); len(left) != 0 {
		t.Errorf("working folder left behind: %v", left)
	}
}

// A protected copy is decrypted into the working folder, whatever lies
// beside it: an ordinary file of the same name, opened from an older copy, is
// neither read nor written, and nothing new is left beside the container.
func TestMergeFile_ProtectedCopyIgnoresAStaleNeighbour(t *testing.T) {
	srcPath := richFile(t)
	outDir := t.TempDir()
	dbx := filepath.Join(outDir, "cours.dbx")
	if err := issuance.WrapContainer(srcPath, dbx, issuance.Envelope{}, "secret"); err != nil {
		t.Fatal(err)
	}
	stale := NewDatabase()
	stalePath := issuance.DefaultUnwrapPath(dbx)
	if err := stale.SetupDatabase(stalePath); err != nil {
		t.Fatal(err)
	}
	if err := stale.Close(); err != nil {
		t.Fatal(err)
	}
	staleDigest := fileDigest(t, stalePath)
	besides := listTree(t, outDir)

	dst, dstPath := openTemp(t, "dst.db")
	if _, err := dst.MergeFile(context.Background(), dbx, "wrong", WholeFileMerge()); err == nil {
		t.Fatal("a wrong password was accepted")
	}
	var seen []string
	setHook(t, &mergeWorking, func(dir string) { seen = listTree(t, dir) })
	rep, err := dst.MergeFile(context.Background(), dbx, "secret", WholeFileMerge())
	if err != nil {
		t.Fatalf("MergeFile: %v", err)
	}
	if rep.Imported.Matches != 1 {
		t.Errorf("%d matches merged, want the container's one (the stale file holds none)", rep.Imported.Matches)
	}
	if !slices.Contains(seen, "source.db") {
		t.Errorf("the decrypted copy is not in the working folder: %v", seen)
	}
	if fileDigest(t, stalePath) != staleDigest {
		t.Error("the ordinary file beside the container was written")
	}
	if now := listTree(t, outDir); !slices.Equal(now, besides) {
		t.Errorf("files beside the container: %v, were %v", now, besides)
	}
	if left := workDirs(t, filepath.Dir(dstPath)); len(left) != 0 {
		t.Errorf("working folder left behind: %v", left)
	}
}

// A file older than this build is copied before its migration; cancelled
// during that copy, the merge commits nothing and leaves no working folder.
func TestMergeFile_CancelDuringTheSnapshotCommitsNothing(t *testing.T) {
	src, srcPath := openTemp(t, "source.db")
	seedRichLibrary(t, src)
	if _, err := src.db.Exec(`UPDATE metadata SET value = '2.0.0' WHERE key = 'database_version'`); err != nil {
		t.Fatal(err)
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	dst, dstPath := openTemp(t, "dst.db")
	snapshotted := false
	setHook(t, &mergeSnapshotting, func() {
		snapshotted = true
		dst.CancelImport()
	})
	_, err := dst.MergeFile(context.Background(), srcPath, "", WholeFileMerge())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("MergeFile: %v, want cancelled", err)
	}
	if !snapshotted {
		t.Fatal("an older file was read without a snapshot")
	}
	if n := positionCount(t, dst); n != 0 {
		t.Errorf("a cancelled merge committed %d positions", n)
	}
	if left := workDirs(t, filepath.Dir(dstPath)); len(left) != 0 {
		t.Errorf("working folder left behind: %v", left)
	}
}

// A file whose write-ahead log holds rows is read whole, and neither the
// file nor its log is written, to the byte.
func TestMergeFile_LeavesTheFileAndItsLogUntouched(t *testing.T) {
	src, srcPath := openTemp(t, "source.db")
	seedRichLibrary(t, src)
	info, err := os.Stat(srcPath + "-wal")
	if err != nil || info.Size() == 0 {
		t.Fatalf("the source's log is empty (%v): the test proves nothing", err)
	}
	db, wal := fileDigest(t, srcPath), fileDigest(t, srcPath+"-wal")
	dst, _ := openTemp(t, "dst.db")
	rep, err := dst.MergeFile(context.Background(), srcPath, "", WholeFileMerge())
	if err != nil {
		t.Fatalf("MergeFile: %v", err)
	}
	if rep.Imported.Matches != 1 || positionCount(t, dst) != positionCount(t, src) {
		t.Errorf("merged %d matches, %d of %d positions", rep.Imported.Matches, positionCount(t, dst), positionCount(t, src))
	}
	if fileDigest(t, srcPath) != db || fileDigest(t, srcPath+"-wal") != wal {
		t.Error("the merged file or its log was written")
	}
}

// An analysis held here that cannot be decoded is left as it is and
// counted; the rest of the file merges, and the account adds up to what the
// file held.
func TestMergeFileWithout_SkipsAnUnreadableAnalysisHeld(t *testing.T) {
	srcPath := richFile(t)
	dst, _ := openTemp(t, "dst.db")
	if _, err := dst.ImportXGMatch(filepath.Join("testdata", "test.xg")); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.db.Exec(`UPDATE analysis SET data = x'00' WHERE position_id = (SELECT MIN(position_id) FROM analysis)`); err != nil {
		t.Fatal(err)
	}
	res, err := dst.MergeFileWithout(srcPath, "", nil)
	if err != nil {
		t.Fatalf("MergeFileWithout: %v", err)
	}
	if res["analysesSkipped"] != 1 {
		t.Errorf("analysesSkipped %v, want 1", res["analysesSkipped"])
	}
	if sum := res["added"].(int) + res["merged"].(int) + res["skipped"].(int); sum != res["total"] {
		t.Errorf("added %v + merged %v + skipped %v != total %v", res["added"], res["merged"], res["skipped"], res["total"])
	}
	var data []byte
	if err := dst.db.QueryRow(`SELECT data FROM analysis WHERE position_id = (SELECT MIN(position_id) FROM analysis)`).Scan(&data); err != nil || string(data) != "\x00" {
		t.Errorf("the unreadable analysis was rewritten: %x, %v", data, err)
	}
}

// Another instance that writes to the file while it is merged changes
// nothing of what the merge reads: the file is read in one snapshot.
func TestMergeFile_ReadsOneSnapshotWhileAnotherWrites(t *testing.T) {
	src, srcPath := openTemp(t, "source.db")
	seedRichLibrary(t, src)
	var comments int
	if err := src.db.QueryRow(`SELECT COUNT(*) FROM comment`).Scan(&comments); err != nil || comments == 0 {
		t.Fatalf("the source holds %d comments (%v): the test proves nothing", comments, err)
	}
	setHook(t, &mergeSourceOpen, func() {
		if _, err := src.db.Exec(`DELETE FROM comment`); err != nil {
			t.Errorf("the other writer: %v", err)
		}
	})
	dst, _ := openTemp(t, "dst.db")
	if _, err := dst.MergeFile(context.Background(), srcPath, "", WholeFileMerge()); err != nil {
		t.Fatalf("MergeFile: %v", err)
	}
	var got int
	if err := dst.db.QueryRow(`SELECT COUNT(*) FROM comment`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != comments {
		t.Errorf("merged %d comments, the file held %d when the merge began", got, comments)
	}
}

// walOnly copies a seeded library and its non-empty write-ahead log, without
// the -shm index, into a folder of their own: a file left by a crash, or
// brought from another machine. It returns the copy's path and its positions.
func walOnly(t *testing.T) (string, int) {
	t.Helper()
	src, srcPath := openTemp(t, "source.db")
	seedRichLibrary(t, src)
	n := positionCount(t, src)
	p := filepath.Join(t.TempDir(), "lib.db")
	for _, suffix := range []string{"", "-wal"} {
		data, err := os.ReadFile(srcPath + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p+suffix, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(p + "-wal"); err != nil || info.Size() == 0 {
		t.Fatalf("the log is empty (%v): the test proves nothing", err)
	}
	return p, n
}

// readOnlyFolder makes dir refuse new files for the test's length.
func readOnlyFolder(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if f, err := os.CreateTemp(dir, "probe"); err == nil {
		f.Close()
		os.Remove(f.Name())
		t.Skip("this user writes in a read-only folder (root): the test proves nothing")
	}
}

// A non-empty log beside a file whose folder refuses the -shm index that
// reading the log needs: the pair is copied as it stands and the copy read,
// so nothing of the log is lost and nothing of the pair written.
func TestMergeFile_ReadOnlyFolderWithALogIsCopied(t *testing.T) {
	p, n := walOnly(t)
	db, wal := fileDigest(t, p), fileDigest(t, p+"-wal")
	readOnlyFolder(t, filepath.Dir(p))
	copied := false
	setHook(t, &mergeSnapshotting, func() { copied = true })
	dst, _ := openTemp(t, "dst.db")
	if _, err := dst.MergeFile(context.Background(), p, "", WholeFileMerge()); err != nil {
		t.Fatalf("MergeFile: %v", err)
	}
	if !copied {
		t.Error("the pair was not copied")
	}
	if got := positionCount(t, dst); got != n {
		t.Errorf("merged %d positions, the file and its log hold %d", got, n)
	}
	if fileDigest(t, p) != db || fileDigest(t, p+"-wal") != wal {
		t.Error("the file or its log was written")
	}
}

// The preview opens the file as the merge does: a file and its log are left
// as they were to the byte, where an ordinary open would fold the log into
// the file and remove it.
func TestAnalyzeMergeFile_LeavesTheFileAndItsLogUntouched(t *testing.T) {
	p, n := walOnly(t)
	db, wal := fileDigest(t, p), fileDigest(t, p+"-wal")
	dst, dstPath := openTemp(t, "dst.db")
	res, err := dst.AnalyzeMergeFile(p, "")
	if err != nil {
		t.Fatalf("AnalyzeMergeFile: %v", err)
	}
	if res["total"] != n || res["importPath"] != p {
		t.Errorf("preview total %v, importPath %v; want %d, %s", res["total"], res["importPath"], n, p)
	}
	if fileDigest(t, p) != db {
		t.Error("the preview wrote the file")
	}
	if _, err := os.Stat(p + "-wal"); err != nil || fileDigest(t, p+"-wal") != wal {
		t.Errorf("the preview changed or removed the log (%v)", err)
	}
	if w := workDirs(t, filepath.Dir(dstPath)); len(w) != 0 {
		t.Errorf("working folders left: %v", w)
	}
}

// In a folder that refuses new files the preview still reads the file and
// its log whole.
func TestAnalyzeMergeFile_ReadsAFileInAReadOnlyFolder(t *testing.T) {
	p, n := walOnly(t)
	readOnlyFolder(t, filepath.Dir(p))
	dst, _ := openTemp(t, "dst.db")
	res, err := dst.AnalyzeMergeFile(p, "")
	if err != nil {
		t.Fatalf("AnalyzeMergeFile: %v", err)
	}
	if res["total"] != n {
		t.Errorf("preview total %v, want %d", res["total"], n)
	}
}

// Opening a library sweeps the merge working folders a crash left beside
// it, the clear content of a protected copy among them; a folder a running
// merge locks, or one just created, is left.
func TestOpenDatabase_SweepsMergeFoldersACrashLeft(t *testing.T) {
	d, path := openTemp(t, "library.db")
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Dir(path)
	old := time.Now().Add(-2 * mergeOrphanAge)
	mkWork := func(name string, locked bool, at time.Time) string {
		dir := filepath.Join(parent, ".blunderdb-merge-"+name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "source.db"), []byte("clear"), 0o600); err != nil {
			t.Fatal(err)
		}
		lock, ok, err := filelock.TryExclusive(filepath.Join(dir, mergeLockName))
		if err != nil || !ok {
			t.Fatalf("lock %s: %v", name, err)
		}
		if locked {
			t.Cleanup(func() { _ = lock.Release() })
		} else {
			_ = lock.Release()
		}
		if err := os.Chtimes(dir, at, at); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	orphan := mkWork("orphan", false, old)
	held := mkWork("held", true, old)
	young := mkWork("young", false, time.Now())
	if err := d.OpenDatabase(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Errorf("the orphan folder is still there (%v)", err)
	}
	for _, dir := range []string{held, young} {
		if _, err := os.Stat(filepath.Join(dir, "source.db")); err != nil {
			t.Errorf("%s was swept: %v", filepath.Base(dir), err)
		}
	}
}
