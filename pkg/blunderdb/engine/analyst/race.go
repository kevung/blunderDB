package analyst

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// RaceOf is the race panel's "evaluated" regime (ADR-0012) read off v, the cube
// verdict of pos at the level labelled depth: what stands in for
// PanelEvaluator.RaceRegime with an engine that has none. nil when pos is no
// pure bearoff, when the exact table answers better (at money play; at a match
// score its equities are in the wrong scale), or when v has no cube to read.
func RaceOf(pos *domain.Position, v Verdict, depth string) *race.Eval {
	fast := race.Evaluate(pos).Race
	if fast == nil || v.Cube == nil || v.PreRoll == nil {
		return nil
	}
	if fast.Regime == race.RegimeExact && pos.IsMoney() {
		return nil
	}
	return &race.Eval{
		Regime:         race.RegimeEvaluated,
		OnRoll:         pos.PlayerOnRoll,
		WinProb:        v.PreRoll.PlayerWinChance,
		WinGammon:      v.PreRoll.PlayerGammonChance,
		WinBackgammon:  v.PreRoll.PlayerBackgammonChance,
		LoseGammon:     v.PreRoll.OpponentGammonChance,
		LoseBackgammon: v.PreRoll.OpponentBackgammonChance,
		Depth:          depth,
		Money: &race.CubeVerdict{
			CubeState:  race.CubeStateFor(pos, pos.PlayerOnRoll),
			Cubeless:   v.PreRoll.CubelessEquity,
			NoDouble:   v.Cube.CubefulNoDoubleEquity,
			DoubleTake: v.Cube.CubefulDoubleTakeEquity,
			DoublePass: v.Cube.CubefulDoublePassEquity,
			Verdict:    v.CubeVerdict,
		},
	}
}
