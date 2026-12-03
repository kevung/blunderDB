package server

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kevung/blunderdb/internal/server/metrics"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/bearoffgen"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
	"github.com/kevung/blunderdb/pkg/blunderdb/issuance"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/postgres"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// Rate limiting defaults (BLUNDERDB_RATE_LIMIT_RPS / -BURST override them):
// generous enough to never bother a real client, but present from the first
// run rather than opt-in — see ADR-0005 and the amendment's threat model:
// a bare compose file that forgets to set these no longer ships with no
// throttling at all.
const (
	defaultRateLimitRPS   = 50
	defaultRateLimitBurst = 100
)

const serveUsage = `blunderdb serve — run the engine as an HTTP + JSON daemon.

SECURITY: this daemon performs NO authentication. It trusts the X-Tenant-ID
request header and MUST run behind a reverse-proxy that handles authentication.
Do NOT expose it directly to the public internet.

X-Tenant-ID is the tenant's positive decimal integer (1, 2, 42, …); the proxy
maps the authenticated account to that integer. A name ("alice") is refused
with 400 invalid — it is never mapped to a tenant by the daemon.

Usage:
  blunderdb serve [flags]

Flags:
`

// serveConfig holds the parsed `serve` flags before any storage is opened.
// Split out of RunServe so parsing — the leading-"serve" tolerance, the
// NArg rejection, the BLUNDERDB_* fallbacks — is unit-testable without
// starting a real daemon.
type serveConfig struct {
	quotas          TenantQuotas
	analysisWorkers int
	heavySlots      int
	analysisWeights map[string]int
	backend         string
	dsn             string
	dbPath          string
	addr            string
	opsAddr         string
	logLevel        string
	enableMetrics   bool
	enableWebUI     bool
	enableDir       bool
	mcpWrite        bool
	transcription   bool
	duel            bool
	transcriptTTL   time.Duration
	corsOrigin      string
	rateLimitRPS    float64
	rateLimitBurst  int
	enableRLS       bool
	readTenants     bool
	tsPath          string
	identityDir     string
	identityName    string
	importDir       string
	maxSpool        int64
	pprofAddr       string
}

// parseServeArgs parses the `serve` subcommand's flags.
//
// A leading "serve" token is tolerated and stripped: the container image's
// ENTRYPOINT is the bare binary, so `docker run image serve --addr :9090`
// hands us exactly that token as args[0]. Anything else positional is an
// error — flag.FlagSet stops parsing at the first non-flag argument, so a
// mistyped or misplaced flag after one would otherwise be silently ignored
// rather than rejected.
// quotaPositionsHelp says what refuseImport checks, and no more: the count is
// read when an import starts, and the unit writes are not bounded.
const quotaPositionsHelp = "per-tenant bound on stored positions, checked when an import starts: refused (413) once the tenant stores this many; an import already running is not cut short, and positions.save and other unit writes are not bounded (0 = unlimited)"

func parseServeArgs(args []string) (*serveConfig, error) {
	if len(args) > 0 && args[0] == "serve" {
		args = args[1:]
	}

	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, serveUsage)
		fs.PrintDefaults()
	}

	var (
		backend       = fs.String("backend", envOr("BLUNDERDB_BACKEND", "sqlite"), "storage backend: sqlite|postgres")
		dsn           = fs.String("dsn", os.Getenv("BLUNDERDB_DSN"), "backend connection string (sqlite path or postgres DSN)")
		dbPath        = fs.String("db", "", "sqlite database file (shorthand for --backend sqlite --dsn <path>)")
		addr          = fs.String("addr", envOr("BLUNDERDB_ADDR", ":8080"), "listen address host:port")
		logLevel      = fs.String("log-level", envOr("BLUNDERDB_LOG_LEVEL", "info"), "log level: debug|info|warn|error")
		enableMetrics = fs.Bool("metrics", envBoolOr("BLUNDERDB_METRICS", true), "expose /metrics (Prometheus)")
		enableWebUI   = fs.Bool("web", envBoolOr("BLUNDERDB_WEB", false), "serve the read-mostly web page under /app/ (off by default: this daemon authenticates nobody — see ADR-0005)")
		mcpWrite      = fs.Bool("mcp-write", envBoolOr("BLUNDERDB_MCP_WRITE", false), "offer the write tools of /mcp — save a position, comment it, fill a collection (off by default, for the reason --direction is)")
		enableDir     = fs.Bool("direction", envBoolOr("BLUNDERDB_DIRECTION", false), "serve the gestures of a tournament Direction and of a Rencontre — results, pairings, rooms (off by default: this daemon authenticates nobody, so put a proxy that does in front — see ADR-0005, ADR-0057)")
		transcribe    = fs.Bool("transcription", envBoolOr("BLUNDERDB_TRANSCRIPTION", false), "serve the transcription gestures (off by default: this daemon authenticates nobody — see ADR-0005, ADR-0057)")
		enableDuel    = fs.Bool("duel", envBoolOr("BLUNDERDB_DUEL", false), "serve the gestures of a Duel — create, play, double, take, pass, resign, stop (off by default: this daemon authenticates nobody, and whoever reaches it plays for either side — see ADR-0005, ADR-0072)")
		transcriptTTL = fs.Duration("transcription-ttl", defaultTranscriptionTTL, "close a transcription session idle for longer (its undo stack goes, nothing typed does)")
		corsOrigin    = fs.String("cors-allow-origin", envOr("BLUNDERDB_CORS_ALLOW_ORIGIN", ""), "enable CORS for this origin, a comma-separated list of origins, or \"*\" (off by default)")
		rateLimitRPS  = fs.Float64("rate-limit-rps", envFloatOr("BLUNDERDB_RATE_LIMIT_RPS", defaultRateLimitRPS),
			fmt.Sprintf("per-tenant sustained requests/second (0 = disabled; default %d, generous headroom for real traffic)", defaultRateLimitRPS))
		rateLimitBurst = fs.Int("rate-limit-burst", envIntOr("BLUNDERDB_RATE_LIMIT_BURST", defaultRateLimitBurst),
			fmt.Sprintf("per-tenant token-bucket burst (default %d)", defaultRateLimitBurst))
		quotaPositions  = fs.Int64("quota-positions", int64(envIntOr("BLUNDERDB_QUOTA_POSITIONS", 0)), quotaPositionsHelp)
		quotaBytes      = fs.Int64("quota-bytes", int64(envIntOr("BLUNDERDB_QUOTA_BYTES", 0)), "per-tenant bound on disk space held (tables and indexes, shared out by row count on PostgreSQL), checked when an import starts like --quota-positions: refused (413) past it (0 = unlimited)")
		quotaAnalysis   = fs.Int64("quota-analysis-seconds", int64(envIntOr("BLUNDERDB_QUOTA_ANALYSIS_SECONDS", 0)), "per-tenant engine CPU seconds per UTC day (each unit's wall time plus the idle workers its search spread over), over sweeps, comparisons, cube matrices, evaluations and rollouts (0 = unlimited)")
		heavySlots      = fs.Int("heavy-slots", envIntOr("BLUNDERDB_HEAVY_SLOTS", 0), "library-wide reads (stats.*, search.count/find/ids/query/indexOf, matches.list) run at once; the others wait their turn, then get 503 (0 = one per two cores, at least two, on SQLite and unbounded on PostgreSQL; -1 = unbounded)")
		analysisWorkers = fs.Int("analysis-workers", envIntOr("BLUNDERDB_ANALYSIS_WORKERS", 0), "engine workers every tenant's sweeps and evaluations share, taking the tenants in turn; a search spreads over the idle ones (0 = one per core)")
		analysisWeights = fs.String("analysis-weights", os.Getenv("BLUNDERDB_ANALYSIS_WEIGHTS"), "tenant=weight,… : positions a tenant is served per turn of the shared engine workers (unlisted = 1)")
		quotaImports    = fs.Int("quota-imports", envIntOr("BLUNDERDB_QUOTA_IMPORTS", 0), "per-tenant imports running at once (0 = unlimited)")
		enableRLS       = fs.Bool("rls", envOr("BLUNDERDB_RLS", "") == "true", "PostgreSQL Row-Level Security: install tenant policies and set app.tenant_id per connection (opt-in defence-in-depth; off by default)")
		readTenants     = fs.Bool("read-tenants", envBoolOr("BLUNDERDB_READ_TENANTS", false), "honour X-Read-Tenants on the across.* reads (ADR-0063); off by default, and off REFUSES the header (400). Enable only once the proxy strips any client-supplied value and sets it itself: this daemon authenticates nobody (ADR-0005)")
		tsPath          = fs.String("bearoff-ts", os.Getenv("BLUNDERDB_TS_PATH"), "optional two-sided bearoff database (.bd) widening the TS-06-06 it computes on this machine; the daemon never downloads one")
		identityDir     = fs.String("identity-dir", os.Getenv("BLUNDERDB_IDENTITY_DIR"), "directory holding this daemon's watermark signing identity (created on first use); a watermarked export is refused when unset")
		identityName    = fs.String("identity-name", os.Getenv("BLUNDERDB_IDENTITY_NAME"), "name this daemon's identity signs with, shown to whoever opens a watermarked export and on every comment it signs — one name for every tenant (empty keeps the stored one; \""+defaultIdentityName+"\" on first use)")
		importDir       = fs.String("import-dir", os.Getenv("BLUNDERDB_IMPORT_DIR"), "directory on this host from which imports.batch may read match files by path (off by default: without it a batch comes only as an uploaded archive); a path outside it is refused")
		maxSpool        = fs.Int64("max-spool-bytes", int64(envIntOr("BLUNDERDB_MAX_SPOOL_BYTES", 0)), "disk space the imports in flight may hold at once, across every tenant: an upload holds up to twice its size, a batch what its archive unpacks to (0 = 4 × the largest upload)")
		opsAddr         = fs.String("ops-addr", envOr("BLUNDERDB_OPS_ADDR", ""), "optional listener for the /ops/ family (maintenance.vacuum, tenant.purge) on a SEPARATE address, e.g. \"127.0.0.1:8081\"; empty (the default) serves /ops/ on --addr, where the reverse proxy in front is expected to refuse the prefix (#233)")
		pprofAddr       = fs.String("pprof-addr", envOr("BLUNDERDB_PPROF_ADDR", ""), "optional net/http/pprof listener on a SEPARATE address, e.g. \"127.0.0.1:6060\" (debug only; never expose this on the same address as --addr or to the public internet); empty (the default) exposes no pprof endpoint at all (#238)")
	)
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if fs.NArg() > 0 {
		return nil, fmt.Errorf("serve: unexpected argument(s) %v — flags are spelled --name value; check for a typo or a stray positional argument", fs.Args())
	}

	if *quotaPositions < 0 || *quotaBytes < 0 || *quotaAnalysis < 0 || *quotaImports < 0 {
		return nil, fmt.Errorf("serve: a quota is a bound, 0 or more (0 = unlimited)")
	}
	if *maxSpool < 0 {
		return nil, fmt.Errorf("serve: --max-spool-bytes is 0 (the default) or more")
	}
	if *heavySlots < -1 {
		return nil, fmt.Errorf("serve: --heavy-slots is -1 (unbounded), 0 (by backend) or more")
	}
	if *analysisWorkers < 0 {
		return nil, fmt.Errorf("serve: --analysis-workers is 0 (one per core) or more")
	}
	weights, err := parseAnalysisWeights(*analysisWeights)
	if err != nil {
		return nil, err
	}
	cfg := &serveConfig{
		analysisWorkers: *analysisWorkers,
		heavySlots:      *heavySlots,
		analysisWeights: weights,
		quotas:          TenantQuotas{MaxPositions: *quotaPositions, MaxStoredBytes: *quotaBytes, AnalysisSecondsPerDay: *quotaAnalysis, MaxConcurrentImports: *quotaImports},
		backend:         *backend,
		dsn:             *dsn,
		dbPath:          *dbPath,
		addr:            *addr,
		opsAddr:         *opsAddr,
		logLevel:        *logLevel,
		enableMetrics:   *enableMetrics,
		enableWebUI:     *enableWebUI,
		enableDir:       *enableDir,
		mcpWrite:        *mcpWrite,
		transcription:   *transcribe,
		duel:            *enableDuel,
		transcriptTTL:   *transcriptTTL,
		corsOrigin:      *corsOrigin,
		rateLimitRPS:    *rateLimitRPS,
		rateLimitBurst:  *rateLimitBurst,
		enableRLS:       *enableRLS,
		readTenants:     *readTenants,
		tsPath:          *tsPath,
		identityDir:     *identityDir,
		identityName:    *identityName,
		importDir:       *importDir,
		maxSpool:        *maxSpool,
		pprofAddr:       *pprofAddr,
	}
	if cfg.dbPath != "" {
		cfg.backend = "sqlite"
		cfg.dsn = cfg.dbPath
	}
	return cfg, nil
}

// RunServe parses the `serve` subcommand flags, opens the storage backend, and
// runs the server until SIGINT/SIGTERM. args are the arguments after "serve".
func RunServe(args []string) error {
	cfg, err := parseServeArgs(args)
	if err != nil {
		return err
	}

	if cfg.tsPath != "" {
		race.SetExternalPath(cfg.tsPath)
	}
	// The bearoff tables are generated, not embedded (ADR-0027). The daemon
	// makes whatever it lacks before serving: about six seconds, once, on the
	// first start with an empty data directory — as opposed to answering
	// "unavailable" to every EPC request for the life of the process.
	bearoffgen.EnsureDefaultsOnce(race.DataDir(), engine.LoadOneSided)

	logger := newLogger(cfg.logLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := OpenStorage(ctx, cfg.backend, cfg.dsn, cfg.enableRLS)
	if err != nil {
		return err
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("serve: migrate: %w", err)
	}

	// Install RLS policies after the schema is in place (opt-in). The pool was
	// already configured to set app.tenant_id per connection by openStorage.
	if cfg.enableRLS {
		applier, ok := st.(interface {
			ApplyRLS(context.Context) error
		})
		if !ok {
			return fmt.Errorf("serve: --rls is only supported by the postgres backend")
		}
		if err := applier.ApplyRLS(ctx); err != nil {
			return fmt.Errorf("serve: apply RLS: %w", err)
		}
		logger.Info("Row-Level Security enabled (per-tenant policies installed)")
	}

	// Closed once the start fill ends: a statistics read waits for it before
	// it takes a library-wide slot (heavyGate), which it would hold idle.
	statsReady := make(chan struct{})
	if sqliteBackend(cfg.backend) {
		go func() {
			defer close(statsReady)
			fillMatchStats(ctx, st, logger)
		}()
	} else {
		close(statsReady)
	}

	var identity *issuance.Identity
	if cfg.identityDir != "" {
		identity, err = loadServeIdentity(cfg.identityDir, cfg.identityName)
		if err != nil {
			return fmt.Errorf("serve: identity: %w", err)
		}
	}

	srv, err := New(Options{
		Addr:    cfg.addr,
		OpsAddr: cfg.opsAddr,
		// SQLite has no tenant column: serving several tenants from it would
		// hand them all the same rows.
		SingleTenant:     sqliteBackend(cfg.backend),
		TrustReadTenants: cfg.readTenants,
		Storage:          st,
		Logger:           logger,
		Metrics:          metrics.New(),
		EnableMetrics:    cfg.enableMetrics,
		EnableWebUI:      cfg.enableWebUI,
		EnableDirection:  cfg.enableDir,
		MCPWrite:         cfg.mcpWrite,
		Transcription:    cfg.transcription,
		Duel:             cfg.duel,
		TranscriptionTTL: cfg.transcriptTTL,
		EventsDSN:        EventsDSNFor(cfg.backend, cfg.dsn),
		CORSAllowOrigin:  cfg.corsOrigin,
		RateLimitRPS:     cfg.rateLimitRPS,
		RateLimitBurst:   cfg.rateLimitBurst,
		Quotas:           cfg.quotas,
		AnalysisWorkers:  cfg.analysisWorkers,
		AnalysisWeights:  cfg.analysisWeights,
		Identity:         identity,
		ImportDir:        cfg.importDir,
		MaxSpoolBytes:    cfg.maxSpool,
		HeavySlots:       heavySlotsFor(cfg.backend, cfg.heavySlots),
		StatsReady:       statsReady,
	})
	if err != nil {
		return err
	}

	StartDeferredBackfills(ctx, st, logger)

	if cfg.pprofAddr != "" {
		stopPprof := startPprofServer(ctx, logger, cfg.pprofAddr)
		defer stopPprof()
	}

	logger.Warn("authentication is delegated to the reverse-proxy; do not expose this daemon to the public internet")
	if cfg.enableWebUI {
		logger.Warn("--web: the page is served under /app/ and reads through /v1 with the tenant the proxy sets; without a proxy the page loads but its data calls are refused (add ?tenant=1 for a local trial)")
	}
	if cfg.enableDir {
		logger.Warn("--direction: the gestures of a Direction are served — anyone the proxy lets through can enter results; restrict /v1/directions.* and /v1/rencontres.* at the proxy")
	}
	if cfg.duel {
		logger.Warn("--duel: the gestures of a Duel are served — anyone the proxy lets through can play for either side; restrict /v1/duels.* at the proxy")
	}
	if cfg.mcpWrite {
		logger.Warn("--mcp-write: the write tools of /mcp are served — anyone the proxy lets through can add positions, comments and collections")
	}
	return srv.Run(ctx)
}

// startPprofServer starts net/http/pprof on its own listener, entirely
// separate from the domain server's Addr — never register these handlers on
// the same mux as /v1/*, since they let a caller pull heap dumps and CPU
// profiles with no tenant scoping at all. It returns a function that
// shuts the pprof listener down; RunServe also stops it once ctx is
// cancelled, so a caller that forgets to invoke the returned func still sees
// it go away with the rest of the daemon.
func startPprofServer(ctx context.Context, logger *slog.Logger, addr string) (stop func()) {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: defaultReadHeaderTimeout,
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		logger.Warn("pprof listening — debug only, do not expose this address to the public internet", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("pprof server error", "err", err)
		}
	}()
	// The detached context below is on purpose: this goroutine runs precisely
	// because ctx is already done, and Shutdown given a cancelled context
	// returns at once without draining anything.
	go func() { //nolint:gosec // G118: the request-scoped context is the one that just fired; shutting down needs a live deadline of its own
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), defaultShutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			shutCtx, cancel := context.WithTimeout(context.Background(), defaultShutdownTimeout)
			defer cancel()
			_ = srv.Shutdown(shutCtx)
			<-done
		})
	}
}

// EventsDSNFor is dsn when backend names PostgreSQL, "" otherwise: several daemons may share a
// PostgreSQL database and must tell one another of their gestures.
func EventsDSNFor(backend, dsn string) string {
	switch strings.ToLower(backend) {
	case "postgres", "postgresql", "pg":
		return dsn
	}
	return ""
}

// fillMatchStats fills the served file's missing match_stats rows from the
// start, as the desktop does at open: otherwise the first statistics readers
// pay the whole fill, minutes on a large library, and every reader arriving
// meanwhile waits for it. Readers arriving during this fill wait for it too
// (one fill per scope at a time) and then read the table. A PostgreSQL daemon
// serves tenants it does not list at start; each tenant's first reader fills
// its own scope.
func fillMatchStats(ctx context.Context, st storage.Storage, logger *slog.Logger) {
	start := time.Now()
	// Plans of play labelled by older rules are relabelled first: the
	// relabelling drops the match statistics this fill then computes.
	if r, ok := st.(interface {
		ReclassifyStaleGameTypes(context.Context, func(done, total int)) (int, error)
	}); ok {
		if n, err := r.ReclassifyStaleGameTypes(ctx, nil); err != nil && ctx.Err() == nil {
			logger.Warn("plans of play relabelling failed; blunderdb repair relabels them", "err", err)
		} else if n > 0 {
			logger.Info("plans of play relabelled with the current rules", "positions", n)
		}
	}
	n, err := st.Stats().FillMatchStats(ctx, "", nil)
	switch {
	case err != nil && ctx.Err() == nil:
		logger.Warn("match statistics fill failed; readers fill what they read", "err", err)
	case n > 0:
		logger.Info("match statistics filled", "matches", n, "elapsed", time.Since(start).Round(time.Millisecond))
	}
}

// sqliteBackend reports whether --backend names SQLite, as OpenStorage reads it.
func sqliteBackend(backend string) bool {
	b := strings.ToLower(backend)
	return b == "sqlite" || b == ""
}

// heavySlotsFor resolves --heavy-slots. By default only SQLite is bounded:
// its pool (daemonSQLiteConns) is what the library-wide reads exhaust, while
// a PostgreSQL pool is sized by its own settings and shared by every tenant.
func heavySlotsFor(backend string, flag int) int {
	switch {
	case flag > 0:
		return flag
	case flag < 0 || !sqliteBackend(backend):
		return 0
	}
	return max(2, runtime.GOMAXPROCS(0)/2)
}

// daemonSQLiteConns sizes the daemon's SQLite pool: one connection per CPU,
// at least the desktop's ten. Under WAL every connection reads in parallel,
// and the daemon's readers are many clients rather than one window.
func daemonSQLiteConns() int { return max(10, runtime.GOMAXPROCS(0)) }

// OpenStorage opens the requested backend. enableRLS turns on PostgreSQL
// Row-Level Security enforcement (per-connection app.tenant_id); ignored by SQLite.
func OpenStorage(ctx context.Context, backend, dsn string, enableRLS bool) (storage.Storage, error) {
	opts := &storage.Options{EnableRLS: enableRLS, MaxConns: daemonSQLiteConns()}
	switch strings.ToLower(backend) {
	case "sqlite", "":
		if dsn == "" {
			return nil, fmt.Errorf("serve: sqlite backend requires --db or --dsn (path to the .db file)")
		}
		return sqlite.Open(ctx, dsn, opts)
	case "postgres", "postgresql", "pg":
		if dsn == "" {
			return nil, fmt.Errorf("serve: postgres backend requires --dsn (or BLUNDERDB_DSN)")
		}
		return postgres.Open(ctx, dsn, opts)
	default:
		return nil, fmt.Errorf("serve: unknown backend %q (want sqlite|postgres)", backend)
	}
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl}))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// envBoolOr, envFloatOr and envIntOr give --metrics, --cors-allow-origin's
// numeric siblings (--rate-limit-rps/-burst) the same BLUNDERDB_* fallback
// every other serve flag already has; an unset or unparsable value keeps
// fallback rather than failing the whole command over one bad env var.
func envBoolOr(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envFloatOr(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

func envIntOr(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

// parseAnalysisWeights reads --analysis-weights: "club=3,alice=2".
func parseAnalysisWeights(spec string) (map[string]int, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, nil
	}
	out := map[string]int{}
	for _, part := range strings.Split(spec, ",") {
		tenant, w, ok := strings.Cut(strings.TrimSpace(part), "=")
		n, err := strconv.Atoi(strings.TrimSpace(w))
		if !ok || strings.TrimSpace(tenant) == "" || err != nil || n < 1 {
			return nil, fmt.Errorf("serve: --analysis-weights wants tenant=weight pairs, a weight of 1 or more: %q", part)
		}
		out[strings.TrimSpace(tenant)] = n
	}
	return out, nil
}

// defaultIdentityName names a daemon identity no --identity-name has named.
const defaultIdentityName = "blunderdb-serve"

// loadServeIdentity loads the daemon's signing identity from dir, creating it
// on first use. A non-empty name renames it: the key, and so the fingerprint a
// reader checks, stays the same, only the name future seals carry changes.
func loadServeIdentity(dir, name string) (*issuance.Identity, error) {
	name = strings.TrimSpace(name)
	initial := name
	if initial == "" {
		initial = defaultIdentityName
	}
	id, err := issuance.LoadOrCreateIdentity(dir, initial)
	if err != nil {
		return nil, err
	}
	if name != "" && id.Name != name {
		if err := id.Rename(dir, name); err != nil {
			return nil, err
		}
	}
	return id, nil
}

// StartDeferredBackfills runs, beside the service, the passes Migrate leaves
// to it (postgres: the best move of the stored analyses), until ctx is done;
// the channel closes when the pass returns. An interrupted pass resumes at
// the next start.
func StartDeferredBackfills(ctx context.Context, st storage.Storage, logger *slog.Logger) <-chan struct{} {
	done := make(chan struct{})
	d, ok := st.(interface{ BackfillDeferred(context.Context) error })
	if !ok {
		close(done)
		return done
	}
	go func() {
		defer close(done)
		if err := d.BackfillDeferred(ctx); err != nil && ctx.Err() == nil {
			logger.Error("deferred backfill stopped; the next start resumes it", "error", err)
		}
	}()
	return done
}
