package storage

import "context"

// MoveVerification is whether one Move of a Match was verified by the person who
// transcribed it: typed, corrected, or accepted on its own after the assistant
// proposed it (ADR-0126 rule 5). A Move is named by its game's number and its own
// number in that game, which a rewrite of the Match keeps.
type MoveVerification struct {
	GameNumber int32 `json:"gameNumber"`
	MoveNumber int32 `json:"moveNumber"`
	Verified   bool  `json:"verified"`
}

// MoveVerificationStore keeps the verified bit of the Moves of a transcribed
// Match, the data local learning reads (ADR-0126 rule 9). It changes neither an
// analysis, nor a statistic, nor the .mat; it is never exported nor journaled —
// it belongs to the library the transcription was finished in (ADR-0007). A Move
// without a row is unknown: imported, or transcribed before the bit existed.
type MoveVerificationStore interface {
	// SetMatchVerification replaces the bits of the Match's Moves by these; a
	// Move none of them names has none left. ErrNotFound when the Match does
	// not exist in the scope.
	SetMatchVerification(ctx context.Context, scope string, matchID int64, moves []MoveVerification) error
	// MatchVerification lists the bits of the Match's Moves, by game then
	// move number; empty when the Match has none.
	MatchVerification(ctx context.Context, scope string, matchID int64) ([]MoveVerification, error)
}

// MoveVerificationProvider is implemented by the Stores of a backend that keeps
// the verified bits (the remote client does not).
type MoveVerificationProvider interface {
	MoveVerifications() MoveVerificationStore
}
