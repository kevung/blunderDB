package evalmap

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

// The score map: the cube matrix generalised to checker play. For a position
// with dice, every away × away cell holds the best play at that score, its
// equity, the runner-up and the gap between them; for a position without
// dice, the cube verdict, as the cube matrix gives it. The position's cube is
// kept. A checker cell at 1-away against more is the Crawford game, the one a
// player first meets at that score; a cube cell keeps the matrix's
// post-Crawford convention, the cube being dead in the Crawford game.

// ScoreMapCell is one score's answer. The embedded cube fields carry the
// coordinates, the refusal and, for a cube decision, the verdict.
type ScoreMapCell struct {
	CubeMatrixCell
	// Ply is the depth this cell was searched at: the grid is filled at one
	// level after the other; below ScoreMap.Ply it is provisional.
	Ply int `json:"ply"`
	// Crawford says the cell is the Crawford game (checker cells at 1-away
	// against more); false is post-Crawford, or no 1-away side.
	Crawford bool `json:"crawford"`
	// Move and Equity are the best play and its equity (ADR-0019 scale at
	// this score). Checker decisions only.
	Move   string  `json:"move,omitempty"`
	Equity float64 `json:"equity"`
	// SecondMove, SecondEquity and Gap (best minus second, ≥ 0) are absent
	// when the roll has a single legal play.
	SecondMove   string   `json:"secondMove,omitempty"`
	SecondEquity *float64 `json:"secondEquity,omitempty"`
	Gap          *float64 `json:"gap,omitempty"`
	// stopped says the refusal is a search that was stopped, not the engine
	// declining the score: the cell is no answer. Carried apart from Reason,
	// whose text only describes it.
	stopped bool
}

// ScoreMap is the grid of one position at one match length.
type ScoreMap struct {
	MatchLength int `json:"matchLength"`
	// Ply is the depth the cells were refined to; Level names it in full.
	Ply   int    `json:"ply"`
	Level string `json:"level"`
	// BuiltInMET is CubeMatrix.BuiltInMET.
	BuiltInMET bool `json:"builtInMet,omitempty"`
	// Decision is "checker" for a position with dice, "cube" otherwise.
	Decision string `json:"decision"`
	// Cells run row by row: away on roll 1..MatchLength, then away opponent.
	Cells []ScoreMapCell `json:"cells"`
}

// ScoreMapCellFunc receives a cell as soon as it is computed, once per phase;
// index is its place in ScoreMap.Cells. Calls are serialised, and none is made
// once ctx is done.
type ScoreMapCellFunc func(index int, cell ScoreMapCell)

// ScoreMap evaluates pos at every away × away score of a matchLength-point
// match: the best play when pos has dice, the cube decision otherwise. Each
// phase starts from the position's own score and moves outwards; onCell (may be
// nil) sees each cell at each phase. A cell where the position's cube cannot
// have been reached is refused, never re-centred. ctx cancels between cells and
// inside a search; a cancelled call returns what it had, with ctx's error.
//
// A phase already computed under scope is replayed to onCell, every phase
// completed here is kept. A nil c caches nothing.
func (c *Cache) ScoreMap(ctx context.Context, scope string, pos domain.Position, met *engine.MET, matchLength int, s analyst.Settings, exec CellExec, onCell ScoreMapCellFunc) (ScoreMap, error) {
	if matchLength < 1 || matchLength > engine.MaxScore {
		return ScoreMap{}, fmt.Errorf("match length %d is outside 1-%d", matchLength, engine.MaxScore)
	}
	checker := pos.Dice[0] >= 1 && pos.Dice[0] <= 6 && pos.Dice[1] >= 1 && pos.Dice[1] <= 6
	if !checker {
		pos.Dice = [2]int{}
	}
	if _, err := board.FromDomain(&pos); err != nil {
		return ScoreMap{}, err
	}
	if checker && len(domain.LegalMoves(&pos)) == 0 {
		return ScoreMap{}, fmt.Errorf("%w: %d-%d has no legal play", analyst.ErrNotEvaluable, pos.Dice[0], pos.Dice[1])
	}
	phases, level, err := phasesTo(s, checker)
	if err != nil {
		return ScoreMap{}, err
	}
	last := phases[len(phases)-1]
	m := ScoreMap{
		MatchLength: matchLength, Ply: last.ply, Level: level.Text(), BuiltInMET: OnBuiltInMET(last.settings, met),
		Decision: "cube", Cells: make([]ScoreMapCell, matchLength*matchLength),
	}
	if checker {
		m.Decision = "checker"
	}
	order := scoreMapOrder(&pos, matchLength)

	var mu sync.Mutex
	run := func(at phase) (complete bool, err error) {
		// A phase short of an answer (a cell the executor skipped, a refusal
		// that is only a stopped search) still returns its cells, but is not kept.
		answered := 0
		err = exec(len(order), func(k int, ev analyst.Evaluator) {
			if abandoned(ctx) {
				return
			}
			idx := order[k]
			cell := scoreCell(ctx, ev, pos, met, idx/matchLength+1, idx%matchLength+1, checker, at)
			mu.Lock()
			defer mu.Unlock()
			if abandoned(ctx) {
				return // a cancelled search is not an answer
			}
			if !cell.stopped {
				answered++
			}
			m.Cells[idx] = cell
			if onCell != nil {
				onCell(idx, cell)
			}
		})
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return answered == len(order), err
	}

	keyAt := func(at phase) cacheKey { return scoreMapKey(scope, pos, met, matchLength, at.settings) }
	start := 0
	for k := len(phases) - 1; k >= 0; k-- {
		if cells, ok := c.cells(keyAt(phases[k])); ok {
			copy(m.Cells, cells)
			if onCell != nil {
				for _, idx := range order {
					onCell(idx, m.Cells[idx])
				}
			}
			start = k + 1
			break
		}
	}
	for _, at := range phases[start:] {
		complete, err := run(at)
		if err != nil {
			return m, err
		}
		if complete {
			c.putCells(keyAt(at), m.Cells)
		}
	}
	return m, nil
}

// scoreMapOrder is the order cells are searched in: the position's own score
// first, then by growing distance from it, so the cell the player is looking
// at sharpens first. Money or a score off the grid starts from the corner of
// the longest match.
func scoreMapOrder(pos *domain.Position, matchLength int) []int {
	homeRoll, homeOpp := matchLength, matchLength
	if state, ok := board.MatchStateFromPosition(pos); ok {
		homeRoll = min(max(state.AwayOnRoll, 1), matchLength)
		homeOpp = min(max(state.AwayOpponent, 1), matchLength)
	}
	dist := func(idx int) int {
		i, j := idx/matchLength+1, idx%matchLength+1
		return max(i-homeRoll, homeRoll-i) + max(j-homeOpp, homeOpp-j)
	}
	order := make([]int, matchLength*matchLength)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return dist(order[a]) < dist(order[b]) })
	return order
}

// cubeReachableAt reports whether pos's cube can stand at this score. The
// last double took the cube from half its value; a player already holding
// the match at that stake never had a reason to double, and a centred cube
// above 1 is only a double offered (domain.IsResponsePosition), which the cube
// cells read before asking. The grid has no Crawford game, so that
// is the whole rule.
func cubeReachableAt(pos *domain.Position, awayOnRoll, awayOpponent int, crawford bool) error {
	if pos.Cube.Value <= 0 {
		return nil
	}
	value := 1 << uint(pos.Cube.Value)
	if crawford {
		return &cubeRefusal{code: "crawford_cube", cube: value,
			text: fmt.Sprintf("a cube at %d cannot stand in the Crawford game, where nobody doubles", value)}
	}
	var doublerAway int
	switch pos.Cube.Owner {
	case pos.PlayerOnRoll:
		doublerAway = awayOpponent
	case domain.None:
		return &cubeRefusal{code: "centred_cube", cube: value,
			text: fmt.Sprintf("a centred cube at %d stands only for a double offered, on a cube decision", value)}
	default:
		doublerAway = awayOnRoll
	}
	if value/2 >= doublerAway {
		return &cubeRefusal{code: "dead_double", cube: value, away: doublerAway,
			text: fmt.Sprintf("a cube at %d means a double by a player %d-away, who already held the match at %d", value, doublerAway, value/2)}
	}
	return nil
}

// cubeRefusal is cubeReachableAt's analyst.ErrNotEvaluable, carrying the code
// and the numbers the interface words the reason with in its own language.
type cubeRefusal struct {
	code       string
	cube, away int
	text       string
}

func (r *cubeRefusal) Error() string { return "not evaluable: " + r.text }
func (r *cubeRefusal) Unwrap() error { return analyst.ErrNotEvaluable }

func refusedCell(onRoll, opponent, ply int, err error) ScoreMapCell {
	c := ScoreMapCell{Ply: ply, stopped: analyst.IsCanceled(err)}
	c.AwayOnRoll, c.AwayOpponent = onRoll, opponent
	c.refuse(err)
	return c
}

// scoreCell is pos at one score: its cube decision, or the best two of its plays.
func scoreCell(ctx context.Context, ev analyst.Evaluator, pos domain.Position, met *engine.MET, onRoll, opponent int, checker bool, at phase) ScoreMapCell {
	defer ev.Bind(ctx)()
	crawford := checker && (onRoll == 1) != (opponent == 1)
	// A take/pass position stands where the doubler's could double from.
	reach, reachOnRoll, reachOpponent := pos, onRoll, opponent
	if !checker && domain.IsResponsePosition(&pos) {
		reach, reachOnRoll, reachOpponent = board.DoublerPosition(pos), opponent, onRoll
	}
	if err := cubeReachableAt(&reach, reachOnRoll, reachOpponent, crawford); err != nil {
		c := refusedCell(onRoll, opponent, at.ply, err)
		c.Crawford = crawford
		return c
	}
	if !checker {
		c := ScoreMapCell{CubeMatrixCell: cubeCell(ev, pos, met, onRoll, opponent, at.settings), Ply: at.ply}
		c.stopped = c.Refused && ctx.Err() != nil
		return c
	}

	pos.Score = scoreForCell(pos.PlayerOnRoll, onRoll, opponent)
	if crawford {
		pos.Score = crawfordScore(pos.Score)
	}
	s := at.settings
	s.Candidates, s.Searched = 2, true
	v, err := ev.Evaluate(pos, met, s)
	if err == nil && len(v.Moves) == 0 {
		err = fmt.Errorf("%w: no legal play", analyst.ErrNotEvaluable)
	}
	if err != nil {
		c := refusedCell(onRoll, opponent, at.ply, err)
		c.Crawford = crawford
		return c
	}
	c := ScoreMapCell{Ply: at.ply, Crawford: crawford, Move: v.Moves[0].Move, Equity: v.Moves[0].Equity}
	c.AwayOnRoll, c.AwayOpponent, c.Searched = onRoll, opponent, v.TableSkipped
	if len(v.Moves) > 1 {
		second := v.Moves[1].Equity
		gap := c.Equity - second
		c.SecondMove, c.SecondEquity, c.Gap = v.Moves[1].Move, &second, &gap
	}
	return c
}

// crawfordScore turns scoreForCell's post-Crawford 1-away (raw 0) into the
// Crawford sentinel (raw 1), the storage convention MatchStateFromPosition
// decodes.
func crawfordScore(score [2]int) [2]int {
	for i := range score {
		if score[i] == 0 {
			score[i] = 1
		}
	}
	return score
}
