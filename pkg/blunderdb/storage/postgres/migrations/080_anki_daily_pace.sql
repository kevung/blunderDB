-- Forward migration: new cards per day and per-deck overrides of the library
-- defaults (ADR-0123). SQLite gains the same columns in its 2.62.0 → 2.63.0
-- migration (db_migration_v2_63.go).
--
-- new_per_day is nullable: NULL is "no cap", 0 "no new card". own_settings
-- names, comma-separated, the settings a deck overrides; the others follow
-- the library defaults (library_settings rows "anki.*"). An existing deck
-- keeps its behaviour: a value that differs from the built-in default becomes
-- an override, and a session limit, absent from the defaults, is one when set.

ALTER TABLE anki_deck ADD COLUMN IF NOT EXISTS new_per_day INTEGER;
ALTER TABLE anki_deck ADD COLUMN IF NOT EXISTS day_start_hour INTEGER NOT NULL DEFAULT 4;
ALTER TABLE anki_deck ADD COLUMN IF NOT EXISTS own_settings TEXT NOT NULL DEFAULT '';

UPDATE anki_deck SET own_settings =
    CASE WHEN session_limit IS NOT NULL THEN 'sessionLimit,' ELSE '' END ||
    CASE WHEN request_retention IS NOT NULL AND request_retention <> 0.9 THEN 'requestRetention,' ELSE '' END ||
    CASE WHEN maximum_interval IS NOT NULL AND maximum_interval <> 365 THEN 'maximumInterval,' ELSE '' END ||
    CASE WHEN enable_fuzz = FALSE THEN 'enableFuzz,' ELSE '' END
WHERE own_settings = '';
