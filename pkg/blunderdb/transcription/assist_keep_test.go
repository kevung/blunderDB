package transcription

import (
	"context"
	"encoding/json"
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
