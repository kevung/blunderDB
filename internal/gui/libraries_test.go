package gui

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite/filelock"
	_ "modernc.org/sqlite"
)

func newLibraryFile(t *testing.T, dir, name string, positions int) string {
	t.Helper()
	path := filepath.Join(dir, name)
	d := database.NewDatabase()
	if err := d.SetupDatabase(path); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < positions; i++ {
		p := database.Position{Board: database.Board{Points: [26]database.Point{{Checkers: i + 1, Color: 0}}}, Cube: database.Cube{Value: 0, Owner: -1}, PlayerOnRoll: 0, DecisionType: 0}
		if _, err := d.SavePosition(&p); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLibraryGroups_OpenSwitchAndClose(t *testing.T) {
	dir := t.TempDir()
	pathA := newLibraryFile(t, dir, "a.db", 2)
	pathB := newLibraryFile(t, dir, "b.db", 0)
	db := database.NewDatabase()
	a := NewApp(db)
	t.Cleanup(func() { a.closeParkedLibraries(); _ = db.Close() })

	// With nothing open, the active group takes the file.
	g, err := a.OpenLibraryGroup(pathA)
	if err != nil || g.ID != 1 {
		t.Fatalf("first open: %+v, %v", g, err)
	}
	g, err = a.OpenLibraryGroup(pathB)
	if err != nil || g.ID != 2 {
		t.Fatalf("second open: %+v, %v", g, err)
	}
	if n, _ := db.CountPositions(); n != 0 {
		t.Fatalf("active library has %d positions, want B's 0", n)
	}
	if groups := a.ListLibraryGroups(); len(groups) != 2 || !groups[1].Active || groups[0].Path != pathA {
		t.Fatalf("groups: %+v", groups)
	}

	if err := a.ActivateLibraryGroup(1); err != nil {
		t.Fatal(err)
	}
	if n, _ := db.CountPositions(); n != 2 {
		t.Fatalf("after switching back the bound handle reads %d positions, want A's 2", n)
	}

	// The same file, however spelled, is never opened twice.
	link := filepath.Join(dir, "link.db")
	if err := os.Symlink(pathB, link); err != nil {
		t.Fatal(err)
	}
	var already *ErrLibraryAlreadyOpen
	if _, err := a.OpenLibraryGroup(link); !errors.As(err, &already) || already.Group != 2 {
		t.Fatalf("opening B again: %v, want ErrLibraryAlreadyOpen{2}", err)
	}
	if got := a.LibraryGroupHolding(filepath.Join(dir, ".", "a.db")); got != 1 {
		t.Errorf("LibraryGroupHolding(a) = %d, want 1", got)
	}

	if err := a.CloseLibraryGroup(1); err == nil {
		t.Error("closing the active group while another waits must be refused")
	}
	if err := a.CloseLibraryGroup(2); err != nil {
		t.Fatal(err)
	}
	if groups := a.ListLibraryGroups(); len(groups) != 1 {
		t.Fatalf("after closing B: %+v", groups)
	}
	if a.LibraryGroupHolding(pathB) != 0 {
		t.Error("a closed group still holds its file")
	}
}

// twoGroups opens a.db (with posA positions) in group 1 and b.db (empty) in
// group 2, and brings group 1 back on screen.
func twoGroups(t *testing.T) (*App, *database.Database) {
	t.Helper()
	dir := t.TempDir()
	db := database.NewDatabase()
	a := NewApp(db)
	t.Cleanup(func() { a.StopFolderWatch(); a.stopDatabaseJobs(time.Second); a.closeParkedLibraries(); _ = db.Close() })
	if _, err := a.OpenLibraryGroup(newLibraryFile(t, dir, "a.db", 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenLibraryGroup(newLibraryFile(t, dir, "b.db", 0)); err != nil {
		t.Fatal(err)
	}
	if err := a.ActivateLibraryGroup(1); err != nil {
		t.Fatal(err)
	}
	return a, db
}

// positionsOf counts the positions of group's library, on screen or not.
func positionsOf(t *testing.T, a *App, group int) int {
	t.Helper()
	_, lent, err := a.borrowLibrary(group)
	if err != nil {
		t.Fatal(err)
	}
	defer lent.Close()
	n, err := lent.CountPositions()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// An import started in A keeps writing A when B comes on screen, and writes
// nothing into B. A write transaction held on A keeps the import from
// committing until after the switch, so the switch lands in its middle.
func TestLibraryGroups_ImportFinishesInItsGroupAcrossASwitch(t *testing.T) {
	a, _ := twoGroups(t)
	if _, err := a.db.BeginImportBatch("test.mat", "mixed"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	blocker, err := database.RawConn(a.db).Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	if _, err := blocker.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	type result struct {
		s   ImportFilesSummary
		err error
	}
	done := make(chan result, 1)
	go func() {
		s, err := a.ImportFiles([]string{filepath.Join("..", "..", "testdata", "test.mat")}, true)
		done <- result{s, err}
	}()
	waitFor(t, func() bool { return a.importsRunning() > 0 })

	if err := a.ActivateLibraryGroup(2); err != nil {
		t.Fatalf("switch during an import: %v", err)
	}
	select {
	case r := <-done:
		t.Fatalf("the import finished before the switch could land in it: %+v, %v", r.s, r.err)
	default:
	}
	if _, err := blocker.ExecContext(ctx, "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil || r.s.Succeeded != 1 || r.s.Group != 1 {
		t.Fatalf("import: %+v, %v; want one match into group 1", r.s, r.err)
	}
	if r.s.Report == nil {
		t.Error("the background import must close its batch and return the report")
	}
	if n, _ := a.db.CountPositions(); n != 0 {
		t.Errorf("B, on screen, has %d positions: the import wrote into it", n)
	}
	if n := positionsOf(t, a, 1); n <= 1 {
		t.Errorf("A has %d positions after the import, want more than its 1", n)
	}
	if database.OpenImportBatch(a.db) != 0 {
		t.Error("the batch was left open on the bound handle")
	}
}

// A batch analysis started in A writes A after the switch to B.
func TestLibraryGroups_BatchKeepsItsGroupAcrossASwitch(t *testing.T) {
	a, _ := twoGroups(t)
	release := make(chan struct{})
	wrote := make(chan error, 1)
	runBatch(a, analyst.Settings{Engine: "Grebe", Level: "Smart"}, jobs.GammonNetMissing, func(ctx context.Context, db *database.Database, _ func(done, total int)) (database.GammonNetBatchSummary, error) {
		<-release
		p := database.Position{Board: database.Board{Points: [26]database.Point{{Checkers: 9, Color: 0}}}, Cube: database.Cube{Value: 0, Owner: -1}}
		_, err := db.SavePosition(&p)
		wrote <- err
		return database.GammonNetBatchSummary{}, err
	})
	a.gnBatchMu.Lock()
	group := a.gnBatchGroup
	a.gnBatchMu.Unlock()
	if group != 1 {
		t.Fatalf("batch group = %d, want 1", group)
	}
	if err := a.ActivateLibraryGroup(2); err != nil {
		t.Fatalf("switch during a batch: %v", err)
	}
	close(release)
	if err := <-wrote; err != nil {
		t.Fatal(err)
	}
	if n, _ := a.db.CountPositions(); n != 0 {
		t.Errorf("B, on screen, has %d positions: the batch wrote into it", n)
	}
	if n := positionsOf(t, a, 1); n != 2 {
		t.Errorf("A has %d positions, want 2", n)
	}
}

// The watched folder belongs to the group it was started in: the switch goes
// through, its files go to that group, and closing the group stops it.
func TestLibraryGroups_WatchKeepsItsGroup(t *testing.T) {
	a, _ := twoGroups(t)
	if _, err := a.StartFolderWatch(t.TempDir(), 3600); err != nil {
		t.Skipf("folder watch unavailable: %v", err)
	}
	if err := a.ActivateLibraryGroup(2); err != nil {
		t.Fatalf("switch during a folder watch: %v", err)
	}
	if st := a.FolderWatchStatus(); !st.Running || st.Group != 1 {
		t.Fatalf("watch after the switch: %+v, want running for group 1", st)
	}
	s, err := a.ImportFilesIn(1, []string{filepath.Join("..", "..", "testdata", "test.mat")}, "watched")
	if err != nil || s.Succeeded != 1 || s.Group != 1 {
		t.Fatalf("watched import into group 1: %+v, %v", s, err)
	}
	if n, _ := a.db.CountPositions(); n != 0 {
		t.Errorf("B, on screen, has %d positions: the watched import wrote into it", n)
	}
	if n := positionsOf(t, a, 1); n <= 1 {
		t.Errorf("A has %d positions, want the watched match in it", n)
	}
	if err := a.CloseLibraryGroup(1); err != nil {
		t.Fatal(err)
	}
	if a.FolderWatchStatus().Running {
		t.Error("closing the group left its watch running")
	}
}

// waitFor polls cond for up to two seconds.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within two seconds")
		}
		time.Sleep(time.Millisecond)
	}
}

// Opening a file through the bound handle itself — not through a group — is
// refused when another group holds it: the file would sit in two groups.
func TestLibraryGroups_BoundOpenRefusesAFileAnotherGroupHolds(t *testing.T) {
	dir := t.TempDir()
	pathA := newLibraryFile(t, dir, "a.db", 1)
	pathB := newLibraryFile(t, dir, "b.db", 0)
	db := database.NewDatabase()
	a := NewApp(db)
	t.Cleanup(func() { a.closeParkedLibraries(); _ = db.Close() })

	first, err := a.OpenLibraryGroup(pathA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenLibraryGroup(pathB); err != nil {
		t.Fatal(err)
	}
	var held *ErrLibraryAlreadyOpen
	if err := db.OpenDatabase(pathA); !errors.As(err, &held) || held.Group != first.ID {
		t.Fatalf("OpenDatabase of a parked library = %v, want ErrLibraryAlreadyOpen{%d}", err, first.ID)
	}
	if got := database.OpenPath(db); got != pathB {
		t.Errorf("active library after the refusal = %q, want %q", got, pathB)
	}
	if err := db.OpenDatabase(pathB); err != nil {
		t.Errorf("reopening the active library: %v", err)
	}
}

// Ids read in one library name other positions in another: a rollout of a list
// read in A is refused once B is on screen, rather than run and stored in B.
func TestLibraryGroups_RolloutOfAListReadInAnotherGroupIsRefused(t *testing.T) {
	a, _ := twoGroups(t)
	if err := a.ActivateLibraryGroup(2); err != nil {
		t.Fatal(err)
	}
	if _, err := a.StartRolloutIDs([]int64{1}, rollout.Fast(), 1); !errors.Is(err, ErrListOfAnotherLibrary) {
		t.Fatalf("StartRolloutIDs of a list read in group 1, group 2 on screen: err = %v, want ErrListOfAnotherLibrary", err)
	}
	if st := a.RolloutStatus(); st.Running {
		t.Errorf("a rollout started: %+v", st)
	}
}

// Each Wails call runs on its own goroutine: a switch asked while a rollout of
// a list is being started either lands before the check (refused) or finds the
// rollout registered (busy), never between the two. The rollout is held at its
// start until the switch has answered: one that has already ended frees the
// screen, and a switch after it is right to go through.
func TestLibraryGroups_SwitchDuringRolloutStartCannotSlipIn(t *testing.T) {
	a, _ := twoGroups(t)
	release := make(chan struct{})
	hold := func(name string, _ ...any) {
		if name == "rollout-batch:started" {
			<-release
		}
	}
	a.emitHook.Store(&hold)
	switched := make(chan error, 1)
	a.rolloutClaimHook = func() {
		// A switch that can take libs.mu here would slip between the check
		// and the registration: run it to its end so that it does. One that
		// cannot waits for the start to let go.
		if a.libs.mu.TryLock() {
			a.libs.mu.Unlock()
			switched <- a.ActivateLibraryGroup(2)
			return
		}
		go func() { switched <- a.ActivateLibraryGroup(2) }()
	}
	_, startErr := a.StartRolloutIDs([]int64{1}, rollout.Fast(), 1)
	switchErr := <-switched
	close(release)
	a.stopDatabaseJobs(time.Second)
	if startErr == nil && switchErr == nil {
		t.Fatal("the rollout of a list read in group 1 started and the switch to group 2 went through")
	}
	var busy *database.BusyError
	if startErr == nil && !errors.As(switchErr, &busy) {
		t.Errorf("switch during the start: err = %v, want a BusyError", switchErr)
	}
}

// A library that must migrate reports its progress while it opens in a new
// group, and CancelLibraryOpen stops it: the open fails and no group is added.
func TestOpenLibraryGroup_MigrationProgressAndCancel(t *testing.T) {
	dir := t.TempDir()
	pathA := newLibraryFile(t, dir, "a.db", 1)
	stale := newLibraryFile(t, dir, "stale.db", 3)
	raw, err := sql.Open("sqlite", stale)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE metadata SET value = '2.30.0' WHERE key = 'database_version'`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	db := database.NewDatabase()
	a := NewApp(db)
	t.Cleanup(func() { a.closeParkedLibraries(); _ = db.Close() })
	if _, err := a.OpenLibraryGroup(pathA); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var phases []string
	hook := func(name string, payload ...any) {
		if name != libraryOpenProgressEvent {
			return
		}
		mu.Lock()
		phases = append(phases, payload[0].(map[string]any)["phase"].(string))
		mu.Unlock()
		a.CancelLibraryOpen()
	}
	a.emitHook.Store(&hook)

	if _, err := a.OpenLibraryGroup(stale); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled open: %v, want context.Canceled", err)
	}
	mu.Lock()
	n := len(phases)
	mu.Unlock()
	if n == 0 {
		t.Fatal("no progress was emitted while the library migrated")
	}
	if groups := a.ListLibraryGroups(); len(groups) != 1 {
		t.Fatalf("groups after a cancelled open: %+v, want only the first", groups)
	}
}

// CTRL-O opens in place with the same progress and cancel as a new group: a
// cancelled migration fails the open and the library it replaced is reopened.
func TestOpenLibrary_MigrationProgressAndCancel(t *testing.T) {
	dir := t.TempDir()
	pathA := newLibraryFile(t, dir, "a.db", 1)
	stale := newLibraryFile(t, dir, "stale.db", 3)
	raw, err := sql.Open("sqlite", stale)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE metadata SET value = '2.30.0' WHERE key = 'database_version'`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	db := database.NewDatabase()
	a := NewApp(db)
	t.Cleanup(func() { a.closeParkedLibraries(); _ = db.Close() })
	if err := a.OpenLibrary(pathA); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var phases []string
	hook := func(name string, payload ...any) {
		if name != libraryOpenProgressEvent {
			return
		}
		mu.Lock()
		phases = append(phases, payload[0].(map[string]any)["phase"].(string))
		mu.Unlock()
		a.CancelLibraryOpen()
	}
	a.emitHook.Store(&hook)

	if err := a.OpenLibrary(stale); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled open: %v, want context.Canceled", err)
	}
	mu.Lock()
	n := len(phases)
	mu.Unlock()
	if n == 0 {
		t.Fatal("no progress was emitted while the library migrated in place")
	}
	if got := database.OpenPath(db); got != pathA {
		t.Errorf("after a cancelled in-place open %q is open, want the previous %q", got, pathA)
	}
	a.emitHook.Store(nil)
	if err := a.OpenLibrary(stale); err != nil {
		t.Fatalf("opening again after the cancel: %v", err)
	}
}

// A cancel that arrives while the open still waits for the groups' lock is
// not lost: the open fails once it gets the lock, and no group is added.
func TestOpenLibraryGroup_CancelWhileWaiting(t *testing.T) {
	dir := t.TempDir()
	pathA := newLibraryFile(t, dir, "a.db", 1)
	pathB := newLibraryFile(t, dir, "b.db", 1)
	db := database.NewDatabase()
	a := NewApp(db)
	t.Cleanup(func() { a.closeParkedLibraries(); _ = db.Close() })
	if _, err := a.OpenLibraryGroup(pathA); err != nil {
		t.Fatal(err)
	}

	a.libs.mu.Lock()
	opened := make(chan error, 1)
	go func() {
		_, err := a.OpenLibraryGroup(pathB)
		opened <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for a.libs.opening.Load() == nil {
		if time.Now().After(deadline) {
			a.libs.mu.Unlock()
			t.Fatal("the open never registered its cancel")
		}
		runtime.Gosched()
	}
	a.CancelLibraryOpen()
	a.libs.mu.Unlock()

	if err := <-opened; !errors.Is(err, context.Canceled) {
		t.Fatalf("open cancelled while waiting: %v, want context.Canceled", err)
	}
	if groups := a.ListLibraryGroups(); len(groups) != 1 {
		t.Fatalf("groups after a cancelled open: %+v, want only the first", groups)
	}
}

// A refusal that is not a cancel (a database that needs a newer blunderDB)
// also closes the library it replaced: that one is reopened, with its write
// lock.
func TestOpenLibrary_RefusedDatabaseReopensPrevious(t *testing.T) {
	dir := t.TempDir()
	pathA := newLibraryFile(t, dir, "a.db", 1)
	tooNew := newLibraryFile(t, dir, "new.db", 1)
	raw, err := sql.Open("sqlite", tooNew)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT OR REPLACE INTO metadata (key, value) VALUES ('min_reader_version', '99.0.0')`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	db := database.NewDatabase()
	a := NewApp(db)
	t.Cleanup(func() { a.closeParkedLibraries(); _ = db.Close() })
	if err := a.OpenLibrary(pathA); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenLibrary(tooNew); !errors.Is(err, storage.ErrDatabaseTooNew) {
		t.Fatalf("open of a too-new database: %v, want ErrDatabaseTooNew", err)
	}
	if got := database.OpenPath(db); got != pathA {
		t.Errorf("after the refusal %q is open, want the previous %q", got, pathA)
	}
	if db.IsReadOnly() {
		t.Error("the previous library was reopened read-only though nobody took its lock")
	}
}

// When another process takes the previous library's lock while the open
// runs, the library comes back read-only.
func TestOpenLibrary_PreviousReopenedReadOnlyWhenLockTaken(t *testing.T) {
	dir := t.TempDir()
	pathA := newLibraryFile(t, dir, "a.db", 1)
	stale := newLibraryFile(t, dir, "stale.db", 3)
	raw, err := sql.Open("sqlite", stale)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE metadata SET value = '2.30.0' WHERE key = 'database_version'`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	db := database.NewDatabase()
	a := NewApp(db)
	t.Cleanup(func() { a.closeParkedLibraries(); _ = db.Close() })
	if err := a.OpenLibrary(pathA); err != nil {
		t.Fatal(err)
	}
	other := database.NewDatabase()
	t.Cleanup(func() { _ = other.Close() })
	var once sync.Once
	hook := func(name string, _ ...any) {
		if name != libraryOpenProgressEvent {
			return
		}
		once.Do(func() {
			if err := other.OpenDatabase(pathA); err != nil {
				t.Error(err)
			}
		})
		a.CancelLibraryOpen()
	}
	a.emitHook.Store(&hook)

	if err := a.OpenLibrary(stale); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled open: %v, want context.Canceled", err)
	}
	if got := database.OpenPath(db); got != pathA {
		t.Fatalf("after the cancel %q is open, want %q", got, pathA)
	}
	if !db.IsReadOnly() {
		t.Error("the previous library was reopened for writing though another handle holds its lock")
	}
}

// A library another blunderDB holds — an older one that never migrated it —
// opens read-only and is refused, as the startup reopening meets it: the
// refusal names its cause, the empty library the window started on stays
// usable, and nothing of the refused open is kept, so the library opens for
// writing, migrated, once the other instance lets it go.
func TestOpenLibrary_StaleLibraryHeldByAnotherInstance(t *testing.T) {
	dir := t.TempDir()
	stale := newLibraryFile(t, dir, "stale.db", 3)
	raw, err := sql.Open("sqlite", stale)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE metadata SET value = '2.57.0' WHERE key = 'database_version'`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()
	held, ok, err := filelock.TryExclusive(filelock.LockPath(stale))
	if err != nil || !ok {
		t.Fatalf("taking the other instance's lock: ok=%v err=%v", ok, err)
	}

	db := database.NewDatabase()
	if err := db.SetupDatabase(":memory:"); err != nil {
		t.Fatal(err)
	}
	a := NewApp(db)
	t.Cleanup(func() { a.closeParkedLibraries(); _ = db.Close() })

	err = a.OpenLibrary(stale)
	if !errors.Is(err, database.ErrHeldByAnotherInstance) {
		t.Fatalf("open of a stale library another instance holds: %v, want ErrHeldByAnotherInstance", err)
	}
	if strings.Contains(err.Error(), "no such table") {
		t.Errorf("the refusal carries a failure of its own fallback: %v", err)
	}
	if got := database.OpenPath(db); got != ":memory:" {
		t.Errorf("after the refusal %q is open, want the empty library :memory:", got)
	}
	if _, err := db.CheckDatabaseVersion(); err != nil {
		t.Errorf("the library left after the refusal is unusable: %v", err)
	}

	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenLibrary(stale); err != nil {
		t.Fatalf("opening once the other instance let it go: %v", err)
	}
	if db.IsReadOnly() {
		t.Error("opened read-only though nobody else holds the lock")
	}
	if v, err := db.CheckDatabaseVersion(); err != nil || v != database.DatabaseVersion {
		t.Errorf("version after the open: %s, %v; want %s", v, err, database.DatabaseVersion)
	}
}

// A base created beside the active one waits open in a group of its own: the
// active library is untouched, a transfer fills the new one, and a file a group
// holds is never erased.
func TestCreateLibraryGroup_BesideTheActiveOne(t *testing.T) {
	dir := t.TempDir()
	pathA := newLibraryFile(t, dir, "a.db", 2)
	db := database.NewDatabase()
	a := NewApp(db)
	t.Cleanup(func() { a.closeParkedLibraries(); _ = db.Close() })
	if _, err := a.OpenLibraryGroup(pathA); err != nil {
		t.Fatal(err)
	}

	var held *ErrLibraryAlreadyOpen
	if _, err := a.CreateLibraryGroup(pathA); !errors.As(err, &held) || held.Group != 1 {
		t.Fatalf("creating over the active library: %v", err)
	}
	if n, _ := db.CountPositions(); n != 2 {
		t.Fatalf("the refused creation left A with %d positions, want 2", n)
	}

	stale := newLibraryFile(t, dir, "new.db", 3)
	g, err := a.CreateLibraryGroup(stale)
	if err != nil || g.ID != 2 || g.Active || g.Path != stale {
		t.Fatalf("create: %+v, %v", g, err)
	}
	if groups := a.ListLibraryGroups(); len(groups) != 2 || !groups[0].Active || groups[0].Path != pathA {
		t.Fatalf("the active group moved: %+v", groups)
	}
	sum, err := a.TransferToGroup(g.ID, []TransferBatch{{Group: 1, Whole: true}})
	if err != nil || sum.Positions != 2 {
		t.Fatalf("filling the new base: %+v, %v", sum, err)
	}
	if err := a.ActivateLibraryGroup(g.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := db.CountPositions(); n != 2 {
		t.Fatalf("the new base holds %d positions, want A's 2 and none of the erased file's", n)
	}
}

// The dialog asks before replacing the file it was given; the .db suffix
// added after it names another, which is refused when it exists, never erased.
func TestNewLibraryPath_SuffixNeverNamesAnExistingFile(t *testing.T) {
	dir := t.TempDir()
	club := newLibraryFile(t, dir, "club.db", 1)
	if _, err := newLibraryPath(filepath.Join(dir, "club")); err == nil || !strings.Contains(err.Error(), "new library file exists") {
		t.Fatalf("suffix naming an existing file: %v", err)
	}
	if info, err := os.Stat(club); err != nil || info.Size() == 0 {
		t.Fatalf("club.db touched: %v", err)
	}
	if got, err := newLibraryPath(club); err != nil || got != club {
		t.Fatalf("a .db the dialog confirmed: %q, %v", got, err)
	}
	if got, err := newLibraryPath(filepath.Join(dir, "fresh")); err != nil || got != filepath.Join(dir, "fresh.db") {
		t.Fatalf("a new name: %q, %v", got, err)
	}
}
