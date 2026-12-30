//go:build postgres

package pgtest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	tcpg "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// One server per test binary: booting a container costs seconds, creating a
// database milliseconds. A test still sees what a fresh server would show it,
// apart from the cluster-wide roles, which NewDatabase puts back.
var server struct {
	once      sync.Once
	container *tcpg.PostgresContainer
	dsn       string
	err       error
}

var seq atomic.Int64

// made lists the databases each test made, for DropIdle.
var made struct {
	sync.Mutex
	by map[testing.TB][]string
}

var templates sync.Map // name → *template

type template struct {
	once sync.Once
	err  error
}

// Main runs the tests, then stops the shared server. A package whose tests
// call NewDatabase calls it from its TestMain.
func Main(m *testing.M) {
	code := m.Run()
	if server.container != nil {
		_ = testcontainers.TerminateContainer(server.container)
	}
	os.Exit(code)
}

func boot() {
	ctx := context.Background()
	c, err := tcpg.Run(ctx, "postgres:16-alpine",
		tcpg.WithDatabase("blunderdb"),
		tcpg.WithUsername("test"),
		tcpg.WithPassword("test"),
		tcpg.BasicWaitStrategies(),
		// One server serves every test of the binary: bounded, it cannot
		// starve a machine that runs other suites beside it.
		testcontainers.WithHostConfigModifier(func(hc *container.HostConfig) {
			hc.Memory = 1 << 30
		}),
	)
	if err != nil {
		server.err = err
		return
	}
	server.container = c
	server.dsn, server.err = c.ConnectionString(ctx, "sslmode=disable")
}

// NewDatabase returns the DSN of an empty database, dropped at the end of the
// test with the roles the test created. It skips when Docker is missing,
// unless BLUNDERDB_REQUIRE_PG=1, which makes that a failure so a runner
// without Docker cannot skip the PostgreSQL suite silently.
func NewDatabase(t testing.TB) string {
	t.Helper()
	return newDatabase(t, "")
}

// NewDatabaseFrom returns the DSN of a database of its own copied from the
// template called name, which build fills once per test binary from the DSN
// of an empty database. A copy is a file copy; rebuilding the same schema in
// every test is not.
func NewDatabaseFrom(t testing.TB, name string, build func(dsn string) error) string {
	t.Helper()
	admin := adminDSN(t)
	v, _ := templates.LoadOrStore(name, &template{})
	tpl := v.(*template)
	tpl.once.Do(func() {
		ctx := context.Background()
		conn, err := pgx.Connect(ctx, admin)
		if err != nil {
			tpl.err = err
			return
		}
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
			tpl.err = err
			return
		}
		// Stays set if build stops the test: the next test must not copy
		// a template left half built.
		tpl.err = fmt.Errorf("the build of %s did not finish", name)
		// build must close every session it opens: a template takes no copy
		// while one is connected.
		tpl.err = build(withDatabase(t, admin, name))
	})
	if tpl.err != nil {
		t.Fatalf("build template %s: %v", name, tpl.err)
	}
	return newDatabase(t, name)
}

func adminDSN(t testing.TB) string {
	t.Helper()
	server.once.Do(boot)
	if server.err != nil {
		if os.Getenv("BLUNDERDB_REQUIRE_PG") == "1" {
			t.Fatalf("postgres container unavailable (BLUNDERDB_REQUIRE_PG=1 requires Docker): %v", server.err)
		}
		t.Skipf("postgres container unavailable (Docker required): %v", server.err)
	}
	return server.dsn
}

func newDatabase(t testing.TB, from string) string {
	t.Helper()
	admin := adminDSN(t)
	ctx := context.Background()
	name := fmt.Sprintf("blunderdb_t%d", seq.Add(1))
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer conn.Close(ctx)
	before := roles(t, conn)
	stmt := "CREATE DATABASE " + name
	if from != "" {
		stmt += " TEMPLATE " + from
	}
	if _, err := conn.Exec(ctx, stmt); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}
	t.Cleanup(func() { drop(t, admin, name, before) })
	made.Lock()
	if made.by == nil {
		made.by = map[testing.TB][]string{}
	}
	made.by[t] = append(made.by[t], name)
	made.Unlock()
	return withDatabase(t, admin, name)
}

func withDatabase(t testing.TB, dsn, name string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

func roles(t testing.TB, conn *pgx.Conn) map[string]bool {
	t.Helper()
	rows, err := conn.Query(context.Background(), `SELECT rolname FROM pg_roles`)
	if err != nil {
		t.Fatalf("list roles: %v", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("list roles: %v", err)
	}
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	return set
}

// drop drops the database, then the roles created since it was made: a role
// outlives a database, and a later test creating it without IF NOT EXISTS
// would fail on the leftover.
func drop(t testing.TB, admin, name string, before map[string]bool) {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Errorf("admin connect for cleanup: %v", err)
		return
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
		t.Errorf("drop database %s: %v", name, err)
		return
	}
	for role := range roles(t, conn) {
		if before[role] {
			continue
		}
		if _, err := conn.Exec(ctx, "DROP ROLE "+pgx.Identifier{role}.Sanitize()); err != nil {
			// Still granted in an enclosing test's database: that one drops it.
			t.Logf("drop role %s: %v", role, err)
		}
	}
}

// DropIdle drops the databases t made that no session holds any more. A suite
// opening a database per case calls it before each one: its cases close their
// store, and hundreds of databases kept to the end of the test fill a disk.
// One still held, or held a moment longer by a closing session, is kept for
// the next call or the end of the test.
func DropIdle(t testing.TB) {
	t.Helper()
	made.Lock()
	names := made.by[t]
	made.Unlock()
	if len(names) == 0 {
		return
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, adminDSN(t))
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer conn.Close(ctx)
	var kept []string
	for _, name := range names {
		var held int
		if err := conn.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = $1`, name).Scan(&held); err != nil {
			t.Fatalf("sessions of %s: %v", name, err)
		}
		if held > 0 {
			kept = append(kept, name)
			continue
		}
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name); err != nil {
			kept = append(kept, name)
		}
	}
	made.Lock()
	made.by[t] = append(kept, made.by[t][len(names):]...)
	made.Unlock()
}
