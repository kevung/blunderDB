package database

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// Fingerprint is a few positions of a library, by id: read again later, it says
// whether ids kept outside the file still name what they named. Nothing of it
// is written in the library.
type Fingerprint map[int64]uint64

// fingerprintEnd is how many positions are taken at each end of the ids: the
// first tell two libraries apart, the last a library from an older copy of it
// that has grown another way since.
const fingerprintEnd = 4

// FingerprintOf reads the fingerprint of the open library, empty when it holds
// no position.
func FingerprintOf(ctx context.Context, d *Database) (Fingerprint, error) {
	st, err := d.openStore("fingerprint of the library")
	if err != nil {
		return nil, err
	}
	n, err := st.Positions().Count(ctx, "")
	if err != nil {
		return nil, err
	}
	ids, err := st.Positions().ListIDs(ctx, "", storage.ListOpts{Limit: fingerprintEnd})
	if err != nil {
		return nil, err
	}
	if n > fingerprintEnd {
		last, err := st.Positions().ListIDs(ctx, "", storage.ListOpts{Limit: fingerprintEnd, Offset: max(fingerprintEnd, n-fingerprintEnd)})
		if err != nil {
			return nil, err
		}
		ids = append(ids, last...)
	}
	return fingerprint(ctx, st, ids)
}

func fingerprint(ctx context.Context, st storage.Storage, ids []int64) (Fingerprint, error) {
	positions, err := st.Positions().LoadByIDs(ctx, "", ids)
	if err != nil {
		return nil, err
	}
	f := Fingerprint{}
	for i := range positions {
		f[positions[i].ID] = engine.ZobristHash(&positions[i])
	}
	return f, nil
}

// SameLibrary reports whether the open library is the one f was read in:
// positions may have been deleted since, half of them at most, and none of the
// ids may name another position.
func SameLibrary(ctx context.Context, d *Database, f Fingerprint) (bool, error) {
	st, err := d.openStore("fingerprint of the library")
	if err != nil {
		return false, err
	}
	ids := make([]int64, 0, len(f))
	for id := range f {
		ids = append(ids, id)
	}
	now, err := fingerprint(ctx, st, ids)
	if err != nil {
		return false, err
	}
	for id, hash := range now {
		if f[id] != hash {
			return false, nil
		}
	}
	return len(now) > 0 && 2*len(now) >= len(f), nil
}
