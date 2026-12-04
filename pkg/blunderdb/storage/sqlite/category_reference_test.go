package sqlite_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/storagetest"
)

// The reference read by several readers side by side, over a pool of
// connections, is the one a single reader finds.
func TestCategoryReferenceSameWhateverTheReaders(t *testing.T) {
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "ref.db"), nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	storagetest.SeedCategoryDecisions(t, s)
	db := sqlite.SharedExecer(s)
	if n := sqlshared.ReadConcurrency(db); n < 2 {
		t.Fatalf("a file library's pool reads %d at a time; want several", n)
	}
	one, err := sqlshared.CategoryReferenceRead(ctx, db, "", 1)
	if err != nil {
		t.Fatalf("one reader: %v", err)
	}
	if one.Aggs["all"].Decisions != 10 {
		t.Fatalf("one reader counted %d decisions; want 10", one.Aggs["all"].Decisions)
	}
	for _, readers := range []int{2, 4, 8} {
		many, err := sqlshared.CategoryReferenceRead(ctx, db, "", readers)
		if err != nil {
			t.Fatalf("%d readers: %v", readers, err)
		}
		if !reflect.DeepEqual(one, many) {
			t.Errorf("%d readers: %+v; one reader: %+v", readers, many.Aggs["all"], one.Aggs["all"])
		}
	}
}
