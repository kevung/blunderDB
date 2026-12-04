package sqlite_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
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

// A library opened read-only, without the counted row that dates its
// analysed rows, computes its reference once in the background and holds it
// while open: a call neither reads the whole library on the spot nor waits.
func TestCategoryReferenceReadOnlyInBackground(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "ro.db")
	s, err := sqlite.Open(ctx, path, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	storagetest.SeedCategoryDecisions(t, s)
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	ro, err := sqlite.OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer ro.Close()
	req := storage.CategoryRequest{Filter: storage.StatsFilter{DecisionType: -1, PlayerName: "Alice"}}
	first, err := ro.Stats().CategoryStats(ctx, "", req)
	if err != nil {
		t.Fatalf("CategoryStats: %v", err)
	}
	if !first.ReferencePending {
		t.Errorf("a read-only library read its reference on the spot")
	}
	req.WaitReference = true
	waited, err := ro.Stats().CategoryStats(ctx, "", req)
	if err != nil || waited.ReferencePending || waited.BaseDecisions != 10 {
		t.Fatalf("waiting: %+v, %v; want the reference of 10 decisions", waited, err)
	}
	req.WaitReference = false
	held, err := ro.Stats().CategoryStats(ctx, "", req)
	if err != nil || held.ReferencePending || held.BaseDecisions != 10 {
		t.Errorf("after the computation: pending %v, BaseDecisions %d, %v; want it held", held.ReferencePending, held.BaseDecisions, err)
	}
}

// A reference read under an epoch the library has left is not written: it
// would take the place of one read after the write.
func TestCategoryReferenceStaleNotStored(t *testing.T) {
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "stale.db"), nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	storagetest.SeedCategoryDecisions(t, s)
	req := storage.CategoryRequest{Filter: storage.StatsFilter{DecisionType: -1}, WaitReference: true}
	if _, err := s.Stats().CategoryStats(ctx, "", req); err != nil {
		t.Fatalf("CategoryStats: %v", err)
	}
	db := sqlite.SharedExecer(s)
	stored := func() string {
		var v string
		if err := db.QueryRow(ctx, `SELECT value FROM metadata WHERE key = ?`, storage.LibrarySettingCategoryReferenceKey).Scan(&v); err != nil {
			t.Fatalf("read the cached reference: %v", err)
		}
		return v
	}
	before := stored()
	sqlshared.StoreCategoryReference(ctx, db, "", "stale-token", "an-epoch-left-behind", &storage.CategoryReference{})
	if after := stored(); after != before {
		t.Errorf("a reference of a former epoch replaced the current one: %s", after)
	}
}
