package gui

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist/assisttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

type assistEvent struct {
	name string
	tag  int
	done bool
}

// filmedRolls is a game of six plays.
func filmedRolls() (shown []assisttest.Roll) {
	pos := domain.InitializePosition()
	pos.DecisionType = domain.CheckerAction
	for i := range 6 {
		pos.Dice = [2]int{6, 1 + i%5}
		shown = append(shown, assisttest.Roll{MS: int64(i+1) * assisttest.EveryMS, Dice: pos.Dice, Before: pos.Board})
		pos.Board, pos.PlayerOnRoll = domain.LegalMoves(&pos)[0].Result.Board, 1-pos.PlayerOnRoll
	}
	return shown
}

// A correction starts a new decoding: the one in flight says it was cancelled, and
// only the new one reaches its last batch.
func TestStartTranscriptionAssist_TheLastOneWins(t *testing.T) {
	db := database.NewDatabase()
	if err := db.SetupDatabase(t.TempDir() + "/library.db"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	st, err := db.CreateTranscription(transcript.Header{MatchLength: 5})
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(map[string]any{"at": 0, "trace": json.RawMessage(assisttest.Trace(filmedRolls()))})
	if err != nil {
		t.Fatal(err)
	}

	a := &App{db: db}
	events := make(chan assistEvent, 64)
	hook := func(name string, payload ...any) {
		e := assistEvent{name: name}
		switch p := payload[0].(type) {
		case TranscriptionAssistBatch:
			e.tag, e.done = p.Tag, p.Done
			if p.ID != st.ID {
				t.Errorf("a batch of draft %d, want %d", p.ID, st.ID)
			}
		case map[string]int:
			e.tag = p["tag"]
		case map[string]any:
			t.Errorf("%s: %v", name, p)
		}
		events <- e
	}
	a.emitHook.Store(&hook)
	for tag := 1; tag <= 2; tag++ {
		if err := a.StartTranscriptionAssist(st.ID, string(request), tag); err != nil {
			t.Fatal(err)
		}
	}
	cancelled, done := false, false
	for !cancelled || !done {
		select {
		case e := <-events:
			switch {
			case e.name == "transcription-assist:cancelled" && e.tag == 1:
				cancelled = true
			case e.name == "transcription-assist:batch" && e.tag == 2:
				done = done || e.done
			case e.name == "transcription-assist:batch" && e.tag == 1 && !e.done:
			default:
				t.Fatalf("%+v", e)
			}
		case <-time.After(time.Minute):
			t.Fatalf("cancelled %v, done %v", cancelled, done)
		}
	}
	if err := a.StartTranscriptionAssist(st.ID, "{", 3); err == nil {
		t.Error("a request that is no JSON was taken")
	}
}

// A correction cancels the decoding: whatever batch it has reached, the webview gets no
// other, not even the last one, which is there without any more decoding.
func TestAssistTranscription_NoBatchOnceCancelled(t *testing.T) {
	db := database.NewDatabase()
	if err := db.SetupDatabase(t.TempDir() + "/library.db"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	st, err := db.CreateTranscription(transcript.Header{MatchLength: 5})
	if err != nil {
		t.Fatal(err)
	}
	r := transcription.AssistRequest{NoPrior: true}
	if err := r.Trace.UnmarshalJSON(assisttest.Trace(filmedRolls())); err != nil {
		t.Fatal(err)
	}
	for at := 1; ; at++ {
		ctx, cancel := context.WithCancel(context.Background())
		sent, done := 0, false
		err := assistTranscription(ctx, db, st.ID, r, func(b transcription.AssistBatch) {
			if sent++; sent == at {
				cancel()
			}
			done = b.Done
		})
		cancel()
		if done {
			if at < 3 || err != nil {
				t.Errorf("done after %d batches: %v", sent, err)
			}
			return
		}
		if sent != at || !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled at batch %d: %d sent, then %v", at, sent, err)
		}
	}
}
