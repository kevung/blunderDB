package evalmap

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

// The cube matrix: the cube verdict of one position at every away × away
// score of a match.
//
// Every cell is its own search (matchLength² of them): the search is
// match-aware (ADR-0016), so reading one money search through a different
// score per cell would be wrong exactly where the score matters most.

// CubeMatrixCell is one score's verdict.
type CubeMatrixCell struct {
	// AwayOnRoll and AwayOpponent are "points still needed to win", from the
	// side of the player on roll — the one deciding.
	AwayOnRoll   int `json:"awayOnRoll"`
	AwayOpponent int `json:"awayOpponent"`

	// Verdict is the stable token of the decision: "no_double",
	// "double_take", "double_pass", "too_good", or "dmp" at 1-away/1-away where the cube has no value. Empty when Refused.
	Verdict string `json:"verdict,omitempty"`

	// The three option equities, in the normalised scale ADR-0019 defines at
	// a match score. Zero when Refused.
	NoDouble   float64 `json:"noDouble"`
	DoubleTake float64 `json:"doubleTake"`
	DoublePass float64 `json:"doublePass"`

	// Refused says the engine declined this cell: neither an error nor a
	// "no double". Reason says why, for the tooltip.
	Refused bool   `json:"refused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	// ReasonCode names a refusal the interface translates, Reason staying
	// the text for the CLI: "crawford_cube", "centred_cube" or
	// "dead_double", with ReasonCube the cube's value and, for a dead
	// double, ReasonAway the doubler's away score. Empty for any other
	// refusal.
	ReasonCode string `json:"reasonCode,omitempty"`
	ReasonCube int    `json:"reasonCube,omitempty"`
	ReasonAway int    `json:"reasonAway,omitempty"`
	// Searched: a short bear-off searched where the panel, asked at this score,
	// reads an exact table; the two may differ, in the verdict too.
	Searched bool `json:"searched,omitempty"`
}

// CubeMatrix is the grid for one position at one match length.
type CubeMatrix struct {
	// MatchLength is the match the grid is for; cells run 1..MatchLength away
	// on each axis.
	MatchLength int `json:"matchLength"`
	// Ply is the depth every cell was searched at, so a caller showing a
	// 0-ply grid cannot present it as the 2-ply one; Level names it in full.
	Ply   int    `json:"ply"`
	Level string `json:"level"`
	// BuiltInMET: Kazaross-XG2 valued the scores in the place of the library's
	// table, which the engine cannot use.
	BuiltInMET bool             `json:"builtInMet,omitempty"`
	Cells      []CubeMatrixCell `json:"cells"`
}

// MatchLengths are the match lengths the score map offers: the odd ones, as
// matches are played, up to the 15 points of the longest common format.
// DefaultMatchLength is where it opens.
var MatchLengths = []int{3, 5, 7, 9, 11, 13, 15}

// DefaultMatchLength is the match length a map opens on.
const DefaultMatchLength = 9

// ValidateMatchLength is the one match-length check of the score map: one of
// MatchLengths.
func ValidateMatchLength(n int) error {
	if !slices.Contains(MatchLengths, n) {
		return fmt.Errorf("match length must be odd, between %d and %d", MatchLengths[0], MatchLengths[len(MatchLengths)-1])
	}
	return nil
}

// ComputeCubeMatrix evaluates pos's cube decision at every away × away score
// of a matchLength-point match, at the level of s alone; met is the library's
// match equity table (nil: the built-in one).
//
// The position's own score is replaced by the grid; everything else, cube
// included, is kept. The grid does not depend on exec. ctx cancels between
// cells and inside a search, and a cancelled call returns what it had.
func ComputeCubeMatrix(ctx context.Context, pos domain.Position, met *engine.MET, matchLength int, s analyst.Settings, exec CellExec) (CubeMatrix, error) {
	if matchLength < 1 || matchLength > engine.MaxScore {
		return CubeMatrix{}, fmt.Errorf("match length %d is outside 1-%d", matchLength, engine.MaxScore)
	}
	// Pre-roll, like every cube decision: the dice on the position are not
	// part of the question.
	pos.Dice = [2]int{}
	if _, err := board.FromDomain(&pos); err != nil {
		return CubeMatrix{}, err
	}
	phases, level, err := phasesTo(s, false)
	if err != nil {
		return CubeMatrix{}, err
	}
	last := phases[len(phases)-1]
	m := CubeMatrix{
		MatchLength: matchLength, Ply: last.ply, Level: level.Text(), BuiltInMET: OnBuiltInMET(last.settings, met),
		Cells: make([]CubeMatrixCell, matchLength*matchLength),
	}
	err = exec(len(m.Cells), func(i int, ev analyst.Evaluator) {
		if abandoned(ctx) {
			return
		}
		defer ev.Bind(ctx)()
		m.Cells[i] = cubeCell(ev, pos, met, i/matchLength+1, i%matchLength+1, last.settings)
	})
	if ctx.Err() != nil {
		return m, ctx.Err()
	}
	return m, err
}

// OnBuiltInMET reports whether the scores of a map are valued with Kazaross-XG2
// while met, the library's table, is another.
func OnBuiltInMET(s analyst.Settings, met *engine.MET) bool {
	e, _, err := s.Resolve()
	return err == nil && met != nil && !e.Capabilities().MET
}

// cubeCell evaluates one cell. A refusal is recorded in the cell, never
// returned as an error: one unevaluable score must not cost the whole grid.
func cubeCell(ev analyst.Evaluator, pos domain.Position, met *engine.MET, awayOnRoll, awayOpponent int, s analyst.Settings) CubeMatrixCell {
	cell := CubeMatrixCell{AwayOnRoll: awayOnRoll, AwayOpponent: awayOpponent}
	// Dead match point: the cube is worth nothing to either side, so there is
	// no decision to rank. The equities stay zero, as for a refusal.
	if awayOnRoll == 1 && awayOpponent == 1 {
		cell.Verdict = VerdictDMP
		return cell
	}
	pos.Score = scoreForCell(pos.PlayerOnRoll, awayOnRoll, awayOpponent)
	s.Searched = true
	v, err := ev.Evaluate(pos, met, s)
	if err == nil && v.Cube == nil {
		err = errors.New("no cube decision at this score")
	}
	if err != nil {
		cell.refuse(err)
		return cell
	}
	cell.Verdict, cell.Searched = string(v.CubeVerdict), v.TableSkipped
	cell.NoDouble = v.Cube.CubefulNoDoubleEquity
	cell.DoubleTake = v.Cube.CubefulDoubleTakeEquity
	cell.DoublePass = v.Cube.CubefulDoublePassEquity
	return cell
}

func (c *CubeMatrixCell) refuse(err error) {
	c.Refused, c.Reason = true, err.Error()
	if r := (*cubeRefusal)(nil); errors.As(err, &r) {
		c.ReasonCode, c.ReasonCube, c.ReasonAway = r.code, r.cube, r.away
	}
}

// scoreForCell writes an away × away pair into a Position's score, in
// blunderDB's own storage convention: Score is indexed BY PLAYER, not by
// on-roll, and a raw 1 is the Crawford sentinel while a raw 0 decodes back to
// 1-away (parser.go's remap, MatchStateFromScores's decode).
//
// So a 1-away cell is stored as 0: the grid is post-Crawford throughout,
// since in the Crawford game the cube is not in play.
func scoreForCell(playerOnRoll, awayOnRoll, awayOpponent int) [2]int {
	raw := func(away int) int {
		if away == 1 {
			return 0
		}
		return away
	}
	var score [2]int
	score[playerOnRoll] = raw(awayOnRoll)
	score[1-playerOnRoll] = raw(awayOpponent)
	return score
}

// VerdictDMP marks the double match point cell, where the cube has no value.
// The other verdicts are race.Verdict's tokens.
const VerdictDMP = "dmp"
