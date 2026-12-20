package transcript

import (
	"testing"
)

// undoes presses undo until nothing is left and counts the presses.
func undoes(e *Editor) (n int) {
	for e.Undo() {
		n++
	}
	return n
}

func turnOf(d1, d2 int) []Gesture { return []Gesture{die(d1), die(d2), candidate(0), confirm()} }

// TestAWrittenTurnIsOneStep is the rule of the stack: dice, choice and validation are undone
// together and redone together, one press a turn.
func TestAWrittenTurnIsOneStep(t *testing.T) {
	start := typedMatch(t, 7)
	n := len(start.Actions)
	for name, c := range map[string]struct {
		gestures []Gesture
		presses  int
	}{
		"a turn":                     {turnOf(6, 2), 1},
		"two turns":                  {append(turnOf(6, 2), turnOf(4, 3)...), 2},
		"another line":               {[]Gesture{die(6), die(2), candidate(0), candidate(1), candidate(2), confirm()}, 1},
		"dice typed again":           {[]Gesture{die(6), die(2), candidate(0), {Kind: GestureClearDice}, die(4), die(3), candidate(0), confirm()}, 1},
		"a double":                   {[]Gesture{{Kind: GestureDouble}}, 1},
		"a double and its answer":    {[]Gesture{{Kind: GestureDouble}, {Kind: GestureTake}}, 2},
		"a double on a pending play": {[]Gesture{die(6), die(2), candidate(0), {Kind: GestureDouble}}, 2},
		"a resignation":              {[]Gesture{{Kind: GestureResign, Level: 1}}, 1},
		"a deletion":                 {[]Gesture{{Kind: GestureCursorTo, At: 2}, {Kind: GestureDelete}}, 1},
		"a flip":                     {[]Gesture{{Kind: GestureCursorTo, At: 2}, {Kind: GestureFlipSide}}, 1},
		"a flip to the end":          {[]Gesture{{Kind: GestureCursorTo, At: 2}, onward()}, 1},
		"a correction":               {append([]Gesture{{Kind: GestureCursorTo, At: 2}}, turnOf(6, 2)...), 1},
		"a correction walked off":    {[]Gesture{{Kind: GestureCursorTo, At: 2}, candidate(3), {Kind: GestureCursorForward}}, 1},
		"an insertion":               {append([]Gesture{{Kind: GestureCursorTo, At: 2}, {Kind: GestureInsertBefore}}, turnOf(6, 2)...), 1},
		"a double inserted":          {[]Gesture{{Kind: GestureCursorTo, At: 2}, {Kind: GestureInsertBefore}, {Kind: GestureDouble}}, 1},
		"walks":                      {[]Gesture{{Kind: GestureCursorBack}, {Kind: GestureCursorBack}, {Kind: GestureCursorForward}, {Kind: GestureCursorTo, At: 1}}, 0},
		"a slot opened and left":     {[]Gesture{{Kind: GestureCursorTo, At: 2}, {Kind: GestureInsertBefore}, {Kind: GestureCursorTo, At: 1}}, 0},
		"an unchanged cell":          {[]Gesture{{Kind: GestureCursorTo, At: 2}, confirm()}, 0},
		"a roll not written":         {[]Gesture{die(6), die(2), candidate(0)}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			e := NewEditor(start.clone())
			play(t, e, c.gestures...)
			final := e.Doc.clone()
			if got := undoes(e); got != c.presses {
				t.Errorf("%d presses, want %d", got, c.presses)
			}
			if !sameWritten(e.Doc, start) || len(e.Doc.Actions) != n || unwrittenDice(e.Doc) {
				t.Errorf("undone: %s", dump(e.Doc))
			}
			for e.Redo() {
			}
			if c.presses > 0 && !sameDoc(e.Doc, final) {
				t.Errorf("redone: %s, want %s", dump(e.Doc), dump(final))
			}
		})
	}
}

// TestUndoReturnsWhereItWasDone: wherever the Cursor went since, by hand or behind the video,
// what is undone is under it.
func TestUndoReturnsWhereItWasDone(t *testing.T) {
	for name, move := range map[string]func(*Editor){
		"by hand":   func(e *Editor) { _ = e.Apply(Gesture{Kind: GestureCursorTo, At: 0}) },
		"the video": func(e *Editor) { e.ShowCursor(0) },
	} {
		e := NewEditor(typedMatch(t, 7))
		n := len(e.Doc.Actions)
		dice := e.Doc.Actions[3].Dice
		play(t, e, Gesture{Kind: GestureCursorTo, At: 3}, candidate(2), confirm())
		corrected := e.Doc.Actions[3].Steps
		play(t, e, Gesture{Kind: GestureCursorTo, At: n})
		play(t, e, turnOf(2, 1)...)
		move(e)
		for _, want := range []int{n, 3} {
			if !e.Undo() || e.Doc.Cursor != want || e.Doc.Shown || e.Replay(e.From()).Cursor != want {
				t.Errorf("%s: the cursor is at %d (shown %v), want %d", name, e.Doc.Cursor, e.Doc.Shown, want)
			}
			move(e)
		}
		if e.CanUndo() {
			t.Errorf("%s: the moves count", name)
		}
		for range 2 {
			if !e.Redo() {
				t.Fatalf("%s: a move forgot what was undone", name)
			}
			move(e)
		}
		if len(e.Doc.Actions) != n+1 || e.Doc.Actions[3].Dice != dice || !sameSteps(e.Doc.Actions[3].Steps, corrected) {
			t.Errorf("%s: redone, %s", name, dump(e.Doc))
		}
	}
}

// TestDiceLostToAWalkComeBack: a roll typed and not written is given back by one undo, unless
// something else was typed since.
func TestDiceLostToAWalkComeBack(t *testing.T) {
	e := NewEditor(typedMatch(t, 7))
	n := len(e.Doc.Actions)
	play(t, e, die(6), die(2), candidate(1), Gesture{Kind: GestureCursorTo, At: 1})
	if !e.Undo() || e.Doc.Cursor != n || e.Doc.Entry == nil || e.Doc.Entry.Dice != [2]int{6, 2} || !e.Doc.Entry.Selected {
		t.Fatalf("undone: %s", dump(e.Doc))
	}
	if !e.Undo() || e.Doc.Entry.Dice != [2]int{6, 0} || !e.Undo() || e.CanUndo() {
		t.Fatalf("die by die: %s", dump(e.Doc))
	}
	play(t, e, die(6), die(2), Gesture{Kind: GestureCursorTo, At: 1})
	play(t, e, turnOf(6, 3)...)
	if got := undoes(e); got != 1 {
		t.Errorf("%d presses undo the correction, want 1", got)
	}
}

// TestABatchBetweenTwoDiceIsNotUndoneFirst: what the assistant writes, or the form, while a roll
// is typed lies under that roll.
func TestABatchBetweenTwoDiceIsNotUndoneFirst(t *testing.T) {
	video := Gesture{Kind: GestureSetVideo, VideoSource: "a.mp4"}
	e := NewEditor(typedMatch(t, 7))
	n := len(e.Doc.Actions)
	play(t, e, die(6), video, die(2), candidate(0))
	if !e.Undo() || e.Doc.Entry.Dice != [2]int{6, 0} || e.Doc.Header.VideoSource == "" {
		t.Fatalf("the last die first: %s", dump(e.Doc))
	}
	play(t, e, die(2), candidate(0), confirm())
	if !e.Undo() || len(e.Doc.Actions) != n || e.Doc.Header.VideoSource == "" {
		t.Fatal("the turn takes the video along")
	}
	if !e.Undo() || e.Doc.Header.VideoSource != "" || e.CanUndo() {
		t.Fatal("the video is the first step")
	}
}
