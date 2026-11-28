package gui

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
)

// The interface prints its sheets — a match sheet, a position list, a paper
// archive — to a PDF it saves itself, drawn in pure Go on every system
// (package pdfgo, ADR-0122) as the CLI and the daemon draw it; the PDF
// carries the reimport codes as an attached file, so it imports back.

func checkPDFPath(path string) error {
	if !strings.EqualFold(filepath.Ext(path), ".pdf") {
		return newGUIError(CodeInvalid, "not a PDF path: "+path)
	}
	if !filepath.IsAbs(path) {
		return newGUIError(CodeInvalid, "PDF path must be absolute: "+path)
	}
	return nil
}

// writeFile writes data at path unless ctx was cancelled first: a cancel
// that came before the write leaves no file.
func writeFile(ctx context.Context, path string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// paperArchive is the paper archive of matchIDs at path, a PDF or the HTML
// page by its extension.
func paperArchive(ctx context.Context, db *database.Database, matchIDs []int64, path string, pdf bool) (*database.PaperArchiveExport, error) {
	var data []byte
	var res *database.PaperArchiveExport
	var err error
	if pdf {
		data, res, _, err = database.PaperArchivePDF(ctx, db, matchIDs, "")
	} else {
		data, res, err = database.PaperArchivePageCtx(ctx, db, matchIDs, "")
	}
	if err != nil {
		return nil, err
	}
	return res, writeFile(ctx, path, data)
}

// IsBlunderDBArchive reports whether path is a file blunderDB produced that
// carries an archive (ingest.IsArchiveFile): the drop, Ctrl-I and the
// document import send it to the paper archive import.
func (a *App) IsBlunderDBArchive(path string) bool { return ingest.IsArchiveFile(path) }
