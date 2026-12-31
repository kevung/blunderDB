//go:build postgres

package postgres

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/internal/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

// NewTestDatabase returns the DSN of an empty database of its own, for a test
// about how a database is bootstrapped or migrated.
func NewTestDatabase(t testing.TB) string {
	t.Helper()
	return pgtest.NewDatabase(t)
}

// NewMigratedTestDatabase returns the DSN of a database of its own, already
// opened once by Open, for a test about what a store does: bootstrapping runs
// the whole DDL and its backfills, a copy of the result is a file copy.
func NewMigratedTestDatabase(t testing.TB) string {
	t.Helper()
	return pgtest.NewDatabaseFrom(t, "blunderdb_migrated", func(dsn string) error {
		s, err := Open(context.Background(), dsn, nil)
		if err != nil {
			return err
		}
		return s.Close()
	})
}

// NewCaseTestDatabase is NewMigratedTestDatabase for the factory of a suite
// that opens a database per case: it first drops the earlier cases' databases
// no store holds any more.
func NewCaseTestDatabase(t testing.TB) string {
	t.Helper()
	pgtest.DropIdle(t)
	return NewMigratedTestDatabase(t)
}
