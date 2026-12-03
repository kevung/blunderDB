package sqlite

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// ReclassifyStaleGameTypes relabels the file's plans of play when they were
// written by other rules than this binary's (sqlshared.ReclassifyStaleGameTypes).
// A file this process may not write is left as it is (ADR-0007).
func (s *Storage) ReclassifyStaleGameTypes(ctx context.Context, progress func(done, total int)) (int, error) {
	if shared(s.binder).RefusesWrites(ctx) {
		return 0, nil
	}
	return sqlshared.ReclassifyStaleGameTypes(ctx, s.shared(), progress)
}

// GameTypesStale reports whether the stored plans of play need relabelling.
func (s *Storage) GameTypesStale(ctx context.Context) (bool, error) {
	if shared(s.binder).RefusesWrites(ctx) {
		return false, nil
	}
	return sqlshared.GameTypesStale(ctx, s.shared())
}

// CountPositions is the total a relabelling pass reports against.
func (s *Storage) CountPositions(ctx context.Context) (int, error) {
	return sqlshared.CountPositions(ctx, s.shared())
}

// ReclassifyGameTypeLot relabels one lot (sqlshared.ReclassifyGameTypeLot).
func (s *Storage) ReclassifyGameTypeLot(ctx context.Context, after int64) (int64, int, error) {
	return sqlshared.ReclassifyGameTypeLot(ctx, s.shared(), after)
}

// FinishGameTypeRules closes a lot-by-lot pass (sqlshared.FinishGameTypeRules).
func (s *Storage) FinishGameTypeRules(ctx context.Context, changed bool) error {
	return sqlshared.FinishGameTypeRules(ctx, s.shared(), changed)
}
