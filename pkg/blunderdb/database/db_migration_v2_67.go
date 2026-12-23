package database

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// migrate_2_66_0_to_2_67_0 scores, from the analysis already stored, the
// plays left without an error because their spelling was not read — a .mat
// file's "2/0" where the analysis writes "2/off", two checkers moved together
// ("8/off(2)", "bar/15(2)"): analysis.best_move_equity_error,
// move.decision_error_mp, and the match_stats of the matches whose moves
// changed. The schema does not change.
//
// The reader floor stays: an older binary leaves such a play without an
// error, it never writes a wrong one.
//
// A library older than the per-move columns (2.50.0) is derived whole after
// the chain (finishRederivedColumns), by the current rule.
func (d *Database) migrate_2_66_0_to_2_67_0(ctx context.Context) error {
	for _, c := range [][2]string{{"move", "decision_error_mp"}, {"analysis", "best_move_equity_error"}, {"match_stats", "match_id"}} {
		ok, err := d.columnExists(c[0], c[1])
		if err != nil {
			return fmt.Errorf("unscored plays rescore: %w", err)
		}
		if !ok {
			return nil
		}
	}
	if _, err := sqlite.RescoreUnscoredPlays(ctx, d.db); err != nil {
		return fmt.Errorf("unscored plays rescore: %w", err)
	}
	return nil
}
