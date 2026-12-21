package transcription

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// said is a gesture and what the panel reads of the draft it leaves.
type said struct {
	Gesture map[string]any         `json:"gesture,omitempty"`
	Moved   transcript.GestureKind `json:"moved,omitempty"`
	Cursor  int                    `json:"cursor"`
	Entry   *transcript.EntryInfo  `json:"entry,omitempty"`
	Actions []transcript.Action    `json:"actions"`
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
	for k, v := range sent {
		if v == nil || k != "Kind" && k != "At" && k != "To" && reflect.ValueOf(v).IsZero() {
			delete(sent, k)
		}
	}
	plays := make([]string, len(st.Annotated.Actions))
	for i, a := range st.Annotated.Actions {
		plays[i] = a.Notation
	}
	return said{sent, st.Moved, st.Annotated.Cursor, st.Annotated.Entry, st.Annotated.Document.Actions, plays}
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

	full := append(append([]transcript.Action{}, m[:2]...), proposed(2, 8)...)
	playOnly := append([]transcript.Action{}, m[:3]...)
	playOnly[2].Assist = &transcript.Assist{State: transcript.AssistCheck, PlayOnly: true}
	closed := append(append([]transcript.Action{}, full...), m[8])

	stories := map[string]struct {
		start []transcript.Action
		does  []transcript.Gesture
	}{
		"otherPlay":       {full, []transcript.Gesture{to(3), pick(4), validate}},
		"otherRoll":       {full, []transcript.Gesture{to(3), die(5), die(2), pick(1), validate}},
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
		"doubled":         {full, []transcript.Gesture{to(8), cube(double, 85000), cube(take, 86000), lot(2, 2, 4), lot(4, 4, 8)}},
		"doubledBetween":  {full, []transcript.Gesture{to(4), kind(transcript.GestureInsertBefore), cube(double, 45000), cube(take, 46000), lot(2, 2, 4), lot(6, 4, 8)}},
		"accepts":         {full, []transcript.Gesture{to(7), {Kind: transcript.GestureAssistAccept, To: 5}}},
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

	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(bytes.ReplaceAll(raw, []byte(`]},{"gesture"`), []byte("]},\n{\"gesture\"")), '\n')
	path := filepath.Join("..", "..", "..", "frontend", "src", "__tests__", "fixtures", "assist-gestures.json")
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
