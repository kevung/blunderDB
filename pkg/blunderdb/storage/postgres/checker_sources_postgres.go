package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// checkerSourcesRescoreKey is the metadata row recording that
// rescoreCheckerSources has run to the end over every tenant. Its own key,
// not a new goBackfillsGeneration: that would run the full decision recount
// again, where only the positions with several sources changed rule.
const checkerSourcesRescoreKey = "checker_sources_rescored"

// runCheckerSourcesRescore runs rescoreCheckerSources once per library; the
// row is written only when the pass saw every tenant's rows, and a table busy
// past unforcedLockTimeout leaves it for the next Migrate.
func runCheckerSourcesRescore(ctx context.Context, conn migrationConn) error {
	var done string
	err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = $1`, checkerSourcesRescoreKey).Scan(&done)
	switch {
	case err == nil:
		return nil
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("postgres: read %s: %w", checkerSourcesRescoreKey, err)
	}
	complete, err := rescoreCheckerSources(ctx, conn)
	if errors.Is(err, errUnforcedLockTimeout) {
		slog.Warn("postgres: a table stayed locked; the checker sources rescore resumes at the next start", "lock_timeout", unforcedLockTimeout)
		return nil
	}
	if err != nil || !complete {
		return err
	}
	if _, err := conn.Exec(ctx, `INSERT INTO metadata (key, value) VALUES ($1, '1') ON CONFLICT (key) DO NOTHING`, checkerSourcesRescoreKey); err != nil {
		return fmt.Errorf("postgres: write %s: %w", checkerSourcesRescoreKey, err)
	}
	return nil
}

// rescoreCheckerSources is the 2.64.0 step on PostgreSQL: every tenant's
// checker positions that keep several sources are scored again within their
// reference source (sqlshared.RescoreCheckerSourcesPage, ADR-0124), the
// match_stats of the matches whose moves changed dropped with them. A batch
// written is a batch kept, and a resumed pass finds the rows it wrote up to
// date.
func rescoreCheckerSources(ctx context.Context, conn beginner) (bool, error) {
	var tenants []int64
	complete, err := inUnforcedTx(ctx, conn, []string{"analysis"}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT DISTINCT tenant_id FROM analysis ORDER BY tenant_id`)
		if err != nil {
			return err
		}
		tenants, err = pgx.CollectRows(rows, pgx.RowTo[int64])
		return err
	})
	if err != nil {
		return false, fmt.Errorf("postgres: checker sources rescore: list tenants: %w", err)
	}
	total := 0
	for _, tenant := range tenants {
		for after := int64(0); ; {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			last := after
			all, err := inUnforcedTx(ctx, conn, recountTables, func(tx pgx.Tx) error {
				for range recountPagesPerBatch {
					n, l, err := sqlshared.RescoreCheckerSourcesPage(ctx, binder{tx}.shared(), scopeOfTenant(tenant), last)
					if err != nil {
						return err
					}
					total += n
					if l == last {
						return nil
					}
					last = l
				}
				return nil
			})
			if err != nil {
				return false, fmt.Errorf("postgres: checker sources rescore: %w", err)
			}
			complete = complete && all
			if last == after {
				break
			}
			after = last
		}
	}
	if total > 0 {
		slog.Info("rescored the checker plays of positions with several sources", "rows", total)
	}
	return complete, nil
}
