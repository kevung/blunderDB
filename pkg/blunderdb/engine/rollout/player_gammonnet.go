package rollout

import (
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// gammonNetPlayer plays with gammonNet's searchers.
type gammonNetPlayer struct {
	t       *table
	bearoff *race.TwoSided
	policy  *gammonnet.Searcher // Settings.Ply: plays, cube actions, leaves
	luck    *gammonnet.Searcher // 0-ply: the luck of each roll
	cands   []gammonnet.Candidate
}

func newGammonNetPlayer(t *table) (player, error) {
	policy, err := gammonnet.NewSearcher(gammonnet.DefaultConfig(t.settings.Ply))
	if err != nil {
		return nil, err
	}
	luck, err := gammonnet.NewSearcher(gammonnet.DefaultConfig(0))
	if err != nil {
		return nil, err
	}
	w := &gammonNetPlayer{t: t, policy: policy, luck: luck, cands: make([]gammonnet.Candidate, gammonnet.MaxPlays)}
	if t.exact {
		w.bearoff = race.Resolve()
	}
	return w, nil
}

func (t *table) ownerView(c cubeState, mover uint8) gammonnet.CubeOwner {
	switch c.owner {
	case noOwner:
		return gammonnet.CubeCentred
	case int(mover):
		return gammonnet.CubeOwned
	}
	return gammonnet.CubeOpponent
}

// state is the match as mover sees it at cube c; nil in money play.
func (t *table) state(c cubeState, mover uint8) *gammonnet.MatchState {
	if !t.match {
		return nil
	}
	return &gammonnet.MatchState{AwayOnRoll: t.away[mover], AwayOpponent: t.away[1-mover], Cube: c.value, Crawford: t.crawford}
}

// fromSearch turns a search value (money points per cube, or 2×MWC−1) into
// the native scale of the same side.
func (t *table) fromSearch(v float64) float64 {
	if t.match {
		// The compiler turns /2 into *0.5 and, once inlined, fuses it into a
		// caller's 1 - x on arm64: the conversion keeps that product rounded.
		return float64((v + 1) / 2)
	}
	return v
}

// configure aims s at mover's view of the cube and score. SearchConfig has
// no Jacoby rule: the search values its leaves without it, as gammonNet's
// own search does. Jacoby enters where the rollout settles a value itself —
// the cube decision (decide), the truncation leaf and the final stake.
func (t *table) configure(s *gammonnet.Searcher, ply int, c cubeState, mover uint8) error {
	cfg := gammonnet.DefaultConfig(ply)
	if st := t.state(c, mover); st != nil {
		cfg.UseMatch = true
		cfg.Match = *st
	}
	owner := t.ownerView(c, mover)
	cfg.UseCube = true
	cfg.CubeOwner = owner
	cfg.CubeX = gammonnet.DefaultEfficiency(owner)
	return s.Reconfigure(cfg)
}

// decide is mover's cube decision on probs, and the native value of the
// position to mover once it is taken. noDouble forces the no-double value.
func (t *table) decide(probs *[gammonnet.NumOutputs]float32, c cubeState, mover uint8, noDouble bool) (gammonnet.CubeAction, float64) {
	owner := t.ownerView(c, mover)
	st := t.state(c, mover)
	eff := gammonnet.DefaultEfficiency(owner)
	// Plain Decide, never the beaver rule (ADR-0060 rule 4): a beavered game
	// would have to carry a 4c then 8c cube through a two-answer exchange the
	// game loop does not model, so a rollout's double/take is without beaver
	// even under has_beaver.
	d, ok := gammonnet.Decide(probs, owner, st, eff, t.jacoby && owner == gammonnet.CubeCentred)
	if !ok {
		// A cube the model cannot price (beyond its horizon) is held dead.
		if v, ok := gammonnet.Value(probs, owner, st, eff); ok {
			return gammonnet.NoDouble, t.fromSearch(v)
		}
		return gammonnet.NoDouble, t.fromSearch(gammonnet.CubelessValue(probs, st))
	}
	if noDouble || !t.canDouble(c, mover) {
		return gammonnet.NoDouble, d.EquityNoDouble
	}
	switch d.Action {
	case gammonnet.DoubleTake:
		return d.Action, d.EquityDoubleTake
	case gammonnet.DoublePass:
		return d.Action, d.EquityDoublePass
	}
	return d.Action, d.EquityNoDouble
}

func (w *gammonNetPlayer) cube(p *gammonnet.Position, c cubeState, noDouble bool) (worth, error) {
	t, mover := w.t, p.Turn
	if err := t.configure(w.policy, t.settings.Ply, c, mover); err != nil {
		return worth{}, err
	}
	probs, ok := w.policy.Probs(p)
	if !ok {
		return worth{}, fmt.Errorf("rollout: position not evaluable before the roll")
	}
	action, v := t.decide(&probs, c, mover, noDouble)
	return worth{action: action, value: v, probs: probs}, nil
}

func (w *gammonNetPlayer) roll(p *gammonnet.Position, c cubeState, d1, d2 int) (mean, actual float64, next gammonnet.Position, err error) {
	t, mover := w.t, p.Turn
	if err := t.configure(w.luck, 0, c, mover); err != nil {
		return 0, 0, next, err
	}
	mean, actual, next, moved, err := w.rollLuck(p, c, d1, d2)
	if err != nil {
		return 0, 0, next, err
	}
	// At 0 ply the luck pass has already found the policy's play.
	if t.settings.Ply > 0 {
		if err := t.configure(w.policy, t.settings.Ply, c, mover); err != nil {
			return 0, 0, next, err
		}
		cand, ok, err := w.policy.BestPlay(p, d1, d2)
		if err != nil {
			return 0, 0, next, err
		}
		moved = ok
		next = cand.Play.Result
	}
	if !moved {
		next = *p
		next.Turn = 1 - mover
	}
	return mean, actual, next, nil
}

// rollLuck values the 21 rolls from pos at 0 ply (the luck searcher already
// aimed at mover and c): mean is their weighted average, actual the value of
// (d1, d2), best the 0-ply play for (d1, d2) and moved false on a dance. The
// rolls are summed in a fixed order, so the mean is the same bit for bit
// wherever it is computed.
func (w *gammonNetPlayer) rollLuck(pos *gammonnet.Position, c cubeState, d1, d2 int) (mean, actual float64, best gammonnet.Position, moved bool, err error) {
	t := w.t
	hi, lo := d1, d2
	if lo > hi {
		hi, lo = lo, hi
	}
	sum := 0.0
	danceValue, danceKnown := 0.0, false
	for a := 1; a <= 6; a++ {
		for b := 1; b <= a; b++ {
			n, err := w.luck.Plays(pos, a, b, w.cands)
			if err != nil {
				return 0, 0, gammonnet.Position{}, false, err
			}
			var v float64
			if n > 0 {
				v = t.fromSearch(w.cands[0].Equity)
			} else {
				if !danceKnown {
					if danceValue, err = w.danceValue(pos, c); err != nil {
						return 0, 0, gammonnet.Position{}, false, err
					}
					danceKnown = true
				}
				v = danceValue
			}
			weight := 2.0
			if a == b {
				weight = 1
			}
			sum += float64(weight * v)
			if a == hi && b == lo {
				actual = v
				if n > 0 {
					best, moved = w.cands[0].Play.Result, true
				}
			}
		}
	}
	return sum / 36, actual, best, moved, nil
}

// danceValue is the native value, to the mover, of passing: the opponent's
// 0-ply cubeful value of the same board, negated.
func (w *gammonNetPlayer) danceValue(pos *gammonnet.Position, c cubeState) (float64, error) {
	t := w.t
	passed := *pos
	passed.Turn = 1 - pos.Turn
	probs, ok := w.luck.Probs(&passed)
	if !ok {
		return 0, fmt.Errorf("rollout: position not evaluable after a dance")
	}
	opp := passed.Turn
	owner := t.ownerView(c, opp)
	v, ok := gammonnet.Value(&probs, owner, t.state(c, opp), gammonnet.DefaultEfficiency(owner))
	if !ok {
		v = gammonnet.CubelessValue(&probs, t.state(c, opp))
	}
	if t.match {
		return 1 - t.fromSearch(v), nil
	}
	return -v, nil
}

// exact values a pure bearoff the two-sided table covers, when both
// sides have borne a checker off (the table is gammonless, so only then is
// it exact). Money play reads the table's cubeful equities; at a match score
// the table's exact winning chance goes through the cube model.
func (w *gammonNetPlayer) exact(p *gammonnet.Position, c cubeState, noDouble bool) (worth, bool, error) {
	t := w.t
	if w.bearoff == nil || p.Off[gammonnet.White] == 0 || p.Off[gammonnet.Black] == 0 {
		return worth{}, false, nil
	}
	mover := p.Turn
	us, ok1 := homeBoard(p, int(mover))
	them, ok2 := homeBoard(p, int(1-mover))
	if !ok1 || !ok2 || !w.bearoff.Covers(us, them) {
		return worth{}, false, nil
	}
	e, err := w.bearoff.Lookup(us, them)
	if err != nil {
		return worth{}, false, nil
	}
	probs := [gammonnet.NumOutputs]float32{gammonnet.PWin: float32(e.WinProb)}

	var v float64
	if t.match {
		_, v = t.decide(&probs, c, mover, noDouble)
	} else {
		v = moneyBearoffValue(e, t.ownerView(c, mover), noDouble || !t.canDouble(c, mover))
	}
	return worth{value: v, probs: probs}, true, nil
}

// moneyBearoffValue is the exact money value, per unit of cube, of a
// bearoff to the side on roll, its cube decision taken optimally unless
// noDouble.
func moneyBearoffValue(e race.Entry, owner gammonnet.CubeOwner, noDouble bool) float64 {
	state := race.CubeCentered
	switch owner {
	case gammonnet.CubeOwned:
		state = race.CubeOwned
	case gammonnet.CubeOpponent:
		return e.Against
	}
	m := race.MoneyFromEntry(e, state)
	if noDouble {
		return m.NoDouble
	}
	switch m.Verdict {
	case race.VerdictDoubleTake:
		return m.DoubleTake
	case race.VerdictDoublePass:
		return m.DoublePass
	}
	return m.NoDouble
}
