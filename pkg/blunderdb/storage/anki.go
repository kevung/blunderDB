package storage

import (
	"context"
	"iter"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// BuildForecast expands a sparse {day-offset → count} map into a dense slice of
// `days` AnkiForecastDay entries, one per calendar day starting at `now` (UTC),
// filling absent offsets with zero. Backends compute the offset→count map in
// SQL; this keeps the calendar-date formatting identical across them.
func BuildForecast(now time.Time, days int, counts map[int]int) []domain.AnkiForecastDay {
	day0 := now.UTC().Truncate(24 * time.Hour)
	out := make([]domain.AnkiForecastDay, days)
	for i := 0; i < days; i++ {
		out[i] = domain.AnkiForecastDay{
			Day: day0.AddDate(0, 0, i).Format("2006-01-02"),
			Due: counts[i],
		}
	}
	return out
}

// AnkiStore persists spaced-repetition decks and their FSRS review state.
type AnkiStore interface {
	CreateDeck(ctx context.Context, scope string, name, description, sourceType string, sourceID int64, sourceCommand string) (int64, error)
	ListDecks(ctx context.Context, scope string) iter.Seq2[*domain.AnkiDeck, error]
	UpdateDeck(ctx context.Context, scope string, id int64, name, description string) error
	// UpdateDeckParams writes a deck's scheduling settings: its values and the
	// names of those it owns (ADR-0123). A nil limit is "no limit"; a pointer
	// to 0 is a limit that serves no card — the two are different states
	// (ADR-0026 rule 3). It rejects settings that fail Validate.
	UpdateDeckParams(ctx context.Context, scope string, id int64, settings domain.AnkiDeckSettings) error

	// AnkiDefaults returns the library's scheduling defaults, every deck's
	// value for a setting it does not own; DefaultAnkiSettings when the
	// library never set them.
	AnkiDefaults(ctx context.Context, scope string) (domain.AnkiSettings, error)
	// SaveAnkiDefaults records the library's scheduling defaults.
	SaveAnkiDefaults(ctx context.Context, scope string, settings domain.AnkiSettings) error
	DeleteDeck(ctx context.Context, scope string, id int64) error
	ResetDeck(ctx context.Context, scope string, deckID int64) error

	// Sync reconciles a deck's cards with its source (collection or search).
	Sync(ctx context.Context, scope string, deckID int64) error

	// SyncWithPositions reconciles a deck's cards with an explicit position set.
	SyncWithPositions(ctx context.Context, scope string, deckID int64, positionIDs []int64) error

	// DeckPositions streams the positions of a deck.
	DeckPositions(ctx context.Context, scope string, deckID int64) iter.Seq2[*domain.Position, error]

	// DeckPositionIDs returns the window of the position ids a deck's cards
	// link, in DeckPositions's order; DeckPositionCount and
	// IndexOfDeckPosition complete it, so a deck is browsed by windows and
	// never loaded whole. A score card links no position and is not counted.
	DeckPositionIDs(ctx context.Context, scope string, deckID int64, opts ListOpts) ([]int64, error)
	DeckPositionCount(ctx context.Context, scope string, deckID int64) (int, error)
	IndexOfDeckPosition(ctx context.Context, scope string, deckID, positionID int64) (int, bool, error)

	// FilteredDeckPositionIDs, FilteredDeckPositionCount and
	// IndexOfFilteredDeckPosition are the same window, count and rank over
	// the cards one counter counts (domain.AnkiCardFilter): the count equals
	// the counter of DeckStats or ListDecks it names, on a deck of position
	// cards. An unknown filter is storage.ErrInvalid.
	FilteredDeckPositionIDs(ctx context.Context, scope string, deckID int64, filter domain.AnkiCardFilter, opts ListOpts) ([]int64, error)
	FilteredDeckPositionCount(ctx context.Context, scope string, deckID int64, filter domain.AnkiCardFilter) (int, error)
	IndexOfFilteredDeckPosition(ctx context.Context, scope string, deckID int64, filter domain.AnkiCardFilter, positionID int64) (int, bool, error)

	// DeckStats returns the review counters for a deck.
	DeckStats(ctx context.Context, scope string, deckID int64) (*domain.AnkiDeckStats, error)

	// Forecast projects how many cards come due over the next `days` calendar
	// days (offset 0 absorbs overdue cards). A deckID of 0 spans every deck in
	// the tenant. The returned slice has one entry per day, including zeros.
	Forecast(ctx context.Context, scope string, deckID int64, days int) ([]domain.AnkiForecastDay, error)

	// ReviewsByGameType counts the POSITIONS reviewed since `since` (an ISO
	// date), grouped by the position's derived plan of play. Positions, not
	// reviews: repetitions of one card must not look like coverage.
	ReviewsByGameType(ctx context.Context, scope string, since string) (map[string]int, error)

	// LinkedCard returns the card of the same deck holding the OTHER HALF of
	// a cube decision — "take?" after "double?" — when that half is due and
	// available, or ErrNotFound when there is nothing to chain.
	//
	// The pairing is derived from the match data (two move rows of the same
	// game at the same move number), never stored, since a re-import can
	// change it. Chaining ORDERS the due set and advances no schedule: forcing
	// a card out of its turn would falsify FSRS.
	LinkedCard(ctx context.Context, scope string, deckID, cardID int64) (*domain.AnkiReviewCard, error)

	// NextCard returns the next card due for review in a deck, or ErrNotFound.
	NextCard(ctx context.Context, scope string, deckID int64) (*domain.AnkiReviewCard, error)

	// RandomCard draws one card of a deck at random for a cram (free drill)
	// session. Cram ignores the FSRS schedule — due date, state, suspension
	// and burial alike — and never mutates it: the user practises any position
	// on demand without disturbing the review plan. excludePositionID, when
	// non-zero, is skipped so two consecutive draws don't repeat; a deck whose
	// only card is the excluded one still serves it. Returns ErrNotFound for
	// an empty deck.
	RandomCard(ctx context.Context, scope string, deckID, excludePositionID int64) (*domain.AnkiReviewCard, error)

	// ReviewCard records a review rating and returns the next card to review.
	ReviewCard(ctx context.Context, scope string, cardID int64, rating int) (*domain.AnkiReviewCard, error)

	// UndoReview cancels the most recent review of a card: the card takes
	// back the scheduling state it had before that grade (due, stability,
	// difficulty, intervals, reps, lapses, state, last review) and the review
	// leaves the log. Repeated, it walks further back. It returns the
	// restored card, ErrNotFound for an unknown card and ErrNoReviewToUndo
	// when no review of the card kept its prior state.
	UndoReview(ctx context.Context, scope string, cardID int64) (*domain.AnkiReviewCard, error)

	// SetCardSuspended suspends or unsuspends a card. A suspended card never
	// surfaces for review until it is unsuspended.
	SetCardSuspended(ctx context.Context, scope string, cardID int64, suspended bool) error

	// BuryCard hides a card until the start of the next day, after which it is
	// available for review again.
	BuryCard(ctx context.Context, scope string, cardID int64) error

	// RemoveCard deletes a single card from its deck.
	RemoveCard(ctx context.Context, scope string, cardID int64) error

	// DeckCards streams a deck's cards with their scheduling state, in id
	// order. It is how an export carries a review history along with its
	// deck; ErrNotFound is not raised for an unknown deck, which lists nothing.
	DeckCards(ctx context.Context, scope string, deckID int64) iter.Seq2[*domain.AnkiCard, error]

	// ReviewLog streams the recorded review events, most recent first. A deckID
	// of 0 spans every deck in the tenant; limit <= 0 means no limit.
	ReviewLog(ctx context.Context, scope string, deckID int64, limit int) iter.Seq2[*domain.AnkiReviewLog, error]

	// Retention reports what a deck's review log measures against the target
	// the user set. It reads and never writes (ADR-0026 rule 5). Returns
	// ErrNotFound for an unknown deck.
	Retention(ctx context.Context, scope string, deckID int64) (*domain.AnkiRetention, error)
}
