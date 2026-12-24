package database

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/fnv"
	"maps"
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// Fingerprint is what a batch's ids named in a library: read again later, it
// says whether they still name it. Nothing of it is written in the library.
type Fingerprint struct {
	// First and Last are the positions at both ends of the ids: the first tell
	// two libraries apart, the last a library from an older copy of it put back,
	// or from another one that starts with the same match.
	First map[int64]uint64 `json:"first"`
	Last  map[int64]uint64 `json:"last"`
	// Match is the first match the first positions belong to, 0 for none, and
	// Imported when it came in: the same file imported in a new library comes in
	// at another time.
	Match    int64 `json:"match,omitempty"`
	Imported int64 `json:"imported,omitempty"`
	// Named is one digest per id the scope gives, in its order, eight bytes each.
	Named []byte `json:"named,omitempty"`
}

// fingerprintEnd is how many positions are taken at each end.
const fingerprintEnd = 4

// noDigest stands for an id that names nothing.
const noDigest = 0

// FingerprintOf reads what tells the open library and the ids of s, with an
// empty First when the library holds no position.
func FingerprintOf(ctx context.Context, d *Database, s batch.Scope) (Fingerprint, error) {
	var f Fingerprint
	st, err := d.openStore("fingerprint of the library")
	if err != nil {
		return f, err
	}
	n, err := st.Positions().Count(ctx, "")
	if err != nil {
		return f, err
	}
	end := func(offset int) (map[int64]uint64, error) {
		ids, err := st.Positions().ListIDs(ctx, "", storage.ListOpts{Limit: fingerprintEnd, Offset: offset})
		if err != nil {
			return nil, err
		}
		return hashesOf(ctx, st, ids)
	}
	if f.First, err = end(0); err != nil {
		return f, err
	}
	if f.Last, err = end(max(0, n-fingerprintEnd)); err != nil {
		return f, err
	}
	ids := slices.Collect(maps.Keys(f.First))
	matches, err := st.Matches().MatchIDsReachedBy(ctx, "", ids)
	if err != nil {
		return f, err
	}
	if len(matches) > 0 {
		f.Match = slices.Min(matches)
		if f.Imported, err = importedAt(ctx, st, f.Match); err != nil {
			return f, err
		}
	}
	named, err := digests(ctx, st, s)
	for _, h := range named {
		f.Named = binary.LittleEndian.AppendUint64(f.Named, h)
	}
	return f, err
}

// SameLibrary reports whether the open library is the one f was read in: no id
// may name another position, and of each end at least half must be left, some
// having been deleted since.
func SameLibrary(ctx context.Context, d *Database, f Fingerprint) (bool, error) {
	st, err := d.openStore("fingerprint of the library")
	if err != nil {
		return false, err
	}
	if f.Match != 0 {
		at, err := importedAt(ctx, st, f.Match)
		if err != nil {
			return false, err
		}
		if at != 0 && at != f.Imported {
			return false, nil
		}
	}
	for _, end := range []map[int64]uint64{f.First, f.Last} {
		now, err := hashesOf(ctx, st, slices.Collect(maps.Keys(end)))
		if err != nil {
			return false, err
		}
		for id, hash := range now {
			if end[id] != hash {
				return false, nil
			}
		}
		if len(now) == 0 || 2*len(now) < len(end) {
			return false, nil
		}
	}
	return true, nil
}

// SameScope reports whether every id s gives still names in the open library
// what it named when f was read, or nothing any more.
func SameScope(ctx context.Context, d *Database, s batch.Scope, f Fingerprint) (bool, error) {
	st, err := d.openStore("fingerprint of an analysis")
	if err != nil {
		return false, err
	}
	now, err := digests(ctx, st, s)
	if err != nil || len(f.Named) != 8*len(now) {
		return false, err
	}
	for i, h := range now {
		if h != noDigest && h != binary.LittleEndian.Uint64(f.Named[8*i:]) {
			return false, nil
		}
	}
	return true, nil
}

// digests tells what each id of s names: a position by its hash, a match by its
// import and the positions it goes through, a tournament by its name. A scope that gives no id
// describes what it reaches, and has none.
func digests(ctx context.Context, st storage.Storage, s batch.Scope) ([]uint64, error) {
	var out []uint64
	for chunk := range slices.Chunk(s.Positions, 500) {
		hashes, err := hashesOf(ctx, st, chunk)
		if err != nil {
			return nil, err
		}
		for _, id := range chunk {
			out = append(out, hashes[id])
		}
	}
	for _, id := range s.Matches {
		at, err := importedAt(ctx, st, id)
		if err != nil {
			return nil, err
		}
		h, moves := fnv.New64a(), 0
		_ = binary.Write(h, binary.LittleEndian, at)
		for mp, err := range st.Matches().MovePositions(ctx, "", id) {
			if err != nil {
				return nil, err
			}
			moves++
			_ = binary.Write(h, binary.LittleEndian, engine.ZobristHash(&mp.Position))
		}
		if moves == 0 {
			out = append(out, noDigest)
			continue
		}
		out = append(out, h.Sum64())
	}
	for _, id := range s.Tournaments {
		tour, err := st.Tournaments().Get(ctx, "", id)
		if errors.Is(err, storage.ErrNotFound) {
			out = append(out, noDigest)
			continue
		}
		if err != nil {
			return nil, err
		}
		h := fnv.New64a()
		_, _ = h.Write([]byte(tour.Name))
		out = append(out, h.Sum64())
	}
	return out, nil
}

// importedAt is when match id came in the library, 0 when it is not there.
func importedAt(ctx context.Context, st storage.Storage, id int64) (int64, error) {
	m, err := st.Matches().Get(ctx, "", id)
	if errors.Is(err, storage.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return m.ImportDate.Unix(), nil
}

func hashesOf(ctx context.Context, st storage.Storage, ids []int64) (map[int64]uint64, error) {
	positions, err := st.Positions().LoadByIDs(ctx, "", ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]uint64, len(positions))
	for i := range positions {
		out[positions[i].ID] = engine.ZobristHash(&positions[i])
	}
	return out, nil
}

// tournamentName is the name of tournament id, "" when it cannot be read.
func (d *Database) tournamentName(ctx context.Context, id int64) string {
	st, err := d.openStore("name of a tournament")
	if err != nil {
		return ""
	}
	tour, err := st.Tournaments().Get(ctx, "", id)
	if err != nil {
		return ""
	}
	return tour.Name
}

// ScopeName names what s works on as the library does: the players of its one
// match, its one tournament. "" for any other reach.
func ScopeName(ctx context.Context, d *Database, s batch.Scope) string {
	switch {
	case len(s.Matches) == 1:
		if m, err := d.GetMatchByID(s.Matches[0]); err == nil && m != nil {
			return m.Player1Name + " – " + m.Player2Name
		}
	case len(s.Tournaments) == 1:
		return d.tournamentName(ctx, s.Tournaments[0])
	}
	return ""
}
