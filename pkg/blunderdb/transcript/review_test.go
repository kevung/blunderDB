package transcript

import (
	"errors"
	"slices"
	"testing"
)

func reviewAt(ann Annotated, i int) *ReviewItem {
	review := Review(ann)
	for k := range review {
		if review[k].Index == i {
			return &review[k]
		}
	}
	return nil
}

// The review stops on the doubts and nowhere else; what was looked at on its own
// stays in the list as done, so the count does not shrink under the user.
func TestReviewStopsOnDoubtsAndKeepsWhatWasLookedAt(t *testing.T) {
	doc := New(3)
	doc.Actions = proposed(timedMatch(t), AssistSure)
	doc.Actions[3].Assist.State = AssistCheck
	doc.Actions[7].Assist.State = AssistUncertain
	doc.Actions[5].accept(AcceptedOne)
	doc.Actions[6].accept(AcceptedBulk)
	ann := Replay(doc, 0)

	var got []int
	for _, r := range Review(ann) {
		got = append(got, r.Index)
	}
	if !slices.Equal(got, []int{3, 5, 7}) {
		t.Fatalf("review items at %v, want [3 5 7]", got)
	}
	if r := reviewAt(ann, 3); !r.Pending() || r.Reasons[0] != ReviewDoubtful {
		t.Fatalf("a doubtful Proposition is not a pending doubt: %+v", r)
	}
	if r := reviewAt(ann, 5); r == nil || r.Pending() {
		t.Fatalf("a Proposition accepted on its own is not done: %+v", r)
	}
}

func TestReviewStopsOnAHoleAndOnAScoreThatDoesNotFollow(t *testing.T) {
	doc, hole := realMatch(t)
	if r := reviewAt(Replay(doc, 0), hole); r == nil || !slices.Contains(r.Reasons, ReviewHole) {
		t.Fatalf("the missing turn before %d is no stop: %+v", hole, r)
	}
	scored := docOf(3, concat(wonByPass(nil), wonByPass(scoreOf(0, 1)))...)
	if r := reviewAt(Replay(scored, 0), 4); r == nil || !slices.Contains(r.Reasons, ReviewScore) {
		t.Fatalf("a declared score the games do not give is no stop: %+v", r)
	}
}

// silentDraft is a draft of Propositions one second apart but for a minute of
// silence before the Action it returns, a roll its side could double before.
func silentDraft(t *testing.T) (Document, int) {
	t.Helper()
	doc := New(3)
	doc.Actions = proposed(timedMatch(t), AssistSure)
	ann := Replay(doc, 0)
	for i := 4; i < len(doc.Actions); i++ {
		if !ann.Actions[i].MayDouble || !rolls(doc.Actions[i].Kind) || !rolls(doc.Actions[i-1].Kind) || ann.Actions[i].GameIndex != ann.Actions[i-1].GameIndex {
			continue
		}
		for k := i; k < len(doc.Actions); k++ {
			for _, p := range []*int64{doc.Actions[k].RollTickMS, doc.Actions[k].TickMS} {
				if p != nil {
					*p += 60_000
				}
			}
		}
		return doc, i
	}
	t.Fatal("no roll its side could double before")
	return doc, 0
}

func TestReviewStopsOnALongSilenceBeforeAProposition(t *testing.T) {
	doc, at := silentDraft(t)
	ann := Replay(doc, 0)
	for _, r := range Review(ann) {
		want := r.Index == at
		if got := slices.Contains(r.Reasons, ReviewSilence); got != want {
			t.Fatalf("silence at %d: %v, want only at %d", r.Index, got, at)
		}
	}
	if r := reviewAt(ann, at); r == nil {
		t.Fatalf("a minute of silence before %d is no stop", at)
	}

	// What the user wrote, he watched: no suspicion there.
	doc.Actions[at].Assist = nil
	if r := reviewAt(Replay(doc, 0), at); r != nil && r.Pending() {
		t.Fatalf("a silence before the user's own Action is a stop: %+v", r)
	}
}

// The rest is accepted in bulk only once the review is over: no doubt is ever
// accepted unseen, and the acceptance stays one step to undo.
func TestAcceptingTheRestWaitsForTheReview(t *testing.T) {
	doc := New(3)
	doc.Actions = proposed(timedMatch(t), AssistSure)
	doc.Actions[4].Assist.State = AssistCheck
	doc.Cursor = len(doc.Actions)
	ed := NewEditor(doc)
	rest := Gesture{Kind: GestureAssistAccept, To: len(doc.Actions), Reviewed: true}
	if err := ed.Apply(rest); !errors.Is(err, ErrReviewPending) {
		t.Fatalf("the rest accepted with a doubt left: %v", err)
	}
	applyAll(t, ed, Gesture{Kind: GestureCursorTo, At: 4}, Gesture{Kind: GestureValidate, Confirmed: true})
	applyAll(t, ed, rest)
	for i, a := range ed.Doc.Actions {
		want := ProvenanceAcceptedBulk
		if i == 4 {
			want = ProvenanceAcceptedOne
		}
		if a.Provenance() != want {
			t.Fatalf("Action %d is %s, want %s", i, a.Provenance(), want)
		}
	}
	ed.Undo()
	if ed.Doc.Actions[0].Assist == nil {
		t.Fatal("undoing the bulk acceptance leaves it accepted")
	}
}

// A decision confirmed during the review is a fact of the user: a new decoding
// stops at its roll as at any roll the user typed (transcription.firstUserRoll),
// and withdrawing the Propositions leaves it.
func TestAConfirmedStopOutlivesANewDecoding(t *testing.T) {
	doc := New(3)
	doc.Actions = proposed(timedMatch(t), AssistSure)
	doc.Actions[4].Assist.State = AssistCheck
	doc.Cursor = len(doc.Actions)
	ed := NewEditor(doc)
	applyAll(t, ed, Gesture{Kind: GestureCursorTo, At: 4}, Gesture{Kind: GestureValidate, Confirmed: true})
	confirmed := ed.Doc.Actions[4]
	if !confirmed.HasRoll() || confirmed.WhollyProposed() {
		t.Fatalf("the confirmed decision is still the assistant's: %+v", confirmed.Assist)
	}

	applyAll(t, ed, Gesture{Kind: GestureAssistWithdraw, At: 0, To: len(ed.Doc.Actions)})
	if len(ed.Doc.Actions) != 1 || ed.Doc.Actions[0].Provenance() != ProvenanceAcceptedOne {
		t.Fatalf("withdrawing the Propositions left %d Actions, the first %s", len(ed.Doc.Actions), ed.Doc.Actions[0].Provenance())
	}
	if r := reviewAt(ed.Replay(0), 0); r == nil || r.Pending() {
		t.Fatalf("the confirmed decision is a stop again: %+v", r)
	}
}

// A hole stays on the Action as an Inconsistency, but once the user confirmed it
// the review no longer stops there: Enter must move on.
func TestAConfirmedHoleIsDone(t *testing.T) {
	doc, hole := realMatch(t)
	for i := range doc.Actions {
		doc.Actions[i].Assist = &Assist{State: AssistSure}
	}
	if r := reviewAt(Replay(doc, 0), hole); r == nil || !r.Pending() {
		t.Fatalf("a proposed Action after a hole is no pending stop: %+v", r)
	}
	doc.Actions[hole].accept(AcceptedOne)
	r := reviewAt(Replay(doc, 0), hole)
	if r == nil || r.Pending() || !slices.Contains(r.Reasons, ReviewHole) {
		t.Fatalf("a confirmed hole is still pending, or left the list: %+v", r)
	}
}
