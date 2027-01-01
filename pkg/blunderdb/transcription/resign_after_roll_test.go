package transcription

import (
	"context"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// A roll the assistant proposed, said by the user to be followed by a resignation:
// decoding the video again, from anywhere before that roll, proposes nothing after it in
// its game, keeps the resignation and leaves the next game as it was.
func TestAssist_ARollThenAResignationSurvivesDecodingAgain(t *testing.T) {
	t.Parallel()
	for _, from := range []int{0, 2, 3} {
		doc, trace := filmed(t, 6, 9)
		svc := New(newStore(t), Options{})
		st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
		if len(st.Annotated.Games) != 2 || st.Annotated.Games[0].Last < 5 {
			t.Fatalf("decoded %+v, want two games, the first past slot 4", st.Annotated.Games)
		}
		later := gamesFrom(t, st.Annotated, 1)
		roll := st.Annotated.Document.Actions[3]
		st = play(t, svc, "", st, []transcript.Gesture{{Kind: transcript.GestureResignAfterRoll, At: 3, Level: 2}})
		ended := gamesFrom(t, st.Annotated, 0)

		got := asked(t, svc, st, AssistRequest{At: from, Trace: trace, NoPrior: true}, 0)
		ann := got.Annotated
		if len(ann.Games) != 2 {
			t.Fatalf("from %d: %d games, want 2", from, len(ann.Games))
		}
		acts := ann.Document.Actions
		g := ann.Games[0]
		if g.Last != 4 || acts[3].Kind != transcript.KindUnrecorded || acts[3].Dice != roll.Dice || acts[3].Assist != nil {
			t.Errorf("from %d: the roll is %+v, its game ends at %d", from, acts[3], g.Last)
		}
		if r := acts[4]; r.Kind != transcript.KindResign || r.Side != roll.Side || r.Level != 2 || r.Assist != nil {
			t.Errorf("from %d: the resignation is %+v", from, r)
		}
		if g.Winner != 1-roll.Side || g.PointsWon != 2 {
			t.Errorf("from %d: the game is %+v", from, g)
		}
		if now := gamesFrom(t, ann, 1); now != later {
			t.Errorf("from %d: the next game changed:\n%s\nwant\n%s", from, now, later)
		}
		if from == 3 {
			if now := gamesFrom(t, ann, 0); now != ended {
				t.Errorf("from the roll itself the draft changed:\n%s\nwant\n%s", now, ended)
			}
		}
	}
}

// A roll placed by TickMS alone, as a roll the video missed is proposed: after the
// gesture it is still placed, so decoding again from before it keeps what comes before,
// and from the next game finds where to start.
func TestAssist_ARollPlacedByItsPlayThenAResignation(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6, 9)
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
	acts := slices.Clone(st.Annotated.Document.Actions)
	acts[3].TickMS, acts[3].RollTickMS = acts[3].RollTickMS, nil
	st = draft(t, svc, doc.Header, acts)
	later := gamesFrom(t, st.Annotated, 1)
	st = play(t, svc, "", st, []transcript.Gesture{{Kind: transcript.GestureResignAfterRoll, At: 3, Level: 1}})

	got := asked(t, svc, st, AssistRequest{At: 1, Trace: trace, NoPrior: true}, 0)
	if g := got.Annotated.Games[0]; g.Last != 4 || got.Annotated.Document.Actions[4].Kind != transcript.KindResign {
		t.Errorf("from before the roll: the first game is %s", gamesFrom(t, got.Annotated, 0))
	}
	if now := gamesFrom(t, got.Annotated, 1); now != later {
		t.Errorf("the next game changed:\n%s\nwant\n%s", now, later)
	}
	ctx := context.Background()
	for _, err := range svc.Assist(ctx, "", got.ID, AssistRequest{At: 5, Trace: trace, NoPrior: true}, nil) {
		if err != nil {
			t.Fatalf("from the next game: %v", err)
		}
	}
}
