// SPDX-License-Identifier: MIT

package board

import (
	"errors"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// MaxAway is the away-score horizon this recursion trusts: the extent of
// the match equity table (state.MET.GetME). Beyond it the table silently reuses
// its last row, so such a state is refused rather than approximated.
// gammonNet's own ceiling is 25, its table's extent.
const MaxAway = engine.MaxScore

// ErrNotEvaluable marks a position an engine declines to answer for (a score
// beyond the MET's horizon, a cube decision its model refuses), as opposed to a
// malformed position or an engine failure: ADR-0019 rule 4 has the panel name a
// refusal.
var ErrNotEvaluable = errors.New("not evaluable")

// MatchState is the match context a cube decision needs.
type MatchState struct {
	AwayOnRoll   int  // points the player on roll still needs; >= 1
	AwayOpponent int  // points the opponent still needs; >= 1
	Cube         int  // cube value: 1, 2, 4, 8, ...
	Crawford     bool // true iff the game being evaluated IS the Crawford game
	// MET is the match equity table the state is valued with; nil is the
	// built-in Kazaross-XG2 (ADR-0068). The evaluation cache holds network
	// outputs only, so a searcher reused across tables never mixes them.
	MET *engine.MET
}

// IsValid reports whether the state can be evaluated at all: positive away
// scores within this recursion's horizon (MaxAway), and a cube that is
// a power of two.
func (s MatchState) IsValid() bool {
	if s.AwayOnRoll < 1 || s.AwayOpponent < 1 {
		return false
	}
	if s.AwayOnRoll > MaxAway || s.AwayOpponent > MaxAway {
		return false
	}
	// The Crawford flag is only coherent when one away score is already 1;
	// state.MET.GetME assumes it (unlike gn_met_after, which silently
	// falls back to the pre-Crawford table), so anything else is refused.
	if s.Crawford && s.AwayOnRoll != 1 && s.AwayOpponent != 1 {
		return false
	}
	return s.Cube >= 1 && s.Cube&(s.Cube-1) == 0
}

// Swap returns the same state seen from the other side of the table. Cube
// and Crawford are shared facts; only the away scores trade places.
func (s MatchState) Swap() MatchState {
	s.AwayOnRoll, s.AwayOpponent = s.AwayOpponent, s.AwayOnRoll
	return s
}

// METAfter is the on-roll player's MWC if the game ends with points going to
// one side, through the match equity table (state.MET.GetME) rather than a
// re-ported gn_met.c. Only away scores matter, so matchTo is the larger one.
func METAfter(state MatchState, points int, onRollWins bool) (float64, bool) {
	if !state.IsValid() || points < 1 {
		return 0, false
	}
	matchTo := state.AwayOnRoll
	if state.AwayOpponent > matchTo {
		matchTo = state.AwayOpponent
	}
	score0 := matchTo - state.AwayOnRoll
	score1 := matchTo - state.AwayOpponent
	fWhoWins := 0
	if !onRollWins {
		fWhoWins = 1
	}
	return state.MET.GetME(score0, score1, matchTo, 0, points, fWhoWins, state.Crawford), true
}

// MatchWinningChance is the on-roll player's MWC if the cube never moves
// again this game — gn_match_winning_chance. The C's six-outcome sum
// `sum_i outcomes[i] * METAfter(STAKE[i]*cube, WE_WIN[i])` is exactly
// `winMass*BranchMWC(...,true) + loseMass*BranchMWC(...,false)`.
func MatchWinningChance(state MatchState, probs *[NumOutputs]float32) (float64, bool) {
	outcomes := Exclusive(probs)
	winMass := outcomes[OutWinSingle] + outcomes[OutWinGammon] + outcomes[OutWinBackgammon]
	loseMass := outcomes[OutLoseSingle] + outcomes[OutLoseGammon] + outcomes[OutLoseBackgammon]

	winMWC, ok1 := BranchMWC(state, outcomes, state.Cube, true)
	loseMWC, ok2 := BranchMWC(state, outcomes, state.Cube, false)
	if !ok1 || !ok2 {
		return 0, false
	}
	// float64(x*y) bars fused multiply-add (arm64, GOAMD64=v3): levelDead
	// rounds the same two products, and the Crawford value must equal this
	// one to the bit.
	return float64(winMass*winMWC) + float64(loseMass*loseMWC), true
}

// MatchEquity is 2×MWC−1 — gn_match_equity (ADR-0016). ok is false only when
// state is not IsValid().
func MatchEquity(state MatchState, probs *[NumOutputs]float32) (float64, bool) {
	if !state.IsValid() {
		return 0, false
	}
	mwc, ok := MatchWinningChance(state, probs)
	if !ok {
		return 0, false
	}
	return 2*mwc - 1, true
}

// CubelessValue is the cubeless value of a distribution from its own side:
// money equity with no match state, 2×MWC−1 otherwise — gn_search.c's
// value_from_probs without its cube branch (the cubeful leaf is Value,
// ADR-0023). An invalid state values as 0, as value_from_probs does.
func CubelessValue(probs *[NumOutputs]float32, state *MatchState) float64 {
	if state == nil {
		return float64(MoneyEquity(probs))
	}
	eq, ok := MatchEquity(*state, probs)
	if !ok {
		return 0
	}
	return eq
}

// BranchMWC is the MWC of one branch (win or lose) at stake, weighted by the
// position's single/gammon/backgammon mix within it; a massless branch is a
// plain single game.
func BranchMWC(state MatchState, outcomes [NumOutcomes]float64, stake int, onRollWins bool) (float64, bool) {
	var single, gammon, bg float64
	if onRollWins {
		single, gammon, bg = outcomes[OutWinSingle], outcomes[OutWinGammon], outcomes[OutWinBackgammon]
	} else {
		single, gammon, bg = outcomes[OutLoseSingle], outcomes[OutLoseGammon], outcomes[OutLoseBackgammon]
	}
	mass := single + gammon + bg

	m1, ok1 := METAfter(state, 1*stake, onRollWins)
	m2, ok2 := METAfter(state, 2*stake, onRollWins)
	m3, ok3 := METAfter(state, 3*stake, onRollWins)
	if !ok1 || !ok2 || !ok3 {
		return 0, false
	}
	if mass <= 0.0 {
		return m1, true
	}
	return float64((single/mass)*m1) + float64((gammon/mass)*m2) + float64((bg/mass)*m3), true
}

// MatchStateFromScores builds a MatchState from raw away scores as the
// on-roll player sees them, the cube (blunderDB's log2 exponent convention,
// not a literal value — see the XGID contract), and an explicit Crawford
// flag — decoding the away=0 sentinel (CONTEXT.md's Away score entry:
// "1-away, post-Crawford") into the away=1 the MET expects. ok is false when
// the resulting state cannot be evaluated at all (MatchState.IsValid):
// refused, never silently degraded to money (ADR-0016).
//
// Split from MatchStateFromPosition for callers with a better Crawford
// source than the score sentinel, such as a parsed match's game history
// (integration_gate_test.go): the importers never write the sentinel.
func MatchStateFromScores(awayOnRoll, awayOpponent, cubeExponent int, crawford bool) (MatchState, bool) {
	decode := func(raw int) int {
		if raw == 0 {
			return 1
		}
		return raw
	}
	state := MatchState{
		AwayOnRoll:   decode(awayOnRoll),
		AwayOpponent: decode(awayOpponent),
		Cube:         1 << uint(cubeExponent),
		Crawford:     crawford,
	}
	if !state.IsValid() {
		return MatchState{}, false
	}
	return state, true
}

// MatchStateFromPosition is MatchStateFromScores for a lone domain.Position:
// Crawford comes from the score sentinel (either raw away score equal to 1),
// as positionService.js reads it. ok is false for money play or a state
// MatchStateFromScores refuses.
func MatchStateFromPosition(pos *domain.Position) (MatchState, bool) {
	if pos.Score[0] < 0 || pos.Score[1] < 0 {
		return MatchState{}, false
	}
	mover := pos.PlayerOnRoll
	opponent := domain.White
	if mover == domain.White {
		opponent = domain.Black
	}
	crawford := pos.Score[0] == 1 || pos.Score[1] == 1
	return MatchStateFromScores(pos.Score[mover], pos.Score[opponent], pos.Cube.Value, crawford)
}

// StateOf is the match state pos is played at, valued with the match equity table
// met (nil: the built-in Kazaross-XG2); nil at money. A score the table does not
// cover is refused, never degraded to money (ADR-0016).
func StateOf(pos *domain.Position, met *engine.MET) (*MatchState, error) {
	if pos.IsMoney() {
		return nil, nil
	}
	// One -1 sentinel alone is malformed data, not a score past the
	// MET's horizon: named apart.
	if pos.Score[0] < 0 || pos.Score[1] < 0 {
		return nil, fmt.Errorf("%w: mixed money/match score %v (one side carries the -1 money sentinel, the other a real away score)", ErrNotEvaluable, pos.Score)
	}
	m, ok := MatchStateFromPosition(pos)
	if !ok {
		return nil, fmt.Errorf("%w: match score %v is beyond this build's MET horizon", ErrNotEvaluable, pos.Score)
	}
	m.MET = met
	return &m, nil
}
