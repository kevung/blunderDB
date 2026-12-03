package postgres

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// ReclassifyStaleGameTypes relabels every tenant's plans of play when they
// were written by other rules than this binary's
// (sqlshared.ReclassifyStaleGameTypes). The metadata row is shared by the
// tenants, so only a role that sees every tenant's rows runs it: another
// one's policy would hide rows and still mark them current.
func (s *Storage) ReclassifyStaleGameTypes(ctx context.Context, progress func(done, total int)) (int, error) {
	var sees bool
	if err := s.pool.QueryRow(ctx,
		`SELECT pg_has_role(c.relowner, 'USAGE') OR r.rolsuper OR r.rolbypassrls
		   FROM pg_class c CROSS JOIN pg_roles r
		  WHERE c.oid = to_regclass('position') AND r.rolname = current_user`).Scan(&sees); err != nil {
		return 0, fmt.Errorf("postgres: probe the plan-of-play relabelling role: %w", err)
	}
	if !sees {
		slog.Warn("plans of play: this role sees only some tenants' rows; the relabelling waits for the owner's start")
		return 0, nil
	}
	return sqlshared.ReclassifyStaleGameTypes(ctx, s.shared(), progress)
}
