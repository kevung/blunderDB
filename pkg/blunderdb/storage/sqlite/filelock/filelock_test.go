package filelock

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/adrg/xdg"
)

// The names are part of what two versions running side by side agree on: a library
// whose lock is spelled otherwise has two writers.
func TestLockPath_IsTheNameEveryVersionLocks(t *testing.T) {
	cache := xdg.CacheHome
	t.Cleanup(func() { xdg.CacheHome = cache })
	xdg.CacheHome = t.TempDir()

	db, name := "/blunderdb-lock-name/library.db", "2895a6bdfaf65721f2ba2d6b60e44d6b"
	if runtime.GOOS == "windows" {
		db, name = `C:\blunderdb-lock-name\library.db`, "71776eb8a6108564ff4a7d17505defc1"
	}
	dir := filepath.Join(xdg.CacheHome, "blunderDB", "locks")
	if got, want := LockPath(db), filepath.Join(dir, name+".lock"); got != want {
		t.Errorf("the writer's lock is %s, want %s", got, want)
	}
	if got, want := SwapGatePath(db), filepath.Join(dir, name+".swap"); got != want {
		t.Errorf("the swap gate is %s, want %s", got, want)
	}
	lock, ok, err := TryExclusive(LockPath(db))
	if err != nil || !ok {
		t.Fatalf("the directory of the locks is not there: %v", err)
	}
	_ = lock.Release()
}
