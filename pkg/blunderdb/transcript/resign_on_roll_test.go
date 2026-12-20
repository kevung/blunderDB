package transcript

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/matrender"
)

// TestResignOnARollNobodyValidated holds who resigns: the side that rolled while its
// play is not validated, the next one once it is.
func TestResignOnARollNobodyValidated(t *testing.T) {
	resign := Gesture{Kind: GestureResign, Level: 2}
	for name, typed := range map[string][]Gesture{
		"the roll alone":         {die(6), die(2)},
		"the play preselected":   {die(6), die(2), candidate(0)},
		"a play picked":          {die(6), die(2), candidate(2)},
		"a play off the rules":   {die(6), die(2), {Kind: GestureEnterPlay, Steps: []domain.CheckerStep{{From: 1, To: 9}}, BoardAfter: &domain.Board{}}},
		"the assistant's choice": {die(6), die(2), {Kind: GestureSelectCandidate, Candidate: 1, Assist: &Assist{State: AssistSure}}},
	} {
		for _, end := range []Gesture{resign, {Kind: GestureForfeit}} {
			t.Run(name+"/"+string(end.Kind), func(t *testing.T) {
				e := NewEditor(typedMatch(t, 7))
				n := len(e.Doc.Actions)
				play(t, e, typed...)
				before, side := e.Doc.clone(), e.Doc.Entry.Side
				if got := e.Replay(e.From()).ResignSide; got != side {
					t.Errorf("player %d is named, player %d rolled", got+1, side+1)
				}
				play(t, e, end)
				if len(e.Doc.Actions) != n+2 {
					t.Fatalf("%d actions, want %d", len(e.Doc.Actions), n+2)
				}
				roll, last := e.Doc.Actions[n], e.Doc.Actions[n+1]
				if roll.Kind != KindUnrecorded || roll.Side != side || roll.Dice != [2]int{6, 2} || len(roll.Steps) != 0 || roll.BoardAfter != nil {
					t.Errorf("the roll is %+v", roll)
				}
				if string(last.Kind) != string(end.Kind) || last.Side != side || last.Level != end.Level {
					t.Errorf("the resignation is %+v", last)
				}
				ann := e.Replay(e.From())
				if ann.Inconsistent() || ann.Games[0].Winner != opponent(side) {
					t.Errorf("inconsistent %v, winner %d", ann.Inconsistent(), ann.Games[0].Winner)
				}
				if !e.Undo() || !reflect.DeepEqual(e.Doc, before) {
					t.Errorf("undo gives %+v, want %+v", e.Doc, before)
				}
			})
		}
	}

	t.Run("validated, the next player resigns", func(t *testing.T) {
		e := NewEditor(typedMatch(t, 7))
		play(t, e, die(6), die(2), candidate(0))
		side := e.Doc.Entry.Side
		play(t, e, confirm(), resign)
		n := len(e.Doc.Actions)
		if a := e.Doc.Actions[n-2]; a.Kind != KindChecker || a.Side != side {
			t.Errorf("the play is %+v", a)
		}
		if a := e.Doc.Actions[n-1]; a.Kind != KindResign || a.Side != opponent(side) {
			t.Errorf("the resignation is %+v", a)
		}
	})

	t.Run("the roll keeps its instant, the resignation has its own", func(t *testing.T) {
		e := NewEditor(typedMatch(t, 7))
		n := len(e.Doc.Actions)
		play(t, e, Gesture{Kind: GestureEnterDie, Die: 6, TickMS: 4000, HasTick: true}, die(2), candidate(0),
			Gesture{Kind: GestureResign, Level: 1, TickMS: 9000, HasTick: true})
		roll, last := e.Doc.Actions[n], e.Doc.Actions[n+1]
		if roll.RollTickMS == nil || *roll.RollTickMS != 4000 || roll.TickMS != nil || last.TickMS == nil || *last.TickMS != 9000 {
			t.Errorf("roll %v %v, resignation %v", roll.RollTickMS, roll.TickMS, last.TickMS)
		}
	})

	t.Run("a play not written down stays marked when the other side resigns", func(t *testing.T) {
		e := NewEditor(typedMatch(t, 7))
		n := len(e.Doc.Actions)
		play(t, e, die(6), die(2), candidate(0), resign)
		side := e.Doc.Actions[n].Side
		e.Doc.Actions[n+1].Side = opponent(side)
		if ann := Replay(e.Doc, 0); !slices.ContainsFunc(ann.Actions[n].Inconsistencies, func(f Inconsistency) bool { return f.Kind == UnrecordedMove }) {
			t.Errorf("%+v", ann.Actions[n].Inconsistencies)
		}
	})

	t.Run("the opening roll names who resigns", func(t *testing.T) {
		e := NewEditor(New(5))
		play(t, e, die(2), die(5), candidate(0), resign)
		if a := e.Doc.Actions; len(a) != 2 || a[0].Side != domain.White || a[1].Side != domain.White || a[0].Dice != [2]int{2, 5} {
			t.Errorf("%+v", a)
		}
	})

	t.Run("a client that names the other side had the play made", func(t *testing.T) {
		e := NewEditor(typedMatch(t, 7))
		play(t, e, die(6), die(2), candidate(0))
		side := e.Doc.Entry.Side
		play(t, e, Gesture{Kind: GestureResign, Level: 1, HasSide: true, Side: opponent(side)})
		n := len(e.Doc.Actions)
		if a := e.Doc.Actions; a[n-2].Kind != KindChecker || a[n-1].Side != opponent(side) {
			t.Errorf("%+v", a[n-2:])
		}
	})

	t.Run("a written play stands, its roll retyped does not", func(t *testing.T) {
		e := NewEditor(typedMatch(t, 7))
		n := len(e.Doc.Actions)
		play(t, e, Gesture{Kind: GestureCursorBack}, resign)
		if a := e.Doc.Actions; len(a) != n+1 || a[n-1].Kind != KindChecker || a[n].Side == a[n-1].Side {
			t.Errorf("on the last play: %+v", a[n-1:])
		}
		e = NewEditor(typedMatch(t, 7))
		play(t, e, Gesture{Kind: GestureCursorBack}, die(6), die(6), resign)
		if a := e.Doc.Actions; len(a) != n+1 || a[n-1].Kind != KindUnrecorded || a[n].Side != a[n-1].Side {
			t.Errorf("its roll retyped: %+v", a[n-1:])
		}
	})
}

// TestResignOnARollTravelsThroughTheMAT reads the roll and who resigned back from the
// file the Match is exported to.
func TestResignOnARollTravelsThroughTheMAT(t *testing.T) {
	for _, first := range [][]Gesture{{die(6), die(2), candidate(0)}, {die(6), die(2), candidate(0), confirm(), die(4), die(1), candidate(0)}} {
		e := NewEditor(typedMatch(t, 7))
		play(t, e, first...)
		play(t, e, Gesture{Kind: GestureResign, Level: 2})
		text := matrender.Render(MatchParts(e.Doc))
		if !strings.Contains(text, ": ???") || !strings.Contains(text, "Wins 2 points") {
			t.Fatalf("the .mat says\n%s", text)
		}
		back, err := FromMAT(text)
		if err != nil {
			t.Fatal(err)
		}
		n, m := len(e.Doc.Actions), len(back.Actions)
		for i := 1; i <= 2; i++ {
			want, got := e.Doc.Actions[n-i], back.Actions[m-i]
			if got.Kind != want.Kind || got.Side != want.Side || got.Dice != want.Dice || got.Level != want.Level {
				t.Errorf("read back %+v, want %+v", got, want)
			}
		}
		if Replay(back, 0).Inconsistent() {
			t.Error("the match read back is marked")
		}
	}
}
