package transcript

import "testing"

func deleteSlots(slots ...int) Gesture { return Gesture{Kind: GestureDeleteMany, Slots: slots} }

// TestDeleteManyIsOneStep: a group goes in one gesture and one step to undo, whatever the
// order it is named in, and the Cursor steps back as after a single deletion.
func TestDeleteManyIsOneStep(t *testing.T) {
	doc := doubledMatch(t)
	n := len(doc.Actions)
	e := NewEditor(seek(t, doc, 1))

	// The last two are the double and its answer.
	session(t, e, deleteSlots(n-1, 1, n-2, 1))
	want := append(append([]Action{}, doc.Actions[0]), doc.Actions[2:n-2]...)
	if len(e.Doc.Actions) != len(want) {
		t.Fatalf("%d actions, want %d", len(e.Doc.Actions), len(want))
	}
	for i := range want {
		if !sameAction(e.Doc.Actions[i], want[i]) {
			t.Errorf("action %d = %+v, want %+v", i, e.Doc.Actions[i], want[i])
		}
	}
	wantLoaded(t, e, 0)

	if !e.Undo() || len(e.Doc.Actions) != n || e.CanUndo() {
		t.Fatalf("after one undo: %d actions of %d, undo left %v", len(e.Doc.Actions), n, e.CanUndo())
	}
	if !e.Redo() || e.Moved() != GestureDeleteMany || len(e.Doc.Actions) != len(want) {
		t.Errorf("redo gave %d actions by %q", len(e.Doc.Actions), e.Moved())
	}
}

// TestDeleteManyKeepsTheDeclaredScore: the score declared on a game's first Action goes to
// the first one left of that game, and to nobody when the whole game goes.
func TestDeleteManyKeepsTheDeclaredScore(t *testing.T) {
	doc := doubledMatch(t)
	second := len(doc.Actions)
	more := typedMatch(t, 7)
	doc.Actions = append(doc.Actions, more.Actions...)
	third := len(doc.Actions)
	doc.Actions = append(doc.Actions, more.Actions...)
	doc.Actions[second].Score, doc.Actions[third].Score = &[2]int{3, 1}, &[2]int{4, 4}

	after, err := Apply(doc, deleteSlots(second, second+1))
	if err != nil {
		t.Fatal(err)
	}
	if sc := after.Actions[second].Score; sc == nil || *sc != [2]int{3, 1} {
		t.Errorf("score = %v, want 3-1 on the first action left of the game", sc)
	}

	var game []int
	for i := second; i < third; i++ {
		game = append(game, i)
	}
	after, err = Apply(doc, deleteSlots(game...))
	if err != nil {
		t.Fatal(err)
	}
	if sc := after.Actions[second].Score; sc == nil || *sc != [2]int{4, 4} {
		t.Errorf("score = %v, want the next game's own 4-4", sc)
	}
}

// TestDeleteManyWritesTheCorrectionItLeaves: a play picked on an Action that stays is kept,
// as it is when the Cursor walks away from it.
func TestDeleteManyWritesTheCorrectionItLeaves(t *testing.T) {
	e := NewEditor(seek(t, typedMatch(t, 7), 1))
	session(t, e, candidate(2))
	picked := e.Doc.Entry.Steps
	session(t, e, deleteSlots(3))
	if !sameSteps(e.Doc.Actions[1].Steps, picked) {
		t.Errorf("steps = %v, want the picked %v", e.Doc.Actions[1].Steps, picked)
	}
}
