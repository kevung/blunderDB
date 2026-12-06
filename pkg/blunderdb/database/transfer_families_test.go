package database

import (
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// A family left behind takes its rows with it, even named; the others are
// untouched; an unknown family is refused rather than ignored.
func TestWithoutFamilies(t *testing.T) {
	opts := WholeLibraryTransfer()
	opts.MatchIDs, opts.CollectionIDs, opts.IncludeCollectionPositions = []int64{1}, []int64{2}, true
	got, err := WithoutFamilies(opts, []string{"matches", "collections", "comments"})
	if err != nil {
		t.Fatal(err)
	}
	if got.IncludeMatches || got.MatchIDs != nil || got.IncludeCollections || got.CollectionIDs != nil || got.IncludeCollectionPositions || got.IncludeComments {
		t.Fatalf("left behind still carried: %+v", got)
	}
	if !got.IncludeAnalysis || !got.IncludeTournaments || !got.IncludeLessons {
		t.Fatalf("a family kept went: %+v", got)
	}
	if _, err := WithoutFamilies(opts, []string{"anki-history"}); !errors.Is(err, storage.ErrInvalid) {
		t.Fatalf("unknown family: %v, want ErrInvalid", err)
	}
	if !SelectsNothing(ExportOptions{IncludeMatches: true}) || SelectsNothing(ExportOptions{PositionIDs: []int64{1}}) {
		t.Fatal("SelectsNothing")
	}
}
