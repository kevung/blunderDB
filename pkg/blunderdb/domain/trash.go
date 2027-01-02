package domain

import "encoding/json"

// The trash (ADR-0036) is a SNAPSHOT, not a soft-delete flag: the delete
// really happens after a JSON copy is written, so no search filter, statistic
// or retention predicate has to honour a `deleted_at` column.

// TrashKind names what a trash entry holds.
type TrashKind string

const (
	// TrashPosition — a position, with enough of it to be re-saved. Restoring
	// re-Saves it, so the Zobrist deduplication decides where it lands: onto
	// the row that already holds the position if one came back meanwhile,
	// onto a NEW row otherwise. The id is not preserved (AUTOINCREMENT does
	// not reuse it); the position, its analysis and its comments are.
	TrashPosition TrashKind = "position"
	// TrashCollection — a collection with its membership, so restoring gives
	// back the list and not just the name. A member position that has since
	// been deleted is simply absent on restore.
	TrashCollection TrashKind = "collection"
	// TrashComment — one comment entry, with its position and its origin.
	TrashComment TrashKind = "comment"
	// TrashAnkiCard — one card's scheduling state, so restoring puts it back
	// where FSRS had it rather than as new.
	TrashAnkiCard TrashKind = "anki_card"
	// TrashRencontre — a Rencontre with the Tournaments it held. Deleting it
	// detached them (they keep their Direction, log and tables); restoring
	// attaches again those still free.
	TrashRencontre TrashKind = "rencontre"
	// TrashMatch — a match with its games, moves and move analyses, and every
	// position its moves reached, with their analyses and comments: the
	// positions only this match held are purged with it, and they carry the
	// source file's notes. Restoring re-Saves the positions (Zobrist decides
	// where each lands, as for TrashPosition) and puts the match back under
	// its own id and import date.
	TrashMatch TrashKind = "match"
)

// TrashEntry is one deleted thing, kept so it can be put back.
type TrashEntry struct {
	ID   int64     `json:"id"`
	Kind TrashKind `json:"kind"`
	// Label is what the trash list shows: "Position 412", a collection's name.
	// Built when the entry is written, because the thing it describes is gone
	// by the time anyone reads it.
	Label string `json:"label"`
	// DeletedAt is when it was deleted, as the backend spells a timestamp.
	DeletedAt string `json:"deletedAt"`
	// Payload is everything needed to put it back, as JSON. Its shape depends
	// on Kind and is this package's business — see TrashPositionPayload and
	// its siblings.
	Payload json.RawMessage `json:"payload"`
}

// TrashPositionPayload is what a deleted position keeps.
//
// The analyses and comments that cascaded off the position are carried too.
// Membership of collections and Anki decks is not: those rows belong to the
// collection and the deck, and the cascade already removed them.
type TrashPositionPayload struct {
	// UUID is the position's identifier, given back at restore; absent from
	// a snapshot taken before identifiers existed (the restore then draws one).
	UUID     string            `json:"uuid,omitempty"`
	Position Position          `json:"position"`
	Analysis *PositionAnalysis `json:"analysis,omitempty"`
	// SchemaVersion is the schema Analysis was written under, "" from a
	// release that did not say: an upgrade repairs the rows of the library,
	// not its trash, so a restore does it (former.Analysis).
	SchemaVersion string         `json:"schemaVersion,omitempty"`
	Comments      []CommentEntry `json:"comments,omitempty"`
	// CommentUUIDs are the identifiers of Comments, by comment id.
	CommentUUIDs map[int64]string `json:"commentUuids,omitempty"`
	// MET is the table the analysis was valued with, 0 for the built-in one.
	// Tables are never deleted, so the id still names it at restore.
	MET int64 `json:"met,omitempty"`
	// StudiedAt is when the position was marked studied (Unix seconds), 0
	// for never; the mark cascades off the position.
	StudiedAt int64 `json:"studiedAt,omitempty"`
	// TrainingItemIDs are the quiz answers given on the position; the delete
	// leaves them without one, a restore ties them to it again.
	TrainingItemIDs []int64 `json:"trainingItemIds,omitempty"`
	// PublicID is the label the position carried; it goes with its row.
	PublicID string `json:"publicId,omitempty"`
	// Drawing is the marks laid over the position; the cascade drops them.
	Drawing []DrawingMark `json:"drawing,omitempty"`
	// DerivedFrom is the link to the position this one came from, and
	// Variants the ids of the positions that derive from it: the cascade
	// drops both kinds of row.
	DerivedFrom *Derivation `json:"derivedFrom,omitempty"`
	Variants    []Derived   `json:"variants,omitempty"`
	// PartFacts is what the library knew of the drawing and the link when the
	// position went: an erasure has no content but this, and a link still
	// waiting for its origin lives only here.
	PartFacts []TrashPartFact `json:"partFacts,omitempty"`
}

// TrashPartFact is a storage.PartFact without the position it belongs to.
type TrashPartFact struct {
	Part          string `json:"part"`
	At            string `json:"at"`
	PendingOrigin string `json:"pendingOrigin,omitempty"`
	PendingMove   string `json:"pendingMove,omitempty"`
}

// Derived is one variant of a position and the move that led to it.
type Derived struct {
	ID   int64  `json:"id"`
	Move string `json:"move,omitempty"`
}

// TrashCollectionPayload is what a deleted collection keeps: enough of the
// collection to recreate it, and the ids of the positions that were in it, in
// order.
//
// The fields are spelled out rather than reusing storage.Collection: this
// package depends on the standard library only.
type TrashCollectionPayload struct {
	UUID        string  `json:"uuid,omitempty"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	SortOrder   int     `json:"sortOrder"`
	PositionIDs []int64 `json:"positionIds,omitempty"`
}

// TrashCommentPayload is what a deleted comment entry keeps.
type TrashCommentPayload struct {
	UUID    string       `json:"uuid,omitempty"`
	Comment CommentEntry `json:"comment"`
}

// TrashAnkiCardPayload is what a deleted Anki card keeps: the card with its
// scheduling state, and the deck it belonged to.
type TrashAnkiCardPayload struct {
	Card   AnkiCard `json:"card"`
	DeckID int64    `json:"deckId"`
}

// TrashMatchPayload is what a deleted match keeps.
//
// Games, moves and analyses keep their old ids: they are the keys that tie
// a move to its game and an analysis to its move, remapped on restore.
// Positions holds every position a move reached, keyed by its old id
// (Position.ID), not only those the delete purged: a position still held at
// delete time can be gone by restore time.
type TrashMatchPayload struct {
	// UUID is the identifier the match held, given back by a restore.
	UUID         string                 `json:"uuid,omitempty"`
	Match        Match                  `json:"match"`
	Games        []Game                 `json:"games,omitempty"`
	Moves        []Move                 `json:"moves,omitempty"`
	MoveAnalyses []MoveAnalysis         `json:"moveAnalyses,omitempty"`
	Positions    []TrashPositionPayload `json:"positions,omitempty"`
	// TournamentIndex is the match's place among its tournament's matches,
	// so a restore puts it back there rather than first.
	TournamentIndex int `json:"tournamentIndex,omitempty"`
	// Origin is how the match came to be when it was played here (a Duel),
	// as storage.MatchOrigin spells it in JSON; absent otherwise. Raw, since
	// this package depends on the standard library only.
	Origin json.RawMessage `json:"origin,omitempty"`
	// DirectionSlot is the Slot of its directed Tournament the match filled,
	// "" for none.
	DirectionSlot string `json:"directionSlot,omitempty"`
	// DirectionPair is the two players the Slot paired at delete time, by
	// their Direction ids: a Slot re-paired since is another match, and the
	// restore does not fill it.
	DirectionPair [2]string `json:"directionPair,omitzero"`
	// TranscriptionIDs are the drafts that had produced this match; the
	// delete leaves them unsaved, a restore ties them to it again.
	TranscriptionIDs []int64 `json:"transcriptionIds,omitempty"`
	// ImportFileIDs are the lines of the import journal that named the
	// match; the delete leaves them naming none.
	ImportFileIDs []int64 `json:"importFileIds,omitempty"`
	// VideoStated says the sender knows the whole first piece of the video
	// (source, link, interval): what Match leaves out of it is absent, not
	// unknown. A binary older than 2.70.0 knows only the source and never
	// sets it.
	VideoStated bool `json:"videoStated,omitempty"`
}

// TrashRestore is what a restore gives back: the id of what came back, as
// TrashEntry.Kind reads it, and what it could not put back as it was.
type TrashRestore struct {
	ID       int64          `json:"id"`
	Warnings []TrashWarning `json:"warnings,omitempty"`
}

// TrashWarning is one thing a restore that succeeded left out. Code is
// stable, for a client to word it; Message says it in English.
type TrashWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// TrashWarnSlotTaken: the match filled a Slot of its directed Tournament,
// and another match fills it now. The Slot is the director's; the match comes
// back in its Tournament without it.
const TrashWarnSlotTaken = "direction_slot_taken"

// TrashWarnSlotGone: the Slot the match filled is no longer in its
// Tournament's Direction, or pairs other players now. The match comes back in
// its Tournament without it.
const TrashWarnSlotGone = "direction_slot_gone"

// TrashWarnTournamentGone: the match's Tournament was deleted meanwhile. The
// match comes back outside any Tournament, so without its place or Slot.
const TrashWarnTournamentGone = "tournament_gone"

// TrashRetentionDays is how long a deleted thing stays recoverable.
// `blunderdb vacuum` drops what is older; nothing purges on open.
const TrashRetentionDays = 30
