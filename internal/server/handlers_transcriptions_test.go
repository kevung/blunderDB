package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kevung/blunderdb/internal/server/middleware"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

func newTranscriptionServer(t *testing.T, ttl time.Duration) *httptest.Server {
	t.Helper()
	st, err := sqlite.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := New(Options{Storage: st, Transcription: true, TranscriptionTTL: ttl})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

// gesture POSTs a transcription call with If-Match (rev 0: none) under a
// tenant and returns the status and the raw body.
func gesture(t *testing.T, ts *httptest.Server, tenant, path string, rev int64, body any) (int, []byte) {
	t.Helper()
	buf, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, ts.URL+path, bytes.NewReader(buf))
	req.Header.Set(middleware.TenantHeader, tenant)
	req.Header.Set("Content-Type", "application/json")
	if rev != 0 {
		req.Header.Set("If-Match", `"`+strconv.FormatInt(rev, 10)+`"`)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(resp.Body)
	return resp.StatusCode, out.Bytes()
}

func decodeState(t *testing.T, status int, body []byte) *transcription.State {
	t.Helper()
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var st transcription.State
	if err := json.Unmarshal(body, &st); err != nil {
		t.Fatalf("decode state: %v (%s)", err, body)
	}
	return &st
}

// gestureState is gesture decoded as a State, failing on any other status.
func gestureState(t *testing.T, ts *httptest.Server, tenant, path string, rev int64, body any) *transcription.State {
	t.Helper()
	status, raw := gesture(t, ts, tenant, path, rev, body)
	return decodeState(t, status, raw)
}

func createDraft(t *testing.T, ts *httptest.Server, tenant string) *transcription.State {
	t.Helper()
	status, body := gesture(t, ts, tenant, "/v1/transcriptions.create", 0, map[string]any{"header": transcript.Header{MatchLength: 7}})
	return decodeState(t, status, body)
}

// typeAction plays one checker Action, each gesture naming the revision the
// previous one returned.
func typeAction(t *testing.T, ts *httptest.Server, tenant string, st *transcription.State, d1, d2 int) *transcription.State {
	t.Helper()
	for _, g := range []transcript.Gesture{
		{Kind: transcript.GestureEnterDie, Die: d1},
		{Kind: transcript.GestureEnterDie, Die: d2},
		{Kind: transcript.GestureSelectCandidate, Candidate: 0},
		{Kind: transcript.GestureValidate},
	} {
		status, body := gesture(t, ts, tenant, "/v1/transcriptions.apply", st.Revision,
			map[string]any{"id": st.ID, "sessionId": st.SessionID, "gesture": g})
		st = decodeState(t, status, body)
	}
	return st
}

// A gesture without If-Match is refused before it reaches the draft.
func TestTranscriptionGestureWithoutIfMatchIs428(t *testing.T) {
	ts := newTranscriptionServer(t, 0)
	st := createDraft(t, ts, testTenant)
	for _, path := range []string{"/v1/transcriptions.apply", "/v1/transcriptions.undo", "/v1/transcriptions.redo",
		"/v1/transcriptions.finish", "/v1/transcriptions.abandon"} {
		status, body := gesture(t, ts, testTenant, path, 0,
			map[string]any{"id": st.ID, "gesture": transcript.Gesture{Kind: transcript.GestureEnterDie, Die: 6}})
		if status != http.StatusPreconditionRequired {
			t.Errorf("%s without If-Match: status %d, want 428 (%s)", path, status, body)
		}
	}
	got := gestureState(t, ts, testTenant, "/v1/transcriptions.get", 0, map[string]any{"id": st.ID})
	if got.Revision != st.Revision {
		t.Errorf("a refused gesture moved the revision: %d, want %d", got.Revision, st.Revision)
	}
}

// Two gestures that change the document race on the same revision: one
// lands, the other is 409 with the fresh state — revision, document and the
// session's Cursor.
func TestTranscriptionConcurrentApplyOne409(t *testing.T) {
	ts := newTranscriptionServer(t, 0)
	st := createDraft(t, ts, testTenant)

	statuses := make([]int, 2)
	bodies := make([][]byte, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range statuses {
		wg.Go(func() {
			<-start
			statuses[i], bodies[i] = gesture(t, ts, testTenant, "/v1/transcriptions.apply", st.Revision,
				map[string]any{"id": st.ID, "sessionId": st.SessionID,
					"gesture": transcript.Gesture{Kind: transcript.GestureSetLength, MatchLength: 3 + 2*i, HasLength: true}})
		})
	}
	close(start)
	wg.Wait()

	ok, conflict := 0, -1
	for i, s := range statuses {
		switch s {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict = i
		default:
			t.Fatalf("status %d: %s", s, bodies[i])
		}
	}
	if ok != 1 || conflict < 0 {
		t.Fatalf("statuses %v, want one 200 and one 409", statuses)
	}
	var env struct {
		Error struct {
			Code    string         `json:"code"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(bodies[conflict], &env); err != nil {
		t.Fatal(err)
	}
	if env.Error.Code != CodeConflict || env.Error.Details["revision"] != float64(st.Revision+1) {
		t.Errorf("409 envelope = %+v, want code conflict and revision %d", env.Error, st.Revision+1)
	}
	fresh, _ := env.Error.Details["state"].(map[string]any)
	if fresh == nil || fresh["revision"] != float64(st.Revision+1) || fresh["sessionId"] != st.SessionID {
		t.Fatalf("409 must carry the fresh state with its revision and session, got %v", env.Error.Details["state"])
	}
	ann, _ := fresh["annotated"].(map[string]any)
	doc, _ := ann["document"].(map[string]any)
	if _, ok := doc["cursor"]; !ok {
		t.Errorf("the fresh state must carry the document and its Cursor, got %v", fresh["annotated"])
	}
}

// Over HTTP a session gesture names its session: none is 400, an unknown one
// 410, so a client whose session expired learns it instead of being handed a
// new one silently, and nobody closes a session that is not theirs.
func TestTranscriptionGesturesRequireTheirSession(t *testing.T) {
	ts := newTranscriptionServer(t, 0)
	// One Action, so that a finish naming no session would have something to write.
	st := typeAction(t, ts, testTenant, createDraft(t, ts, testTenant), 6, 3)
	die := transcript.Gesture{Kind: transcript.GestureEnterDie, Die: 6}
	for _, path := range []string{"/v1/transcriptions.apply", "/v1/transcriptions.undo",
		"/v1/transcriptions.redo", "/v1/transcriptions.close", "/v1/transcriptions.finish"} {
		if status, body := gesture(t, ts, testTenant, path, st.Revision,
			map[string]any{"id": st.ID, "gesture": die}); status != http.StatusBadRequest {
			t.Errorf("%s without sessionId: status %d, want 400 (%s)", path, status, body)
		}
		if status, body := gesture(t, ts, testTenant, path, st.Revision,
			map[string]any{"id": st.ID, "sessionId": "not-a-session", "gesture": die}); status != http.StatusGone {
			t.Errorf("%s with an unknown sessionId: status %d, want 410 (%s)", path, status, body)
		}
	}
	// The live session survived all of the above.
	gestureState(t, ts, testTenant, "/v1/transcriptions.apply", st.Revision,
		map[string]any{"id": st.ID, "sessionId": st.SessionID, "gesture": die})
}

// A session past its TTL answers 410; reopening gives a session on the
// whole document and typing resumes: nothing typed is lost.
func TestTranscriptionExpiredSession410ThenReopen(t *testing.T) {
	const ttl = 300 * time.Millisecond
	ts := newTranscriptionServer(t, ttl)
	st := typeAction(t, ts, testTenant, createDraft(t, ts, testTenant), 6, 3)

	time.Sleep(ttl + 100*time.Millisecond)
	status, body := gesture(t, ts, testTenant, "/v1/transcriptions.apply", st.Revision,
		map[string]any{"id": st.ID, "sessionId": st.SessionID, "gesture": transcript.Gesture{Kind: transcript.GestureEnterDie, Die: 5}})
	if status != http.StatusGone {
		t.Fatalf("gesture on an expired session: status %d, want 410 (%s)", status, body)
	}

	re := gestureState(t, ts, testTenant, "/v1/transcriptions.open", 0, map[string]any{"id": st.ID})
	if n := len(re.Annotated.Document.Actions); n != 1 {
		t.Fatalf("reopened with %d actions, want 1", n)
	}
	if re.Revision != st.Revision || re.SessionID == st.SessionID {
		t.Fatalf("reopened at revision %d, session %q; want %d and a new session", re.Revision, re.SessionID, st.Revision)
	}
	re = typeAction(t, ts, testTenant, re, 5, 2)
	if n := len(re.Annotated.Document.Actions); n != 2 {
		t.Fatalf("after the reopen: %d actions, want 2", n)
	}
}

// Without --transcription the gestures answer as absent routes; the reads
// are still served.
func TestTranscriptionWritesAbsentWithoutTheFlag(t *testing.T) {
	ts := newTestServer(t)
	for _, path := range []string{"/v1/transcriptions.create", "/v1/transcriptions.import", "/v1/transcriptions.open", "/v1/transcriptions.apply",
		"/v1/transcriptions.undo", "/v1/transcriptions.redo", "/v1/transcriptions.close",
		"/v1/transcriptions.finish", "/v1/transcriptions.abandon", "/v1/transcriptions.editMatch"} {
		if status, _ := gesture(t, ts, testTenant, path, 1, map[string]any{"id": 1}); status != http.StatusNotFound {
			t.Errorf("%s without the flag: status %d, want 404", path, status)
		}
	}
	if status, body := gesture(t, ts, testTenant, "/v1/transcriptions.list", 0, struct{}{}); status != http.StatusOK {
		t.Errorf("transcriptions.list without the flag: status %d, want 200 (%s)", status, body)
	}
}

// get carries the revision as ETag and answers 304 to it; finish writes the
// Match and the draft is gone.
func TestTranscriptionGetETagAndFinish(t *testing.T) {
	ts := newTranscriptionServer(t, 0)
	st := typeAction(t, ts, testTenant, createDraft(t, ts, testTenant), 6, 3)

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/transcriptions.get", bytes.NewReader([]byte(`{"id":`+strconv.FormatInt(st.ID, 10)+`}`)))
	req.Header.Set(middleware.TenantHeader, testTenant)
	req.Header.Set("If-None-Match", revisionETag(st.Revision))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified || resp.Header.Get("ETag") != revisionETag(st.Revision) {
		t.Fatalf("get with the current ETag: status %d, ETag %q; want 304, %s", resp.StatusCode, resp.Header.Get("ETag"), revisionETag(st.Revision))
	}

	status, body := gesture(t, ts, testTenant, "/v1/transcriptions.finish", st.Revision, map[string]any{"id": st.ID, "sessionId": st.SessionID})
	if status != http.StatusOK {
		t.Fatalf("finish: status %d (%s)", status, body)
	}
	var res transcription.SaveResult
	if err := json.Unmarshal(body, &res); err != nil || res.MatchID == 0 || res.Games != 1 {
		t.Fatalf("finish result = %+v, %v", res, err)
	}
	if status, _ := gesture(t, ts, testTenant, "/v1/transcriptions.get", 0, map[string]any{"id": st.ID}); status != http.StatusNotFound {
		t.Errorf("get after finish: status %d, want 404", status)
	}
}

// Under `call` every invocation is its own process: a gesture naming no
// session uses the draft's live one or opens one.
func TestTranscriptionSessionPerCallNeedsNoSession(t *testing.T) {
	st, err := sqlite.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := New(Options{Storage: st, Transcription: true, SessionPerCall: true})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	d := createDraft(t, ts, testTenant)
	gestureState(t, ts, testTenant, "/v1/transcriptions.apply", d.Revision,
		map[string]any{"id": d.ID, "gesture": transcript.Gesture{Kind: transcript.GestureEnterDie, Die: 6}})
	if status, body := gesture(t, ts, testTenant, "/v1/transcriptions.close", 0, map[string]any{"id": d.ID}); status != http.StatusOK && status != http.StatusNoContent {
		t.Fatalf("close without sessionId under call: status %d (%s)", status, body)
	}
}

// transcriptions.materialize writes the Match of a whole document of Actions
// in one call; the first Action the machine refuses answers with its rank and
// writes nothing.
func TestTranscriptionMaterialize(t *testing.T) {
	ts := newTranscriptionServer(t, 0)
	st := createDraft(t, ts, testTenant)
	for _, d := range [][2]int{{3, 1}, {4, 2}, {5, 3}, {6, 4}} {
		st = typeAction(t, ts, testTenant, st, d[0], d[1])
	}
	actions := st.Annotated.Document.Actions
	header := transcript.Header{MatchLength: 7, Player1: "A", Player2: "B"}

	status, body := gesture(t, ts, "2", "/v1/transcriptions.materialize", 0, map[string]any{"header": header, "actions": actions})
	if status != http.StatusOK {
		t.Fatalf("materialize: status %d: %s", status, body)
	}
	var res transcription.SaveResult
	if err := json.Unmarshal(body, &res); err != nil || res.MatchID == 0 || res.Moves != 4 || res.Games != 1 {
		t.Fatalf("materialize answered %s (%v)", body, err)
	}

	bad := append([]transcript.Action(nil), actions...)
	bad[2] = bad[1]
	status, body = gesture(t, ts, "3", "/v1/transcriptions.materialize", 0, map[string]any{"header": header, "actions": bad})
	if status < 400 || status >= 500 {
		t.Fatalf("a refused Action: status %d: %s", status, body)
	}
	var env struct {
		Error struct {
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.Error.Details["rank"] != float64(2) || env.Error.Details["detail"] == "" {
		t.Fatalf("the refusal must carry its rank and its reason: %s", body)
	}
	status, body = gesture(t, ts, "2", "/v1/matches.list", 0, map[string]any{})
	if status != http.StatusOK || bytes.Count(body, []byte(`"canonical_hash"`)) != 1 {
		t.Fatalf("a refused document must leave the one match written before: %s", body)
	}
}

// A web client draws the video's timeline from State alone: the source, the
// Repères of each Action and the durations they give, measured or estimated,
// under the JSON names the desktop reads.
func TestTranscriptionStateExposesVideoRepèresAndDurations(t *testing.T) {
	ts := newTranscriptionServer(t, time.Minute)
	st := createDraft(t, ts, "1")
	const src = "https://example.org/match.mp4"
	st = gestureState(t, ts, "1", "/v1/transcriptions.apply", st.Revision,
		map[string]any{"id": st.ID, "sessionId": st.SessionID, "gesture": transcript.Gesture{Kind: transcript.GestureSetVideo, VideoSource: src}})

	var raw []byte
	play := func(d1, d2 int, roll int64, tick *int64) {
		t.Helper()
		validate := transcript.Gesture{Kind: transcript.GestureValidate}
		if tick != nil {
			validate.TickMS, validate.HasTick = *tick, true
		}
		for _, g := range []transcript.Gesture{
			{Kind: transcript.GestureEnterDie, Die: d1, TickMS: roll, HasTick: true},
			{Kind: transcript.GestureEnterDie, Die: d2},
			{Kind: transcript.GestureSelectCandidate, Candidate: 0},
			validate,
		} {
			var status int
			status, raw = gesture(t, ts, "1", "/v1/transcriptions.apply", st.Revision,
				map[string]any{"id": st.ID, "sessionId": st.SessionID, "gesture": g})
			st = decodeState(t, status, raw)
		}
	}
	ms := func(v int64) *int64 { return &v }
	play(3, 1, 1000, ms(5000))
	play(6, 4, 6000, nil) // no action Repère: estimated up to the next roll
	play(5, 2, 9000, ms(10000))

	var got struct {
		Annotated struct {
			Document struct {
				Header map[string]any `json:"header"`
			} `json:"document"`
			Actions []map[string]any `json:"actions"`
		} `json:"annotated"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if v := got.Annotated.Document.Header["video_source"]; v != src {
		t.Fatalf("annotated.document.header.video_source = %v, want %q", v, src)
	}
	if len(got.Annotated.Actions) != 3 {
		t.Fatalf("%d actions, want 3", len(got.Annotated.Actions))
	}
	want := []map[string]any{
		{"roll_tick_ms": 1000.0, "tick_ms": 5000.0, "decision_ms": 4000.0},
		{"roll_tick_ms": 6000.0, "decision_ms": 3000.0, "decision_estimated": true, "cube_decision_ms": 1000.0},
		{"roll_tick_ms": 9000.0, "tick_ms": 10000.0, "decision_ms": 1000.0},
	}
	for i, w := range want {
		for k, v := range w {
			if got.Annotated.Actions[i][k] != v {
				t.Errorf("actions[%d].%s = %v, want %v", i, k, got.Annotated.Actions[i][k], v)
			}
		}
	}
	if _, ok := got.Annotated.Actions[1]["tick_ms"]; ok {
		t.Errorf("actions[1].tick_ms present for an Action typed without a Repère")
	}
	// Nothing estimates a cube decision: the previous play has no Repère.
	if _, ok := got.Annotated.Actions[2]["cube_decision_ms"]; ok {
		t.Errorf("actions[2].cube_decision_ms present without the previous action's Repère")
	}
}

// The plays of the roll being typed come back ranked at 0-ply, every one of
// them however many, without touching the analysis quota.
func TestTranscriptionCandidatesRankedUncappedOutsideQuota(t *testing.T) {
	if heavyRoute("/v1/transcriptions.candidates") {
		t.Fatal("the candidates of one roll read no library: not behind the heavy gate")
	}
	st, err := sqlite.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := New(Options{Storage: st, Transcription: true, AnalysisWorkers: 1, Quotas: TenantQuotas{AnalysisSecondsPerDay: 1}})
	if err != nil {
		t.Fatal(err)
	}
	srv.quota.charge("1", time.Hour) // today's analysis time is spent
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	draft := typeAction(t, ts, "1", createDraft(t, ts, "1"), 3, 1)
	req := map[string]any{"id": draft.ID, "sessionId": draft.SessionID}
	if status, body := gesture(t, ts, "1", "/v1/transcriptions.candidates", 0, req); status != http.StatusBadRequest {
		t.Fatalf("no roll typed: status %d (%s), want 400", status, body)
	}
	for _, d := range []int{2, 2} {
		draft = gestureState(t, ts, "1", "/v1/transcriptions.apply", draft.Revision,
			map[string]any{"id": draft.ID, "sessionId": draft.SessionID, "gesture": transcript.Gesture{Kind: transcript.GestureEnterDie, Die: d}})
	}
	status, body := gesture(t, ts, "1", "/v1/transcriptions.candidates", 0, req)
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var got transcription.Candidates
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	var legal int
	srv.transcripts().WithEditor("1", draft.ID, func(ed *transcript.Editor) { legal = len(transcript.Candidates(ed.Doc)) })
	if legal <= 20 {
		t.Fatalf("2-2 here has %d plays: pick a roll past the evaluate cap of 20", legal)
	}
	if got.Unranked || len(got.Candidates) != legal || got.Dice != [2]int{2, 2} {
		t.Fatalf("unranked=%v dice=%v, %d candidates, want ranked 2-2 and %d", got.Unranked, got.Dice, len(got.Candidates), legal)
	}
	seen := map[int]bool{}
	for i, c := range got.Candidates {
		if c.Rank != i+1 || c.Analysis == nil || seen[c.Index] {
			t.Fatalf("candidate %d = %+v, want rank %d with its analysis, index unique", i, c, i+1)
		}
		seen[c.Index] = true
		if i > 0 && c.Analysis.Equity > got.Candidates[i-1].Analysis.Equity {
			t.Fatalf("candidate %d ranked above a better play", i)
		}
	}
	if spent, _ := srv.quota.usage("1"); spent != time.Hour {
		t.Fatalf("analysis time %v after ranking, want the hour charged before, nothing more", spent)
	}
}

// A gesture the draft's state refuses is the caller's error, with the reason,
// and leaves the draft and its revision as they were.
func TestTranscriptionRefusedGestureIsInvalid(t *testing.T) {
	ts := newTranscriptionServer(t, time.Minute)
	apply := func(st *transcription.State, g transcript.Gesture) (int, []byte) {
		return gesture(t, ts, "1", "/v1/transcriptions.apply", st.Revision,
			map[string]any{"id": st.ID, "sessionId": st.SessionID, "gesture": g})
	}
	for _, c := range []struct {
		name    string
		before  []transcript.Gesture
		refused transcript.Gesture
		reason  error
	}{
		{"no play selected", []transcript.Gesture{{Kind: transcript.GestureEnterDie, Die: 3}, {Kind: transcript.GestureEnterDie, Die: 1}},
			transcript.Gesture{Kind: transcript.GestureValidate}, transcript.ErrNoCandidate},
		{"no dice", []transcript.Gesture{{Kind: transcript.GestureEnterDie, Die: 3}},
			transcript.Gesture{Kind: transcript.GestureSelectCandidate, Candidate: 0}, transcript.ErrNoDice},
		{"no entry", nil, transcript.Gesture{Kind: transcript.GestureValidate}, transcript.ErrNoEntry},
		{"unknown gesture", nil, transcript.Gesture{Kind: "nope"}, errors.New(`unknown gesture "nope"`)},
		{"a die of nine", nil, transcript.Gesture{Kind: transcript.GestureEnterDie, Die: 9}, errors.New("9 is not a die")},
		{"a die of zero", nil, transcript.Gesture{Kind: transcript.GestureEnterDie, Die: 0}, errors.New("0 is not a die")},
		{"nothing to delete", nil, transcript.Gesture{Kind: transcript.GestureDeleteMany}, errors.New("no action to delete")},
		{"a deletion past the end", nil, transcript.Gesture{Kind: transcript.GestureDeleteMany, Slots: []int{99}}, errors.New("no action 99 in a document")},
		{"a double before no action", nil, transcript.Gesture{Kind: transcript.GestureDoubleTakeBefore}, errors.New("no action 0 in a document")},
		{"a double before a game's first play", []transcript.Gesture{{Kind: transcript.GestureEnterDie, Die: 3}, {Kind: transcript.GestureEnterDie, Die: 1},
			{Kind: transcript.GestureSelectCandidate}, {Kind: transcript.GestureValidate}},
			transcript.Gesture{Kind: transcript.GestureDoubleTakeBefore}, transcript.ErrNoDoubleHere},
		{"a negative score", nil, transcript.Gesture{Kind: transcript.GestureSetScore, Score: &[2]int{-1, 0}}, errors.New("-1-0 is not a score")},
		{"a candidate past the list", []transcript.Gesture{{Kind: transcript.GestureEnterDie, Die: 3}, {Kind: transcript.GestureEnterDie, Die: 1}},
			transcript.Gesture{Kind: transcript.GestureSelectCandidate, Candidate: 99}, errors.New("no candidate 99 among")},
		{"a negative candidate", []transcript.Gesture{{Kind: transcript.GestureEnterDie, Die: 3}, {Kind: transcript.GestureEnterDie, Die: 1}},
			transcript.Gesture{Kind: transcript.GestureSelectCandidate, Candidate: -1}, errors.New("no candidate -1 among")},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := createDraft(t, ts, "1")
			for _, g := range c.before {
				status, body := apply(st, g)
				st = decodeState(t, status, body)
			}
			get := func() *transcription.State {
				status, raw := gesture(t, ts, "1", "/v1/transcriptions.get", 0, map[string]any{"id": st.ID})
				return decodeState(t, status, raw)
			}
			was := get()
			status, body := apply(st, c.refused)
			env := decodeEnvelope(t, body)
			if status != http.StatusBadRequest || env.Error.Code != CodeInvalid || !strings.Contains(env.Error.Message, c.reason.Error()) {
				t.Fatalf("refused gesture: status %d, body %s; want 400 %s with %q", status, body, CodeInvalid, c.reason)
			}
			is := get()
			before, _ := json.Marshal(was.Annotated)
			after, _ := json.Marshal(is.Annotated)
			if is.Revision != st.Revision || !bytes.Equal(before, after) {
				t.Errorf("after the refusal: revision %d (was %d), draft changed: %v", is.Revision, st.Revision, !bytes.Equal(before, after))
			}
		})
	}
}
