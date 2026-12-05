package database

import (
	"log/slog"

	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/xgparser/xgparser"
)

// Match import and management functions

// ImportXGMatch imports an eXtreme Gammon .xg match file through the shared
// ingest pipeline (ingest.MapXG → ingest.WriteMatch).
// The desktop's task tracker lists it (TaskTracker).
func (d *Database) ImportXGMatch(filePath string) (int64, error) {
	return tracked(d, TaskImport, filePath, d.CancelImport, func() (int64, error) { return d.importXGMatch(filePath) })
}

// importXGMatch is ImportXGMatch without the tracker.
func (d *Database) importXGMatch(filePath string) (int64, error) {
	ctx, done := d.beginCancellableImport()
	defer done()

	d.mu.Lock()
	defer d.mu.Unlock()

	graph, err := ingest.MapXG(filePath)
	if err != nil {
		return 0, err
	}
	matchID, err := d.writeImportedMatch(ctx, graph)
	if err != nil {
		return 0, err
	}
	slog.Info("imported match", "matchID", matchID, "file", filePath)
	return matchID, nil
}

// RawCubeAction stores raw cube action data from XG file
type RawCubeAction struct {
	Double   int32
	Take     int32
	ActiveP  int32
	CubeB    int32
	Position [26]int8
	Doubled  *xgparser.EngineStructDoubleAction // Full cube analysis data
}
