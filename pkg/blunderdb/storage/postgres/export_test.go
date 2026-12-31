//go:build postgres

package postgres

import (
	"context"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// SharedExecer exposes a Storage's execer to the external tests that wrap it.
func SharedExecer(s *Storage) sqlshared.Execer { return s.shared() }

// BackfillAnalysisBestMove runs at most maxBatches batches (0: all) of the
// best-move pass of BackfillDeferred, batch rows each, and reports whether it
// has ended.
func BackfillAnalysisBestMove(ctx context.Context, s *Storage, batch, maxBatches int) (bool, error) {
	was := bestMoveBatch
	bestMoveBatch = batch
	defer func() { bestMoveBatch = was }()
	return backfillAnalysisBestMove(ctx, s.pool, maxBatches)
}

// ErrUnforcedLockTimeout is the error of a pass whose table stayed busy.
var ErrUnforcedLockTimeout = errUnforcedLockTimeout

// SetGameTypeListPace sets how often, and how far apart, the relabelling
// tries its tenant listing behind a busy table; the returned func restores it.
func SetGameTypeListPace(attempts int, backoff time.Duration) func() {
	a, b := gameTypeListAttempts, gameTypeListBackoff
	gameTypeListAttempts, gameTypeListBackoff = attempts, backoff
	return func() { gameTypeListAttempts, gameTypeListBackoff = a, b }
}

// BackfillCheckerSources runs at most maxBatches pages (0: all) of the
// checker sources rescore of BackfillDeferred and reports whether it ended.
func BackfillCheckerSources(ctx context.Context, s *Storage, maxBatches int) (bool, error) {
	return checkerSourcesRescore.run(ctx, s.pool, maxBatches)
}

// BackfillXGLevels runs at most maxBatches pages (0: all) of the repair 085
// leaves to the open service.
func BackfillXGLevels(ctx context.Context, s *Storage, maxBatches int) (bool, error) {
	return xgLevelsRepair.run(ctx, s.pool, maxBatches)
}

// BackfillCubeless runs at most maxBatches pages (0: all) of the repair 086
// leaves to the open service.
func BackfillCubeless(ctx context.Context, s *Storage, maxBatches int) (bool, error) {
	return cubelessRepair.run(ctx, s.pool, maxBatches)
}

// BackfillUnscoredPlays runs at most maxBatches pages (0: all) of the rescore
// 084 leaves to the open service.
func BackfillUnscoredPlays(ctx context.Context, s *Storage, maxBatches int) (bool, error) {
	return unscoredPlaysRescore.run(ctx, s.pool, maxBatches)
}

// GoBackfillsGeneration is the generation of the Go-side passes this binary
// records once they have run.
const GoBackfillsGeneration = goBackfillsGeneration
