package transcription

import (
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/grebe"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// unfinished is a game of four plays, Black to play, at score in a match to 7;
// taken puts White's take of Black's double before the third play.
func unfinished(t *testing.T, score [2]int, taken bool) transcript.Document {
	t.Helper()
	doc, _ := filmedRollsOf(t, 4)
	doc.Actions[0].Score = &score
	if taken {
		cube := []transcript.Action{{Side: domain.Black, Kind: transcript.KindDouble}, {Side: domain.White, Kind: transcript.KindTake}}
		doc.Actions = append(doc.Actions[:2], append(cube, doc.Actions[2:]...)...)
	}
	return doc
}

// closedWith is what closeGame proposes when the board is set up again after doc,
// Black to play having chances c, and the game as the replay then sees it.
func closedWith(t *testing.T, doc transcript.Document, c grebe.Probs) ([]transcript.Action, transcript.GameInfo) {
	t.Helper()
	p := &proposer{doc: doc, at: len(doc.Actions), until: -1,
		events:  []assist.Event{{T0: 900_000, T1: 900_100}, {T0: 1_000_000, T1: 1_000_100}},
		chances: func(domain.Position, int) (grebe.Probs, bool) { return c, true }}
	ann := p.replay(1)
	if ann.Next.Side != domain.Black {
		t.Fatalf("side to play %d", ann.Next.Side)
	}
	var b AssistBatch
	closed := p.closeGame(1, ann, &b)
	for _, a := range b.Actions {
		if a.Assist == nil || a.Assist.State != transcript.AssistUncertain || a.Assist.Reason != AssistReasonGameEnd {
			t.Errorf("%+v is not an uncertain end of game", a)
		}
	}
	return b.Actions, closed.Games[0]
}

func TestCloseGame_EndsAsTheBoardSays(t *testing.T) {
	t.Parallel()
	ahead := grebe.Probs{0.8, 0.1, 0, 0.02, 0}
	aheadGammon := grebe.Probs{0.95, 0.7, 0.1, 0, 0}
	behind := grebe.Probs{0.1, 0, 0, 0.3, 0}
	behindGammon := grebe.Probs{0.02, 0, 0, 0.8, 0.1}
	behindBackgammon := grebe.Probs{0, 0, 0, 1, 0.9}
	even := grebe.Probs{0.5, 0.1, 0, 0.1, 0}
	justBehind := grebe.Probs{0.45, 0.1, 0, 0.1, 0}
	type end struct {
		kind  transcript.Kind
		side  int
		level int
	}
	for _, c := range []struct {
		name   string
		score  [2]int
		taken  bool
		probs  grebe.Probs
		want   []end
		winner int
		points int
	}{
		// Ahead with the cube in the middle: the usual double and pass.
		{"ahead", [2]int{0, 0}, false, ahead, []end{{transcript.KindDouble, 0, 0}, {transcript.KindPass, 1, 0}}, 0, 1},
		// Even, the side to play is not behind: the usual way.
		{"even", [2]int{0, 0}, false, even, []end{{transcript.KindDouble, 0, 0}, {transcript.KindPass, 1, 0}}, 0, 1},
		{"just behind", [2]int{0, 0}, false, justBehind, []end{{transcript.KindResign, 0, 1}}, 1, 1},
		// Behind, the side to play gave up: one never doubles while behind.
		{"behind", [2]int{0, 0}, false, behind, []end{{transcript.KindResign, 0, 1}}, 1, 1},
		{"behind, gammon", [2]int{0, 0}, false, behindGammon, []end{{transcript.KindResign, 0, 2}}, 1, 2},
		{"behind, backgammon", [2]int{0, 0}, false, behindBackgammon, []end{{transcript.KindResign, 0, 3}}, 1, 3},
		// Ahead for a gammon, still the usual double and pass: the players filmed do so.
		{"ahead, gammon", [2]int{0, 0}, false, aheadGammon, []end{{transcript.KindDouble, 0, 0}, {transcript.KindPass, 1, 0}}, 0, 1},
		// The cube is White's: Black may not double, White gave up at the level the board says.
		{"ahead, cube theirs", [2]int{0, 0}, true, aheadGammon, []end{{transcript.KindResign, 1, 2}}, 0, 4},
		{"behind, cube theirs", [2]int{0, 0}, true, behind, []end{{transcript.KindResign, 0, 1}}, 1, 2},
		// Nobody doubles in the Crawford game.
		{"ahead, Crawford", [2]int{6, 2}, false, aheadGammon, []end{{transcript.KindResign, 1, 2}}, 0, 2},
		{"behind, Crawford", [2]int{6, 2}, false, behindGammon, []end{{transcript.KindResign, 0, 2}}, 1, 2},
		// A gammon given up at 5-5 in a match to 7 ends the match.
		{"behind, last game", [2]int{5, 5}, false, behindGammon, []end{{transcript.KindResign, 0, 2}}, 1, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, game := closedWith(t, unfinished(t, c.score, c.taken), c.probs)
			if len(got) != len(c.want) {
				t.Fatalf("proposed %+v, want %+v", got, c.want)
			}
			for i, w := range c.want {
				if got[i].Kind != w.kind || got[i].Side != w.side || got[i].Level != w.level {
					t.Errorf("action %d: %+v, want %+v", i, got[i], w)
				}
			}
			if !game.Finished || game.Winner != c.winner || game.PointsWon != c.points {
				t.Errorf("game: winner %d, %d points, finished %v; want %d, %d", game.Winner, game.PointsWon, game.Finished, c.winner, c.points)
			}
		})
	}
}

// Without the engine's word the usual double and pass stand.
func TestGameEndings_WithoutChances(t *testing.T) {
	t.Parallel()
	got := gameEndings(domain.White, grebe.Probs{}, false)
	if len(got) != 2 || got[0][0].Kind != transcript.KindDouble || got[0][0].Side != domain.White || got[1][0].Kind != transcript.KindResign || got[1][0].Level != 1 {
		t.Errorf("%+v", got)
	}
}

// The chances are read on the board, for the side asked: Black, one checker left
// to bear off, wins a backgammon against fifteen White checkers in his home board.
func TestGameChances_ReadTheBoardForEitherSide(t *testing.T) {
	t.Parallel()
	var pos domain.Position
	pos.Board.Points[1] = domain.Point{Checkers: 1, Color: domain.Black}
	pos.Board.Points[3] = domain.Point{Checkers: 15, Color: domain.White}
	pos.Board.Bearoff[domain.Black] = 14
	pos.Score = [2]int{3, 1}
	black, ok := gameChances(pos, domain.Black)
	if !ok || black[chanceWin] < 0.99 || resignLevel(black[chanceWinGammon], black[chanceWinBackgammon]) != 3 {
		t.Errorf("Black on roll: %v, %v", black, ok)
	}
	white, ok := gameChances(pos, domain.White)
	if !ok || white[chanceWin] > 0.01 || resignLevel(white[chanceLoseGammon], white[chanceLoseBackgammon]) != 3 {
		t.Errorf("White on roll: %v, %v", white, ok)
	}
}

// The video stops in the middle of a game: it is closed as at a new game, uncertain.
func TestAssist_ClosesTheGameTheVideoStopsIn(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6)
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
	got := st.Annotated
	if len(got.Games) != 1 || !got.Games[0].Finished {
		t.Fatalf("games: %+v", got.Games)
	}
	// The last roll only closes the picture of the play before it.
	actions, seen := got.Document.Actions, len(doc.Actions)-1
	sameFacts(t, played(actions), doc.Actions[:seen])
	if len(actions) == seen {
		t.Fatal("the game is not closed")
	}
	for _, a := range actions[seen:] {
		if a.Assist == nil || a.Assist.State != transcript.AssistUncertain || a.Assist.Reason != AssistReasonGameEnd {
			t.Errorf("%+v is not an uncertain end of game", a)
		}
	}
	// Winner and level are those of the last board.
	before := transcript.Replay(transcript.Document{Header: doc.Header, Actions: doc.Actions[:seen]}, 0)
	side := before.Next.Side
	c, ok := gameChances(before.Next.Position, side)
	if !ok {
		t.Fatal("no chances")
	}
	winner, level := side, resignLevel(c[chanceWinGammon], c[chanceWinBackgammon])
	if c[chanceWin] < behind {
		winner, level = 1-side, resignLevel(c[chanceLoseGammon], c[chanceLoseBackgammon])
	} else if actions[seen].Kind == transcript.KindDouble {
		level = 1
	}
	if g := got.Games[0]; g.Winner != winner || g.PointsWon != level {
		t.Errorf("won by %d for %d points, the board says %d for %d", g.Winner, g.PointsWon, winner, level)
	}
}

// A video still being read stops nowhere: the game its trace ends in stays open.
func TestAssist_LeavesTheGameOpenWhileTheVideoGoesOn(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6)
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true, Open: true})
	got := st.Annotated
	if len(got.Games) != 1 || got.Games[0].Finished {
		t.Fatalf("games: %+v", got.Games)
	}
	for _, a := range got.Document.Actions {
		if a.Assist != nil && a.Assist.Reason == AssistReasonGameEnd {
			t.Errorf("%+v closes the game", a)
		}
	}
	sameFacts(t, played(got.Document.Actions), doc.Actions[:len(doc.Actions)-1])
}

// At money play the cube is always free to turn, and a gammon given up is worth two.
func TestCloseGame_MoneyGame(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		probs  grebe.Probs
		want   []transcript.Kind
		winner int
		points int
	}{
		{"ahead", grebe.Probs{0.8, 0.1, 0, 0.02, 0}, []transcript.Kind{transcript.KindDouble, transcript.KindPass}, 0, 1},
		{"behind, gammon", grebe.Probs{0.02, 0, 0, 0.8, 0.1}, []transcript.Kind{transcript.KindResign}, 1, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			doc, _ := filmedRollsOf(t, 4)
			doc.Header.MatchLength = 0
			got, game := closedWith(t, doc, c.probs)
			kinds := make([]transcript.Kind, len(got))
			for i, a := range got {
				kinds[i] = a.Kind
			}
			if !slices.Equal(kinds, c.want) {
				t.Errorf("proposed %v, want %v", kinds, c.want)
			}
			if !game.Finished || game.Winner != c.winner || game.PointsWon != c.points {
				t.Errorf("game: winner %d, %d points; want %d, %d", game.Winner, game.PointsWon, c.winner, c.points)
			}
		})
	}
}

// The user doubled after the last play the assistant proposed, and the video stops
// there: the double is his, and the end proposed is the other's pass.
func TestAssist_ClosesTheVideoOnTheUsersDouble(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6)
	seen := len(doc.Actions) - 1
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
	st = play(t, svc, "", st, []transcript.Gesture{
		{Kind: transcript.GestureCursorTo, At: seen - 1}, {Kind: transcript.GestureInsertAfter}, {Kind: transcript.GestureDouble}})
	st, _ = assisted(t, svc, st, AssistRequest{At: 1, Trace: trace, NoPrior: true})
	got := st.Annotated.Document.Actions
	if len(got) != seen+2 {
		t.Fatalf("%d actions, want %d: %+v", len(got), seen+2, got)
	}
	double, end := got[seen], got[seen+1]
	if double.Kind != transcript.KindDouble || double.Assist != nil {
		t.Errorf("the user's double became %+v", double)
	}
	if end.Kind != transcript.KindPass || end.Side != 1-double.Side || end.Assist == nil || end.Assist.Reason != AssistReasonGameEnd {
		t.Errorf("end %+v, want the other's uncertain pass", end)
	}
	if g := st.Annotated.Games[0]; !g.Finished || g.Winner != double.Side || g.PointsWon != 1 {
		t.Errorf("game %+v", g)
	}
}

// The cube value typed on the end the assistant supposed survives decoding the video
// again: its doubles are neither removed nor written twice, and no other end is added.
func TestAssist_KeepsTheCubeValueTyped(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6)
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
	end := len(st.Annotated.Document.Actions) - 1
	st = play(t, svc, "", st, []transcript.Gesture{{Kind: transcript.GestureCubeValue, At: end, Cube: 4}})
	typed := st.Annotated.Document.Actions
	level := max(typed[len(typed)-1].Level, 1)
	st, _ = assisted(t, svc, st, AssistRequest{At: 1, Trace: trace, NoPrior: true})
	got := st.Annotated.Document.Actions
	pairs := 0
	for _, a := range got {
		if a.Assist != nil && a.Assist.Reason == transcript.AssistReasonCubeValue {
			pairs++
		}
	}
	if len(got) != len(typed) || pairs != 4 {
		t.Fatalf("%d actions, %d for the cube; want %d and 4", len(got), pairs, len(typed))
	}
	if g := st.Annotated.Games[0]; !g.Finished || g.PointsWon != 4*level {
		t.Errorf("game %+v, want %d points", g, 4*level)
	}
}
