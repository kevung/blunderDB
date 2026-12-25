package evalmap

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

// The roll map: for a position where a player is about to roll, what each of
// the 21 rolls does — its best play, the equity after it, and whether it
// loses the market. The same map answers "what do my rolls do" and "what can
// the opponent reply" (the position after a candidate play, opponent on
// roll); PositionAfterPlay builds the second from the first.

// RollMapRow is one roll's answer.
type RollMapRow struct {
	// Die1 ≤ Die2, in the order 1-1, 1-2, … 6-6.
	Die1 int `json:"die1"`
	Die2 int `json:"die2"`
	// Weight is the roll's chance out of 36: 1 for a double, 2 otherwise.
	Weight int `json:"weight"`
	// Move is the best play's notation; empty when the roll dances.
	Move  string `json:"move,omitempty"`
	Dance bool   `json:"dance,omitempty"`
	// Equity is the roller's equity after the roll and its best play, in the
	// scale ADR-0019 defines (money points, or normalised at a score).
	Equity float64 `json:"equity"`
	// MarketLost says that, after this roll and its best play, a double from
	// the roller would be one the opponent passes, whether or not the roller
	// would rather play on. Nil when the roller has no access to the cube.
	MarketLost *bool `json:"marketLost,omitempty"`
	// Ply is the depth this row was searched at: the map is filled at one level
	// after the other; below RollMap.Ply it is provisional.
	Ply int `json:"ply"`
}

// RollMap is the 21 rows of one position.
type RollMap struct {
	// Ply is the depth the rows were refined to; Level names it in full.
	Ply   int    `json:"ply"`
	Level string `json:"level"`
	// BuiltInMET is CubeMatrix.BuiltInMET, never set at money.
	BuiltInMET bool         `json:"builtInMet,omitempty"`
	Rows       []RollMapRow `json:"rows"`
	// Average is the roll-weighted mean of the rows' equities: what the
	// position is worth before the roll, the cube not turned. A cube decision
	// is searched on its own, so its no double is close to it, not equal.
	Average float64 `json:"average"`
	// CubeAccess says the roller may double here, so MarketLost is set.
	CubeAccess bool `json:"cubeAccess"`
}

// RollMapRowFunc receives a row as soon as it is computed, once per phase.
// Calls are serialised, and none is made once ctx is done.
type RollMapRowFunc func(index int, row RollMapRow)

// NumRolls is the number of distinct rolls: (1,1) and (2,1) are rolls, (1,2) is
// the same roll as (2,1) counted twice.
const NumRolls = 21

// rollAt holds the dice of each row.
var rollAt = func() (out [NumRolls][2]int) {
	n := 0
	for a := 1; a <= 6; a++ {
		for b := a; b <= 6; b++ {
			out[n] = [2]int{a, b}
			n++
		}
	}
	return out
}()

// RollMap evaluates the 21 rolls of pos, a position whose player on roll has not
// rolled yet (its dice are ignored). Rows go to onRow (may be nil) at each phase
// up to s. exec runs the rows; ctx cancels between rolls and inside a row's
// search, and a cancelled call returns what it had with ctx's error.
//
// A phase already computed under scope for the same position is replayed to
// onRow instead of searched, and every phase this call completes is kept. A nil
// c caches nothing.
func (c *Cache) RollMap(ctx context.Context, scope string, pos domain.Position, met *engine.MET, s analyst.Settings, exec CellExec, onRow RollMapRowFunc) (RollMap, error) {
	return c.rollMap(ctx, scope, pos, met, s, len(rollMapPhases(s)), exec, onRow)
}

func rollMapPhases(s analyst.Settings) []phase {
	phases, _, _ := phasesTo(s, true)
	return phases
}

// rollMap is RollMap stopped after its first `count` phases, so that a map
// prefetched to a shallower level serves the one later asked at s.
func (c *Cache) rollMap(ctx context.Context, scope string, pos domain.Position, met *engine.MET, s analyst.Settings, count int, exec CellExec, onRow RollMapRowFunc) (RollMap, error) {
	if domain.IsResponsePosition(&pos) {
		return RollMap{}, fmt.Errorf("%w: a take/pass decision has no rolls", analyst.ErrNotEvaluable)
	}
	pos.Dice = [2]int{}
	bd, err := board.FromDomain(&pos)
	if err != nil {
		return RollMap{}, err
	}
	if bd.IsOver() {
		return RollMap{}, fmt.Errorf("%w: the game is over", analyst.ErrNotEvaluable)
	}
	phases, level, err := phasesTo(s, true)
	if err != nil {
		return RollMap{}, err
	}
	last := phases[len(phases)-1]
	m := RollMap{
		Ply: last.ply, Level: level.Text(), BuiltInMET: onBuiltInMET(last.settings, met) && !pos.IsMoney(),
		Rows: make([]RollMapRow, NumRolls),
	}

	var mu sync.Mutex
	run := func(at phase) (complete bool, err error) {
		// A phase short of a row (a search stopped without ctx ending, a cell
		// the executor skipped) still returns its rows, but is not kept.
		answered := 0
		var failed error
		err = exec(NumRolls, func(i int, ev analyst.Evaluator) {
			if abandoned(ctx) {
				return
			}
			row, err := rollRow(ctx, ev, pos, met, i, at)
			mu.Lock()
			defer mu.Unlock()
			if abandoned(ctx) {
				return
			}
			if err != nil {
				if failed == nil && !analyst.IsCanceled(err) {
					failed = err
				}
				return
			}
			answered++
			m.Rows[i] = row
			if onRow != nil {
				onRow(i, row)
			}
		})
		switch {
		case ctx.Err() != nil:
			return false, ctx.Err()
		case err != nil:
			return false, err
		}
		return answered == NumRolls, failed
	}

	keyAt := func(at phase) cacheKey { return rollMapKey(scope, pos, met, at.settings) }
	start := 0
	for k := len(phases) - 1; k >= 0; k-- {
		if rows, ok := c.rows(keyAt(phases[k])); ok {
			copy(m.Rows, rows)
			if onRow != nil {
				for i, r := range m.Rows {
					onRow(i, r)
				}
			}
			start = k + 1
			break
		}
	}
	for k := start; k < min(count, len(phases)); k++ {
		complete, err := run(phases[k])
		if err != nil {
			return m, err
		}
		if complete {
			c.putRows(keyAt(phases[k]), m.Rows)
		}
	}
	sum := 0.0
	for _, r := range m.Rows {
		sum += float64(float64(r.Weight) * r.Equity)
		m.CubeAccess = m.CubeAccess || r.MarketLost != nil
	}
	m.Average = sum / 36
	return m, nil
}

// rollRow evaluates roll i of pos.
func rollRow(ctx context.Context, ev analyst.Evaluator, pos domain.Position, met *engine.MET, i int, at phase) (RollMapRow, error) {
	valuer, ok := ev.(analyst.RollValuer)
	if !ok {
		return RollMapRow{}, fmt.Errorf("%s values no roll on its own", at.settings.Engine)
	}
	defer ev.Bind(ctx)()
	pos.Dice = rollAt[i]
	r, err := valuer.ValueRoll(pos, met, at.settings)
	if err != nil {
		return RollMapRow{}, err
	}
	row := RollMapRow{
		Die1: pos.Dice[0], Die2: pos.Dice[1], Weight: 2, Ply: at.ply,
		Move: r.Move, Dance: r.Dance, Equity: r.Equity, MarketLost: r.MarketLost,
	}
	if row.Die1 == row.Die2 {
		row.Weight = 1
	}
	return row, nil
}

// PositionAfterPlay is pos played with d1-d2 and move (a legal play, not
// necessarily the best, its hits starred as blunderDB writes them), handed to the opponent before their
// roll: the position whose roll map is the opponent's replies. An empty move
// is accepted only for a roll that dances.
func PositionAfterPlay(pos domain.Position, d1, d2 int, move string) (domain.Position, error) {
	if d1 < 1 || d1 > 6 || d2 < 1 || d2 > 6 {
		return domain.Position{}, fmt.Errorf("dice %d-%d out of range", d1, d2)
	}
	pos.Dice = [2]int{d1, d2}
	legal := domain.LegalMoves(&pos)
	next := pos
	switch {
	case len(legal) == 0:
		if move != "" {
			return domain.Position{}, fmt.Errorf("%d-%d dances, there is no play %q", d1, d2, move)
		}
	case move == "":
		return domain.Position{}, errors.New("a play is required for this roll")
	default:
		// The play is read by the board it leaves, never by its shape: "6/5 5/1"
		// and "6/2* 2/1" share one shape and differ by a hit. The notation is
		// read in blunderDB's dialect, which writes every hit, so an unstarred
		// point is not hit; one that still names several boards is refused.
		p, err := engine.ResolvePlay(&pos, legal, move, true)
		if err != nil {
			return domain.Position{}, err
		}
		next = p.Result
	}
	next.PlayerOnRoll = domain.Black + domain.White - pos.PlayerOnRoll
	next.Dice = [2]int{0, 0}
	next.ID = 0
	return next, nil
}
