package database

import (
	"context"
	"fmt"
)

// migrate_2_62_0_to_2_63_0 adds the daily pace of a deck and its overrides of
// the library defaults (ADR-0123): new_per_day (NULL = no cap),
// day_start_hour, and own_settings, the comma-separated names of the
// settings the deck keeps for itself. An existing deck keeps its behaviour: a
// value that differs from the built-in default becomes an override, and a
// session limit, unset in the defaults, is one when set. No reader floor: an
// older binary reads the columns it knows and schedules with them.
//
// A library older than the deck table gets it, columns included, from
// EnsureSchema after the chain: nothing to alter here.
func (d *Database) migrate_2_62_0_to_2_63_0(ctx context.Context) error {
	var tables int
	if err := d.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'anki_deck'`).Scan(&tables); err != nil {
		return fmt.Errorf("anki daily pace: %w", err)
	}
	if tables == 0 {
		return nil
	}
	for _, col := range []struct{ name, def string }{
		{"new_per_day", "INTEGER"},
		{"day_start_hour", "INTEGER NOT NULL DEFAULT 4"},
		{"own_settings", "TEXT NOT NULL DEFAULT ''"},
	} {
		exists, err := d.columnExists("anki_deck", col.name)
		if err != nil {
			return fmt.Errorf("anki daily pace: %w", err)
		}
		if !exists {
			if _, err := d.db.ExecContext(ctx, `ALTER TABLE anki_deck ADD COLUMN `+col.name+` `+col.def); err != nil {
				return fmt.Errorf("anki daily pace: %w", err)
			}
		}
	}
	// The backfill dates no deck: the journal trigger of a 2.62.0 library
	// compares the columns it was created with, own_settings is not among
	// them, and sqlite.EnsureChangeLog rewrites it after the chain.
	_, err := d.db.ExecContext(ctx, `UPDATE anki_deck SET own_settings =
		CASE WHEN session_limit IS NOT NULL THEN 'sessionLimit,' ELSE '' END ||
		CASE WHEN request_retention IS NOT NULL AND request_retention <> 0.9 THEN 'requestRetention,' ELSE '' END ||
		CASE WHEN maximum_interval IS NOT NULL AND maximum_interval <> 365 THEN 'maximumInterval,' ELSE '' END ||
		CASE WHEN enable_fuzz = 0 THEN 'enableFuzz,' ELSE '' END
		WHERE own_settings = ''`)
	if err != nil {
		return fmt.Errorf("anki own settings: %w", err)
	}
	return nil
}
