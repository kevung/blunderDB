package gui

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// The Eval panel's live evaluation (ADR-0013) computes, never writes. Two
// tiers: a synchronous 0-ply call at each gesture (~376µs, not worth a
// goroutine), and at rest (debounced frontend-side) the display ply in the
// background, one search at a time, a new gesture cancelling the old: the
// superseded search stops at its next roll (analyst.Evaluator.Bind) and frees
// the shared searcher for the new one.

// GammonNetEvalResult is what the Eval panel receives: Moves when dice are
// set, Cube otherwise, never both. Race carries the "evaluated" regime
// (ADR-0012) for a pure bearoff outside the exact table, alongside either.
type GammonNetEvalResult struct {
	Moves []domain.CheckerMove         `json:"moves,omitempty"`
	Cube  *domain.DoublingCubeAnalysis `json:"cube,omitempty"`
	Race  *race.Eval                   `json:"race,omitempty"`
	// PreRoll is the pre-roll fact vector (ADR-0017). Free on Cube; on
	// Moves it costs an extra search (+36% at display depth).
	PreRoll *PositionFacts `json:"preRoll,omitempty"`
	// CubeVerdict is the verdict as a key the panel translates (ADR-0019
	// rule 6). Cube.BestCubeAction is English and has no too_good.
	CubeVerdict race.Verdict `json:"cubeVerdict,omitempty"`
	// Refused: this build declines the position (e.g. a score beyond the
	// MET). Data, not an error, so the panel can name it (ADR-0019 rule 4).
	Refused bool `json:"refused,omitempty"`
	// RefusalReason is why, as a key the panel translates: "beaver", "met",
	// "noCube" (analyst.Reason), empty when the engine gives none.
	RefusalReason string `json:"refusalReason,omitempty"`
	// METID is the match equity table the verdict was valued with (0: the
	// built-in one); a save writes it only under that same table (ADR-0068).
	METID int64 `json:"metId"`
	// Tag echoes StartEvaluationAtRest's tag, so the panel drops the answer
	// of a search a newer gesture superseded.
	Tag int `json:"tag,omitempty"`
	// Partial: Moves holds only the plays StartPlaysEvaluationAtRest was
	// asked for, not the position's ranking.
	Partial bool `json:"partial,omitempty"`
}

// PositionFacts is the JSON mirror of analyst.Facts.
type PositionFacts struct {
	PlayerWinChance          float64 `json:"playerWinChance"`
	PlayerGammonChance       float64 `json:"playerGammonChance"`
	PlayerBackgammonChance   float64 `json:"playerBackgammonChance"`
	OpponentWinChance        float64 `json:"opponentWinChance"`
	OpponentGammonChance     float64 `json:"opponentGammonChance"`
	OpponentBackgammonChance float64 `json:"opponentBackgammonChance"`
	CubelessEquity           float64 `json:"cubelessEquity"`
}

// EvaluatePositionImmediate is the synchronous 0-ply tier, called on every
// edit. The frontend passes pruneK/candidates: gui cannot import main's Config.
func (a *App) EvaluatePositionImmediate(pos domain.Position, pruneK, candidates int) (GammonNetEvalResult, error) {
	return a.evaluateGammonNet(pos, 0, pruneK, candidates)
}

// EvaluatePositionNow is EvaluatePositionImmediate on a chosen engine, at a
// level cheap enough for a gesture (AnalysisLevel.Instant): any other level is
// an error, to be run by StartEngineEvaluation.
func (a *App) EvaluatePositionNow(pos domain.Position, settings analyst.Settings) (GammonNetEvalResult, error) {
	s, err := chosenSettings(settings)
	if err != nil {
		return GammonNetEvalResult{}, err
	}
	if _, level, err := s.Resolve(); err != nil || !level.Instant {
		return GammonNetEvalResult{}, errors.Join(err, fmt.Errorf("%s %s is too slow to evaluate on a gesture", s.Engine, s.Level))
	}
	return a.evaluateLive(context.Background(), pos, s)
}

// evalLivePool shares ONE evaluator and its helpers across the up to three
// searches of an evaluation and across gestures (fresh helpers on every core
// per call cost ~190 MB on 16 cores, and a cold cache). It forks into the
// process budget, so a batch running beside it only ever leaves it the cores
// it does not use.
//
// An evaluator serves one engine at one pruning width, at any level, so
// acquire rebuilds when either changes. An instant level bypasses the pool:
// the per-keystroke tier never waits behind the at-rest search. mu serialises
// a superseded search, cancelled and unwinding, rather than doubling memory.
type evalLivePool struct {
	mu        sync.Mutex
	evaluator analyst.Evaluator
	engine    string // what the current evaluator was BUILT for
	pruneK    int
}

// acquire returns an evaluator for s and a release to call once the whole
// (sequential) evaluation has run.
func (p *evalLivePool) acquire(s analyst.Settings) (analyst.Evaluator, func(), error) {
	eng, level, err := s.Resolve()
	if err != nil {
		return nil, nil, err
	}
	if level.Instant {
		ev, err := eng.NewEvaluator(s, analyst.Budget{})
		if err != nil {
			return nil, nil, err
		}
		return ev, func() {}, nil
	}

	p.mu.Lock()
	name := eng.Identity().Name
	if p.evaluator == nil || p.engine != name || p.pruneK != s.PruneK {
		ev, err := eng.NewEvaluator(s, analyst.Budget{})
		if err != nil {
			p.mu.Unlock()
			return nil, nil, err
		}
		p.evaluator, p.engine, p.pruneK = ev, name, s.PruneK
	}
	return p.evaluator, p.mu.Unlock, nil
}

// currentTable is the library's match equity table to value pos with, for the
// engine s names (analyst.Table): the panel never shows a number another table
// produced than the one a save would record (ADR-0068). A match score under a
// table the engine cannot use is a refusal.
func (a *App) currentTable(pos *domain.Position, s analyst.Settings) (int64, *engine.MET, error) {
	eng, _, err := s.Resolve()
	if err != nil || a.db == nil {
		return 0, nil, err
	}
	metID, met, err := database.CurrentMETWithID(a.db)
	if err != nil {
		return 0, nil, err
	}
	if !pos.IsMoney() {
		if err := analyst.CheckTable(eng, metID); err != nil {
			return 0, nil, err
		}
	}
	metID, met = analyst.Table(eng, metID, met)
	return metID, met, nil
}

// StartEvaluationAtRest runs the display-depth search in the background,
// cancelling any in flight. Emits "gammonnet-eval:done" (GammonNetEvalResult),
// "gammonnet-eval:cancelled" when superseded, or "gammonnet-eval:error",
// each carrying tag: a "done" can land after the gesture that superseded it.
func (a *App) StartEvaluationAtRest(pos domain.Position, ply, pruneK, candidates, tag int) {
	a.startEvaluation(pos, analyst.AtPly(ply, pruneK, candidates), tag)
}

// StartEngineEvaluation is StartEvaluationAtRest on a chosen engine: same slot,
// same events. An engine or a level this build does not have ends in
// "gammonnet-eval:error".
func (a *App) StartEngineEvaluation(pos domain.Position, settings analyst.Settings, tag int) {
	a.startEvaluation(pos, settings, tag)
}

func (a *App) startEvaluation(pos domain.Position, settings analyst.Settings, tag int) {
	ctx, end := a.beginEvaluationAtRest()

	go func() {
		defer recoverBackground(a.ctx, "evaluation at rest")
		defer end()
		var result GammonNetEvalResult
		s, err := chosenSettings(settings)
		if err == nil {
			result, err = a.evaluateLive(ctx, pos, s)
		}
		if end() {
			runtime.EventsEmit(a.ctx, "gammonnet-eval:cancelled", map[string]int{"tag": tag})
			return
		}
		if err != nil {
			runtime.EventsEmit(a.ctx, "gammonnet-eval:error", map[string]any{"message": err.Error(), "tag": tag})
			return
		}
		result.Tag = tag
		runtime.EventsEmit(a.ctx, "gammonnet-eval:done", result)
	}()
}

// StartPlaysEvaluationAtRest is StartEvaluationAtRest for the named plays
// only (analyst.Evaluator.EvaluatePlays), at ply: the panel replaces those
// rows and keeps the others. Same slot, same events; the "done" result has
// Moves only, and Partial set.
func (a *App) StartPlaysEvaluationAtRest(pos domain.Position, ply, pruneK int, plays []string, tag int) {
	a.startPlaysEvaluation(pos, analyst.AtPly(ply, pruneK, 0), plays, tag)
}

// StartEnginePlaysEvaluation is StartPlaysEvaluationAtRest on a chosen engine.
func (a *App) StartEnginePlaysEvaluation(pos domain.Position, settings analyst.Settings, plays []string, tag int) {
	a.startPlaysEvaluation(pos, settings, plays, tag)
}

func (a *App) startPlaysEvaluation(pos domain.Position, settings analyst.Settings, plays []string, tag int) {
	ctx, end := a.beginEvaluationAtRest()

	go func() {
		defer recoverBackground(a.ctx, "plays evaluation")
		defer end()
		var result GammonNetEvalResult
		s, err := chosenSettings(settings)
		if err == nil {
			result, err = a.evaluatePlaysLive(ctx, pos, s, plays)
		}
		if end() {
			runtime.EventsEmit(a.ctx, "gammonnet-eval:cancelled", map[string]int{"tag": tag})
			return
		}
		if err != nil {
			runtime.EventsEmit(a.ctx, "gammonnet-eval:error", map[string]any{"message": err.Error(), "tag": tag})
			return
		}
		result.Tag = tag
		runtime.EventsEmit(a.ctx, "gammonnet-eval:done", result)
	}()
}

// evaluatePlaysLive values plays on the live pool, under the library's table.
func (a *App) evaluatePlaysLive(ctx context.Context, pos domain.Position, s analyst.Settings, plays []string) (GammonNetEvalResult, error) {
	ev, release, err := a.gnLivePool.acquire(s)
	if err != nil {
		return GammonNetEvalResult{}, err
	}
	defer release()
	defer ev.Bind(ctx)()

	metID, met, err := a.currentTable(&pos, s)
	if err != nil {
		return refusedOr(err)
	}
	moves, err := ev.EvaluatePlays(pos, met, s, plays)
	if err != nil {
		return refusedOr(err)
	}
	return GammonNetEvalResult{Moves: moves, METID: metID, Partial: true}, nil
}

// beginEvaluationAtRest cancels the search in flight and registers a new one.
// end clears the registration only if it is still this search's: a newer
// search may have replaced it, and erasing its cancel would make it
// uncancellable. end reports whether the search was cancelled, then releases
// ctx and the search's visible priority.
func (a *App) beginEvaluationAtRest() (ctx context.Context, end func() (cancelled bool)) {
	return a.beginInteractiveSearch(&a.gnRestSeq)
}

// beginInteractiveSearch is beginEvaluationAtRest also recording, in *owner
// (nil: nowhere), which search it started — under the same lock, so a Cancel
// racing a Start never reads a search number the slot has not issued yet.
// Every deep interactive search goes through this one slot — the panel's, the
// roll and score maps' — and a new one supersedes the old.
//
// Each search is a visible computation (beginVisibleComputation) from here to
// end: the registry's background tasks and rollouts hold at their checkpoint
// until it ends. The caller's goroutine defers end, so a panic releases the
// priority too; end is idempotent, and its later calls report the first
// answer. The registry is entered before gnEvalMu is taken, and left after it
// is released: its lock is never held under ours.
func (a *App) beginInteractiveSearch(owner *uint64) (ctx context.Context, end func() (cancelled bool)) {
	exitVisible := a.beginVisibleComputation()
	a.gnEvalMu.Lock()
	defer a.gnEvalMu.Unlock()
	if a.gnEvalCancel != nil {
		a.gnEvalCancel()
	}
	ctx, cancel := context.WithCancel(a.batchCtx())
	a.gnEvalCancel = cancel
	a.gnEvalSeq++
	seq := a.gnEvalSeq
	if owner != nil {
		*owner = seq
	}
	var once sync.Once
	var cancelled bool
	return ctx, func() bool {
		once.Do(func() {
			a.gnEvalMu.Lock()
			if a.gnEvalSeq == seq {
				a.gnEvalCancel = nil
			}
			a.gnEvalMu.Unlock()
			cancelled = ctx.Err() != nil
			cancel()
			exitVisible()
		})
		return cancelled
	}
}

// cancelInteractiveSearch cancels the search *owner recorded, if it is still
// the one in flight.
func (a *App) cancelInteractiveSearch(owner *uint64) {
	a.gnEvalMu.Lock()
	if a.gnEvalSeq == *owner && a.gnEvalCancel != nil {
		a.gnEvalCancel()
		a.gnEvalCancel = nil
	}
	a.gnEvalMu.Unlock()
}

// CancelEvaluationAtRest aborts the at-rest evaluation in flight, if any. A
// map that took the slot since is left alone: the panel's call can land after
// the map it makes way for has started.
func (a *App) CancelEvaluationAtRest() {
	a.cancelInteractiveSearch(&a.gnRestSeq)
}

// evaluateGammonNet is evaluateGammonNetCtx, uninterrupted.
func (a *App) evaluateGammonNet(pos domain.Position, ply, pruneK, candidates int) (GammonNetEvalResult, error) {
	return a.evaluateGammonNetCtx(context.Background(), pos, ply, pruneK, candidates)
}

// evaluateGammonNetCtx is evaluateLive at a number of plies.
func (a *App) evaluateGammonNetCtx(ctx context.Context, pos domain.Position, ply, pruneK, candidates int) (GammonNetEvalResult, error) {
	return a.evaluateLive(ctx, pos, analyst.AtPly(ply, pruneK, candidates))
}

// evaluateLive serves both tiers, interrupted when ctx is done. The decision
// is the evaluator's, shared with the batch; only the pre-roll facts and the
// race regime are specific to the panel, and an engine may have none.
func (a *App) evaluateLive(ctx context.Context, pos domain.Position, s analyst.Settings) (GammonNetEvalResult, error) {
	ev, release, err := a.gnLivePool.acquire(s)
	if err != nil {
		return GammonNetEvalResult{}, err
	}
	defer release()
	defer ev.Bind(ctx)()

	metID, met, err := a.currentTable(&pos, s)
	if err != nil {
		return refusedOr(err)
	}

	v, err := ev.Evaluate(pos, met, s)
	if err != nil {
		return refusedOr(err)
	}

	out := GammonNetEvalResult{Moves: v.Moves, Cube: v.Cube, CubeVerdict: v.CubeVerdict, METID: metID}
	facts := v.PreRoll
	if panel, ok := ev.(analyst.PanelEvaluator); ok {
		out.Race = panel.RaceRegime(&pos, met, s)
		if facts == nil {
			facts = panel.PreRollFacts(&pos, met, s)
		}
	} else if v.Cube != nil {
		out.Race = analyst.RaceOf(&pos, v, v.Cube.AnalysisDepth)
	}
	if facts != nil {
		preRoll := PositionFacts(*facts)
		out.PreRoll = &preRoll
	}
	return out, nil
}

// refusedOr turns an engine's refusal into data: it is an answer ("this build
// cannot judge that score"), a breakage is not.
func refusedOr(err error) (GammonNetEvalResult, error) {
	if errors.Is(err, analyst.ErrNotEvaluable) {
		return GammonNetEvalResult{Refused: true, RefusalReason: string(analyst.RefusalReason(err))}, nil
	}
	return GammonNetEvalResult{}, err
}
