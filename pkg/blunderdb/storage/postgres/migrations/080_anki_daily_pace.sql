-- Forward migration: new cards per day and per-deck overrides of the library
-- defaults (ADR-0123). SQLite gains the same columns in its 2.62.0 → 2.63.0
-- migration (db_migration_v2_63.go).
--
-- new_per_day is nullable: NULL is "no cap", 0 "no new card". own_settings
-- names, comma-separated, the settings a deck overrides; the others follow
-- the library defaults (library_settings rows "anki.*"). An existing deck
-- keeps its behaviour: a value that differs from the built-in default becomes
-- an override, and a session limit, absent from the defaults, is one when set.
--
-- That backfill reads what the deck already held: it dates nothing, so the
-- journal trigger is held off for its statement and no change_log entry
-- carries the instant of the migration. Row-Level Security, once applied, is
-- FORCEd on anki_deck: the migrating connection carries no tenant and would
-- see no row, so FORCE is lifted for the statement and put back. ALTER TABLE
-- locks the deck table: lock_timeout makes a busy one fail the migration,
-- retried at the next start, rather than queue writers behind it. Idempotent.

SET LOCAL lock_timeout = '15s';

ALTER TABLE anki_deck ADD COLUMN IF NOT EXISTS new_per_day INTEGER;
ALTER TABLE anki_deck ADD COLUMN IF NOT EXISTS day_start_hour INTEGER NOT NULL DEFAULT 4;
ALTER TABLE anki_deck ADD COLUMN IF NOT EXISTS own_settings TEXT NOT NULL DEFAULT '';

CREATE TEMP TABLE anki_pace_forced (name TEXT) ON COMMIT DROP;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_class WHERE oid = to_regclass('anki_deck') AND relforcerowsecurity) THEN
        ALTER TABLE anki_deck NO FORCE ROW LEVEL SECURITY;
        INSERT INTO anki_pace_forced VALUES ('anki_deck');
    END IF;
    IF EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = to_regclass('anki_deck') AND tgname = 'change_log_anki_deck_update') THEN
        ALTER TABLE anki_deck DISABLE TRIGGER change_log_anki_deck_update;
    END IF;
END $$;

UPDATE anki_deck SET own_settings =
    CASE WHEN session_limit IS NOT NULL THEN 'sessionLimit,' ELSE '' END ||
    CASE WHEN request_retention IS NOT NULL AND request_retention <> 0.9 THEN 'requestRetention,' ELSE '' END ||
    CASE WHEN maximum_interval IS NOT NULL AND maximum_interval <> 365 THEN 'maximumInterval,' ELSE '' END ||
    CASE WHEN enable_fuzz = FALSE THEN 'enableFuzz,' ELSE '' END
WHERE own_settings = '';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = to_regclass('anki_deck') AND tgname = 'change_log_anki_deck_update') THEN
        ALTER TABLE anki_deck ENABLE TRIGGER change_log_anki_deck_update;
    END IF;
    IF EXISTS (SELECT 1 FROM anki_pace_forced) THEN
        ALTER TABLE anki_deck FORCE ROW LEVEL SECURITY;
    END IF;
END $$;
