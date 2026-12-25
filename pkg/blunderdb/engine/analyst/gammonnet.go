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

// AtPly is the settings of a caller built on gammonNet's own search, at a
// number of plies. No user's choice leads there (Choice).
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
