package transcript

import (
	"errors"
	"slices"
	"testing"
)

// inserted opens an insertion at a slot of a coherent document and plays gestures in it.
func inserted(t *testing.T, doc Document, at int, gestures ...Gesture) *Editor {
	t.Helper()
	e := NewEditor(seek(t, doc, at))
	session(t, e, Gesture{Kind: GestureInsertBefore})
	for _, g := range gestures {
		session(t, e, g)
	}
	return e
}

func insertedTurn(a, b int) []Gesture {
	return []Gesture{die(a), die(b), candidate(0), confirm()}
}

func wantSlot(t *testing.T, e *Editor, at, side int) {
	t.Helper()
	if en := e.Doc.Entry; e.Doc.Cursor != at || en == nil || en.Mode != EntryNew || en.At != at || en.Side != side {
		t.Fatalf("cursor %d, entry %+v; want a slot open at %d for side %d", e.Doc.Cursor, en, at, side)
	}
}

func wantLoaded(t *testing.T, e *Editor, at int) {
	t.Helper()
	if en := e.Doc.Entry; e.Doc.Cursor != at || en == nil || en.Mode != EntryReplace || en.At != at || en.Dice != e.Doc.Actions[at].Dice {
		t.Fatalf("cursor %d, entry %+v; want the action at %d loaded", e.Doc.Cursor, en, at)
	}
}

// TestAnInsertionStopsOnceNoTurnIsMissing: a slot reopens only for a turn the sequence
// still lacks, and the Cursor then rests on the decision that follows.
func TestAnInsertionStopsOnceNoTurnIsMissing(t *testing.T) {
	const at = 2
	doc := typedMatch(t, 7)
	n, side := len(doc.Actions), doc.Actions[at].Side

	t.Run("a turn of each side", func(t *testing.T) {
		e := inserted(t, doc, at, insertedTurn(4, 2)...)
		wantSlot(t, e, at+1, opponent(e.Doc.Actions[at].Side))
		for _, g := range insertedTurn(5, 1) {
			session(t, e, g)
		}
		wantLoaded(t, e, at+2)
		if len(e.Doc.Actions) != n+2 {
			t.Errorf("%d actions, want %d", len(e.Doc.Actions), n+2)
		}
	})

	t.Run("the hole of a deletion is filled by one turn", func(t *testing.T) {
		e, gone := holed(t)
		session(t, e, Gesture{Kind: GestureCursorForward})
		for _, g := range insertedTurn(gone.Dice[0], gone.Dice[1]) {
			session(t, e, g)
		}
		wantLoaded(t, e, 4)
	})

	t.Run("a double waits for its answer, a take for nothing", func(t *testing.T) {
		e := inserted(t, doc, at, Gesture{Kind: GestureDouble, HasSide: true, Side: side})
		wantSlot(t, e, at+1, opponent(side))
		session(t, e, Gesture{Kind: GestureTake})
		wantLoaded(t, e, at+2)
	})

	t.Run("a double of the side that has just played waits for its answer", func(t *testing.T) {
		e := inserted(t, doc, at, Gesture{Kind: GestureDouble, HasSide: true, Side: opponent(side)})
		wantSlot(t, e, at+1, side)
		// Its taker does not play before the doubler has rolled.
		session(t, e, Gesture{Kind: GestureTake})
		wantSlot(t, e, at+2, opponent(side))
	})

	t.Run("in front of a resignation, a double and its answer both stay in front of it", func(t *testing.T) {
		e := NewEditor(typedMatch(t, 7))
		session(t, e, Gesture{Kind: GestureResign, Level: 1})
		last := len(e.Doc.Actions) - 1
		for _, g := range []Gesture{{Kind: GestureCursorTo, At: last}, {Kind: GestureInsertBefore}, {Kind: GestureDouble}, {Kind: GestureTake}} {
			session(t, e, g)
		}
		var kinds []Kind
		for _, a := range e.Doc.Actions[last:] {
			kinds = append(kinds, a.Kind)
		}
		if !slices.Equal(kinds, []Kind{KindDouble, KindTake, KindResign}) {
			t.Fatalf("the end reads %v, want double, take, resign", kinds)
		}
	})

	t.Run("a pass ends the game", func(t *testing.T) {
		e := inserted(t, doc, at, Gesture{Kind: GestureDouble, HasSide: true, Side: side}, Gesture{Kind: GesturePass})
		wantLoaded(t, e, at+2)
	})
}

// keptIn reports whether every action of was is still in now, in order; the score a game's
// first Action declares may pass to the one inserted in front of it.
func keptIn(was, now []Action) bool {
	for _, a := range now {
		if len(was) == 0 {
			return true
		}
		b := was[0]
		if a.Score == nil || b.Score == nil {
			a.Score, b.Score = nil, nil
		}
		if sameAction(a, b) {
			was = was[1:]
		}
	}
	return len(was) == 0
}

// TestWhatFollowsAnInsertionIsInserted: the Cursor an insertion left on the decision that
// follows never makes the next entry replace it; only a walk, a click or a correction asked
// for does.
func TestWhatFollowsAnInsertionIsInserted(t *testing.T) {
	const at = 2
	doc := typedMatch(t, 7)
	double := []Gesture{{Kind: GestureDouble}, {Kind: GestureTake}}
	cases := map[string][]Gesture{
		"dice walked away from":  append(append([]Gesture{}, double...), die(3), die(3), Gesture{Kind: GestureCursorForward}),
		"a turn":                 append(append([]Gesture{}, double...), insertedTurn(3, 3)...),
		"a double":               append(append([]Gesture{}, double...), Gesture{Kind: GestureDouble}),
		"a resignation":          append(append([]Gesture{}, double...), Gesture{Kind: GestureResign, Level: 1}),
		"a forfeit":              append(append([]Gesture{}, double...), Gesture{Kind: GestureForfeit}),
		"a play made by hand":    append(append([]Gesture{}, double...), Gesture{Kind: GestureEnterPlay}, Gesture{Kind: GestureCursorForward}),
		"two turns, then a roll": append(append(insertedTurn(4, 2), insertedTurn(6, 5)...), die(3), die(3), Gesture{Kind: GestureCursorForward}),
	}
	for name, gestures := range cases {
		t.Run(name, func(t *testing.T) {
			e := inserted(t, doc, at, gestures...)
			if !keptIn(doc.Actions, e.Doc.Actions) {
				t.Errorf("a decision was replaced: %+v", e.Doc.Actions)
			}
		})
	}

	t.Run("a dance without a roll is refused, not written over the decision", func(t *testing.T) {
		e := inserted(t, doc, at, double...)
		if err := e.Apply(Gesture{Kind: GestureDance}); !errors.Is(err, ErrNoDice) {
			t.Errorf("err = %v, want ErrNoDice", err)
		}
	})

	for _, g := range []Gesture{{Kind: GestureCorrect}, {Kind: GestureCursorTo, At: at + 2}, {Kind: GestureSelectCandidate, Candidate: 1}} {
		t.Run(string(g.Kind)+" gives the correction in place back", func(t *testing.T) {
			e := inserted(t, doc, at, double...)
			session(t, e, g)
			session(t, e, die(3))
			if en := e.Doc.Entry; en == nil || en.Mode != EntryReplace || en.At != at+2 {
				t.Errorf("entry = %+v, want the decision at %d corrected in place", en, at+2)
			}
		})
	}

	t.Run("undone and redone", func(t *testing.T) {
		e := inserted(t, doc, at, double...)
		session(t, e, die(3))
		e.Undo()
		session(t, e, die(5))
		if en := e.Doc.Entry; en == nil || en.Mode != EntryNew || en.At != at+2 {
			t.Fatalf("after an undone die: entry %+v, want a slot at %d", en, at+2)
		}
		e.Undo()
		e.Undo()
		if !e.Redo() {
			t.Fatal("nothing to redo")
		}
		session(t, e, die(5))
		if en := e.Doc.Entry; en == nil || en.Mode != EntryNew || en.At != at+2 {
			t.Errorf("after a redone insertion: entry %+v, want a slot at %d", en, at+2)
		}
	})
}
