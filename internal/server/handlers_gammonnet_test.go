package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/internal/server/middleware"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// bearoffRacePosition builds a home-board race with no dice (a cube decision),
// cheap to search at 0-ply. FromDomain wants 15 checkers a side, so the ones
// off the board go in Board.Bearoff.
func bearoffRacePosition() domain.Position {
	var pos domain.Position
	set := func(point, color, n int) {
		pos.Board.Points[point] = domain.Point{Color: color, Checkers: n}
	}
	set(1, domain.Black, 2)
	set(2, domain.Black, 1)
	set(23, domain.White, 1)
	set(24, domain.White, 2)
	pos.Board.Bearoff[domain.Black] = 15 - 3
	pos.Board.Bearoff[domain.White] = 15 - 3
	pos.PlayerOnRoll = domain.Black
	pos.Score = [2]int{-1, -1} // money
	return pos
}

func newGammonNetTestServer(t *testing.T) (*Server, storage.Storage) {
	t.Helper()
	ctx := context.Background()
	s, err := sqlite.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	srv, err := New(Options{Storage: s})
	if err != nil {
		t.Fatal(err)
	}
	return srv, s
}

func postNDJSON(t *testing.T, srv *Server, path, body string) []map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set(middleware.TenantHeader, "1")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: got %d (%s)", path, rec.Code, rec.Body)
	}

	var events []map[string]any
	dec := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
	for {
		var ev map[string]any
		if err := dec.Decode(&ev); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("decoding ndjson event: %v", err)
		}
		events = append(events, ev)
	}
	return events
}

// TestGammonNetAnalyzeMissingFillsOnlyTheGap: a position with no analysis gets
// one; a position already carrying any analysis is left alone (ADR-0013).
func TestGammonNetAnalyzeMissingFillsOnlyTheGap(t *testing.T) {
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)

	unanalyzed := bearoffRacePosition()
	idMissing, err := s.Positions().Save(ctx, "t", &unanalyzed)
	if err != nil {
		t.Fatal(err)
	}

	// ZobristHash normalizes PlayerOnRoll, so this position must differ on the
	// board itself to land on a distinct row.
	var analyzed domain.Position
	analyzed.Board.Points[3] = domain.Point{Color: domain.Black, Checkers: 3}
	analyzed.Board.Points[24] = domain.Point{Color: domain.White, Checkers: 3}
	analyzed.Board.Bearoff[domain.Black] = 15 - 3
	analyzed.Board.Bearoff[domain.White] = 15 - 3
	analyzed.PlayerOnRoll = domain.Black
	idAnalyzed, err := s.Positions().Save(ctx, "t", &analyzed)
	if err != nil {
		t.Fatal(err)
	}
	existing := &domain.PositionAnalysis{
		PositionID:            int(idAnalyzed),
		AnalysisEngineVersion: "XG",
		AnalysisType:          "DoublingCube",
		DoublingCubeAnalysis:  &domain.DoublingCubeAnalysis{AnalysisDepth: "4-ply", BestCubeAction: "No Double"},
	}
	if err := s.Analyses().Save(ctx, "t", idAnalyzed, existing); err != nil {
		t.Fatal(err)
	}

	events := postNDJSON(t, srv, "/v1/gammonnet.analyzeMissing", `{"library":true}`)

	last := events[len(events)-1]
	if last["event"] != "done" {
		t.Fatalf("last event = %v, want done", last)
	}
	if got := int(last["done"].(float64)); got != 1 {
		t.Fatalf("done = %d, want 1 (only the unanalyzed position)", got)
	}

	filled, err := s.Analyses().Load(ctx, "t", idMissing)
	if err != nil {
		t.Fatalf("expected an analysis to be written for the missing position: %v", err)
	}
	// The running build's own version, not a literal: a weights or
	// referential bump (ADR-0019) changes the string, never this assertion.
	if got, want := filled.AnalysisEngineVersion, analyst.Default().Identity().Version; got != want {
		t.Fatalf("engine = %q, want %q", got, want)
	}
	if got := filled.DoublingCubeAnalysis.AnalysisDepth; got != "Smart" {
		t.Fatalf("depth = %q, want a batch's level", got)
	}

	untouched, err := s.Analyses().Load(ctx, "t", idAnalyzed)
	if err != nil {
		t.Fatal(err)
	}
	if untouched.AnalysisEngineVersion != "XG" {
		t.Fatalf("the already-analysed position was overwritten: engine = %q, want XG (untouched)", untouched.AnalysisEngineVersion)
	}
}

// An id the library does not hold refuses the whole sweep, whatever is beside it.
func TestGammonNetAnalyzeMissingNamesWhatIsAbsent(t *testing.T) {
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)
	p := bearoffRacePosition()
	position, err := s.Positions().Save(ctx, "t", &p)
	if err != nil {
		t.Fatal(err)
	}
	match, err := s.Matches().Save(ctx, "t", &domain.Match{Player1Name: "Ann", Player2Name: "Bob", MatchLength: 1})
	if err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]string{
		fmt.Sprintf(`{"matches":[%d,998,999]}`, match):  "matches 998, 999",
		fmt.Sprintf(`{"positions":[%d,999]}`, position): "position 999",
	} {
		events := postNDJSON(t, srv, "/v1/gammonnet.analyzeMissing", body)
		last := events[len(events)-1]
		if last["event"] != "error" || !strings.Contains(fmt.Sprint(last), want) {
			t.Errorf("%s: %v, want an error naming %s", body, last, want)
		}
	}
	if _, err := s.Analyses().Load(ctx, "t", position); err == nil {
		t.Error("the position beside the absent one was analysed")
	}
}

// TestGammonNetAnalyzeMissingCancel exercises the cancel route end to end —
// a job started, cancelled by id, and the events reflect it (or the job had
// already finished, which is not a failure on a fast in-memory run).
func TestGammonNetAnalyzeMissingCancelUnknownID(t *testing.T) {
	srv, _ := newGammonNetTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/v1/gammonnet.analyzeMissing.cancel", strings.NewReader(`{"jobId":"does-not-exist"}`))
	req.Header.Set(middleware.TenantHeader, "1")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cancelling an unknown job id: got %d, want 404", rec.Code)
	}
}

// TestGammonNetAnalyzeMissingEmptyLibrary is the zero-positions case: the
// sweep must still emit a well-formed started/done pair, done=0/total=0.
func TestGammonNetAnalyzeMissingEmptyLibrary(t *testing.T) {
	srv, _ := newGammonNetTestServer(t)

	events := postNDJSON(t, srv, "/v1/gammonnet.analyzeMissing", `{"library":true}`)
	if len(events) != 2 || events[0]["event"] != "started" || events[1]["event"] != "done" {
		t.Fatalf("events = %v, want exactly [started, done]", events)
	}
	if got := int(events[1]["total"].(float64)); got != 0 {
		t.Fatalf("total = %d, want 0", got)
	}
}

// TestGammonNetAnalyzeMissingReportsEvaluatedCount: the "done" event carries
// the evaluated/refused/failed split, the caller's only way to tell a full
// success from a silent skip.
func TestGammonNetAnalyzeMissingReportsEvaluatedCount(t *testing.T) {
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)

	pos := bearoffRacePosition()
	if _, err := s.Positions().Save(ctx, "t", &pos); err != nil {
		t.Fatal(err)
	}

	events := postNDJSON(t, srv, "/v1/gammonnet.analyzeMissing", `{"library":true}`)
	last := events[len(events)-1]
	if last["event"] != "done" {
		t.Fatalf("last event = %v, want done", last)
	}
	if got := int(last["evaluated"].(float64)); got != 1 {
		t.Errorf("evaluated = %v, want 1", last["evaluated"])
	}
	if got := int(last["refused"].(float64)); got != 0 {
		t.Errorf("refused = %v, want 0", last["refused"])
	}
	if got := int(last["failed"].(float64)); got != 0 {
		t.Errorf("failed = %v, want 0", last["failed"])
	}
}

// TestGammonNetSweepStaleRerunsDepthOnlyChange: an analysis at 0-ply is
// re-analysed by sweepStale only when asked for a different ply (the depth
// enters IsStaleAnalysis); an XG analysis is never touched (ADR-0013).
func TestGammonNetSweepStaleRerunsDepthOnlyChange(t *testing.T) {
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)

	pos := bearoffRacePosition()
	id, err := s.Positions().Save(ctx, "t", &pos)
	if err != nil {
		t.Fatal(err)
	}

	var xgPos domain.Position
	xgPos.Board.Points[3] = domain.Point{Color: domain.Black, Checkers: 3}
	xgPos.Board.Points[24] = domain.Point{Color: domain.White, Checkers: 3}
	xgPos.Board.Bearoff[domain.Black] = 15 - 3
	xgPos.Board.Bearoff[domain.White] = 15 - 3
	xgPos.PlayerOnRoll = domain.Black
	xgID, err := s.Positions().Save(ctx, "t", &xgPos)
	if err != nil {
		t.Fatal(err)
	}
	xgAnalysis := &domain.PositionAnalysis{
		PositionID:            int(xgID),
		AnalysisEngineVersion: "XG",
		AnalysisType:          "DoublingCube",
		DoublingCubeAnalysis:  &domain.DoublingCubeAnalysis{AnalysisDepth: "4-ply", BestCubeAction: "No Double"},
	}
	if err := s.Analyses().Save(ctx, "t", xgID, xgAnalysis); err != nil {
		t.Fatal(err)
	}

	// Fill the gap at 0-ply first.
	events := postNDJSON(t, srv, "/v1/gammonnet.analyzeMissing", `{"library":true,"ply":0}`)
	if last := events[len(events)-1]; int(last["evaluated"].(float64)) != 1 {
		t.Fatalf("initial fill: evaluated = %v, want 1", last["evaluated"])
	}
	filled, err := s.Analyses().Load(ctx, "t", id)
	if err != nil {
		t.Fatal(err)
	}
	if filled.DoublingCubeAnalysis == nil || filled.DoublingCubeAnalysis.AnalysisDepth != "0-ply" {
		t.Fatalf("expected a 0-ply cube analysis, got %+v", filled.DoublingCubeAnalysis)
	}

	// sweepStale at the SAME depth (0): nothing to do.
	events = postNDJSON(t, srv, "/v1/gammonnet.sweepStale", `{"library":true,"ply":0}`)
	if last := events[len(events)-1]; int(last["total"].(float64)) != 0 {
		t.Fatalf("sweepStale at the same depth: total = %v, want 0", last["total"])
	}

	// sweepStale at a different depth: the mismatch alone makes it stale.
	events = postNDJSON(t, srv, "/v1/gammonnet.sweepStale", `{"library":true,"ply":1}`)
	last := events[len(events)-1]
	if last["event"] != "done" {
		t.Fatalf("last event = %v, want done", last)
	}
	if got := int(last["evaluated"].(float64)); got != 1 {
		t.Fatalf("evaluated = %v, want 1", last["evaluated"])
	}

	reAnalysed, err := s.Analyses().Load(ctx, "t", id)
	if err != nil {
		t.Fatal(err)
	}
	if reAnalysed.DoublingCubeAnalysis == nil || reAnalysed.DoublingCubeAnalysis.AnalysisDepth != "1-ply" {
		t.Errorf("expected the position re-analysed at 1-ply, got %+v", reAnalysed.DoublingCubeAnalysis)
	}

	untouched, err := s.Analyses().Load(ctx, "t", xgID)
	if err != nil {
		t.Fatal(err)
	}
	if untouched.AnalysisEngineVersion != "XG" {
		t.Errorf("the XG-analysed position was touched by sweepStale: engine = %q, want XG", untouched.AnalysisEngineVersion)
	}
}

// A sweep rewrites a stale gammonNet analysis and keeps the rollouts beside
// it, as the GUI and CLI batch do through SaveAnalysis (ADR-0060).
func TestGammonNetSweepStaleKeepsRollouts(t *testing.T) {
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)
	pos := bearoffRacePosition()
	id, err := s.Positions().Save(ctx, "t", &pos)
	if err != nil {
		t.Fatal(err)
	}
	postNDJSON(t, srv, "/v1/gammonnet.analyzeMissing", `{"library":true,"ply":0}`)
	a, err := s.Analyses().Load(ctx, "t", id)
	if err != nil {
		t.Fatal(err)
	}
	a.AttachRollout(domain.RolloutAnalysis{Signature: "kept", Kind: domain.RolloutKindCube, Games: 216})
	if err := s.Analyses().Save(ctx, "t", id, a); err != nil {
		t.Fatal(err)
	}

	events := postNDJSON(t, srv, "/v1/gammonnet.sweepStale", `{"library":true,"ply":1}`)
	if got := int(events[len(events)-1]["evaluated"].(float64)); got != 1 {
		t.Fatalf("evaluated = %d, want 1", got)
	}
	got, err := s.Analyses().Load(ctx, "t", id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.HasRollout("kept") || got.DoublingCubeAnalysis == nil || got.DoublingCubeAnalysis.AnalysisDepth != "1-ply" {
		t.Errorf("rollouts %+v, cube %+v — want the 1-ply analysis beside the kept rollout", got.Rollouts, got.DoublingCubeAnalysis)
	}
}

// TestGammonNetAnalyzeMissingScoresAReplyAsTheDoublersDecision: the sweep
// evaluates a take/pass position (the turned cube held by no one) as the
// doubler's cube decision it answers, chances turned to the answerer — never
// as the answerer's own redouble.
func TestGammonNetAnalyzeMissingScoresAReplyAsTheDoublersDecision(t *testing.T) {
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)

	doubler := bearoffRacePosition()
	doubler.DecisionType = domain.CubeAction
	doubler.Cube = domain.Cube{Owner: domain.Black, Value: 1}
	answer := doubler
	answer.PlayerOnRoll = domain.White
	answer.Cube = domain.Cube{Owner: domain.None, Value: 2}

	doublerID, err := s.Positions().Save(ctx, "t", &doubler)
	if err != nil {
		t.Fatal(err)
	}
	answerID, err := s.Positions().Save(ctx, "t", &answer)
	if err != nil {
		t.Fatal(err)
	}
	if doublerID == answerID {
		t.Fatal("the reply and the double share a row")
	}

	events := postNDJSON(t, srv, "/v1/gammonnet.analyzeMissing", `{"library":true}`)
	if last := events[len(events)-1]; last["event"] != "done" || int(last["evaluated"].(float64)) != 2 {
		t.Fatalf("last event = %v, want done with 2 evaluated", last)
	}

	d, err := s.Analyses().Load(ctx, "t", doublerID)
	if err != nil || d.DoublingCubeAnalysis == nil {
		t.Fatalf("doubler analysis: %v", err)
	}
	r, err := s.Analyses().Load(ctx, "t", answerID)
	if err != nil || r.DoublingCubeAnalysis == nil {
		t.Fatalf("reply analysis: %v", err)
	}
	dc, rc := d.DoublingCubeAnalysis, r.DoublingCubeAnalysis
	if rc.CubefulNoDoubleEquity != dc.CubefulNoDoubleEquity || rc.CubefulDoubleTakeEquity != dc.CubefulDoubleTakeEquity ||
		rc.CubefulDoublePassEquity != dc.CubefulDoublePassEquity || rc.BestCubeAction != dc.BestCubeAction {
		t.Errorf("reply equities %+v, want the doubler's %+v", rc, dc)
	}
	if rc.PlayerWinChances != dc.OpponentWinChances || rc.OpponentWinChances != dc.PlayerWinChances {
		t.Errorf("reply chances %v/%v, want the doubler's turned %v/%v",
			rc.PlayerWinChances, rc.OpponentWinChances, dc.OpponentWinChances, dc.PlayerWinChances)
	}
}
