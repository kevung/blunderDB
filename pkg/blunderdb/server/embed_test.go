package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kevung/blunderdb/internal/server/middleware"
)

// errorEnvelope mirrors the wire shape of internal/server's error responses
// ({"error":{"code":"...","message":"..."}}) — that type is unexported, so an
// embedder (this package, and any real one like gammonGo) can only observe it
// over the wire, exactly like this test does.
type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// serve boots the engine an embedder gets from cfg, over an in-memory SQLite
// store, and answers one request.
func serve(t *testing.T, cfg Config, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	cfg.Backend, cfg.DSN = "sqlite", ":memory:"
	h, closer, err := Bootstrap(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	defer closer.Close()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Every Config field reaches internal/server.Options: each case observes one
// of them over the wire, the way an embedder (gammonGo) sees it.
func TestBootstrapAppliesItsConfig(t *testing.T) {
	tenant := map[string]string{TenantHeader: "1"}
	cases := []struct {
		name         string
		cfg          Config
		method, path string
		body         string
		hdr          map[string]string
		want         int // 0: routed, neither 404 nor 5xx
	}{
		{"healthz is public", Config{EnableMetrics: true}, http.MethodGet, "/healthz", "", nil, http.StatusOK},
		{"the opening book is served", Config{}, http.MethodPost, "/v1/openingbook.status", "{}", tenant, http.StatusOK},
		{"a body over MaxBodyBytes is refused", Config{MaxBodyBytes: 16}, http.MethodPost, "/v1/positions.exists",
			`{"zobrist": 1, "padding": "this is well over sixteen bytes"}`, tenant, http.StatusRequestEntityTooLarge},
		{"read tenants untrusted by default", Config{}, http.MethodPost, "/v1/across.matchesList", "{}",
			map[string]string{TenantHeader: "1", ReadTenantsHeader: "1"}, http.StatusBadRequest},
		{"read tenants trusted", Config{TrustReadTenants: true}, http.MethodPost, "/v1/across.matchesList", "{}",
			map[string]string{TenantHeader: "1", ReadTenantsHeader: "1"}, http.StatusOK},
		{"transcription off by default", Config{}, http.MethodPost, "/v1/transcriptions.create",
			`{"header":{"matchLength":7}}`, tenant, http.StatusNotFound},
		{"transcription on", Config{Transcription: true, TranscriptionTTL: time.Minute}, http.MethodPost,
			"/v1/transcriptions.create", `{"header":{"matchLength":7}}`, tenant, http.StatusOK},
		{"direction gestures off by default", Config{}, http.MethodPost, "/v1/directions.create", "{}", tenant, http.StatusNotFound},
		{"direction reads always on", Config{}, http.MethodPost, "/v1/directions.list", "{}", tenant, http.StatusOK},
		{"direction gestures on", Config{EnableDirection: true}, http.MethodPost, "/v1/directions.create", "{}", tenant, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := serve(t, c.cfg, c.method, c.path, c.body, c.hdr).Code
			if c.want == 0 && (got == http.StatusNotFound || got >= 500) || c.want != 0 && got != c.want {
				t.Errorf("status %d, want %d", got, c.want)
			}
		})
	}
	if TenantHeader != middleware.TenantHeader || ReadTenantsHeader != "X-Read-Tenants" {
		t.Errorf("exported header names drifted: %q, %q", TenantHeader, ReadTenantsHeader)
	}
}

// A real /v1 route still enforces the tenant header with an envelope the
// embedder can parse. The route must be a real one: an unknown route hits the
// catch-all 404 and would pass "not 200" vacuously.
func TestBootstrapKeepsTheTenantGate(t *testing.T) {
	rec := serve(t, Config{}, http.MethodPost, "/v1/positions.save", "{}", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400 (body %q)", rec.Code, rec.Body.String())
	}
	var env errorEnvelope
	if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
		t.Fatalf("decode error envelope: %v (body %q)", err, rec.Body.String())
	}
	if env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, middleware.TenantHeader) {
		t.Errorf("envelope %+v, want code invalid naming %q", env.Error, middleware.TenantHeader)
	}
}

// Config.CORSAllowOrigin: a matching Origin header is echoed back.
func TestBootstrapAppliesCORSAllowOrigin(t *testing.T) {
	rec := serve(t, Config{CORSAllowOrigin: "https://example.test"}, http.MethodGet, "/healthz", "",
		map[string]string{"Origin": "https://example.test"})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://example.test" {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, "https://example.test")
	}
}
