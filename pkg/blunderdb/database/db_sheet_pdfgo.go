package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet/pdfgo"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// MatchSheetPDFGo is MatchSheetHTML drawn to PDF in pure Go (package pdfgo,
// a prototype no interface calls yet): the same sheets from the same data,
// without a web engine. It writes nothing to the library (ADR-0007).
func MatchSheetPDFGo(ctx context.Context, d *Database, matchIDs []int64, opts MatchSheetOptions, fonts pdfgo.Fonts) ([]byte, pdfgo.Report, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if len(matchIDs) == 0 || len(matchIDs) > printsheet.MaxMatches {
		return nil, pdfgo.Report{}, fmt.Errorf("%d matches to print: %w", len(matchIDs), storage.ErrInvalid)
	}
	var sheets []*printsheet.MatchSheet
	for _, id := range matchIDs {
		ms, err := printsheet.ReadMatch(ctx, d.store, "", id, opts)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				return nil, pdfgo.Report{}, fmt.Errorf("match %d: %w", id, err)
			}
			return nil, pdfgo.Report{}, err
		}
		sheets = append(sheets, ms)
	}
	return pdfgo.MatchPDF(sheets, opts, fonts)
}

// PaperArchivePDFGo is PaperArchivePage drawn to PDF in pure Go, the frames
// attached as the interface's PDF carries them.
func PaperArchivePDFGo(ctx context.Context, d *Database, matchIDs []int64, origin string, fonts pdfgo.Fonts) ([]byte, *PaperArchiveExport, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	title, codes, res, err := ingest.ArchiveCodes(ctx, d.store, "", matchIDs)
	if err != nil {
		return nil, nil, err
	}
	pdf, _, err := pdfgo.ArchivePDF(title, origin, codes, fonts)
	return pdf, &res, err
}
