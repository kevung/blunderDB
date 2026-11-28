package pdfgo

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// The three printed documents read from a store, for the interface, the CLI
// and the daemon alike: each returns the PDF, the reimport codes attached
// so that it imports back as a paper archive does, and what the layout
// decided. None writes anything.

// Matches draws the match sheets of ids (printsheet.ReadMatches).
func Matches(ctx context.Context, s storage.Storage, scope string, ids []int64, o printsheet.MatchOptions) ([]byte, Report, error) {
	sheets, err := printsheet.ReadMatches(ctx, s, scope, ids, o)
	if err != nil {
		return nil, Report{}, err
	}
	if err := ctx.Err(); err != nil {
		return nil, Report{}, err
	}
	return MatchPDF(sheets, o, DefaultFonts())
}

// Positions draws the position list src names (printsheet.PreparePositions).
func Positions(ctx context.Context, s storage.Storage, scope string, src printsheet.PositionSource, o printsheet.PositionsOptions) ([]byte, Report, error) {
	l, err := printsheet.PreparePositions(ctx, s, scope, src, o)
	if err != nil {
		return nil, Report{}, err
	}
	return ListPDF(l, o, DefaultFonts())
}

// Archive draws the paper archive of ids, none meaning every match of the
// scope (ingest.ArchiveCodes); origin is the producer's line at the foot of
// each sheet.
func Archive(ctx context.Context, s storage.Storage, scope string, ids []int64, origin string) ([]byte, ingest.ArchiveExport, Report, error) {
	title, codes, res, err := ingest.ArchiveCodes(ctx, s, scope, ids)
	if err != nil {
		return nil, res, Report{}, err
	}
	if err := ctx.Err(); err != nil {
		return nil, res, Report{}, err
	}
	pdf, rep, err := ArchivePDF(title, origin, codes, DefaultFonts())
	return pdf, res, rep, err
}
