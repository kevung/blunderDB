-- Forward migration: the 2.62.0 wave — the blunder count's triggers on match.
--
--   * The blunder count row also dates the caches derived from the analysed
--     rows (sqlshared.writeEpoch): the categories' rows and the library's
--     reference. Those read a match's tournament, players, date and length
--     (sqlshared.BlunderCountMatchColumns), which a write to match alone can
--     change: attaching a match to a tournament, renaming a player.
--   * Insert and delete are statement triggers, as on the other tables.
--     Update is a row trigger on those columns only, fired when one of them
--     changes, so that a visit recorded on the match (last_visited_position)
--     recounts nothing: a statement trigger cannot name columns and read
--     transition tables at once.
--   * TRUNCATE is refused, as on the other tables.
-- Schema-visible: bumps domain.DatabaseVersion to 2.62.0.

CREATE OR REPLACE FUNCTION blunder_count_forget_row() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
	PERFORM blunder_count_share_lock(NEW.tenant_id);
	DELETE FROM library_settings WHERE tenant_id = NEW.tenant_id AND key = 'blunder_count';
	RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS blunder_count_forget_match_insert ON match;
CREATE TRIGGER blunder_count_forget_match_insert AFTER INSERT ON match
	REFERENCING NEW TABLE AS blunder_count_new
	FOR EACH STATEMENT EXECUTE FUNCTION blunder_count_forget();

DROP TRIGGER IF EXISTS blunder_count_forget_match_update ON match;
CREATE TRIGGER blunder_count_forget_match_update
	AFTER UPDATE OF tournament_id, player1_name, player2_name, match_date, match_length ON match
	FOR EACH ROW
	WHEN (OLD.tournament_id IS DISTINCT FROM NEW.tournament_id
		OR OLD.player1_name IS DISTINCT FROM NEW.player1_name
		OR OLD.player2_name IS DISTINCT FROM NEW.player2_name
		OR OLD.match_date IS DISTINCT FROM NEW.match_date
		OR OLD.match_length IS DISTINCT FROM NEW.match_length)
	EXECUTE FUNCTION blunder_count_forget_row();

DROP TRIGGER IF EXISTS blunder_count_forget_match_delete ON match;
CREATE TRIGGER blunder_count_forget_match_delete AFTER DELETE ON match
	REFERENCING OLD TABLE AS blunder_count_old
	FOR EACH STATEMENT EXECUTE FUNCTION blunder_count_forget();

DROP TRIGGER IF EXISTS blunder_count_forget_match_truncate ON match;
CREATE TRIGGER blunder_count_forget_match_truncate BEFORE TRUNCATE ON match
	FOR EACH STATEMENT EXECUTE FUNCTION blunder_count_forget();
