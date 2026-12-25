package rollout

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// maxHalfMoves ends an untruncated game that has not finished — a
// precaution, never reached by play: the leaf is then valued as at a
// truncation.
const maxHalfMoves = 2000

// maxMoneyCube stops a money cube from doubling past it inside a game: a value
// for gammonNet, a multiple of the root's cube for Grebe (gameEngine.moneyCap).
const maxMoneyCube = 1 << 12

// noOwner is a centred cube in cubeState.owner.
const noOwner = -1

// cubeState is the cube in absolute terms: its value and the colour that
// owns it, never a point of view.
type cubeState struct {
	value int
	owner int
}

// branch is one thing being rolled out: a pre-roll position with a cube.
// skipFirstCube says its side on roll has already made the cube decision of
// this turn — the "no double" branch of a cube rollout.
type branch struct {
	start         gammonnet.Position
	cube          cubeState
	skipFirstCube bool
}

// table is the fixed context of one rollout, shared read-only by every
// worker: whose point of view results take, the root cube they are counted
// in, the match score in absolute terms.
//
// Every value inside a game is in the root's « native » scale: money points
// per root cube, or the root's match winning chance. Both are affine in the
// output equity, so means, differences and standard deviations convert once
// at the end (EquityScale, ADR-0019).
type table struct {
	root uint8
	// answer says the rollout is of a take/pass position, rolled out as the
	// doubler's decision before the double: its chances are reported turned
	// to the answerer on roll at the stored position.
	answer   bool
	rootCube int
	match    bool
	away     [2]int // indexed by colour
	crawford bool
	moneyCap int  // money only: the cube that no longer turns
	jacoby   bool // money only
	// withoutLuck keeps the luck out of the result (Options.withoutLuck).
	withoutLuck bool
	// exec runs a batch's games; nil plays them on the rollout's own goroutines.
	exec     Exec
	settings Settings
	// exact ends a game where the engine's two-sided table covers it.
	exact  bool
	engine *gameEngine
	// done ends the evaluation in flight when the rollout is cancelled.
	done <-chan struct{}
}

// outcome is one game of one branch.
type outcome struct {
	value   float64 // native, root's view, luck removed
	chances [gammonnet.NumOutputs]float64
}

// toRoot turns a native value from mover's view into the root's.
func (t *table) toRoot(mover uint8, v float64, c cubeState) float64 {
	if t.match {
		if mover == t.root {
			return v
		}
		return 1 - v
	}
	v *= float64(c.value) / float64(t.rootCube)
	if mover != t.root {
		return -v
	}
	return v
}

// canDouble follows gnubg's GetDPEq: at a score the cube is dead for a
// mover whose single win at its current value already takes the match. The
// opponent always takes such a double, so it can only raise the mover's
// losses; at DMP it would otherwise pass back and forth until the value
// overflows.
func (t *table) canDouble(c cubeState, mover uint8) bool {
	if t.crawford || (c.owner != noOwner && c.owner != int(mover)) {
		return false
	}
	if t.match {
		return c.value < t.away[mover]
	}
	return c.value < t.moneyCap
}

// play runs one game of b with dice and returns its result in the root's
// view, luck removed.
//
// Variance reduction: before each roll the mover's value is taken one ply
// deep — the mean, over the 21 rolls, of the best 0-ply play after each —
// and the luck of the actual roll is its own value less that mean. The sum
// of those lucks is subtracted from the game's result. Its expectation is
// zero exactly, whatever the network's errors, because the mean is taken
// over the very function evaluated at the actual roll: the correction
// lowers the variance and never moves the mean.
func (t *table) play(w player, b *branch, dice gameDice) (outcome, error) {
	pos := b.start
	c := b.cube
	luck := 0.0
	for ply := 0; ; ply++ {
		mover := pos.Turn
		if over(&pos) {
			return t.terminal(&pos, c, luck), nil
		}
		skipCube := ply == 0 && b.skipFirstCube
		if t.exact {
			v, ok, err := w.exact(&pos, c, skipCube)
			if err != nil {
				return outcome{}, err
			}
			if ok {
				return outcome{value: t.toRoot(mover, v.value, c) - luck, chances: t.rootChances(&v.probs, mover)}, nil
			}
		}
		if (t.settings.Truncation > 0 && ply >= t.settings.Truncation) || ply >= maxHalfMoves {
			v, err := w.cube(&pos, c, skipCube)
			if err != nil {
				return outcome{}, err
			}
			return outcome{value: t.toRoot(mover, v.value, c) - luck, chances: t.rootChances(&v.probs, mover)}, nil
		}

		if !skipCube && t.canDouble(c, mover) {
			v, err := w.cube(&pos, c, false)
			if err != nil {
				return outcome{}, err
			}
			switch v.action {
			case gammonnet.DoubleTake:
				c = cubeState{value: c.value * 2, owner: int(1 - mover)}
			case gammonnet.DoublePass:
				return t.passed(mover, c, luck), nil
			}
		}

		d1, d2 := dice.roll(ply)
		mean, actual, next, err := w.roll(&pos, c, d1, d2)
		if err != nil {
			return outcome{}, err
		}
		if !t.withoutLuck {
			luck += t.toRoot(mover, actual, c) - t.toRoot(mover, mean, c)
		}
		pos = next
	}
}

// rootChances turns a mover's distribution into the root's.
func (t *table) rootChances(p *[gammonnet.NumOutputs]float32, mover uint8) [gammonnet.NumOutputs]float64 {
	var out [gammonnet.NumOutputs]float64
	if mover == t.root {
		for i := range out {
			out[i] = float64(p[i])
		}
		return out
	}
	out[gammonnet.PWin] = 1 - float64(p[gammonnet.PWin])
	out[gammonnet.PWinGammon] = float64(p[gammonnet.PLoseGammon])
	out[gammonnet.PWinBackgammon] = float64(p[gammonnet.PLoseBackgammon])
	out[gammonnet.PLoseGammon] = float64(p[gammonnet.PWinGammon])
	out[gammonnet.PLoseBackgammon] = float64(p[gammonnet.PWinBackgammon])
	return out
}

// passed ends a game on a refused double: mover wins the cube as it stood.
func (t *table) passed(mover uint8, c cubeState, luck float64) outcome {
	return t.settle(int(mover), 1, c, luck)
}

// terminal ends a finished game: its winner takes the stake times the cube,
// gammons not counting under Jacoby while the cube is centred.
func (t *table) terminal(p *gammonnet.Position, c cubeState, luck float64) outcome {
	winner := gammonnet.White
	if p.Off[gammonnet.Black] == gammonnet.NumCheckers {
		winner = gammonnet.Black
	}
	stake := stakeOf(p, winner)
	if t.jacoby && c.owner == noOwner {
		stake = 1
	}
	return t.settle(winner, stake, c, luck)
}

func (t *table) settle(winner, stake int, c cubeState, luck float64) outcome {
	rootWins := winner == int(t.root)
	var o outcome
	if rootWins {
		o.chances[gammonnet.PWin] = 1
		if stake >= 2 {
			o.chances[gammonnet.PWinGammon] = 1
		}
		if stake >= 3 {
			o.chances[gammonnet.PWinBackgammon] = 1
		}
	} else {
		if stake >= 2 {
			o.chances[gammonnet.PLoseGammon] = 1
		}
		if stake >= 3 {
			o.chances[gammonnet.PLoseBackgammon] = 1
		}
	}
	points := stake * c.value
	if t.match {
		o.value = t.mwcAfter(points, rootWins) - luck
		return o
	}
	v := float64(points) / float64(t.rootCube)
	if !rootWins {
		v = -v
	}
	o.value = v - luck
	return o
}

// mwcAfter is the root's match winning chance once points go to one side.
func (t *table) mwcAfter(points int, rootWins bool) float64 {
	us, them := t.away[t.root], t.away[1-t.root]
	matchTo := max(us, them)
	who := 0
	if !rootWins {
		who = 1
	}
	return engine.GnuBGGetME(matchTo-us, matchTo-them, matchTo, 0, points, who, t.crawford)
}

// over reports a finished game.
func over(p *gammonnet.Position) bool {
	return p.Off[gammonnet.White] == gammonnet.NumCheckers || p.Off[gammonnet.Black] == gammonnet.NumCheckers
}

// homeLow is the first index of colour's home board: White bears off
// towards index 0, Black towards 23 (gammonnet.Position).
func homeLow(colour int) int {
	if colour == gammonnet.White {
		return 0
	}
	return 18
}

// owns reports colour's checkers on board index i.
func owns(p *gammonnet.Position, colour, i int) int {
	n := int(p.Points[i])
	if colour == gammonnet.White && n > 0 {
		return n
	}
	if colour == gammonnet.Black && n < 0 {
		return -n
	}
	return 0
}

// stakeOf is the stake of a finished game won by winner: a loser who has
// borne off any checker loses a single game; otherwise a checker on the bar
// or in the winner's home board makes it a backgammon, and anything else a
// gammon.
func stakeOf(p *gammonnet.Position, winner int) int {
	loser := 1 - winner
	if p.Off[loser] > 0 {
		return 1
	}
	if p.Bar[loser] > 0 {
		return 3
	}
	low := homeLow(winner)
	for i := low; i < low+6; i++ {
		if owns(p, loser, i) > 0 {
			return 3
		}
	}
	return 2
}

// homeBoard is colour's one-sided bearoff board (home[i] on its (i+1)-point)
// and whether every checker it has left is there.
func homeBoard(p *gammonnet.Position, colour int) (home [6]int, allHome bool) {
	if p.Bar[colour] > 0 {
		return home, false
	}
	low := homeLow(colour)
	for i := 0; i < gammonnet.NumPoints; i++ {
		n := owns(p, colour, i)
		if n == 0 {
			continue
		}
		if i < low || i >= low+6 {
			return home, false
		}
		if colour == gammonnet.White {
			home[i] = n
		} else {
			home[23-i] = n
		}
	}
	return home, true
}
