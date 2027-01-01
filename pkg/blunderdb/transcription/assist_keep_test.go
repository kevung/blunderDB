package transcription

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// gamesFrom is the Actions of each game from game `from` on, as JSON.
func gamesFrom(t *testing.T, ann transcript.Annotated, from int) string {
	t.Helper()
	var games [][]transcript.Action
	for _, g := range ann.Games[from:] {
		games = append(games, ann.Document.Actions[g.First:g.Last+1])
	}
	out, err := json.Marshal(games)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// proposal is the gesture a client records a batch by.
func proposal(b AssistBatch) transcript.Gesture {
	g := transcript.Gesture{Kind: transcript.GestureAssistPropose, At: b.At, Actions: b.Actions}
	if b.To != nil {
		g.To, g.HasTo = *b.To, true
	}
	return g
}

// asked records the batches of one request as a client does, the first `n` only when
// n > 0: the decoding stopped there, as when the user turns the assistant off.
func asked(t *testing.T, svc *Service, st *State, r AssistRequest, n int) *State {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got, seen := st, 0
	for b, err := range svc.Assist(ctx, "", st.ID, r, nil) {
		if err != nil {
			t.Fatal(err)
		}
		g := proposal(b)
		if got, err = svc.Apply(ctx, "", st.ID, Expect{Revision: got.Revision}, g); err != nil {
			t.Fatal(err)
		}
		if seen++; seen == n {
			break
		}
	}
	return got
}

// A batch removes only the Propositions it replaces: decoding again after a correction
// never takes a later game away before its own new Propositions come.
func TestAssist_ABatchRemovesOnlyWhatItReplaces(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		confirm []int // the rolls the user confirms before asking
		batches int
	}{
		"stopped after the first batch": {batches: 1},
		// The decoding stops at the user's roll: what follows it waits for its own request.
		"stopped at a roll of the user": {confirm: []int{4}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			doc, trace := filmed(t, 6, 9)
			svc := New(newStore(t), Options{})
			st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
			if len(st.Annotated.Games) != 2 {
				t.Fatalf("%d games decoded, want 2", len(st.Annotated.Games))
			}
			for _, at := range append([]int{1}, tc.confirm...) {
				st = play(t, svc, "", st, []transcript.Gesture{{Kind: transcript.GestureCursorTo, At: at}, {Kind: transcript.GestureValidate}})
			}
			later := gamesFrom(t, st.Annotated, 1)
			got := asked(t, svc, st, AssistRequest{At: 2, Trace: trace, NoPrior: true}, tc.batches)
			if len(got.Annotated.Games) != 2 {
				t.Fatalf("%d games left, want 2", len(got.Annotated.Games))
			}
			if now := gamesFrom(t, got.Annotated, 1); now != later {
				t.Errorf("the later game changed:\n%s\nwant\n%s", now, later)
			}
		})
	}
}

// A double and its take inserted without a Repère after an old Proposition: the batches
// that replace it are recorded where the decoding put them, each roll once, and the
// game after it stays whole.
func TestAssist_AFactWithoutRepereBehindAnOldProposition(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6, 9)
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
	acts := slices.Clone(st.Annotated.Document.Actions)
	acts[1].Assist = nil
	cube := []transcript.Action{{Side: 1, Kind: transcript.KindDouble}, {Side: 0, Kind: transcript.KindTake}}
	acts = slices.Concat(acts[:5], cube, acts[5:])
	got := asked(t, svc, draft(t, svc, doc.Header, acts), AssistRequest{At: 2, Trace: trace, NoPrior: true}, 0)
	seen := map[int64]int{}
	users := 0
	for i, a := range got.Annotated.Document.Actions {
		if a.HasRoll() {
			ms, _ := a.Repere()
			if seen[ms]++; seen[ms] > 1 {
				t.Errorf("action %d: the roll at %d ms is there twice", i, ms)
			}
		}
		if a.Assist == nil {
			users++
		}
	}
	if users != 3 {
		t.Errorf("%d facts of the user, want 3", users)
	}
	if n := len(got.Annotated.Games); n != 2 {
		t.Errorf("%d games, want 2", n)
	}
	rolls := 0
	for _, a := range st.Annotated.Document.Actions {
		if a.HasRoll() {
			rolls++
		}
	}
	if len(seen) != rolls {
		t.Errorf("%d rolls, want %d", len(seen), rolls)
	}
}

// The match over before the slot, the last batch removes only the Propositions up to
// the user's first roll, as any other does.
func TestAssist_AfterTheEndOfTheMatchTheRuleHolds(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6, 9)
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
	acts := slices.Clone(st.Annotated.Document.Actions)
	acts[9].Assist = nil
	header := doc.Header
	header.MatchLength = 1
	got := asked(t, svc, draft(t, svc, header, acts), AssistRequest{At: 7, Trace: trace, NoPrior: true}, 0)
	if n, want := len(got.Annotated.Document.Actions), len(acts)-2; n != want {
		t.Errorf("%d actions left, want %d: those before the user's roll only go", n, want)
	}
}
