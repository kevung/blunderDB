package duel

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// How a Duel was won: the kind of its last game, or the match given up.
const (
	ResultSingle     = "single"
	ResultGammon     = "gammon"
	ResultBackgammon = "backgammon"
	ResultForfeit    = "forfeit"
)

// outcome reads who won a Duel that has ended, how, and for how many points,
// so that every client shows the same result. The winner is the Side ahead
// once the games are counted — for a single game, its winner — and the
// points are those it took; on a tie, the last game's winner. The kind is
// the last finished game's: a forfeit, a pass a single, otherwise — a
// resignation too — the points over the cube the game ended on. Nothing
// finished: Winner -1.
func outcome(games []transcript.GameInfo, actions []transcript.Action, infos []transcript.ActionInfo) (winner int, result string, points int) {
	var won [2]int
	var last *transcript.GameInfo
	for i := range games {
		g := &games[i]
		if !g.Finished || (g.Winner != domain.Black && g.Winner != domain.White) {
			continue
		}
		won[g.Winner] += g.PointsWon
		last = g
	}
	if last == nil {
		return -1, "", 0
	}
	switch {
	case won[0] > won[1]:
		winner = domain.Black
	case won[1] > won[0]:
		winner = domain.White
	default:
		winner = last.Winner
	}
	return winner, lastGameResult(last, actions, infos), won[winner]
}

func lastGameResult(g *transcript.GameInfo, actions []transcript.Action, infos []transcript.ActionInfo) string {
	if g.Last < 0 || g.Last >= len(actions) {
		return ResultSingle
	}
	switch a := actions[g.Last]; a.Kind {
	case transcript.KindForfeit:
		return ResultForfeit
	case transcript.KindResign:
		// The points the Arbiter scored, not the level asked: under the Jacoby
		// rule a gammon resigned is a single, as one played out.
		if g.Last < len(infos) {
			return resultOfLevel(g.PointsWon / (1 << infos[g.Last].Before.Cube.Value))
		}
		return resultOfLevel(a.Level)
	case transcript.KindPass:
		return ResultSingle
	}
	for i := min(g.Last, len(infos)-1); i >= g.First && i >= 0; i-- {
		if !infos[i].HasPosition {
			continue
		}
		return resultOfLevel(g.PointsWon / (1 << infos[i].Before.Cube.Value))
	}
	return ResultSingle
}

func resultOfLevel(level int) string {
	switch {
	case level >= 3:
		return ResultBackgammon
	case level == 2:
		return ResultGammon
	}
	return ResultSingle
}
