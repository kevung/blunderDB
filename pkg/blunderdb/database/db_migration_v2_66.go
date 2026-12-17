package database

import "context"

// migrate_2_65_0_to_2_66_0 adds the verified bit of the Moves of a transcribed
// Match (move_verification, ADR-0126 rule 5). The table itself is created by
// EnsureSchema from the one schema, after the chain; nothing to rewrite here:
// a Move without a row is unknown, which every Move of an existing library is.
// A 2.50+ reader ignores the table — a Match it rewrites loses its bits, by
// cascade, and reads as unknown — so the reader floor stays.
func (d *Database) migrate_2_65_0_to_2_66_0(context.Context) error { return nil }
