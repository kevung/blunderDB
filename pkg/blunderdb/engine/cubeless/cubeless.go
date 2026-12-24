// Package cubeless holds the rule of the two cubeless equities a stored cube
// analysis carries. Like its chances, and unlike its cubeful equities and its
// verdict, which are the doubler's, they belong to the player on roll. Both are
// normalised by the cube before the double; the second prices the same game at
// twice the stake, which is twice the first at money and not at a match score.
//
// The arithmetic is gammonnet.EquityScale.CubelessEquities, restated on
// engine.MET alone: the storage and ingest layers price equities already found,
// and need no network to. The two are held equal by a test.
package cubeless

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// Of prices the chances of d, the cube analysis of pos, valued with met (nil:
// the built-in table; money needs none). The chances are read to the hundredth
// of a percent storage keeps, so an analysis gives the same equities before and
// after it is stored. ok is false without chances or at a score no table prices.
func Of(d *domain.DoublingCubeAnalysis, pos *domain.Position, met *engine.MET) (noDouble, double float64, ok bool) {
	if d.PlayerWinChances == 0 && d.OpponentWinChances == 0 {
		return 0, 0, false
	}
	// The cube before the double: the answer to one is stored after it.
	cube := pos.Cube.Value
	if domain.IsResponsePosition(pos) {
		cube--
	}
	s, ok := stakeOf(pos, cube, met)
	if !ok {
		return 0, 0, false
	}
	share := func(percent float64) float64 { return engine.RoundToHundredthPercent(percent) / 100 }
	won := branch(share(d.PlayerWinChances), share(d.PlayerGammonChances), share(d.PlayerBackgammonChances))
	lost := branch(1-share(d.PlayerWinChances), share(d.OpponentGammonChances), share(d.OpponentBackgammonChances))
	return s.equity(s.value(won, lost, 1)), s.equity(s.value(won, lost, 2)), true
}

// Swing is what winning rather than losing the cube of pos is worth to the
// player on roll at its match score, in match winning chances under met (nil:
// the built-in table): the 2 between the ±1 of a normalised equity. ok is false
// at money and at a score no table prices.
func Swing(pos *domain.Position, met *engine.MET) (float64, bool) {
	s, ok := stakeOf(pos, pos.Cube.Value, met)
	return s.cash - s.pass, ok && !s.money
}

// branch splits a side's chances, nested as engines give them, into single
// games, gammons and backgammons.
func branch(all, gammon, backgammon float64) [3]float64 {
	return [3]float64{max(all-gammon, 0), max(gammon-backgammon, 0), backgammon}
}

// stake is a cube at a score, seen by the player on roll: at a match score cash
// and pass are the match winning chances after winning and losing it dry, the ±1
// of its normalised equity.
type stake struct {
	money      bool
	met        *engine.MET
	own, other int // points away
	cube       int
	crawford   bool
	cash, pass float64
}

func stakeOf(pos *domain.Position, exponent int, met *engine.MET) (stake, bool) {
	// XG writes an unlimited session as a match no table reaches.
	if pos.IsMoney() || pos.Score[0] > engine.MaxScore && pos.Score[1] > engine.MaxScore {
		return stake{money: true}, true
	}
	onRoll := pos.PlayerOnRoll
	if onRoll != domain.Black && onRoll != domain.White || exponent < 0 || exponent > 30 {
		return stake{}, false
	}
	raw, rawOther := pos.Score[onRoll], pos.Score[1-onRoll]
	if raw < 0 || rawOther < 0 || raw > engine.MaxScore || rawOther > engine.MaxScore {
		return stake{}, false
	}
	// A score of 0 is a point away after the Crawford game, 1 in it.
	s := stake{met: met, own: max(raw, 1), other: max(rawOther, 1), cube: 1 << exponent, crawford: raw == 1 || rawOther == 1}
	s.cash, s.pass = s.after(s.cube, true), s.after(s.cube, false)
	return s, s.cash-s.pass >= 1e-9
}

// after is the player on roll's match winning chance once points are won or lost.
func (s stake) after(points int, won bool) float64 {
	matchTo, winner := max(s.own, s.other), 1
	if won {
		winner = 0
	}
	return s.met.GetME(matchTo-s.own, matchTo-s.other, matchTo, 0, points, winner, s.crawford)
}

// value is what the game is worth with the cube at times s's, never turned
// again: points per cube of s at money, a match winning chance at a score.
func (s stake) value(won, lost [3]float64, times int) float64 {
	v := 0.0
	for i := range won {
		points := (i + 1) * times
		if s.money {
			v += float64((won[i] - lost[i]) * float64(points))
			continue
		}
		v += float64(won[i]*s.after(points*s.cube, true)) + float64(lost[i]*s.after(points*s.cube, false))
	}
	return v
}

// equity normalises a value by s's cube.
func (s stake) equity(v float64) float64 {
	if s.money {
		return v
	}
	return (2*v - s.cash - s.pass) / (s.cash - s.pass)
}
