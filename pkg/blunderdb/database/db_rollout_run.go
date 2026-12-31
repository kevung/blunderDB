package database

import (
	"context"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
)

// GatherRollouts lists the positions Analyze would roll out for scope now: those
// without a rollout at settings yet. Like GatherAnalysis, it does not hold d.mu.
func GatherRollouts(ctx context.Context, d *Database, scope batch.Scope, settings rollout.Settings) ([]int64, error) {
	st, err := d.openStore("rollouts to run")
	if err != nil {
		return nil, err
	}
	positions, err := batch.GatherRollouts(ctx, st, "", scope, settings)
	ids := make([]int64, len(positions))
	for i := range positions {
		ids[i] = positions[i].ID
	}
	return ids, err
}

// rollOutWork rolls positions out one after the other, each on every core free,
// and writes each as it finishes. A cancelled run drops the one in hand whole.
// Its caller holds the job slot.
func (d *Database) rollOutWork(ctx context.Context, gen uint64, positions []Position, r AnalysisRun) (sum GammonNetBatchSummary, err error) {
	if err := d.RefuseReadOnly(); err != nil {
		return sum, err
	}
	yield := func() {
		if r.Yield != nil {
			r.Yield()
		}
	}
	report := func() {
		if r.Progress != nil {
			r.Progress(sum.Processed(), len(positions))
		}
	}
	note := func(id int64, o batch.Outcome, why analyst.Reason) {
		if r.Record != nil {
			r.Record.Note(id, o, why)
		}
	}
	if len(positions) == 0 {
		return sum, ctx.Err()
	}
	r.Pace.Plan(positions)
	defer r.Pace.Stop()
	report()
	for i := range positions {
		pos := &positions[i]
		yield()
		if err := ctx.Err(); err != nil {
			return sum, err
		}
		start := time.Now()
		res, err := rollouts.Run(ctx, pos, *r.Rollout, nil, nil, nil, func(rollout.Progress) { yield() })
		if ctx.Err() != nil {
			return sum, ctx.Err()
		}
		if err != nil {
			why := analyst.RefusalReason(err)
			sum.Refused++
			sum.Count(why)
			note(pos.ID, batch.Refused, why)
			r.Pace.Skipped(*pos)
			r.Pace.Wrote()
			report()
			continue
		}
		r.Pace.Took(*pos, time.Since(start))
		saved := r.Pace.Saving()
		err = d.storeRollout(gen, pos.ID, res)
		saved()
		r.Pace.Wrote()
		if err != nil {
			sum.Failed++
			if r.Record != nil {
				r.Record.NoteFailure(pos.ID, err)
			}
		} else {
			sum.Evaluated++
			note(pos.ID, batch.Evaluated, "")
		}
		report()
	}
	return sum, nil
}
