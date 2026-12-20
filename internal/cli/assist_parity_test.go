package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/internal/server"
	"github.com/kevung/blunderdb/pkg/blunderdb/assist/assisttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

// The desktop, `call` and the daemon propose the same plays, batch by batch, with the
// engine's prior and without it.
func TestAssist_TheThreeModesProposeTheSame(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	db := database.NewDatabase()
	if err := db.SetupDatabase(path); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	st, err := db.CreateTranscription(transcript.Header{MatchLength: 5})
	if err != nil {
		t.Fatal(err)
	}

	// The picture after the first roll leans towards a blunder, 13/10 6/5, that the prior
	// alone does not play: a mode that loses the setting answers otherwise.
	var shown []assisttest.Roll
	pos := domain.InitializePosition()
	pos.DecisionType, pos.PlayerOnRoll = domain.CheckerAction, domain.Black
	var leaning *domain.Board
	for i, roll := range [][2]int{{3, 1}, {6, 4}, {5, 2}, {4, 1}, {6, 5}, {3, 2}} {
		pos.Dice = roll
		shown = append(shown, assisttest.Roll{MS: int64(i+1) * assisttest.EveryMS, Dice: roll, Before: pos.Board, Leaning: leaning})
		leaning = nil
		plays := domain.LegalMoves(&pos)
		next := plays[0].Result.Board
		if i == 0 {
			next, leaning = reached(t, plays, "8/5 6/5"), new(domain.Board)
			*leaning = reached(t, plays, "13/10 6/5")
		}
		pos.Board, pos.PlayerOnRoll = next, 1-pos.PlayerOnRoll
	}
	trace := assisttest.Trace(shown)

	store, err := sqlite.Open(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv, err := server.New(server.Options{Storage: store, Logger: slog.New(slog.DiscardHandler), Transcription: true})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	var answers []string
	for _, setting := range []string{"", `"noPrior":true,`} {
		body := fmt.Sprintf(`{"id":%d,"at":0,%s"trace":%s}`, st.ID, setting, trace)
		answers = append(answers, proposedByAll(t, db, st.ID, path, srv, body))
	}
	if answers[0] == answers[1] {
		t.Error("the setting changes nothing")
	}
	if !strings.Contains(answers[0], `"reason":"prior","seen":"13/10 6/5"`) || strings.Contains(answers[1], `"prior"`) {
		t.Errorf("with the prior\n%s\nwithout\n%s", answers[0], answers[1])
	}
}

func reached(t *testing.T, plays []domain.LegalPlay, notation string) domain.Board {
	t.Helper()
	for _, p := range plays {
		if p.Notation == notation {
			return p.Result.Board
		}
	}
	t.Fatalf("%s is no legal play", notation)
	return domain.Board{}
}

// proposedByAll is what the desktop answers to body, checked against the daemon and
// `call`.
func proposedByAll(t *testing.T, db *database.Database, id int64, path string, srv *server.Server, body string) string {
	t.Helper()

	var r transcription.AssistRequest
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatal(err)
	}
	batches, err := database.AssistTranscription(context.Background(), db, id, r)
	if err != nil {
		t.Fatal(err)
	}
	var desktop bytes.Buffer
	plays := 0
	for b, err := range batches {
		if err != nil {
			t.Fatal(err)
		}
		plays += len(b.Actions)
		if err := json.NewEncoder(&desktop).Encode(b); err != nil {
			t.Fatal(err)
		}
	}
	if plays < 5 {
		t.Fatalf("%d plays proposed", plays)
	}

	answer := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/transcriptions.assist", bytes.NewBufferString(body))
	req.Header.Set("X-Tenant-ID", "1")
	srv.Handler().ServeHTTP(answer, req)
	if answer.Code != http.StatusOK || answer.Body.String() != desktop.String() {
		t.Errorf("the daemon answers %d\n%s\nthe desktop\n%s", answer.Code, answer.Body, &desktop)
	}

	file := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	called := stdoutOf(t, func() error {
		return server.RunCall([]string{"transcriptions.assist", "--dsn", path, "--json-file", file})
	})
	if called != desktop.String() {
		t.Errorf("call answers\n%s\nthe desktop\n%s", called, &desktop)
	}
	return desktop.String()
}

func stdoutOf(t *testing.T, run func() error) string {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stdout
	os.Stdout = write
	got := make(chan []byte)
	go func() {
		all, _ := io.ReadAll(read)
		got <- all
	}()
	err = run()
	os.Stdout = was
	_ = write.Close()
	out := <-got
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return string(out)
}
