package transcription

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist"
	"github.com/kevung/blunderdb/pkg/blunderdb/assist/assisttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// said is a gesture and what the panel reads of the draft it leaves.
type said struct {
	Gesture  map[string]any         `json:"gesture,omitempty"`
	Revision int64                  `json:"revision"`
	Moved    transcript.GestureKind `json:"moved,omitempty"`
	Cursor   int                    `json:"cursor"`
	Entry    *transcript.EntryInfo  `json:"entry,omitempty"`
	// Expects and Side are what the end of the document awaits, and from whom.
	Expects string              `json:"expects"`
	Side    int                 `json:"side"`
	Actions []transcript.Action `json:"actions"`
	// Plays are the notations of the Actions.
	Plays []string `json:"plays"`
}

// saidOf keeps of the gesture the fields it sets, as the panel sends it.
func saidOf(t *testing.T, g *transcript.Gesture, st *State) said {
	t.Helper()
	var sent map[string]any
	raw, err := json.Marshal(g)
	if err == nil {
		err = json.Unmarshal(raw, &sent)
	}
	if err != nil {
		t.Fatal(err)
	}
	delete(sent, "Header")
	for k, v := range sent {
		if v == nil || k != "Kind" && k != "At" && k != "To" && reflect.ValueOf(v).IsZero() {
			delete(sent, k)
		}
	}
	plays := make([]string, len(st.Annotated.Actions))
	for i, a := range st.Annotated.Actions {
		plays[i] = a.Notation
	}
	return said{sent, st.Revision, st.Moved, st.Annotated.Cursor, st.Annotated.Entry, string(st.Annotated.Next.Expects), st.Annotated.Next.Side, st.Annotated.Document.Actions, plays}
}

// The gestures a decoding meets, on a draft of two rolls typed and six proposed, and the
// documents the engine answers: the panel's tests replay them, so that what they say of a
// change is what the engine does, never a document written by hand.
func TestAssist_GesturesAPanelMeets(t *testing.T) {
	doc, _ := filmed(t, 9)
	m := doc.Actions
	proposed := func(from, to int) []transcript.Action {
		out := make([]transcript.Action, 0, to-from)
		for i := from; i < to; i++ {
			a := m[i]
			a.Assist = &transcript.Assist{State: transcript.AssistSure}
			if i == 5 {
				a.Assist = &transcript.Assist{State: transcript.AssistCheck, Reason: "test"}
			}
			out = append(out, a)
		}
		return out
	}
	lot := func(at, from, to int) transcript.Gesture {
		return transcript.Gesture{Kind: transcript.GestureAssistPropose, At: at, Actions: proposed(from, to)}
	}
	other := func(from, to int) transcript.Gesture {
		g := lot(from, from, to)
		for i := range g.Actions {
			g.Actions[i].Dice = [2]int{6, 6}
			g.Actions[i].Kind, g.Actions[i].Steps = transcript.KindUnrecorded, nil
		}
		return g
	}
	to := func(at int) transcript.Gesture { return transcript.Gesture{Kind: transcript.GestureCursorTo, At: at} }
	kind := func(k transcript.GestureKind) transcript.Gesture { return transcript.Gesture{Kind: k} }
	die := func(d int) transcript.Gesture { return transcript.Gesture{Kind: transcript.GestureEnterDie, Die: d} }
	pick := func(i int) transcript.Gesture {
		return transcript.Gesture{Kind: transcript.GestureSelectCandidate, Candidate: i}
	}
	rollAt := func(ms int64) transcript.Gesture {
		return transcript.Gesture{Kind: transcript.GestureSetTimecode, HasRollTick: true, RollTickMS: ms}
	}
	validate, undo, redo := kind(transcript.GestureValidate), kind(transcript.GestureUndo), kind(transcript.GestureRedo)
	cube := func(k transcript.GestureKind, ms int64) transcript.Gesture {
		return transcript.Gesture{Kind: k, HasTick: true, TickMS: ms}
	}
	double, take := transcript.GestureDouble, transcript.GestureTake
	withdraw := func(from, to int) transcript.Gesture {
		return transcript.Gesture{Kind: transcript.GestureAssistWithdraw, At: from, To: to}
	}

	restated := lot(2, 2, 8)
	for i := range restated.Actions {
		restated.Actions[i].Assist = &transcript.Assist{State: transcript.AssistUncertain}
	}

	full := append(append([]transcript.Action{}, m[:2]...), proposed(2, 8)...)
	playOnly := append([]transcript.Action{}, m[:3]...)
	playOnly[2].Assist = &transcript.Assist{State: transcript.AssistCheck, PlayOnly: true}
	closed := append(append([]transcript.Action{}, full...), m[8])

	stories := map[string]struct {
		start []transcript.Action
		does  []transcript.Gesture
	}{
		"otherPlay":       {full, []transcript.Gesture{to(3), pick(4), validate}},
		"otherRoll":       {full, []transcript.Gesture{to(3), die(5), die(2), pick(0), pick(1), validate}},
		"correctUser":     {full, []transcript.Gesture{to(1), pick(4), validate}},
		"insert":          {full, []transcript.Gesture{to(3), kind(transcript.GestureInsertBefore), die(5), die(2), pick(1), validate}},
		"confirm":         {full, []transcript.Gesture{to(3), validate, undo, redo}},
		"bulk":            {full, []transcript.Gesture{{Kind: transcript.GestureAssistAccept, To: 4}, undo, redo}},
		"withdrawOne":     {full, []transcript.Gesture{withdraw(3, 4), undo, redo}},
		"withdrawAll":     {full, []transcript.Gesture{withdraw(0, 8)}},
		"playOnly":        {playOnly, []transcript.Gesture{withdraw(2, 3)}},
		"playOnlyConfirm": {playOnly, []transcript.Gesture{to(2), validate}},
		"proposedTime":    {full, []transcript.Gesture{to(3), rollAt(*m[3].RollTickMS + 200)}},
		"userTime":        {full, []transcript.Gesture{to(1), rollAt(*m[1].RollTickMS + 200)}},
		"lateTime":        {closed, []transcript.Gesture{to(8), rollAt(*m[8].RollTickMS + 200)}},
		"deleteUser":      {full, []transcript.Gesture{to(1), kind(transcript.GestureDelete), undo}},
		"deleteProposed":  {full, []transcript.Gesture{to(3), kind(transcript.GestureDelete), undo, redo}},
		"firstLot":        {m[:2], []transcript.Gesture{lot(2, 2, 6), lot(6, 6, 8), undo, undo, redo}},
		"sameStart":       {full, []transcript.Gesture{lot(2, 2, 4), lot(4, 4, 8), undo, undo}},
		"sameWhole":       {full, []transcript.Gesture{lot(2, 2, 8)}},
		"otherLot":        {full, []transcript.Gesture{other(2, 4), undo}},
		"pickedUnderLot":  {full, []transcript.Gesture{to(3), pick(4), lot(2, 2, 4), undo}},
		"dieUnderLot":     {full, []transcript.Gesture{to(3), die(5), lot(2, 2, 4), die(2)}},
		"typedAtTheEnd":   {full, []transcript.Gesture{to(8), die(5), die(2), pick(1), validate}},
		"recalculation":   {full, []transcript.Gesture{to(1), pick(4), validate, lot(2, 2, 4), undo, undo, redo, redo}},
		"doubled":         {full, []transcript.Gesture{cube(double, 85000), cube(take, 86000), to(1), pick(4), validate, lot(2, 2, 4), lot(4, 4, 8)}},
		"doubledBetween":  {full, []transcript.Gesture{to(4), kind(transcript.GestureInsertBefore), cube(double, 45000), cube(take, 46000), lot(2, 2, 4), lot(6, 4, 8)}},
		"corrections":     {full, []transcript.Gesture{to(3), pick(4), validate, to(1), pick(4), validate}},
		"closedCorrected": {closed, []transcript.Gesture{to(1), pick(4), validate}},
		"unsureLot":       {full, []transcript.Gesture{to(1), pick(4), validate, restated}},
		"restated":        {full, []transcript.Gesture{restated, undo}},
		"deletePlayOnly":  {playOnly, []transcript.Gesture{to(2), kind(transcript.GestureDelete)}},
		"accepts":         {full, []transcript.Gesture{to(7), {Kind: transcript.GestureAssistAccept, To: 5}, to(5)}},
	}
	out := map[string][]said{}
	for name, story := range stories {
		svc := New(newStore(t), Options{})
		st := draft(t, svc, doc.Header, story.start)
		answers := []said{saidOf(t, nil, st)}
		for _, g := range story.does {
			st = play(t, svc, "", st, []transcript.Gesture{g})
			answers = append(answers, saidOf(t, &g, st))
		}
		out[name] = answers
	}

	// A cube decision the user typed outlives every batch, where its Repère puts it.
	for name, at := range map[string]int{"doubled": 8, "doubledBetween": 4} {
		as := out[name][len(out[name])-1].Actions
		if len(as) != 10 || as[at].Kind != transcript.KindDouble || as[at+1].Kind != transcript.KindTake || as[at].Assist != nil {
			t.Errorf("%s: %+v at %d after the batches", name, as[at], at)
		}
	}

	keepFixture(t, "assist-gestures.json", out)
}

// keepFixture compares what the engine said with the file the frontend tests read,
// rewritten under -update-fixtures; a gesture a line, for the diffs.
func keepFixture(t *testing.T, name string, said any) {
	t.Helper()
	raw, err := json.Marshal(said)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(bytes.ReplaceAll(raw, []byte(`]},{"`), []byte("]},\n{\"")), '\n')
	path := filepath.Join("..", "..", "..", "frontend", "src", "__tests__", "fixtures", name)
	if *updateFixtures {
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	kept, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(kept, []byte("\r\n"), []byte("\n")), raw) {
		t.Errorf("%s is stale: run this test with -update-fixtures", path)
	}
}

// step is one exchange of a correction: a gesture of the user and its answer, with the
// plays of the roll the Cursor is then on; or a decoding asked from a slot, each batch
// and the draft it leaves.
type step struct {
	said
	Candidates []Candidate   `json:"candidates,omitempty"`
	At         *int          `json:"at,omitempty"`
	Batches    []AssistBatch `json:"batches,omitempty"`
	After      []said        `json:"after,omitempty"`
}

// The dice and the board of one roll are misread, and what is proposed after it starts
// from a wrong board; or the video misses the roll, the assistant fills the gap at an
// instant of its own and the user, who saw it fall later, inserts it. The user corrects that one
// roll, and the decoding that starts over right after it gives the match as it was played. The panel's test replays the user's keys against these
// answers and has to ask for the same decodings: neither side stands on a double alone.
func TestAssist_ACorrectionGivesTheRestOfTheMatchBack(t *testing.T) {
	const wrong = 3
	out := map[string][]step{}
	for _, name := range []string{"misread", "missed"} {
		t.Run(name, func(t *testing.T) {
			doc, shown := filmedRollsOf(t, 9)
			if name == "misread" {
				pos := domain.Position{Board: shown[wrong].Before, PlayerOnRoll: doc.Actions[wrong].Side, DecisionType: domain.CheckerAction, Dice: [2]int{6, 2}}
				shown[wrong].Dice = pos.Dice
				shown[wrong+1].Before = domain.LegalMoves(&pos)[0].Result.Board
			} else {
				shown = slices.Delete(shown, wrong, wrong+1)
			}
			trace := assist.Trace{}
			if err := trace.UnmarshalJSON(assisttest.Trace(shown)); err != nil {
				t.Fatal(err)
			}
			svc := New(newStore(t), Options{})
			st := draft(t, svc, doc.Header, nil)
			steps := []step{{said: saidOf(t, nil, st)}}
			decode := func(at int) {
				s := step{At: &at}
				for b, err := range svc.Assist(context.Background(), "", st.ID, AssistRequest{At: at, Trace: trace, NoPrior: true}, nil) {
					if err != nil {
						t.Fatal(err)
					}
					st = play(t, svc, "", st, []transcript.Gesture{{Kind: transcript.GestureAssistPropose, At: b.At, Actions: b.Actions}})
					s.Batches = append(s.Batches, b)
					s.After = append(s.After, saidOf(t, nil, st))
				}
				s.said = saidOf(t, nil, st)
				steps = append(steps, s)
			}
			plays := func() []Candidate {
				if e := st.Annotated.Entry; e == nil || e.Dice[1] == 0 {
					return nil
				}
				c, err := svc.Candidates(context.Background(), "", st.ID, "", 0, nil)
				if err != nil {
					t.Fatal(err)
				}
				return c.Candidates
			}
			does := func(g transcript.Gesture) {
				st = play(t, svc, "", st, []transcript.Gesture{g})
				steps = append(steps, step{said: saidOf(t, &g, st), Candidates: plays()})
			}

			decode(0)
			if name == "misread" {
				got, want := st.Annotated.Actions, transcript.Replay(doc, 0).Actions
				if len(got) <= wrong+1 || got[wrong].After == want[wrong].After || got[wrong+1].After == want[wrong+1].After {
					t.Fatal("the decoding was right without a correction, or right again at once")
				}
			}

			truth := doc.Actions[wrong]
			does(transcript.Gesture{Kind: transcript.GestureCursorTo, At: wrong})
			first := transcript.Gesture{Kind: transcript.GestureEnterDie, Die: truth.Dice[0]}
			second := transcript.Gesture{Kind: transcript.GestureEnterDie, Die: truth.Dice[1]}
			validate := transcript.Gesture{Kind: transcript.GestureValidate}
			if name == "missed" {
				does(transcript.Gesture{Kind: transcript.GestureInsertBefore})
				tick := *truth.RollTickMS + 1800
				first.HasTick, first.TickMS = true, tick
				second.HasTick, second.TickMS = true, tick
				validate.HasTick, validate.TickMS = true, tick
			}
			does(first)
			does(second)
			at := slices.IndexFunc(plays(), func(c Candidate) bool { return samePlay(c.Steps, truth.Steps) })
			if at < 0 {
				t.Fatal("the play is not among those of the roll")
			}
			does(transcript.Gesture{Kind: transcript.GestureSelectCandidate, Candidate: at, Steps: plays()[at].Steps})
			does(validate)

			decode(wrong + 1)
			sameFacts(t, st.Annotated.Document.Actions, doc.Actions[:8])
			for i, a := range st.Annotated.Document.Actions {
				if (i == wrong) != (a.Assist == nil) {
					t.Errorf("action %d: %+v", i, a.Assist)
				}
			}
			out[name] = steps
		})
	}
	if !t.Failed() {
		keepFixture(t, "assist-recalc.json", out)
	}
}
