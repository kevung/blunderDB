package database

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// migrate_2_69_0_to_2_70_0 gives a Match's video its pieces (match_videos,
// ADR-0082 rule 4): each its local file, its internet link and the Match's
// interval in it. The source a Match already has becomes its first piece,
// with no link and no bound — the whole media. match.video_source stays, a
// copy of that piece's source for a binary older than 2.70.0. A library still
// lacking the match table gets the table from EnsureSchema afterwards.
func (d *Database) migrate_2_69_0_to_2_70_0(ctx context.Context) error {
	present, err := d.columnExists("match", "video_source")
	if err != nil || !present {
		return err
	}
	if _, err := d.db.ExecContext(ctx, sqlite.MatchVideosDDL); err != nil {
		return fmt.Errorf("creating match_videos: %w", err)
	}
	if _, err := d.db.ExecContext(ctx, `INSERT OR IGNORE INTO match_videos (match_id, rank, source)
		SELECT id, 0, video_source FROM match WHERE video_source IS NOT NULL AND video_source <> ''`); err != nil {
		return fmt.Errorf("moving the video sources into match_videos: %w", err)
	}
	return nil
}
