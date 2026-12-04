package database

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// migrate_2_61_0_to_2_62_0 puts the blunder count's triggers on match: the
// caches the count's epoch dates (the categories' rows and library reference)
// read the tournament, players, date and length of a match, which a write to
// match alone can change. No reader floor: an older binary finds triggers it
// does not know, so its cache refuses to answer and it recounts, and its own
// writes to match still fire them.
func (d *Database) migrate_2_61_0_to_2_62_0(ctx context.Context) error {
	return sqlite.EnsureBlunderCountTriggers(ctx, d.db)
}
