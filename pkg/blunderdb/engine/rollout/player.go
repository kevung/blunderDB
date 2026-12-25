package rollout

import (
	"context"
	"fmt"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// player is what a rollout asks of the engine that plays its games, one turn at
// a time, for the side on roll at p with the cube at c. Its values are native,
// that side's: money points per unit of c, or the match winning chance. A
// player belongs to one goroutine; what it keeps never changes an answer.
//
// The two sides' decisions, the valuation of a truncated game and the luck of a
// roll are the engine's. The dice, the stakes, the count of points and the
// arithmetic of the averages are the rollout's.
type player interface {
	// exact is the worth of a bear-off the engine's two-sided table covers,
	// its cube decision taken; false elsewhere.
	exact(p *board.Position, c cubeState, noDouble bool) (worth, bool, error)
	// cube is the cube decision before the roll, and what p is worth once it is
	// taken. noDouble: that decision was already declined this turn.
	cube(p *board.Position, c cubeState, noDouble bool) (worth, error)
	// roll plays d1-d2 and values the roll: mean is the average over the 21
	// rolls of the very function that gives actual at d1-d2, so that their
	// difference averages to zero. next has the other side on roll.
	roll(p *board.Position, c cubeState, d1, d2 int) (mean, actual float64, next board.Position, err error)
}

// worth is a position before the roll: the action taken, its value and the
// chances of the side on roll.
type worth struct {
	action board.CubeAction
	value  float64
	probs  [board.NumOutputs]float32
}

// gameEngine is an engine a rollout can be played by.
type gameEngine struct {
	// name is Settings.Engine; "" is gammonNet's, so that a request and a
	// stored rollout that name no engine keep their meaning.
	name string
	// version names the engine in EngineVersion, thus in every Signature.
	version string
	maxPly  int
	// cubePly is the least depth of its cube decisions and leaves.
	cubePly int
	// moneyCap is the value a money cube stops turning at in the games of a
	// position whose cube is root.
	moneyCap func(root int) int
	// hasTable says whether exact ever answers on this machine.
	hasTable func() bool
	// accepts refuses a position the engine cannot play from.
	accepts func(pos *domain.Position) error
	// best names the k best plays of pos.
	best      func(ctx context.Context, pos *domain.Position, ply, k int) ([]string, error)
	newPlayer func(t *table) (player, error)
}

var gammonNetEngine = gameEngine{
	version: gammonnet.EngineVersion,
	maxPly:  gammonnet.MaxPly,
	// The same value from any root, so that a stored rollout is reproduced.
	moneyCap: func(int) int { return maxMoneyCube },
	hasTable: func() bool { return race.Resolve() != nil },
	accepts:  func(*domain.Position) error { return nil },
	best: func(_ context.Context, pos *domain.Position, ply, k int) ([]string, error) {
		eval, err := gammonnet.EvaluatePosition(*pos, ply, 0, k)
		if err != nil {
			return nil, err
		}
		names := make([]string, len(eval.Moves))
		for i, m := range eval.Moves {
			names[i] = m.Move
		}
		return names, nil
	},
	newPlayer: newGammonNetPlayer,
}

// engineNamed finds the engine Settings.Engine names.
func engineNamed(name string) (*gameEngine, bool) {
	for _, e := range []*gameEngine{&gammonNetEngine, &grebeGameEngine} {
		if e.name == name {
			return e, true
		}
	}
	return nil, false
}

// EngineSetting is the Settings.Engine of the engine a user calls name, in any
// case; "" and "gammonNet" are the same.
func EngineSetting(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "" || strings.EqualFold(name, gammonnet.Identity.Name):
		return "", nil
	case strings.EqualFold(name, Grebe):
		return Grebe, nil
	}
	return "", fmt.Errorf("rollout: no engine %q; %s and %s play rollouts", name, gammonnet.Identity.Name, Grebe)
}

// PlayedBy is s with the engine a caller names beside it; "" leaves s as it is.
// An engine s already names must be that one.
func (s Settings) PlayedBy(name string) (Settings, error) {
	if name == "" {
		return s, nil
	}
	setting, err := EngineSetting(name)
	if err != nil {
		return s, err
	}
	if s.Engine != "" && s.Engine != setting {
		return s, fmt.Errorf("rollout: engine %q, but the settings name %s", name, s.Engine)
	}
	s.Engine = setting
	return s, s.Validate()
}
