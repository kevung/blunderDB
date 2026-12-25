package database

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// The desktop lists the roll's plays as the daemon does: every legal play,
// ranked, each index the one select_candidate names.
func TestTranscriptionCandidates_EveryPlayRanked(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	state, err := db.CreateTranscription(transcript.Header{MatchLength: 7})
	if err != nil {
		t.Fatalf("CreateTranscription: %v", err)
	}
	if _, err := db.TranscriptionCandidates(state.ID, 0); !errors.Is(err, storage.ErrInvalid) {
		t.Fatalf("no roll typed: err = %v, want ErrInvalid", err)
	}
	for _, die := range []int{1, 2} {
		if state, err = db.ApplyTranscriptionGesture(state.ID, transcript.Gesture{Kind: transcript.GestureEnterDie, Die: die}); err != nil {
			t.Fatalf("enter die: %v", err)
		}
	}
	got, err := db.TranscriptionCandidates(state.ID, 0)
	if err != nil {
		t.Fatalf("TranscriptionCandidates: %v", err)
	}
	// A deeper ranking keeps every play and ranks it, labelled by its depth.
	deep, err := db.TranscriptionCandidates(state.ID, 1)
	if err != nil || deep.Unranked || len(deep.Candidates) != len(got.Candidates) {
		t.Fatalf("1-ply: err=%v, %+v, want the same %d plays ranked", err, deep, len(got.Candidates))
	}
	if label := deep.Candidates[0].Analysis.AnalysisDepth; label == got.Candidates[0].Analysis.AnalysisDepth {
		t.Errorf("1-ply and 0-ply rows carry the same depth label %q", label)
	}
	legal := 0
	db.transcriptService().WithEditor("", state.ID, func(ed *transcript.Editor) { legal = len(transcript.Candidates(ed.Doc)) })
	if got.Unranked || len(got.Candidates) != legal || got.Dice != [2]int{2, 1} {
		t.Fatalf("unranked=%v dice=%v, %d candidates, want ranked 2-1 and %d", got.Unranked, got.Dice, len(got.Candidates), legal)
	}
	for i, c := range got.Candidates {
		if c.Rank != i+1 || c.Analysis == nil || c.Index < 0 || c.Index >= legal {
			t.Fatalf("candidate %d = %+v, want rank %d with its analysis", i, c, i+1)
		}
	}
}

// A keystroke's ranking never queues behind a batch that holds every core:
// waiting for a token would stall the panel for a whole deep position.
// Not parallel: it takes the whole process budget while it runs.
func TestTranscriptionCandidates_NeverWaitsForACore(t *testing.T) {
	db := newTestDB(t)
	state, err := db.CreateTranscription(transcript.Header{MatchLength: 7})
	if err != nil {
		t.Fatalf("CreateTranscription: %v", err)
	}
	for _, die := range []int{3, 1} {
		if _, err = db.ApplyTranscriptionGesture(state.ID, transcript.Gesture{Kind: transcript.GestureEnterDie, Die: die}); err != nil {
			t.Fatalf("enter die: %v", err)
		}
	}
	for range cores.Process().Cap() {
		release := cores.Process().Hold()
		defer release()
	}
	done := make(chan error, 1)
	go func() {
		_, err := db.TranscriptionCandidates(state.ID, 0)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("TranscriptionCandidates: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("TranscriptionCandidates waited for a core while a batch held them all")
	}
}

// A ranking that lasts holds no gesture up: whatever is typed next ends it, and so
// does the ranking of the next roll. The ranking here ends only when it is canceled.
func TestTranscriptionCandidates_HoldNoGestureUp(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	state, err := db.CreateTranscription(transcript.Header{MatchLength: 7})
	if err != nil {
		t.Fatalf("CreateTranscription: %v", err)
	}
	enter := func(die int) error {
		_, err := db.ApplyTranscriptionGesture(state.ID, transcript.Gesture{Kind: transcript.GestureEnterDie, Die: die})
		return err
	}
	for _, die := range []int{3, 1} {
		if err := enter(die); err != nil {
			t.Fatalf("enter die: %v", err)
		}
	}
	for _, c := range []struct {
		name string
		next func() error
	}{
		{"gesture", func() error {
			_, err := db.ApplyTranscriptionGesture(state.ID, transcript.Gesture{Kind: transcript.GestureSelectCandidate, Candidate: 0})
			return err
		}},
		{"next ranking", func() error { _, err := db.TranscriptionCandidates(state.ID, 0); return err }},
		// Last: the roll half entered goes with the session.
		{"close", func() error { return db.CloseTranscription(state.ID) }},
	} {
		started, ended := make(chan struct{}), make(chan error, 1)
		go func() {
			_, err := db.transcriptionCandidates(state.ID, 1, func(ctx context.Context, _ domain.Position, _ *engine.MET, _ int) ([]domain.CheckerMove, error) {
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			})
			ended <- err
		}()
		select {
		case <-started:
		case err := <-ended:
			t.Fatalf("%s: no ranking started: %v", c.name, err)
		}
		moved := make(chan error, 1)
		go func() { moved <- c.next() }()
		for what, back := range map[string]chan error{"what came next": moved, "the ranking": ended} {
			select {
			case err := <-back:
				if canceled := analyst.IsCanceled(err); canceled != (what == "the ranking") || (!canceled && err != nil) {
					t.Errorf("%s: %s returned %v", c.name, what, err)
				}
			case <-time.After(30 * time.Second):
				t.Fatalf("%s: %s still waits", c.name, what)
			}
		}
	}
}

// The engine itself lets go while it fills an exact bear-off table.
func TestRankTranscribedPlays_EndsInsideATable(t *testing.T) {
	pos := domain.InitializePosition()
	pos.Board = domain.Board{Bearoff: [2]int{9, 9}}
	for p := 4; p <= 6; p++ {
		pos.Board.Points[p] = domain.Point{Checkers: 2, Color: domain.Black}
		pos.Board.Points[25-p] = domain.Point{Checkers: 2, Color: domain.White}
	}
	pos.PlayerOnRoll, pos.Dice, pos.Score = domain.Black, [2]int{2, 1}, [2]int{7, 6}
	// The whole ranking takes seconds.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := rankTranscribedPlays(ctx, pos, nil, 1); !analyst.IsCanceled(err) {
		t.Errorf("a ranking canceled inside a table returned %v", err)
	}
}
