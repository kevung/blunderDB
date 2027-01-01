package transcript

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func resignsAfter(at, level int) Gesture {
	return Gesture{Kind: GestureResignAfterRoll, At: at, Level: level}
}

// twoGames is a first game of plays with a double and its take inside, ended by a
// resignation, then a second game of three plays. Every roll is placed in the video, a
// second apart.
func twoGames(t *testing.T) (doc Document, second int) {
	t.Helper()
	doc = turned(t, New(7), "xxxDxx")
	doc.Actions = append(doc.Actions, Action{Side: Replay(doc, 0).Next.Side, Kind: KindResign, Level: 1})
	second = len(doc.Actions)
	doc = turned(t, doc, "xxx")
	for i := range doc.Actions {
		if doc.Actions[i].HasRoll() {
			doc.Actions[i].RollTickMS = tickOf(int64(i+1) * 1000)
		}
	}
	ann := Replay(doc, 0)
	if ann.Inconsistent() || len(ann.Games) != 2 || ann.Games[1].First != second {
		t.Fatalf("not two clean games: %s", dump(doc))
	}
	return atEnd(doc), second
}

// TestResignAfterRollEndsItsGame: the roll stays without its play, the side that rolled
// resigns right after it at the level given, everything else of that game goes, the
// next game is untouched and starts from the new score; one undo gives it all back.
func TestResignAfterRollEndsItsGame(t *testing.T) {
	for _, at := range []int{1, 2, 5} {
		for level := 1; level <= 3; level++ {
			doc, second := twoGames(t)
			e := NewEditor(doc)
			was := e.Doc.clone()
			roll := was.Actions[at]
			ann := session(t, e, resignsAfter(at, level))

			got := e.Doc.Actions
			if !reflect.DeepEqual(got[:at], was.Actions[:at]) {
				t.Errorf("at %d: what came before changed", at)
			}
			want := Action{Side: roll.Side, Kind: KindUnrecorded, Dice: roll.Dice, RollTickMS: roll.RollTickMS}
			if !reflect.DeepEqual(got[at], want) {
				t.Errorf("at %d: the roll is %+v, want %+v", at, got[at], want)
			}
			if r := got[at+1]; r.Kind != KindResign || r.Side != roll.Side || r.Level != level || r.Assist != nil {
				t.Errorf("at %d: the resignation is %+v", at, r)
			}
			if !reflect.DeepEqual(got[at+2:], was.Actions[second:]) {
				t.Errorf("at %d: the next game changed: %s", at, dumpActions(got[at+2:]))
			}
			if ann.Inconsistent() || len(ann.Games) != 2 {
				t.Fatalf("at %d: %d games, inconsistent %v: %s", at, len(ann.Games), ann.Inconsistent(), dump(e.Doc))
			}
			g := ann.Games[0]
			cube := 1
			if at == 5 {
				cube = 2 // the double and its take come before that roll
			}
			if g.Winner != opponent(roll.Side) || g.PointsWon != level*cube || g.Last != at+1 {
				t.Errorf("at %d level %d: game %+v", at, level, g)
			}
			if s := ann.Games[1].InitialScore; s[opponent(roll.Side)] != level*cube || s[roll.Side] != 0 {
				t.Errorf("at %d level %d: the next game starts at %v", at, level, s)
			}
			if !e.Undo() || !reflect.DeepEqual(e.Doc, was) {
				t.Errorf("at %d: undo gives %s, want %s", at, dump(e.Doc), dump(was))
			}
		}
	}
}

// TestResignAfterRollInTheLastGame: nothing follows the resignation.
func TestResignAfterRollInTheLastGame(t *testing.T) {
	doc, second := twoGames(t)
	e := NewEditor(doc)
	ann := session(t, e, resignsAfter(second+1, 2))
	if len(e.Doc.Actions) != second+3 || e.Doc.Actions[second+2].Kind != KindResign {
		t.Fatalf("%s", dump(e.Doc))
	}
	if ann.Inconsistent() || !ann.Games[1].Finished {
		t.Errorf("the last game is not ended: %+v", ann.Games[1])
	}
}

// TestResignAfterRollIsTheUsers: on a Proposition, the roll and the resignation become
// facts of the user, so that decoding again stops at that roll; the Propositions after
// it in its game go with the rest.
func TestResignAfterRollIsTheUsers(t *testing.T) {
	doc, second := twoGames(t)
	for i := range doc.Actions {
		doc.Actions[i].Assist = &Assist{State: AssistSure}
	}
	e := NewEditor(doc)
	session(t, e, resignsAfter(2, 1))
	for i, a := range e.Doc.Actions[:4] {
		if i >= 2 && (a.Assist != nil || a.Accepted != "") {
			t.Errorf("action %d is still a Proposition: %+v", i, a)
		}
	}
	if n := len(e.Doc.Actions); n != 4+len(doc.Actions)-second {
		t.Errorf("%d actions: %s", n, dump(e.Doc))
	}
}

// TestResignAfterRollIsPlacedNotTimed: the resignation gets the instant between its roll
// and the next Action, as any resignation typed without one; an instant the gesture
// carries is not its own.
func TestResignAfterRollIsPlacedNotTimed(t *testing.T) {
	doc, second := twoGames(t)
	e := NewEditor(doc)
	g := resignsAfter(2, 1)
	g.HasTick, g.TickMS = true, 99999
	session(t, e, g)
	r := e.Doc.Actions[3]
	lo, hi := *doc.Actions[2].RollTickMS, *doc.Actions[second].RollTickMS
	if r.TickMS != nil || r.RollTickMS == nil || *r.RollTickMS <= lo || *r.RollTickMS >= hi {
		t.Errorf("the resignation is placed at %v/%v, want strictly inside (%d, %d)", r.RollTickMS, r.TickMS, lo, hi)
	}
}

// TestResignAfterRollNeedsARoll refuses a slot that is no roll, and one outside the
// document, leaving it as it was.
func TestResignAfterRollNeedsARoll(t *testing.T) {
	doc, second := twoGames(t)
	for _, at := range []int{-1, 3, 4, second - 1, len(doc.Actions)} {
		if doc.Actions[min(max(at, 0), len(doc.Actions)-1)].HasRoll() && at >= 0 && at < len(doc.Actions) {
			t.Fatalf("slot %d is a roll", at)
		}
		got, err := Apply(doc, resignsAfter(at, 1))
		var bad *BadGesture
		if !errors.As(err, &bad) {
			t.Errorf("at %d: err %v, want a BadGesture", at, err)
		}
		if !slices.EqualFunc(got.Actions, doc.Actions, func(a, b Action) bool { return reflect.DeepEqual(a, b) }) {
			t.Errorf("at %d: the document changed", at)
		}
	}
}

// TestResignAfterRollEndsAGameOnlyAScoreKeptApart: a game left unfinished is kept apart
// from the next one by the score declared there, the score it started at. Ended now, it
// gives its points, and that declaration would contradict them: it goes.
func TestResignAfterRollEndsAGameOnlyAScoreKeptApart(t *testing.T) {
	doc, second := twoGames(t)
	doc.Actions = slices.Delete(doc.Actions, second-1, second)
	second--
	doc.Actions[second].Score = &[2]int{0, 0}
	if ann := Replay(doc, 0); ann.Games[0].Winner >= 0 || ann.Games[1].First != second || ann.Inconsistent() {
		t.Fatalf("not an unfinished game kept apart: %+v", ann.Games)
	}
	e := NewEditor(doc)
	ann := session(t, e, resignsAfter(2, 2))
	if s := e.Doc.Actions[4].Score; s != nil {
		t.Errorf("the next game is still declared at %v", *s)
	}
	if ann.Inconsistent() || len(ann.Games) != 2 || ann.Games[1].InitialScore[opponent(doc.Actions[2].Side)] != 2 {
		t.Errorf("inconsistent %v, games %+v", ann.Inconsistent(), ann.Games)
	}
}

// TestResignAfterRollKeepsTheRollsOnlyRepere: a roll placed by TickMS alone keeps that
// instant as the roll's, the only one a roll without a play can carry.
func TestResignAfterRollKeepsTheRollsOnlyRepere(t *testing.T) {
	doc, _ := twoGames(t)
	doc.Actions[2].TickMS, doc.Actions[2].RollTickMS = doc.Actions[2].RollTickMS, nil
	e := NewEditor(doc)
	session(t, e, resignsAfter(2, 1))
	if r := e.Doc.Actions[2].RollTickMS; r == nil || *r != *doc.Actions[2].TickMS {
		t.Errorf("the roll is placed at %v, want %d", r, *doc.Actions[2].TickMS)
	}
	if r := e.Doc.Actions[3].RollTickMS; r == nil || *r <= *doc.Actions[2].TickMS {
		t.Errorf("the resignation is placed at %v", r)
	}
}
