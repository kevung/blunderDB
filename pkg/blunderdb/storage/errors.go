package storage

import (
	"errors"
	"fmt"
)

// Typed sentinel errors returned by Storage implementations. They map onto a
// closed set of categories so callers (the HTTP layer included) can branch
// without inspecting backend-specific error strings.
//
// Use errors.Is to test them; implementations should wrap them with %w to add
// context.
var (
	// ErrNotFound — the requested row does not exist.
	ErrNotFound = errors.New("storage: not found")

	// ErrConflict — the operation violates a uniqueness or referential
	// constraint (e.g. a duplicate Zobrist hash, a duplicate match import).
	ErrConflict = errors.New("storage: conflict")

	// ErrInvalid — the request is malformed or fails validation before it
	// reaches the backend.
	ErrInvalid = errors.New("storage: invalid argument")

	// ErrInternal — an unexpected backend failure.
	ErrInternal = errors.New("storage: internal error")

	// ErrBusy — another writer held the database past the backend's wait:
	// nothing was written, and the same request may succeed when retried.
	ErrBusy = errors.New("storage: busy")

	// ErrUnsupported — the backend does not serve this method (the remote
	// backend, for a method with no /v1 route). It also matches ErrInternal.
	ErrUnsupported = errors.New("storage: method not served by this backend")
)

// The refusals of MatchStore.SwapPlayers. Both match ErrInvalid; their
// messages are part of the contract — the GUI recognises them to translate
// them.
var (
	// ErrSwapDraftOpen — a Transcription draft is open on the match: its
	// Finish would replace the match in the order the draft holds, and
	// silently undo the swap.
	ErrSwapDraftOpen = fmt.Errorf("%w: a transcription draft is open on the match", ErrInvalid)

	// ErrSwapPlayedHere — the match was played here, in a Duel: its origin
	// (the Start XGID, the seat that ran over time, the declared Bots, the
	// seed contributions) names the seats as they were played (ADR-0072
	// rule 5).
	ErrSwapPlayedHere = fmt.Errorf("%w: the match was played here, under arbitration", ErrInvalid)
	// ErrScoreOfPlayedPosition — PositionStore.Update would give a position
	// played in a match other distances to victory than its game's: the
	// score of a played position is the game's, and the search reads it there.
	// The message is part of the contract: the GUI recognises the refusal by it.
	ErrScoreOfPlayedPosition = fmt.Errorf("%w: the position was played in a match, its score is the game's", ErrInvalid)
)

// ErrUndecodableAnalysis is what AnalysisStore.Merge returns when the
// analysis it holds for the position cannot be decoded: nothing is written,
// and a caller merging a whole library leaves that position's analysis as it
// is rather than failing the rest.
var ErrUndecodableAnalysis = errors.New("storage: stored analysis cannot be decoded")

// DuplicatePositionError is what PositionStore.Update returns when the edited
// position has become identical (same Zobrist hash) to another stored one.
// Positions are identified by that hash, so the update would create a second
// row for one position; it is refused and the row is left as it was. It
// matches ErrConflict under errors.Is; ExistingID names the row the user can
// go to instead. The message is part of the contract — the GUI reads the id
// out of it to translate it.
type DuplicatePositionError struct {
	ExistingID int64
}

func (e *DuplicatePositionError) Error() string {
	return fmt.Sprintf("this position already exists (id %d)", e.ExistingID)
}

// ErrorDetails hands the existing row's id to the daemon's error envelope,
// so a client of /v1 — storage/remote among them — can name it too.
func (e *DuplicatePositionError) ErrorDetails() map[string]any {
	return map[string]any{"existingId": e.ExistingID}
}

// Is makes errors.Is(err, ErrConflict) true for a duplicate position.
func (e *DuplicatePositionError) Is(target error) bool { return target == ErrConflict }

// ErrNoReviewToUndo — AnkiStore.UndoReview found no review of the card whose
// prior state was kept: the card was never graded, every grade was already
// undone, or the remaining one predates the snapshot (an older library, an
// imported history). It matches ErrConflict; its message is part of the
// contract — the GUI recognises it to translate it.
var ErrNoReviewToUndo = fmt.Errorf("%w: the card has no review to undo", ErrConflict)

// ErrCursorStale: the cursor was issued by a journal this one is not (a backup
// restored into another cluster). Nothing can be read after it: start again
// from the zero Cursor, which an import absorbs without harm.
var ErrCursorStale = errors.New("storage: journal cursor no longer valid")

// ErrJournalOff: this library keeps no change journal, by choice (a public
// library, a reference file), so it does not synchronize.
var ErrJournalOff = errors.New("storage: this library keeps no change journal")
