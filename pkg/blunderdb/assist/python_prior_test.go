package assist

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	gnboard "github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// asPython gives c the prior the campaign's Python decoder ran with, gammonNet's:
// what Python found is found again under it alone.
func (c *playCache) asPython() *playCache {
	c.values = gammonNetValues
	return c
}

// fittedOnPrior makes the embedded map one of the prior in use, for a test of what
// it says rather than of whether it applies.
func fittedOnPrior(t *testing.T) {
	was := fitted
	t.Cleanup(func() { fitted = was })
	fitted.Prior = priorVersion
}

func gammonNetValues(from *board, s side, roll int, boards []board) []float32 {
	mine := from.seenBy(s)
	pos := domain.Position{Board: mine.domain(), PlayerOnRoll: domain.Black, DecisionType: domain.CheckerAction,
		Dice: rolls[roll], Cube: domain.Cube{Owner: domain.None}, Score: [2]int{priorAway, priorAway}}
	plays, err := gammonnet.PlayEquities(nil, &pos, nil)
	if err != nil || len(plays) == 0 {
		return nil
	}
	of := make(map[gnboard.Position]float32, len(plays))
	for _, p := range plays {
		of[p.Result] = float32(p.Equity)
	}
	out := make([]float32, len(boards))
	for i := range boards {
		out[i] = of[boards[i].seenBy(s).asGammonNet()]
	}
	return out
}

// asGammonNet is the position s leaves, seen by s, the opponent to play.
func (b board) asGammonNet() (out gnboard.Position) {
	for i := range out.Points {
		out.Points[i] = b[bands-i]
	}
	out.Bar = [2]uint8{gnboard.White: uint8(b[whiteBar]), gnboard.Black: uint8(-b[blackBar])}
	out.Off = [2]uint8{gnboard.White: uint8(b[whiteOff]), gnboard.Black: uint8(b[blackOff])}
	out.Turn = gnboard.White
	return out
}
