package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// deferredRescore is a pass over the stored analyses that derives again what
// a former rule got wrong, tenant by tenant, once the service is open.
type deferredRescore struct {
	name string // in the logs and the errors
	// pendingKey is the cursor the pass's migration writes, in
	// bestMoveCursor's form: the analysis id reached in the first tenant
	// listed, then the tenants left. doneKey is written in the transaction
	// that empties it, so it says the pass reached every tenant's last
	// analysis.
	pendingKey, doneKey string
	page                func(ctx context.Context, db sqlshared.Execer, scope string, after int64) (changed int, last int64, err error)
}

// checkerSourcesRescore scores again, within their reference source, the
// plays of the positions that keep several sources (ADR-0124); 081 lists the
// tenants.
var checkerSourcesRescore = deferredRescore{
	name:       "checker sources rescore",
	pendingKey: "checker_sources_rescore_pending",
	doneKey:    "checker_sources_rescored",
	page:       sqlshared.RescoreCheckerSourcesPage,
}

// unscoredPlaysRescore looks again for the plays left without an error, once
// "2/0" and "8/off(2)" are read; 084 lists the tenants.
var unscoredPlaysRescore = deferredRescore{
	name:       "unscored plays rescore",
	pendingKey: "unscored_plays_rescore_pending",
	doneKey:    "unscored_plays_rescored",
	page:       sqlshared.RescoreUnscoredPlaysPage,
}

// xgLevelsSinceKey dates the 085 migration: an analysis written since was
// read by an importer that names XG's levels right.
const xgLevelsSinceKey = "xg_levels_repair_since"

// xgLevelsRepair names again the XG levels importers misnamed; 085 lists the
// tenants.
var xgLevelsRepair = deferredRescore{
	name:       "XG levels repair",
	pendingKey: "xg_levels_repair_pending",
	doneKey:    "xg_levels_repaired",
	page:       since(xgLevelsSinceKey, sqlshared.RepairXGLevelsPage),
}

// cubelessSinceKey dates the 086 migration.
const cubelessSinceKey = "cubeless_repair_since"

// cubelessRepair writes again the cubeless equities stored wrong; 086 lists the
// tenants.
var cubelessRepair = deferredRescore{
	name:       "cubeless equities repair",
	pendingKey: "cubeless_repair_pending",
	doneKey:    "cubeless_repaired",
	page:       since(cubelessSinceKey, sqlshared.RepairCubelessPage),
}

// since is page told the date its migration wrote under key.
func since(key string, page func(ctx context.Context, db sqlshared.Execer, scope string, after int64, since time.Time) (int, int64, error)) func(context.Context, sqlshared.Execer, string, int64) (int, int64, error) {
	return func(ctx context.Context, db sqlshared.Execer, scope string, after int64) (int, int64, error) {
		var raw string
		if err := db.QueryRow(ctx, `SELECT value FROM metadata WHERE key = ?`, key).Scan(&raw); err != nil {
			return 0, after, fmt.Errorf("read %s: %w", key, err)
		}
		at, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return 0, after, fmt.Errorf("read %s: %w", key, err)
		}
		return page(ctx, db, scope, after, at)
	}
}

// run rescores at most maxBatches pages of every tenant's analyses (0: all),
// and reports whether the pass has ended. Each page is one
// transaction bound to its tenant, as the best move pass: FORCEd RLS shows
// the rows without being lifted, and no request waits on a lock it takes.
// The cursor moves in the page's transaction, so a page written is a page
// kept and an interrupted pass resumes past it.
func (p deferredRescore) run(ctx context.Context, conn beginner, maxBatches int) (bool, error) {
	written := 0
	defer func() {
		if written > 0 {
			slog.Info(p.name+": analyses and plays written", "rows", written)
		}
	}()
	for batches := 0; maxBatches == 0 || batches < maxBatches; batches++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n, left, err := retryTransient(ctx, p.name, func() (int, bool, error) { return p.batch(ctx, conn) })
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

func (p deferredRescore) batch(ctx context.Context, conn beginner) (int, bool, error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var raw string
	switch err := tx.QueryRow(ctx, `SELECT value FROM metadata WHERE key = $1 FOR UPDATE`, p.pendingKey).Scan(&raw); {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, false, nil
	case err != nil:
		return 0, false, fmt.Errorf("postgres: read %s: %w", p.pendingKey, err)
	}
	cur, err := parseBestMoveCursor(raw)
	if err != nil {
		// An empty cursor would record the pass done with nothing rescored,
		// and the tenant list cannot be read again without lifting FORCE:
		// the key stays, for an operator to see, and the pass stops.
		slog.Error(p.name+": unreadable cursor; the pass stops, the key is kept", "key", p.pendingKey, "value", raw, "error", err)
		return 0, false, nil
	}
	n := 0
	if len(cur.tenants) > 0 {
		tenant := cur.tenants[0]
		// best_move_equity_error is derived from the blob, which travels:
		// rewriting it is no change of the position, and the journal stays silent.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('blunderdb.applying_at', now()::text, true)`,
			strconv.FormatInt(tenant, 10)); err != nil {
			return 0, false, fmt.Errorf("postgres: bind the %s: %w", p.name, err)
		}
		var last int64
		n, last, err = p.page(ctx, binder{tx}.shared(), scopeOfTenant(tenant), cur.after)
		if err != nil {
			return 0, false, fmt.Errorf("postgres: %s: %w", p.name, err)
		}
		if last > cur.after {
			cur.after = last
		} else {
			cur = bestMoveCursor{tenants: cur.tenants[1:]}
		}
	}
	if len(cur.tenants) == 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM metadata WHERE key = $1`, p.pendingKey); err != nil {
			return 0, false, fmt.Errorf("postgres: close %s: %w", p.pendingKey, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO metadata (key, value) VALUES ($1, '1') ON CONFLICT (key) DO NOTHING`, p.doneKey); err != nil {
			return 0, false, fmt.Errorf("postgres: write %s: %w", p.doneKey, err)
		}
	} else if _, err := tx.Exec(ctx, `UPDATE metadata SET value = $2 WHERE key = $1`, p.pendingKey, cur.String()); err != nil {
		return 0, false, fmt.Errorf("postgres: move %s: %w", p.pendingKey, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, fmt.Errorf("postgres: commit the %s: %w", p.name, err)
	}
	return n, len(cur.tenants) > 0, nil
}
