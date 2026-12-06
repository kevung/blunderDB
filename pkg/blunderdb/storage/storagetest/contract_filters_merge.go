package storagetest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// testMergeFiltersFromAFile: the saved filters of a library file merge into
// the backend by name — a new one arrives with its edit and exclusion
// positions, a namesake keeps its own command — and one whose command names
// rows by their id stays in the file, counted.
func testMergeFiltersFromAFile(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	src, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "src.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	for name, command := range map[string]string{"Primes": "s p>4", "Mine": "s cube", "Liked": "like12", "Picked": "id3"} {
		if _, err := src.Filters().Save(ctx, "", name, command); err != nil {
			t.Fatal(err)
		}
	}
	if err := src.Filters().SaveEditPosition(ctx, "", "Primes", `{"edit":1}`); err != nil {
		t.Fatal(err)
	}
	if err := src.Filters().SaveExcludePosition(ctx, "", "Primes", `{"exclude":1}`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Filters().Save(ctx, "", "Mine", "s race"); err != nil {
		t.Fatal(err)
	}

	added, left, err := ingest.MergeFilters(ctx, s, "", src)
	if err != nil {
		t.Fatalf("MergeFilters: %v", err)
	}
	if added != 1 || left != 2 {
		t.Errorf("added %d, left %d; want 1 and 2", added, left)
	}
	got := map[string]string{}
	for f, err := range s.Filters().List(ctx, "") {
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name] = f.Command
	}
	want := map[string]string{"Primes": "s p>4", "Mine": "s race"}
	if len(got) != len(want) || got["Primes"] != want["Primes"] || got["Mine"] != want["Mine"] {
		t.Errorf("filters %v, want %v", got, want)
	}
	if edit, err := s.Filters().LoadEditPosition(ctx, "", "Primes"); err != nil || edit != `{"edit":1}` {
		t.Errorf("edit position %q, %v", edit, err)
	}
	if ex, err := s.Filters().LoadExcludePosition(ctx, "", "Primes"); err != nil || ex != `{"exclude":1}` {
		t.Errorf("exclude position %q, %v", ex, err)
	}
	if again, _, err := ingest.MergeFilters(ctx, s, "", src); err != nil || again != 0 {
		t.Errorf("a second merge added %d (%v)", again, err)
	}
}
