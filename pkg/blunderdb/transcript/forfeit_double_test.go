package transcript

import (
	"errors"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/matrender"
)

// pendingDoubleDoc is a 5-point match where White has doubled after Black's first
// play and nobody has answered.
func pendingDoubleDoc(t *testing.T) Document {
	t.Helper()
	doc := docOf(5)
	doc.Actions = append(doc.Actions, firstCandidate(t, doc, domain.Black, 6, 3))
	doc.Actions = append(doc.Actions, Action{Side: domain.White, Kind: KindDouble})
	doc.Cursor = len(doc.Actions)
	return doc
}

// TestForfeitAnswersAPendingDouble: with no side given, the forfeit is the
// answerer's. The doubler wins what brings them to the match length, and nothing
// follows.
func TestForfeitAnswersAPendingDouble(t *testing.T) {
	doc := pendingDoubleDoc(t)
	out, err := Apply(doc, Gesture{Kind: GestureForfeit})
	if err != nil {
		t.Fatal(err)
	}
	last := out.Actions[len(out.Actions)-1]
	if last.Kind != KindForfeit || last.Side != domain.Black {
		t.Fatalf("last Action = %s by %d, want a forfeit by Black", last.Kind, last.Side)
	}
	ann := Replay(out, 0)
	if !ann.Finished || ann.Winner != domain.White || ann.Score != [2]int{0, 5} {
		t.Fatalf("finished %v, winner %d, score %v; want the match to White 0-5", ann.Finished, ann.Winner, ann.Score)
	}
	if _, err := Apply(out, Gesture{Kind: GestureTake}); err == nil {
		t.Error("an answer after the forfeit was accepted")
	}
}

// TestResignAnswersAPendingDoubleAtTheCubeBeforeTheOffer: a resignation is worth
// the cube as it stood before the offer, as a pass is.
func TestResignAnswersAPendingDoubleAtTheCubeBeforeTheOffer(t *testing.T) {
	for level := 1; level <= 3; level++ {
		out, err := Apply(pendingDoubleDoc(t), Gesture{Kind: GestureResign, Level: level})
		if err != nil {
			t.Fatal(err)
		}
		if last := out.Actions[len(out.Actions)-1]; last.Side != domain.Black {
			t.Fatalf("level %d: resigned by %d, want Black", level, last.Side)
		}
		ann := Replay(out, 0)
		if ann.Score != [2]int{0, level} {
			t.Errorf("level %d: score %v; want White +%d", level, ann.Score, level)
		}
	}
}

// TestMATOfAForfeitFacingADouble: the game ends on the doubler's offer, then their
// win, with no Takes or Drops.
func TestMATOfAForfeitFacingADouble(t *testing.T) {
	out, err := Apply(pendingDoubleDoc(t), Gesture{Kind: GestureForfeit})
	if err != nil {
		t.Fatal(err)
	}
	m, games, moves := MatchParts(out)
	mat := matrender.Render(m, games, moves)
	if strings.Contains(mat, "Takes") || strings.Contains(mat, "Drops") {
		t.Errorf("an answer was written:\n%s", mat)
	}
	lines := strings.Split(strings.TrimRight(mat, "\n"), "\n")
	n := len(lines)
	if n < 2 || !strings.Contains(lines[n-2], "Doubles => 2") || !strings.Contains(lines[n-1], "Wins 5 points and the match") {
		t.Fatalf("want a double then the win and the match:\n%s", mat)
	}
	// Both cells sit in the doubler's column (White, the right one).
	if i := strings.Index(lines[n-2], "Doubles"); i < 20 {
		t.Errorf("double in the left column:\n%s", mat)
	}
	if i := strings.Index(lines[n-1], "Wins"); i < 20 {
		t.Errorf("win in the left column:\n%s", mat)
	}
}

// TestForfeitGestureGivesTheMatchUp: the gesture records a KindForfeit, not a
// resignation — a resignation of the same game at 5 away would leave the match
// open at 1-0 — and is timed, undone and closes the document like a won match.
func TestForfeitGestureGivesTheMatchUp(t *testing.T) {
	doc := docOf(5)
	doc.Actions = append(doc.Actions, firstCandidate(t, doc, domain.Black, 6, 3))
	doc.Cursor = len(doc.Actions)
	e := NewEditor(doc)
	if err := e.Apply(at(Gesture{Kind: GestureForfeit, HasSide: true, Side: domain.White}, 42000)); err != nil {
		t.Fatal(err)
	}
	last := e.Doc.Actions[len(e.Doc.Actions)-1]
	if last.Kind != KindForfeit || last.Side != domain.White {
		t.Fatalf("last Action = %s by %d, want a forfeit by White", last.Kind, last.Side)
	}
	if !sameMS(last.TickMS, ms(42000)) {
		t.Errorf("forfeit Repère = %s, want 42000", show(last.TickMS))
	}
	ann := Replay(e.Doc, 0)
	if !ann.Finished || ann.Winner != domain.Black || ann.Score != [2]int{5, 0} {
		t.Fatalf("finished %v, winner %d, score %v; want the match to Black 5-0", ann.Finished, ann.Winner, ann.Score)
	}
	for _, g := range []Gesture{{Kind: GestureEnterDie, Die: 6}, {Kind: GestureResign, Level: 1}, {Kind: GestureForfeit}} {
		if _, err := Apply(e.Doc, g); !errors.Is(err, ErrMatchOver) {
			t.Errorf("%s after the forfeit: err = %v, want ErrMatchOver", g.Kind, err)
		}
	}
	if !e.Undo() || len(e.Doc.Actions) != 1 || Replay(e.Doc, 0).Finished {
		t.Fatalf("undo left %d actions, finished %v", len(e.Doc.Actions), Replay(e.Doc, 0).Finished)
	}
}

// TestForfeitGestureDefaultsToTheSideOnRoll: without a side, the forfeit is the
// side to act's, as a resignation is.
func TestForfeitGestureDefaultsToTheSideOnRoll(t *testing.T) {
	doc := docOf(0)
	doc.Actions = append(doc.Actions, firstCandidate(t, doc, domain.Black, 6, 3))
	doc.Cursor = len(doc.Actions)
	out, err := Apply(doc, Gesture{Kind: GestureForfeit})
	if err != nil {
		t.Fatal(err)
	}
	ann := Replay(out, 0)
	if got := out.Actions[len(out.Actions)-1].Side; got != domain.White {
		t.Errorf("forfeit by %d, want White, on roll", got)
	}
	if !ann.Finished || ann.Winner != domain.Black || ann.Score != [2]int{1, 0} {
		t.Errorf("money: finished %v, winner %d, score %v; want a single to Black, over", ann.Finished, ann.Winner, ann.Score)
	}
}
