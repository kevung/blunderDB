package transcription

import (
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
func closedWith(t *testing.T, doc transcript.Document, c grebe.Probs, rolled bool) ([]transcript.Action, transcript.GameInfo) {
	t.Helper()
	seen := 0.1
	if rolled {
		seen = 0.9
	}
	p := &proposer{doc: doc, at: len(doc.Actions), until: -1, rolled: -1,
		events:     []assist.Event{{T0: 900_000, T1: 900_100}, {T0: 1_000_000, T1: 1_000_100}},
		chances:    func(domain.Position, int) (grebe.Probs, bool) { return c, true },
		rollChance: func(int) float64 { return seen }}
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
		rolled bool
		probs  grebe.Probs
		want   []end
		winner int
		points int
	}{
		// Ahead with the cube in the middle: the usual double and pass.
		{"ahead", [2]int{0, 0}, false, false, ahead, []end{{transcript.KindDouble, 0, 0}, {transcript.KindPass, 1, 0}}, 0, 1},
		// Even, the side to play is not behind: the usual way.
		{"even", [2]int{0, 0}, false, false, even, []end{{transcript.KindDouble, 0, 0}, {transcript.KindPass, 1, 0}}, 0, 1},
		{"just behind", [2]int{0, 0}, false, false, justBehind, []end{{transcript.KindResign, 0, 1}}, 1, 1},
		// Behind, the side to play gave up: one never doubles after rolling, nor while behind.
		{"behind", [2]int{0, 0}, false, false, behind, []end{{transcript.KindResign, 0, 1}}, 1, 1},
		{"behind, gammon", [2]int{0, 0}, false, false, behindGammon, []end{{transcript.KindResign, 0, 2}}, 1, 2},
		{"behind, backgammon", [2]int{0, 0}, false, false, behindBackgammon, []end{{transcript.KindResign, 0, 3}}, 1, 3},
		// The cube is White's: Black may not double, White gave up at the level the board says.
		{"ahead, cube theirs", [2]int{0, 0}, true, false, aheadGammon, []end{{transcript.KindResign, 1, 2}}, 0, 4},
		{"behind, cube theirs", [2]int{0, 0}, true, false, behind, []end{{transcript.KindResign, 0, 1}}, 1, 2},
		// Nobody doubles in the Crawford game.
		{"ahead, Crawford", [2]int{6, 2}, false, false, aheadGammon, []end{{transcript.KindResign, 1, 2}}, 0, 2},
		{"behind, Crawford", [2]int{6, 2}, false, false, behindGammon, []end{{transcript.KindResign, 0, 2}}, 1, 2},
		// After a roll nobody may double: ahead, the other gave up; behind, the roller.
		{"ahead, rolled", [2]int{0, 0}, false, true, aheadGammon, []end{{transcript.KindResign, 1, 2}}, 0, 2},
		{"behind, rolled", [2]int{0, 0}, false, true, behind, []end{{transcript.KindResign, 0, 1}}, 1, 1},
		// A gammon given up at 5-5 in a match to 7 ends the match.
		{"behind, last game", [2]int{5, 5}, false, false, behindGammon, []end{{transcript.KindResign, 0, 2}}, 1, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, game := closedWith(t, unfinished(t, c.score, c.taken), c.probs, c.rolled)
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
	got := gameEndings(domain.White, grebe.Probs{}, false, false)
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
}
