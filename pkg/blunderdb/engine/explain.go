package engine

import (
	"math"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Expliquer un blunder : les thèmes d'erreur.
//
// Ce fichier rend un THÈME et les écarts mesurés qui le justifient, jamais une
// phrase : l'interface l'écrit dans la langue de l'utilisateur à partir d'un
// gabarit (la séparation gabarits/règles que P18 relève chez DecodeChess, Fritz).
//
// Chaque seuil est un seuil de PRISE DE PAROLE, pas de classement : au-dessous,
// Explanation.Theme est vide et l'interface se tait plutôt que de dire une
// banalité, comme gnubg (« There was nothing wrong with not doubling »).
//
// Six thèmes seulement, gravité en équité normalisée : une taxonomie trop fine
// produit des faux positifs, et une fausse explication coûte plus que le silence.

// Explanation is what a rule found, or nothing.
type Explanation struct {
	// Theme is a stable token the interface renders into a sentence, or "" when
	// no rule applied confidently. Never a translated string.
	Theme string `json:"theme"`
	// CostMP is what the played decision cost, in millipoints of normalised
	// equity — the unit the rest of blunderDB already charges errors in.
	CostMP int `json:"costMp"`
	// Blots, Points and GammonPct carry the measured differences the sentence
	// quotes: "leaves three blots where the best move leaves one". They are
	// filled only for the theme that used them.
	Blots      int `json:"blots,omitempty"`
	BestBlots  int `json:"bestBlots,omitempty"`
	GammonPct  int `json:"gammonPct,omitempty"`
	Points     int `json:"points,omitempty"`
	BestPoints int `json:"bestPoints,omitempty"`
	// Best is the move or cube action the analysis prefers, for the correction.
	Best string `json:"best"`
}

const (
	// ExplainMinCostMP is the cost below which nothing is said at all. It is
	// gnubg's "bad" threshold (0.060 normalised equity, its own default since
	// the thresholds were lowered), which is the point from which every engine
	// in the field agrees the decision was wrong rather than merely second.
	ExplainMinCostMP = 60

	// ExplainBlotSwingMin is how many more blots the played move must leave
	// for exposure to be named as the reason. One blot of difference is noise
	// — every alternative differs by one somewhere.
	ExplainBlotSwingMin = 2

	// ExplainGammonSwingMin is the gammon-chance difference, in percentage
	// points, from which the gammon is named as the reason.
	ExplainGammonSwingMin = 4

	// ExplainWinSwingMin is the win-chance difference, in percentage points,
	// from which a safer move is called too passive rather than merely safe.
	ExplainWinSwingMin = 3
)

// ExplainChecker explains a checker decision, or says nothing.
func ExplainChecker(pos *domain.Position, ana *domain.PositionAnalysis, played string) Explanation {
	if pos == nil || ana == nil || ana.CheckerAnalysis == nil || len(ana.CheckerAnalysis.Moves) == 0 {
		return Explanation{}
	}
	// The play, the best and the dialect their hits are read in all come
	// from the one source that scores the play.
	moves := ScoringCheckerMoves(ana, pos, played)
	playedMove, bestMove := findPlayedAndBest(pos, moves, played)
	if playedMove == nil || bestMove == nil || playedMove.Move == bestMove.Move {
		return Explanation{}
	}
	cost := 0
	if playedMove.EquityError != nil {
		cost = int(math.Round(math.Abs(*playedMove.EquityError) * 1000))
	}
	if cost < ExplainMinCostMP {
		return Explanation{}
	}
	out := Explanation{CostMP: cost, Best: bestMove.Move}

	marks := CandidateMarksHits(moves)
	playedBoard, okPlayed := boardAfter(pos, playedMove.Move, marks[playedMove.AnalysisEngine])
	bestBoard, okBest := boardAfter(pos, bestMove.Move, marks[bestMove.AnalysisEngine])

	// Gammon first: it is the one axis the analysis states directly, so it
	// needs no board reconstruction and cannot be wrong about what it saw.
	gammonSwing := int(math.Round(bestMove.PlayerGammonChance - playedMove.PlayerGammonChance))
	if gammonSwing >= ExplainGammonSwingMin {
		out.Theme = "gammon"
		out.GammonPct = gammonSwing
		return out
	}

	if okPlayed && okBest {
		mover := pos.PlayerOnRoll
		blots, bestBlots := countBlots(&playedBoard, mover), countBlots(&bestBoard, mover)
		points, bestPoints := countHomePoints(&playedBoard, mover), countHomePoints(&bestBoard, mover)

		if blots-bestBlots >= ExplainBlotSwingMin {
			out.Theme = "blots"
			out.Blots, out.BestBlots = blots, bestBlots
			return out
		}
		if bestPoints > points {
			out.Theme = "point"
			out.Points, out.BestPoints = points, bestPoints
			return out
		}
		// Safer AND worse: the move that exposes less loses win chances. This
		// is the only rule that reads two axes at once, because "too passive"
		// is exactly the conjunction — a safer move that keeps its win chances
		// is not passive, it is right.
		winSwing := int(math.Round(bestMove.PlayerWinChance - playedMove.PlayerWinChance))
		if bestBlots > blots && winSwing >= ExplainWinSwingMin {
			out.Theme = "passive"
			out.Blots, out.BestBlots = blots, bestBlots
			return out
		}
	}

	// Nothing confident to say. The cost is real, the reason is not one of the
	// six — so the sentence is not written. Silence is the answer P18 records
	// from every tool that explains without a language model.
	return Explanation{}
}

// ExplainCube explains a cube decision, or says nothing.
//
// The cube needs no board reading: gnubg and XG already decompose a cube error
// into its own kinds, and the analysis carries the three errors. The theme is
// the DIRECTION of the mistake, which is what a player learns from.
func ExplainCube(ana *domain.PositionAnalysis, played string) Explanation {
	if ana == nil || ana.DoublingCubeAnalysis == nil {
		return Explanation{}
	}
	c := ana.DoublingCubeAnalysis
	var err float64
	played = strings.ToLower(strings.TrimSpace(played))
	switch played {
	case CubeActionNoDouble:
		err = c.CubefulNoDoubleError
	case CubeActionDoubleTake:
		err = c.CubefulDoubleTakeError
	case CubeActionDoublePass:
		err = c.CubefulDoublePassError
	default:
		return Explanation{}
	}
	cost := int(math.Round(math.Abs(err) * 1000))
	if cost < ExplainMinCostMP {
		return Explanation{}
	}
	best := strings.ToLower(c.BestCubeAction)
	out := Explanation{CostMP: cost, Best: c.BestCubeAction}
	// Too good is a no double whose label also names the answer to a double:
	// it is read before the generic rules, whose "double" / "take" / "pass"
	// would match its words and name the wrong direction.
	if strings.HasPrefix(best, "too good") {
		switch {
		case played == CubeActionNoDouble:
			return Explanation{}
		case played == CubeActionDoublePass && strings.Contains(best, "pass"):
			// The opponent would pass: doubling cashes a game worth more
			// played on.
			out.Theme = "cashtooearly"
		default:
			out.Theme = "doubletooearly"
		}
		return out
	}
	switch {
	case played == CubeActionNoDouble && strings.Contains(best, "double"):
		out.Theme = "doubletoolate"
	case played != CubeActionNoDouble && strings.Contains(best, "no double"):
		out.Theme = "doubletooearly"
	case played == CubeActionDoubleTake && strings.Contains(best, "pass"):
		out.Theme = "taketooloose"
	case played == CubeActionDoublePass && strings.Contains(best, "take"):
		out.Theme = "passtootight"
	default:
		return Explanation{}
	}
	return out
}

// findPlayedAndBest locates the played move (PlayedCandidate, the lookup that
// scored its error) and the analysis's own best.
func findPlayedAndBest(pos *domain.Position, moves []domain.CheckerMove, played string) (*domain.CheckerMove, *domain.CheckerMove) {
	var bestMove *domain.CheckerMove
	bestErr := math.Inf(1)
	for i := range moves {
		m := &moves[i]
		e := 0.0
		if m.EquityError != nil {
			e = math.Abs(*m.EquityError)
		}
		if e < bestErr {
			bestErr, bestMove = e, m
		}
	}
	if strings.TrimSpace(played) == "" {
		return nil, bestMove
	}
	return PlayedCandidate(pos, moves, played), bestMove
}

// boardAfter replays a move notation on pos and returns the board it leaves
// (ResolveBoard). marks says whether the notation's source writes its hits.
// A notation that names no play, or plays leaving different boards, yields
// ok=false, and the rules that need a board simply do not fire.
func boardAfter(pos *domain.Position, notation string, marks bool) (domain.Board, bool) {
	res, err := ResolveBoard(pos, notation, marks)
	if err != nil {
		return domain.Board{}, false
	}
	return res.Board, true
}

// countBlots counts a side's lone checkers on the board.
func countBlots(b *domain.Board, color int) int {
	n := 0
	for i := 1; i <= domain.NumPoints; i++ {
		if b.Points[i].Color == color && b.Points[i].Checkers == 1 {
			n++
		}
	}
	return n
}

// countHomePoints counts the points a side holds in its own home board.
func countHomePoints(b *domain.Board, color int) int {
	from, to := 1, 6
	if color == domain.White {
		from, to = 19, 24
	}
	n := 0
	for i := from; i <= to; i++ {
		if b.Points[i].Color == color && b.Points[i].Checkers >= 2 {
			n++
		}
	}
	return n
}

// BlotDeviation compares the blots the played move leaves the mover with those
// the analysis's best move leaves: +1 more, −1 fewer, 0 the same or the played
// move being the best. ok is false when there is nothing to compare — no
// contact, no analysis, or a move the legal-move generator does not reproduce,
// which is left out rather than guessed equal.
func BlotDeviation(pos *domain.Position, ana *domain.PositionAnalysis, played string) (sign int, ok bool) {
	if pos == nil || ana == nil || ana.CheckerAnalysis == nil || len(ana.CheckerAnalysis.Moves) == 0 ||
		noContact(&pos.Board) {
		return 0, false
	}
	moves := ScoringCheckerMoves(ana, pos, played)
	playedMove, bestMove := findPlayedAndBest(pos, moves, played)
	if playedMove == nil || bestMove == nil {
		return 0, false
	}
	if playedMove.Move == bestMove.Move {
		return 0, true
	}
	marks := CandidateMarksHits(moves)
	playedBoard, okPlayed := boardAfter(pos, playedMove.Move, marks[playedMove.AnalysisEngine])
	bestBoard, okBest := boardAfter(pos, bestMove.Move, marks[bestMove.AnalysisEngine])
	if !okPlayed || !okBest {
		return 0, false
	}
	switch d := countBlots(&playedBoard, pos.PlayerOnRoll) - countBlots(&bestBoard, pos.PlayerOnRoll); {
	case d > 0:
		return 1, true
	case d < 0:
		return -1, true
	}
	return 0, true
}

// HasContact reports whether either side can still hit the other.
func HasContact(b *domain.Board) bool { return !noContact(b) }
