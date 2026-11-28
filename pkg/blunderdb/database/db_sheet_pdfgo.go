package database

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet/pdfgo"
)

// The printed documents as PDF, drawn in pure Go (package pdfgo) from the
// same data as their HTML pages. Functions, not methods: the interface binds
// every method of Database, and a PDF of bytes is not for the webview. None
// writes anything to the library (ADR-0007).

// MatchSheetPDF is MatchSheetHTML as a PDF under ctx, with what its layout
// decided (the characters printed as substitutes among it): cancelling it stops
// between two matches, and a progress.Func in ctx hears one unit a match.
func MatchSheetPDF(ctx context.Context, d *Database, matchIDs []int64, opts MatchSheetOptions) ([]byte, pdfgo.Report, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return pdfgo.Matches(ctx, d.store, "", matchIDs, opts)
}

// PositionSheetPDF is PositionSheetHTML as a PDF under ctx.
func PositionSheetPDF(ctx context.Context, d *Database, src PositionSheetSource, opts PositionSheetOptions) ([]byte, pdfgo.Report, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return pdfgo.Positions(ctx, d.store, "", src, opts)
}

// PaperArchivePDF is PaperArchivePage as a PDF under ctx.
func PaperArchivePDF(ctx context.Context, d *Database, matchIDs []int64, origin string) ([]byte, *PaperArchiveExport, pdfgo.Report, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	pdf, res, rep, err := pdfgo.Archive(ctx, d.store, "", matchIDs, origin)
	if err != nil {
		return nil, nil, rep, err
	}
	return pdf, &res, rep, nil
}
