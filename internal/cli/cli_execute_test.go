package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestCLI_ExecuteLeavesASelfContainedFile runs write commands as the binary
// does, one process each, and checks after each that no journal holds what
// it wrote: the .db copied alone carries the whole library.
func TestCLI_ExecuteLeavesASelfContainedFile(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(tempDir(t), "lib.db")
	for _, args := range [][]string{
		{"create", "--db", dbPath},
		{"import", "--db", dbPath, "--type", "match", "--file", testdataPath("test.mat")},
		{"collection", "create", "--db", dbPath, "--name", "Favs"},
	} {
		c := &CLI{db: NewDatabase(), out: &bytes.Buffer{}}
		if err := c.Execute(args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if fi, err := os.Stat(dbPath + "-wal"); err == nil && fi.Size() > 0 {
			t.Fatalf("after %s: %d bytes left in the -wal journal", args[0], fi.Size())
		}
	}

	data, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(tempDir(t), "copy.db")
	if err := os.WriteFile(copied, data, 0o644); err != nil {
		t.Fatal(err)
	}
	db := NewDatabase()
	if err := db.OpenDatabase(copied); err != nil {
		t.Fatalf("open the copy: %v", err)
	}
	defer db.Close()
	if matches, err := db.GetAllMatches(); err != nil || len(matches) != 1 {
		t.Errorf("copy holds %d matches (%v), want 1", len(matches), err)
	}
	if cols, err := db.GetAllCollections(); err != nil || len(cols) != 1 {
		t.Errorf("copy holds %d collections (%v), want 1", len(cols), err)
	}
}
