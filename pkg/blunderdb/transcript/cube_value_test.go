package transcript

import (
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// endedBy is eight plays, black first, each roll at a second of its own, then the
// uncertain end of game the assistant supposes: ends, in order.
func endedBy(t *testing.T, length int, ends ...Action) Document {
	t.Helper()
	doc := turned(t, New(length), "........")
	for i := range doc.Actions {
		ms := int64(1000 * (i + 1))
		doc.Actions[i].RollTickMS = &ms
	}
	for _, a := range ends {
		a.Assist = &Assist{State: AssistUncertain, Reason: "gameEnd"}
		doc.Actions = append(doc.Actions, a)
	}
	doc.Cursor = len(doc.Actions) - 1
	return doc
}

// passed is endedBy with Black's double and White's pass.
func passed(t *testing.T) Document {
	return endedBy(t, 15, Action{Side: domain.Black, Kind: KindDouble}, Action{Side: domain.White, Kind: KindPass})
}

func cubeAt(at, value int) Gesture { return Gesture{Kind: GestureCubeValue, At: at, Cube: value} }

// pairs is where the doubles the gesture wrote stand, by the slot of the roll each
// precedes, and who doubled; every one with its take, both uncertain and placed by
// that roll.
func pairs(t *testing.T, doc Document) (before []int, doublers []int) {
	t.Helper()
	for i := 0; i < len(doc.Actions); i++ {
		a := doc.Actions[i]
		if a.Assist == nil || a.Assist.Reason != AssistReasonCubeValue {
			continue
		}
		take := doc.Actions[i+1]
		roll := doc.Actions[i+2]
		if a.Kind != KindDouble || take.Kind != KindTake || take.Side != opponent(a.Side) ||
			take.Assist == nil || take.Assist.Reason != AssistReasonCubeValue || a.Assist.State != AssistUncertain {
			t.Fatalf("slot %d: %+v then %+v", i, a, take)
		}
		if !roll.HasRoll() || roll.Side != a.Side || a.RollTickMS == nil || *a.RollTickMS != *roll.RollTickMS {
			t.Fatalf("the double at %d is not placed by the roll after it: %+v, %+v", i, a, roll)
		}
		before = append(before, i-2*len(before))
		doublers = append(doublers, a.Side)
		i++
	}
	return before, doublers
}

func wonFor(t *testing.T, ann Annotated, winner, points int) {
	t.Helper()
	for _, info := range ann.Actions {
		if len(info.Inconsistencies) > 0 {
			t.Fatalf("action %d: %+v", info.Index, info.Inconsistencies)
		}
	}
	if g := ann.Games[0]; !g.Finished || g.Winner != winner || g.PointsWon != points {
		t.Errorf("game won by %d for %d points, want %d for %d", g.Winner, g.PointsWon, winner, points)
	}
}

// TestCubeValue_OnAPass: the value typed is the cube before the offer. The doubles
// that reach it are written as late as the turns allow, the last one by the side
// that passes, so that the cube is the doubler's when he offers it; the end becomes
// the user's.
func TestCubeValue_OnAPass(t *testing.T) {
	for _, c := range []struct {
		value    int
		before   []int
		doublers []int
	}{
		{1, nil, nil},
		{2, []int{7}, []int{domain.White}},
		{4, []int{6, 7}, []int{domain.Black, domain.White}},
		{8, []int{5, 6, 7}, []int{domain.White, domain.Black, domain.White}},
	} {
		e := NewEditor(passed(t))
		ann := session(t, e, cubeAt(9, c.value))
		wonFor(t, ann, domain.Black, c.value)
		before, doublers := pairs(t, e.Doc)
		if !equalInts(before, c.before) || !equalInts(doublers, c.doublers) {
			t.Errorf("value %d: doubles before %v by %v, want %v by %v", c.value, before, doublers, c.before, c.doublers)
		}
		n := len(e.Doc.Actions)
		if end, double := e.Doc.Actions[n-1], e.Doc.Actions[n-2]; end.Assist != nil || double.Assist != nil || !end.Verified() {
			t.Errorf("value %d: the end stays a proposition: %+v %+v", c.value, double, end)
		}
		if e.Doc.Cursor != n-1 {
			t.Errorf("value %d: cursor %d, want on the pass %d", c.value, e.Doc.Cursor, n-1)
		}
	}
}

// TestCubeValue_RetypedAndUndone: typing again replaces the doubles written before,
// from the double the pass answers as from the pass; one undo takes a value back.
func TestCubeValue_RetypedAndUndone(t *testing.T) {
	e := NewEditor(passed(t))
	was := e.Doc.clone()
	session(t, e, cubeAt(9, 8))
	four := e.Doc.clone()
	ann := session(t, e, cubeAt(len(e.Doc.Actions)-2, 4))
	wonFor(t, ann, domain.Black, 4)
	if before, _ := pairs(t, e.Doc); !equalInts(before, []int{6, 7}) {
		t.Errorf("doubles before %v", before)
	}
	ann = session(t, e, cubeAt(len(e.Doc.Actions)-1, 1))
	wonFor(t, ann, domain.Black, 1)
	if len(e.Doc.Actions) != len(was.Actions) {
		t.Errorf("%d actions left, want %d", len(e.Doc.Actions), len(was.Actions))
	}
	if !e.Undo() || len(e.Doc.Actions) != len(four.Actions)-2 {
		t.Fatalf("undo gave %s", dump(e.Doc))
	}
	if !e.Undo() || !sameDoc(e.Doc, four) {
		t.Errorf("undo gave %s, want %s", dump(e.Doc), dump(four))
	}
}

// TestCubeValue_OnAResignation: the points are the cube times the level; the last
// double is the winner's, the cube the resigning side's.
func TestCubeValue_OnAResignation(t *testing.T) {
	doc := endedBy(t, 7, Action{Side: domain.Black, Kind: KindResign, Level: 2})
	e := NewEditor(doc)
	ann := session(t, e, cubeAt(8, 2))
	wonFor(t, ann, domain.White, 4)
	if before, doublers := pairs(t, e.Doc); !equalInts(before, []int{7}) || !equalInts(doublers, []int{domain.White}) {
		t.Errorf("doubles before %v by %v", before, doublers)
	}
}

// TestCubeValue_Refused: nothing is written where the value cannot be reached, and a
// double the user wrote is never taken back.
func TestCubeValue_Refused(t *testing.T) {
	typed := passed(t)
	typed.Actions = append(typed.Actions[:3:3], append([]Action{{Side: domain.White, Kind: KindDouble}, {Side: domain.Black, Kind: KindTake}}, typed.Actions[3:]...)...)
	crawford := endedBy(t, 7, Action{Side: domain.Black, Kind: KindDouble}, Action{Side: domain.White, Kind: KindPass})
	crawford.Actions[0].Score = &[2]int{6, 3}

	for _, c := range []struct {
		name string
		doc  Document
		g    Gesture
		want error
	}{
		{"not an end of game", passed(t), cubeAt(4, 2), ErrNoGameEnd},
		{"not a power of two", passed(t), cubeAt(9, 3), nil},
		{"below a double of the user", typed, cubeAt(11, 1), ErrCubeValue},
		{"Crawford", crawford, cubeAt(9, 2), ErrCubeValue},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := NewEditor(c.doc)
			was := e.Doc.clone()
			err := e.Apply(c.g)
			var bad *BadGesture
			if err == nil || (c.want != nil && !errors.Is(err, c.want)) || (c.want == nil && !errors.As(err, &bad)) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
			if !sameDoc(e.Doc, was) {
				t.Errorf("the document changed: %s", dump(e.Doc))
			}
		})
	}
}

// TestCubeValue_KeptByTheAssistant: a new batch of the assistant replaces its
// Propositions, not the doubles the value asked for: it neither removes nor repeats
// them.
func TestCubeValue_KeptByTheAssistant(t *testing.T) {
	e := NewEditor(passed(t))
	session(t, e, cubeAt(9, 4))
	kept := e.Doc.clone()
	ann := session(t, e, Gesture{Kind: GestureAssistPropose, At: 0, Actions: []Action{}})
	wonFor(t, ann, domain.Black, 4)
	if len(e.Doc.Actions) != len(kept.Actions) {
		t.Errorf("a batch changed %s into %s", dump(kept), dump(e.Doc))
	}
	if before, _ := pairs(t, e.Doc); !equalInts(before, []int{6, 7}) {
		t.Errorf("doubles before %v", before)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestCubeValue_WithdrawnAndAccepted: withdrawing every Proposition keeps the value
// typed; withdrawing one half of a pair takes the pair; accepting in bulk leaves the
// pairs to a lower value typed later.
func TestCubeValue_WithdrawnAndAccepted(t *testing.T) {
	typed := func(t *testing.T) *Editor {
		doc := passed(t)
		doc.Actions[2].Assist = &Assist{State: AssistCheck}
		e := NewEditor(doc)
		session(t, e, cubeAt(9, 4))
		return e
	}

	e := typed(t)
	// The play withdrawn leaves a turn missing: only the cube is looked at.
	ann := session(t, e, Gesture{Kind: GestureAssistWithdraw, At: 0, To: len(e.Doc.Actions)})
	if g := ann.Games[0]; g.PointsWon != 4 {
		t.Errorf("withdrawing every Proposition: %d points, want 4", g.PointsWon)
	}
	if before, _ := pairs(t, e.Doc); len(before) != 2 {
		t.Errorf("withdrawing every Proposition left doubles before %v", before)
	}

	e = typed(t)
	take := 0
	for i, a := range e.Doc.Actions {
		if a.forStatedCube() && a.Kind == KindTake {
			take = i
			break
		}
	}
	ann = session(t, e, Gesture{Kind: GestureAssistWithdraw, At: take, To: take + 1})
	wonFor(t, ann, domain.Black, 2)
	if before, _ := pairs(t, e.Doc); len(before) != 1 {
		t.Errorf("one take withdrawn left doubles before %v", before)
	}

	e = typed(t)
	session(t, e, Gesture{Kind: GestureAssistAccept, To: len(e.Doc.Actions)})
	if e.Doc.Actions[2].Assist != nil {
		t.Error("the other Proposition was not accepted")
	}
	ann = session(t, e, cubeAt(len(e.Doc.Actions)-1, 2))
	wonFor(t, ann, domain.Black, 2)
}
