package rollout

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/grebe"
)

// Grebe is the Settings.Engine of a rollout Grebe plays.
const Grebe = "Grebe"

// grebeMaxPly is Grebe's deepest search: its Smart level.
const grebeMaxPly = 2

// grebeCubePly is the least depth of Grebe's cube decisions and of the value of
// a truncated game. At 0-ply the cube model alone doubles too freely: against
// exact bearoffs its mean error is three times that of 1-ply, for a sixth less
// computing time.
const grebeCubePly = 1

var grebeGameEngine = gameEngine{
	name:     Grebe,
	version:  analyst.GrebeIdentity.Version,
	maxPly:   grebeMaxPly,
	cubePly:  grebeCubePly,
	moneyCap: func(root int) int { return root * maxMoneyCube },
	hasTable: func() bool { return true },
	accepts: func(pos *domain.Position) error {
		_, err := grebe.FromDomain(pos)
		return err
	},
	best:      grebeBest,
	newPlayer: newGrebePlayer,
}

// grebeBest ranks the plays at Smart, whatever the ply of the games: a play the
// bare network misjudges must still be rolled out.
func grebeBest(ctx context.Context, pos *domain.Position, _, k int) ([]string, error) {
	s := analyst.Settings{Engine: Grebe, Level: grebe.Smart.Name(), Candidates: k}
	ev, err := s.NewEvaluator(analyst.Budget{})
	if err != nil {
		return nil, err
	}
	defer ev.Bind(ctx)()
	v, err := ev.Evaluate(*pos, nil, s)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(v.Moves))
	for i, m := range v.Moves {
		names[i] = m.Move
	}
	return names, nil
}

// grebePlayer plays with Grebe's evaluator.
type grebePlayer struct {
	t  *table
	ev *grebe.Evaluator
}

func newGrebePlayer(t *table) (player, error) {
	ev, err := grebe.NewEvaluator()
	if err != nil {
		return nil, err
	}
	ev.SetCheckpoint(func() error {
		select {
		case <-t.done:
			return gammonnet.ErrCanceled
		default:
			return nil
		}
	})
	return &grebePlayer{t: t, ev: ev}, nil
}

// at is p as Grebe reads it, seen by the side on roll. In money its cube reads 1
// whatever it shows: equities are per unit of the cube, and Grebe, whose cube
// stops at 64, values a double it forbids as no double. The rollout's own cap is
// then the only one.
func (w *grebePlayer) at(p *gammonnet.Position, c cubeState) grebe.Position {
	t, mover := w.t, p.Turn
	pips := pipsOf(p)
	s := grebe.Stakes{Cube: c.value, Owner: grebe.CubeTheirs, Jacoby: t.jacoby}
	switch c.owner {
	case noOwner:
		s.Owner = grebe.CubeCentred
	case int(mover):
		s.Owner = grebe.CubeMine
	}
	if !t.match {
		s.Cube = 1
	} else {
		s.Match, s.Crawford = true, t.crawford
		s.Away, s.OppAway = t.away[mover], t.away[1-mover]
	}
	return grebe.At(&pips, s)
}

func (w *grebePlayer) exact(p *gammonnet.Position, c cubeState, noDouble bool) (worth, bool, error) {
	g := w.at(p, c)
	v, ok, err := w.ev.Exact(&g)
	if err != nil || !ok {
		return worth{}, false, err
	}
	return w.decided(&v, c, p.Turn, noDouble), true, nil
}

func (w *grebePlayer) cube(p *gammonnet.Position, c cubeState, noDouble bool) (worth, error) {
	g := w.at(p, c)
	v, err := w.ev.Worth(&g, max(w.t.settings.Ply, grebeCubePly))
	if err != nil {
		return worth{}, err
	}
	return w.decided(&v, c, p.Turn, noDouble), nil
}

// decided takes the cube decision of a worth.
func (w *grebePlayer) decided(v *grebe.Worth, c cubeState, mover uint8, noDouble bool) worth {
	out := worth{action: gammonnet.NoDouble, value: v.NoDouble, probs: v.Probs}
	if noDouble || !w.t.canDouble(c, mover) {
		return out
	}
	out.action = gammonnet.Verdict(v.NoDouble, v.DoubleTake, v.DoublePass)
	switch out.action {
	case gammonnet.DoubleTake:
		out.value = v.DoubleTake
	case gammonnet.DoublePass:
		out.value = v.DoublePass
	}
	return out
}

func (w *grebePlayer) roll(p *gammonnet.Position, c cubeState, d1, d2 int) (mean, actual float64, next gammonnet.Position, err error) {
	g := w.at(p, c)
	mean, actual, pips, err := w.ev.Roll(&g, d1, d2, w.t.settings.Ply)
	if err != nil {
		return 0, 0, next, err
	}
	return mean, actual, boardOf(&pips, 1-p.Turn), nil
}

// pipsOf numbers a board as the side on roll counts it: White bears off
// towards index 0, Black towards 23.
func pipsOf(p *gammonnet.Position) (out grebe.Pips) {
	for i, n := range p.Points {
		if p.Turn == gammonnet.White {
			out[i+1] = n
		} else {
			out[24-i] = -n
		}
	}
	out[25] = int8(p.Bar[p.Turn])
	out[0] = -int8(p.Bar[1-p.Turn])
	return out
}

// boardOf is the board a play of 1-turn left, numbered as that side counts it,
// with turn on roll.
func boardOf(pips *grebe.Pips, turn uint8) gammonnet.Position {
	mover := 1 - turn
	p := gammonnet.Position{Turn: turn}
	mine, theirs := pips[25], -pips[0]
	for i := range p.Points {
		n := pips[24-i]
		if mover == gammonnet.White {
			n = pips[i+1]
		}
		if n > 0 {
			mine += n
		} else {
			theirs -= n
		}
		if mover == gammonnet.Black {
			n = -n
		}
		p.Points[i] = n
	}
	p.Bar[mover], p.Bar[turn] = uint8(pips[25]), uint8(-pips[0])
	p.Off[mover], p.Off[turn] = uint8(gammonnet.NumCheckers-mine), uint8(gammonnet.NumCheckers-theirs)
	return p
}
