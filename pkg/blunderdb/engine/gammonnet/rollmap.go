package gammonnet

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
)

// The roll map: for a position where a player is about to roll, what each of
// the 21 rolls does — its best play, the equity after it, and whether it
// loses the market. The same map answers "what do my rolls do" and "what can
// the opponent reply" (the position after a candidate play, opponent on
// roll); PositionAfterPlay builds the second from the first.
//
// A row's equity is the search's own value of its best play, so the
// roll-weighted average of the rows is, term for term, a search one ply
// deeper run with the map's own configuration. At 0 and 1 ply that is the
// position's equity at 1 and 2 ply, the number the panel shows; at 2 ply it
// is a 3-ply search with the 2-ply filters, not the panel's 3-ply, whose
// published level filters differently.

// RollMapRow is one roll's answer.
type RollMapRow struct {
	// Die1 ≤ Die2, in the search's reference order (1-1, 1-2, … 6-6).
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
	// the roller would be one the opponent passes: double/pass, or too good
	// with a pass ("too good, take" keeps the market).
	// Nil when the roller has no access to the cube.
	MarketLost *bool `json:"marketLost,omitempty"`
	// Ply is the depth this row was searched at: the map is filled at 0-ply,
	// then at 1-ply, then refined row by row; below RollMap.Ply it is provisional.
	Ply int `json:"ply"`
}

// RollMap is the 21 rows of one position.
type RollMap struct {
	// Ply is the depth the rows were refined to.
	Ply  int          `json:"ply"`
	Rows []RollMapRow `json:"rows"`
	// Average is the roll-weighted mean of the rows' equities, cube not
	// turned: a search at Ply+1 with Ply's configuration — the position's
	// equity at Ply+1 for Ply 0 and 1, not the published 3-ply for Ply 2.
	Average float64 `json:"average"`
	// CubeAccess says the roller may double here, so MarketLost is set.
	CubeAccess bool `json:"cubeAccess"`
}

// RollMapRowFunc receives a row as soon as it is computed, once per depth of
// mapDepths (0-ply, 1-ply, then the display depth). Calls are serialised.
type RollMapRowFunc func(index int, row RollMapRow)

// LocalExec is the CellExec of a computation that owns its cores: workers
// goroutines, each reusing one searcher built for ply/pruneK, each holding a
// core of the process budget while it searches, taking cells in index order.
// workers = 0 is one per core below 2 ply, and mapDeepWidth from 2 ply,
// where each search forks into the cores left idle: the cells then land one
// after another rather than all together at the end.
func LocalExec(workers, ply, pruneK int) CellExec {
	if workers <= 0 {
		workers = runtime.NumCPU()
		if ply >= 2 {
			workers = mapDeepWidth
		}
	}
	return cubeMatrixGoroutines(workers, ply, pruneK)
}

// ComputeRollMap evaluates the 21 rolls of pos, a position whose player on
// roll has not rolled yet (its dice are ignored). Rows go to onRow (may be
// nil) at each depth of mapDepths(ply). exec runs the rows; ctx cancels
// between rolls and inside a row's search, and a cancelled call returns what it had
// with ctx's error. Nothing is stored, not even in a MapCache.
func ComputeRollMap(ctx context.Context, pos domain.Position, met *engine.MET, ply, pruneK int, exec CellExec, onRow RollMapRowFunc) (RollMap, error) {
	return (*MapCache)(nil).RollMap(ctx, "", pos, met, ply, pruneK, exec, onRow)
}

// RollMap is ComputeRollMap served from c: a phase already computed under
// scope for the same position, table and search configuration is replayed to
// onRow instead of searched, and every phase this call completes is kept. A
// nil c caches nothing.
func (c *MapCache) RollMap(ctx context.Context, scope string, pos domain.Position, met *engine.MET, ply, pruneK int, exec CellExec, onRow RollMapRowFunc) (RollMap, error) {
	return c.rollMap(ctx, scope, pos, met, ply, pruneK, ply, exec, onRow)
}

// rollMap is RollMap stopped after the phase at upTo: the phases a ply-deep
// map passes through, under the very keys it will look them up by, so that a
// map prefetched to a shallower depth serves the one later asked at ply.
func (c *MapCache) rollMap(ctx context.Context, scope string, pos domain.Position, met *engine.MET, ply, pruneK, upTo int, exec CellExec, onRow RollMapRowFunc) (RollMap, error) {
	if IsResponsePosition(&pos) {
		return RollMap{}, fmt.Errorf("%w: a take/pass decision has no rolls", errNotEvaluable)
	}
	if ply < 0 || ply > MaxPly {
		return RollMap{}, fmt.Errorf("gammonnet: ply %d is outside 0-%d", ply, MaxPly)
	}
	job, err := newRollMapJob(pos, met, ply, pruneK)
	if err != nil {
		return RollMap{}, err
	}
	cfg := job.cfg
	m := RollMap{Ply: ply, Rows: make([]RollMapRow, NumRolls), CubeAccess: job.access}
	digest := c.metDigest(met)
	keyAt := func(depth int) mapKey {
		at := cfg
		at.Ply = depth
		return rollMapKey(scope, job.pos, digest, at)
	}

	var mu sync.Mutex
	var firstErr error
	// answered counts the rows this phase searched: a phase short of a row
	// (a search stopped without ctx ending, a cell the executor skipped)
	// still returns its rows, but is not kept.
	var answered int
	phase := func(depth int) error {
		job.cfg = cfg
		job.cfg.Ply = depth
		answered = 0
		err := runMapPhase(ctx, exec, NumRolls, func(i int, s *Searcher) {
			row, err := job.row(ctx, i, s, pruneK)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil && !cores.IsCanceled(err) {
					firstErr = err
				}
				return
			}
			answered++
			m.Rows[i] = row
			if onRow != nil {
				onRow(i, row)
			}
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		return firstErr
	}

	depths := mapDepths(ply)
	start := 0
	for k := len(depths) - 1; k >= 0; k-- {
		if rows, ok := c.rows(keyAt(depths[k])); ok {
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
	for _, depth := range depths[start:] {
		if depth > upTo {
			break
		}
		if err := phase(depth); err != nil {
			return m, err
		}
		if answered == NumRolls {
			c.putRows(keyAt(depth), m.Rows)
		}
	}
	// Ascending roll index, in float64: the order the search sums in.
	for i, r := range job.rolls {
		m.Average += float64(r.weight * m.Rows[i].Equity)
	}
	return m, nil
}

// PositionAfterPlay is pos played with d1-d2 and move (a legal play, not
// necessarily the best, its hits starred as blunderDB writes them), handed to the opponent before their
// roll: the position whose roll map is the opponent's replies. An empty move
// is accepted only for a roll that dances.
func PositionAfterPlay(pos domain.Position, d1, d2 int, move string) (domain.Position, error) {
	if d1 < 1 || d1 > 6 || d2 < 1 || d2 > 6 {
		return domain.Position{}, fmt.Errorf("gammonnet: dice %d-%d out of range", d1, d2)
	}
	pos.Dice = [2]int{d1, d2}
	legal := domain.LegalMoves(&pos)
	opponent := domain.White
	if pos.PlayerOnRoll == domain.White {
		opponent = domain.Black
	}
	next := pos
	switch {
	case len(legal) == 0:
		if move != "" {
			return domain.Position{}, fmt.Errorf("gammonnet: %d-%d dances, there is no play %q", d1, d2, move)
		}
	case move == "":
		return domain.Position{}, errors.New("gammonnet: a play is required for this roll")
	default:
		// The play is read by the board it leaves, never by its shape: "6/5 5/1"
		// and "6/2* 2/1" share one shape and differ by a hit. The notation is
		// read in blunderDB's dialect, which writes every hit, so an unstarred
		// point is not hit; one that still names several boards is refused.
		p, err := engine.ResolvePlay(&pos, legal, move, true)
		if err != nil {
			return domain.Position{}, fmt.Errorf("gammonnet: %w", err)
		}
		next = p.Result
	}
	next.PlayerOnRoll = opponent
	next.Dice = [2]int{0, 0}
	next.ID = 0
	return next, nil
}

// hasCubeAccess: the roller may double — the cube is theirs or centred, and
// this is not the Crawford game.
func hasCubeAccess(owner board.CubeOwner, state *board.MatchState) bool {
	if owner == board.CubeOpponent {
		return false
	}
	return state == nil || !state.Crawford
}

// rollMapJob is what every row of one phase shares.
type rollMapJob struct {
	pos    domain.Position
	gnPos  board.Position
	cfg    SearchConfig
	state  *board.MatchState
	scale  board.EquityScale
	access bool
	rolls  [NumRolls]diceRoll
}

// newRollMapJob is the shared part of pos's rows, configured at ply.
func newRollMapJob(pos domain.Position, met *engine.MET, ply, pruneK int) (rollMapJob, error) {
	pos.Dice = [2]int{0, 0}
	gnPos, err := board.FromDomain(&pos)
	if err != nil {
		return rollMapJob{}, err
	}
	if gnPos.IsOver() {
		return rollMapJob{}, fmt.Errorf("%w: the game is over", errNotEvaluable)
	}
	cfg, state, err := ConfigForPositionMET(&pos, met, ply, pruneK)
	if err != nil {
		return rollMapJob{}, err
	}
	scale, ok := board.NewEquityScale(state)
	if !ok {
		return rollMapJob{}, fmt.Errorf("%w: no equity referential at score %v", errNotEvaluable, pos.Score)
	}
	return rollMapJob{pos: pos, gnPos: gnPos, cfg: cfg, state: state, scale: scale, access: hasCubeAccess(cfg.CubeOwner, state), rolls: buildRolls()}, nil
}

// row evaluates roll i at j.cfg's depth on s (nil: a fresh searcher).
func (j *rollMapJob) row(ctx context.Context, i int, s *Searcher, pruneK int) (RollMapRow, error) {
	roll := j.rolls[i]
	d1, d2 := int(roll.d1), int(roll.d2)
	depth := j.cfg.Ply
	row := RollMapRow{Die1: d1, Die2: d2, Weight: 2, Ply: depth}
	if d1 == d2 {
		row.Weight = 1
	}

	if s == nil {
		var err error
		if s, err = NewBatchSearcher(depth, pruneK); err != nil {
			return row, err
		}
	}
	if err := s.Reconfigure(j.cfg); err != nil {
		return row, err
	}
	defer s.BindContext(ctx)()

	var child *board.MatchState
	if j.state != nil {
		c := j.state.Swap()
		child = &c
	}
	theirOwner := j.cfg.CubeOwner.Mirror()

	// after is the position the opponent rolls from; afterProbs, once known,
	// its 0-ply distribution from the opponent's side.
	var after board.Position
	var afterProbs *[board.NumOutputs]float32

	n, err := s.Plays(&j.gnPos, d1, d2, s.scratch())
	switch {
	case err != nil:
		return row, err
	case n == 0:
		// A dance hands the turn over with the board unchanged: the value
		// the search gives it, as its own roll loop does.
		row.Dance = true
		after = j.gnPos
		after.SwapTurn()
		v, ok := s.positionEquity(&after, depth, 0, child, theirOwner)
		if !ok {
			return row, j.failure(s)
		}
		row.Equity = j.scale.FromSearch(-v)
	default:
		best := s.best[0]
		after = best.Play.Result
		afterProbs = &best.Probs
		row.Equity = j.scale.FromSearch(best.Equity)
		withDice := j.pos
		withDice.Dice = [2]int{d1, d2}
		row.Move = notationForCandidate(&best, notationIndex(domain.LegalMoves(&withDice), j.pos.PlayerOnRoll))
	}

	if j.access {
		lost, ok, err := j.marketLost(s, &after, afterProbs, depth, child, theirOwner)
		if err != nil {
			return row, err
		}
		if ok {
			row.MarketLost = &lost
		}
	}
	return row, nil
}

// marketLost asks the cube decision of the roller, read on the position the
// opponent is about to roll from, as if the roller could double there: a
// double/pass, or a too-good the opponent would pass, means the market went
// with this roll. The
// distribution is searched one ply short of the row (the network's answer at
// 0- and 1-ply, already at hand for a play), which keeps the map at the cost
// of its plays. ok is false where the model declines the decision.
func (j *rollMapJob) marketLost(s *Searcher, after *board.Position, known *[board.NumOutputs]float32, depth int, child *board.MatchState, theirOwner board.CubeOwner) (lost, ok bool, err error) {
	probsDepth := max(depth-1, 0)
	var theirs [board.NumOutputs]float32
	if known != nil && probsDepth == 0 {
		theirs = *known
	} else {
		p, good := s.probsAt(after, probsDepth, 0, child, theirOwner)
		if !good {
			return false, false, j.failure(s)
		}
		theirs = p
	}
	mine := invertProbs(&theirs)
	dec, good := DecideForSession(&mine, j.cfg.CubeOwner, j.state, DefaultEfficiency(j.cfg.CubeOwner), &j.pos)
	if !good {
		return false, false, nil
	}
	return losesMarket(dec), true, nil
}

// losesMarket: the opponent would pass a double. Too good with a take is a
// player keeping the cube for the gammon, not one the opponent has fled.
func losesMarket(dec Decision) bool {
	switch dec.Action {
	case board.DoublePass:
		return true
	case board.TooGood:
		return dec.EquityDoubleTake > dec.EquityDoublePass
	}
	return false
}

// failure names why a search returned nothing: cancelled, or broken.
func (j *rollMapJob) failure(s *Searcher) error {
	if s.stopped() {
		return cores.ErrCanceled
	}
	return errors.New("gammonnet: the position could not be evaluated")
}
