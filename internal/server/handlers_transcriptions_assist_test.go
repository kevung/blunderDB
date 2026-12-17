package server

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

// assistScenario is one played roll typed by the user, then the assistant's
// Propositions for the next two and a bulk acceptance of the first: the
// gestures every mode must turn into the same document.
func assistScenario(t *testing.T) []transcript.Gesture {
	t.Helper()
	doc := transcript.New(7)
	var err error
	for _, d := range [][2]int{{6, 3}, {5, 4}, {4, 2}} {
		for _, g := range []transcript.Gesture{
			{Kind: transcript.GestureEnterDie, Die: d[0]},
			{Kind: transcript.GestureEnterDie, Die: d[1]},
			{Kind: transcript.GestureSelectCandidate},
			{Kind: transcript.GestureValidate},
		} {
			if doc, err = transcript.Apply(doc, g); err != nil {
				t.Fatal(err)
			}
		}
	}
	props := append([]transcript.Action(nil), doc.Actions[1:]...)
	props[0].Assist = &transcript.Assist{State: transcript.AssistSure}
	props[1].Assist = &transcript.Assist{State: transcript.AssistCheck, Reason: "dice"}
	return []transcript.Gesture{
		{Kind: transcript.GestureEnterDie, Die: 6},
		{Kind: transcript.GestureEnterDie, Die: 3},
		{Kind: transcript.GestureSelectCandidate},
		{Kind: transcript.GestureValidate},
		{Kind: transcript.GestureAssistPropose, At: 1, Actions: props},
		{Kind: transcript.GestureAssistAccept, To: 2},
	}
}

// durableActions is what a draft keeps of its Actions.
func durableActions(t *testing.T, doc transcript.Document) string {
	t.Helper()
	blob, err := json.Marshal(doc.Actions)
	if err != nil {
		t.Fatal(err)
	}
	return string(blob)
}

// The assist gestures are ordinary gestures of all three modes: the desktop
// (Database), the daemon (/v1, with its 409) and `call` give the same document.
func TestAssistGesturesParity(t *testing.T) {
	gs := assistScenario(t)
	var want transcript.Document
	{
		doc := transcript.New(7)
		var err error
		for _, g := range gs {
			if doc, err = transcript.Apply(doc, g); err != nil {
				t.Fatal(err)
			}
		}
		want = doc
	}
	wantActions := durableActions(t, want)
	if p, d := transcript.AssistCount(want); p != 1 || d != 1 {
		t.Fatalf("scenario: %d Propositions, %d doubtful; want 1, 1", p, d)
	}

	t.Run("desktop", func(t *testing.T) {
		db := database.NewDatabase()
		if err := db.SetupDatabase(filepath.Join(t.TempDir(), "gui.db")); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		st, err := db.CreateTranscription(transcript.Header{MatchLength: 7})
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range gs {
			if st, err = db.ApplyTranscriptionGesture(st.ID, g); err != nil {
				t.Fatalf("%s: %v", g.Kind, err)
			}
		}
		if got := durableActions(t, st.Annotated.Document); got != wantActions {
			t.Errorf("desktop:\n%s\nwant\n%s", got, wantActions)
		}
	})

	t.Run("daemon", func(t *testing.T) {
		ts := newTranscriptionServer(t, time.Hour)
		st := createDraft(t, ts, testTenant)
		first := st.Revision
		for _, g := range gs {
			st = gestureState(t, ts, testTenant, "/v1/transcriptions.apply", st.Revision,
				map[string]any{"id": st.ID, "sessionId": st.SessionID, "gesture": g})
		}
		if got := durableActions(t, st.Annotated.Document); got != wantActions {
			t.Errorf("/v1:\n%s\nwant\n%s", got, wantActions)
		}
		// A batch decided on a revision that moved is refused, and writes nothing.
		status, body := gesture(t, ts, testTenant, "/v1/transcriptions.apply", first,
			map[string]any{"id": st.ID, "sessionId": st.SessionID,
				"gesture": transcript.Gesture{Kind: transcript.GestureAssistWithdraw, At: 0, To: 3}})
		if status != http.StatusConflict {
			t.Fatalf("stale assist_withdraw: status %d (%s), want 409", status, body)
		}
		now := gestureState(t, ts, testTenant, "/v1/transcriptions.get", 0, map[string]any{"id": st.ID})
		if got := durableActions(t, now.Annotated.Document); got != wantActions {
			t.Errorf("a refused batch changed the draft:\n%s", got)
		}
	})

	t.Run("call", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "call.db")
		st, err := sqlite.Open(context.Background(), dbPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Migrate(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
		run := func(method, body, ifMatch string) (*transcription.State, error) {
			t.Helper()
			args := []string{method, "--db", dbPath, "--json", body}
			if ifMatch != "" {
				args = append(args, "--if-match", ifMatch)
			}
			out, err := captureStdout(t, func() error { return RunCall(args) })
			if err != nil {
				return nil, err
			}
			var s transcription.State
			if err := json.Unmarshal([]byte(out), &s); err != nil {
				t.Fatalf("%s: %v (%.300s)", method, err, out)
			}
			return &s, nil
		}
		// Each call is a session of its own, which loses the roll being typed
		// between two calls: the typed Action is brought by import instead.
		imp, _ := json.Marshal(map[string]any{"header": transcript.Header{MatchLength: 7},
			"actions": want.Actions[:1]})
		s, err := run("transcriptions.import", string(imp), "")
		if err != nil {
			t.Fatal(err)
		}
		first := s.Revision
		for _, g := range gs[4:] {
			body, _ := json.Marshal(map[string]any{"id": s.ID, "gesture": g})
			if s, err = run("transcriptions.apply", string(body), strconv.FormatInt(s.Revision, 10)); err != nil {
				t.Fatalf("%s: %v", g.Kind, err)
			}
		}
		if got := durableActions(t, s.Annotated.Document); got != wantActions {
			t.Errorf("call:\n%s\nwant\n%s", got, wantActions)
		}
		body, _ := json.Marshal(map[string]any{"id": s.ID,
			"gesture": transcript.Gesture{Kind: transcript.GestureAssistWithdraw, At: 0, To: 3}})
		if _, err := run("transcriptions.apply", string(body), strconv.FormatInt(first, 10)); err == nil {
			t.Error("call: a stale assist_withdraw was recorded")
		}
	})
}
