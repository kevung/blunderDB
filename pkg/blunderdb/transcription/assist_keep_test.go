package transcription

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// gamesFrom is the Actions of each game from game `from` on, as JSON: what must not
// move when the user corrects an earlier game.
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

// A correction in the first game decodes that game again, never the next ones: their
// Propositions stay as they were, even when the decoding is stopped after its first
// batch, as when the user turns the assistant off.
func TestAssist_ACorrectionKeepsTheLaterGames(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6, 9)
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
	if len(st.Annotated.Games) != 2 {
		t.Fatalf("%d games decoded, want 2", len(st.Annotated.Games))
	}
	// The user confirms the third play of the first game: what follows it is asked again.
	st = play(t, svc, "", st, []transcript.Gesture{{Kind: transcript.GestureCursorTo, At: 2}, {Kind: transcript.GestureValidate}})
	later := gamesFrom(t, st.Annotated, 1)

	t.Run("stopped after the first batch", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		got := st
		for b, err := range svc.Assist(ctx, "", st.ID, AssistRequest{At: 3, Trace: trace, NoPrior: true, KeepLaterGames: true}, nil) {
			if err != nil {
				t.Fatal(err)
			}
			if got, err = svc.Apply(ctx, "", st.ID, Expect{Revision: got.Revision}, transcript.Gesture{Kind: transcript.GestureAssistPropose, At: b.At, To: b.To, Actions: b.Actions}); err != nil {
				t.Fatal(err)
			}
			break
		}
		if len(got.Annotated.Games) != 2 {
			t.Fatalf("%d games left, want 2", len(got.Annotated.Games))
		}
		if now := gamesFrom(t, got.Annotated, 1); now != later {
			t.Errorf("the later games changed:\n%s\nwant\n%s", now, later)
		}
	})
	t.Run("decoded to the end of its game", func(t *testing.T) {
		got, last := assisted(t, svc, st, AssistRequest{At: 3, Trace: trace, NoPrior: true, KeepLaterGames: true})
		sameFacts(t, got.Annotated.Document.Actions, st.Annotated.Document.Actions)
		if now := gamesFrom(t, got.Annotated, 1); now != later {
			t.Errorf("the later games changed:\n%s\nwant\n%s", now, later)
		}
		if !last.Kept || last.Until != nil {
			t.Errorf("the last batch says %+v: the decoding stops at the next game, and nothing is to be asked after it", last)
		}
	})
}
