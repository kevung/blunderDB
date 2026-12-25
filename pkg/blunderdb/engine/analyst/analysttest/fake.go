// Package analysttest holds an analysis engine that computes nothing, to hold
// the callers of the analyst seam to knowing no engine in particular.
package analysttest

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// Name is the fake's name, for analyst.Settings.Engine.
const Name = "Fake"

// Equity is the equity of everything the fake values.
const Equity = 0.125

// Fake is an engine as unlike Grebe as the seam allows: levels are names,
// stored under depth labels that are not those names, it has no pruning, no
// beaver rule and a fixed match equity table unless MET is set, and it adds
// nothing for the live panel.
type Fake struct {
	// Version is the engine's version, "1" when empty.
	Version string
	// Refuse makes it decline every position.
	Refuse bool
	// MET makes it one that values a score with the library's table.
	MET bool
	// OnSearch, when set, runs at the start of every search.
	OnSearch func()
	// GivenMET is set when an evaluation is handed a match equity table,
	// which an engine without the capability must never be.
	GivenMET atomic.Bool
}

// Register plugs f in for the duration of t. The registry is the process's:
// a test that uses it does not run in parallel with another that does.
func Register(t testing.TB, f *Fake) *Fake {
	t.Helper()
	t.Cleanup(analyst.Register(f))
	return f
}

// Identity implements analyst.Engine.
func (f *Fake) Identity() engine.Identity {
	v := f.Version
	if v == "" {
		v = "1"
	}
	return engine.Identity{Name: Name, Version: Name + " " + v}
}

// Capabilities implements analyst.Engine.
func (f *Fake) Capabilities() analyst.Capabilities { return analyst.Capabilities{MET: f.MET} }

// Levels implements analyst.Engine.
func (f *Fake) Levels() []analyst.Level {
	return []analyst.Level{{Name: "Quick", Depth: "fake shallow", Instant: true}, {Name: "Smart", Depth: "fake deep"}}
}

// Level implements analyst.Engine.
func (f *Fake) Level(name string) (analyst.Level, bool) {
	levels := f.Levels()
	i := slices.IndexFunc(levels, func(l analyst.Level) bool { return l.Name == name })
	if i < 0 {
		return analyst.Level{}, false
	}
	return levels[i], true
}

// NewEvaluator implements analyst.Engine.
func (f *Fake) NewEvaluator(analyst.Settings, analyst.Budget) (analyst.Evaluator, error) {
	return &evaluator{fake: f}, nil
}

type evaluator struct {
	fake *Fake
	ctx  context.Context
}

func (e *evaluator) check(met *engine.MET) error {
	if e.fake.OnSearch != nil {
		e.fake.OnSearch()
	}
	if met != nil {
		e.fake.GivenMET.Store(true)
	}
	if e.ctx != nil && e.ctx.Err() != nil {
		return e.ctx.Err()
	}
	if e.fake.Refuse {
		return analyst.ErrNotEvaluable
	}
	return nil
}

func (e *evaluator) depth(s analyst.Settings) string {
	l, _ := e.fake.Level(s.Level)
	return l.Depth
}

func (e *evaluator) Evaluate(pos domain.Position, met *engine.MET, s analyst.Settings) (analyst.Verdict, error) {
	if err := e.check(met); err != nil {
		return analyst.Verdict{}, err
	}
	if pos.Dice[0] > 0 {
		moves, err := e.EvaluatePlays(pos, met, s, []string{"bar/off"})
		return analyst.Verdict{Moves: moves}, err
	}
	return analyst.Verdict{
		Cube: &domain.DoublingCubeAnalysis{
			AnalysisEngine: e.fake.Identity().Version, AnalysisDepth: e.depth(s),
			CubefulNoDoubleEquity: Equity, CubefulDoubleTakeEquity: Equity - 0.5, CubefulDoublePassEquity: 1,
			BestCubeAction: "No Double",
		},
		CubeVerdict: race.VerdictNoDouble,
	}, nil
}

func (e *evaluator) EvaluatePlays(_ domain.Position, met *engine.MET, s analyst.Settings, plays []string) ([]domain.CheckerMove, error) {
	if err := e.check(met); err != nil {
		return nil, err
	}
	var moves []domain.CheckerMove
	for i, p := range plays {
		moves = append(moves, domain.CheckerMove{
			Index: i, Move: p, Equity: Equity,
			AnalysisEngine: e.fake.Identity().Version, AnalysisDepth: e.depth(s),
		})
	}
	return moves, nil
}

func (e *evaluator) Bind(ctx context.Context) (release func()) {
	e.ctx = ctx
	return func() { e.ctx = nil }
}

func (e *evaluator) LentTime() time.Duration { return 0 }
