// Contract case for the source orientation of a position: one side per
// position, the last write wins, gone with its position.
package storagetest

import (
	"context"
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

func testPositionSourceViews(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	prov, ok := s.(storage.SourceViewProvider)
	if !ok {
		t.Fatal("this backend keeps no source orientation")
	}
	v := prov.PositionSourceViews()
	pa, pb := provenancePos(5), provenancePos(6)
	a, err := s.Positions().Save(ctx, "", &pa)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Positions().Save(ctx, "", &pb)
	if err != nil {
		t.Fatal(err)
	}

	if side, err := v.SourceMoverSide(ctx, "", a); err != nil || side != "" {
		t.Fatalf("a fresh position has no source orientation: %q, %v", side, err)
	}
	if _, err := v.SourceMoverSide(ctx, "", 987654); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("orientation of a missing position = %v, want ErrNotFound", err)
	}
	if err := v.SetSourceMoverSide(ctx, "", 987654, domain.SourceMoverSideTop); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("recording on a missing position = %v, want ErrNotFound", err)
	}

	if err := v.SetSourceMoverSide(ctx, "", a, domain.SourceMoverSideTop); err != nil {
		t.Fatal(err)
	}
	if side, _ := v.SourceMoverSide(ctx, "", a); side != domain.SourceMoverSideTop {
		t.Errorf("side = %q, want top", side)
	}
	if side, _ := v.SourceMoverSide(ctx, "", b); side != "" {
		t.Errorf("another position has none, got %q", side)
	}
	// A second paste of the same position from a source that drew it the
	// other way: the last one wins.
	if err := v.SetSourceMoverSide(ctx, "", a, domain.SourceMoverSideBottom); err != nil {
		t.Fatal(err)
	}
	if side, _ := v.SourceMoverSide(ctx, "", a); side != domain.SourceMoverSideBottom {
		t.Errorf("after a second paste side = %q, want bottom", side)
	}
	if err := v.SetSourceMoverSide(ctx, "", a, "left"); !errors.Is(err, storage.ErrInvalid) {
		t.Errorf("an unknown side = %v, want ErrInvalid", err)
	}
	if side, _ := v.SourceMoverSide(ctx, "", a); side != domain.SourceMoverSideBottom {
		t.Errorf("a refused write keeps the side, got %q", side)
	}

	if err := v.SetSourceMoverSide(ctx, "", a, ""); err != nil {
		t.Fatal(err)
	}
	if side, _ := v.SourceMoverSide(ctx, "", a); side != "" {
		t.Errorf("cleared side = %q", side)
	}

	if err := v.SetSourceMoverSide(ctx, "", b, domain.SourceMoverSideTop); err != nil {
		t.Fatal(err)
	}
	if err := s.Positions().Delete(ctx, "", b); err != nil {
		t.Fatal(err)
	}
	if _, err := v.SourceMoverSide(ctx, "", b); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("orientation of a deleted position = %v, want ErrNotFound", err)
	}
}
