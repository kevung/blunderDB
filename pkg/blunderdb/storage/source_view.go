package storage

import "context"

// SourceViewStore keeps, per position, the side of its screen where the
// software the position was pasted from drew the player on roll
// (domain.SourceMoverSideBottom or domain.SourceMoverSideTop). A display
// property: never in the Zobrist hash, never a retention reason, never
// exported nor journaled — it belongs to the library the paste happened in.
type SourceViewStore interface {
	// SourceMoverSide is the side recorded for the position, "" when none;
	// ErrNotFound when the position does not exist in the scope.
	SourceMoverSide(ctx context.Context, scope string, positionID int64) (string, error)
	// SetSourceMoverSide records side for the position, replacing any earlier
	// one (the last paste wins); "" clears it. Any other value is ErrInvalid.
	SetSourceMoverSide(ctx context.Context, scope string, positionID int64, side string) error
}

// SourceViewProvider is implemented by the Stores of a backend that keeps
// source orientations (the remote client does not).
type SourceViewProvider interface {
	PositionSourceViews() SourceViewStore
}
