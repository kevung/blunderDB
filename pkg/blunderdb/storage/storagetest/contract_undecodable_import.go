package storagetest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// CheckImportSkipsAnUnreadableAnalysis is the import check that needs a
// stored analysis no codec reads, which only a backend's own test can plant
// (plant overwrites the analysis blob of a position with raw bytes). A
// library file whose position the backend holds behind such an analysis
// still imports: that analysis is left as it is and counted
// (Summary.AnalysesSkipped), the rest of the file is written.
func CheckImportSkipsAnUnreadableAnalysis(t *testing.T, s storage.Storage, plant func(positionID int64, blob []byte)) {
	t.Helper()
	ctx := context.Background()
	analysis := func(move string) *domain.PositionAnalysis {
		return &domain.PositionAnalysis{AnalysisType: "CheckerMove",
			CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{{Move: move, Equity: 0.1}}}}
	}
	held, other := checkerPos(), checkerPos()
	other.Board.Points[4] = domain.Point{Checkers: 1, Color: domain.White}

	id, err := s.Positions().Save(ctx, "", &held)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Analyses().Save(ctx, "", id, analysis("13/11 24/23")); err != nil {
		t.Fatal(err)
	}
	plant(id, []byte("{not json"))

	path := filepath.Join(t.TempDir(), "src.db")
	src, err := sqlite.Open(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []domain.Position{held, other} {
		pid, err := src.Positions().Save(ctx, "", &p)
		if err != nil {
			t.Fatal(err)
		}
		if err := src.Analyses().Save(ctx, "", pid, analysis("8/5 6/5")); err != nil {
			t.Fatal(err)
		}
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}

	sum, err := (ingest.DBImporter{S: s}).Import(ctx, "", ingest.Source{Format: ingest.FormatNativeDB, Path: path}, nil)
	if err != nil {
		t.Fatalf("import over an unreadable analysis: %v", err)
	}
	if sum.AnalysesSkipped != 1 {
		t.Errorf("AnalysesSkipped = %d, want 1", sum.AnalysesSkipped)
	}
	if _, err := s.Analyses().Load(ctx, "", id); err == nil {
		t.Error("the unreadable analysis was rewritten")
	}
	counts, err := s.Metadata().Counts(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if counts.Positions != 2 {
		t.Errorf("positions = %d after the import, want 2", counts.Positions)
	}
}
