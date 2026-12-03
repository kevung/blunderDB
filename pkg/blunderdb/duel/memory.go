package duel

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"slices"
	"sync"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// Store is what the Arbiter needs of a library: its drafts, and a transaction
// to write the Match a kept Duel ends in. Every storage.Storage is one.
type Store interface {
	Duels() storage.DuelStore
	BeginTx(ctx context.Context) (storage.Tx, error)
}

// ErrNotRecorded refuses to keep a Duel played on a Memory store: there is
// no library to write its Match in.
var ErrNotRecorded = fmt.Errorf("a duel played without a database is never recorded: %w", storage.ErrInvalid)

// Memory is a Store with no library behind it: its drafts live in the
// process and go with it, and it refuses every transaction, so a Duel played
// on it is only ever discarded. It writes no file.
type Memory struct {
	mu     sync.Mutex
	nextID int64
	tick   int64
	rows   map[memoryKey]*memoryRow
}

// memoryRow is a draft and the rank of its last write, which orders the list
// where two writes share a timestamp's second.
type memoryRow struct {
	storage.Duel
	tick int64
}

type memoryKey struct {
	scope string
	id    int64
}

// NewMemory returns an empty Memory store.
func NewMemory() *Memory {
	return &Memory{rows: map[memoryKey]*memoryRow{}}
}

// Duels returns the store's drafts.
func (m *Memory) Duels() storage.DuelStore { return (*memoryDuels)(m) }

// BeginTx refuses: nothing played without a library is ever written.
func (m *Memory) BeginTx(context.Context) (storage.Tx, error) {
	return nil, ErrNotRecorded
}

// Len counts the drafts held, every scope included.
func (m *Memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rows)
}

type memoryDuels Memory

// stamp dates a write as SQLite's CURRENT_TIMESTAMP does — the list shows it —
// and ranks it, for an order exact within one second.
func (m *memoryDuels) stamp(row *memoryRow) {
	m.tick++
	row.UpdatedAt, row.tick = time.Now().UTC().Format("2006-01-02 15:04:05"), m.tick
}

func (m *memoryDuels) List(_ context.Context, scope string) iter.Seq2[*storage.DuelEntry, error] {
	m.mu.Lock()
	var rows []*memoryRow
	for k, r := range m.rows {
		if k.scope == scope {
			c := *r
			rows = append(rows, &c)
		}
	}
	m.mu.Unlock()
	slices.SortFunc(rows, func(a, b *memoryRow) int { return cmp.Compare(b.tick, a.tick) })
	return func(yield func(*storage.DuelEntry, error) bool) {
		for _, d := range rows {
			e := &storage.DuelEntry{ID: d.ID, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
				FormatVersion: d.FormatVersion, Label: d.Label, Revision: d.Revision, Open: d.Open}
			if !yield(e, nil) {
				return
			}
		}
	}
}

func (m *memoryDuels) Get(_ context.Context, scope string, id int64) (*storage.Duel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[memoryKey{scope, id}]
	if !ok {
		return nil, fmt.Errorf("duel %d: %w", id, storage.ErrNotFound)
	}
	c := r.Duel
	return &c, nil
}

func (m *memoryDuels) Save(_ context.Context, scope string, d *storage.Duel) (int64, error) {
	if d == nil {
		return 0, fmt.Errorf("save duel: %w", storage.ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if d.ID == 0 {
		if d.DiceSeed == "" {
			return 0, fmt.Errorf("save duel: no dice seed: %w", storage.ErrInvalid)
		}
		m.nextID++
		row := &memoryRow{Duel: *d}
		m.stamp(row)
		row.ID, row.Revision, row.CreatedAt = m.nextID, 1, row.UpdatedAt
		m.rows[memoryKey{scope, row.ID}] = row
		d.Revision = 1
		return row.ID, nil
	}
	row, ok := m.rows[memoryKey{scope, d.ID}]
	if !ok {
		return 0, fmt.Errorf("save duel %d: %w", d.ID, storage.ErrNotFound)
	}
	if d.Revision != 0 && d.Revision != row.Revision {
		return 0, fmt.Errorf("save duel %d at revision %d: %w", d.ID, d.Revision, storage.ErrConflict)
	}
	row.FormatVersion, row.Label, row.Document, row.Open = d.FormatVersion, d.Label, d.Document, d.Open
	row.Revision++
	m.stamp(row)
	d.Revision = row.Revision
	return d.ID, nil
}

func (m *memoryDuels) Delete(_ context.Context, scope string, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memoryKey{scope, id}
	if _, ok := m.rows[k]; !ok {
		return fmt.Errorf("delete duel %d: %w", id, storage.ErrNotFound)
	}
	delete(m.rows, k)
	return nil
}

// SetOrigin refuses: no Match is written here to carry one.
func (m *memoryDuels) SetOrigin(context.Context, string, *storage.MatchOrigin) error {
	return ErrNotRecorded
}

// Origin finds none: no Match is written here.
func (m *memoryDuels) Origin(_ context.Context, _ string, matchID int64) (*storage.MatchOrigin, error) {
	return nil, fmt.Errorf("match %d: %w", matchID, storage.ErrNotFound)
}
