package duel

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// TestOutcome: the winner is a Side (0 player 1, 1 player 2), the kind is the
// last game's, read from its last Action or the cube it ended on.
func TestOutcome(t *testing.T) {
	cube := func(exp int) transcript.ActionInfo {
		return transcript.ActionInfo{HasPosition: true, Before: domain.Position{Cube: domain.Cube{Owner: domain.None, Value: exp}}}
	}
	checker := transcript.Action{Kind: transcript.KindChecker}
	game := func(winner, points int) transcript.GameInfo {
		return transcript.GameInfo{Winner: winner, PointsWon: points, Finished: true, First: 0, Last: 1}
	}
	for _, tc := range []struct {
		name    string
		games   []transcript.GameInfo
		actions []transcript.Action
		infos   []transcript.ActionInfo
		winner  int
		result  string
		points  int
	}{
		{"player 1 gammons at a cube of 2", []transcript.GameInfo{game(domain.Black, 4)}, []transcript.Action{checker, checker}, []transcript.ActionInfo{cube(1), cube(1)}, domain.Black, ResultGammon, 4},
		{"player 2 backgammons", []transcript.GameInfo{game(domain.White, 3)}, []transcript.Action{checker, checker}, []transcript.ActionInfo{cube(0), cube(0)}, domain.White, ResultBackgammon, 3},
		{"a pass is a single", []transcript.GameInfo{game(domain.White, 2)}, []transcript.Action{checker, {Kind: transcript.KindPass}}, []transcript.ActionInfo{cube(1), cube(1)}, domain.White, ResultSingle, 2},
		{"a resignation at its level", []transcript.GameInfo{game(domain.Black, 2)}, []transcript.Action{checker, {Kind: transcript.KindResign, Level: 2}}, []transcript.ActionInfo{cube(0), {}}, domain.Black, ResultGammon, 2},
		{"a forfeit is no single", []transcript.GameInfo{game(domain.White, 5)}, []transcript.Action{checker, {Kind: transcript.KindForfeit}}, []transcript.ActionInfo{cube(0), cube(0)}, domain.White, ResultForfeit, 5},
		{"a match: the Side ahead", []transcript.GameInfo{
			{Winner: domain.Black, PointsWon: 4, Finished: true, First: 0, Last: 0},
			{Winner: domain.White, PointsWon: 1, Finished: true, First: 1, Last: 1},
		}, []transcript.Action{checker, checker}, []transcript.ActionInfo{cube(1), cube(0)}, domain.Black, ResultSingle, 4},
	} {
		w, r, p := outcome(tc.games, tc.actions, tc.infos)
		if w != tc.winner || r != tc.result || p != tc.points {
			t.Errorf("%s: outcome = %d %q %d, want %d %q %d", tc.name, w, r, p, tc.winner, tc.result, tc.points)
		}
	}
	if w, r, p := outcome([]transcript.GameInfo{{Winner: -1}}, nil, nil); w != -1 || r != "" || p != 0 {
		t.Errorf("nothing finished: outcome = %d %q %d", w, r, p)
	}
}
