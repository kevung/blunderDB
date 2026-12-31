package transcription

import (
	"context"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// Until is the slot of the user's roll in the draft as it is once the last batch is
// recorded: the Propositions that batch removes are no longer counted before it.
func TestAssist_UntilIsTheSlotAfterTheLastBatch(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		confirm []int // the rolls the user confirms
		user    int   // the slot of the roll the decoding stops at
	}{
		"decoded up to the roll": {confirm: []int{1, 4}, user: 4},
		"stopped at once":        {confirm: []int{1, 2}, user: 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			doc, trace := filmed(t, 6, 9)
			svc := New(newStore(t), Options{})
			st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
			for _, at := range tc.confirm {
				st = play(t, svc, "", st, []transcript.Gesture{{Kind: transcript.GestureCursorTo, At: at}, {Kind: transcript.GestureValidate}})
			}
			acts := slices.Clone(st.Annotated.Document.Actions)
			want, _ := acts[tc.user].Repere()
			// An old Proposition the video does not show, just before the user's roll.
			old := acts[tc.user-1]
			before, _ := old.Repere()
			at := before + 100
			old.RollTickMS = &at
			if old.Assist == nil {
				old.Assist = acts[0].Assist
			}
			acts = slices.Insert(acts, tc.user, old)

			st = draft(t, svc, doc.Header, acts)
			var until *int
			for b, err := range svc.Assist(context.Background(), "", st.ID, AssistRequest{At: 2, Trace: trace, NoPrior: true}, nil) {
				if err != nil {
					t.Fatal(err)
				}
				if st, err = svc.Apply(context.Background(), "", st.ID, Expect{Revision: st.Revision}, proposal(b)); err != nil {
					t.Fatal(err)
				}
				until = b.Until
			}
			got := st.Annotated.Document.Actions
			if until == nil || *until >= len(got) {
				t.Fatalf("until = %v of %d actions", until, len(got))
			}
			if ms, _ := got[*until].Repere(); got[*until].WhollyProposed() || ms != want {
				t.Errorf("until = %d, an action at %d ms, want the user's roll at %d ms", *until, ms, want)
			}
		})
	}
}
