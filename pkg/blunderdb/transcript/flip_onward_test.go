package transcript

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// tournamentMatch is a real match of seven games without an Inconsistency.
func tournamentMatch(t *testing.T) Document {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "test.mat"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := FromMAT(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if Replay(doc, 0).Inconsistent() {
		t.Fatal("the match has an inconsistency of its own")
	}
	return doc
}

func onward() Gesture { return Gesture{Kind: GestureFlipOnward} }

// flipGames are the games of tournamentMatch that end each way a game ends there — by a
// pass, a resignation, a checker borne off — and the last one: every gesture replays the
// whole match, and the other games repeat these.
var flipGames = []int{0, 1, 5, 6}

// gameBounds is the first and the last Action of game gi.
func gameBounds(doc Document, gi int) (first, last int) {
	g := Replay(doc, 0).Games[gi]
	return g.First, g.Last
}

// TestForgottenRollIsRepairedByOneFlip is the case the gesture exists for: a turn left out
// puts every later one on the wrong side; once it is inserted, one flip gives them back.
// Where the game ends by a checker borne off, the wrong side's last play ends nothing and
// the next game reads as this one going on: the flip must stop where the game ends once
// corrected, not where the wrong sides made it end.
func TestForgottenRollIsRepairedByOneFlip(t *testing.T) {
	t.Parallel()
	for _, game := range flipGames {
		whole := tournamentMatch(t)
		first, last := gameBounds(whole, game)
		at := first + (last-first)/2
		for whole.Actions[at].Kind != KindChecker {
			at++
		}
		// What was typed without it: the same rolls and plays, each by the other side.
		typed := whole.clone()
		for i := at + 1; i <= last; i++ {
			flipAction(&typed.Actions[i], false)
		}
		e := NewEditor(typed)
		play(t, e, Gesture{Kind: GestureCursorTo, At: at + 1})
		before := e.Doc.clone()
		ann := session(t, e, onward())
		if !reflect.DeepEqual(normActions(e.Doc.Actions), normActions(whole.Actions)) {
			t.Fatalf("game %d: the flip does not give the match back\n%s\n%s", game, dumpActions(e.Doc.Actions), dumpActions(whole.Actions))
		}
		if ann.Inconsistent() || ann.Cursor != at+1 {
			t.Errorf("game %d: inconsistent %v, cursor %d, want %d", game, ann.Inconsistent(), ann.Cursor, at+1)
		}
		if !e.Undo() || !sameDoc(e.Doc, before) {
			t.Errorf("game %d: one undo does not give the draft back", game)
		}
	}
}

// TestFlipOnwardStopsAtTheGame holds its range, and what it leaves alone: the Actions
// before the Cursor, the next games, the Repères, the Propositions.
func TestFlipOnwardStopsAtTheGame(t *testing.T) {
	t.Parallel()
	doc := tournamentMatch(t)
	for i := range doc.Actions {
		tick := int64(i) * 1000
		doc.Actions[i].TickMS = &tick
		if i%3 == 0 {
			doc.Actions[i].Assist = &Assist{State: AssistCheck}
		}
		if i%5 == 0 {
			doc.Actions[i].Accepted = AcceptedBulk
		}
	}
	was := Replay(doc, 0)
	if len(was.Games) < 3 {
		t.Fatal("the match is too short")
	}
	first, last := gameBounds(doc, 1)
	for _, at := range []int{first, first + 3, last} {
		e := NewEditor(doc.clone())
		e.SeekCursor(at)
		play(t, e, onward())
		for i, a := range e.Doc.Actions {
			b, want := doc.Actions[i], doc.Actions[i].Side
			if i >= at && i <= last {
				want = opponent(want)
			}
			if a.Side != want {
				t.Fatalf("from %d: action %d is player %d's", at, i, a.Side+1)
			}
			if a.Kind != b.Kind || *a.TickMS != *b.TickMS || !reflect.DeepEqual(a.Assist, b.Assist) || a.Accepted != b.Accepted || !sameRoll(a.Dice, b.Dice) {
				t.Fatalf("from %d: action %d is %+v, was %+v", at, i, a, b)
			}
		}
		ann := Replay(e.Doc, 0)
		if len(ann.Games) != len(was.Games) {
			t.Errorf("from %d: %d games, want %d", at, len(ann.Games), len(was.Games))
		}
	}
}

// TestWholeGameFlippedIsItsMirror: from its first play, a game flipped is the same game with
// the players exchanged, opening roll included, won by the other for as many points.
func TestWholeGameFlippedIsItsMirror(t *testing.T) {
	doc := tournamentMatch(t)
	was := Replay(doc, 0)
	e := NewEditor(doc)
	e.SeekCursor(was.Games[0].First)
	play(t, e, onward())
	ann := Replay(e.Doc, 0)
	g, h := was.Games[0], ann.Games[0]
	if h.Winner != opponent(g.Winner) || h.PointsWon != g.PointsWon || h.Last != g.Last {
		t.Errorf("the game is %+v, was %+v", h, g)
	}
	for i := g.First; i <= g.Last; i++ {
		if len(ann.Actions[i].Inconsistencies) > 0 {
			t.Errorf("action %d: %v", i, ann.Actions[i].Inconsistencies)
		}
		if ann.Actions[i].After != mirrorBoard(was.Actions[i].After) {
			t.Fatalf("the board after %d is not the mirror", i)
		}
	}
	if s := ann.Games[1].InitialScore; s[h.Winner] != g.PointsWon || s[g.Winner] != 0 {
		t.Errorf("the next game starts at %v", s)
	}
}

// TestFlipOnwardKeepsTheNextGame: a game won by the last checker borne off is won by nobody
// once its end is the other camp's, and the next one must not be read as its continuation.
func TestFlipOnwardKeepsTheNextGame(t *testing.T) {
	doc := tournamentMatch(t)
	was := Replay(doc, 0)
	found := false
	for gi, g := range was.Games[:len(was.Games)-1] {
		if doc.Actions[g.Last].Kind != KindChecker {
			continue
		}
		found = true
		e := NewEditor(doc.clone())
		e.SeekCursor(g.Last - 2)
		play(t, e, onward())
		ann := Replay(e.Doc, 0)
		if next := g.Last + 1; !ann.Actions[next].OpensGame || len(ann.Games) != len(was.Games) {
			t.Fatalf("the game after %d is swallowed", g.Last)
		}
		want := g.InitialScore
		want[opponent(g.Winner)] += g.PointsWon
		if got := ann.Games[gi+1].InitialScore; got != want {
			t.Errorf("the next game starts at %v, want %v", got, want)
		}
	}
	if !found {
		t.Fatal("no game ends by a checker borne off")
	}
}

// TestFlipOnwardTakesTheCubeAlong: an answer follows its double, and a pass or a resignation
// gives the game to the other player.
func TestFlipOnwardTakesTheCubeAlong(t *testing.T) {
	for name, end := range map[string][]Gesture{
		"taken, then resigned": {{Kind: GestureDouble}, {Kind: GestureTake}, {Kind: GestureResign, Level: 2}},
		"passed":               {{Kind: GestureDouble}, {Kind: GesturePass}},
		"forfeited":            {{Kind: GestureForfeit}},
	} {
		e := NewEditor(typedMatch(t, 7))
		play(t, e, end...)
		was := Replay(e.Doc, 0)
		e.SeekCursor(1)
		play(t, e, onward())
		ann := Replay(e.Doc, 0)
		if ann.Games[0].Winner != opponent(was.Games[0].Winner) || ann.Games[0].PointsWon != was.Games[0].PointsWon {
			t.Errorf("%s: %+v, was %+v", name, ann.Games[0], was.Games[0])
		}
		for i := range ann.Actions {
			if hasInconsistency(ann.Actions[i], ImpossibleCube) {
				t.Errorf("%s: action %d: %v", name, i, ann.Actions[i].Inconsistencies)
			}
		}
	}
}

// TestFlipOnwardMarksAndKeeps: a play the other camp could not make and a dance it would not
// have danced are kept as they are, marked by the Replay.
func TestFlipOnwardMarksAndKeeps(t *testing.T) {
	e := NewEditor(typedMatch(t, 7))
	n := len(e.Doc.Actions)
	e.SeekCursor(2)
	ann := session(t, e, onward())
	if len(e.Doc.Actions) != n || !ann.Inconsistent() || ann.Cursor != 2 {
		t.Errorf("%d actions, inconsistent %v, cursor %d", len(e.Doc.Actions), ann.Inconsistent(), ann.Cursor)
	}
	if _, err := Apply(New(7), onward()); err == nil {
		t.Error("nothing to flip on an empty draft")
	}
}

// TestFlipOnwardTwiceIsIdentity: the second flip undoes the first, the score the first
// declared on the next game included, from anywhere in any game.
func TestFlipOnwardTwiceIsIdentity(t *testing.T) {
	t.Parallel()
	whole := tournamentMatch(t)
	games := Replay(whole, 0).Games
	for _, gi := range flipGames {
		g := games[gi]
		for _, at := range []int{g.First, (g.First + g.Last) / 2, g.Last} {
			e := NewEditor(whole.clone())
			e.SeekCursor(at)
			play(t, e, onward(), onward())
			if !reflect.DeepEqual(normActions(e.Doc.Actions), normActions(whole.Actions)) {
				t.Errorf("game %d from %d: twice is not the match\n%s\n%s", gi+1, at, dumpActions(e.Doc.Actions), dumpActions(whole.Actions))
			}
		}
	}
}

// TestDoubledRollIsRepairedByDeleteAndFlip: a roll typed twice puts every later turn of its
// game on the wrong side; deleting the copy and flipping from there gives the match back,
// from the game's first play as from its last ones, where the end is at stake.
func TestDoubledRollIsRepairedByDeleteAndFlip(t *testing.T) {
	t.Parallel()
	whole := tournamentMatch(t)
	games := Replay(whole, 0).Games
	for _, gi := range flipGames {
		g := games[gi]
		for at := g.First; at < g.Last; at++ {
			if whole.Actions[at].Kind != KindChecker || at != g.First && at < g.Last-4 {
				continue
			}
			typed := whole.clone()
			copied := typed.Actions[at].clone()
			flipAction(&copied, false)
			copied.Score = nil
			typed.Actions = append(typed.Actions[:at+1], append([]Action{copied}, typed.Actions[at+1:]...)...)
			for i := at + 2; i <= g.Last+1; i++ {
				flipAction(&typed.Actions[i], false)
			}
			e := NewEditor(typed)
			play(t, e, Gesture{Kind: GestureCursorTo, At: at + 1}, Gesture{Kind: GestureDelete}, Gesture{Kind: GestureCursorTo, At: at + 1}, onward())
			if !reflect.DeepEqual(normActions(e.Doc.Actions), normActions(whole.Actions)) {
				t.Fatalf("game %d, copy after %d: the match is not given back\n%s", gi+1, at, dumpActions(e.Doc.Actions))
			}
		}
	}
}
