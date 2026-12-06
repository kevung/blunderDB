package sqlshared

import (
	"context"
	"math"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// MatchMoveGrades scores every Move of a match by its own play: a
// checker Move is looked up among its Position's analysed candidates, a cube
// Move goes through engine.CubeActionError — the two rules the search's `E`
// filter scores a play by. The grade is drawn at the library's thresholds
// (ADR-0046), inclusive like everywhere else: a cost of exactly the threshold
// is on the wrong side of the line.
//
// The denormalised error column is deliberately not read: it scores the FIRST
// play of a Position, and a Position deduplicated within a match (an opening
// reached in two games, played two ways) would give both Moves the first
// one's grade. Each blob is decoded once per Position, however many
// Moves reach it.
func (s *StatsStore) MatchMoveGrades(ctx context.Context, scope string, matchID int64) ([]storage.MoveGrade, error) {
	settings, err := librarySettings(ctx, s.DB, scope)
	if err != nil {
		return nil, errf(s.DB, "MatchMoveGrades settings", err)
	}
	tenant, args := s.DB.TenantFilter("p", scope)
	rows, err := s.DB.Query(ctx,
		`SELECT mv.id, mv.position_id, `+ActionLabelOrEmptyFor(s.DB, "mv.move_type")+`,
			COALESCE(mv.checker_move, ''), `+ActionLabelOrEmptyFor(s.DB, "mv.cube_action")+`, a.data
		 FROM move mv
		 JOIN game g ON g.id = mv.game_id`+andSameTenant(s.DB, "g", "mv")+`
		 JOIN position p ON p.id = mv.position_id`+andSameTenant(s.DB, "p", "mv")+`
		 JOIN analysis a ON a.position_id = p.id`+andSameTenant(s.DB, "a", "p")+`
		 WHERE `+tenant+` AND g.match_id = ?
		 ORDER BY g.game_number, mv.move_number, mv.id`,
		append(args, matchID)...)
	if err != nil {
		return nil, errf(s.DB, "MatchMoveGrades query", err)
	}
	defer rows.Close()

	decoded := make(map[int64]*domain.PositionAnalysis)
	var grades []storage.MoveGrade
	for rows.Next() {
		var moveID, positionID int64
		var moveType, checkerMove, cubeAction string
		var data []byte
		if err := rows.Scan(&moveID, &positionID, &moveType, &checkerMove, &cubeAction, &data); err != nil {
			return nil, errf(s.DB, "MatchMoveGrades scan", err)
		}
		analysis, seen := decoded[positionID]
		if !seen {
			if a, err := engine.DecodeAnalysisFromStorage(data); err == nil {
				analysis = &a
			}
			decoded[positionID] = analysis // nil too: an undecodable blob is not retried
		}
		if analysis == nil {
			continue
		}
		cost, ok := playError(analysis, moveType, checkerMove, cubeAction)
		if !ok {
			continue
		}
		errMP := int(math.Round(cost * 1000))
		grade := ""
		switch {
		case errMP >= settings.BlunderThresholdMP:
			grade = storage.MoveGradeBlunder
		case errMP >= settings.ErrorThresholdMP:
			grade = storage.MoveGradeError
		}
		grades = append(grades, storage.MoveGrade{MoveID: moveID, ErrorMP: errMP, Grade: grade})
	}
	if err := rows.Err(); err != nil {
		return nil, errf(s.DB, "MatchMoveGrades rows", err)
	}
	return grades, nil
}

// playError is the cost of one recorded play as its Position's analysis
// scores it, in equity units, always non-negative. The Move's type says which
// half of the analysis applies: a cube Move is scored by the cube analysis
// even when the blob also carries candidates, and the other way round.
func playError(analysis *domain.PositionAnalysis, moveType, checkerMove, cubeAction string) (float64, bool) {
	if moveType == "cube" {
		if cubeAction == "" {
			return 0, false
		}
		e, ok := engine.CubeActionError(analysis.DoublingCubeAnalysis, cubeAction)
		return math.Abs(e), ok
	}
	if checkerMove == "" || analysis.CheckerAnalysis == nil {
		return 0, false
	}
	return checkerPlayError(analysis, checkerMove)
}

// checkerPlayError looks a played checker move up among the candidates of
// the source that scores it (engine.ScoringCheckerMoves): the best one costs
// 0, any other its error within that source. A move absent from the list is
// not scored. Shared with the search's move-error filter
// (player1MaxMoveError), so the Transcript and `E>x` cannot disagree on what
// a play cost.
func checkerPlayError(analysis *domain.PositionAnalysis, played string) (float64, bool) {
	normPlayed := engine.NormalizeMove(played)
	for i, m := range engine.ScoringCheckerMoves(analysis, nil, played) {
		if !strings.EqualFold(engine.NormalizeMove(m.Move), normPlayed) {
			continue
		}
		if i > 0 && m.EquityError != nil {
			return math.Abs(*m.EquityError), true
		}
		return 0, true
	}
	return 0, false
}

// bestPlay names what the analysis ranks first for the decision a Move
// records, with the same half-of-the-analysis rule as playError. A cube
// decision is ranked by engine.CubeActionError, the very figure error_mp is
// drawn from, never by the recorded bestCubeAction label: an imported label
// can contradict the equities it travels with, and "better: No Double" beside
// a double that cost nothing would be a lie. The cheaper of the two choices
// open to the player is best; when both cost the same to the millipoint,
// neither beats the one played. An analysis without any equity names none.
func bestPlay(analysis *domain.PositionAnalysis, moveType, cubeAction string) (checker, cube string) {
	if moveType != "cube" {
		if ca := analysis.CheckerAnalysis; ca != nil && len(ca.Moves) > 0 {
			checker = ca.Moves[0].Move
		}
		return checker, ""
	}
	dca := analysis.DoublingCubeAnalysis
	if dca == nil || !hasCubefulFigures(dca) {
		return "", ""
	}
	var choices [2]string
	played := engine.CanonicalCubeAction(cubeAction)
	switch played {
	case engine.CubeTake, engine.CubePass:
		choices = [2]string{engine.CubeTake, engine.CubePass}
	case engine.CubeDouble, engine.CubeNoDouble:
		choices = [2]string{engine.CubeDouble, engine.CubeNoDouble}
	default:
		return "", ""
	}
	costMP := func(action string) int64 {
		e, _ := engine.CubeActionError(dca, action)
		return int64(math.Round(math.Abs(e) * 1000))
	}
	best := played
	if a, b := costMP(choices[0]), costMP(choices[1]); a < b {
		best = choices[0]
	} else if b < a {
		best = choices[1]
	}
	return "", cubeActionLabel[best]
}

// hasCubefulFigures reports whether a cube analysis carries any cubeful
// equity or error: without one, every choice costs 0 and none is ranked.
func hasCubefulFigures(dca *domain.DoublingCubeAnalysis) bool {
	for _, v := range []float64{dca.CubefulNoDoubleEquity, dca.CubefulDoubleTakeEquity, dca.CubefulDoublePassEquity,
		dca.CubefulNoDoubleError, dca.CubefulDoubleTakeError, dca.CubefulDoublePassError} {
		if v != 0 {
			return true
		}
	}
	return false
}

// cubeActionLabel spells a canonical cube action in cube_action's vocabulary.
var cubeActionLabel = map[string]string{
	engine.CubeDouble:   "Double",
	engine.CubeNoDouble: "No Double",
	engine.CubeTake:     "Take",
	engine.CubePass:     "Pass",
}

// PlayScorer fills Move.ErrorMP, BestMove and BestCubeAction from the
// analysis blob read beside each Move, decoding a Position's blob once however
// many Moves reach it. A nil blob (no analysis) or an undecodable one leaves
// the Move unscored.
type PlayScorer map[int64]*domain.PositionAnalysis

// Score sets mv.ErrorMP and mv's best play from data, the stored analysis of
// mv's Position.
func (p PlayScorer) Score(mv *domain.Move, data []byte) {
	if len(data) == 0 || mv.PositionID == 0 {
		return
	}
	analysis, seen := p[mv.PositionID]
	if !seen {
		if a, err := engine.DecodeAnalysisFromStorage(data); err == nil {
			analysis = &a
		}
		p[mv.PositionID] = analysis
	}
	if analysis == nil {
		return
	}
	mv.BestMove, mv.BestCubeAction = bestPlay(analysis, mv.MoveType, mv.CubeAction)
	cost, ok := playError(analysis, mv.MoveType, mv.CheckerMove, mv.CubeAction)
	if !ok {
		return
	}
	errMP := int32(math.Round(cost * 1000))
	mv.ErrorMP = &errMP
}
