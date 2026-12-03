package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// gameTypeLotTables and gameTypeFinishTables are the tables the plan-of-play relabelling reads or
// writes: the positions, then the match statistics it invalidates.
var (
	gameTypeLotTables    = []string{"position"}
	gameTypeFinishTables = []string{"match_stats", "match_stats_cell"}
)

// errGameTypesHidden reports that the relabelling role cannot see every
// tenant's rows: the metadata row is shared by the tenants, so recording the
// current rules after a partial pass would leave the hidden rows stale for
// good.
var errGameTypesHidden = errors.New("postgres: plans of play: this role does not see every tenant's rows; the rules stay unrecorded")

// ReclassifyStaleGameTypes relabels every tenant's plans of play when they
// were written by other rules than this binary's (the PostgreSQL form of
// sqlshared.ReclassifyStaleGameTypes). Each lot runs with FORCE ROW LEVEL
// SECURITY lifted (inUnforcedTx), since the pass carries no tenant; a role
// that cannot see every row fails the pass and never records the rules.
func (s *Storage) ReclassifyStaleGameTypes(ctx context.Context, progress func(done, total int)) (int, error) {
	stale, err := sqlshared.GameTypesStale(ctx, s.shared())
	if err != nil || !stale {
		return 0, err
	}
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("postgres: acquire the plan-of-play connection: %w", err)
	}
	defer conn.Release()

	total := 0
	all, err := inUnforcedTx(ctx, conn, gameTypeLotTables, func(tx pgx.Tx) error {
		var err error
		total, err = sqlshared.CountPositions(ctx, shared{tx})
		return err
	})
	if err != nil {
		return 0, err
	}
	if !all {
		return 0, errGameTypesHidden
	}
	var after int64
	done, changed := 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return changed, err
		}
		var last int64
		var n int
		all, err := inUnforcedTx(ctx, conn, gameTypeLotTables, func(tx pgx.Tx) error {
			var err error
			last, n, err = sqlshared.ReclassifyGameTypeLot(ctx, shared{tx}, after)
			return err
		})
		if err != nil {
			return changed, err
		}
		if !all {
			return changed, errGameTypesHidden
		}
		if last == 0 {
			break
		}
		changed += n
		done = min(done+sqlshared.GameTypeLot, total)
		if progress != nil {
			progress(done, total)
		}
		after = last
	}
	// The rules are recorded only inside a transaction that sees every row:
	// checked after the commit, a blind role would already have written them.
	_, err = inUnforcedTxSeeing(ctx, conn, gameTypeFinishTables, func(tx pgx.Tx, complete bool) error {
		if !complete {
			return errGameTypesHidden
		}
		return sqlshared.FinishGameTypeRules(ctx, shared{tx}, changed > 0)
	})
	return changed, err
}
