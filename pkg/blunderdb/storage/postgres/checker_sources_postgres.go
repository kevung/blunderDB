package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// checkerSourcesPendingKey is the cursor 081 writes, in bestMoveCursor's
// form: the analysis id reached in the first tenant listed, then the tenants
// left. checkerSourcesDoneKey is written in the transaction that empties it,
// so it says the pass reached every tenant's last analysis.
const (
	checkerSourcesPendingKey = "checker_sources_rescore_pending"
	checkerSourcesDoneKey    = "checker_sources_rescored"
)

// backfillCheckerSources scores again, within their reference source, the
// checker plays of every tenant's positions that keep several sources
// (sqlshared.RescoreCheckerSourcesPage, ADR-0124), at most maxBatches pages
// (0: all), and reports whether the pass has ended. Each page is one
// transaction bound to its tenant, as the best move pass: FORCEd RLS shows
// the rows without being lifted, and no request waits on a lock it takes.
// The cursor moves in the page's transaction, so a page written is a page
// kept and an interrupted pass resumes past it.
func backfillCheckerSources(ctx context.Context, conn beginner, maxBatches int) (bool, error) {
	written := 0
	defer func() {
		if written > 0 {
			slog.Info("rescored the checker plays of positions with several sources", "rows", written)
		}
	}()
	for batches := 0; maxBatches == 0 || batches < maxBatches; batches++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n, left, err := retryTransient(ctx, "checker sources rescore", func() (int, bool, error) { return checkerSourcesBatch(ctx, conn) })
		if err != nil {
			return false, err
		}
		written += n
		if !left {
			return true, nil
		}
	}
	return false, nil
}

func checkerSourcesBatch(ctx context.Context, conn beginner) (int, bool, error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var raw string
	switch err := tx.QueryRow(ctx, `SELECT value FROM metadata WHERE key = $1 FOR UPDATE`, checkerSourcesPendingKey).Scan(&raw); {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, false, nil
	case err != nil:
		return 0, false, fmt.Errorf("postgres: read %s: %w", checkerSourcesPendingKey, err)
	}
	cur, err := parseBestMoveCursor(raw)
	if err != nil {
		// An empty cursor would record the pass done with nothing rescored,
		// and the tenant list cannot be read again without lifting FORCE:
		// the key stays, for an operator to see, and the pass stops.
		slog.Error("checker sources rescore: unreadable cursor; the pass stops, the key is kept", "key", checkerSourcesPendingKey, "value", raw, "error", err)
		return 0, false, nil
	}
	n := 0
	if len(cur.tenants) > 0 {
		tenant := cur.tenants[0]
		// best_move_equity_error is derived from the blob, which travels:
		// rewriting it is no change of the position, and the journal stays silent.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('blunderdb.applying_at', now()::text, true)`,
			strconv.FormatInt(tenant, 10)); err != nil {
			return 0, false, fmt.Errorf("postgres: bind the checker sources rescore: %w", err)
		}
		var last int64
		n, last, err = sqlshared.RescoreCheckerSourcesPage(ctx, binder{tx}.shared(), scopeOfTenant(tenant), cur.after)
		if err != nil {
			return 0, false, fmt.Errorf("postgres: checker sources rescore: %w", err)
		}
		if last > cur.after {
			cur.after = last
		} else {
			cur = bestMoveCursor{tenants: cur.tenants[1:]}
		}
	}
	if len(cur.tenants) == 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM metadata WHERE key = $1`, checkerSourcesPendingKey); err != nil {
			return 0, false, fmt.Errorf("postgres: close %s: %w", checkerSourcesPendingKey, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO metadata (key, value) VALUES ($1, '1') ON CONFLICT (key) DO NOTHING`, checkerSourcesDoneKey); err != nil {
			return 0, false, fmt.Errorf("postgres: write %s: %w", checkerSourcesDoneKey, err)
		}
	} else if _, err := tx.Exec(ctx, `UPDATE metadata SET value = $2 WHERE key = $1`, checkerSourcesPendingKey, cur.String()); err != nil {
		return 0, false, fmt.Errorf("postgres: move %s: %w", checkerSourcesPendingKey, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, fmt.Errorf("postgres: commit the checker sources rescore: %w", err)
	}
	return n, len(cur.tenants) > 0, nil
}
