package board

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// A take/pass decision is stored on the position after the double: the
// answerer on roll, the cube turned and held by no one (ingest/xg.go,
// transcript's answeredCube). The take is the second half of the doubler's
// cube decision, so it is evaluated from the doubler's side before the
// double, the way every importer stores it: one cube analysis, its equities
// the doubler's, at the cube before the double.

// DoublerPosition rebuilds, from a take/pass position, the doubler's position
// before the double: the doubler on roll, the cube one level down, owned by
// the doubler unless it was centred.
func DoublerPosition(pos domain.Position) domain.Position {
	pos.PlayerOnRoll = 1 - pos.PlayerOnRoll
	pos.DecisionType = domain.CubeAction
	pos.Dice = [2]int{}
	if pos.Cube.Value > 0 {
		pos.Cube.Value--
	}
	pos.Cube.Owner = domain.None
	if pos.Cube.Value > 0 {
		pos.Cube.Owner = pos.PlayerOnRoll
	}
	return pos
}
