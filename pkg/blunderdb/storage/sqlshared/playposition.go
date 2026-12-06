package sqlshared

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// PlayPositionColumns are the position columns its checker plays depend on,
// in the order PlayPosition takes them, qualified with the alias p.
const PlayPositionColumns = "p.state, p.player_on_roll, p.dice_1, p.dice_2, p.decision_type"

// PlayPosition rebuilds, from the columns PlayPositionColumns selects, what of a
// stored position its checker plays depend on (board, player on roll, dice, decision type);
// nil when the row has none (an analysis whose position is gone, a cube
// decision without dice). Both backends derive is_forced and the played
// move's candidate through it (engine.PopulateAnalysisColumns).
func PlayPosition(state []byte, playerOnRoll, dice1, dice2, decisionType *int64) *domain.Position {
	if len(state) == 0 || playerOnRoll == nil || dice1 == nil || dice2 == nil {
		return nil
	}
	decision := 0
	if decisionType != nil {
		decision = int(*decisionType)
	}
	p := engine.ReconstructPosition(0, string(state), decision, int(*playerOnRoll), int(*dice1), int(*dice2), 0, 0, 0, 0, 0, 0)
	return &p
}

// PlayPositionRow receives the columns PlayPositionColumns selects, so a
// query that reads them beside others scans them in one place.
type PlayPositionRow struct {
	state                    []byte
	onRoll, d1, d2, decision *int64
}

// Dest is the scan destinations of the row, in PlayPositionColumns order.
func (r *PlayPositionRow) Dest() []any {
	return []any{&r.state, &r.onRoll, &r.d1, &r.d2, &r.decision}
}

// Position is PlayPosition of the scanned columns.
func (r PlayPositionRow) Position() *domain.Position {
	return PlayPosition(r.state, r.onRoll, r.d1, r.d2, r.decision)
}
