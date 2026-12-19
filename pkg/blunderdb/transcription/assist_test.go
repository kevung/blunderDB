package transcription

import (
	"context"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// typedActions are four checker plays typed in a draft of their own: the facts
// the assistant proposes in the tests below.
func typedActions(t *testing.T, svc *Service) []transcript.Action {
	t.Helper()
	st, err := svc.Create(context.Background(), "1", transcript.Header{MatchLength: 7})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range [][2]int{{6, 3}, {5, 4}, {4, 2}, {6, 5}} {
		st = play(t, svc, "1", st, checkerAction(d[0], d[1]))
	}
	return st.Annotated.Document.Actions
}

// From the draft to the Match: the list counts the Propositions and the
// doubtful ones, Finish keeps one verified bit per Move, and reopening the
// Match gives back an unverified Move accepted in bulk.
func TestAssistProvenanceSurvivesTheMatch(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	svc := New(store, Options{})
	facts := typedActions(t, svc)

	st, err := svc.Create(ctx, "1", transcript.Header{MatchLength: 7, Player1: "Alice", Player2: "Bob"})
	if err != nil {
		t.Fatal(err)
	}
	st = play(t, svc, "1", st, checkerAction(6, 3))
	props := make([]transcript.Action, 0, 3)
	for i, a := range facts[1:] {
		state := transcript.AssistSure
		if i == 2 {
			state = transcript.AssistUncertain
		}
		a.Assist = &transcript.Assist{State: state, Reason: "test"}
		props = append(props, a)
	}
	st = play(t, svc, "1", st, []transcript.Gesture{{Kind: transcript.GestureAssistPropose, At: 1, Actions: props}})

	summary := func() Summary {
		t.Helper()
		list, err := svc.List(ctx, "1")
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range list {
			if s.ID == st.ID {
				return s
			}
		}
		t.Fatal("the draft is not listed")
		return Summary{}
	}
	if s := summary(); s.Proposals != 3 || s.Doubtful != 1 {
		t.Fatalf("list: %d Propositions, %d doubtful; want 3, 1", s.Proposals, s.Doubtful)
	}

	// Enter on the first, the second in bulk, the third left unread.
	st = play(t, svc, "1", st, []transcript.Gesture{
		{Kind: transcript.GestureCursorTo, At: 1},
		{Kind: transcript.GestureValidate},
		{Kind: transcript.GestureAssistAccept, To: 3},
	})
	if s := summary(); s.Proposals != 1 || s.Doubtful != 1 {
		t.Fatalf("list after acceptance: %d Propositions, %d doubtful; want 1, 1", s.Proposals, s.Doubtful)
	}
	res, err := svc.Finish(ctx, "1", st.ID, Expect{Session: st.SessionID, Revision: st.Revision})
	if err != nil {
		t.Fatal(err)
	}
	bits, err := store.(storage.MoveVerificationProvider).MoveVerifications().MatchVerification(ctx, "1", res.MatchID)
	if err != nil {
		t.Fatal(err)
	}
	var got []bool
	for _, b := range bits {
		got = append(got, b.Verified)
	}
	if want := []bool{true, true, false, false}; !reflect.DeepEqual(got, want) {
		t.Fatalf("verified bits %v, want %v (typed, Enter, bulk, unread)", got, want)
	}

	// Reopened, the two unverified Moves come back accepted in bulk, and
	// finishing again keeps exactly the same bits.
	re, _, err := svc.EditMatch(ctx, "1", res.MatchID)
	if err != nil {
		t.Fatal(err)
	}
	var prov []transcript.Provenance
	for _, a := range re.Annotated.Document.Actions {
		prov = append(prov, a.Provenance())
	}
	want := []transcript.Provenance{transcript.ProvenanceUser, transcript.ProvenanceUser,
		transcript.ProvenanceAcceptedBulk, transcript.ProvenanceAcceptedBulk}
	if !reflect.DeepEqual(prov, want) {
		t.Fatalf("reopened provenance %v, want %v", prov, want)
	}
	if _, err := svc.Finish(ctx, "1", re.ID, Expect{Session: re.SessionID, Revision: re.Revision}); err != nil {
		t.Fatal(err)
	}
	again, err := store.(storage.MoveVerificationProvider).MoveVerifications().MatchVerification(ctx, "1", res.MatchID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, bits) {
		t.Errorf("bits after a second finish %+v, want %+v", again, bits)
	}
}

// materialize writes the bits finish would: a Match written in one call is
// no source of unverified moves passed off as unknown.
func TestMaterializeWritesTheVerifiedBits(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	svc := New(store, Options{})
	actions := typedActions(t, svc)
	actions[2].Accepted = transcript.AcceptedBulk
	actions[3].Assist = &transcript.Assist{State: transcript.AssistCheck}
	res, err := svc.Materialize(ctx, "1", transcript.Header{MatchLength: 7}, actions)
	if err != nil {
		t.Fatal(err)
	}
	bits, err := store.(storage.MoveVerificationProvider).MoveVerifications().MatchVerification(ctx, "1", res.MatchID)
	if err != nil {
		t.Fatal(err)
	}
	var got []bool
	for _, b := range bits {
		got = append(got, b.Verified)
	}
	if want := []bool{true, true, false, false}; !reflect.DeepEqual(got, want) {
		t.Fatalf("materialised bits %v, want %v", got, want)
	}
}
