// Package ingest holds the backend-agnostic import/export pipeline: the daemon
// calls it directly and the desktop Database wrapper delegates to it.
// Everything writes through storage.Storage / storage.Tx, so it works
// identically on SQLite and PostgreSQL.
package ingest

import (
	"context"
	"io"

	"github.com/kevung/blunderdb/pkg/blunderdb/issuance"
)

// Format identifies an import/export wire format.
type Format string

const (
	// FormatJSON is the backend-agnostic blunderDB interchange (NDJSON). It
	// round-trips through Storage without any external parser.
	FormatJSON Format = "json"
	// The parser-backed formats are wired in PR3b/PR3c.
	FormatXG       Format = "xg"
	FormatGnuBG    Format = "gnubg"
	FormatBGF      Format = "bgf"
	FormatOGXM     Format = "ogxm"
	FormatNativeDB Format = "db"
	FormatPosition Format = "position"
	// FormatArchive is a paper archive (ADR-0119): its HTML page, or a scan
	// or photograph of its sheets.
	FormatArchive Format = "archive"
	// FormatSQLite serializes a tenant into a fresh, valid blunderDB SQLite file
	// (a Desktop-openable export / backup). Export-only.
	FormatSQLite Format = "sqlite"
)

// Source is the input to an import. Reader is set for streaming formats
// (JSON); Path is set when the daemon has spooled the upload to a temp file
// for parsers that need random access. At least one is non-zero.
type Source struct {
	Format Format
	Reader io.Reader
	Path   string
	// BatchID stamps every match this import writes with its batch, 0 for
	// none. Set by the caller, the only one that knows how many files the user
	// meant as one import.
	BatchID int64
	// SkipDuplicates skips an exact duplicate outright instead of offering
	// its deeper analyses to the stored positions (MatchGraph.SkipDuplicates).
	SkipDuplicates bool
	// MaxPositions caps a native .db import at MaxPositions source positions,
	// taken in ascending source id, with what reaches the rest left out whole
	// (PlanCap, Summary.*LeftOut); 0 imports them all.
	MaxPositions int
}

// Progress is reported incrementally during an import.
type Progress struct {
	Matches   int `json:"matches"`
	Games     int `json:"games"`
	Positions int `json:"positions"`
	// TotalPositions is how many positions the import will process, known
	// before the first one is written; 0 when the format cannot tell
	// beforehand.
	TotalPositions int `json:"totalPositions,omitempty"`
}

// Summary is the terminal result of an import.
type Summary struct {
	SavedPositions int `json:"savedPositions"`
	// ListPositions counts the positions a printed list's reimport code
	// brought that the library did not hold; ListPositionsKnown the others:
	// those it held already, and a position the list prints twice from its
	// second line on. Both are saved on their own, outside any match.
	ListPositions      int `json:"listPositions,omitempty"`
	ListPositionsKnown int `json:"listPositionsKnown,omitempty"`
	// PositionsLeftOut counts the source positions a capped native .db
	// import did not carry (Source.MaxPositions).
	PositionsLeftOut int `json:"positionsLeftOut,omitempty"`
	// MatchesLeftOut, CollectionsLeftOut, LessonsLeftOut and DecksLeftOut
	// count the source rows such an import left behind whole (PlanCap).
	MatchesLeftOut     int   `json:"matchesLeftOut,omitempty"`
	CollectionsLeftOut int   `json:"collectionsLeftOut,omitempty"`
	LessonsLeftOut     int   `json:"lessonsLeftOut,omitempty"`
	DecksLeftOut       int   `json:"decksLeftOut,omitempty"`
	SkippedDuplicates  int   `json:"skippedDuplicates"`
	Matches            int   `json:"matches"`
	MatchID            int64 `json:"matchId,omitempty"`
	// Enriched counts the cross-format duplicates whose analyses and comments
	// were merged into a match already stored — neither new nor skipped.
	Enriched int `json:"enriched,omitempty"`
	// Collections counts the collections a native .db import created or gave
	// new members (MergeCollections); a re-import of the same file counts 0.
	Collections int `json:"collections,omitempty"`
	// LivingCollectionsSkipped names the imported collections whose
	// namesake in the target is living, and so received no members.
	LivingCollectionsSkipped []string `json:"livingCollectionsSkipped,omitempty"`
	// LivingCollectionsFrozen names the imported living collections whose
	// query named a row the import did not carry: they were created as the
	// list of what the query selected at the source (MergeCollections).
	LivingCollectionsFrozen []string `json:"livingCollectionsFrozen,omitempty"`
	// LivingCollectionsOnManual names the imported living collections whose
	// namesake here is a hand-made list, left as it was.
	LivingCollectionsOnManual []string `json:"livingCollectionsOnManual,omitempty"`
	// Tournaments, Transcriptions and Aliases count what a native .db import
	// created (MergeMatches); the matches it created count in Matches, those
	// the target already held in SkippedDuplicates.
	Tournaments    int `json:"tournaments,omitempty"`
	Transcriptions int `json:"transcriptions,omitempty"`
	Aliases        int `json:"aliases,omitempty"`
	// Directions and Rencontres count what a native .db import read back of
	// the tournaments' Direction (mergeDirections).
	Directions int `json:"directions,omitempty"`
	Rencontres int `json:"rencontres,omitempty"`
	// Unreadable names the families a native .db source is too old to hold.
	Unreadable []string `json:"unreadable,omitempty"`
	// Lessons counts the Lessons a native .db import created (MergeLessons);
	// one whose name the target already holds is left alone.
	Lessons int `json:"lessons,omitempty"`
	// Decks counts the Anki decks a native .db import created (MergeDecks);
	// one whose name the target already holds is left alone.
	Decks int `json:"decks,omitempty"`
	// Filters counts the saved filters a native .db import added
	// (MergeFilters); only an importer asked for them merges any.
	Filters int `json:"filters,omitempty"`
	// MergedPositions counts the positions a native .db import found already
	// held and completed with an analysis or a comment; UnchangedPositions
	// those it found held and left as they were.
	MergedPositions    int `json:"mergedPositions,omitempty"`
	UnchangedPositions int `json:"unchangedPositions,omitempty"`
	// FiltersLeftInFile counts the source's saved filters MergeFilters left
	// behind because their command names rows by their id (changeset), ids
	// that mean other rows in the destination.
	FiltersLeftInFile int `json:"filtersLeftInFile,omitempty"`
	// AnalysesSkipped counts the source analyses not merged because the
	// destination's own analysis of that position cannot be decoded
	// (storage.ErrUndecodableAnalysis): the position is kept, its analysis
	// left as it was.
	AnalysesSkipped int `json:"analysesSkipped,omitempty"`
	// FlagsApplied counts the source-tool study marks a skipped duplicate
	// still delivered to its stored positions (ADR-0006).
	FlagsApplied int `json:"flagsApplied,omitempty"`
	// Deepened counts the stored analyses a skipped duplicate replaced with a
	// deeper one of its own (WriteResult.Deepened).
	Deepened int `json:"deepened,omitempty"`
	// DroppedAnalyses counts the decisions imported without their analysis,
	// which held a value that is not a finite number (WriteResult.DroppedAnalyses).
	DroppedAnalyses int `json:"droppedAnalyses,omitempty"`
	// BatchID is the import batch these figures belong to, 0 when the caller
	// opened none. /v1/imports.* fills it so a client can ask for the full
	// end-of-import report afterwards.
	BatchID int64 `json:"batchId,omitempty"`
	// CreatedPositions are the ids of the positions a native .db import
	// inserted in its transaction, those it found already held left out: the
	// one answer to "did this import add it" that a concurrent writer cannot
	// falsify.
	CreatedPositions []int64 `json:"-"`
	// CreatedMatches, CreatedTournaments, CreatedCollections and
	// CreatedDecks are the ids of the rows a native .db import inserted, and AddedMembers the
	// positions it gave, by collection id, to collections the target held
	// already: what a copy can take back (database.TakeBackCopy).
	CreatedMatches     []int64           `json:"-"`
	CreatedTournaments []int64           `json:"-"`
	CreatedCollections []int64           `json:"-"`
	CreatedDecks       []int64           `json:"-"`
	AddedMembers       map[int64][]int64 `json:"-"`
}

// ExportOptions says how an export is made. Format picks the exporter; the
// rest is read by the SQLite export (ExportSQLite) — JSONExporter streams the
// whole position library and ignores it.
type ExportOptions struct {
	Format Format

	// Selection says what leaves; the zero value selects nothing. WholeTenant
	// is the everything-on preset.
	Selection Selection

	// Analysis, Comments and PlayedMoves govern what travels with a position;
	// PlayedMoves matters only with Analysis. FilterLibrary and AnkiDecks add
	// those families whole. Transcriptions sends each exported match's draft
	// with it, and the drafts that never became a match when every match and
	// every position leave. Aliases sends the player and event aliases that
	// touch an exported match. AnkiHistory carries the decks' scheduling
	// state and review events, which otherwise stay behind.
	Analysis       bool
	Comments       bool
	PlayedMoves    bool
	FilterLibrary  bool
	AnkiDecks      bool
	Transcriptions bool
	Aliases        bool
	AnkiHistory    bool
	// OmitProvenance clears from each analysis what names the match it was
	// played in: its players, played moves and cube actions.
	OmitProvenance bool

	// Metadata is copied by allow-list (issuance.Carried). Watermark is the
	// sealed document to write verbatim (see SealWatermark), "" for none.
	// Password wraps the finished file in an encrypted container.
	Metadata  map[string]string
	Watermark string
	Password  string

	// Sync, when set, makes this an incremental export: the Selection holds
	// what entered the library since Sync's cursor, and ExportSQLite advances
	// that cursor in the source's metadata once the file is complete
	// (ADR-0096). PlanExport only counts and leaves it alone.
	Sync *SyncAdvance

	// Signer signs, with the producer's identity, each comment of origin
	// 'user' that carries no signature yet (ADR-0099); nil signs nothing.
	// The callers set it exactly when they seal a Watermark: the producer
	// who vouches for the file vouches for its notes.
	Signer *issuance.Identity

	// Transfer marks the export a transfer between two libraries builds. A
	// transfer without Comments leaves the private notes of a match and the
	// name of its file behind, and a position that arrives without a move of
	// its own is individually imported on the recipient's side.
	Transfer bool
}

// Importer reads a Source and writes its contents through Storage, emitting
// progress and honouring ctx cancellation (a cancelled import rolls back).
type Importer interface {
	Import(ctx context.Context, scope string, src Source, prog func(Progress)) (Summary, error)
}

// Exporter streams stored data out in a chosen format.
type Exporter interface {
	Export(ctx context.Context, scope string, w io.Writer, opts ExportOptions) error
}
