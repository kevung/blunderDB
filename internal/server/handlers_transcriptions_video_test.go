package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist/assisttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// aVideo shows n rolls from the opening position, player 1 first.
func aVideo(n int) (trace json.RawMessage, played []transcript.Action) {
	var shown []assisttest.Roll
	pos := domain.InitializePosition()
	pos.DecisionType, pos.PlayerOnRoll = domain.CheckerAction, domain.Black
	for i := range n {
		pos.Dice = [2]int{6, 1 + i%5}
		at := int64(i+1) * assisttest.EveryMS
		play := domain.LegalMoves(&pos)[0]
		shown = append(shown, assisttest.Roll{MS: at, Dice: pos.Dice, Before: pos.Board})
		played = append(played, transcript.Action{Side: pos.PlayerOnRoll, Kind: transcript.KindChecker, Dice: pos.Dice, Steps: play.Steps, RollTickMS: &at})
		pos.Board, pos.PlayerOnRoll = play.Result.Board, 1-pos.PlayerOnRoll
	}
	return assisttest.Trace(shown), played
}

// A board no game can reach is refused, whichever way the draft holds it: in the
// decoder it would index out of its tables, on a worker whose panic ends the daemon.
func TestTranscriptionAssist_RefusesAnImpossibleBoard(t *testing.T) {
	ts := newTranscriptionServer(t, 0)
	trace, played := aVideo(4)

	negative := domain.Board{}
	for i := range negative.Points {
		negative.Points[i].Color = domain.None
	}
	for point, n := range map[int]int{10: 15, 12: 5, 3: -5} {
		negative.Points[point] = domain.Point{Checkers: n, Color: domain.Black}
		negative.Points[25-point] = domain.Point{Checkers: n, Color: domain.White}
	}
	start := domain.InitializePosition().Board
	byHand := played[0]
	byHand.Steps, byHand.BoardAfter, byHand.BoardBefore = []domain.CheckerStep{{From: 6, To: 5}}, &negative, &start

	ontoTheWrongBar := played[0]
	ontoTheWrongBar.Steps = []domain.CheckerStep{{From: 6, To: domain.WhiteBar}}

	for _, c := range []struct {
		name  string
		first transcript.Action
		want  int
	}{
		// The draft drops such a board: the play is what its steps say.
		{"counts below zero", byHand, http.StatusOK},
		{"a checker on the other bar", ontoTheWrongBar, http.StatusBadRequest},
	} {
		status, body := gesture(t, ts, testTenant, "/v1/transcriptions.import", 0,
			map[string]any{"header": map[string]any{"match_length": 5}, "actions": []transcript.Action{c.first}})
		st := decodeState(t, status, body)
		if status, body = gesture(t, ts, testTenant, "/v1/transcriptions.assist", 0, map[string]any{"id": st.ID, "at": 1, "trace": trace}); status != c.want {
			t.Errorf("%s: %d %s", c.name, status, body)
		}
	}
	if status, body := gesture(t, ts, testTenant, "/v1/transcriptions.list", 0, map[string]any{}); status != http.StatusOK {
		t.Fatalf("the daemon is gone: %d %s", status, body)
	}
}

// askedFor records the tenant each draft is read for.
type askedFor struct {
	storage.Storage
	drafts *askedDrafts
}

type askedDrafts struct {
	storage.TranscriptionStore
	mu     sync.Mutex
	scopes []string
}

func (a askedFor) Transcriptions() storage.TranscriptionStore { return a.drafts }

func (d *askedDrafts) Get(ctx context.Context, scope string, id int64) (*storage.Transcription, error) {
	d.mu.Lock()
	d.scopes = append(d.scopes, scope)
	d.mu.Unlock()
	return d.TranscriptionStore.Get(ctx, scope, id)
}

func TestTranscriptionAssist_ReadsTheTenantsDraft(t *testing.T) {
	st, err := sqlite.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	drafts := &askedDrafts{TranscriptionStore: st.Transcriptions()}
	srv, err := New(Options{Storage: askedFor{st, drafts}, Transcription: true})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	draft := createDraft(t, ts, "42")
	trace, _ := aVideo(3)
	drafts.scopes = nil
	if status, body := gesture(t, ts, "42", "/v1/transcriptions.assist", 0, map[string]any{"id": draft.ID, "trace": trace}); status != http.StatusOK {
		t.Fatalf("%d %s", status, body)
	}
	if !slices.Equal(drafts.scopes, []string{"42"}) {
		t.Errorf("read for %q", drafts.scopes)
	}
}

// A tenant has one video decoded at a time: a second request takes its turn when the
// first ends, and is turned away when it does not.
func TestAssistGate_OneForEachTenant(t *testing.T) {
	g := newAssistGate(2)
	ctx := context.Background()
	release, err := g.acquire(ctx, "1", time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := g.acquire(ctx, "2", time.Millisecond); err != nil {
		t.Errorf("another tenant: %v", err)
	} else {
		other()
	}
	var busy *simulationUnavailable
	if _, err := g.acquire(ctx, "1", time.Millisecond); !errors.As(err, &busy) || busy.reason != "assist_busy" {
		t.Errorf("the same tenant: %v", err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := g.acquire(gone, "1", time.Minute); !errors.As(err, new(clientGone)) {
		t.Errorf("a client that left: %v", err)
	}
	next := make(chan error)
	go func() {
		release, err := g.acquire(ctx, "1", time.Minute)
		if err == nil {
			release()
		}
		next <- err
	}()
	release()
	if err := <-next; err != nil {
		t.Errorf("after the first: %v", err)
	}
}

// The slots are the process's: a tenant turned away for want of one keeps no turn.
func TestAssistGate_BoundsEveryTenantTogether(t *testing.T) {
	g := newAssistGate(1)
	ctx := context.Background()
	release, err := g.acquire(ctx, "1", time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	var busy *simulationUnavailable
	if _, err := g.acquire(ctx, "2", time.Millisecond); !errors.As(err, &busy) || busy.reason != "assist_busy" {
		t.Errorf("no slot left: %v", err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := g.acquire(gone, "2", time.Minute); !errors.As(err, new(clientGone)) {
		t.Errorf("a client that left: %v", err)
	}
	release()
	again, err := g.acquire(ctx, "2", time.Millisecond)
	if err != nil {
		t.Fatalf("once the slot is free: %v", err)
	}
	again()
}

func TestTranscriptionAssist_IsTurnedAwayWhileOneRuns(t *testing.T) {
	was := assistWait
	assistWait = time.Millisecond
	defer func() { assistWait = was }()
	ts := newTranscriptionServer(t, 0)
	st := createDraft(t, ts, "77")
	release, err := assists.acquire(context.Background(), "77", time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	trace, _ := aVideo(2)
	status, body := gesture(t, ts, "77", "/v1/transcriptions.assist", 0, map[string]any{"id": st.ID, "trace": trace})
	if status != http.StatusServiceUnavailable || !strings.Contains(string(body), "assist_busy") {
		t.Errorf("%d %s", status, body)
	}
}
