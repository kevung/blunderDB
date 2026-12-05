package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/internal/server/metrics"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// newTestServer builds a Server backed by a fresh in-memory SQLite database.
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	ts, _ := newTestServerAndHandler(t)
	return ts
}

// newTestServerAndHandler is newTestServer for a test that needs the Server
// itself — to stage a job registry, say, rather than race one into existence.
func newTestServerAndHandler(t *testing.T) (*httptest.Server, *Server) {
	t.Helper()
	st, err := sqlite.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	srv, err := New(Options{
		Storage:       st,
		Metrics:       metrics.New(),
		EnableMetrics: true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, srv
}

func TestMetricsEndpoint(t *testing.T) {
	ts := newTestServer(t)
	// Generate one request so a counter exists.
	warm, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	warm.Body.Close()
	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	out, _ := io.ReadAll(resp.Body)
	text := string(out)
	if !strings.Contains(text, "blunderdb_http_requests_total") {
		t.Fatalf("metrics output missing request counter:\n%s", text)
	}
	if !strings.Contains(text, "blunderdb_http_request_duration_seconds_bucket") {
		t.Fatalf("metrics output missing latency histogram:\n%s", text)
	}
}
