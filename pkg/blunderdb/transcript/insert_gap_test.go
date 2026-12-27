package transcript

import (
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

// wantSlot wants an insertion open at a slot, with or without a turn missing there.
func wantSlot(t *testing.T, e *Editor, at int, missing bool) {
	t.Helper()
	en := e.Replay(0).Entry
	if e.Doc.Cursor != at || en == nil || en.Replacing || en.At != at || en.TurnMissing != missing {
		t.Fatalf("cursor %d, entry %+v; want a slot open at %d, turn missing %v", e.Doc.Cursor, en, at, missing)
	}
}

func wantLoaded(t *testing.T, e *Editor, at int) {
	t.Helper()
	if en := e.Doc.Entry; e.Doc.Cursor != at || en == nil || en.Mode != EntryReplace || en.At != at || en.Dice != e.Doc.Actions[at].Dice {
		t.Fatalf("cursor %d, entry %+v; want the action at %d loaded", e.Doc.Cursor, en, at)
	}
}

// TestAnInsertionSaysWhetherATurnIsMissing: the slot reopens after every insertion inside a
// game, and says when the alternation is whole again.
func TestAnInsertionSaysWhetherATurnIsMissing(t *testing.T) {
	const at = 2
	doc := typedMatch(t, 7)
	n, side := len(doc.Actions), doc.Actions[at].Side

	t.Run("a turn of each side", func(t *testing.T) {
		e := inserted(t, doc, at)
		wantSlot(t, e, at, false)
		for _, g := range insertedTurn(4, 2) {
			session(t, e, g)
		}
		wantSlot(t, e, at+1, true)
		for _, g := range insertedTurn(5, 1) {
			session(t, e, g)
		}
		wantSlot(t, e, at+2, false)
		if len(e.Doc.Actions) != n+2 {
			t.Errorf("%d actions, want %d", len(e.Doc.Actions), n+2)
		}
	})

	t.Run("the hole of a deletion is filled by one turn", func(t *testing.T) {
		e, gone := holed(t)
		session(t, e, Gesture{Kind: GestureCursorForward})
		wantSlot(t, e, e.Doc.Cursor, true)
		for _, g := range insertedTurn(gone.Dice[0], gone.Dice[1]) {
			session(t, e, g)
		}
		wantSlot(t, e, 4, false)
	})

	t.Run("a double waits for its answer, a take for nothing", func(t *testing.T) {
		e := inserted(t, doc, at, Gesture{Kind: GestureDouble, HasSide: true, Side: side})
		wantSlot(t, e, at+1, true)
		session(t, e, Gesture{Kind: GestureTake})
		wantSlot(t, e, at+2, false)
	})

	t.Run("the taker does not play before the doubler has rolled", func(t *testing.T) {
		e := inserted(t, doc, at, Gesture{Kind: GestureDouble, HasSide: true, Side: opponent(side)})
		session(t, e, Gesture{Kind: GestureTake})
		wantSlot(t, e, at+2, true)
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
		wantSlot(t, e, last+2, false)
	})

	t.Run("nothing is missing between two games", func(t *testing.T) {
		e := NewEditor(typedMatch(t, 7))
		session(t, e, Gesture{Kind: GestureResign, Level: 1})
		at := len(e.Doc.Actions)
		for _, g := range append(insertedTurn(3, 1), Gesture{Kind: GestureCursorTo, At: at}, Gesture{Kind: GestureInsertBefore}) {
			session(t, e, g)
		}
		wantSlot(t, e, at, false)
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

// TestWhatFollowsAnInsertionIsInserted: whatever is typed behind an insertion, then walked
// away from, no decision already there is replaced. An answer without a double or a dance is
// recorded as it is typed: the slot opens behind it all the same. Only the end of a game closes
// the insertion.
func TestWhatFollowsAnInsertionIsInserted(t *testing.T) {
	const at = 2
	doc := typedMatch(t, 7)
	k := func(kind GestureKind) Gesture { return Gesture{Kind: kind} }
	starts := map[string][]Gesture{
		"double, take":   {k(GestureDouble), k(GestureTake)},
		"take":           {k(GestureTake)},
		"dance":          {die(6), die(6), k(GestureDance)},
		"a turn":         insertedTurn(4, 2),
		"a turn of each": append(insertedTurn(4, 2), insertedTurn(6, 5)...),
	}
	keys := map[string][]Gesture{
		"":          nil,
		"Enter":     {k(GestureValidate)},
		"Backspace": {k(GestureClearDice)},
		"f":         {k(GestureDance)},
		"double":    {k(GestureDouble)},
		"by hand":   {k(GestureEnterPlay)},
		"a Repère":  {{Kind: GestureSetTimecode, HasTick: true, TickMS: 5000}},
	}
	leaves := map[string]Gesture{"forward": k(GestureCursorForward), "back": k(GestureCursorBack), "to": {Kind: GestureCursorTo, At: 0}, "Enter": k(GestureValidate)}
	for start, first := range starts {
		for key, then := range keys {
			for leave, last := range leaves {
				t.Run(start+"/"+key+"/"+leave, func(t *testing.T) {
					e := inserted(t, doc, at, first...)
					// A refused gesture writes nothing, and the next key is typed all the same.
					for _, g := range append(append([]Gesture{}, then...), die(3), die(3), last) {
						_ = e.Apply(g)
					}
					if !keptIn(doc.Actions, e.Doc.Actions) {
						t.Errorf("a decision was replaced: %+v", e.Doc.Actions)
					}
				})
			}
		}
	}
}

// TestAnOpenSlotIsAbandoned: deleting on an open slot, or walking off it, removes nothing.
func TestAnOpenSlotIsAbandoned(t *testing.T) {
	const at = 2
	doc := typedMatch(t, 7)
	for _, g := range []Gesture{{Kind: GestureDelete}, {Kind: GestureCursorForward}, {Kind: GestureCursorBack}, {Kind: GestureCursorTo, At: at}} {
		t.Run(string(g.Kind), func(t *testing.T) {
			e := inserted(t, doc, at, g)
			if !slices.EqualFunc(doc.Actions, e.Doc.Actions, sameAction) {
				t.Errorf("the document changed: %+v", e.Doc.Actions)
			}
			if en := e.Doc.Entry; en != nil && en.Mode != EntryReplace {
				t.Errorf("a slot is still open: %+v", en)
			}
		})
	}
}
