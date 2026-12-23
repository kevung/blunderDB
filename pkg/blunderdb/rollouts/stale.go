package rollouts

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// StaleAnalysisIDs snapshots the ids whose entries by the engine of settings
// are outdated at its level (analyst.IsStale): what every mode's stale sweep
// re-runs. The analysis_engine column discards every row an imported analysis
// labels without reading its blob; only the survivors (an engine's of this
// build, or not derived yet) are decoded, by batches, to confirm on every
// entry. A stored analysis that cannot be decoded is logged by the store and
// skipped, never silently counted as up to date.
//
// A row the engine shares with another of this build is left out while the
// current match equity table is not the one that valued it: refreshing one of
// the two would rank equities of two tables in one view (ADR-0068).
func StaleAnalysisIDs(ctx context.Context, s storage.Storage, scope string, settings analyst.Settings) ([]int64, error) {
	eng, level, err := settings.Resolve()
	if err != nil {
		return nil, err
	}
	var stale, shared []int64
	for rec, err := range s.Analyses().WithEngine(ctx, scope, analyst.LabelPrefixes()...) {
		if err != nil {
			return nil, err
		}
		if !analyst.IsStale(eng, rec.Analysis, level.Depth) {
			continue
		}
		stale = append(stale, rec.PositionID)
		if analyst.SharesRow(eng, rec.Analysis) {
			shared = append(shared, rec.PositionID)
		}
	}
	if len(shared) == 0 {
		return stale, nil
	}

	metID, _, err := mets.Current(ctx, s, scope)
	if err != nil {
		return nil, err
	}
	metID, _ = analyst.Table(eng, metID, nil)
	tables, err := s.MatchEquityTables().OfAnalyses(ctx, scope, shared)
	if err != nil {
		return nil, err
	}
	barred := make(map[int64]bool)
	for _, id := range shared {
		barred[id] = tables[id] != metID
	}
	kept := stale[:0]
	for _, id := range stale {
		if !barred[id] {
			kept = append(kept, id)
		}
	}
	return kept, nil
}
