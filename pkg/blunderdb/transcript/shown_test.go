package transcript

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"testing"
)

// play sends the gestures through the session, each followed by the Replay's jump.
func play(t *testing.T, e *Editor, gs ...Gesture) {
	t.Helper()
	for _, g := range gs {
		session(t, e, g)
	}
}

// TestShownActionIsNeverOverwritten holds what the Cursor of a followed video may do: a
// roll or a cube action goes to the end of the document, a choice makes it correct.
func TestShownActionIsNeverOverwritten(t *testing.T) {
	show := func(t *testing.T) (*Editor, []Action) {
		e := NewEditor(typedMatch(t, 7))
		e.ShowCursor(1)
		if ann := e.Replay(e.From()); !ann.Shown || ann.Cursor != 1 || ann.ResignSide != ann.Next.Side {
			t.Fatalf("shown %v, cursor %d", ann.Shown, ann.Cursor)
		}
		return e, e.Doc.clone().Actions
	}
	for name, gs := range map[string][]Gesture{
		"a roll":        {die(5), die(1), candidate(0), confirm()},
		"a double":      {{Kind: GestureDouble}},
		"a resignation": {{Kind: GestureResign, Level: 1}},
		"a forfeit":     {{Kind: GestureForfeit}},
	} {
		t.Run(name, func(t *testing.T) {
			e, was := show(t)
			play(t, e, gs...)
			if n := len(was); len(e.Doc.Actions) != n+1 || !reflect.DeepEqual(e.Doc.Actions[:n], was) || e.Doc.Shown {
				t.Fatalf("%d actions, shown %v", len(e.Doc.Actions), e.Doc.Shown)
			}
			for e.CanUndo() {
				e.Undo()
			}
			if e.Doc.Cursor != len(was) || e.Doc.Shown {
				t.Errorf("undone: cursor %d, shown %v; want the end, where it was written", e.Doc.Cursor, e.Doc.Shown)
			}
		})
	}
	t.Run("chosen, it is corrected in place", func(t *testing.T) {
		e, was := show(t)
		play(t, e, Gesture{Kind: GestureCursorTo, At: 1})
		if e.Doc.Shown {
			t.Fatal("a chosen action is still only shown")
		}
		play(t, e, die(5), die(1), candidate(0), confirm())
		if len(e.Doc.Actions) != len(was) || e.Doc.Actions[1].Dice != [2]int{5, 1} {
			t.Errorf("%d actions, the second rolls %v", len(e.Doc.Actions), e.Doc.Actions[1].Dice)
		}
	})
	t.Run("what says nothing of it leaves it shown", func(t *testing.T) {
		e, _ := show(t)
		play(t, e, Gesture{Kind: GestureSetTimecode, TickMS: 900, HasTick: true}, Gesture{Kind: GestureSetVideo, VideoSource: "a.mp4"})
		if !e.Doc.Shown {
			t.Error("timing the action chose it")
		}
		e.ShowCursor(len(e.Doc.Actions))
		if e.Doc.Shown {
			t.Error("the end of the document is shown")
		}
	})
	t.Run("sought where it is, by its user then by the video", func(t *testing.T) {
		e, _ := show(t)
		if e.ShowCursor(1); !e.Doc.Shown {
			t.Error("the video chose the action it already showed")
		}
		if e.SeekCursor(1); e.Doc.Shown {
			t.Error("a placement on the action shown did not choose it")
		}
		if e.ShowCursor(1); e.Doc.Shown {
			t.Error("the video took back an action chosen")
		}
	})
	t.Run("a dance has no roll there", func(t *testing.T) {
		e, was := show(t)
		if err := e.Apply(Gesture{Kind: GestureDance}); !errors.Is(err, ErrNoDice) || !reflect.DeepEqual(e.Doc.clone().Actions, was) || !e.Doc.Shown {
			t.Errorf("%v, %d actions, shown %v", err, len(e.Doc.Actions), e.Doc.Shown)
		}
	})
}

// TestRandomSessionsWithAFollowedVideo mixes the gestures of a session with a Cursor the
// video moves: an Action only shown survives every roll, cube action and resignation,
// the side named beforehand is the one that resigns, and undo gives back what was written.
func TestRandomSessionsWithAFollowedVideo(t *testing.T) {
	for seed := int64(1); seed <= 60; seed++ {
		rng := rand.New(rand.NewSource(seed))
		e := NewEditor(New(0))
		var trace []string
		for i := 0; i < 60; i++ {
			n := len(e.Doc.Actions)
			var g Gesture
			switch k := rng.Intn(20); {
			case k < 8:
				g = die(1 + rng.Intn(6))
			case k < 10:
				g = candidate(rng.Intn(3))
			case k < 13:
				g = confirm()
			case k == 13:
				g = Gesture{Kind: GestureResign, Level: 1}
			case k == 14:
				g = Gesture{Kind: []GestureKind{GestureDouble, GestureTake, GestureDance}[rng.Intn(3)]}
			case k == 15:
				g = Gesture{Kind: []GestureKind{GestureDelete, GestureFlipSide, GestureInsertBefore, GestureClearDice}[rng.Intn(4)]}
			case k == 16:
				g = Gesture{Kind: GestureCursorTo, At: rng.Intn(n + 1)}
			default:
				e.ShowCursor(rng.Intn(n + 1))
				trace = append(trace, fmt.Sprintf("show %d", e.Doc.Cursor))
				continue
			}
			trace = append(trace, fmt.Sprintf("%s %d", g.Kind, g.Die))
			before := e.Doc.clone()
			named := e.Replay(e.From()).ResignSide
			if err := e.Apply(g); err != nil {
				continue
			}
			if before.Shown && leavesShown(g.Kind) && !reflect.DeepEqual(e.Doc.clone().Actions[:n], before.Actions) {
				t.Fatalf("seed %d: %s over a shown action changed the document\n%v", seed, g.Kind, trace)
			}
			if at := resignedAt(before, e.Doc); g.Kind == GestureResign && at >= 0 && e.Doc.Actions[at].Side != named {
				t.Fatalf("seed %d: player %d was named\n%v", seed, named+1, trace)
			}
			if sameWritten(before, e.Doc) {
				continue
			}
			after := e.Doc
			e.Undo()
			if cubeGestures[g.Kind] && !sameWritten(before, e.Doc) {
				// The play it validated on its way is a step of its own.
				e.Undo()
				e.Redo()
			}
			if at := e.Replay(e.From()).Cursor; at != e.Doc.Cursor {
				t.Fatalf("seed %d: undoing %s put the cursor at %d, the replay at %d\n%v", seed, g.Kind, e.Doc.Cursor, at, trace)
			} else if !cubeGestures[g.Kind] && !sameWritten(e.Doc, before) {
				t.Fatalf("seed %d: undoing %s\n%v", seed, g.Kind, trace)
			}
			e.Redo()
			if !sameDoc(e.Doc, after) {
				t.Fatalf("seed %d: redoing %s\n%v", seed, g.Kind, trace)
			}
		}
		n := 0
		final := e.Doc
		for ; e.Undo(); n++ {
		}
		if len(e.Doc.Actions) != 0 {
			t.Fatalf("seed %d: undone %d times, %d actions are left\n%v", seed, n, len(e.Doc.Actions), trace)
		}
		for e.Redo() {
			n--
		}
		if n != 0 || !sameWritten(e.Doc, final) {
			t.Fatalf("seed %d: redone, %d steps are missing\n%v", seed, n, trace)
		}
	}
}

var cubeGestures = map[GestureKind]bool{GestureDouble: true, GestureTake: true, GesturePass: true, GestureResign: true, GestureForfeit: true}

// resignedAt is the Action a resignation applied to before wrote, -1 when the same one
// was already there.
func resignedAt(before, after Document) int {
	for i, a := range after.Actions {
		if a.Kind == KindResign && (i >= len(before.Actions) || !sameAction(a, before.Actions[i])) {
			return i
		}
	}
	return -1
}
