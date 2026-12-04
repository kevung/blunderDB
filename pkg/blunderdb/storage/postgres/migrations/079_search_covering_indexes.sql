-- Forward migration: two searches read an index alone instead of the heap
-- (no schema change a reader sees, DatabaseVersion untouched).
--
-- idx_move_plays. A move-error search re-scores in Go every position played several ways,
-- reading its player-1 plays (loadPlayer1MovesWhere). Those positions are
-- the most common ones — an opening met thousands of times — and their move
-- rows lie scattered over the heap: through idx_move_position the read of a
-- few hundred of them fetched tens of thousands of heap pages, seconds on a
-- library of fifteen million positions. Covering the columns that read
-- needs, the index answers it alone (index-only scan, tenant included for
-- row-level security). It leads with position_id, as idx_move_position did,
-- and replaces it for every other read by position.
--
-- idx_position_structure_walk is idx_position_structure with pip_diff. A
-- structure search walks the masks in id order on the index; a pip difference
-- beside it was read from the heap, row by row, or by its own index and every
-- row of the band fetched (sqlshared.pipDiffColumn).
--
-- Back: DROP INDEX idx_move_plays, idx_position_structure_walk, then
--   CREATE INDEX idx_move_position ON move (position_id);
--   CREATE INDEX idx_position_structure ON position (tenant_id, id)
--     INCLUDE (occupancy_1, point_mask_1, occupancy_2, point_mask_2, pip_1, pip_2);
--
-- CREATE INDEX holds a SHARE lock on move and position (reads pass, writes wait) until
-- this file's transaction ends. lock_timeout makes a busy table fail the
-- migration, retried at the next start. Idempotent.

SET LOCAL lock_timeout = '15s';

CREATE INDEX IF NOT EXISTS idx_move_plays ON move (position_id) INCLUDE (tenant_id, player, checker_move, cube_action);
DROP INDEX IF EXISTS idx_move_position;

CREATE INDEX IF NOT EXISTS idx_position_structure_walk ON position (tenant_id, id) INCLUDE (occupancy_1, point_mask_1, occupancy_2, point_mask_2, pip_1, pip_2, pip_diff);
DROP INDEX IF EXISTS idx_position_structure;
