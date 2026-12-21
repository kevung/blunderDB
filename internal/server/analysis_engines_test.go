package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/internal/server/middleware"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// A second engine sweeps through the daemon's shell and workers as gammonNet
// does, and its stale sweep leaves gammonNet's rows alone.
func TestSecondEngineThroughTheSweep(t *testing.T) {
	fake := analysttest.Register(t, &analysttest.Fake{})
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)
	sweep := func(level string, gather gammonnetGather) string {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Header.Set(middleware.TenantHeader, "1")
		rec := httptest.NewRecorder()
		srv.runAnalysisSweep(rec, req, analyst.Settings{Engine: analysttest.Name, Level: level}, gather)
		return rec.Body.String()
	}

	ours := bearoffRacePosition()
	oursID, err := s.Positions().Save(ctx, "1", &ours)
	if err != nil {
		t.Fatal(err)
	}
	postNDJSON(t, srv, "/v1/gammonnet.analyzeMissing", "")
	theirs := bearoffRacePosition()
	theirs.Board.Points[1].Checkers, theirs.Board.Points[2].Checkers = 1, 2
	theirsID, err := s.Positions().Save(ctx, "1", &theirs)
	if err != nil {
		t.Fatal(err)
	}
	stale := func(level string) string {
		return sweep(level, gammonnetPositionsWithStaleAnalysis)
	}

	missing := sweep("Quick", func(ctx context.Context, st storage.Storage, scope string, _ analyst.Settings) ([]domain.Position, error) {
		return gammonnetPositionsWithoutAnalysis(ctx, st, scope)
	})
	if !strings.Contains(missing, `"evaluated":1`) {
		t.Fatalf("filling the gap: %s", missing)
	}
	if out := stale("Quick"); !strings.Contains(out, `"total":0`) {
		t.Errorf("nothing is stale: %s", out)
	}
	fake.Version = "2"
	if out := stale("Quick"); !strings.Contains(out, `"evaluated":1`) {
		t.Errorf("a new version: %s", out)
	}
	for id, want := range map[int64]string{oursID: gammonnet.EngineVersion, theirsID: "Fake 2"} {
		a, err := s.Analyses().Load(ctx, "1", id)
		if err != nil || a.AnalysisEngineVersion != want {
			t.Errorf("position %d: %+v, %v; want %q", id, a, err, want)
		}
	}
	if fake.GivenMET.Load() {
		t.Error("an engine with its own table was handed the tenant's")
	}
}
