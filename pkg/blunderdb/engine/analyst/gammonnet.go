package analyst

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// gammonNet is engine/gammonnet behind the seam. Its levels are plies,
// "0-ply" to "4-ply"; a depth beyond is clamped, as its search does.
type gammonNet struct{}

// AtPly is the settings of a caller that chooses a number of plies. It names
// gammonNet, not the default engine: plies are gammonNet's levels, and its
// callers promise its verdict whatever the default is.
func AtPly(ply, pruneK, candidates int) Settings {
	return Settings{Engine: gammonnet.Identity.Name, Level: fmt.Sprintf("%d-ply", ply), PruneK: pruneK, Candidates: candidates}
}

// Ply is the number of plies s runs gammonNet at; false for another engine.
func (s Settings) Ply() (int, bool) {
	e, l, err := s.Resolve()
	if _, plies := e.(gammonNet); err != nil || !plies {
		return 0, false
	}
	ply, err := plyOf(l.Name)
	return ply, err == nil
}

func plyOf(level string) (int, error) {
	n, ok := strings.CutSuffix(level, "-ply")
	ply, err := strconv.Atoi(n)
	if !ok || err != nil {
		return 0, noLevel(gammonNet{}, level)
	}
	return ply, nil
}

func (gammonNet) Identity() engine.Identity { return gammonnet.Identity }

func (gammonNet) Capabilities() Capabilities {
	return Capabilities{Beavers: true, MET: true, Pruning: true}
}

func (g gammonNet) Levels() []Level {
	levels := make([]Level, 0, gammonnet.MaxPly+1)
	for ply := range gammonnet.MaxPly + 1 {
		l, _ := g.Level(gammonnet.DepthLabel(ply))
		levels = append(levels, l)
	}
	return levels
}

func (gammonNet) Level(name string) (Level, bool) {
	ply, err := plyOf(name)
	if err != nil {
		return Level{}, false
	}
	depth := gammonnet.DepthLabel(ply)
	return Level{Name: depth, Depth: depth, Instant: gammonnet.CoresFor(ply) == nil}, true
}

func (gammonNet) NewEvaluator(s Settings, b Budget) (Evaluator, error) {
	ply, err := plyOf(s.Level)
	if err != nil {
		return nil, err
	}
	searcher, err := gammonnet.NewBatchSearcher(ply, s.PruneK)
	if err != nil {
		return nil, notEvaluable(err)
	}
	if b.Cores != nil && gammonnet.CoresFor(ply) != nil {
		searcher = searcher.WithCores(b.Cores)
	}
	if b.Yields {
		searcher.YieldsTo(cores.Process())
	}
	return gammonNetEvaluator{searcher}, nil
}

// GammonNetSearcher is the searcher under ev, nil when ev is another
// engine's: a worker that also runs what stays on gammonNet lends it the same
// searcher rather than a second one.
func GammonNetSearcher(ev Evaluator) *gammonnet.Searcher {
	g, _ := ev.(gammonNetEvaluator)
	return g.searcher
}

type gammonNetEvaluator struct{ searcher *gammonnet.Searcher }

func (g gammonNetEvaluator) Evaluate(pos domain.Position, met *engine.MET, s Settings) (Verdict, error) {
	ply, err := plyOf(s.Level)
	if err != nil {
		return Verdict{}, err
	}
	res, err := gammonnet.EvaluatePositionWithMET(g.searcher, pos, met, ply, s.PruneK, s.Candidates)
	if err != nil {
		return Verdict{}, notEvaluable(err)
	}
	v := Verdict{Moves: res.Moves, Cube: res.Cube}
	if res.Cube != nil {
		v.CubeVerdict = cubeVerdict(res.CubeAction)
	}
	if res.PreRoll != nil {
		facts := Facts(*res.PreRoll)
		v.PreRoll = &facts
	}
	return v, nil
}

func (g gammonNetEvaluator) EvaluatePlays(pos domain.Position, met *engine.MET, s Settings, plays []string) ([]domain.CheckerMove, error) {
	ply, err := plyOf(s.Level)
	if err != nil {
		return nil, err
	}
	moves, err := gammonnet.EvaluatePlaysWithMET(g.searcher, pos, met, ply, s.PruneK, plays)
	return moves, notEvaluable(err)
}

func (g gammonNetEvaluator) Bind(ctx context.Context) (release func()) {
	return g.searcher.BindContext(ctx)
}

func (g gammonNetEvaluator) LentTime() time.Duration { return g.searcher.LentTime() }

func notEvaluable(err error) error {
	if errors.Is(err, board.ErrNotEvaluable) {
		return Refusal{Err: err}
	}
	return err
}

// PreRollFacts is a dice-free search on the evaluator's own searcher.
func (g gammonNetEvaluator) PreRollFacts(pos *domain.Position, met *engine.MET, s Settings) *Facts {
	hasDice := pos.Dice[0] >= 1 && pos.Dice[0] <= 6 && pos.Dice[1] >= 1 && pos.Dice[1] <= 6
	if !hasDice {
		return nil // EvaluatePosition declined the cube decision too; nothing to build facts from
	}

	ply, err := plyOf(s.Level)
	if err != nil {
		return nil
	}
	// Same configuration as the decision (ADR-0016, ADR-0023); an
	// unevaluable score yields no facts, never a silent fall to money.
	cfg, state, err := gammonnet.ConfigForPositionMET(pos, met, ply, s.PruneK)
	if err != nil {
		return nil
	}
	scale, ok := board.NewEquityScale(state)
	if !ok {
		return nil // no referential to state the equity in (ADR-0019)
	}

	// Reconfigure keeps the warm cache and worker pool.
	if err := g.searcher.Reconfigure(cfg); err != nil {
		return nil
	}
	// FromDomain ignores the dice: gnPos is already pre-roll.
	gnPos, err := board.FromDomain(pos)
	if err != nil {
		return nil
	}
	probs, ok := g.searcher.Probs(&gnPos)
	if !ok {
		return nil
	}
	return &Facts{
		PlayerWinChance:          float64(probs[board.PWin]),
		PlayerGammonChance:       float64(probs[board.PWinGammon]),
		PlayerBackgammonChance:   float64(probs[board.PWinBackgammon]),
		OpponentWinChance:        1 - float64(probs[board.PWin]),
		OpponentGammonChance:     float64(probs[board.PLoseGammon]),
		OpponentBackgammonChance: float64(probs[board.PLoseBackgammon]),
		// ADR-0019: money points at money play, normalised at a score.
		CubelessEquity: scale.FromSearch(board.CubelessValue(&probs, state)),
	}
}

// RaceRegime fills the race panel's "evaluated" regime (ADR-0012)
// for a pure bearoff outside the exact table. race.Evaluate is the cheap
// domain predicate; exact positions short-circuit unless at a match score,
// where the money-only exact table is in the wrong scale (the frontend's
// displayRace merges the two, ADR-0017 decision 4). nil means the panel keeps
// what it had, never an error.
//
// It lives here, not in race, because gammonnet's internal tests import race
// and race importing gammonnet would be a cycle.
func (g gammonNetEvaluator) RaceRegime(pos *domain.Position, met *engine.MET, s Settings) *race.Eval {
	fast := race.Evaluate(pos)
	if fast.Race == nil {
		return nil
	}
	hasScore := !gammonnet.IsMoneyPosition(pos)
	if fast.Race.Regime == race.RegimeExact && !hasScore {
		return nil // exact and money: nothing this regime can add
	}

	ply, err := plyOf(s.Level)
	if err != nil {
		return nil
	}
	// Same configuration as the decision next to it (ADR-0023); an
	// unevaluable score is refused, never degraded to money.
	cfg, state, err := gammonnet.ConfigForPositionMET(pos, met, ply, s.PruneK)
	if err != nil {
		return nil
	}
	if err := g.searcher.Reconfigure(cfg); err != nil {
		return nil
	}
	depthLabel := fmt.Sprintf("%d-ply", cfg.Ply)

	mover := pos.PlayerOnRoll

	// Pre-roll, like race.Evaluate: dice on the position are ignored.
	clone := *pos
	clone.Dice = [2]int{0, 0}
	gnPos, err := board.FromDomain(&clone)
	if err != nil {
		return nil
	}
	probs, ok := g.searcher.Probs(&gnPos)
	if !ok {
		return nil
	}

	// Read back off cfg so they cannot drift from what the search ran with.
	owner := cfg.CubeOwner
	efficiency := cfg.CubeX

	scale, ok := board.NewEquityScale(state)
	if !ok {
		return nil // no referential to state the equity in (ADR-0019)
	}

	dec, ok := gammonnet.DecideForSession(&probs, owner, state, efficiency, pos)
	if !ok {
		return nil
	}

	money := race.CubeVerdict{
		// ND/DT/DP whoever owns the cube, as evaluateCube. EquityScale
		// (ADR-0019) converts each from its own internal scale: the search
		// gives 2×MWC−1, Decide raw MWC.
		CubeState:  race.CubeStateFor(pos, mover),
		Cubeless:   scale.FromSearch(board.CubelessValue(&probs, state)),
		NoDouble:   scale.FromDecision(dec.EquityNoDouble),
		DoubleTake: scale.FromDecision(dec.EquityDoubleTake),
		DoublePass: scale.FromDecision(dec.EquityDoublePass),
		Verdict:    cubeVerdict(dec.Action),
	}

	return &race.Eval{
		Regime:         race.RegimeEvaluated,
		OnRoll:         mover,
		WinProb:        float64(probs[board.PWin]),
		WinGammon:      float64(probs[board.PWinGammon]),
		WinBackgammon:  float64(probs[board.PWinBackgammon]),
		LoseGammon:     float64(probs[board.PLoseGammon]),
		LoseBackgammon: float64(probs[board.PLoseBackgammon]),
		Money:          &money,
		Depth:          depthLabel,
	}
}

// cubeVerdict renames a board.CubeAction to race.Verdict.
func cubeVerdict(a board.CubeAction) race.Verdict {
	switch a {
	case board.DoubleTake:
		return race.VerdictDoubleTake
	case board.DoublePass:
		return race.VerdictDoublePass
	case board.TooGood:
		return race.VerdictTooGood
	default:
		return race.VerdictNoDouble
	}
}
