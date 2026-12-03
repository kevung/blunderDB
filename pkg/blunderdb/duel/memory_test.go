package duel

import (
	"context"
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// A Duel on a Memory store is played as on a library — drafts listed,
// revisions arbitrated — and ends discarded; keeping it is refused, and
// nothing is left behind.
func TestMemoryStore(t *testing.T) {
	ctx := context.Background()
	mem := NewMemory()
	svc := New(mem, Options{Sides: testSides, Rand: fixedRand(4)})

	discarded, err := svc.Create(ctx, "", Settings{MatchLength: 3, DiscardAtEnd: true,
		Sides: [2]SideSpec{{Kind: sideFirst, Name: "Alice"}, {Kind: sideFirst, Name: "Bob"}}})
	if err != nil || discarded.Ended == nil || !discarded.Ended.Discarded || discarded.Ended.MatchID != 0 {
		t.Fatalf("a match to discard, played to its end = %+v, %v; want it discarded", discarded, err)
	}
	if mem.Len() != 0 {
		t.Fatalf("a discarded Duel leaves %d drafts", mem.Len())
	}

	s, err := svc.Create(ctx, "", Settings{MatchLength: 0, Sides: [2]SideSpec{external("A"), external("B")}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if list, err := svc.List(ctx, ""); err != nil || len(list) != 1 || list[0].ID != s.ID {
		t.Fatalf("List = %+v, %v; want the one Duel", list, err)
	}
	if list, err := svc.List(ctx, "other"); err != nil || len(list) != 0 {
		t.Fatalf("another scope lists %+v, %v", list, err)
	}
	stale := s.Revision
	for range 4 {
		if s, err = svc.Play(ctx, "", s.ID, s.Revision, answer(*s.Awaiting)); err != nil {
			t.Fatalf("Play: %v", err)
		}
	}
	if _, err := svc.Play(ctx, "", s.ID, stale, answer(*s.Awaiting)); !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("a Play under a stale revision: %v, want ErrConflict", err)
	}
	if _, err := svc.Stop(ctx, "", s.ID, s.Revision, true); !errors.Is(err, ErrNotRecorded) {
		t.Fatalf("keeping a Duel played in memory: %v, want ErrNotRecorded", err)
	}
	if mem.Len() != 1 {
		t.Fatalf("a refused keep loses the draft: %d drafts", mem.Len())
	}
	if st, err := svc.Stop(ctx, "", s.ID, s.Revision, false); err != nil || st.Ended == nil || !st.Ended.Discarded {
		t.Fatalf("Stop and throw away = %+v, %v", st, err)
	}
	if mem.Len() != 0 {
		t.Fatalf("a discarded Duel leaves %d drafts", mem.Len())
	}
	if _, err := svc.Get(ctx, "", s.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("a discarded Duel is still found: %v", err)
	}
}
