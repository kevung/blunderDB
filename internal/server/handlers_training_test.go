package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// TestTrainingJournalRoundTrip: a session saved over HTTP is read back by
// training.sessions and folded into training.numberStats, as the desktop tab
// reads it from the same store.
func TestTrainingJournalRoundTrip(t *testing.T) {
	ts := newTestServer(t)
	session := storage.TrainingSession{
		Exercise: "pips", SeedSource: "pool", NumbersAsked: 2, Faults: 1,
		Items: []storage.TrainingItem{{NumberType: "pips.bottom", Wrong: true}, {NumberType: "pips.top"}},
	}
	var saved trainingSaveResp
	postDecode(t, ts, "/v1/training.save", session, &saved)
	if saved.ID == 0 {
		t.Fatal("training.save returns the new session's id")
	}

	var sessions []storage.TrainingSession
	postDecode(t, ts, "/v1/training.sessions", trainingSessionsReq{Exercise: "pips"}, &sessions)
	if len(sessions) != 1 || sessions[0].ID != saved.ID || sessions[0].Faults != 1 {
		t.Fatalf("training.sessions = %+v; want the saved session", sessions)
	}
	var stats []storage.TrainingNumberStat
	postDecode(t, ts, "/v1/training.numberStats", trainingStatsReq{Exercise: "pips"}, &stats)
	if len(stats) != 2 {
		t.Fatalf("training.numberStats = %+v; want one row per number type", stats)
	}

	var none []storage.TrainingSession
	postDecode(t, ts, "/v1/training.sessions", trainingSessionsReq{Exercise: "other"}, &none)
	if none == nil || len(none) != 0 {
		t.Errorf("an exercise without sessions is an empty list, not null: %+v", none)
	}

	for _, bad := range []struct {
		path string
		body any
	}{
		{"/v1/training.save", storage.TrainingSession{}},
		{"/v1/training.sessions", trainingSessionsReq{Limit: -1}},
	} {
		r := post(t, ts, bad.path, bad.body)
		r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Errorf("%s %+v: status %d; want 400", bad.path, bad.body, r.StatusCode)
		}
	}
}

func postDecode(t *testing.T, ts *httptest.Server, path string, body, v any) {
	t.Helper()
	resp := post(t, ts, path, body)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %.300s", resp.StatusCode, b)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("decode %.300s: %v", b, err)
	}
}

// TestGammonNetEvaluate: a bare XGID is evaluated without touching the
// tenant, and an out-of-range depth is refused before any search.
func TestGammonNetEvaluate(t *testing.T) {
	ts := newTestServer(t)
	zero := 0
	var out gammonnetEvaluateResp
	postDecode(t, ts, "/v1/gammonnet.evaluate", gammonnetEvaluateReq{
		XGID: "XGID=-b----E-C---eE---c-e----B-:0:0:1:52:0:0:0:0:10", Ply: &zero, Candidates: 3,
	}, &out)
	if out.Decision != "checker" || len(out.Moves) == 0 || len(out.Moves) > 3 || out.Depth == "" {
		t.Fatalf("gammonnet.evaluate = %+v", out)
	}
	deep := 5
	r := post(t, ts, "/v1/gammonnet.evaluate", gammonnetEvaluateReq{XGID: "XGID=-b----E-C---eE---c-e----B-:0:0:1:52:0:0:0:0:10", Ply: &deep})
	r.Body.Close()
	if r.StatusCode != http.StatusBadRequest {
		t.Errorf("ply 5: status %d; want 400", r.StatusCode)
	}
}

// TestGammonNetEvaluateNamedMoves: moves restricts the answer to those plays,
// and a play that is not legal is refused.
func TestGammonNetEvaluateNamedMoves(t *testing.T) {
	ts := newTestServer(t)
	zero := 0
	const xgid = "XGID=-b----E-C---eE---c-e----B-:0:0:1:52:0:0:0:0:10"
	var full gammonnetEvaluateResp
	postDecode(t, ts, "/v1/gammonnet.evaluate", gammonnetEvaluateReq{XGID: xgid, Ply: &zero, Candidates: 3}, &full)
	if len(full.Moves) < 3 {
		t.Fatalf("gammonnet.evaluate = %+v", full)
	}
	var out gammonnetEvaluateResp
	postDecode(t, ts, "/v1/gammonnet.evaluate", gammonnetEvaluateReq{XGID: xgid, Ply: &zero, Moves: []string{full.Moves[2].Move}}, &out)
	if len(out.Moves) != 1 || out.Moves[0].Move != full.Moves[2].Move || out.Moves[0].Equity != full.Moves[2].Equity {
		t.Fatalf("moves = %+v; want only %s", out.Moves, full.Moves[2].Move)
	}
	r := post(t, ts, "/v1/gammonnet.evaluate", gammonnetEvaluateReq{XGID: xgid, Ply: &zero, Moves: []string{"25/1(15)"}})
	r.Body.Close()
	if r.StatusCode != http.StatusBadRequest {
		t.Errorf("illegal play: status %d; want 400", r.StatusCode)
	}
}
