package postgres

import (
	"context"
	"fmt"
	"log/slog"
)

// deferredIndex is an index the open service builds, not Migrate: CREATE
// INDEX CONCURRENTLY lets reads and writes pass but takes minutes on a large
// base, longer than a host waits for the service to answer. Every query is
// right without it, only slower.
type deferredIndex struct {
	name, table string
	create      string
	// replaces is the index this one supersedes, dropped once it is valid.
	replaces string
}

var deferredIndexes = []deferredIndex{
	// A move-pattern search reads the tenant's best moves from it alone, LIKE
	// not being leakproof under RLS (077).
	{name: "idx_analysis_best_move", table: "analysis",
		create: `CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_analysis_best_move ON analysis (tenant_id, best_move) INCLUDE (position_id)`},
	// A rare away score sorted by id: an index-only range, where
	// idx_position_score_cube, led by match_length, read all its rows and the heap.
	{name: "idx_position_score_1", table: "position",
		create: `CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_position_score_1 ON position (tenant_id, score_1, id)`},
	{name: "idx_position_score_2", table: "position",
		create: `CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_position_score_2 ON position (tenant_id, score_2, id)`},
	// A match filter turned into a list of ids (matchRest) checks their scores
	// here: the ids of one import lie on few pages.
	{name: "idx_position_score_walk", table: "position",
		create: `CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_position_score_walk ON position (tenant_id, id) INCLUDE (score_1, score_2)`},
	// A match walk (matchWalk) asks each position's games of the index alone.
	{name: "idx_move_plays_game", table: "move", replaces: "idx_move_plays",
		create: `CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_move_plays_game ON move (position_id) INCLUDE (tenant_id, player, checker_move, cube_action, game_id)`},
}

// deferredIndexLockKey keeps two processes from building at once: the second
// would see the first's build as an invalid index and drop it. Its value
// predates the list, so a binary that built only the best move index still
// excludes this one.
const deferredIndexLockKey int64 = 0x5f62657374696478 // "_bestidx"

func (s *Storage) buildDeferredIndexes(ctx context.Context) error {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("postgres: acquire the deferred index connection: %w", err)
	}
	defer conn.Release()
	var held bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, deferredIndexLockKey).Scan(&held); err != nil {
		return fmt.Errorf("postgres: acquire the deferred index lock: %w", err)
	}
	if !held {
		slog.Info("deferred indexes: another process builds them")
		return nil
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, deferredIndexLockKey)
	}()
	for _, ix := range deferredIndexes {
		valid, err := ensureConcurrentIndex(ctx, conn, ix)
		if err != nil {
			return err
		}
		if valid && ix.replaces != "" {
			if _, err := conn.Exec(ctx, "DROP INDEX CONCURRENTLY IF EXISTS "+ix.replaces); err != nil {
				return fmt.Errorf("postgres: drop %s, replaced by %s: %w", ix.replaces, ix.name, err)
			}
		}
	}
	return nil
}

// ensureConcurrentIndex builds ix and reports whether it is valid. An
// interrupted build leaves an invalid index that IF NOT EXISTS would keep: it
// is dropped and built again. A role that does not own the table cannot build
// it and leaves it to the owner's start.
func ensureConcurrentIndex(ctx context.Context, db execer, ix deferredIndex) (bool, error) {
	var owner bool
	var valid *bool
	if err := db.QueryRow(ctx,
		`SELECT pg_has_role(c.relowner, 'USAGE'),
		        (SELECT i.indisvalid FROM pg_index i WHERE i.indexrelid = to_regclass($1))
		   FROM pg_class c WHERE c.oid = to_regclass($2)`, ix.name, ix.table).Scan(&owner, &valid); err != nil {
		return false, fmt.Errorf("postgres: probe %s: %w", ix.name, err)
	}
	if !owner {
		slog.Warn("deferred index: this role does not own the table; the index waits for the owner's start", "index", ix.name, "table", ix.table)
		return false, nil
	}
	if valid != nil && *valid {
		return true, nil
	}
	if valid != nil {
		if _, err := db.Exec(ctx, "DROP INDEX CONCURRENTLY IF EXISTS "+ix.name); err != nil {
			return false, fmt.Errorf("postgres: drop invalid %s: %w", ix.name, err)
		}
	}
	if _, err := db.Exec(ctx, ix.create); err != nil {
		return false, fmt.Errorf("postgres: build %s: %w", ix.name, err)
	}
	return true, nil
}
