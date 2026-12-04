//go:build postgres

package postgres_test

import (
	"context"
	"reflect"
	"testing"

	pg "github.com/kevung/blunderdb/pkg/blunderdb/storage/postgres"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/storagetest"
)

// The reference read by several readers side by side, over the pool, is the
// one a single reader finds.
func TestCategoryReferenceSameWhateverTheReaders_Postgres(t *testing.T) {
	s, _ := openMatchStore(t)
	ctx := context.Background()
	storagetest.SeedCategoryDecisions(t, s)
	db := pg.SharedExecer(s)
	if n := sqlshared.ReadConcurrency(db); n < 2 {
		t.Fatalf("the pool reads %d at a time; want several", n)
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
