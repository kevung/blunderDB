package transcript

import (
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// A legal match with a Repère on every Action, one second apart: the facts an
// assistant would have read off a video, in their order.
func timedMatch(t *testing.T) []Action {
	t.Helper()
	timedOnce.Do(func() { timedMatchCache = buildTimedMatch(t, 7, 3) })
	out := make([]Action, len(timedMatchCache))
	for i, a := range timedMatchCache {
		out[i] = a.clone()
	}
	return out
}

var (
	timedOnce       sync.Once
	timedMatchCache []Action
)

func buildTimedMatch(t *testing.T, seed int64, length int) []Action {
	out := timed(playLegalMatch(t, seed, length).Doc.Actions)
	if len(out) < 12 {
		t.Fatalf("a match of %d actions is too short for these tests", len(out))
	}
	return out
}

// timed is a clone of as with a Repère on every Action, one second apart.
func timed(as []Action) []Action {
	out := make([]Action, len(as))
	for i, a := range as {
		a = a.clone()
		at := int64(i) * 1000
		if rolls(a.Kind) {
			roll := at
			a.RollTickMS = &roll
		}
		done := at + 500
		a.TickMS = &done
		out[i] = a
	}
	return out
}

// borneOffThenOpened is a game won by its last checker borne off, then the opening
// of the next one.
func borneOffThenOpened(t *testing.T) []Action {
	t.Helper()
	won := borneOffMatch(t).Actions
	next := playLegalMatch(t, 7, 3).Doc.Actions[:6]
	return timed(append(append([]Action{}, won...), next...))
}

func proposed(as []Action, state AssistState) []Action {
	out := make([]Action, len(as))
	for i, a := range as {
		out[i] = a.clone()
		out[i].Assist = &Assist{State: state, Reason: "test"}
	}
	return out
}

// withoutProvenance is the document's Actions with nothing of who wrote them.
func withoutProvenance(as []Action) []Action {
	out := normActions(as)
	for i := range out {
		out[i].Assist, out[i].Accepted = nil, ""
	}
	return out
}

func applyAll(t *testing.T, ed *Editor, gs ...Gesture) {
	t.Helper()
	for _, g := range gs {
		if err := ed.Apply(g); err != nil {
			t.Fatalf("%s: %v", g.Kind, err)
		}
	}
}

// userDraft is a draft holding the facts of `user` as the user typed them,
// Cursor at the end.
func userDraft(match []Action, user ...int) Document {
	doc := New(3)
	for _, i := range user {
		doc.Actions = append(doc.Actions, match[i].clone())
	}
	doc.Cursor = len(doc.Actions)
	return doc
}

// The user's facts are never touched: a Proposition goes around them, by Repère,
// and proposing again replaces only Propositions.
func TestAssistProposeKeepsTheUserFacts(t *testing.T) {
	match := timedMatch(t)
	// The user typed the first five Actions and one further on, skipping two.
	doc := userDraft(match, 0, 1, 2, 3, 4, 7)
	userFacts := normActions(doc.Actions)
	props := proposed([]Action{match[5], match[6], match[8], match[9]}, AssistSure)

	ed := NewEditor(doc)
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 5, Actions: props})

	if got, want := withoutProvenance(ed.Doc.Actions), normActions(match[:10]); !reflect.DeepEqual(got, want) {
		t.Fatalf("merged by Repère:\n%s\nwant\n%s", dumpActions(got), dumpActions(want))
	}
	var kept []Action
	for i, a := range ed.Doc.Actions {
		isUser := i < 5 || i == 7
		if (a.Assist == nil) != isUser {
			t.Errorf("Action %d: assist %+v, a fact of the user: %v", i, a.Assist, isUser)
		}
		if isUser {
			kept = append(kept, a)
		}
	}
	if !reflect.DeepEqual(normActions(kept), userFacts) {
		t.Fatalf("the user's facts changed:\n%s\nwant\n%s", dumpActions(kept), dumpActions(userFacts))
	}
	if ann := ed.Replay(0); ann.Inconsistent() {
		t.Error("a merge of a legal match is marked")
	}

	// Proposing again from 6 drops the Propositions there, and only them.
	again := proposed([]Action{match[8]}, AssistCheck)
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 6, Actions: again})
	want := normActions([]Action{match[0], match[1], match[2], match[3], match[4], match[5], match[7], match[8]})
	if got := withoutProvenance(ed.Doc.Actions); !reflect.DeepEqual(got, want) {
		t.Fatalf("after proposing again:\n%s\nwant\n%s", dumpActions(got), dumpActions(want))
	}
	if p, d := AssistCount(ed.Doc); p != 2 || d != 1 {
		t.Errorf("AssistCount = %d, %d; want 2 Propositions, 1 doubtful", p, d)
	}
}

// A batch decoded again that only measures the chance of error anew writes nothing: no
// step to undo, and the chances first proposed stay. Written for another reason, it
// carries its own.
func TestAssistProposeOfAnotherChanceOnlyWritesNothing(t *testing.T) {
	match := timedMatch(t)
	doc := userDraft(match, 0, 1, 2, 3, 4)
	props := func(wrong float64, state AssistState) []Action {
		out := proposed([]Action{match[5], match[6]}, state)
		for i := range out {
			out[i].Assist.Wrong = wrong
		}
		return out
	}
	ed := NewEditor(doc)
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 5, Actions: props(0.3, AssistCheck)})
	steps, before := len(ed.past), ed.Doc
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 5, Actions: props(0.6, AssistCheck)})
	if len(ed.past) != steps {
		t.Errorf("%d steps to undo, want %d", len(ed.past), steps)
	}
	if !reflect.DeepEqual(ed.Doc.Actions, before.Actions) {
		t.Errorf("the draft changed:\n%s\nwant\n%s", dumpActions(ed.Doc.Actions), dumpActions(before.Actions))
	}
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 5, Actions: props(0.6, AssistUncertain)})
	if len(ed.past) != steps+1 || ed.Doc.Actions[5].Assist.Wrong != 0.6 {
		t.Errorf("%d steps, chance %v; want %d and 0.6", len(ed.past), ed.Doc.Actions[5].Assist.Wrong, steps+1)
	}
}

// A double and a roll at the same instant: the double goes first, whoever wrote it.
func TestAssistProposeDoubleBeforeRollAtTheSameInstant(t *testing.T) {
	match := timedMatch(t)
	doc := userDraft(match, 0, 1)
	at := *match[2].RollTickMS
	user := Action{Side: match[2].Side, Kind: KindChecker, Dice: match[2].Dice, Steps: match[2].Steps, RollTickMS: &at}
	doc.Actions = append(doc.Actions, user)
	dbl := Action{Side: match[2].Side, Kind: KindDouble, TickMS: &at, Assist: &Assist{State: AssistUncertain}}
	out, err := Apply(doc, Gesture{Kind: GestureAssistPropose, At: 2, Actions: []Action{dbl}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Actions[2].Kind != KindDouble || out.Actions[3].Assist != nil {
		t.Fatalf("order %s", dumpActions(out.Actions))
	}
}

// A batch of Propositions is one gesture: undo takes all of it back, redo brings
// it again, and the document before is exactly the one the user left.
func TestAssistUndoTakesBackTheWholeBatch(t *testing.T) {
	match := timedMatch(t)
	doc := userDraft(match, 0, 1, 2)
	ed := NewEditor(doc)
	before := ed.Doc.clone()
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 3, Actions: proposed(match[3:10], AssistSure)})
	after := ed.Doc.clone()
	if !ed.Undo() || !sameDoc(ed.Doc, before) {
		t.Fatalf("undo gave %s, want %s", dump(ed.Doc), dump(before))
	}
	if !ed.Redo() || !sameDoc(ed.Doc, after) {
		t.Fatal("redo does not give the batch back")
	}
	// Accepting in bulk and withdrawing are gestures as well.
	for _, g := range []Gesture{
		{Kind: GestureAssistAccept, To: 6},
		{Kind: GestureAssistWithdraw, At: 0, To: len(ed.Doc.Actions)},
	} {
		prev := ed.Doc.clone()
		applyAll(t, ed, g)
		if !ed.Undo() || !sameDoc(ed.Doc, prev) {
			t.Fatalf("undo of %s does not restore the document", g.Kind)
		}
		applyAll(t, ed, g)
	}
}

// Withdrawing removes Propositions only, one or all of them.
func TestAssistWithdrawOneOrAll(t *testing.T) {
	match := timedMatch(t)
	doc := userDraft(match, 0, 1, 2, 3, 4, 7)
	userFacts := normActions(doc.Actions)
	ed := NewEditor(doc)
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 5, Actions: proposed([]Action{match[5], match[6], match[8]}, AssistSure)})

	applyAll(t, ed, Gesture{Kind: GestureAssistWithdraw, At: 6, To: 7})
	if p, _ := AssistCount(ed.Doc); p != 2 || ed.Doc.Actions[6].Kind != match[7].Kind || ed.Doc.Actions[6].Assist != nil {
		t.Fatalf("withdrawing one: %s", dumpActions(ed.Doc.Actions))
	}
	applyAll(t, ed, Gesture{Kind: GestureAssistWithdraw, At: 0, To: len(ed.Doc.Actions)})
	if !reflect.DeepEqual(normActions(ed.Doc.Actions), userFacts) {
		t.Fatalf("withdrawing all left %s, want the user's facts %s", dumpActions(ed.Doc.Actions), dumpActions(userFacts))
	}
	if ed.Doc.Cursor < 0 || ed.Doc.Cursor > len(ed.Doc.Actions) {
		t.Errorf("Cursor %d out of the document", ed.Doc.Cursor)
	}
}

// playOnly makes the checker plays among picked the assistant's, on rolls the user typed.
func playOnly(doc *Document, picked ...int) {
	for _, i := range picked {
		if a := &doc.Actions[i]; a.Kind == KindChecker {
			a.Assist = &Assist{State: AssistSure, PlayOnly: true}
		}
	}
}

// Where the user typed the roll, withdrawing takes the play and nothing else: the roll,
// its Repère and its place stay, and every game stays the one it was.
func TestAssistWithdrawKeepsTheTypedRolls(t *testing.T) {
	t.Run("games passed", func(t *testing.T) { withdrawTyped(t, 7, timedMatch(t)) })
	t.Run("a game borne off", func(t *testing.T) { withdrawTyped(t, 7, borneOffThenOpened(t)) })
}

func withdrawTyped(t *testing.T, length int, match []Action) {
	doc := New(length)
	for _, a := range match {
		doc.Actions = append(doc.Actions, a.clone())
	}
	doc.Cursor = len(doc.Actions)
	for i := range match {
		if i%5 != 0 {
			playOnly(&doc, i)
		}
	}
	whole := Replay(doc, 0)
	if len(whole.Games) < 2 {
		t.Fatalf("%d game in the match, want several", len(whole.Games))
	}
	for name, g := range map[string]Gesture{
		"all":      {Kind: GestureAssistWithdraw, At: 0, To: len(match)},
		"one":      {Kind: GestureAssistWithdraw, At: 1, To: 2},
		"from one": {Kind: GestureAssistWithdraw, At: 4, To: len(match)},
	} {
		ed := NewEditor(doc)
		applyAll(t, ed, g)
		if len(ed.Doc.Actions) != len(match) {
			t.Fatalf("%s: %d actions left of %d", name, len(ed.Doc.Actions), len(match))
		}
		for i, a := range ed.Doc.Actions {
			was := doc.Actions[i]
			if a.Side != was.Side || a.Dice != was.Dice || !reflect.DeepEqual(a.RollTickMS, was.RollTickMS) || !reflect.DeepEqual(a.TickMS, was.TickMS) {
				t.Fatalf("%s: action %d is %+v, was %+v", name, i, a, was)
			}
			gone := was.Assist != nil && i >= g.At && i < g.To
			if gone != (a.Kind == KindUnrecorded) || gone && (a.Assist != nil || len(a.Steps) > 0) || !gone && !reflect.DeepEqual(a.Steps, was.Steps) {
				t.Errorf("%s: action %d is a %s, was a %s", name, i, a.Kind, was.Kind)
			}
		}
		ann := ed.Replay(0)
		if len(ann.Games) != len(whole.Games) {
			t.Errorf("%s: %d games, want %d", name, len(ann.Games), len(whole.Games))
		}
		for i, a := range ann.Actions {
			if a.OpensGame != whole.Actions[i].OpensGame || a.Score != whole.Actions[i].Score {
				t.Errorf("%s: action %d opens=%v at %v, want %v at %v", name, i, a.OpensGame, a.Score, whole.Actions[i].OpensGame, whole.Actions[i].Score)
			}
			for _, x := range a.Inconsistencies {
				if x.Kind == DoubleTurn {
					t.Errorf("%s: action %d: %s", name, i, x.Detail)
				}
			}
		}
		if !ed.Undo() || !reflect.DeepEqual(ed.Doc.Actions, doc.Actions) {
			t.Errorf("%s: undo does not give everything back", name)
		}
	}
}

// What the decoding proposes goes around a roll the user typed, its play included.
func TestAssistProposeKeepsTheTypedRolls(t *testing.T) {
	match := timedMatch(t)
	doc := userDraft(match, 0, 1, 3)
	playOnly(&doc, 1, 2)
	typed := normActions(doc.Actions)
	ed := NewEditor(doc)
	// A roll half typed over one of them is the user's too.
	applyAll(t, ed, Gesture{Kind: GestureCursorTo, At: 2}, die(5))
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 1, Actions: proposed([]Action{match[2]}, AssistCheck)})
	if e := ed.Doc.Entry; e == nil || e.At != 3 || e.Dice != [2]int{5, 0} {
		t.Errorf("the correction under way is now %+v", e)
	}
	if got := normActions(ed.Doc.Actions); len(got) != 4 || !reflect.DeepEqual([]Action{got[0], got[1], got[3]}, typed) {
		t.Fatalf("proposing left %s, want the typed rolls around action 2", dumpActions(ed.Doc.Actions))
	}
	mine := proposed([]Action{match[2]}, AssistCheck)
	mine[0].Assist.PlayOnly = true
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 1, Actions: mine})
	if !ed.Doc.Actions[2].WhollyProposed() {
		t.Error("a caller passes a Proposition off as a typed roll")
	}
}

// A candidate named by its steps as well is refused when they are another play's.
func TestSelectCandidate_RefusesAnotherPlay(t *testing.T) {
	ed := NewEditor(New(7))
	applyAll(t, ed, Gesture{Kind: GestureEnterDie, Die: 1}, Gesture{Kind: GestureEnterDie, Die: 4})
	plays := Candidates(ed.Doc)
	applyAll(t, ed, Gesture{Kind: GestureSelectCandidate, Candidate: 1, Steps: plays[1].Steps})
	var bad *BadGesture
	if err := ed.Apply(Gesture{Kind: GestureSelectCandidate, Candidate: 1, Steps: plays[2].Steps}); !errors.As(err, &bad) {
		t.Errorf("err = %v, want a BadGesture", err)
	}
}

// Enter accepts a Proposition on its own, a correction makes it the user's, a bulk
// acceptance does neither: only the first two are verified.
func TestAssistAcceptanceAndVerification(t *testing.T) {
	match := timedMatch(t)
	doc := userDraft(match, 0, 1)
	ed := NewEditor(doc)
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: 2, Actions: proposed(match[2:9], AssistCheck)})

	// Enter on the first Proposition, left as it is.
	ed.SeekCursor(2)
	applyAll(t, ed, confirm())
	if a := ed.Doc.Actions[2]; a.Provenance() != ProvenanceAcceptedOne || !a.Verified() {
		t.Fatalf("Enter: provenance %s", a.Provenance())
	}
	if ed.Doc.Cursor != 3 {
		t.Errorf("Enter left the Cursor on %d, want the next decision", ed.Doc.Cursor)
	}

	// A correction in place: the next checker Proposition flipped to the other side.
	ed.SeekCursor(3)
	applyAll(t, ed, Gesture{Kind: GestureFlipSide})
	if a := ed.Doc.Actions[3]; a.Provenance() != ProvenanceUser || !a.Verified() {
		t.Fatalf("flip: provenance %s", a.Provenance())
	}

	// Everything up to 6 in bulk: accepted, not verified.
	applyAll(t, ed, Gesture{Kind: GestureAssistAccept, To: 6})
	for i := 4; i < 6; i++ {
		if a := ed.Doc.Actions[i]; a.Provenance() != ProvenanceAcceptedBulk || a.Verified() {
			t.Errorf("Action %d after a bulk acceptance: %s, verified %v", i, a.Provenance(), a.Verified())
		}
	}
	for i := 6; i < len(ed.Doc.Actions); i++ {
		if a := ed.Doc.Actions[i]; a.Provenance() != ProvenanceProposed || a.Verified() {
			t.Errorf("Action %d beyond the acceptance: %s", i, a.Provenance())
		}
	}
	for i := 0; i < 2; i++ {
		if a := ed.Doc.Actions[i]; a.Provenance() != ProvenanceUser || !a.Verified() {
			t.Errorf("typed Action %d: %s", i, a.Provenance())
		}
	}
}

// Correcting a Proposition's play in place makes it the user's.
func TestAssistCorrectionInPlaceIsTheUsers(t *testing.T) {
	match := timedMatch(t)
	var at int
	for i := 2; i < len(match); i++ {
		if match[i].Kind == KindChecker {
			at = i
			break
		}
	}
	ed := NewEditor(userDraft(match, intsTo(at)...))
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: at, Actions: proposed(match[at:at+3], AssistSure)})
	ed.SeekCursor(at)
	cands := Candidates(ed.Doc)
	pick := -1
	for i, c := range cands {
		if !sameSteps(c.Steps, match[at].Steps) {
			pick = i
			break
		}
	}
	if pick < 0 {
		t.Skip("one candidate only")
	}
	applyAll(t, ed, candidate(pick), confirm())
	if a := ed.Doc.Actions[at]; a.Provenance() != ProvenanceUser || a.Assist != nil {
		t.Fatalf("corrected Proposition: %s", a.Provenance())
	}
	if a := ed.Doc.Actions[at+1]; a.Provenance() != ProvenanceProposed {
		t.Errorf("the next Proposition became %s", a.Provenance())
	}
}

func intsTo(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// A proposed play may state only the board it reaches: the engine finds the steps,
// or keeps the board as an illegal play, marked.
func TestAssistProposeBoardOnly(t *testing.T) {
	match := timedMatch(t)
	at := -1
	for i := 1; i < len(match); i++ {
		if match[i].Kind == KindChecker {
			at = i
			break
		}
	}
	doc := userDraft(match, intsTo(at)...)
	full := Replay(userDraft(match, intsTo(at+1)...), 0)
	reached := full.Actions[at].After

	legal := proposed([]Action{match[at]}, AssistSure)[0]
	legal.Steps = nil
	legal.BoardAfter = &reached
	out, err := Apply(doc, Gesture{Kind: GestureAssistPropose, At: at, Actions: []Action{legal}})
	if err != nil {
		t.Fatal(err)
	}
	got := out.Actions[at]
	if len(got.Steps) == 0 || got.BoardAfter != nil {
		t.Fatalf("legal board: steps %v, board kept %v", got.Steps, got.BoardAfter != nil)
	}
	if ann := Replay(out, 0); ann.Actions[at].After != reached || len(ann.Actions[at].Inconsistencies) > 0 {
		t.Fatalf("the resolved play does not reach the board, or is marked")
	}

	// A board no roll reaches: a checker vanishes from the 24-point.
	bad := reached
	src := 24
	if match[at].Side == domain.White {
		src = 1
	}
	if bad.Points[src].Checkers == 0 {
		t.Skip("no back checker to lose")
	}
	bad.Points[src].Checkers--
	bad.Bearoff[match[at].Side]++
	illegal := legal.clone()
	illegal.BoardAfter = &bad
	out, err = Apply(doc, Gesture{Kind: GestureAssistPropose, At: at, Actions: []Action{illegal}})
	if err != nil {
		t.Fatal(err)
	}
	ann := Replay(out, 0)
	if !hasInconsistency(ann.Actions[at], IllegalMove) {
		t.Fatalf("an unreachable board is not marked: %+v", ann.Actions[at].Inconsistencies)
	}
	if ann.Actions[at].After != bad {
		t.Error("the illegal board is not what the play left")
	}
}

// A gesture that does not say what a Proposition is, or names a range out of the
// document, is refused and changes nothing.
func TestAssistBadGestures(t *testing.T) {
	match := timedMatch(t)
	doc := userDraft(match, 0, 1, 2)
	noAssist := match[3].clone()
	badState := proposed([]Action{match[3]}, "maybe")
	for _, g := range []Gesture{
		{Kind: GestureAssistPropose, At: 3, Actions: []Action{noAssist}},
		{Kind: GestureAssistPropose, At: 3, Actions: badState},
		{Kind: GestureAssistPropose, At: 9, Actions: proposed(match[3:4], AssistSure)},
		{Kind: GestureAssistWithdraw, At: 2, To: 2},
		{Kind: GestureAssistWithdraw, At: 0, To: 9},
		{Kind: GestureAssistAccept, To: -1},
	} {
		out, err := Apply(doc, g)
		var bad *BadGesture
		if !errors.As(err, &bad) {
			t.Errorf("%s %+v: err %v, want a BadGesture", g.Kind, g, err)
		}
		if !sameDoc(out, doc) {
			t.Errorf("refused %s changed the document", g.Kind)
		}
	}
}

// Without a Proposition nothing changes: a version-3 draft reads as written, and
// the Match is the same whoever wrote the Actions; only the verified bit differs.
func TestAssistProvenanceLeavesTheMatchAlone(t *testing.T) {
	match := timedMatch(t)
	v3 := userDraft(match, intsTo(len(match))...)
	v3.FormatVersion = 3
	blob, err := json.Marshal(v3)
	if err != nil {
		t.Fatal(err)
	}
	var read Document
	if err := json.Unmarshal(blob, &read); err != nil {
		t.Fatal(err)
	}
	up := Upgrade(read)
	if up.FormatVersion != FormatVersion || !reflect.DeepEqual(normActions(up.Actions), normActions(v3.Actions)) || up.Cursor != v3.Cursor {
		t.Fatal("a version-3 draft is not read as written")
	}
	plain := Build(up)

	// The same match: the first half typed, the rest proposed, then accepted in bulk.
	half := len(match) / 2
	ed := NewEditor(userDraft(match, intsTo(half)...))
	applyAll(t, ed, Gesture{Kind: GestureAssistPropose, At: half, Actions: proposed(match[half:], AssistSure)})
	proposedParts := Build(ed.Doc)
	applyAll(t, ed, Gesture{Kind: GestureAssistAccept, To: len(ed.Doc.Actions)})
	accepted := Build(ed.Doc)

	for name, p := range map[string]Parts{"proposed": proposedParts, "accepted": accepted} {
		if !reflect.DeepEqual(p.Match, plain.Match) || !reflect.DeepEqual(p.Games, plain.Games) ||
			!reflect.DeepEqual(p.Moves, plain.Moves) || !reflect.DeepEqual(p.Positions, plain.Positions) {
			t.Errorf("%s: the Match differs from the typed one", name)
		}
	}
	verified, unverified := 0, 0
	for _, bits := range plain.Verified {
		for _, v := range bits {
			if !v {
				t.Fatal("a typed move is not verified")
			}
		}
	}
	for id, bits := range accepted.Verified {
		if len(bits) != len(accepted.Moves[id]) {
			t.Fatalf("game %d: %d bits for %d moves", id, len(bits), len(accepted.Moves[id]))
		}
		for _, v := range bits {
			if v {
				verified++
			} else {
				unverified++
			}
		}
	}
	if verified == 0 || unverified == 0 {
		t.Errorf("verified %d, unverified %d: want both", verified, unverified)
	}
}

// The assistant's pick stays the assistant's until the user confirms it,
// whatever ends the turn and whoever sends it.
func TestAssistantsPickIsAPropositionUntilConfirmed(t *testing.T) {
	sure := &Assist{State: AssistSure}
	d := func(n int) Gesture { return Gesture{Kind: GestureEnterDie, Die: n} }
	pick := func(i int) Gesture { return Gesture{Kind: GestureSelectCandidate, Candidate: i} }
	auto := Gesture{Kind: GestureSelectCandidate, Candidate: 2, Assist: sure}
	validate, confirmed := Gesture{Kind: GestureValidate}, Gesture{Kind: GestureValidate, Confirmed: true}
	double, undo := Gesture{Kind: GestureDouble}, Gesture{Kind: "undo"}
	roll := []Gesture{d(3), d(1), pick(0)}
	for name, c := range map[string]struct {
		then []Gesture
		want Provenance
	}{
		"the next roll":                        {[]Gesture{auto, validate, d(4)}, ProvenanceProposed},
		"a double":                             {[]Gesture{auto, double}, ProvenanceProposed},
		"a resignation":                        {[]Gesture{auto, {Kind: GestureResign, Level: 1}}, ProvenanceUser},
		"undone back to the pick, then double": {[]Gesture{auto, {Kind: GestureResign, Level: 1}, undo, double}, ProvenanceProposed},
		"confirmed":                            {[]Gesture{auto, confirmed}, ProvenanceUser},
		"another line picked":                  {[]Gesture{auto, pick(1), validate}, ProvenanceUser},
		"the same line picked":                 {[]Gesture{auto, pick(2), double}, ProvenanceUser},
		"given back to the engine":             {[]Gesture{auto, {Kind: GestureSelectCandidate, Assist: &Assist{}}, double}, ProvenanceUser},
		"the roll typed again":                 {[]Gesture{auto, d(3), d(1), pick(0), validate}, ProvenanceUser},
		"the roll cleared":                     {[]Gesture{auto, {Kind: GestureClearDice}, d(3), d(1), pick(0), validate}, ProvenanceUser},
		"played on the board":                  {[]Gesture{auto, {Kind: GestureEnterPlay, Steps: []domain.CheckerStep{{From: 8, To: 5}, {From: 6, To: 5}}}, validate}, ProvenanceUser},
	} {
		ed := NewEditor(New(7))
		for _, g := range append(append([]Gesture(nil), roll...), c.then...) {
			if g.Kind == "undo" {
				ed.Undo()
			} else if err := ed.Apply(g); err != nil {
				t.Fatalf("%s: %s: %v", name, g.Kind, err)
			}
		}
		if len(ed.Doc.Actions) == 0 {
			t.Fatalf("%s: nothing written", name)
		}
		if got := ed.Doc.Actions[0].Provenance(); got != c.want {
			t.Errorf("%s: the play is %s, want %s", name, got, c.want)
		}
	}

	ed := NewEditor(New(7))
	for _, g := range roll {
		if err := ed.Apply(g); err != nil {
			t.Fatal(err)
		}
	}
	if err := ed.Apply(Gesture{Kind: GestureSelectCandidate, Assist: &Assist{State: "certain"}}); err == nil {
		t.Error("an unknown state is kept")
	}
	for _, wrong := range []float64{-0.1, 1.5} {
		if err := ed.Apply(Gesture{Kind: GestureSelectCandidate, Assist: &Assist{State: AssistCheck, Wrong: wrong}}); err == nil {
			t.Errorf("a chance of error of %v is kept", wrong)
		}
	}
	before := len(ed.past)
	if err := ed.Apply(auto); err != nil {
		t.Fatal(err)
	}
	if len(ed.past) != before {
		t.Error("the assistant's pick costs an undo")
	}
	applyAll(t, ed, Gesture{Kind: GestureClearDice}, Gesture{Kind: GestureEnterDie, Die: 3, TickMS: 61000, HasTick: true}, d(1))
	if e := ed.Replay(0).Entry; e.RollTickMS == nil || *e.RollTickMS != 61000 {
		t.Errorf("the entry does not say when its roll fell: %+v", e)
	}
	applyAll(t, ed, auto)
	if e := ed.Replay(0).Entry; e == nil || e.Assist == nil || e.Assist.State != AssistSure || !e.Assist.PlayOnly {
		t.Errorf("the entry does not say who picked the play: %+v", e)
	}
	for _, g := range []Gesture{d(4), {Kind: GestureClearDice}} {
		if out, err := Apply(ed.Doc, g); err != nil || out.Entry.Assist != nil {
			t.Errorf("%s leaves the pick of the roll before (%v)", g.Kind, err)
		}
	}
	if err := ed.Apply(validate); err != nil {
		t.Fatal(err)
	}
	for _, g := range []Gesture{{Kind: GestureCursorTo, At: 0}, {Kind: GestureSelectCandidate, Candidate: 1, Assist: sure}, validate} {
		if err := ed.Apply(g); err != nil {
			t.Fatal(err)
		}
	}
	if a := ed.Doc.Actions[0]; a.Provenance() != ProvenanceUser {
		t.Errorf("a correction in place is %s", a.Provenance())
	}
}

// A play the engine's prior changed is always to look at again, whoever proposes it:
// neither the Reason nor the play seen goes with a sure state.
func TestAssist_APlayThePriorChangedIsNeverSure(t *testing.T) {
	doc := New(7)
	refused := func(err error) bool {
		var bad *BadGesture
		return errors.As(err, &bad)
	}
	for _, a := range []Assist{{State: AssistSure, Reason: AssistReasonPrior}, {State: AssistSure, Seen: "13/10 6/5"}} {
		action := Action{Side: 0, Kind: KindUnrecorded, Dice: [2]int{3, 1}, Assist: &a}
		if _, err := Apply(doc, Gesture{Kind: GestureAssistPropose, Actions: []Action{action}}); !refused(err) {
			t.Errorf("assist_propose %+v: %v", a, err)
		}
		typed := doc
		var err error
		for _, die := range []int{3, 1} {
			if typed, err = Apply(typed, Gesture{Kind: GestureEnterDie, Die: die}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := Apply(typed, Gesture{Kind: GestureSelectCandidate, Assist: &a}); !refused(err) {
			t.Errorf("select_candidate %+v: %v", a, err)
		}
		a.State = AssistCheck
		picked, err := Apply(typed, Gesture{Kind: GestureSelectCandidate, Assist: &a})
		if err != nil {
			t.Fatal(err)
		}
		if picked, err = Apply(picked, Gesture{Kind: GestureDouble}); err != nil {
			t.Fatal(err)
		}
		want := a
		want.PlayOnly = true
		if got := picked.Actions[0].Assist; got == nil || *got != want {
			t.Errorf("select_candidate %+v writes %+v", want, got)
		}
		if _, err := Apply(doc, Gesture{Kind: GestureAssistPropose, Actions: []Action{action}}); err != nil {
			t.Errorf("assist_propose %+v: %v", a, err)
		}
	}
}

// Undo and redo say what they went over, a batch landed under a roll being typed included;
// any other press says nothing.
func TestUndoSaysWhatItTookBack(t *testing.T) {
	match := timedMatch(t)
	ed := NewEditor(userDraft(match, 0, 1))
	applyAll(t, ed,
		Gesture{Kind: GestureEnterDie, Die: 5},
		Gesture{Kind: GestureAssistPropose, At: 2, Actions: proposed(match[2:6], AssistSure)})
	var got []GestureKind
	for ed.Undo() {
		got = append(got, ed.Moved())
	}
	for ed.Redo() {
		got = append(got, ed.Moved())
	}
	want := []GestureKind{GestureEnterDie, GestureAssistPropose, GestureAssistPropose, GestureEnterDie}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("went over %v, want %v", got, want)
	}
	if ed.Redo() || ed.Moved() != "" {
		t.Errorf("a redo of nothing went over %q", ed.Moved())
	}
}

// A withdrawal that takes away the Action a cleared entry was on leaves no empty step
// behind it: the first undo gives the Proposition back.
func TestAssistWithdrawUnderAClearedEntryUndoesAtOnce(t *testing.T) {
	doc := New(7)
	roll := firstCandidate(t, doc, domain.Black, 3, 1)
	roll.Assist = &Assist{State: AssistSure}
	e := NewEditor(doc)
	applyAll(t, e,
		Gesture{Kind: GestureAssistPropose, At: 0, Actions: []Action{roll}},
		Gesture{Kind: GestureCursorTo, At: 0},
		Gesture{Kind: GestureClearDice},
		Gesture{Kind: GestureAssistWithdraw, At: 0, To: 1})
	if len(e.Doc.Actions) != 0 {
		t.Fatalf("withdrawn, %s", dump(e.Doc))
	}
	if !e.Undo() || len(e.Doc.Actions) != 1 || e.Doc.Actions[0].Assist == nil {
		t.Errorf("undone once, %s; want the Proposition back", dump(e.Doc))
	}
}

// With HasTo only the Propositions before To go: To 0 at slot 0 replaces nothing, unlike a
// gesture without it, which replaces them all.
func TestAssistProposeReplacesOnlyUpToTo(t *testing.T) {
	match := timedMatch(t)
	doc := Document{Header: userDraft(match).Header}
	first, err := Apply(doc, Gesture{Kind: GestureAssistPropose, At: 0, Actions: proposed(match[:4], AssistSure)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		g    Gesture
		want int
	}{
		{Gesture{Kind: GestureAssistPropose, At: 0, HasTo: true}, 4},
		{Gesture{Kind: GestureAssistPropose, At: 0, To: 2, HasTo: true}, 2},
		{Gesture{Kind: GestureAssistPropose, At: 0}, 0},
	} {
		out, err := Apply(first, tc.g)
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Actions) != tc.want {
			t.Errorf("%+v leaves %d actions, want %d", tc.g, len(out.Actions), tc.want)
		}
	}
	if _, err := Apply(first, Gesture{Kind: GestureAssistPropose, At: 2, To: 1, HasTo: true}); err == nil {
		t.Error("a To before At is accepted")
	}
}

// A cube action typed behind a proposed roll, without an instant of its own, stays
// behind that roll whatever instant decoding it again gives the roll.
func TestAssistProposeKeepsACubeActionBehindItsRoll(t *testing.T) {
	match := timedMatch(t)
	if !rolls(match[2].Kind) || !rolls(match[3].Kind) || match[3].Side == match[2].Side {
		t.Fatalf("match starts %s, want two rolls of both sides", dumpActions(match[:4]))
	}
	for _, shift := range []int64{-300, 0, 300} {
		doc := Document{Header: userDraft(match).Header}
		first, err := Apply(doc, Gesture{Kind: GestureAssistPropose, At: 0, Actions: proposed(match[:6], AssistSure)})
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range []Gesture{{Kind: GestureCursorTo, At: 2}, {Kind: GestureInsertAfter},
			{Kind: GestureDouble, Side: match[3].Side, HasSide: true}, {Kind: GestureTake}} {
			if first, err = Apply(first, g); err != nil {
				t.Fatalf("%s: %v", g.Kind, err)
			}
		}
		if first.Actions[3].Kind != KindDouble || first.Actions[4].Kind != KindTake {
			t.Fatalf("typed in place: %s", dumpActions(first.Actions))
		}
		// Placed, never timed: no duration is measured from an instant nobody saw.
		if a := first.Actions[3]; a.TickMS != nil || a.RollTickMS == nil {
			t.Fatalf("the double typed in place has TickMS %v, RollTickMS %v", a.TickMS, a.RollTickMS)
		}
		if hasInconsistency(Replay(first, 0).Actions[3], DoubleTurn) {
			t.Fatalf("the cube typed behind its roll is already a double turn: %s", dumpActions(first.Actions))
		}
		again := proposed(match[:6], AssistSure)
		for i := range again {
			for _, ms := range []*int64{again[i].RollTickMS, again[i].TickMS} {
				if ms != nil {
					*ms += shift
				}
			}
		}
		out, err := Apply(first, Gesture{Kind: GestureAssistPropose, At: 0, Actions: again})
		if err != nil {
			t.Fatal(err)
		}
		if out.Actions[3].Kind != KindDouble || out.Actions[4].Kind != KindTake {
			t.Errorf("shift %d: order %s", shift, dumpActions(out.Actions))
		}
		for i, a := range Replay(out, 0).Actions {
			if hasInconsistency(a, DoubleTurn) {
				t.Errorf("shift %d: action %d is a double turn", shift, i)
			}
		}
	}
}

// A roll the video did not show is proposed at the instant before the next one seen;
// decoding again may see it, seconds later. What the user typed behind it stays there.
func TestAssistProposeKeepsACubeActionBehindAnInferredRoll(t *testing.T) {
	match := timedMatch(t)
	at := func(as []Action, ms ...int64) []Action {
		out := proposed(as, AssistSure)
		for i := range out {
			out[i].RollTickMS, out[i].TickMS = nil, nil
			if i == 2 && ms[i] < 0 {
				inferred := -ms[i]
				out[i].TickMS = &inferred
				continue
			}
			roll := ms[i]
			out[i].RollTickMS = &roll
		}
		return out
	}
	doc := Document{Header: userDraft(match).Header}
	first, err := Apply(doc, Gesture{Kind: GestureAssistPropose, At: 0, Actions: at(match[:5], 0, 5000, -10000, 20000, 25000)})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []Gesture{{Kind: GestureCursorTo, At: 2}, {Kind: GestureInsertAfter},
		{Kind: GestureDouble, Side: match[3].Side, HasSide: true}, {Kind: GestureTake}} {
		if first, err = Apply(first, g); err != nil {
			t.Fatalf("%s: %v", g.Kind, err)
		}
	}
	out, err := Apply(first, Gesture{Kind: GestureAssistPropose, At: 0, Actions: at(match[:5], 0, 5000, 14000, 20000, 25000)})
	if err != nil {
		t.Fatal(err)
	}
	if out.Actions[3].Kind != KindDouble || out.Actions[4].Kind != KindTake {
		t.Errorf("order %s", dumpActions(out.Actions))
	}
}

// Correcting what was typed in place keeps what places it: an ending retyped as
// another ending stays behind the roll it was written behind.
func TestCorrectingAnEndingTypedInPlaceKeepsItsPlace(t *testing.T) {
	match := timedMatch(t)
	for name, tc := range map[string]struct {
		typed []Gesture
		at    int
	}{
		"a resignation retyped": {[]Gesture{{Kind: GestureResign, Level: 1}}, 3},
		"a pass retyped as a resignation": {[]Gesture{
			{Kind: GestureDouble, Side: match[3].Side, HasSide: true}, {Kind: GesturePass}}, 4},
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := Apply(Document{Header: userDraft(match).Header},
				Gesture{Kind: GestureAssistPropose, At: 0, Actions: proposed(match[:6], AssistSure)})
			if err != nil {
				t.Fatal(err)
			}
			gs := append([]Gesture{{Kind: GestureCursorTo, At: 2}, {Kind: GestureInsertAfter}}, tc.typed...)
			gs = append(gs, Gesture{Kind: GestureCursorTo, At: tc.at}, Gesture{Kind: GestureCorrect},
				Gesture{Kind: GestureResign, Level: 2})
			for _, g := range gs {
				if doc, err = Apply(doc, g); err != nil {
					t.Fatalf("%s: %v", g.Kind, err)
				}
			}
			if a := doc.Actions[tc.at]; a.Kind != KindResign || a.Level != 2 || a.RollTickMS == nil || a.TickMS != nil {
				t.Fatalf("the corrected ending is %+v", a)
			}
		})
	}
}

// A roll timed again takes along every action written before it by its instant, an
// ending as a cube action.
func TestTimingARollAgainTakesAlongTheEndingBeforeIt(t *testing.T) {
	match := timedMatch(t)
	doc, err := Apply(Document{Header: userDraft(match).Header},
		Gesture{Kind: GestureAssistPropose, At: 0, Actions: proposed(match[:6], AssistSure)})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []Gesture{{Kind: GestureCursorTo, At: 2}, {Kind: GestureInsertAfter},
		{Kind: GestureResign, Level: 1}, {Kind: GestureCursorTo, At: 4},
		{Kind: GestureSetTimecode, RollTickMS: 3200, HasRollTick: true}} {
		if doc, err = Apply(doc, g); err != nil {
			t.Fatalf("%s: %v", g.Kind, err)
		}
	}
	if a := doc.Actions[3]; a.Kind != KindResign || a.RollTickMS == nil || *a.RollTickMS != 3200 {
		t.Fatalf("the ending before the roll timed again is %+v", a)
	}
}
