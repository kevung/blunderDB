package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// Anki / FSRS: every method takes d.mu and delegates to d.store.Anki() with
// the wrapper's implicit scope; SQL and scheduling live in the storage backends.

// CreateAnkiDeck creates a new spaced repetition deck
func (d *Database) CreateAnkiDeck(name, description, sourceType string, sourceID int64, sourceCommand string) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return 0, fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().CreateDeck(context.Background(), "", name, description, sourceType, sourceID, sourceCommand)
}

// GetAllAnkiDecks returns all Anki decks with card counts. The result is
// never nil: the GUI iterates it straight from JSON.
func (d *Database) GetAllAnkiDecks() ([]AnkiDeck, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}

	decks := []AnkiDeck{}
	for dk, err := range d.store.Anki().ListDecks(context.Background(), "") {
		if err != nil {
			return nil, err
		}
		decks = append(decks, *dk)
	}
	return decks, nil
}

// UpdateAnkiDeck updates name and description of a deck
func (d *Database) UpdateAnkiDeck(id int64, name, description string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().UpdateDeck(context.Background(), "", id, name, description)
}

// UpdateAnkiDeckParams updates the scheduling settings of a deck: its values
// and the names of those it owns, the others following the library defaults
// (ADR-0123).
//
// A nil limit means no limit; a pointer to 0 means a limit that serves no card
// (ADR-0026 rule 3) — hence a pointer, not a sentinel, across the Wails
// boundary.
func (d *Database) UpdateAnkiDeckParams(id int64, settings domain.AnkiDeckSettings) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().UpdateDeckParams(context.Background(), "", id, settings)
}

// GetAnkiDefaults returns the library's spaced-repetition defaults.
func (d *Database) GetAnkiDefaults() (domain.AnkiSettings, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return domain.DefaultAnkiSettings(), nil
	}
	return d.store.Anki().AnkiDefaults(context.Background(), "")
}

// SaveAnkiDefaults records the library's spaced-repetition defaults; every
// deck follows them for the settings it does not own.
func (d *Database) SaveAnkiDefaults(settings domain.AnkiSettings) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().SaveAnkiDefaults(context.Background(), "", settings)
}

// DeleteAnkiDeck deletes a deck and all its cards
func (d *Database) DeleteAnkiDeck(id int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().DeleteDeck(context.Background(), "", id)
}

// SyncAnkiDeck populates cards from the deck's source (collection or search).
// A deck fed by a living collection re-evaluates its query here, and the
// report says whether the declared ceiling cut it short.
func (d *Database) SyncAnkiDeck(deckID int64) (*storage.DeckSync, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	return storage.SyncDeck(context.Background(), d.store, "", deckID)
}

// SyncAnkiDeckWithPositions syncs a deck with explicit position IDs (for search-based decks)
func (d *Database) SyncAnkiDeckWithPositions(deckID int64, positionIDs []int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().SyncWithPositions(context.Background(), "", deckID, positionIDs)
}

// GetAnkiDeckPositions returns all positions associated with a deck's cards.
func (d *Database) GetAnkiDeckPositions(deckID int64) ([]Position, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}

	var positions []Position
	for pos, err := range d.store.Anki().DeckPositions(context.Background(), "", deckID) {
		if err != nil {
			return nil, err
		}
		positions = append(positions, *pos)
	}
	return positions, nil
}

// ListAnkiDeckPositionIDs returns the window [offset, offset+limit) of the
// position ids a deck links, in GetAnkiDeckPositions's order; limit <= 0 means
// up to the end. With CountAnkiDeckPositions and IndexOfAnkiDeckPosition the
// GUI browses a deck by windows, never holding it whole.
func (d *Database) ListAnkiDeckPositionIDs(deckID int64, offset, limit int) ([]int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().DeckPositionIDs(context.Background(), "", deckID, storage.ListOpts{Offset: offset, Limit: limit})
}

// CountAnkiDeckPositions returns how many positions a deck links.
func (d *Database) CountAnkiDeckPositions(deckID int64) (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return 0, fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().DeckPositionCount(context.Background(), "", deckID)
}

// IndexOfAnkiDeckPosition returns the rank of a position in
// ListAnkiDeckPositionIDs's order, or -1 when the deck does not link it.
func (d *Database) IndexOfAnkiDeckPosition(deckID, positionID int64) (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return -1, fmt.Errorf("no database is currently open")
	}
	index, found, err := d.store.Anki().IndexOfDeckPosition(context.Background(), "", deckID, positionID)
	if err != nil || !found {
		return -1, err
	}
	return index, nil
}

// ListAnkiDeckFilteredPositionIDs, CountAnkiDeckFilteredPositions and
// IndexOfAnkiDeckFilteredPosition browse the positions behind one of a deck's
// counters (domain.AnkiCardFilter: "", "new", "learning", "review", "due",
// "unseen", "pastDue"), so a number the GUI shows opens exactly the positions
// it counts.
func (d *Database) ListAnkiDeckFilteredPositionIDs(deckID int64, filter string, offset, limit int) ([]int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().FilteredDeckPositionIDs(context.Background(), "", deckID, domain.AnkiCardFilter(filter), storage.ListOpts{Offset: offset, Limit: limit})
}

// CountAnkiDeckFilteredPositions returns how many positions the cards one
// counter counts link.
func (d *Database) CountAnkiDeckFilteredPositions(deckID int64, filter string) (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return 0, fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().FilteredDeckPositionCount(context.Background(), "", deckID, domain.AnkiCardFilter(filter))
}

// IndexOfAnkiDeckFilteredPosition returns the rank of a position in
// ListAnkiDeckFilteredPositionIDs's order, or -1 when the filter leaves it out.
func (d *Database) IndexOfAnkiDeckFilteredPosition(deckID int64, filter string, positionID int64) (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return -1, fmt.Errorf("no database is currently open")
	}
	index, found, err := d.store.Anki().IndexOfFilteredDeckPosition(context.Background(), "", deckID, domain.AnkiCardFilter(filter), positionID)
	if err != nil || !found {
		return -1, err
	}
	return index, nil
}

// GetAnkiDeckStats returns review statistics for a deck. The queue counters
// leave suspended and buried cards out; TotalCount counts the whole deck.
func (d *Database) GetAnkiDeckStats(deckID int64) (AnkiDeckStats, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return AnkiDeckStats{}, fmt.Errorf("no database is currently open")
	}

	stats, err := d.store.Anki().DeckStats(context.Background(), "", deckID)
	if err != nil {
		return AnkiDeckStats{}, err
	}
	return *stats, nil
}

// GetAnkiForecast projects how many cards of a deck come due over the next
// days calendar days (offset 0 absorbing every overdue card); deckID 0 covers
// every deck.
func (d *Database) GetAnkiForecast(deckID int64, days int) ([]AnkiForecastDay, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().Forecast(context.Background(), "", deckID, days)
}

// GetNextAnkiCard returns the next card due for review in a deck, or nil when
// nothing is due (suspended and buried cards never surface here).
func (d *Database) GetNextAnkiCard(deckID int64) (*AnkiReviewCard, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}

	card, err := d.store.Anki().NextCard(context.Background(), "", deckID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}
	return card, err
}

// GetLinkedAnkiCard returns the card holding the OTHER HALF of a cube
// decision — "prend ?" after "double ?" — when it is in the same deck and due,
// or nil (the ordinary answer; the caller falls back to GetNextAnkiCard).
func (d *Database) GetLinkedAnkiCard(deckID int64, cardID int64) (*AnkiReviewCard, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}

	card, err := d.store.Anki().LinkedCard(context.Background(), "", deckID, cardID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}
	return card, err
}

// GetRandomAnkiCard returns a random card from the deck for a "cram" (free
// drill) session, ignoring the FSRS schedule and never mutating it.
//
// excludePositionID, when non-zero, is skipped so two consecutive draws don't
// repeat the same position; for a single-card deck it falls back to the full
// deck so the lone card is still served. Returns nil when the deck has no cards.
func (d *Database) GetRandomAnkiCard(deckID int64, excludePositionID int64) (*AnkiReviewCard, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}

	card, err := d.store.Anki().RandomCard(context.Background(), "", deckID, excludePositionID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}
	return card, err
}

// ReviewAnkiCard submits a review rating for a card, updates its FSRS state,
// appends the review to the deck's log, and returns the next card still due
// in the same deck (nil when none remain).
func (d *Database) ReviewAnkiCard(cardID int64, rating int) (*AnkiReviewCard, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().ReviewCard(context.Background(), "", cardID, rating)
}

// UndoAnkiReview cancels the most recent review of a card: the card takes
// back its scheduling state from before that grade and the review leaves the
// log. It returns the restored card, to be shown again; storage.ErrNoReviewToUndo
// when nothing can be undone.
func (d *Database) UndoAnkiReview(cardID int64) (*AnkiReviewCard, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().UndoReview(context.Background(), "", cardID)
}

// ResetAnkiDeck resets all cards in a deck to new state
func (d *Database) ResetAnkiDeck(deckID int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().ResetDeck(context.Background(), "", deckID)
}

// GetAnkiDeckRetention reports what a deck's review log measures against the
// target retention its owner chose.
//
// Read-only on purpose (ADR-0026 rule 5): steering the target by the
// measurement is the mechanism FSRS's authors reject.
func (d *Database) GetAnkiDeckRetention(deckID int64) (*domain.AnkiRetention, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().Retention(context.Background(), "", deckID)
}

// SetAnkiCardSuspended suspends or unsuspends one card. A suspended card stays
// in its deck and keeps its schedule, but never comes up in a session: it is
// how a card that is wrong, or not worth studying yet, is set aside without
// losing the history attached to it.
func (d *Database) SetAnkiCardSuspended(cardID int64, suspended bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().SetCardSuspended(context.Background(), "", cardID, suspended)
}

// BuryAnkiCard hides one card until the start of the next day. Unlike
// suspending, burying says nothing about the card's worth: it is for the one
// you have just seen elsewhere, or would rather not meet twice in an evening.
func (d *Database) BuryAnkiCard(cardID int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().BuryCard(context.Background(), "", cardID)
}

// RemoveAnkiCard deletes one card from its deck. The position itself is
// untouched — a deck is a study list over the library, never a copy of it.
func (d *Database) RemoveAnkiCard(cardID int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return d.store.Anki().RemoveCard(context.Background(), "", cardID)
}

// GetAnkiReviewLog returns the recorded review events, most recent first, for
// one deck (deckID 0 = every deck) and at most limit of them.
//
// The log is what the scheduler was actually told, as opposed to what it
// currently plans: the only place a grade that was entered by mistake can be
// seen at all (ADR-0026 keeps the schedule itself out of reach).
func (d *Database) GetAnkiReviewLog(deckID int64, limit int) ([]domain.AnkiReviewLog, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	var out []domain.AnkiReviewLog
	for entry, err := range d.store.Anki().ReviewLog(context.Background(), "", deckID, limit) {
		if err != nil {
			return nil, err
		}
		out = append(out, *entry)
	}
	return out, nil
}
