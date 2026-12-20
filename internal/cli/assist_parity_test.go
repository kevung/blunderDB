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
	"testing"

	"github.com/kevung/blunderdb/internal/server"
	"github.com/kevung/blunderdb/pkg/blunderdb/assist/assisttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

// The desktop, `call` and the daemon propose the same plays, batch by batch.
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

	var shown []assisttest.Roll
	pos := domain.InitializePosition()
	pos.DecisionType, pos.PlayerOnRoll = domain.CheckerAction, domain.Black
	for i, roll := range [][2]int{{3, 1}, {6, 4}, {5, 2}, {4, 1}, {6, 5}, {3, 2}} {
		pos.Dice = roll
		shown = append(shown, assisttest.Roll{MS: int64(i+1) * assisttest.EveryMS, Dice: roll, Before: pos.Board})
		pos.Board, pos.PlayerOnRoll = domain.LegalMoves(&pos)[0].Result.Board, 1-pos.PlayerOnRoll
	}
	body := fmt.Sprintf(`{"id":%d,"at":0,"trace":%s}`, st.ID, assisttest.Trace(shown))

	var r transcription.AssistRequest
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatal(err)
	}
	batches, err := database.AssistTranscription(context.Background(), db, st.ID, r)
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
