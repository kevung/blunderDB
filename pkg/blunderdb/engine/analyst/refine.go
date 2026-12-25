package analyst

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// Step is one answer of a progressive evaluation (ADR-0132).
type Step struct {
	// Settings and Level are what gave the answer: whoever shows it shows the
	// level with it.
	Settings Settings
	Level    Level
	Verdict  Verdict
	// Provisional: a deeper answer follows. It is shown and never stored, and
	// changes nothing the user has already decided.
	Provisional bool
	// Evaluator gave the answer, for what the caller adds to it. It is the
	// caller's until emit returns.
	Evaluator Evaluator
}

// Refinement is what Refine runs with; the zero value values with the built-in
// table on evaluators of its own.
type Refinement struct {
	// MET is the library's match equity table, nil for the built-in one.
	MET *engine.MET
	// Acquire lends the evaluator of one step, given back by release before the
	// next step takes its own; nil builds one.
	Acquire func(Settings) (ev Evaluator, release func(), err error)
}

// Refine evaluates pos at each of levels in turn, the shallowest first, and
// hands every answer to emit as soon as it is there. ctx is the position's: its
// owner cancels it when the position changes, the search in flight then stops,
// and nothing more is emitted. The error is the first of a step or of emit; one
// IsCanceled recognises means the rest was no longer wanted.
//
// A refusal of the position ends it before anything is emitted, since every
// level reads the position alike.
func (r Refinement) Refine(ctx context.Context, pos domain.Position, levels []Settings, emit func(Step) error) error {
	acquire := r.Acquire
	if acquire == nil {
		acquire = func(s Settings) (Evaluator, func(), error) {
			ev, err := s.NewEvaluator(Budget{})
			return ev, func() {}, err
		}
	}
	for i, s := range levels {
		if err := r.step(ctx, pos, s, i < len(levels)-1, acquire, emit); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (r Refinement) step(ctx context.Context, pos domain.Position, s Settings, provisional bool, acquire func(Settings) (Evaluator, func(), error), emit func(Step) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, level, err := s.Resolve()
	if err != nil {
		return err
	}
	ev, release, err := acquire(s)
	if err != nil {
		return err
	}
	defer release()
	defer ev.Bind(ctx)()
	v, err := ev.Evaluate(pos, r.MET, s)
	if err != nil {
		return err
	}
	// Done while the last roll was searched: the position is gone.
	if err := ctx.Err(); err != nil {
		return err
	}
	return emit(Step{Settings: s, Level: level, Verdict: v, Provisional: provisional, Evaluator: ev})
}

// Refine is Refinement.Refine under the built-in table.
func Refine(ctx context.Context, pos domain.Position, levels []Settings, emit func(Step) error) error {
	return Refinement{}.Refine(ctx, pos, levels, emit)
}

// Progression is the levels a visible evaluation asked with s goes through: a
// first answer at once where the engine has one, then s.
func Progression(s Settings) []Settings {
	e, level, err := s.Resolve()
	if err != nil || level.Instant {
		return []Settings{s}
	}
	if first, ok := e.Level(InstantLevel); ok {
		now := s
		now.Level = first.Name
		return []Settings{now, s}
	}
	return []Settings{s}
}
