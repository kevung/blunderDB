// Package server implements the `blunderdb serve` HTTP + JSON daemon. It
// exposes the engine over RPC-style routes (POST /v1/<family>.<method>) backed
// by a storage.Storage value.
//
// Security: this daemon performs NO authentication. It trusts the
// X-Tenant-ID header injected by an upstream reverse-proxy and MUST NOT be
// exposed directly to the public internet. See ADR-0005.
package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/direction/service"

	"golang.org/x/net/netutil"

	"github.com/kevung/blunderdb/internal/server/handlers"
	"github.com/kevung/blunderdb/internal/server/middleware"
	"github.com/kevung/blunderdb/internal/server/webui"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/duel"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/events"
	"github.com/kevung/blunderdb/pkg/blunderdb/events/pgnotify"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

// Server is the HTTP daemon. Construct it with New and run it with Run.
type Server struct {
	opts   Options
	health *handlers.Health
	http   *http.Server
	// opsHTTP is the second listener the /ops/ family gets when OpsAddr is
	// set; nil otherwise, and then /ops/ lives on http like any other route.
	opsHTTP    *http.Server
	knownPaths map[string]bool
	// uploadPaths is the exact set of routes limitBody exempts from
	// MaxBodyBytes — the multipart import uploads, which cap themselves at
	// ImportMaxBodyBytes (see uploadRoutes in handlers_imports.go).
	uploadPaths map[string]bool
	// allowedMethod maps every registered pattern to the one HTTP method it
	// accepts, so a request to a known path with the wrong method gets the
	// API's own JSON error envelope (405 + Allow) instead of net/http's
	// automatic text/plain response — see methodNotAllowed.
	allowedMethod map[string]string

	imports *importRegistry
	// maps is the roll and score maps' cache, keyed by tenant:
	// gammonnet.Maps(), the one the desktop app and the CLI use, unless a
	// test gives the server its own.
	maps *gammonnet.MapCache
	// captureSlots admits two capture readings at a time: at
	// capture.MaxPixels each holds about 290 MB, so the readings never take
	// more than ~600 MB; a third request waits for a slot or gives up.
	captureSlots chan struct{}
	// batches holds the batch imports (imports.batch) by id, readable after
	// they end for a while.
	batches *batchRegistry
	// transcriptSvc holds the transcription sessions (handlers_transcriptions.go).
	transcriptsOnce sync.Once
	transcriptSvc   *transcription.Service
	// duelOnce makes the Duel service (handlers_duels.go), which holds the open Duel of each tenant.
	duelOnce sync.Once
	duelSvc  *duel.Service
	// gammonnetJobs tracks in-flight gammonNet catch-up sweeps, kept separate
	// from imports so cancelling one can never be confused with the other —
	// reuses importRegistry's scope-keyed cancel bookkeeping under its own
	// instance rather than a new type for the same three methods.
	gammonnetJobs *importRegistry
	// refused is what the sweeps were declined, by tenant.
	refused analyst.RefusalMemo
	sweeps  sweepBoard
	rl      *middleware.RateLimiter // nil when rate limiting is disabled
	// spool bounds the total bytes concurrently in-flight imports may hold
	// spooled to $TMPDIR — see handleImport and Options.MaxSpoolBytes.
	spool *spoolQuota
	// quota holds each tenant's use against opts.Quotas.
	quota *quotaLedger
	// analysis is the engine worker set every tenant's work queues on.
	analysis *analysisPool
	// idempotency backs withIdempotency: at most one cached response per
	// (tenant, route, Idempotency-Key) triple, for the handful of routes with
	// no natural dedup key — see idempotency.go.
	idempotency *idempotencyStore
	// direction is what the Direction service keeps between requests — the clock forecasts —
	// shared by every tenant's calls; nothing in it is persisted (service.Memory).
	direction *service.Memory
	// events fans the committed gestures out to the /v1/events subscribers (events.go);
	// eventsEpoch prefixes the ids it streams, so ids from two runs never compare.
	events      *events.Bus
	eventsEpoch string
	// publisher is what the emitters are handed: events itself, or the LISTEN/NOTIFY transport
	// that feeds it when other instances share the PostgreSQL database (Options.EventsDSN).
	publisher events.Publisher
	notify    *pgnotify.Transport
}

// New builds a Server from opts. It returns an error if no Storage is set.
func New(opts Options) (*Server, error) {
	if opts.Storage == nil {
		return nil, errors.New("server: Options.Storage is required")
	}
	opts.applyDefaults()

	s := &Server{
		opts: opts,
		maps: gammonnet.Maps(),
		health: &handlers.Health{
			Storage:         opts.Storage,
			Metrics:         opts.Metrics,
			ExpectedVersion: domain.DatabaseVersion,
		},
		imports:       newImportRegistry(),
		captureSlots:  make(chan struct{}, 2),
		batches:       newBatchRegistry(),
		gammonnetJobs: newImportRegistry(),
		quota:         newQuotaLedger(opts.Quotas, opts.now),
		analysis:      newAnalysisPool(cmp.Or(opts.AnalysisWorkers, runtime.NumCPU()), opts.AnalysisWeights),
		spool:         newSpoolQuota(opts.MaxSpoolBytes),
		idempotency:   newIdempotencyStore(opts.now),
		direction:     &service.Memory{},
		events:        events.NewBus(opts.eventsMaxPerTenant),
		eventsEpoch:   newEventsEpoch(),
	}
	if s.eventsEnabled() {
		s.publisher = s.events
		if opts.EventsDSN != "" {
			ctx, cancel := context.WithTimeout(context.Background(), eventsListenTimeout)
			t, err := pgnotify.Start(ctx, opts.EventsDSN, s.events,
				pgnotify.Options{Logger: opts.Logger, SendOnly: opts.EventsSendOnly})
			cancel()
			switch {
			case err == nil:
				s.notify, s.publisher = t, t
			case opts.EventsSendOnly:
				// A process that only announces serves its request all the same.
				opts.Logger.Warn("events: the other instances will not hear this process's gestures", "err", err)
			default:
				return nil, fmt.Errorf("server: events across instances: %w", err)
			}
		}
		s.direction.SetPublisher(s.publisher)
	}
	if opts.RateLimitRPS > 0 {
		s.rl = middleware.NewRateLimiter(opts.RateLimitRPS, opts.RateLimitBurst, opts.now)
	}

	mux := http.NewServeMux()
	s.knownPaths = make(map[string]bool)
	s.uploadPaths = uploadPaths()
	s.allowedMethod = make(map[string]string)
	heavy := newHeavyGate(opts.HeavySlots)
	for _, rt := range s.routes() {
		h := rt.handler
		if heavy != nil && heavyRoute(rt.pattern) {
			var ready <-chan struct{}
			if strings.HasPrefix(rt.pattern, "/v1/stats.") {
				ready = opts.StatsReady
			}
			h = heavy.wrap(h, ready)
		}
		mux.HandleFunc(rt.method+" "+rt.pattern, h)
		s.knownPaths[rt.pattern] = true
		s.allowedMethod[rt.pattern] = rt.method
	}
	// Catch-all: any unmatched path returns the JSON error envelope.
	mux.HandleFunc("/", s.notFound)

	s.http = &http.Server{
		Addr:              opts.Addr,
		Handler:           s.chain(s.withDeadlines(s.methodNotAllowed(mux))),
		ReadHeaderTimeout: opts.ReadHeaderTimeout,
		// Read/WriteTimeout stay unset — see Options.IdleTimeout's doc
		// comment for why; withDeadlines is the per-request replacement.
		IdleTimeout: opts.IdleTimeout,
	}

	// The ops listener, when asked for. It runs the same middleware chain as
	// the main one — a purge still needs its tenant scope, its rate limit and
	// its request id — over a mux that serves nothing but /ops/.
	if opts.OpsAddr != "" {
		opsMux := http.NewServeMux()
		for _, rt := range s.opsRoutes() {
			opsMux.HandleFunc(rt.method+" "+rt.pattern, rt.handler)
			s.knownPaths[rt.pattern] = true
			s.allowedMethod[rt.pattern] = rt.method
		}
		opsMux.HandleFunc("/", s.notFound)
		s.opsHTTP = &http.Server{
			Addr:              opts.OpsAddr,
			Handler:           s.chain(s.withDeadlines(s.methodNotAllowed(opsMux))),
			ReadHeaderTimeout: opts.ReadHeaderTimeout,
			IdleTimeout:       opts.IdleTimeout,
		}
	}
	return s, nil
}

// withDeadlines sets a per-request read/write deadline via
// http.ResponseController before dispatching to next: RequestTimeout for an
// ordinary call, the far more generous StreamTimeout for a route
// streamingPaths names. Errors from SetReadDeadline/SetWriteDeadline are
// ignored — they fail only when the underlying connection genuinely cannot
// support a deadline (e.g. already hijacked), leaving nothing more useful to
// do than proceed without one. A route unboundedPaths names gets no deadline at all — and
// loses one a previous request on the same connection left — and bounds its writes itself.
func (s *Server) withDeadlines(next http.Handler) http.Handler {
	streaming := s.streamingPaths()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if unboundedPaths[r.URL.Path] {
			rc := http.NewResponseController(w)
			_ = rc.SetReadDeadline(time.Time{})
			_ = rc.SetWriteDeadline(time.Time{})
			next.ServeHTTP(w, r)
			return
		}
		timeout := s.opts.RequestTimeout
		if streaming[r.URL.Path] {
			timeout = s.opts.StreamTimeout
		}
		if timeout > 0 {
			deadline := time.Now().Add(timeout)
			rc := http.NewResponseController(w)
			_ = rc.SetReadDeadline(deadline)
			_ = rc.SetWriteDeadline(deadline)
		}
		next.ServeHTTP(w, r)
	})
}

// chain wraps the mux with the middleware stack. Order (outermost first):
// requestID → recover → metrics → logging → cors → tenant → mux. requestID
// is outermost so every log line below it — including a panic's, and a
// rejected request's — can carry the correlation id; recover is next so it
// catches panics from every remaining layer; tenant is innermost so
// r.Pattern is set by the mux for the metrics/logging labels read after next
// returns.
func (s *Server) chain(mux http.Handler) http.Handler {
	h := mux
	// Rate limiting sits just inside Tenant so it can read the tenant from the
	// context; it is only mounted when enabled (zero overhead otherwise).
	if s.rl != nil {
		h = middleware.RateLimit(s.rl, func(w http.ResponseWriter, _ *http.Request) {
			s.opts.Metrics.IncRateLimitRejected()
			writeErrorCode(w, CodeRateLimited, "too many requests")
		})(h)
	}
	h = middleware.Tenant(s.publicPaths(), s.opts.SingleTenant, s.opts.TrustReadTenants, func(w http.ResponseWriter, _ *http.Request, msg string) {
		writeErrorCode(w, CodeInvalid, msg)
	})(h)
	if s.opts.EnableWebUI {
		h = staticBypass(mux, h)
	}
	// Compression sits outside the tenant gate and inside logging/metrics: it
	// must see the handler's Content-Type (hence inside the mux's own layers)
	// while the byte counts the log line reports stay the uncompressed ones.
	h = middleware.Compress(h)
	h = middleware.CORS(s.opts.CORSAllowOrigin)(h)
	h = middleware.Logging(s.opts.Logger, s.knownPaths, s.opts.now)(h)
	if s.opts.EnableMetrics {
		h = middleware.Metrics(s.opts.Metrics, s.knownPaths, unboundedPaths, s.opts.now)(h)
	}
	h = s.limitBody(h)
	h = middleware.Recover(s.opts.Logger, func(w http.ResponseWriter, _ *http.Request) {
		writeErrorCode(w, CodeInternal, "internal error")
	})(h)
	h = middleware.RequestID(h)
	return h
}

// publicPaths is the set of routes reachable without a tenant: the probes and
// /metrics. Derived rather than listed so a new probe is public the day it
// lands, and a new domain route can never be.
//
// /mcp is not public either: its tools read and write the tenant's data
// through /v1.
//
// /ops/ is NOT public, and the exclusion is explicit rather than "everything
// outside /v1": vacuum and purge live under /ops/ and are the two most
// dangerous calls in the daemon. A purge names the tenant it destroys in the
// header it is given; it needs that header more than any other route, not
// less. TestRoutesSmoke_TenantRequired covers both prefixes.
func (s *Server) publicPaths() map[string]bool {
	public := make(map[string]bool)
	for _, rt := range s.routes() {
		if strings.HasPrefix(rt.pattern, "/v1/") || strings.HasPrefix(rt.pattern, "/ops/") || rt.pattern == mcpPath {
			continue
		}
		public[rt.pattern] = true
	}
	return public
}

// limitBody caps request bodies to guard against OOM from a malicious client.
// The upload endpoints — exactly uploadPaths, not a "/v1/imports." prefix
// that would also cover imports.cancel — are exempt from the small default
// cap: they carry uploaded match files and apply their own (larger) limit
// while spooling. A declared Content-Length over the cap is refused 413
// before a byte of it is read; an undeclared one is cut off by MaxBytesReader
// and the handler's decoder reports it (writeDecodeError).
func (s *Server) limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && !s.uploadPaths[r.URL.Path] {
			limit := s.opts.MaxBodyBytes
			if small, ok := smallBodyPaths[r.URL.Path]; ok && small < limit {
				limit = small
			}
			if r.ContentLength > limit {
				writeBodyTooLarge(w, limit)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

// Handler exposes the fully-wired http.Handler for tests (httptest).
func (s *Server) Handler() http.Handler { return s.http.Handler }

// rateLimitSweepInterval and rateLimitMaxIdle govern eviction of idle per-tenant
// buckets so the map doesn't grow without bound.
const (
	rateLimitSweepInterval = 5 * time.Minute
	rateLimitMaxIdle       = 30 * time.Minute
)

// sweepRateLimiter periodically evicts idle tenant buckets and publishes the
// live bucket count to the metrics registry, until ctx is cancelled.
func (s *Server) sweepRateLimiter(ctx context.Context) {
	t := time.NewTicker(rateLimitSweepInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.opts.Metrics.SetRateLimitBuckets(s.rl.Sweep(rateLimitMaxIdle))
		}
	}
}

// poolStatsSweepInterval bounds how stale blunderdb_pg_pool_* can be.
const poolStatsSweepInterval = 15 * time.Second

// poolStatsProvider is implemented by postgres.Storage — duck-typed so this
// package need not import the postgres package just for this (it already
// does, in serve.go, but the interface keeps this specific dependency
// explicit and minimal). The SQLite backend does not implement it, so the
// sweep below is simply never started against it.
type poolStatsProvider interface {
	PoolStats() (acquired, idle, max int32, waitCount int64)
}

// sweepPoolStats periodically publishes the PostgreSQL connection pool's
// state to the metrics registry, until ctx is cancelled.
func (s *Server) sweepPoolStats(ctx context.Context, pool poolStatsProvider) {
	t := time.NewTicker(poolStatsSweepInterval)
	defer t.Stop()
	publish := func() {
		acquired, idle, max, waitCount := pool.PoolStats()
		s.opts.Metrics.SetPoolStats(acquired, idle, max, waitCount)
	}
	publish() // first data point without waiting a full interval
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			publish()
		}
	}
}

// businessMetricsSweepInterval bounds how stale the imports/gammonNet/spool
// gauges and blunderdb_database_size_bytes can be. Cheap enough (an
// in-memory map length, an atomic load, and one query against the
// already-open backend) to run this often even though database size does not
// actually change every 15 seconds in practice.
const businessMetricsSweepInterval = 15 * time.Second

// sizeProvider is implemented by a storage backend that can report its own
// on-disk (or server-side) footprint — sqlite.Storage stats its main file,
// postgres.Storage asks pg_database_size. Duck-typed like poolStatsProvider
// above: a backend that doesn't implement it simply never has
// blunderdb_database_size_bytes published.
type sizeProvider interface {
	DatabaseSizeBytes(ctx context.Context) (int64, error)
}

// sweepBusinessMetrics periodically publishes in-flight-work and
// database-size gauges to the metrics registry, until ctx is cancelled.
func (s *Server) sweepBusinessMetrics(ctx context.Context) {
	t := time.NewTicker(businessMetricsSweepInterval)
	defer t.Stop()
	publish := func() {
		s.opts.Metrics.SetImportsInFlight(s.imports.count())
		s.opts.Metrics.SetImportSpoolBytes(s.spool.usage())
		s.opts.Metrics.SetGammonNetSweepsInFlight(s.gammonnetJobs.count())
		if sp, ok := s.opts.Storage.(sizeProvider); ok {
			if n, err := sp.DatabaseSizeBytes(ctx); err == nil {
				s.opts.Metrics.SetDatabaseSizeBytes(n)
			}
		}
	}
	publish() // first data point without waiting a full interval
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			publish()
		}
	}
}

// Close ends the event streams and stops listening to the other instances. Run calls it on
// its way out; a Server served without Run (a test's httptest server) calls it itself.
// Idempotent.
func (s *Server) Close() {
	s.analysis.close()
	s.events.Close()
	if s.notify != nil {
		s.notify.Close()
	}
}

// Run starts the server and blocks until ctx is cancelled, then shuts down
// gracefully within ShutdownTimeout. It returns the listener/serve error, or
// nil on a clean shutdown.
func (s *Server) Run(ctx context.Context) error {
	defer s.Close()
	ln, err := net.Listen("tcp", s.opts.Addr)
	if err != nil {
		return fmt.Errorf("server: listen %s: %w", s.opts.Addr, err)
	}
	if s.opts.MaxConnections > 0 {
		// The (n+1)-th concurrent connection blocks in Accept until one of
		// the first n closes, instead of every connection a client opens
		// getting its own goroutine and file descriptor unconditionally.
		ln = netutil.LimitListener(ln, s.opts.MaxConnections)
	}

	if s.opsHTTP != nil {
		opsLn, err := net.Listen("tcp", s.opsHTTP.Addr)
		if err != nil {
			return fmt.Errorf("server: listen ops %s: %w", s.opsHTTP.Addr, err)
		}
		go func() {
			s.opts.Logger.Warn("ops endpoints listening on a separate address — never expose this one through the public proxy", "addr", opsLn.Addr().String())
			if err := s.opsHTTP.Serve(opsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
				s.opts.Logger.Error("ops server error", "err", err)
			}
		}()
		defer func() {
			shutCtx, cancel := context.WithTimeout(context.Background(), s.opts.ShutdownTimeout)
			defer cancel()
			_ = s.opsHTTP.Shutdown(shutCtx)
		}()
	}

	if s.rl != nil {
		go s.sweepRateLimiter(ctx)
	}
	if s.opts.EnableMetrics {
		if pool, ok := s.opts.Storage.(poolStatsProvider); ok {
			go s.sweepPoolStats(ctx, pool)
		}
		go s.sweepBusinessMetrics(ctx)
	}

	errCh := make(chan error, 1)
	go func() {
		s.opts.Logger.Info("serving", "addr", ln.Addr().String())
		errCh <- s.http.Serve(ln)
	}()

	select {
	case <-ctx.Done():
		s.opts.Logger.Info("shutting down")
		// Cancel every in-flight import/gammonNet job BEFORE Shutdown: each
		// one's handler is watching its own context and, once cancelled,
		// emits a trailing {"event":"cancelled"} and returns on its own — see
		// runGammonNetSweep and handleImport. Left to Shutdown alone, a
		// streaming handler is either waited on past ShutdownTimeout (an
		// import mid a 512 MiB upload) or has its connection cut the moment
		// the deadline passes, with no chance to tell the client why.
		s.imports.cancelAll()
		s.gammonnetJobs.cancelAll()
		// Shutdown waits for every handler to return, and an event stream returns only when
		// its subscription ends: closing the bus ends them all.
		s.events.Close()
		shutCtx, cancel := context.WithTimeout(context.Background(), s.opts.ShutdownTimeout)
		defer cancel()
		if err := s.http.Shutdown(shutCtx); err != nil {
			return fmt.Errorf("server: shutdown: %w", err)
		}
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("server: serve: %w", err)
	}
}

// staticBypass serves the web page's files before the tenant gate. They hold no data, and a
// browser reaching the daemon without a proxy must still load the page, which then says why its
// data calls are refused; gating them would leave a blank page with no message. Only reads under
// the page's prefix skip the gate: every /v1 call keeps it.
func staticBypass(static, gated http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, webui.Prefix) {
			static.ServeHTTP(w, r)
			return
		}
		gated.ServeHTTP(w, r)
	})
}
