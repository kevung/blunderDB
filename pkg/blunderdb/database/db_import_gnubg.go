package database

import (
	"fmt"
	"log/slog"

	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
)

// ============================================================================
// GnuBG / Jellyfish import functions (SGF, MAT, TXT formats)
// ============================================================================

// ImportGnuBGMatchFromText imports a match from clipboard/string content in
// MAT/TXT format, delegating to the shared ingest pipeline (ingest.MapGnuBGText
// → ingest.WriteMatch).
func (d *Database) ImportGnuBGMatchFromText(content string) (int64, error) {
	ctx, done := d.beginCancellableImport()
	defer done()

	d.mu.Lock()
	defer d.mu.Unlock()

	graph, err := ingest.MapGnuBGText(content)
	if err != nil {
		return 0, fmt.Errorf("failed to parse match text: %w", err)
	}
	return d.writeImportedMatch(ctx, graph)
}

// ImportGnuBGMatch imports a match from a GnuBG file (SGF, MAT, or TXT format),
// delegating to the shared ingest pipeline (ingest.MapGnuBG → ingest.WriteMatch)
// — the same path the headless server uses.
// The desktop's task tracker lists it (TaskTracker).
func (d *Database) ImportGnuBGMatch(filePath string) (int64, error) {
	return tracked(d, TaskImport, filePath, d.CancelImport, func() (int64, error) { return d.importGnuBGMatch(filePath) })
}

// importGnuBGMatch is ImportGnuBGMatch without the tracker.
func (d *Database) importGnuBGMatch(filePath string) (int64, error) {
	ctx, done := d.beginCancellableImport()
	defer done()

	d.mu.Lock()
	defer d.mu.Unlock()

	graph, err := ingest.MapGnuBG(filePath)
	if err != nil {
		return 0, fmt.Errorf("failed to parse file: %w", err)
	}
	matchID, err := d.writeImportedMatch(ctx, graph)
	if err != nil {
		return 0, err
	}
	slog.Info("imported gnubg match", "matchID", matchID, "file", filePath)
	return matchID, nil
}
