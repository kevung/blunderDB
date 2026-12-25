package evalmap

import (
	"container/list"
	"sync"
	"unsafe"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// Cache keeps the phases of roll and score maps already computed, so that
// the same question is answered without a search: a map asked again, or a map
// at a depth an earlier, deeper map passed through.
//
// A phase is kept under everything its values depend on, and nothing else is
// trusted to coincide:
//
//   - the scope, so that two tenants of the daemon never share an entry, nor
//     learn from a fast answer what another one studied;
//   - the position, every field but those that only record where it came from
//     (ID, IndividuallyImported, Flagged): a field added to domain.Position
//     joins the key by itself;
//   - the match equity table by its digest (nil is the built-in table), where
//     the engine values with it;
//   - the settings the phase ran with, whole: engine, level, pruning width;
//   - the kind of map and, for a score map, the match length.
//
// The networks are fixed for the life of the process, which is the life of the
// cache. The executor is not in the key: the map does not depend on it.
//
// Memory is bounded by an estimate of the entries' size; the least recently
// used are dropped first. A Cache is safe for concurrent use; two calls
// computing the same phase at once both search, and the later one is kept.
type Cache struct {
	mu      sync.Mutex
	budget  int64
	used    int64
	order   *list.List // front: most recently used
	entries map[cacheKey]*list.Element
}

// DefaultCacheBytes is the budget of the process's Cache: a few
// thousand roll maps, or a few hundred full 15-point score maps.
const DefaultCacheBytes = 32 << 20

// NewCache is an empty cache holding about budget bytes of maps.
func NewCache(budget int64) *Cache {
	return &Cache{budget: budget, order: list.New(), entries: map[cacheKey]*list.Element{}}
}

var processMaps = sync.OnceValue(func() *Cache { return NewCache(DefaultCacheBytes) })

// Process is the process's cache, the one the desktop app, the CLI and the
// daemon compute their maps through.
func Process() *Cache { return processMaps() }

const (
	rollMapKind = iota + 1
	scoreMapKind
)

type cacheKey struct {
	scope  string
	kind   int
	pos    domain.Position
	met    string
	at     analyst.Settings
	length int
}

type mapEntry struct {
	key   cacheKey
	rows  []RollMapRow
	cells []ScoreMapCell
	cost  int64
}

// keyPosition drops the fields that record a position's provenance, not its
// game.
func keyPosition(pos domain.Position) domain.Position {
	pos.ID = 0
	pos.IndividuallyImported = false
	pos.Flagged = false
	return pos
}

// keyMET is the digest of the table the engine of s values with: nothing for
// one that has its own, whatever the library's is.
func keyMET(met *engine.MET, s analyst.Settings) string {
	e, _, err := s.Resolve()
	if err != nil || !e.Capabilities().MET {
		return ""
	}
	return met.Digest()
}

func rollMapKey(scope string, pos domain.Position, met *engine.MET, s analyst.Settings) cacheKey {
	return cacheKey{scope: scope, kind: rollMapKind, pos: keyPosition(pos), met: keyMET(met, s), at: s}
}

func scoreMapKey(scope string, pos domain.Position, met *engine.MET, length int, s analyst.Settings) cacheKey {
	return cacheKey{scope: scope, kind: scoreMapKind, pos: keyPosition(pos), met: keyMET(met, s), at: s, length: length}
}

func (c *Cache) rows(k cacheKey) ([]RollMapRow, bool) {
	e, ok := c.get(k)
	if !ok {
		return nil, false
	}
	return cloneRows(e.rows), true
}

func (c *Cache) cells(k cacheKey) ([]ScoreMapCell, bool) {
	e, ok := c.get(k)
	if !ok {
		return nil, false
	}
	return cloneCells(e.cells), true
}

func (c *Cache) putRows(k cacheKey, rows []RollMapRow) {
	if c == nil {
		return
	}
	cost := entryOverhead(k)
	for _, r := range rows {
		cost += 96 + int64(len(r.Move))
	}
	c.put(&mapEntry{key: k, rows: cloneRows(rows), cost: cost})
}

func (c *Cache) putCells(k cacheKey, cells []ScoreMapCell) {
	if c == nil {
		return
	}
	cost := entryOverhead(k)
	for _, x := range cells {
		cost += 192 + int64(len(x.Move)+len(x.SecondMove)+len(x.Reason)+len(x.Verdict))
	}
	c.put(&mapEntry{key: k, cells: cloneCells(cells), cost: cost})
}

// entryOverhead is what an entry costs besides its rows or cells: the key,
// held twice (in the index and in the entry), its scope, the list element and
// the map slot.
func entryOverhead(k cacheKey) int64 {
	return 2*int64(unsafe.Sizeof(k)+uintptr(len(k.scope))) + 128
}

func (c *Cache) get(k cacheKey) (*mapEntry, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.entries[k]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(el)
	return el.Value.(*mapEntry), true
}

func (c *Cache) put(e *mapEntry) {
	if e.cost > c.budget {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[e.key]; ok {
		c.used -= el.Value.(*mapEntry).cost
		c.order.Remove(el)
	}
	c.entries[e.key] = c.order.PushFront(e)
	c.used += e.cost
	for c.used > c.budget {
		last := c.order.Back()
		old := last.Value.(*mapEntry)
		c.order.Remove(last)
		delete(c.entries, old.key)
		c.used -= old.cost
	}
}

// Len is the number of phases held.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// cloneRows copies rows down to their pointers, so that neither a caller nor
// the cache can change what the other holds.
func cloneRows(rows []RollMapRow) []RollMapRow {
	out := make([]RollMapRow, len(rows))
	for i, r := range rows {
		if r.MarketLost != nil {
			v := *r.MarketLost
			r.MarketLost = &v
		}
		out[i] = r
	}
	return out
}

func cloneCells(cells []ScoreMapCell) []ScoreMapCell {
	out := make([]ScoreMapCell, len(cells))
	for i, x := range cells {
		x.SecondEquity = clonePtr(x.SecondEquity)
		x.Gap = clonePtr(x.Gap)
		out[i] = x
	}
	return out
}

func clonePtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
