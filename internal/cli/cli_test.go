package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// closeOnCleanup registers db.Close (idempotent) via tb.Cleanup so the
// underlying SQLite handle is released before t.TempDir() tries to remove the
// directory it lives in. Production main.go never closes the CLI's Database
// either — the process exits right after Run(), which reclaims the handle —
// but a test keeps running, so a leaked handle here is a real bug: on Windows
// the temp dir's own removal fails with "the process cannot access the file
// because it is being used by another process."
func closeOnCleanup(tb testing.TB, db *Database) {
	tb.Helper()
	tb.Cleanup(func() {
		if err := db.Close(); err != nil {
			tb.Logf("Close: %v", err)
		}
	})
}

// tempDir behaves like tb.TempDir, but also registers a tb.Cleanup guard
// (assertNoLeakedTempFiles) that fails the test if, once every other cleanup
// has run, a file under the directory is still open. Call it before any
// closeOnCleanup for the same test: t.Cleanup runs LIFO, so the guard —
// registered first — runs last, after the Close it is meant to wait for.
func tempDir(tb testing.TB) string {
	tb.Helper()
	dir := tb.TempDir()
	assertNoLeakedTempFiles(tb, dir)
	return dir
}

// assertNoLeakedTempFiles registers the leak check tempDir relies on. Windows
// reports a leaked SQLite handle loudly, as a TempDir cleanup failure; Linux
// normally unlinks the file out from under the open descriptor without
// complaint, hiding the same bug. /proc/self/fd makes it visible here too: a
// symlink under it resolving inside dir after the test's own cleanups have
// run means something never called Close. Best-effort — silently a no-op
// where /proc is unavailable (non-Linux).
func assertNoLeakedTempFiles(tb testing.TB, dir string) {
	tb.Helper()
	tb.Cleanup(func() {
		for _, f := range leakedFilesUnder(dir) {
			tb.Errorf("leaked open file descriptor for %s (a Database/*sql.DB was not Close()d before the temp dir cleanup)", f)
		}
	})
}

// leakedFilesUnder lists the files under dir that this process still holds
// open, by resolving every /proc/self/fd symlink. Returns nil (no error) on
// any platform or sandbox where /proc/self/fd cannot be read.
func leakedFilesUnder(dir string) []string {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return nil
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	prefix := absDir + string(filepath.Separator)
	var leaked []string
	for _, e := range entries {
		target, err := os.Readlink(filepath.Join("/proc/self/fd", e.Name()))
		if err != nil {
			continue
		}
		if strings.HasPrefix(target, prefix) {
			leaked = append(leaked, target)
		}
	}
	return leaked
}

// setupCLI creates a CLI with an in-memory DB for tests that call internal
// methods directly (listMatches, showStats, etc.).
func setupCLI(t *testing.T) *CLI {
	t.Helper()
	db := NewDatabase()
	if err := db.SetupDatabase(":memory:"); err != nil {
		t.Fatalf("SetupDatabase: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
	})
	return &CLI{db: db}
}

// setupCLIWithDB creates a CLI backed by a temp file DB and returns the path.
// The file is cleaned up automatically by t.TempDir().
func setupCLIWithDB(t *testing.T) (*CLI, string) {
	t.Helper()
	dbPath := filepath.Join(tempDir(t), "test.db")
	db := NewDatabase()
	if err := db.SetupDatabase(dbPath); err != nil {
		t.Fatalf("SetupDatabase: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
	})
	return &CLI{db: db}, dbPath
}

// captureOut runs fn with c's standard output redirected to a buffer and
// returns what was written; it touches no process-global state.
func captureOut(t *testing.T, c *CLI, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	prev := c.out
	c.out = &buf
	defer func() { c.out = prev }()
	fn()
	return buf.String()
}

// testdataPath returns the absolute path for a testdata fixture file.
func testdataPath(name string) string {
	return filepath.Join("testdata", name)
}

// ---------------------------------------------------------------------------
// 1. Import round-trip tests
// ---------------------------------------------------------------------------

func TestCLI_ImportMatch(t *testing.T) {
	t.Parallel()
	corrupt := filepath.Join(tempDir(t), "corrupt.xg")
	if err := os.WriteFile(corrupt, []byte("not a valid xg file"), 0644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		file    string
		twice   bool // the second import of the same file is a duplicate
		wantErr bool
	}{
		{name: "xg", file: testdataPath("test.xg")},
		{name: "sgf", file: testdataPath("test.sgf")},
		{name: "mat", file: testdataPath("test.mat")},
		{name: "bgf", file: testdataPath("TachiAI_V_player_Nov_2__2025__16_55.bgf")},
		{name: "duplicate", file: testdataPath("test.xg"), twice: true, wantErr: true},
		{name: "nonexistent", file: "testdata/nonexistent.xg", wantErr: true},
		{name: "corrupt", file: corrupt, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cli, dbPath := setupCLIWithDB(t)
			args := []string{"import", "--db", dbPath, "--type", "match", "--file", tc.file}
			if tc.twice {
				if err := cli.Run(args); err != nil {
					t.Fatalf("first import: %v", err)
				}
			}
			err := cli.Run(args)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("import: %v", err)
			}
			if matches, _ := cli.db.GetAllMatches(); len(matches) == 0 {
				t.Fatal("expected at least 1 match")
			}
			if positions, _ := cli.db.LoadAllPositions(); len(positions) == 0 {
				t.Fatal("expected at least 1 position")
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 2. List / stats tests
// ---------------------------------------------------------------------------

func TestCLI_ListMatches(t *testing.T) {
	cli := setupCLI(t)
	// Import directly to avoid file-backed DB requirement.
	if _, err := cli.db.ImportXGMatch(testdataPath("test.xg")); err != nil {
		t.Fatalf("ImportXGMatch: %v", err)
	}

	out := captureOut(t, cli, func() {
		if err := cli.listMatches(10, "", "", nil); err != nil {
			t.Fatalf("listMatches: %v", err)
		}
	})

	if len(out) == 0 {
		t.Fatal("expected non-empty listMatches output")
	}
	// Output should contain "Players:" header.
	if !bytes.Contains([]byte(out), []byte("Players:")) {
		t.Errorf("listMatches output missing player info:\n%s", out)
	}
}

func TestCLI_ListMatchesQueryAndSort(t *testing.T) {
	cli := setupCLI(t)
	if _, err := cli.db.ImportXGMatch(testdataPath("test.xg")); err != nil {
		t.Fatalf("ImportXGMatch: %v", err)
	}

	miss := captureOut(t, cli, func() {
		if err := cli.listMatches(10, "no-such-player-anywhere", "player1_desc", nil); err != nil {
			t.Fatalf("listMatches: %v", err)
		}
	})
	if !bytes.Contains([]byte(miss), []byte("No matches found")) {
		t.Errorf("a filter that matches nothing should say so:\n%s", miss)
	}

	all := captureOut(t, cli, func() {
		if err := cli.listMatches(10, "", "length_desc", nil); err != nil {
			t.Fatalf("listMatches: %v", err)
		}
	})
	if !bytes.Contains([]byte(all), []byte("Found 1 match(es)")) {
		t.Errorf("an empty filter keeps every match:\n%s", all)
	}
}

func TestCLI_ListTournaments(t *testing.T) {
	cli := setupCLI(t)

	out := captureOut(t, cli, func() {
		if err := cli.listTournaments(10); err != nil {
			t.Fatalf("listTournaments: %v", err)
		}
	})
	if !bytes.Contains([]byte(out), []byte("No tournaments found")) {
		t.Errorf("expected empty-DB message, got:\n%s", out)
	}

	id, err := cli.db.CreateTournament("World Championship", "2026-01-01", "Monte Carlo")
	if err != nil {
		t.Fatalf("CreateTournament: %v", err)
	}
	if err := cli.db.UpdateTournamentOrigin(id, "imported"); err != nil {
		t.Fatalf("UpdateTournamentOrigin: %v", err)
	}

	out = captureOut(t, cli, func() {
		if err := cli.listTournaments(10); err != nil {
			t.Fatalf("listTournaments: %v", err)
		}
	})
	if !bytes.Contains([]byte(out), []byte("World Championship")) {
		t.Errorf("listTournaments output missing tournament name:\n%s", out)
	}
	if !bytes.Contains([]byte(out), []byte("Origin: imported")) {
		t.Errorf("listTournaments output missing the origin:\n%s", out)
	}
}

func TestCLI_ListPositions(t *testing.T) {
	cli := setupCLI(t)
	if _, err := cli.db.ImportXGMatch(testdataPath("test.xg")); err != nil {
		t.Fatalf("ImportXGMatch: %v", err)
	}

	out := captureOut(t, cli, func() {
		if err := cli.listPositions(0, 10); err != nil {
			t.Fatalf("listPositions: %v", err)
		}
	})

	if len(out) == 0 {
		t.Fatal("expected non-empty listPositions output")
	}
	if !bytes.Contains([]byte(out), []byte("position(s)")) {
		t.Errorf("listPositions output missing position count:\n%s", out)
	}

	// A window past the first page: only that window is printed.
	total, err := cli.db.CountPositions()
	if err != nil || total < 3 {
		t.Fatalf("CountPositions: %d, %v", total, err)
	}
	ids, err := cli.db.ListPositionIDs(1, 1)
	if err != nil || len(ids) != 1 {
		t.Fatalf("ListPositionIDs(1, 1): %v, %v", ids, err)
	}
	out = captureOut(t, cli, func() {
		if err := cli.listPositions(1, 1); err != nil {
			t.Fatalf("listPositions(1, 1): %v", err)
		}
	})
	if got := strings.Count(out, "ID: "); got != 1 {
		t.Errorf("listPositions(1, 1) printed %d positions, want 1:\n%s", got, out)
	}
	if !strings.Contains(out, fmt.Sprintf("ID: %d\n", ids[0])) {
		t.Errorf("listPositions(1, 1) did not print the second position (id %d):\n%s", ids[0], out)
	}
	if !strings.Contains(out, fmt.Sprintf("Showing 2-2 of %d", total)) {
		t.Errorf("listPositions(1, 1) footer:\n%s", out)
	}
}

// ---------------------------------------------------------------------------
// 3. Search tests
// ---------------------------------------------------------------------------

func TestCLI_SearchDice(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	if err := cli.Run([]string{"import", "--db", dbPath, "--type", "match", "--file", testdataPath("test.xg")}); err != nil {
		t.Fatalf("import: %v", err)
	}

	// Both dice (any order)
	out := captureOut(t, cli, func() {
		if err := cli.Run([]string{"search", "--db", dbPath, "--dice", "6,5", "--format", "table"}); err != nil {
			t.Fatalf("search --dice 6,5: %v", err)
		}
	})
	if !bytes.Contains([]byte(out), []byte("position(s)")) {
		t.Errorf("search --dice 6,5 missing position count:\n%s", out)
	}

	// First die only
	out = captureOut(t, cli, func() {
		if err := cli.Run([]string{"search", "--db", dbPath, "--dice", "6", "--format", "table"}); err != nil {
			t.Fatalf("search --dice 6: %v", err)
		}
	})
	if !bytes.Contains([]byte(out), []byte("position(s)")) {
		t.Errorf("search --dice 6 missing position count:\n%s", out)
	}

	// Invalid value
	if err := cli.Run([]string{"search", "--db", dbPath, "--dice", "7"}); err == nil {
		t.Errorf("expected error for --dice 7, got nil")
	}
	if err := cli.Run([]string{"search", "--db", dbPath, "--dice", "1,2,3"}); err == nil {
		t.Errorf("expected error for --dice 1,2,3, got nil")
	}
}

func TestCLI_SearchNoResults(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	// Empty DB — search should return 0 positions.
	out := captureOut(t, cli, func() {
		err := cli.Run([]string{"search", "--db", dbPath, "--decision", "cube"})
		if err != nil {
			t.Fatalf("search: %v", err)
		}
	})

	if !bytes.Contains([]byte(out), []byte("Found 0 position(s)")) {
		t.Errorf("expected 0 positions, got:\n%s", out)
	}
}

// ---------------------------------------------------------------------------
// 4. Export tests
// ---------------------------------------------------------------------------

func TestCLI_ExportRoundTrip(t *testing.T) {
	t.Parallel()
	cli, dbPath := setupCLIWithDB(t)
	if err := cli.Run([]string{"import", "--db", dbPath, "--type", "match", "--file", testdataPath("test.xg")}); err != nil {
		t.Fatalf("import: %v", err)
	}

	// Count positions in original DB.
	origPositions, _ := cli.db.LoadAllPositions()

	exportPath := filepath.Join(tempDir(t), "roundtrip.db")
	if err := cli.Run([]string{"export", "--db", dbPath, "--type", "database", "--file", exportPath}); err != nil {
		t.Fatalf("export: %v", err)
	}

	// Re-import into a fresh DB.
	cli2 := &CLI{db: NewDatabase()}
	if err := cli2.db.SetupDatabase(":memory:"); err != nil {
		t.Fatalf("SetupDatabase: %v", err)
	}
	t.Cleanup(func() {
		cli2.db.Close()
	})
	if _, err := cli2.db.CommitImportDatabase(exportPath); err != nil {
		t.Fatalf("CommitImportDatabase: %v", err)
	}

	reimportedPositions, _ := cli2.db.LoadAllPositions()
	if len(reimportedPositions) != len(origPositions) {
		t.Errorf("position count mismatch: original=%d, reimported=%d", len(origPositions), len(reimportedPositions))
	}
}

// ---------------------------------------------------------------------------
// 5. Delete tests
// ---------------------------------------------------------------------------

func TestCLI_DeleteMatch(t *testing.T) {
	t.Parallel()
	cli := setupCLI(t)
	matchID, err := cli.db.ImportXGMatch(testdataPath("test.xg"))
	if err != nil {
		t.Fatalf("ImportXGMatch: %v", err)
	}

	// Delete with confirm=true to skip stdin prompt.
	if err := cli.deleteMatch(matchID, true, "text"); err != nil {
		t.Fatalf("deleteMatch: %v", err)
	}

	matches, _ := cli.db.GetAllMatches()
	if len(matches) != 0 {
		t.Errorf("expected 0 matches after delete, got %d", len(matches))
	}
}

func TestCLI_DeleteMatchNotFound(t *testing.T) {
	t.Parallel()
	cli := setupCLI(t)
	err := cli.deleteMatch(9999, true, "text")
	if err == nil {
		t.Fatal("expected error when deleting nonexistent match")
	}
}

// ---------------------------------------------------------------------------
// 6. Create / Verify tests
// ---------------------------------------------------------------------------

func TestCLI_Create(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		existing bool
		args     []string
		wantErr  bool
	}{
		{name: "fresh", args: []string{"--user", "tester", "--description", "test db"}},
		{name: "existing without force", existing: true, wantErr: true},
		{name: "existing with force", existing: true, args: []string{"--force"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dbPath := filepath.Join(tempDir(t), "created.db")
			if tc.existing {
				if err := os.WriteFile(dbPath, []byte("x"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			cli := &CLI{db: NewDatabase()}
			closeOnCleanup(t, cli.db)
			err := cli.Run(append([]string{"create", "--db", dbPath}, tc.args...))
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected an error when creating over an existing DB without --force")
				}
				return
			}
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			if info, err := os.Stat(dbPath); err != nil || info.Size() <= 1 {
				t.Fatalf("created DB missing or not written (err %v)", err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 7. Info / Edit tests
// ---------------------------------------------------------------------------

func TestCLI_InfoJSON(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)

	out := captureOut(t, cli, func() {
		err := cli.Run([]string{"info", "--db", dbPath, "--format", "json"})
		if err != nil {
			t.Fatalf("info json: %v", err)
		}
	})

	if !bytes.Contains([]byte(out), []byte(`"stats"`)) {
		t.Errorf("info JSON output missing stats key:\n%s", out)
	}

	// initDatabase's "Connected to database: ..." status line must not land
	// on stdout ahead of the JSON — `blunderdb info --format json | jq`
	// requires stdout to be nothing but the JSON document.
	trimmed := strings.TrimSpace(out)
	if !json.Valid([]byte(trimmed)) {
		t.Errorf("stdout is not a single valid JSON document (status noise leaked onto stdout?):\n%s", out)
	}
}

// TestCLI_InfoCountsAreExactUnlessEstimated: scripts reading `info --format json`
// get exact counts and a blunder_count by default; the estimate is opt-in and
// says it is one.
func TestCLI_InfoCountsAreExactUnlessEstimated(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	read := func(extra ...string) map[string]any {
		var doc struct {
			Stats map[string]any `json:"stats"`
		}
		out := captureOut(t, cli, func() {
			if err := cli.Run(append([]string{"info", "--db", dbPath, "--format", "json"}, extra...)); err != nil {
				t.Fatalf("info: %v", err)
			}
		})
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("info JSON: %v\n%s", err, out)
		}
		return doc.Stats
	}
	exact := read()
	if _, ok := exact["approximate"]; ok {
		t.Errorf("default info carries an estimate marker: %v", exact)
	}
	if _, ok := exact["blunder_count"]; !ok {
		t.Errorf("default info has no blunder_count: %v", exact)
	}
	est := read("--estimate")
	if _, ok := est["approximate"]; !ok {
		t.Errorf("--estimate does not say it estimates: %v", est)
	}
}

func TestCLI_Edit(t *testing.T) {
	t.Parallel()
	cli, dbPath := setupCLIWithDB(t)

	err := cli.Run([]string{"edit", "--db", dbPath, "--user", "Alice", "--description", "My games"})
	if err != nil {
		t.Fatalf("edit: %v", err)
	}

	metadata, err := cli.db.LoadMetadata()
	if err != nil {
		t.Fatalf("LoadMetadata: %v", err)
	}
	if metadata["user"] != "Alice" {
		t.Errorf("expected user=Alice, got %q", metadata["user"])
	}
	if metadata["description"] != "My games" {
		t.Errorf("expected description='My games', got %q", metadata["description"])
	}
}

// ---------------------------------------------------------------------------
// 8. Match command tests
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// 9. Batch import test
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// 10. Edge cases
// ---------------------------------------------------------------------------

func TestCLI_UnknownCommand(t *testing.T) {
	t.Parallel()
	cli := &CLI{db: NewDatabase()}
	err := cli.Run([]string{"bogus"})
	if err == nil {
		t.Fatal("expected error for unknown command")
	}
}

func TestCLI_MissingRequiredFlags(t *testing.T) {
	t.Parallel()
	cli := &CLI{db: NewDatabase()}

	// import without --db
	err := cli.Run([]string{"import", "--type", "match", "--file", "x.xg"})
	if err == nil {
		t.Error("expected error for import without --db")
	}

	// list without --type
	err = cli.Run([]string{"list", "--db", filepath.Join(t.TempDir(), "x.db")})
	if err == nil {
		t.Error("expected error for list without --type")
	}
}
