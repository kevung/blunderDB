-- blunderdb:no-transaction
-- Forward migration: an away-score filter, alone or beside a match filter, reads
-- indexes alone instead of the heap (no schema change a reader sees,
-- DatabaseVersion untouched).
--
-- idx_position_score_1, _2. A rare away score (16 away: one position in two
-- hundred) fills no page of the id walk, and the window is then read by the
-- filter's indexes and sorted (sqlshared.sortedIDOrder). idx_position_score_cube
-- leads with match_length, so a score alone read every row of it and fetched
-- each from the heap: tens of thousands of pages, a second cold. Led by the
-- score, with the id beside it, the read is an index-only range.
--
-- idx_position_score_walk. A match filter turned into a list of position ids
-- (matchRest) checks the score of each listed id; those ids lie together, in
-- the order of the import, so the (tenant_id, id) key reads them on few pages,
-- scores included, without the heap.
--
-- idx_move_plays_game is idx_move_plays with game_id. A match filter walked in
-- id order (matchWalk) asks of each position whether one of its moves belongs
-- to the games kept: the index answers it alone.
--
-- Back: DROP INDEX idx_position_score_1, idx_position_score_2,
--   idx_position_score_walk, idx_move_plays_game, then
--   CREATE INDEX idx_move_plays ON move (position_id) INCLUDE (tenant_id, player, checker_move, cube_action);
--
-- Built CONCURRENTLY, outside any transaction (migrateForward): reads and
-- writes go on during the build, which takes about a minute per ten million
-- positions.

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_position_score_1 ON position (tenant_id, score_1, id);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_position_score_2 ON position (tenant_id, score_2, id);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_position_score_walk ON position (tenant_id, id) INCLUDE (score_1, score_2);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_move_plays_game ON move (position_id) INCLUDE (tenant_id, player, checker_move, cube_action, game_id);
DROP INDEX CONCURRENTLY IF EXISTS idx_move_plays;
