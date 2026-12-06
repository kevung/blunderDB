package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tournoi "github.com/kevung/nicomaque"

	"github.com/kevung/blunderdb/internal/server/metrics"
	"github.com/kevung/blunderdb/internal/server/middleware"
	"github.com/kevung/blunderdb/pkg/blunderdb/direction/service"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// gestureServer is a SQLite daemon started with --direction.
func gestureServer(t *testing.T) (*httptest.Server, *Server) {
	t.Helper()
	st, err := sqlite.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return gestureServerOn(t, st)
}

func gestureServerOn(t *testing.T, st storage.Storage) (*httptest.Server, *Server) {
	t.Helper()
	srv, err := New(Options{Storage: st, Metrics: metrics.New(), EnableDirection: true})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, srv
}

// gestureResult is what a test reads of a gesture's answer.
type gestureResult struct {
	status   int
	version  string
	replayed bool
	body     []byte
	header   http.Header
}

// send posts body to path as tenant, with If-Match and Idempotency-Key when given.
func send(t *testing.T, ts *httptest.Server, tenant, path, body, ifMatch, key string) gestureResult {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, ts.URL+path, strings.NewReader(body))
	req.Header.Set(middleware.TenantHeader, tenant)
	req.Header.Set("Content-Type", "application/json")
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	if key != "" {
		req.Header.Set(IdempotencyKeyHeader, key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Error(err)
		return gestureResult{}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return gestureResult{status: resp.StatusCode, version: resp.Header.Get(versionHeader),
		replayed: resp.Header.Get(idempotencyReplayedHeader) == "true", body: b, header: resp.Header}
}

// versionOf reads the Direction and returns the version its gestures state.
func (f directedFixture) versionOf(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	r := send(t, ts, f.tenant, "/v1/directions.get", f.body(""), "", "")
	if r.status != http.StatusOK || r.version == "" {
		t.Fatalf("directions.get: status %d, version %q, body %.200s", r.status, r.version, r.body)
	}
	return r.version
}

// body is the JSON naming the fixture's Direction, with extra fields appended.
func (f directedFixture) body(extra string) string {
	b := `{"tournamentId":` + strconv.FormatInt(f.tournamentID, 10)
	if extra != "" {
		b += "," + extra
	}
	return b + "}"
}

// running is the fixture's running matches, as the service sees them.
func (f directedFixture) running(t *testing.T) []*tournoi.Match {
	t.Helper()
	v, err := f.svc.GetDirection(f.ctx, f.tournamentID)
	if err != nil {
		t.Fatal(err)
	}
	return v.Running
}

// resultBody enters m as won by its first player.
func (f directedFixture) resultBody(m *tournoi.Match) string {
	return f.body(`"matchId":"` + string(m.ID) + `","winner":"` + string(m.A) + `"`)
}

// TestDirectionGestures_AbsentWithoutFlag: without --direction a gesture is a route that does
// not exist; the reads stay.
func TestDirectionGestures_AbsentWithoutFlag(t *testing.T) {
	ts, srv := newTestServerAndHandler(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	v := f.versionOf(t, ts)
	for _, path := range []string{"/v1/directions.enterResult", "/v1/directions.create", "/v1/rencontres.setBreaks", "/v1/rencontres.create",
		"/v1/rencontres.setTables", "/v1/rencontres.setEventRooms", "/v1/directions.setTables"} {
		if r := send(t, ts, "1", path, f.body(""), v, ""); r.status != http.StatusNotFound {
			t.Errorf("%s without --direction: status %d; want 404", path, r.status)
		}
	}
	for _, p := range srv.Paths() {
		if strings.HasSuffix(p, ".enterResult") || strings.HasSuffix(p, ".setBreaks") || strings.HasSuffix(p, ".setTables") {
			t.Errorf("Paths() lists %s without --direction", p)
		}
	}
}

// TestDirectionSimulate: a format is simulated without any Tournament, only under
// --direction; a request past the bounds is the caller's error.
func TestDirectionSimulate(t *testing.T) {
	const body = `{"config":{"name":"Open","tables":{"count":4},"phases":[{"kind":"swiss_lives","length":5,"lives":2,"mode":"continuous"}]},
		"players":16,"tables":6,"start":"2026-10-01T09:00:00Z","runs":10,"seed":3}`
	plain, _ := newTestServerAndHandler(t)
	if r := send(t, plain, "1", "/v1/directions.simulate", body, "", ""); r.status != http.StatusNotFound {
		t.Errorf("directions.simulate without --direction: status %d; want 404", r.status)
	}

	ts, _ := gestureServer(t)
	r := send(t, ts, "1", "/v1/directions.simulate", body, "", "")
	var got service.Simulation
	if err := json.Unmarshal(r.body, &got); err != nil || r.status != http.StatusOK {
		t.Fatalf("directions.simulate: status %d, body %.300s (%v)", r.status, r.body, err)
	}
	if got.Runs != 10 || got.Matches == 0 || got.MinutesP50 <= 0 || got.EstimatedEnd == "" || got.PeakTables != 6 || len(got.Warnings) != 0 {
		t.Errorf("directions.simulate = %+v; want ten runs summarised on the six tables of the request, without warning", got)
	}
	if again := send(t, ts, "1", "/v1/directions.simulate", body, "", ""); string(again.body) != string(r.body) {
		t.Errorf("the same request answered\n%s\nthen\n%s", r.body, again.body)
	}
	for bad, want := range map[string]string{
		strings.Replace(body, `"runs":10`, `"runs":100000`, 1):                    "1 to 200 runs, not 100000",
		strings.Replace(body, `"players":16`, `"players":100000`, 1):              "2 to 512 players, not 100000",
		strings.Replace(body, `"players":16`, `"players":3000000000`, 1):          "2 to 512 players, not 3000000000",
		strings.Replace(body, `"players":16`, `"players":1000000000000`, 1):       "2 to 512 players, not 1000000000000",
		strings.Replace(body, `"players":16`, `"players":9000000000000000000`, 1): "2 to 512 players, not 9000000000000000000",
		strings.Replace(body, `"players":16`, `"players":-3`, 1):                  "2 to 512 players, not -3",
		strings.Replace(body, `"length":5`, `"length":1000000000`, 1):             "length is 0 to 99, not 1000000000",
		strings.Replace(body, `"lives":2`, `"lives":1000000000`, 1):               "lives is 0 to 100, not 1000000000",
		`{}`: "empty configuration",
	} {
		if r := send(t, ts, "1", "/v1/directions.simulate", bad, "", ""); r.status != http.StatusUnprocessableEntity || !strings.Contains(string(r.body), want) {
			t.Errorf("directions.simulate %.60s…: status %d, body %.200s; want 422 and %q", bad, r.status, r.body, want)
		}
	}
	huge := strings.Replace(body, `"name":"Open"`, `"name":"`+strings.Repeat("x", simulateMaxBodyBytes)+`"`, 1)
	if r := send(t, ts, "1", "/v1/directions.simulate", huge, "", ""); r.status != http.StatusRequestEntityTooLarge {
		t.Errorf("directions.simulate with a body past its cap: status %d; want 413", r.status)
	}
}

// TestDirectionSimulate_ThirdAtOnceIsBusy: with both slots held, a third simulation is turned
// away with 503 rather than taking a third processor.
func TestDirectionSimulate_ThirdAtOnceIsBusy(t *testing.T) {
	was := service.SimulateBudget
	t.Cleanup(func() { service.SimulateBudget = was })
	// The wait for a slot outlasts the budget: a short one keeps the test short.
	service.SimulateBudget = time.Millisecond
	// The two slots are held here, not by two requests: how long a simulation computes is
	// the service's to decide, and two that end early never overlap.
	first, err := simulations.acquire(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := simulations.acquire(context.Background(), "a")
	if err != nil {
		first()
		t.Fatal(err)
	}
	ts, _ := gestureServer(t)
	const body = `{"config":{"name":"Open","phases":[{"kind":"swiss_lives","length":7,"lives":2,"mode":"continuous"}]},"players":16,"runs":5,"seed":1}`
	// The third is told the simulations are busy — not that a write holds the database —
	// and when to come back.
	r := send(t, ts, "1", "/v1/directions.simulate", body, "", "")
	if r.status != http.StatusServiceUnavailable || !strings.Contains(string(r.body), `"reason":"simulation_busy"`) ||
		!strings.Contains(string(r.body), "simulation busy") || strings.Contains(string(r.body), "database") || r.header.Get("Retry-After") == "" {
		t.Errorf("a third simulation at once: status %d, Retry-After %q, body %.200s; want 503 simulation_busy with a Retry-After", r.status, r.header.Get("Retry-After"), r.body)
	}
	first()
	second()
	if total, waiting := simulations.running(); total != 0 || waiting != 0 {
		t.Errorf("after the three: %d slots held, %d waiting; want none", total, waiting)
	}
}

func isSimulationBusy(err error) bool {
	var u *simulationUnavailable
	return errors.As(err, &u) && u.reason == "simulation_busy" && !errors.Is(err, storage.ErrBusy)
}

// TestDirectionSimulate_TooHeavyIsNotInvalid: a request within the bounds that no run of fits
// in the budget is 503 too_heavy, saying what to reduce — the caller tells it from a
// malformed request, which stays 400.
func TestDirectionSimulate_TooHeavyIsNotInvalid(t *testing.T) {
	was := service.SimulateBudget
	t.Cleanup(func() { service.SimulateBudget = was })
	service.SimulateBudget = time.Nanosecond
	ts, _ := gestureServer(t)
	const body = `{"config":{"name":"Open","phases":[{"kind":"swiss_lives","length":7,"lives":2,"mode":"continuous"}]},"players":256,"runs":5,"seed":1}`
	r := send(t, ts, "1", "/v1/directions.simulate", body, "", "")
	if r.status != http.StatusServiceUnavailable || !strings.Contains(string(r.body), `"code":"unavailable"`) ||
		!strings.Contains(string(r.body), `"reason":"too_heavy"`) || !strings.Contains(string(r.body), "fewer players") {
		t.Errorf("a simulation with no time: status %d, body %.300s; want 503 too_heavy and what to reduce", r.status, r.body)
	}
}

// TestDirectionSimulate_ClientGoneWhileWaiting: a caller that leaves while it waits for a slot
// is no failure of the daemon: 499, no envelope, nothing recorded as an internal error.
func TestDirectionSimulate_ClientGoneWhileWaiting(t *testing.T) {
	a1, _ := simulations.acquire(context.Background(), "a")
	a2, _ := simulations.acquire(context.Background(), "a")
	defer a1()
	defer a2()
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan error, 1)
	go func() {
		_, err := simulate(ctx, "b", service.SimulateRequest{})
		got <- err
	}()
	for _, waiting := simulations.running(); waiting < 1; _, waiting = simulations.running() {
		runtime.Gosched()
	}
	cancel()
	err := <-got
	if !errors.As(err, new(clientGone)) || !errors.Is(err, context.Canceled) {
		t.Fatalf("a caller gone while waiting: %v; want it marked as gone", err)
	}
	rec := &erroredRecorder{ResponseRecorder: httptest.NewRecorder()}
	writeStorageError(rec, err)
	if rec.Code != statusClientClosedRequest || rec.Body.Len() != 0 || rec.err != nil {
		t.Errorf("answered %d, body %q, recorded %v; want 499, nothing written, nothing recorded", rec.Code, rec.Body, rec.err)
	}
	if _, waiting := simulations.running(); waiting != 0 {
		t.Errorf("%d still waiting after the caller left", waiting)
	}
}

// erroredRecorder is a response recorder the way the logging middleware wraps one: it
// keeps the error a handler records as an internal failure.
type erroredRecorder struct {
	*httptest.ResponseRecorder
	err error
}

func (r *erroredRecorder) SetErr(err error) { r.err = err }

// TestSimulateGate_OneTenantCannotHoldEverySlot: the slots are the process's, so a tenant
// takes a second one only while no other tenant waits, and the tenant that waited is served
// first.
func TestSimulateGate_OneTenantCannotHoldEverySlot(t *testing.T) {
	g := newSimulateGate(2, 1)
	ctx := context.Background()
	a1, err1 := g.acquire(ctx, "a")
	a2, err2 := g.acquire(ctx, "a")
	if err1 != nil || err2 != nil {
		t.Fatalf("alone, a tenant takes both slots: %v, %v", err1, err2)
	}
	if _, err := g.acquire(ctx, "a"); !isSimulationBusy(err) {
		t.Errorf("a third slot for the same tenant: %v; want busy at once", err)
	}
	got := make(chan error, 1)
	var b func()
	go func() {
		var err error
		b, err = g.acquire(ctx, "b")
		got <- err
	}()
	for _, waiting := g.running(); waiting < 1; _, waiting = g.running() {
		runtime.Gosched()
	}
	if _, err := g.acquire(ctx, "c"); !isSimulationBusy(err) {
		t.Errorf("past the queue's length: %v; want busy at once", err)
	}
	a1()
	if err := <-got; err != nil {
		t.Fatalf("the tenant that waited: %v; want the slot just released", err)
	}
	a2()
	// One slot is free and "b" holds the other: "a" takes it back only because nobody waits.
	a3, err := g.acquire(ctx, "a")
	if err != nil {
		t.Fatalf("a free slot nobody waits for: %v", err)
	}
	a3()
	b()
	if total, waiting := g.running(); total != 0 || waiting != 0 {
		t.Errorf("at the end: %d slots held, %d waiting; want none", total, waiting)
	}
}

// TestSimulateGate_HolderYieldsToWaiter: in the instant a slot is free and another tenant
// still waits for it, the tenant that already holds one does not take it.
func TestSimulateGate_HolderYieldsToWaiter(t *testing.T) {
	g := newSimulateGate(2, 4)
	ctx := context.Background()
	if _, err := g.acquire(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	g.waiting = 1
	if _, err := g.acquire(ctx, "a"); !isSimulationBusy(err) {
		t.Errorf("a holder while another tenant waits: %v; want busy", err)
	}
	if _, err := g.acquire(ctx, "b"); err != nil {
		t.Errorf("a tenant holding nothing, a slot free: %v; want the slot", err)
	}
}

// TestDirectionClock_EndRange: the estimated end comes with its early and late bounds, in
// order.
func TestDirectionClock_EndRange(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	_, b := readAs(t, ts, "1", "/v1/directions.clock", f.body(""), "")
	var c service.ClockView
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatalf("directions.clock = %s (%v)", b, err)
	}
	parse := func(s string) time.Time {
		at, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatalf("clock %s: %q is not a time", b, s)
		}
		return at
	}
	early, end, late := parse(c.EstimatedEndEarly), parse(c.EstimatedEnd), parse(c.EstimatedEndLate)
	if early.After(end) || end.After(late) || !early.Before(late) {
		t.Errorf("clock ends = %s, %s, %s; want early ≤ estimated ≤ late, and a range", c.EstimatedEndEarly, c.EstimatedEnd, c.EstimatedEndLate)
	}
}

// TestDirectionGestures_RequireIfMatch: a gesture states its version, or is refused 428 — and
// nothing is written.
func TestDirectionGestures_RequireIfMatch(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	m := f.running(t)[0]
	for _, h := range []string{"", "*", `W/"x"`} {
		r := send(t, ts, "1", "/v1/directions.enterResult", f.resultBody(m), h, "")
		if r.status != http.StatusPreconditionRequired || !strings.Contains(string(r.body), CodePreconditionRequired) {
			t.Errorf("If-Match %q: status %d, body %.200s; want 428", h, r.status, r.body)
		}
	}
	if got := len(f.running(t)); got != 2 {
		t.Errorf("%d matches running after refused gestures; want 2", got)
	}
}

// TestDirectionGestures_RaceOneConflict: two gestures decided on one reading, sent together —
// each valid on its own — and exactly one applies; the other gets 409 with the fresh state.
func TestDirectionGestures_RaceOneConflict(t *testing.T) {
	ts, srv := gestureServer(t)
	checkRaceOneConflict(t, ts, seedDirection(t, srv.opts.Storage, "1", "Open de Lyon"))
}

func checkRaceOneConflict(t *testing.T, ts *httptest.Server, f directedFixture) {
	t.Helper()
	run := f.running(t)
	if len(run) < 2 {
		t.Fatalf("%d running; the race needs two", len(run))
	}
	v := f.versionOf(t, ts)
	var wg sync.WaitGroup
	results := make([]gestureResult, 2)
	start := make(chan struct{})
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i] = send(t, ts, f.tenant, "/v1/directions.enterResult", f.resultBody(run[i]), v, "")
		}()
	}
	close(start)
	wg.Wait()

	var ok, conflict int
	for _, r := range results {
		switch r.status {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
			var env struct {
				Error struct {
					Code    string `json:"code"`
					Details struct {
						Version   string                 `json:"version"`
						Direction *service.DirectionView `json:"direction"`
					} `json:"details"`
				} `json:"error"`
			}
			if err := json.Unmarshal(r.body, &env); err != nil || env.Error.Code != CodeConflict ||
				env.Error.Details.Direction == nil || env.Error.Details.Version == "" {
				t.Errorf("409 without the fresh state: %v, %.300s", err, r.body)
			}
			if r.version != quoteVersion(env.Error.Details.Version) {
				t.Errorf("409 header version %q, details %q", r.version, env.Error.Details.Version)
			}
		default:
			t.Errorf("status %d, body %.200s", r.status, r.body)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("%d applied, %d refused; want exactly one of each", ok, conflict)
	}
	if got := len(f.running(t)); got != 1 {
		t.Errorf("%d running after the race; want 1", got)
	}
}

// TestDirectionGestures_VersionChain: a gesture answers with the version it left, which is the
// next read's, and the next gesture goes through on it; the old one is stale.
func TestDirectionGestures_VersionChain(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	v0 := f.versionOf(t, ts)
	r := send(t, ts, "1", "/v1/directions.addNote", f.body(`"text":"pause café"`), v0, "")
	if r.status != http.StatusOK || r.version == "" || r.version == v0 {
		t.Fatalf("addNote: status %d, version %q (was %q), body %.200s", r.status, r.version, v0, r.body)
	}
	if got := f.versionOf(t, ts); got != r.version {
		t.Errorf("read after the gesture: version %q; the gesture answered %q", got, r.version)
	}
	if r2 := send(t, ts, "1", "/v1/directions.addNote", f.body(`"text":"reprise"`), r.version, ""); r2.status != http.StatusOK {
		t.Errorf("gesture on the answered version: status %d, body %.200s", r2.status, r2.body)
	}
	if r3 := send(t, ts, "1", "/v1/directions.addNote", f.body(`"text":"trop tard"`), v0, ""); r3.status != http.StatusConflict {
		t.Errorf("gesture on the first version: status %d; want 409", r3.status)
	}
	// A room gesture states the Rencontre's version — the same token its members carry.
	rb := `{"id":` + strconv.FormatInt(f.rencontreID, 10) + `,"table":4,"out":true}`
	rv := send(t, ts, "1", "/v1/rencontres.get", `{"id":`+strconv.FormatInt(f.rencontreID, 10)+`}`, "", "").version
	if rv != f.versionOf(t, ts) {
		t.Errorf("the room's version %q differs from its member's", rv)
	}
	if r4 := send(t, ts, "1", "/v1/rencontres.setTableOutOfService", rb, rv, ""); r4.status != http.StatusOK || r4.version == rv {
		t.Errorf("setTableOutOfService: status %d, version %q, body %.200s", r4.status, r4.version, r4.body)
	}
}

// TestDirectionGestures_Idempotent: a gesture resent with its Idempotency-Key — a lost answer,
// a double click — applies once, and the second answer is the first, replayed.
func TestDirectionGestures_Idempotent(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	m := f.running(t)[0]
	v := f.versionOf(t, ts)
	first := send(t, ts, "1", "/v1/directions.enterResult", f.resultBody(m), v, "k-1")
	again := send(t, ts, "1", "/v1/directions.enterResult", f.resultBody(m), v, "k-1")
	if first.status != http.StatusOK || again.status != http.StatusOK || !again.replayed || !bytes.Equal(first.body, again.body) {
		t.Fatalf("first %d, again %d (replayed %v); want the same 200 twice", first.status, again.status, again.replayed)
	}
	hist, err := f.svc.History(f.ctx, f.tournamentID, "", string(m.ID))
	if err != nil {
		t.Fatal(err)
	}
	results := 0
	for _, h := range hist {
		if strings.Contains(h.Kind, "result") {
			results++
		}
	}
	if results != 1 {
		t.Errorf("%d results recorded for %s; want 1 (history %+v)", results, m.ID, hist)
	}
	// The creations take no version, and the key alone keeps them from creating twice.
	c1 := send(t, ts, "1", "/v1/rencontres.create", `{"name":"Annexe","tables":2}`, "", "k-2")
	c2 := send(t, ts, "1", "/v1/rencontres.create", `{"name":"Annexe","tables":2}`, "", "k-2")
	if c1.status != http.StatusOK || !c2.replayed {
		t.Errorf("rencontres.create: %d then replayed=%v", c1.status, c2.replayed)
	}
	if list, _ := f.svc.ListRencontres(f.ctx); len(list) != 2 {
		t.Errorf("%d Rencontres; want 2 (the fixture's and one Annexe)", len(list))
	}
}

// TestDirectionGestures_SingleTenantSQLite: a SQLite daemon has one tenant; no other reaches
// its Directions.
func TestDirectionGestures_SingleTenantSQLite(t *testing.T) {
	st, err := sqlite.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := New(Options{Storage: st, SingleTenant: true, EnableDirection: true})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	f := seedDirection(t, st, "1", "Open de Lyon")
	v := f.versionOf(t, ts)
	if r := send(t, ts, "2", "/v1/directions.addNote", f.body(`"text":"intrus"`), v, ""); r.status != http.StatusBadRequest {
		t.Errorf("tenant 2 on a single-tenant daemon: status %d; want 400", r.status)
	}
}

// TestDirectionGestures_WritePages: the display page is the service's business — a gesture
// sent to the daemon rewrites the page in the folder the database names.
func TestDirectionGestures_WritePages(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	dir := t.TempDir()
	if _, err := f.svc.SetRencontreOutputDir(f.ctx, f.rencontreID, dir); err != nil {
		t.Fatal(err)
	}
	// What setting the folder wrote goes: only the gesture's own writing may remain.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	m := f.running(t)[0]
	if r := send(t, ts, "1", "/v1/directions.enterResult", f.resultBody(m), f.versionOf(t, ts), ""); r.status != http.StatusOK {
		t.Fatalf("enterResult: %d %.200s", r.status, r.body)
	}
	if pages := htmlUnder(t, dir); len(pages) < 2 {
		t.Errorf("after a gesture, %v under %s; want the event's page and the room's", pages, dir)
	}
	// The gesture's answer never names a path of the server's disk.
	r := send(t, ts, "1", "/v1/directions.addNote", f.body(`"text":"x"`), f.versionOf(t, ts), "")
	if strings.Contains(string(r.body), dir) {
		t.Errorf("a gesture's answer names the server's folder: %.300s", r.body)
	}
}

// TestRunCallDirectionGesture: `call` serves the gestures, with --if-match, as the daemon does.
func TestRunCallDirectionGesture(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "call.db")
	st, err := sqlite.Open(context.Background(), dbPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := seedDirection(t, st, "1", "Open de Lyon")
	v, err := f.svc.DirectionVersion(f.ctx, f.tournamentID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	note := f.body(`"text":"par call"`)
	if _, err := captureStdout(t, func() error {
		return RunCall([]string{"directions.addNote", "--db", dbPath, "--json", note})
	}); err == nil {
		t.Error("call without --if-match succeeded; want 428")
	}
	out, err := captureStdout(t, func() error {
		return RunCall([]string{"directions.addNote", "--db", dbPath, "--if-match", v, "--json", note})
	})
	if err != nil || !strings.Contains(out, `"tournamentId"`) {
		t.Fatalf("call directions.addNote: %v (out=%.300s)", err, out)
	}
}

// htmlUnder lists the HTML files under dir.
func htmlUnder(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".html") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// TestDirectionGestures_RefusalIsInvalid: a gesture the engine refuses — an unknown match — is
// the client's request, a 400, and writes nothing.
func TestDirectionGestures_RefusalIsInvalid(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	v := f.versionOf(t, ts)
	r := send(t, ts, "1", "/v1/directions.enterResult", f.body(`"matchId":"nope","winner":"aa"`), v, "")
	if r.status != http.StatusUnprocessableEntity {
		t.Errorf("unknown match: status %d, body %.200s; want 422", r.status, r.body)
	}
	if got := f.versionOf(t, ts); got != v {
		t.Error("a refused gesture moved the version")
	}
}

// TestDirectionGestures_PageWarning: a page the gesture could not rewrite does not undo it, and
// the answer says which page, without the server's folder.
func TestDirectionGestures_PageWarning(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	dir := filepath.Join(t.TempDir(), "mur")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetRencontreOutputDir(f.ctx, f.rencontreID, dir); err != nil {
		t.Fatal(err)
	}
	// The folder becomes a file: every write under it fails.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/directions.enterResult", strings.NewReader(f.resultBody(f.running(t)[0])))
	req.Header.Set(middleware.TenantHeader, "1")
	req.Header.Set("If-Match", f.versionOf(t, ts))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d; a page that fails does not fail the gesture", resp.StatusCode)
	}
	got := resp.Header.Values(pageWarningHeader)
	if len(got) == 0 {
		t.Fatal("no Direction-Page-Warning although no page could be written")
	}
	for _, v := range got {
		if strings.Contains(v, dir) {
			t.Errorf("the warning names the server's folder: %q", v)
		}
	}
}

// TestDirectionGestures_DetachRewritesTheRoom: detaching a member rewrites the room's wall page,
// which no longer lists it.
func TestDirectionGestures_DetachRewritesTheRoom(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	seedSister(t, srv.opts.Storage, f, "Speed", "s")
	dir := t.TempDir()
	if _, err := f.svc.SetRencontreOutputDir(f.ctx, f.rencontreID, dir); err != nil {
		t.Fatal(err)
	}
	for _, e := range htmlUnder(t, dir) {
		if err := os.Remove(e); err != nil {
			t.Fatal(err)
		}
	}
	if r := send(t, ts, "1", "/v1/rencontres.detach", f.body(""), f.versionOf(t, ts), ""); r.status != http.StatusOK {
		t.Fatalf("detach: %d %.200s", r.status, r.body)
	}
	if pages := htmlUnder(t, dir); len(pages) < 2 {
		t.Errorf("after a detach, %v under %s; want the room's wall and the sister's page", pages, dir)
	}
}

// TestDirectionGestures_SetTables: a Tournament playing alone sets its table properties with its
// version; one attached to a Rencontre is refused, its tables being the Rencontre's.
func TestDirectionGestures_SetTables(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	body := f.body(`"tableSettings":[{"number":1,"name":"Stream","reserved":true}]`)
	if r := send(t, ts, "1", "/v1/directions.setTables", body, "", ""); r.status != http.StatusPreconditionRequired {
		t.Errorf("without If-Match: status %d; want 428", r.status)
	}
	if r := send(t, ts, "1", "/v1/directions.setTables", body, f.versionOf(t, ts), ""); r.status != http.StatusUnprocessableEntity {
		t.Errorf("attached event: status %d, body %.200s; want 422", r.status, r.body)
	}
	if err := f.svc.DetachFromRencontre(f.ctx, f.tournamentID); err != nil {
		t.Fatal(err)
	}
	r := send(t, ts, "1", "/v1/directions.setTables", body, f.versionOf(t, ts), "")
	if r.status != http.StatusOK || !strings.Contains(string(r.body), `"name":"Stream"`) {
		t.Fatalf("alone: status %d, body %.300s", r.status, r.body)
	}
	if r.version == "" || r.version != f.versionOf(t, ts) {
		t.Errorf("answered version %q, next read %q", r.version, f.versionOf(t, ts))
	}
}

// TestTrashRestoreRealignsTheRoom: /v1/trash.restore restores a Rencontre through the direction
// service, so its events come back on the room's tables, as the desktop does.
func TestTrashRestoreRealignsTheRoom(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	trashID, err := f.svc.TrashRencontre(f.ctx, f.rencontreID)
	if err != nil {
		t.Fatal(err)
	}
	cfg := `{"name":"Open de Lyon","tables":{"count":2},"phases":[{"kind":"swiss_lives","length":7,"lives":2,"mode":"continuous"}]}`
	if err := f.svc.SetDirectionConfig(f.ctx, f.tournamentID, cfg); err != nil {
		t.Fatal(err)
	}
	r := send(t, ts, "1", "/v1/trash.restore", `{"id":`+strconv.FormatInt(trashID, 10)+`}`, "", "")
	if r.status != http.StatusOK {
		t.Fatalf("trash.restore: %d %.200s", r.status, r.body)
	}
	v, err := f.svc.GetDirection(f.ctx, f.tournamentID)
	if err != nil {
		t.Fatal(err)
	}
	if v.RencontreID == 0 || v.Config.Tables.Count != 4 {
		t.Errorf("restored: rencontre %d, %d tables; want the room's 4", v.RencontreID, v.Config.Tables.Count)
	}
}

// TestDirectionGestures_AddParticipantKeepsGivenID: an entry brought with its identifier keeps
// it; one already entered is refused and nothing is written; without one it is derived from
// the name.
func TestDirectionGestures_AddParticipantKeepsGivenID(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	ids := func() map[string]bool {
		rows, err := f.svc.Participants(f.ctx, f.tournamentID)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, r := range rows {
			out[r.ID] = true
		}
		return out
	}

	r := send(t, ts, "1", "/v1/directions.addParticipant", f.body(`"id":"FFBG-0042","name":"Ada Lovelace"`), f.versionOf(t, ts), "")
	if r.status != http.StatusOK || !ids()["FFBG-0042"] || ids()["ada-lovelace"] {
		t.Fatalf("addParticipant with an id: status %d, entries %v, body %.200s; want the entry under FFBG-0042", r.status, ids(), r.body)
	}

	before := len(ids())
	v := f.versionOf(t, ts)
	r = send(t, ts, "1", "/v1/directions.addParticipant", f.body(`"id":"FFBG-0042","name":"Someone Else"`), v, "")
	if r.status != http.StatusUnprocessableEntity || len(ids()) != before || f.versionOf(t, ts) != v {
		t.Errorf("addParticipant with a taken id: status %d, %d entries (was %d), body %.200s; want 422 and nothing written", r.status, len(ids()), before, r.body)
	}

	r = send(t, ts, "1", "/v1/directions.addParticipant", f.body(`"name":"Grace Hopper"`), v, "")
	if r.status != http.StatusOK || !ids()["grace-hopper"] {
		t.Errorf("addParticipant without an id: status %d, entries %v; want grace-hopper", r.status, ids())
	}
}

// TestDirectionReads_FreeSlots: the byes a latecomer can still take are read as a list, and
// the place one names seats an entry.
func TestDirectionReads_FreeSlots(t *testing.T) {
	ts, srv := gestureServer(t)
	st := srv.opts.Storage
	ctx := storage.WithTenant(context.Background(), 1)
	svc := service.New(st, "1", nil)
	tid, err := st.Tournaments().Create(ctx, "1", "Coupe", "2026-10-01", "Lyon")
	if err != nil {
		t.Fatal(err)
	}
	cfg := `{"name":"Coupe","tables":{"count":4},"phases":[{"kind":"bracket","length":5}]}`
	if err := svc.CreateDirection(ctx, tid, cfg, 7); err != nil {
		t.Fatalf("CreateDirection: %v", err)
	}
	if err := svc.EnterParticipants(ctx, tid, `[{"id":"aa","name":"A"},{"id":"bb","name":"B"},{"id":"cc","name":"C"}]`); err != nil {
		t.Fatalf("EnterParticipants: %v", err)
	}
	if _, err := svc.ConfirmAllProposals(ctx, tid); err != nil {
		t.Fatalf("ConfirmAllProposals: %v", err)
	}
	f := directedFixture{tenant: "1", tournamentID: tid, svc: svc, ctx: ctx}

	_, b := readAs(t, ts, "1", "/v1/directions.freeSlots", f.body(""), "")
	var slots []service.FreeSlot
	if err := json.Unmarshal(b, &slots); err != nil || len(slots) != 1 || slots[0].Key == "" {
		t.Fatalf("directions.freeSlots = %s (%v); want the one bye of a three-player bracket", b, err)
	}
	extra := `"id":"late","name":"Latecomer","section":"` + slots[0].Section + `","key":"` + slots[0].Key + `"`
	if r := send(t, ts, "1", "/v1/directions.addParticipant", f.body(extra), f.versionOf(t, ts), ""); r.status != http.StatusOK {
		t.Fatalf("addParticipant on the free slot: status %d, body %.300s", r.status, r.body)
	}
	_, b = readAs(t, ts, "1", "/v1/directions.freeSlots", f.body(""), "")
	if err := json.Unmarshal(b, &slots); err != nil || len(slots) != 0 {
		t.Errorf("directions.freeSlots once taken = %s (%v); want none", b, err)
	}
	rows, _ := svc.Participants(ctx, tid)
	found := false
	for _, r := range rows {
		found = found || r.ID == "late"
	}
	if !found {
		t.Errorf("the latecomer is not entered under the id it brought: %+v", rows)
	}
}

// TestDirectionGestures_RoundGestures: the gestures of a round-based phase are routes of the
// daemon, and the engine's refusal of one that does not fit the format answers 400.
func TestDirectionGestures_RoundGestures(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	for _, c := range []struct{ path, extra string }{
		{"/v1/directions.placeBye", `"id":"nobody","round":1`},
		{"/v1/directions.cancelBye", `"id":"nobody","round":1`},
		{"/v1/directions.giveHalfBye", `"id":"nobody","round":1`},
		{"/v1/directions.cancelHalfBye", `"id":"nobody","round":1`},
		{"/v1/directions.replaceParticipant", `"id":"nobody","name":"Nouveau"`},
		{"/v1/directions.replacePair", `"id":"nobody","members":[{"name":"A"},{"name":"B"}]`},
		{"/v1/directions.swapParticipants", `"a":"nobody","b":"none"`},
		{"/v1/directions.startMatch", `"round":2,"a":"nobody","b":"none"`},
	} {
		v := f.versionOf(t, ts)
		if r := send(t, ts, "1", c.path, f.body(c.extra), v, ""); r.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, body %.200s; want 422", c.path, r.status, r.body)
		}
	}
}

// TestDirectionGestures_PreviewAndWithdrawResult: the preview of a correction answers a view and
// writes nothing — the version stays — while it still refuses a stale version; withdrawing a
// result is a gesture like the others: versioned, idempotent, refused once nothing is left.
func TestDirectionGestures_PreviewAndWithdrawResult(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	m := f.running(t)[0]
	v0 := f.versionOf(t, ts)
	entered := send(t, ts, "1", "/v1/directions.enterResult", f.resultBody(m), v0, "")
	if entered.status != http.StatusOK {
		t.Fatalf("enterResult: %d %.200s", entered.status, entered.body)
	}
	v1 := entered.version
	flip := f.body(`"matchId":"` + string(m.ID) + `","winner":"` + string(m.B) + `"`)
	p := send(t, ts, "1", "/v1/directions.previewCorrection", flip, v1, "")
	if p.status != http.StatusOK || p.version != "" {
		t.Fatalf("previewCorrection: status %d, version %q, body %.200s", p.status, p.version, p.body)
	}
	if !strings.Contains(string(p.body), `"eventCount"`) {
		t.Errorf("previewCorrection answers no view: %.200s", p.body)
	}
	if got := f.versionOf(t, ts); got != v1 {
		t.Errorf("version after a preview %q; want %q unchanged", got, v1)
	}
	if r := send(t, ts, "1", "/v1/directions.previewCorrection", flip, v0, ""); r.status != http.StatusConflict {
		t.Errorf("preview on a stale version: %d; want 409", r.status)
	}
	body := f.body(`"matchId":"` + string(m.ID) + `"`)
	if r := send(t, ts, "1", "/v1/directions.withdrawResult", body, v0, ""); r.status != http.StatusConflict {
		t.Errorf("withdrawResult on a stale version: %d; want 409", r.status)
	}
	first := send(t, ts, "1", "/v1/directions.withdrawResult", body, v1, "w-1")
	again := send(t, ts, "1", "/v1/directions.withdrawResult", body, v1, "w-1")
	if first.status != http.StatusOK || first.version == v1 || !again.replayed || !bytes.Equal(first.body, again.body) {
		t.Fatalf("withdrawResult: %d (version %q), again replayed=%v; body %.200s", first.status, first.version, again.replayed, first.body)
	}
	if !slices.ContainsFunc(f.running(t), func(r *tournoi.Match) bool { return r.ID == m.ID }) {
		t.Errorf("%s is not running after the withdrawal", m.ID)
	}
	if r := send(t, ts, "1", "/v1/directions.withdrawResult", body, first.version, "w-2"); r.status != http.StatusUnprocessableEntity {
		t.Errorf("second withdrawal: %d; want 422, body %.200s", r.status, r.body)
	}
}

// TestDirectionGestures_NoServerPath: a gesture answers the Direction like a read does, without
// the server's output folder — the preview of a correction included.
func TestDirectionGestures_NoServerPath(t *testing.T) {
	ts, srv := gestureServer(t)
	f := seedDirection(t, srv.opts.Storage, "1", "Open de Lyon")
	if err := f.svc.SetDirectionOutputDir(f.ctx, f.tournamentID, "/srv/secret-dir"); err != nil {
		t.Fatal(err)
	}
	m := f.running(t)[0]
	flip := f.body(`"matchId":"` + string(m.ID) + `","winner":"` + string(m.B) + `"`)
	for _, c := range []struct{ path, body string }{
		{"/v1/directions.enterResult", f.resultBody(m)},
		{"/v1/directions.previewCorrection", flip},
		{"/v1/directions.correctResult", flip},
		{"/v1/directions.withdrawResult", f.body(`"matchId":"` + string(m.ID) + `"`)},
		{"/v1/directions.addNote", f.body(`"text":"pause"`)},
	} {
		r := send(t, ts, "1", c.path, c.body, f.versionOf(t, ts), "")
		if r.status != http.StatusOK {
			t.Fatalf("%s: status %d, body %.200s", c.path, r.status, r.body)
		}
		if strings.Contains(string(r.body), "/srv/secret") {
			t.Errorf("%s shows a server path: %.300s", c.path, r.body)
		}
	}
}
