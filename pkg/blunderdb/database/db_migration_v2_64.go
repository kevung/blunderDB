package database

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// migrate_2_63_0_to_2_64_0 measures again the error of every checker play
// made in a position that keeps several sources, now within one source
// (ADR-0124): best_move_equity_error, move.decision_error_mp, and the
// match_stats of the matches whose moves changed. A position one source
// analysed keeps its errors, so only those positions are written; the blobs
// are compressed, so each checker analysis is still decoded once.
//
// The schema does not change. A library holding several sources for one
// position gets the reader floor domain.CheckerScoringReaderVersion from the
// pass itself: a 2.58-2.63 binary would score those plays across engines
// again, and nothing would score them back. A library without any keeps its
// floor.
//
// A library older than the per-move columns (2.50.0) has no sources to
// rescore — they appeared in 2.58.0 — and is derived whole after the chain
// (finishRederivedColumns), by the new rule.
func (d *Database) migrate_2_63_0_to_2_64_0(ctx context.Context) error {
	for _, c := range [][2]string{{"move", "decision_error_mp"}, {"analysis", "best_move_equity_error"}, {"match_stats", "match_id"}} {
		ok, err := d.columnExists(c[0], c[1])
		if err != nil {
			return fmt.Errorf("checker sources rescore: %w", err)
		}
		if !ok {
			return nil
		}
	}
	if _, err := sqlite.RescoreCheckerSources(ctx, d.db); err != nil {
		return fmt.Errorf("checker sources rescore: %w", err)
	}
	return nil
}
