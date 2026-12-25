package database

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// Fingerprint is what a batch's ids named in a library: read again later, it
// says whether they still name it. Nothing of it is written in the library.
//
// An id is never issued twice and an object draws its uuid when it comes in, so a
// file that has, or had, the newest objects at their ids goes back to the library
// the fingerprint was read in: neither one made anew nor an older copy does,
// whatever they took in since.
type Fingerprint struct {
	Position objectRow `json:"position"`
	// Match is zero in a library without one.
	Match objectRow `json:"match,omitzero"`
	// Named is a digest of the uuid behind each id the scope gives, in its order,
	// eight bytes each.
	Named []byte `json:"named,omitempty"`
}

// objectRow is where an object stands in its table.
type objectRow struct {
	ID   int64  `json:"id"`
	UUID string `json:"uuid"`
}

// digest is 0 for an id that names nothing.
func (r objectRow) digest() uint64 {
	if r.ID == 0 {
		return 0
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(r.UUID))
	return h.Sum64()
}

// FingerprintOf reads what tells the open library and the ids of s, by the
// primary keys alone: a launch waits for it. ErrNotFound without any position.
func FingerprintOf(ctx context.Context, d *Database, s batch.Scope) (f Fingerprint, err error) {
	db, err := d.openDB("fingerprint of the library")
	if err != nil {
		return f, err
	}
	if f.Position, err = newest(ctx, db, "position"); err != nil {
		return f, err
	}
	if f.Match, err = newest(ctx, db, "match"); err != nil && !errors.Is(err, storage.ErrNotFound) {
		return f, err
	}
	named, err := namedBy(ctx, db, s)
	for _, r := range named {
		f.Named = binary.LittleEndian.AppendUint64(f.Named, r.digest())
	}
	return f, err
}

// SameWork reports whether s can be worked on again in the open library: it is
// the one f was read in, every id s gives names there what it named or nothing
// any more, and one at least still does.
func SameWork(ctx context.Context, d *Database, s batch.Scope, f Fingerprint) (bool, error) {
	db, err := d.openDB("fingerprint of the library")
	if err != nil {
		return false, err
	}
	if same, err := held(ctx, db, "position", f.Position); err != nil || !same {
		return false, err
	}
	if f.Match.ID != 0 {
		if same, err := held(ctx, db, "match", f.Match); err != nil || !same {
			return false, err
		}
	}
	now, err := namedBy(ctx, db, s)
	if err != nil || len(f.Named) != 8*len(now) {
		return false, err
	}
	left := len(now) == 0
	for i, r := range now {
		if r.ID == 0 {
			continue
		}
		if r.digest() != binary.LittleEndian.Uint64(f.Named[8*i:]) {
			return false, nil
		}
		left = true
	}
	return left, nil
}

func (d *Database) openDB(what string) (*sql.DB, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.db == nil {
		return nil, fmt.Errorf("%s: no database open", what)
	}
	return d.db, nil
}

func newest(ctx context.Context, db *sql.DB, table string) (r objectRow, err error) {
	err = db.QueryRowContext(ctx, `SELECT id, COALESCE(uuid, '') FROM `+table+` ORDER BY id DESC LIMIT 1`).Scan(&r.ID, &r.UUID)
	if errors.Is(err, sql.ErrNoRows) {
		err = storage.ErrNotFound
	}
	return r, err
}

// held reports whether the library has r where it stood, or journals its deletion.
func held(ctx context.Context, db *sql.DB, table string, r objectRow) (same bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = ?1 AND uuid = ?2)
		OR EXISTS (SELECT 1 FROM change_log WHERE uuid = ?2 AND op IN ('delete', 'trash'))`, r.ID, r.UUID).Scan(&same)
	return same, err
}

// namedBy is the row behind each id s gives, zero for one that names nothing. A
// scope that gives no id describes what it reaches, and has none.
func namedBy(ctx context.Context, db *sql.DB, s batch.Scope) ([]objectRow, error) {
	table, ids := "position", s.Positions
	switch {
	case s.Matches != nil:
		table, ids = "match", s.Matches
	case s.Tournaments != nil:
		table, ids = "tournament", s.Tournaments
	}
	if len(ids) == 0 {
		return nil, nil
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	// Not a join: on a table grown since its statistics, that scans it per id.
	rows, err := db.QueryContext(ctx, `SELECT id, COALESCE(uuid, '') FROM `+table+` WHERE id IN (SELECT value FROM json_each(?))`, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := make(map[int64]objectRow, len(ids))
	for rows.Next() {
		var r objectRow
		if err := rows.Scan(&r.ID, &r.UUID); err != nil {
			return nil, err
		}
		found[r.ID] = r
	}
	out := make([]objectRow, len(ids))
	for i, id := range ids {
		out[i] = found[id]
	}
	return out, rows.Err()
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
