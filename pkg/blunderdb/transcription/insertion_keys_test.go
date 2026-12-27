package transcription

import (
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// What the keys of an insertion ask of the engine: a panel's test types them against these
// answers. No decision already written is replaced by what is typed behind an insertion.
func TestInsertion_TheKeysOfAPanel(t *testing.T) {
	doc, _ := filmed(t, 6)
	kind := func(k transcript.GestureKind) transcript.Gesture { return transcript.Gesture{Kind: k} }
	insert, double, take := kind(transcript.GestureInsertBefore), kind(transcript.GestureDouble), kind(transcript.GestureTake)
	forward, validate := kind(transcript.GestureCursorForward), kind(transcript.GestureValidate)
	to := func(at int) transcript.Gesture { return transcript.Gesture{Kind: transcript.GestureCursorTo, At: at} }
	roll := func(x *exchange, a, b int) {
		x.does(transcript.Gesture{Kind: transcript.GestureEnterDie, Die: a}, transcript.Gesture{Kind: transcript.GestureEnterDie, Die: b})
		x.picks(x.plays()[0].Steps)
	}
	out := map[string][]step{}
	for name, tells := range map[string]func(x *exchange){
		"walkedAway": func(x *exchange) {
			x.does(to(2), insert, double, take)
			roll(x, 3, 3)
			x.does(forward)
		},
		// Enter, Backspace, Escape and f have nothing to do on the open slot, and ask nothing.
		"answered": func(x *exchange) {
			x.does(to(2), insert, take)
			roll(x, 3, 3)
			x.does(forward)
		},
		"digitsOnly": func(x *exchange) {
			x.does(to(2), insert)
			roll(x, 4, 2)
			x.does(validate)
			roll(x, 6, 5)
			x.does(validate)
			roll(x, 3, 3)
			x.does(forward)
		},
		"beforeAResignation": func(x *exchange) {
			x.does(transcript.Gesture{Kind: transcript.GestureResign, Level: 1}, to(6), insert, double, take)
			roll(x, 3, 3)
			x.does(forward)
		},
		"clicked": func(x *exchange) {
			x.does(to(2), insert, double, take, to(4))
			roll(x, 3, 3)
		},
	} {
		t.Run(name, func(t *testing.T) {
			x := newExchange(t, doc, nil, 6)
			tells(x)
			now := x.actions()
			for _, a := range doc.Actions[:6] {
				i := slices.IndexFunc(now, func(b transcript.Action) bool {
					return b.Dice == a.Dice && b.Side == a.Side && samePlay(b.Steps, a.Steps)
				})
				if i < 0 {
					t.Fatalf("%+v is gone from %+v", a, now)
				}
				now = now[i+1:]
			}
			if name == "beforeAResignation" && (len(now) != 3 || now[2].Kind != transcript.KindResign) {
				t.Fatalf("the end reads %+v", now)
			}
			out[name] = x.steps
		})
	}
	if !t.Failed() {
		keepFixture(t, "insertion-keys.json", out)
	}
}
