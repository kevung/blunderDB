package database

import "context"

// migrate_2_64_0_to_2_65_0 adds the orientation of the software a position was
// pasted from (position_source_view). The table itself is created by
// EnsureSchema from the one schema, after the chain, like every table added
// since 2.31.0; nothing to rewrite here. A 2.50+ reader ignores the table, so
// the reader floor stays.
func (d *Database) migrate_2_64_0_to_2_65_0(context.Context) error { return nil }
