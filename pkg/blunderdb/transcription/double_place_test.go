package transcription

import (
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist/assisttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// A double and its take written before a roll stay before that roll whatever is decoded
// again: nothing marks the line when they slip between two rolls of the same sides, and a
// cube that changes game makes every score after it wrong.
func TestAssist_ADoubleTakeStaysBeforeItsRoll(t *testing.T) {
	t.Parallel()
	double := func(at int) transcript.Gesture {
		return transcript.Gesture{Kind: transcript.GestureDoubleTakeBefore, At: at}
	}
	correct := func(x *exchange, at int) {
		x.does(transcript.Gesture{Kind: transcript.GestureCursorTo, At: at})
		x.picks(x.plays()[0].Steps)
		x.does(transcript.Gesture{Kind: transcript.GestureValidate})
	}
	for _, c := range []struct {
		name  string
		games []int
		at    int // the roll doubled before
		tells func(x *exchange)
	}{
		{"a correction before it, same side", []int{9}, 6, func(x *exchange) {
			x.does(double(6))
			correct(x, 2)
			x.decode(3)
		}},
		{"a correction before it, the other side", []int{9}, 6, func(x *exchange) {
			x.does(double(6))
			correct(x, 3)
			x.decode(4)
		}},
		{"a correction in the game before", []int{6, 7}, 12, func(x *exchange) {
			x.does(double(12))
			correct(x, 3)
			x.decode(4)
		}},
		{"decoded again from the start", []int{9}, 6, func(x *exchange) {
			x.does(double(6))
			x.decode(0)
		}},
		{"written while a decoding under way has not come to it", []int{9}, 6, func(x *exchange) {
			var late []AssistBatch
			x.batches(2, func(b AssistBatch) { late = append(late, b) })
			x.does(double(6))
			first := late[0]
			first.Actions = first.Actions[:1]
			x.st = play(t, x.svc, "", x.st, []transcript.Gesture{{Kind: transcript.GestureAssistPropose, At: first.At, Actions: first.Actions}})
			x.decode(3)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc, shown := filmedRollsOf(t, c.games...)
			x := newExchange(t, doc, shown, 0)
			x.decode(0)
			before := slices.Clone(x.actions())
			roll := before[c.at]
			c.tells(x)
			got := x.actions()
			d := slices.IndexFunc(got, func(a transcript.Action) bool { return a.Kind == transcript.KindDouble && a.Assist == nil })
			if d < 0 || d+2 >= len(got) || got[d+1].Kind != transcript.KindTake || got[d+1].Assist != nil {
				t.Fatalf("no double and take: %+v", got)
			}
			if d != c.at || got[d].Side != roll.Side || got[d+2].RollTickMS == nil || *got[d+2].RollTickMS != *roll.RollTickMS {
				t.Errorf("the double is at %d before %+v, want %d before %+v", d, got[d+2], c.at, roll)
			}
			// The end the video is closed by depends on who holds the cube.
			if n, want := len(played(got)), len(played(before))+2; n != want {
				t.Errorf("%d actions, want %d", n, want)
			}
			for i := d; i < d+2; i++ {
				if info := x.st.Annotated.Actions[i]; info.RollTickMS != nil || info.TickMS != nil || info.DecisionMS != nil {
					t.Errorf("action %d is shown an instant: %+v", i, info)
				}
			}
		})
	}
}

// The roll a double was written before is deleted: the video gives it back behind the double.
// Where the video no longer shows it, the double stands at the instant it had, and the line
// is marked if what is guessed there puts it on the wrong turn.
func TestAssist_ADoubleTakeWhoseRollGoes(t *testing.T) {
	t.Parallel()
	for _, seen := range []bool{true, false} {
		doc, shown := filmedRollsOf(t, 9)
		x := newExchange(t, doc, shown, 0)
		x.decode(0)
		x.does(transcript.Gesture{Kind: transcript.GestureDoubleTakeBefore, At: 6},
			transcript.Gesture{Kind: transcript.GestureDeleteMany, Slots: []int{8}})
		if !seen {
			if err := x.trace.UnmarshalJSON(assisttest.Trace(slices.Delete(slices.Clone(shown), 6, 7))); err != nil {
				t.Fatal(err)
			}
		}
		x.decode(2)
		got := x.st.Annotated
		d := slices.IndexFunc(got.Actions, func(a transcript.ActionInfo) bool { return a.Kind == transcript.KindDouble })
		if d < 0 || got.Actions[d+1].Kind != transcript.KindTake || got.Inconsistent() == seen {
			t.Fatalf("seen %v: the double is at %d, a mark %v", seen, d, got.Inconsistent())
		}
		before, _ := got.Document.Actions[d-1].Repere()
		after, _ := got.Document.Actions[d+2].Repere()
		if ms := *doc.Actions[6].RollTickMS; before >= ms || after < ms || seen && after != ms {
			t.Errorf("seen %v: the double is between %d and %d, want %d", seen, before, after, ms)
		}
	}
}

// played are the actions but the end of game supposed where the video stops.
func played(actions []transcript.Action) []transcript.Action {
	return slices.DeleteFunc(slices.Clone(actions), func(a transcript.Action) bool {
		return a.Assist != nil && a.Assist.Reason == AssistReasonGameEnd
	})
}
