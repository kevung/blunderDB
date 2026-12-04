package storage

import (
	"context"
	"iter"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// PositionStore persists backgammon positions. Positions are deduplicated by
// their Zobrist hash; Save is idempotent for an already-stored position and
// returns the existing id.
type PositionStore interface {
	// Save stores p (or returns the id of an identical existing position).
	Save(ctx context.Context, scope string, p *domain.Position) (int64, error)

	// SaveCreated is Save, and also reports whether this call inserted the
	// row. The answer comes from the write itself, not from a lookup before
	// it, so of two concurrent saves of the same position exactly one is told
	// created: the caller that may undo its save is the one that made it.
	SaveCreated(ctx context.Context, scope string, p *domain.Position) (id int64, created bool, err error)

	// SaveMany is SaveCreated for each of ps, in order, in as few round trips
	// as the backend allows: ids[i] and created[i] answer for ps[i], and each
	// ps[i] is updated as SaveCreated updates it. Two of ps with one hash
	// share an id, and only the first can be created. A bulk copy calls it so
	// as not to pay one round trip per position.
	SaveMany(ctx context.Context, scope string, ps []*domain.Position) (ids []int64, created []bool, err error)

	// Reinstate stores p again under its own id p.ID, for a position deleted
	// earlier and put back from the trash: what named it by id finds it
	// again. When p's Zobrist hash is stored already in scope, that row is
	// kept and its id returned, created false — the position is one per
	// hash. The id must be one the store issued — ErrInvalid otherwise — and
	// free: ErrConflict when a position of any scope holds it. Neither error
	// spoils an enclosing transaction, so the caller can fall back on
	// SaveCreated. On success p is updated as SaveCreated updates it.
	Reinstate(ctx context.Context, scope string, p *domain.Position) (id int64, created bool, err error)

	// RaiseFlag raises the source-tool study mark on the stored position that
	// p hashes to, and reports whether this call raised it: false when it was
	// already set or when no such position is stored. The mark is only ever
	// set, never cleared (ADR-0006).
	RaiseFlag(ctx context.Context, scope string, p *domain.Position) (bool, error)

	// SetIndividuallyImported sets or lifts the "brought in by hand" mark of
	// the position id and nothing else: no match_stats row, no analysis and no
	// move is touched, unlike Update. Idempotent; ErrNotFound when the
	// position is not in the scope. The mark is sticky for imports (ADR-0001);
	// this is the one deliberate way to lift it.
	SetIndividuallyImported(ctx context.Context, scope string, id int64, value bool) error

	// Update overwrites the stored position with the same id as p.
	// ErrScoreOfPlayedPosition when p would give a position played in a
	// match other distances to victory than its game's; the row is left as it was.
	Update(ctx context.Context, scope string, p *domain.Position) error

	// Load returns the position with the given id, or ErrNotFound.
	Load(ctx context.Context, scope string, id int64) (*domain.Position, error)

	// Exists reports whether a position with the given Zobrist hash is stored,
	// returning its id when found.
	Exists(ctx context.Context, scope string, zobrist uint64) (id int64, found bool, err error)

	// ExistsMany is Exists for several hashes in one read: the id of each
	// stored hash, keyed by hash; a hash not stored is absent from the map.
	ExistsMany(ctx context.Context, scope string, zobrists []uint64) (map[uint64]int64, error)

	// Delete removes the position with the given id (analysis, comments and
	// collection links cascade).
	Delete(ctx context.Context, scope string, id int64) error

	// HoldForDelete keeps out, until the transaction it runs in ends, every
	// write that would change what Delete(id) removes, so that what a caller
	// reads of the position afterwards is what its Delete takes; ErrNotFound
	// when there is no such position. A SQLite transaction holds the
	// database's write lock already; PostgreSQL takes the guard a first
	// analysis waits on, then locks the position row (every new row naming it
	// waits on it through its foreign key) and the rows that change in place,
	// its analysis and comments. Outside a transaction it holds nothing.
	HoldForDelete(ctx context.Context, scope string, id int64) error

	// List streams stored positions.
	List(ctx context.Context, scope string, opts ListOpts) iter.Seq2[*domain.Position, error]

	// ListIDs returns the ids of the stored positions, in List's order and
	// bounded the same way by opts. It is the cheap face of List: a client
	// that browses a library keeps this list and fetches the positions it
	// shows with LoadByIDs, instead of materialising every row up front.
	ListIDs(ctx context.Context, scope string, opts ListOpts) ([]int64, error)

	// Count returns how many positions ListIDs would return unbounded. With
	// ListIDs windows and IndexOf it lets a client browse a library of any
	// size while holding only the window it shows.
	Count(ctx context.Context, scope string) (int, error)

	// IndexOf returns the rank of id in ListIDs's order (0 for the first
	// position), or found=false when no such position is stored.
	IndexOf(ctx context.Context, scope string, id int64) (index int, found bool, err error)

	// LoadByIDs returns the positions whose ids are listed, in the order the
	// caller gave them, in one round trip per batch rather than one per id.
	// Unknown ids are skipped rather than failing the call: callers hand
	// over lists gathered earlier (a search result, a saved selection, an id
	// window from ListIDs), and a position deleted in between is not a
	// reason to fail — or lose the rest of — the batch.
	LoadByIDs(ctx context.Context, scope string, ids []int64) ([]domain.Position, error)

	// ReclassifyDerived recomputes the derived phase of every position whose
	// stored value disagrees with engine.ClassifyGamePhase, and returns how
	// many rows changed (ADR-0035): the phase is derived, never edited.
	// `blunderdb repair`, the 2.19.0 migration and
	// /v1/positions.reclassifyPhases run it; idempotent.
	ReclassifyDerived(ctx context.Context, scope string) (int, error)

	// RepairCrawfordSentinel rewrites the away score of every position that
	// carries the ambiguous `1` although the game it was imported from is a
	// post-Crawford one, and returns how many rows changed (ADR-0045 §7).
	// The away score is part of the Zobrist hash, so the row is REHASHED,
	// merging into an already-correct twin when one exists.
	//
	// A position no game points at is corrected only on the proof of the XGID
	// its analysis keeps (see sqlshared.RepairCrawfordSentinel).
	//
	// Run by `blunderdb repair` and /v1/positions.repairCrawford, never
	// automatically; idempotent.
	RepairCrawfordSentinel(ctx context.Context, scope string) (int, error)
}

// Finding "positions like this one" is NOT here, and that is deliberate: it is
// SearchStore.Rank. Ranking by distance in plays is a search that happens to
// be ordered, so it shares the filters, the Go-side predicates and the paging
// of every other search rather than owning a second scan of the position
// table with its own half of the grammar (ADR-0112).

// SimilarPosition is one neighbour and how far it stands, in plays: the
// fewest legal rolls, played by alternating sides, separating its checkers
// from the target's (engine/reach).
type SimilarPosition struct {
	Position domain.Position `json:"position"`
	Distance int             `json:"distance"`
}

// SaveEach is SaveMany as a loop of SaveCreated, for a backend for which one
// round trip per position costs little or for which no batch exists.
func SaveEach(ctx context.Context, store PositionStore, scope string, ps []*domain.Position) ([]int64, []bool, error) {
	ids := make([]int64, len(ps))
	created := make([]bool, len(ps))
	for i, p := range ps {
		id, c, err := store.SaveCreated(ctx, scope, p)
		if err != nil {
			return nil, nil, err
		}
		ids[i], created[i] = id, c
	}
	return ids, created, nil
}

// SaveIndividual stores a position the user brought on its own — written on
// the board, pasted, read back from a printed list — rather than as part of a
// match: it raises the sticky provenance flag, outside the Zobrist hash
// (ADR-0028), which SaveCreated ORs into a row a match already brought in,
// and reports whether the position is new.
func SaveIndividual(ctx context.Context, store PositionStore, scope string, p *domain.Position) (id int64, created bool, err error) {
	p.IndividuallyImported = true
	return store.SaveCreated(ctx, scope, p)
}
