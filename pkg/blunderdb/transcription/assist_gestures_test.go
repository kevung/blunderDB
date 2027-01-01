package transcription

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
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
	// Doubles are the slots of the rolls their side could double before.
	Doubles []int `json:"doubles,omitempty"`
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
	var doubles []int
	for i, a := range st.Annotated.Actions {
		plays[i] = a.Notation
		if a.MayDouble {
			doubles = append(doubles, i)
		}
	}
	return said{sent, st.Revision, st.Moved, st.Annotated.Cursor, st.Annotated.Entry, string(st.Annotated.Next.Expects), st.Annotated.Next.Side, st.Annotated.Document.Actions, plays, doubles}
}

// The gestures a decoding meets, on a draft of two rolls typed and six proposed, and the
// documents the engine answers: the panel's tests replay them, so that what they say of a
// change is what the engine does, never a document written by hand.
func TestAssist_GesturesAPanelMeets(t *testing.T) {
	t.Parallel()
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
		"deleteTyped":     {full, []transcript.Gesture{{Kind: transcript.GestureDeleteMany, Slots: []int{0, 1}}, undo, redo}},
		"deleteMixed":     {full, []transcript.Gesture{{Kind: transcript.GestureDeleteMany, Slots: []int{4, 1, 3}}, undo, redo}},
		"deleteCorrected": {full, []transcript.Gesture{to(3), pick(4), {Kind: transcript.GestureDeleteMany, Slots: []int{1}}}},
		"deleteBehind":    {full, []transcript.Gesture{to(0), pick(4), {Kind: transcript.GestureDeleteMany, Slots: []int{1}}}},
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
		"doubledBefore":   {full, []transcript.Gesture{{Kind: transcript.GestureDoubleTakeBefore, At: 4}, undo, redo}},
		"resignedOnRoll":  {full, []transcript.Gesture{{Kind: transcript.GestureResignAfterRoll, At: 3, Level: 2}, undo, redo}},
		"corrections":     {full, []transcript.Gesture{to(3), pick(4), validate, to(1), pick(4), validate}},
		"closedCorrected": {closed, []transcript.Gesture{to(1), pick(4), validate}},
		"unsureLot":       {full, []transcript.Gesture{to(1), pick(4), validate, restated}},
		"restated":        {full, []transcript.Gesture{restated, undo}},
		"deletePlayOnly":  {playOnly, []transcript.Gesture{to(2), kind(transcript.GestureDelete)}},
		"accepts":         {full, []transcript.Gesture{to(7), {Kind: transcript.GestureAssistAccept, To: 5}, to(5)}},
		"deleteAccepted":  {full, []transcript.Gesture{to(7), {Kind: transcript.GestureAssistAccept, To: 5}, to(5), to(4), kind(transcript.GestureDelete), kind(transcript.GestureDelete), undo}},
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
// plays of the roll the Cursor is then on; a decoding asked from a slot, each batch
// and the draft it leaves; or a decoding the user overtakes, whose batches come Late, at
// the step that says Comes, or never.
type step struct {
	said
	Candidates []Candidate   `json:"candidates,omitempty"`
	At         *int          `json:"at,omitempty"`
	Batches    []AssistBatch `json:"batches,omitempty"`
	After      []said        `json:"after,omitempty"`
	Late       []AssistBatch `json:"late,omitempty"`
	Comes      bool          `json:"comes,omitempty"`
}

// exchange records what a panel and the Service say to each other over a draft: the
// panel's test replays the user's keys against these answers and has to ask for the same
// decodings, so that neither side stands on a double alone.
type exchange struct {
	t     *testing.T
	svc   *Service
	st    *State
	trace assist.Trace
	steps []step
}

func newExchange(t *testing.T, doc transcript.Document, shown []assisttest.Roll, typed int) *exchange {
	t.Helper()
	x := &exchange{t: t, svc: New(newStore(t), Options{})}
	if err := x.trace.UnmarshalJSON(assisttest.Trace(shown)); err != nil {
		t.Fatal(err)
	}
	x.st = draft(t, x.svc, doc.Header, doc.Actions[:typed])
	x.steps = []step{{said: saidOf(t, nil, x.st)}}
	return x
}

func (x *exchange) batches(at int, each func(AssistBatch)) {
	x.t.Helper()
	for b, err := range x.svc.Assist(context.Background(), "", x.st.ID, AssistRequest{At: at, Trace: x.trace, NoPrior: true}, nil) {
		if err != nil {
			x.t.Fatal(err)
		}
		each(b)
	}
}

func (x *exchange) decode(at int) {
	x.t.Helper()
	s := step{At: &at}
	x.batches(at, func(b AssistBatch) {
		x.st = play(x.t, x.svc, "", x.st, []transcript.Gesture{proposal(b)})
		s.Batches = append(s.Batches, b)
		s.After = append(s.After, saidOf(x.t, nil, x.st))
	})
	s.said = saidOf(x.t, nil, x.st)
	x.steps = append(x.steps, s)
}

// overtaken is a decoding asked from a slot and not over when the user goes on.
func (x *exchange) overtaken(at int) {
	x.t.Helper()
	s := step{said: saidOf(x.t, nil, x.st), At: &at}
	x.batches(at, func(b AssistBatch) { s.Late = append(s.Late, b) })
	x.steps = append(x.steps, s)
}

// comes is the first batch of the overtaken decoding reaching the panel.
func (x *exchange) comes() {
	x.steps = append(x.steps, step{said: saidOf(x.t, nil, x.st), Comes: true})
}

func (x *exchange) plays() []Candidate {
	x.t.Helper()
	if e := x.st.Annotated.Entry; e == nil || e.Dice[1] == 0 {
		return nil
	}
	c, err := x.svc.Candidates(context.Background(), "", x.st.ID, "", 0, nil)
	if err != nil {
		x.t.Fatal(err)
	}
	return c.Candidates
}

func (x *exchange) does(gs ...transcript.Gesture) {
	x.t.Helper()
	for _, g := range gs {
		x.st = play(x.t, x.svc, "", x.st, []transcript.Gesture{g})
		x.steps = append(x.steps, step{said: saidOf(x.t, &g, x.st), Candidates: x.plays()})
	}
}

func (x *exchange) picks(steps []domain.CheckerStep) {
	x.t.Helper()
	plays := x.plays()
	at := slices.IndexFunc(plays, func(c Candidate) bool { return samePlay(c.Steps, steps) })
	if at < 0 {
		x.t.Fatal("the play is not among those of the roll")
	}
	x.does(transcript.Gesture{Kind: transcript.GestureSelectCandidate, Candidate: at, Steps: plays[at].Steps})
}

func (x *exchange) actions() []transcript.Action { return x.st.Annotated.Document.Actions }

// The dice and the board of one roll are misread, and what is proposed after it starts
// from a wrong board; or the video misses the roll, the assistant fills the gap at an
// instant of its own and the user, who saw it fall later, inserts it. The user corrects
// that one roll, and the decoding that starts over right after it gives the match as it
// was played.
func TestAssist_ACorrectionGivesTheRestOfTheMatchBack(t *testing.T) {
	t.Parallel()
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
			x := newExchange(t, doc, shown, 0)
			x.decode(0)
			if name == "misread" {
				got, want := x.st.Annotated.Actions, transcript.Replay(doc, 0).Actions
				if len(got) <= wrong+1 || got[wrong].After == want[wrong].After || got[wrong+1].After == want[wrong+1].After {
					t.Fatal("the decoding was right without a correction, or right again at once")
				}
			}

			truth := doc.Actions[wrong]
			x.does(transcript.Gesture{Kind: transcript.GestureCursorTo, At: wrong})
			first := transcript.Gesture{Kind: transcript.GestureEnterDie, Die: truth.Dice[0]}
			second := transcript.Gesture{Kind: transcript.GestureEnterDie, Die: truth.Dice[1]}
			validate := transcript.Gesture{Kind: transcript.GestureValidate}
			if name == "missed" {
				x.does(transcript.Gesture{Kind: transcript.GestureInsertBefore})
				tick := *truth.RollTickMS + 1800
				first.HasTick, first.TickMS = true, tick
				second.HasTick, second.TickMS = true, tick
				validate.HasTick, validate.TickMS = true, tick
			}
			x.does(first, second)
			x.picks(truth.Steps)
			x.does(validate)

			x.decode(wrong + 1)
			sameFacts(t, x.actions(), doc.Actions[:8])
			for i, a := range x.actions() {
				if (i == wrong) != (a.Assist == nil) {
					t.Errorf("action %d: %+v", i, a.Assist)
				}
			}
			out[name] = x.steps
		})
	}
	if !t.Failed() {
		keepFixture(t, "assist-recalc.json", out)
	}
}

// A double the user types among Propositions, on one, or at the end: nothing can be
// decoded after it before its answer, and everything is once it has one. Undone, the
// decoding starts from where it was.
func TestAssist_ADoubleOfTheUserWaitsForItsAnswer(t *testing.T) {
	t.Parallel()
	to4, insert := transcript.Gesture{Kind: transcript.GestureCursorTo, At: 4}, transcript.Gesture{Kind: transcript.GestureInsertBefore}
	undo, redo := transcript.Gesture{Kind: transcript.GestureUndo}, transcript.Gesture{Kind: transcript.GestureRedo}
	cube := func(k transcript.GestureKind, ms int64) transcript.Gesture {
		return transcript.Gesture{Kind: k, HasTick: ms > 0, TickMS: ms}
	}
	double, take, pass := transcript.GestureDouble, transcript.GestureTake, transcript.GesturePass
	stories := map[string]struct {
		typed int
		tells func(x *exchange)
		// at is where the double is found at the end, -1 without one.
		at int
	}{
		"insertedTake": {2, func(x *exchange) {
			x.does(to4, insert, cube(double, 48000), cube(take, 49000))
			x.decode(6)
		}, 4},
		"insertedPass": {2, func(x *exchange) {
			x.does(to4, insert, cube(double, 48000), cube(pass, 49000))
			x.decode(6)
		}, 4},
		// One gesture for both, without an instant: one decoding.
		"insertedTogether": {2, func(x *exchange) {
			x.does(transcript.Gesture{Kind: transcript.GestureDoubleTakeBefore, At: 4})
			x.decode(6)
		}, 4},
		// A correction further back decodes the rolls around it again: it stays before its own.
		"insertedThenCorrected": {2, func(x *exchange) {
			x.does(transcript.Gesture{Kind: transcript.GestureDoubleTakeBefore, At: 6})
			x.decode(8)
			x.does(transcript.Gesture{Kind: transcript.GestureCursorTo, At: 3})
			x.picks(x.plays()[3].Steps)
			x.does(transcript.Gesture{Kind: transcript.GestureValidate})
			x.decode(4)
		}, 6},
		// On a Proposition, the double comes after the play it confirms.
		"onAProposition": {2, func(x *exchange) {
			x.does(to4, cube(double, 0), cube(take, 58500))
			x.decode(7)
		}, 5},
		"atTheEnd": {9, func(x *exchange) {
			x.does(cube(double, 95000), cube(take, 96000))
			x.decode(11)
		}, 9},
		"undone": {2, func(x *exchange) {
			x.does(to4, insert, cube(double, 48000), undo)
			x.decode(4)
		}, -1},
		"answerUndone": {2, func(x *exchange) {
			x.does(to4, insert, cube(double, 48000), cube(take, 49000))
			x.overtaken(6)
			x.does(undo, redo)
			x.decode(6)
		}, 4},
	}
	out := map[string][]step{}
	var mu sync.Mutex
	// The group returns once its parallel stories are over, before the fixture is kept.
	t.Run("stories", func(t *testing.T) {
		for name, story := range stories {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				doc, shown := filmedRollsOf(t, 9)
				x := newExchange(t, doc, shown, story.typed)
				x.decode(story.typed)
				story.tells(x)
				got := x.actions()
				if story.at >= 0 {
					if got[story.at].Kind != transcript.KindDouble || got[story.at].Assist != nil || got[story.at+1].Assist != nil {
						t.Fatalf("the double and its answer: %+v", got[story.at:story.at+2])
					}
					got = slices.Delete(slices.Clone(got), story.at, story.at+2)
				}
				if name != "insertedPass" && name != "insertedThenCorrected" {
					sameFacts(t, got, doc.Actions[:8])
				}
				mu.Lock()
				out[name] = x.steps
				mu.Unlock()
			})
		}
	})
	if !t.Failed() {
		keepFixture(t, "assist-doubles.json", out)
	}
}

// Where an Action stands in the video, the frontend reads as the engine does.
func TestAssist_WhereAnActionStands(t *testing.T) {
	t.Parallel()
	type stands struct {
		Action transcript.Action `json:"action"`
		MS     *int64            `json:"ms"`
	}
	roll, tick := int64(1000), int64(2000)
	var all []stands
	for _, k := range []transcript.Kind{transcript.KindChecker, transcript.KindDance, transcript.KindUnrecorded, transcript.KindDouble,
		transcript.KindTake, transcript.KindPass, transcript.KindResign, transcript.KindForfeit} {
		for _, a := range []transcript.Action{{RollTickMS: &roll, TickMS: &tick}, {RollTickMS: &roll}, {TickMS: &tick}, {}} {
			a.Kind = k
			s := stands{Action: a}
			if ms, ok := a.Repere(); ok {
				s.MS = &ms
			}
			all = append(all, s)
		}
	}
	keepFixture(t, "assist-reperes.json", all)
}

// The user types a proposed roll again as it was while the batch that would replace it
// comes: it waits, the roll is written, and what lies on both sides of it is decoded again.
func TestAssist_ARollTypedAgainAsItWasIsKept(t *testing.T) {
	t.Parallel()
	doc, shown := filmedRollsOf(t, 9)
	x := newExchange(t, doc, shown, 2)
	x.decode(2)
	x.does(transcript.Gesture{Kind: transcript.GestureCursorTo, At: 1})
	x.picks(x.plays()[3].Steps)
	x.does(transcript.Gesture{Kind: transcript.GestureValidate})
	x.overtaken(2)
	again := x.actions()[3]
	x.does(
		transcript.Gesture{Kind: transcript.GestureCursorTo, At: 3},
		transcript.Gesture{Kind: transcript.GestureEnterDie, Die: again.Dice[0]},
		transcript.Gesture{Kind: transcript.GestureEnterDie, Die: again.Dice[1]})
	x.picks(x.plays()[0].Steps)
	// Nothing of the draft tells it from the Proposition looked at.
	if e := x.st.Annotated.Entry; e.Notation != x.st.Annotated.Actions[3].Notation || e.Notation != x.plays()[0].Notation {
		t.Fatalf("the roll typed again reads %q", e.Notation)
	}
	x.comes()
	x.does(transcript.Gesture{Kind: transcript.GestureValidate})
	x.decode(2)
	kept := slices.IndexFunc(x.actions(), func(a transcript.Action) bool {
		return a.Assist == nil && a.Dice == again.Dice && a.RollTickMS != nil && *a.RollTickMS == *again.RollTickMS
	})
	if kept < 0 {
		t.Fatalf("the roll typed again is gone: %+v", x.actions())
	}
	x.decode(kept + 1)
	keepFixture(t, "assist-retyped.json", map[string][]step{"retyped": x.steps})
}
