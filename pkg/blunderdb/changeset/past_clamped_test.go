package changeset

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// markerJournal holds only the marker pastClamped reads.
type markerJournal struct {
	storage.ChangeJournalStore
	marker storage.Change
}

func (j markerJournal) Entry(_ context.Context, _, uuid string) (storage.Change, error) {
	if uuid != j.marker.UUID {
		return storage.Change{}, storage.ErrNotFound
	}
	return j.marker, nil
}

// The date an entry leaves with, once a future record was taken as made now.
// The case that matters is the record itself applied again after the clock has
// caught up with its date: its entry, newer than the marker, holds that very
// date, and raising it would send the writer a change it already holds as a
// newer one.
func TestPastClamped(t *testing.T) {
	const future = "2026-12-06T08:53:30.152Z"
	j := markerJournal{marker: storage.Change{Seq: 10, UUID: futureMarker("u"), ChangedAt: future}}
	for _, c := range []struct {
		name string
		seq  int64
		at   string
		want string
	}{
		{"written here after the clamp, dated at the clock", 11, "2026-12-06T08:53:29.000Z", "2026-12-06T08:53:30.153Z"},
		{"the record again, at its own date", 11, future, future},
		{"written past the remembered date", 11, "2026-12-06T08:53:31.000Z", "2026-12-06T08:53:31.000Z"},
		{"the entry the marker covers", 9, "2026-12-06T08:53:29.000Z", "2026-12-06T08:53:29.000Z"},
	} {
		got, err := pastClamped(context.Background(), j, "", storage.Change{Seq: c.seq, UUID: "u", ChangedAt: c.at})
		if err != nil || got != c.want {
			t.Errorf("%s: left with %q (%v), want %q", c.name, got, err, c.want)
		}
	}
}
