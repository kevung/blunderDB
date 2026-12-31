package transcript

import (
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

func doubleTakeAt(at int) Gesture { return Gesture{Kind: GestureDoubleTakeBefore, At: at} }

// turned plays rolls from slot 0 on, black first, a "D" standing for the double of the side
// on roll and its take.
func turned(t *testing.T, doc Document, turns string) Document {
	t.Helper()
	side := domain.Black
	for _, c := range turns {
		if c == 'D' {
			doc.Actions = append(doc.Actions, Action{Side: side, Kind: KindDouble}, Action{Side: opponent(side), Kind: KindTake})
			continue
		}
		doc.Actions = append(doc.Actions, firstCandidate(t, doc, side, 3, 1))
		side = opponent(side)
	}
	doc.Cursor = len(doc.Actions)
	return doc
}

// TestDoubleTakeBeforeIsOneStep: the side that rolls doubles, the other takes, the roll
// keeps its play and the Cursor; one undo gives back the very document, wherever the
// Cursor was.
func TestDoubleTakeBeforeIsOneStep(t *testing.T) {
	doc := typedMatch(t, 7)
	e := NewEditor(seek(t, doc, 1))
	was := e.Doc.clone()
	ann := session(t, e, Gesture{Kind: GestureDoubleTakeBefore, At: 3, HasTick: true, TickMS: 1000})

	if len(e.Doc.Actions) != len(doc.Actions)+2 || !keptIn(doc.Actions, e.Doc.Actions) || ann.Inconsistent() {
		t.Fatalf("%s from %s", dump(e.Doc), dump(doc))
	}
	double, take := e.Doc.Actions[3], e.Doc.Actions[4]
	roller := doc.Actions[3].Side
	if !sameAction(double, Action{Side: roller, Kind: KindDouble}) || !sameAction(take, Action{Side: opponent(roller), Kind: KindTake}) {
		t.Errorf("wrote %+v and %+v", double, take)
	}
	if double.TickMS != nil || take.TickMS != nil {
		t.Error("an instant nobody gave was written")
	}
	if cube := ann.Actions[5].Before.Cube; cube.Owner != opponent(roller) || cubeValue(cube) != 2 {
		t.Errorf("the roll is played with the cube %+v", cube)
	}
	wantLoaded(t, e, 5)

	if !e.Undo() || !sameDoc(e.Doc, was) || e.CanUndo() {
		t.Fatalf("undo gave %s, want %s", dump(e.Doc), dump(was))
	}
	if !e.Redo() || e.Moved() != GestureDoubleTakeBefore || len(e.Doc.Actions) != len(doc.Actions)+2 {
		t.Errorf("redo by %q gave %s", e.Moved(), dump(e.Doc))
	}
}

// TestDoubleTakeBeforeOnATurnUnderWay: a play picked on an Action is written with the gesture
// and undone with it; a roll typed at the end is given back by undo.
func TestDoubleTakeBeforeOnATurnUnderWay(t *testing.T) {
	e := NewEditor(seek(t, typedMatch(t, 7), 3))
	written := e.Doc.clone()
	session(t, e, candidate(2))
	picked := e.Doc.Entry.Steps
	session(t, e, doubleTakeAt(3))
	if !sameSteps(e.Doc.Actions[5].Steps, picked) {
		t.Errorf("steps = %v, want the picked %v", e.Doc.Actions[5].Steps, picked)
	}
	if !e.Undo() || !sameWritten(e.Doc, written) || e.CanUndo() {
		t.Errorf("undo gave %s, want %s", dump(e.Doc), dump(written))
	}

	doc := typedMatch(t, 7)
	e = NewEditor(seek(t, doc, len(doc.Actions)))
	session(t, e, die(4))
	was := e.Doc.clone()
	session(t, e, doubleTakeAt(3))
	if !e.Undo() || !sameDoc(e.Doc, was) {
		t.Errorf("undo gave %s, want %s", dump(e.Doc), dump(was))
	}
}

// TestDoubleTakeBeforeWhereTheSideMayDouble: what the Replay says of an Action and what the
// gesture accepts are one rule, on every Action of matches that hold each case.
func TestDoubleTakeBeforeWhereTheSideMayDouble(t *testing.T) {
	crawford := turned(t, New(7), "...")
	crawford.Actions[0].Score = &[2]int{6, 3}
	after := turned(t, New(7), "...")
	after.Actions[0].Score = &[2]int{6, 3}
	after.Header.PostCrawford = true
	pending := turned(t, New(7), "...D.")
	pending.Actions = append(pending.Actions[:4], pending.Actions[5:]...)
	capped := turned(t, New(0), "..D.D.")
	capped.Header.MaxCube = 1
	lone := turned(t, New(7), "..")
	lone.Actions = append(lone.Actions, Action{Side: domain.Black, Kind: KindResign, Level: 1})
	dance := turned(t, New(7), "...")
	dance.Actions[1] = Action{Side: domain.White, Kind: KindDance, Dice: [2]int{6, 6}}
	dance.Actions[2] = Action{Side: domain.Black, Kind: KindUnrecorded, Dice: [2]int{6, 6}}

	for _, c := range []struct {
		name string
		doc  Document
		may  string // an Action a character, "x" where the double is possible
	}{
		{"the first play of a game has none", turned(t, New(7), "...."), "-xxx"},
		{"the opponent holds the cube, then the side does", turned(t, New(7), "..D..."), "-x---x-"},
		{"turned three times", turned(t, New(15), "..D.D.D.."), "-x---------x"},
		{"the cube is dead for who wins with it", turned(t, New(3), "..D.D..."), "-x--------"},
		{"the Crawford game", crawford, "---"},
		// The leader's cube is dead, the trailer's is not.
		{"after the Crawford game", after, "-x-"},
		{"a double is waiting for its answer", pending, "-xx--"},
		{"the money cube is at its ceiling", capped, "-x------"},
		{"a resignation is no roll", lone, "-x-"},
		{"a dance and a play not written down are rolls", dance, "-xx"},
		{"the game that follows a pass", func() Document {
			doc := passedGame(t)
			doc.Actions = append(doc.Actions, turned(t, New(5), "..").Actions...)
			return doc
		}(), "-x---x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := ""
			for i, info := range Replay(c.doc, 0).Actions {
				mark := "-"
				if info.MayDouble {
					mark = "x"
				}
				got += mark
				after, err := Apply(c.doc, doubleTakeAt(i))
				switch {
				case info.MayDouble && (err != nil || len(after.Actions) != len(c.doc.Actions)+2):
					t.Errorf("action %d: %v, %s", i, err, dump(after))
				case !info.MayDouble && (!errors.Is(err, ErrNoDoubleHere) || !sameDoc(after, c.doc)):
					t.Errorf("action %d: %v, want the refusal and the document as it was", i, err)
				case info.MayDouble:
					for j, is := range Replay(after, 0).Actions[i : i+2] {
						if hasInconsistency(is, ImpossibleCube) {
							t.Errorf("action %d: the cube Action written at %d is impossible", i, i+j)
						}
					}
				}
			}
			if got != c.may {
				t.Errorf("may double: %s, want %s", got, c.may)
			}
		})
	}
	for _, at := range []int{-1, 4} {
		var bad *BadGesture
		if _, err := Apply(turned(t, New(7), "...."), doubleTakeAt(at)); !errors.As(err, &bad) {
			t.Errorf("slot %d: %v", at, err)
		}
	}
}

// TestDoubleTakeBeforeFollowsItsRoll: the two cube Actions keep the instant of the roll they
// were written before, and follow it when it is timed again; a roll without an instant gives
// none. Neither the ActionInfo nor the Match shows it, and an instant the user gives the
// double wins.
func TestDoubleTakeBeforeFollowsItsRoll(t *testing.T) {
	at := func(a Action) int64 {
		ms, ok := a.Repere()
		if !ok {
			return -1
		}
		return ms
	}
	doc := New(7)
	doc.Actions = timedMatch(t)[:6]
	roll := at(doc.Actions[3])
	e := NewEditor(doc)
	was := e.Doc.clone()
	applyAll(t, e, doubleTakeAt(3))
	want := func(double, take, roll int64) {
		t.Helper()
		as := e.Doc.Actions
		if got := [3]int64{at(as[3]), at(as[4]), at(as[5])}; got != [3]int64{double, take, roll} {
			t.Errorf("placed at %v, want %v", got, [3]int64{double, take, roll})
		}
	}
	want(roll, roll, roll)
	for _, info := range Replay(e.Doc, 0).Actions[3:5] {
		if info.RollTickMS != nil || info.TickMS != nil || info.DecisionMS != nil {
			t.Errorf("an instant is shown on a %s: %+v", info.Kind, info)
		}
	}
	for _, moves := range Build(e.Doc).Moves {
		for _, mv := range moves {
			if mv.MoveType == "cube" && (mv.RollTickMS != nil || mv.TickMS != nil) {
				t.Errorf("the Match carries an instant on %s", mv.CubeAction)
			}
		}
	}

	to := func(at int) Gesture { return Gesture{Kind: GestureCursorTo, At: at} }
	applyAll(t, e, to(5), Gesture{Kind: GestureSetTimecode, HasRollTick: true, RollTickMS: roll + 300})
	want(roll+300, roll+300, roll+300)
	if !e.Undo() || at(e.Doc.Actions[3]) != roll {
		t.Errorf("undone, the double is placed at %d, want %d", at(e.Doc.Actions[3]), roll)
	}
	applyAll(t, e, to(3), Gesture{Kind: GestureSetTimecode, HasTick: true, TickMS: roll - 500})
	want(roll-500, roll, roll)
	// The take turned into a pass stands where it stood; a roll in its place is not timed by it.
	applyAll(t, e, to(4), Gesture{Kind: GesturePass})
	want(roll-500, roll, roll)
	for e.Undo() {
	}
	if !sameDoc(e.Doc, was) {
		t.Errorf("undone to %s, want %s", dump(e.Doc), dump(was))
	}

	doc.Actions[3].RollTickMS, doc.Actions[3].TickMS = nil, nil
	e = NewEditor(doc)
	applyAll(t, e, doubleTakeAt(3))
	want(-1, -1, -1)
}

// TestDoubleTakeBeforeStaysBeforeItsRollDecodedAgain: the roll a double was written before
// may be decoded a little earlier or later; the double and its take stay before it, for
// either side, and nothing is found inconsistent.
func TestDoubleTakeBeforeStaysBeforeItsRollDecodedAgain(t *testing.T) {
	match := timedMatch(t)
	for _, at := range []int{3, 4} {
		start := New(7)
		start.Actions, start.Cursor = match[:at+3], at+3
		e := NewEditor(start)
		applyAll(t, e, doubleTakeAt(at))
		user := normActions(e.Doc.Actions[:at+2])
		for _, shift := range []int64{-500, -250, 250, 500} {
			again := proposed(match[at:at+3], AssistSure)
			roll := *again[0].RollTickMS + shift
			again[0].RollTickMS = &roll
			doc := New(7)
			doc.Actions, doc.Cursor = normActions(user), len(user)
			out, err := Apply(doc, Gesture{Kind: GestureAssistPropose, At: at, Actions: again})
			if err != nil {
				t.Fatal(err)
			}
			if out.Actions[at].Kind != KindDouble || out.Actions[at+1].Kind != KindTake || out.Actions[at+2].Assist == nil {
				t.Errorf("side %d, roll %+d ms: order %s", match[at].Side, shift, dumpActions(out.Actions))
			}
			for i, info := range Replay(out, 0).Actions {
				if len(info.Inconsistencies) > 0 {
					t.Errorf("side %d, roll %+d ms: Action %d is inconsistent: %+v", match[at].Side, shift, i, info.Inconsistencies)
				}
			}
		}
	}
}
