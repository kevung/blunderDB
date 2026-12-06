package database

import (
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// TransferFamily is one family a copy between libraries can leave behind. Key
// is the transfer command's flag (`transfer --matches=false`), so the CLI and
// the desktop name a family the same way; Default is whether a copy carries it
// unless told otherwise.
type TransferFamily struct {
	Key     string `json:"key"`
	Default bool   `json:"default"`
}

// transferFamilies lists the families in the order a chooser shows them, each
// with the option that carries it and, for a family that names rows, what
// clears those ids: a family left behind takes none of its rows, even named.
var transferFamilies = []struct {
	key     string
	include func(*ExportOptions) *bool
	clear   func(*ExportOptions)
}{
	{"analysis", func(o *ExportOptions) *bool { return &o.IncludeAnalysis }, nil},
	{"played-moves", func(o *ExportOptions) *bool { return &o.IncludePlayedMoves }, nil},
	{"comments", func(o *ExportOptions) *bool { return &o.IncludeComments }, nil},
	{"matches", func(o *ExportOptions) *bool { return &o.IncludeMatches }, func(o *ExportOptions) { o.MatchIDs = nil }},
	{"transcriptions", func(o *ExportOptions) *bool { return &o.IncludeTranscriptions }, nil},
	{"aliases", func(o *ExportOptions) *bool { return &o.IncludeAliases }, nil},
	{"tournaments", func(o *ExportOptions) *bool { return &o.IncludeTournaments }, func(o *ExportOptions) { o.TournamentIDs = nil }},
	{"collections", func(o *ExportOptions) *bool { return &o.IncludeCollections }, func(o *ExportOptions) {
		o.CollectionIDs = nil
		o.IncludeCollectionPositions = false
	}},
	{"decks", func(o *ExportOptions) *bool { return &o.IncludeAnkiDecks }, func(o *ExportOptions) { o.DeckIDs = nil }},
	{"lessons", func(o *ExportOptions) *bool { return &o.IncludeLessons }, func(o *ExportOptions) { o.LessonIDs = nil }},
}

// TransferFamilies is the families a transfer can leave behind, with what
// WholeLibraryTransfer carries of each: the one list the CLI's flags and the
// desktop's chooser share.
func TransferFamilies() []TransferFamily {
	def := WholeLibraryTransfer()
	out := make([]TransferFamily, len(transferFamilies))
	for i, f := range transferFamilies {
		out[i] = TransferFamily{Key: f.key, Default: *f.include(&def)}
	}
	return out
}

// WithoutFamilies narrows opts to leave behind the families keyed in without:
// their option goes off and the rows they name are dropped. A family not left
// behind is untouched, so a selection that never asked for it does not gain it.
// An unknown key is refused (storage.ErrInvalid) rather than ignored, lest a
// family meant to stay home leaves.
func WithoutFamilies(opts ExportOptions, without []string) (ExportOptions, error) {
	for _, key := range without {
		found := false
		for _, f := range transferFamilies {
			if f.key != key {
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
