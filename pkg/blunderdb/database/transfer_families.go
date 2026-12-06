package database

import (
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// TransferFamily is one family a copy between libraries can leave behind. Key
// is the transfer command's flag (`transfer --matches=false`), so the CLI and
// the desktop name a family the same way; Default is whether a copy carries it
// unless told otherwise.
//
// CarriedBy names the families that, when they go, carry this one whatever its
// own switch says (ingest.OptionsFor: a tournament leaves with its matches, a
// lesson with the collections its steps show). WithPositions is true for a
// family that travels with positions named alone, the only ones a pick of
// positions can leave behind. Rows is the kind of row the family's ids name
// ("match", "tournament", "collection", "deck", "lesson"): left behind, a row
// of that kind named in a selection does not leave. MergeDefault is whether
// the merge of a file carries it unless told otherwise (WholeFileMerge).
type TransferFamily struct {
	Key           string   `json:"key"`
	Default       bool     `json:"default"`
	MergeDefault  bool     `json:"mergeDefault"`
	CarriedBy     []string `json:"carriedBy"`
	WithPositions bool     `json:"withPositions"`
	Rows          string   `json:"rows"`
}

// transferFamilies lists the families in the order a chooser shows them, each
// with the option that carries it and, for a family that names rows, what
// clears those ids: a family left behind takes none of its rows, even named.
var transferFamilies = []struct {
	TransferFamily
	include func(*ExportOptions) *bool
	clear   func(*ExportOptions)
}{
	{TransferFamily{Key: "analysis", WithPositions: true}, func(o *ExportOptions) *bool { return &o.IncludeAnalysis }, nil},
	{TransferFamily{Key: "played-moves", WithPositions: true}, func(o *ExportOptions) *bool { return &o.IncludePlayedMoves }, nil},
	{TransferFamily{Key: "comments", WithPositions: true}, func(o *ExportOptions) *bool { return &o.IncludeComments }, nil},
	{TransferFamily{Key: "matches", CarriedBy: []string{"tournaments"}, Rows: "match"},
		func(o *ExportOptions) *bool { return &o.IncludeMatches }, func(o *ExportOptions) { o.MatchIDs = nil }},
	{TransferFamily{Key: "transcriptions"}, func(o *ExportOptions) *bool { return &o.IncludeTranscriptions }, nil},
	{TransferFamily{Key: "aliases"}, func(o *ExportOptions) *bool { return &o.IncludeAliases }, nil},
	{TransferFamily{Key: "tournaments", Rows: "tournament"},
		func(o *ExportOptions) *bool { return &o.IncludeTournaments }, func(o *ExportOptions) { o.TournamentIDs = nil }},
	{TransferFamily{Key: "collections", CarriedBy: []string{"lessons"}, Rows: "collection"},
		func(o *ExportOptions) *bool { return &o.IncludeCollections }, func(o *ExportOptions) {
			o.CollectionIDs = nil
			o.IncludeCollectionPositions = false
		}},
	{TransferFamily{Key: "decks", Rows: "deck"},
		func(o *ExportOptions) *bool { return &o.IncludeAnkiDecks }, func(o *ExportOptions) { o.DeckIDs = nil }},
	{TransferFamily{Key: "lessons", Rows: "lesson"},
		func(o *ExportOptions) *bool { return &o.IncludeLessons }, func(o *ExportOptions) { o.LessonIDs = nil }},
	{TransferFamily{Key: "filters"}, func(o *ExportOptions) *bool { return &o.IncludeFilterLibrary }, nil},
}

// TransferFamilies is the families a transfer can leave behind, with what
// WholeLibraryTransfer carries of each: the one list the CLI's flags and the
// desktop's chooser share.
func TransferFamilies() []TransferFamily {
	def, merge := WholeLibraryTransfer(), WholeFileMerge()
	out := make([]TransferFamily, len(transferFamilies))
	for i, f := range transferFamilies {
		out[i] = f.TransferFamily
		out[i].CarriedBy = append([]string{}, f.CarriedBy...)
		out[i].Default = *f.include(&def)
		out[i].MergeDefault = *f.include(&merge)
	}
	return out
}

// WithoutFamilies narrows opts to leave behind the families keyed in without:
// their option goes off and the rows they name are dropped. A family not left
// behind is untouched, so a selection that never asked for it does not gain it.
// A family left behind still goes when one of its CarriedBy goes.
// An unknown key is refused (storage.ErrInvalid) rather than ignored, lest a
// family meant to stay home leaves.
func WithoutFamilies(opts ExportOptions, without []string) (ExportOptions, error) {
	for _, key := range without {
		found := false
		for _, f := range transferFamilies {
			if f.Key != key {
				continue
			}
			found = true
			*f.include(&opts) = false
			if f.clear != nil {
				f.clear(&opts)
			}
		}
		if !found {
			return opts, fmt.Errorf("%w: no transfer family %q", storage.ErrInvalid, key)
		}
	}
	return opts, nil
}

// SelectsNothing reports whether opts names no row at all: not the whole
// library, and no id of any family. Leaving families behind can empty a
// selection that named only their rows; a transfer of it has nothing to copy.
func SelectsNothing(opts ExportOptions) bool {
	return !opts.WholeLibrary && opts.Search == "" &&
		len(opts.PositionIDs)+len(opts.MatchIDs)+len(opts.TournamentIDs)+len(opts.CollectionIDs)+len(opts.DeckIDs)+len(opts.LessonIDs) == 0
}
