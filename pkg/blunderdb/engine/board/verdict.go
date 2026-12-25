// SPDX-License-Identifier: MIT

package board

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// CubeOwner is who may turn the cube — gn_cube.h's GnCubeOwner. A
// disposition relative to the player on roll, never an owner id.
type CubeOwner int

const (
	CubeCentred  CubeOwner = iota // neither side owns it; either may double
	CubeOwned                     // the player on roll owns it
	CubeOpponent                  // the opponent owns it; the player on roll cannot double
)

// Mirror returns the same cube seen from the other side of the table. The
// search and any rollout must mirror ownership at every turn swap.
func (o CubeOwner) Mirror() CubeOwner {
	switch o {
	case CubeOwned:
		return CubeOpponent
	case CubeOpponent:
		return CubeOwned
	default:
		return CubeCentred
	}
}

// CubeOwnerOf is pos's cube as the player on roll sees it — the one
// translation from domain.Cube.Owner to CubeOwner.
func CubeOwnerOf(pos *domain.Position) CubeOwner {
	switch pos.Cube.Owner {
	case pos.PlayerOnRoll:
		return CubeOwned
	case domain.None:
		return CubeCentred
	default:
		return CubeOpponent
	}
}

// CubeAction is what the on-roll player should do, and what the opponent
// should answer.
type CubeAction int

const (
	NoDouble   CubeAction = iota
	DoubleTake            // double, taken
	DoublePass            // doubling wins outright: the opponent must pass
	TooGood               // playing on is worth more than cashing
)

// Verdict applies the verdict table to (eND, eDT, eDP) on any one scale.
// The comparison lives in race.VerdictFromEquities (ADR-0020: one shape for a
// cube decision) because race must never import gammonnet. eps is 0: these
// inputs are exact floats, with no uint16 quantisation to absorb.
func Verdict(eND, eDT, eDP float64) CubeAction {
	return cubeActionFromVerdict(race.VerdictFromEquities(eND, eDT, eDP, 0))
}

// cubeActionFromVerdict maps race.Verdict onto CubeAction, the same four
// outcomes.
func cubeActionFromVerdict(v race.Verdict) CubeAction {
	switch v {
	case race.VerdictDoubleTake:
		return DoubleTake
	case race.VerdictDoublePass:
		return DoublePass
	case race.VerdictTooGood:
		return TooGood
	default:
		return NoDouble
	}
}
