package analyst

import (
	"hash/maphash"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Refusals counts the positions an engine declined, by what it lacks. A refusal
// without a Reason is in none.
type Refusals struct {
	// RefusedBeaver, RefusedTable and RefusedRange count ReasonBeaver,
	// ReasonTable and ReasonRange.
	RefusedBeaver int `json:"refusedBeaver,omitempty"`
	RefusedTable  int `json:"refusedTable,omitempty"`
	RefusedRange  int `json:"refusedRange,omitempty"`
}

// Count adds one refusal.
func (r *Refusals) Count(reason Reason) {
	switch reason {
	case ReasonBeaver:
		r.RefusedBeaver++
	case ReasonTable:
		r.RefusedTable++
	case ReasonRange:
		r.RefusedRange++
	}
}

// Add adds o's refusals.
func (r *Refusals) Add(o Refusals) {
	r.RefusedBeaver += o.RefusedBeaver
	r.RefusedTable += o.RefusedTable
	r.RefusedRange += o.RefusedRange
}

// Total is how many positions it counts.
func (r Refusals) Total() int { return r.RefusedBeaver + r.RefusedTable + r.RefusedRange }

// RefusalMemo remembers the positions a pass declined for as long as the
// process lives, so that the next one, which finds them still without an
// analysis, neither searches them again nor reports them as news, and still
// tells why. The zero
// value is ready; safe for concurrent use.
type RefusalMemo struct {
	mu sync.Mutex
	// seen is keyed by hashes: a library may have a million positions refused.
	seen map[uint64]Reason
	seed maphash.Seed
}

func (m *RefusalMemo) key(library string, pos domain.Position, s Settings, metID int64) uint64 {
	if m.seen == nil {
		m.seen, m.seed = map[uint64]Reason{}, maphash.MakeSeed()
	}
	s.Candidates = 0
	return maphash.Comparable(m.seed, struct {
		library string
		pos     domain.Position
		s       Settings
		metID   int64
	}{library, pos, s, metID})
}

// Note records that s declined pos in library under its table metID, and why.
func (m *RefusalMemo) Note(library string, pos domain.Position, s Settings, metID int64, why Reason) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := m.key(library, pos, s, metID)
	m.seen[k] = why
}

// Known is the reason Note was given for the same position, false when it was
// not called for it.
func (m *RefusalMemo) Known(library string, pos domain.Position, s Settings, metID int64) (Reason, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	why, ok := m.seen[m.key(library, pos, s, metID)]
	return why, ok
}
