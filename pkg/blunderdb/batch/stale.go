package batch

import (
	"context"
	"slices"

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
// the two would rank equities of two tables in one view (ADR-0068). So is a match
// score under a table the engine cannot use: its entry stands until its own
// table is current again, or every pass would list it to no effect.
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
	if len(stale) == 0 || (len(shared) == 0 && eng.Capabilities().MET) {
		return stale, nil
	}

	current, _, err := mets.Current(ctx, s, scope)
	if err != nil {
		return nil, err
	}
	metID, _ := analyst.Table(eng, current, nil)
	if metID != current {
		if stale, err = moneyOnly(ctx, s, scope, stale); err != nil {
			return nil, err
		}
	}
	if len(shared) == 0 {
		return stale, nil
	}
	return sameTable(ctx, s, scope, stale, shared, metID)
}

// sameTable is ids without those of among whose row was valued with another
// match equity table than metID.
func sameTable(ctx context.Context, s storage.Storage, scope string, ids, among []int64, metID int64) ([]int64, error) {
	tables, err := s.MatchEquityTables().OfAnalyses(ctx, scope, among)
	if err != nil {
		return nil, err
	}
	barred := make(map[int64]bool)
	for _, id := range among {
		barred[id] = tables[id] != metID
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return barred[id] }), nil
}

// moneyOnly is the ids, in their order, whose position is played for money.
func moneyOnly(ctx context.Context, s storage.Storage, scope string, ids []int64) ([]int64, error) {
	positions, err := s.Positions().LoadByIDs(ctx, scope, ids)
	if err != nil {
		return nil, err
	}
	money := make(map[int64]bool, len(positions))
	for i := range positions {
		money[positions[i].ID] = positions[i].IsMoney()
	}
	return slices.DeleteFunc(ids, func(id int64) bool { return !money[id] }), nil
}
