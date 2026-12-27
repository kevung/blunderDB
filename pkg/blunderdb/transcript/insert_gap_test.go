package transcript

import "testing"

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

	t.Run("a pass ends the game", func(t *testing.T) {
		e := inserted(t, doc, at, Gesture{Kind: GestureDouble, HasSide: true, Side: side}, Gesture{Kind: GesturePass})
		wantLoaded(t, e, at+2)
	})
}
