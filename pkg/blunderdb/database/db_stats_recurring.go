package database

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// ComputeRecurringErrors groups the filter's errors by plan of play and theme,
// heaviest summed cost first (storage.StatsStore.RecurringErrors).
func (d *Database) ComputeRecurringErrors(filter StatsFilter) (*storage.RecurringErrors, error) {
	return d.ComputeRecurringErrorsCtx(context.Background(), filter)
}

// ComputeRecurringErrorsCtx is ComputeRecurringErrors with a caller-supplied
// context that aborts the classification query.
func (d *Database) ComputeRecurringErrorsCtx(ctx context.Context, filter StatsFilter) (*storage.RecurringErrors, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().RecurringErrors(ctx, "", toStorageStatsFilter(filter))
}

// ComputeStudyPlan ranks the filter's error families by the winning chances
// studying them would recover (storage.StatsStore.StudyPlan, ADR-0077).
func (d *Database) ComputeStudyPlan(filter StatsFilter) (*storage.StudyPlan, error) {
	return d.ComputeStudyPlanCtx(context.Background(), filter)
}

// ComputeStudyPlanCtx is ComputeStudyPlan with a caller-supplied context.
func (d *Database) ComputeStudyPlanCtx(ctx context.Context, filter StatsFilter) (*storage.StudyPlan, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().StudyPlan(ctx, "", toStorageStatsFilter(filter))
}

// StudyPlanPositionIDs are the positions of the plan's families picked by
// rank (0 = the first three), drawn at random when size > 0 — what a quiz or a
// deck "from my study plan" uses.
func (d *Database) StudyPlanPositionIDs(filter StatsFilter, rank, size int) ([]int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return storage.StudyPlanIDs(context.Background(), d.store, "", toStorageStatsFilter(filter), rank, size)
}

// StudyPlanQueue is the study queue of the plan's families picked by rank,
// one entry per position, the largest excess first.
func (d *Database) StudyPlanQueue(filter StatsFilter, rank int) ([]domain.StudyQueueEntry, error) {
	plan, err := d.ComputeStudyPlan(filter)
	if err != nil {
		return nil, err
	}
	return plan.QueueEntries(rank), nil
}

// ComputeStudyEffect measures each studied family before and after the day it
// was first studied (storage.StatsStore.StudyEffect, ADR-0079).
func (d *Database) ComputeStudyEffect(filter StatsFilter) (*storage.StudyEffect, error) {
	return d.ComputeStudyEffectCtx(context.Background(), filter)
}

// ComputeStudyEffectCtx is ComputeStudyEffect with a caller-supplied context.
func (d *Database) ComputeStudyEffectCtx(ctx context.Context, filter StatsFilter) (*storage.StudyEffect, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().StudyEffect(ctx, "", toStorageStatsFilter(filter))
}

// ComputeDirectionalBiases tallies which way the filter's decisions err
// (storage.StatsStore.DirectionalBiases, ADR-0079).
func (d *Database) ComputeDirectionalBiases(filter StatsFilter) (*storage.DirectionalBiases, error) {
	return d.ComputeDirectionalBiasesCtx(context.Background(), filter)
}

// ComputeDirectionalBiasesCtx is ComputeDirectionalBiases with a
// caller-supplied context.
func (d *Database) ComputeDirectionalBiasesCtx(ctx context.Context, filter StatsFilter) (*storage.DirectionalBiases, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().DirectionalBiases(ctx, "", toStorageStatsFilter(filter))
}

// ComputeCategoryStats places the filter's decisions by structure, pip gap
// and theme against the library at the player's level
// (storage.StatsStore.CategoryStats); gameType narrows it to one plan of play.
// It does not wait for the library's reference: while that is computed in the
// background, the result is ReferencePending and the panel asks again.
func (d *Database) ComputeCategoryStats(filter StatsFilter, gameType string) (*storage.CategoryStats, error) {
	return d.ComputeCategoryStatsCtx(context.Background(), filter, gameType, false)
}

// ComputeCategoryStatsCtx is ComputeCategoryStats with a caller-supplied
// context; waitReference waits for the library's reference instead.
func (d *Database) ComputeCategoryStatsCtx(ctx context.Context, filter StatsFilter, gameType string, waitReference bool) (*storage.CategoryStats, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().CategoryStats(ctx, "", storage.CategoryRequest{Filter: toStorageStatsFilter(filter), GameType: gameType, WaitReference: waitReference})
}

// CategoryPositionIDs are the positions behind one group of
// ComputeCategoryStats: its errors, or the decisions it is counted over.
func (d *Database) CategoryPositionIDs(filter StatsFilter, gameType, key string, errorsOnly bool) ([]int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().CategoryPositionIDs(context.Background(), "",
		storage.CategoryRequest{Filter: toStorageStatsFilter(filter), GameType: gameType}, key, errorsOnly)
}
