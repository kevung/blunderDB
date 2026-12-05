//go:build postgres

package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	pg "github.com/kevung/blunderdb/pkg/blunderdb/storage/postgres"
)

// openMatchStore boots a throwaway PostgreSQL, returns a freshly bootstrapped
// Storage and the DSN (for raw inspection).
func openMatchStore(t *testing.T) (*pg.Storage, string) {
	t.Helper()
	dsn := startPostgres(t)
	s, err := pg.Open(context.Background(), dsn, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s, dsn
}

// savePos stores a fresh position with the given decision type and returns
// its id.
func savePos(t *testing.T, s *pg.Storage, decision int) int64 {
	t.Helper()
	p := domain.InitializePosition()
	p.DecisionType = decision
	id, err := s.Positions().Save(context.Background(), "", &p)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	return id
}

// --- helpers --------------------------------------------------------------

func collect[T any](t *testing.T, seq func(func(*T, error) bool)) []T {
	t.Helper()
	var out []T
	for v, err := range seq {
		if err != nil {
			t.Fatalf("iterate: %v", err)
		}
		out = append(out, *v)
	}
	return out
}

func rawConn(t *testing.T, dsn string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatalf("raw connect: %v", err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}

func count(t *testing.T, conn *pgx.Conn, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count query: %v", err)
	}
	return n
}
