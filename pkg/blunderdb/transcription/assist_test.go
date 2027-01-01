package transcription

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist"
	"github.com/kevung/blunderdb/pkg/blunderdb/assist/assisttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// filmed types games of n plays each, then draws the video of them: a roll every
// EveryMS, the last one closing the picture of the play before it.
func filmed(t *testing.T, games ...int) (transcript.Document, assist.Trace) {
	t.Helper()
	return filmedBut(t, -1, games...)
}

// filmedBut is filmed, the video showing nothing of one roll.
func filmedBut(t *testing.T, unseen int, games ...int) (doc transcript.Document, trace assist.Trace) {
	t.Helper()
	doc, shown := filmedRollsOf(t, games...)
	if unseen >= 0 {
		shown = slices.Delete(shown, unseen, unseen+1)
	}
	if err := trace.UnmarshalJSON(assisttest.Trace(shown)); err != nil {
		t.Fatal(err)
	}
	return doc, trace
}

// filmedRollsOf types the games and gives what a faithful video of them shows.
func filmedRollsOf(t *testing.T, games ...int) (doc transcript.Document, shown []assisttest.Roll) {
	t.Helper()
	doc.Header.MatchLength = 7
	dice := [][2]int{{3, 1}, {6, 5}, {4, 2}, {6, 1}, {5, 3}, {4, 1}, {6, 4}, {5, 2}}
	for g, n := range games {
		board, side := domain.InitializePosition().Board, domain.Black
		for i := range n {
			roll := dice[(i+3*g)%len(dice)]
			pos := domain.Position{Board: board, PlayerOnRoll: side, DecisionType: domain.CheckerAction, Dice: roll}
			play := domain.LegalMoves(&pos)[0]
			at := int64(len(shown)+1) * assisttest.EveryMS
			shown = append(shown, assisttest.Roll{MS: at, Dice: roll, Before: board})
			doc.Actions = append(doc.Actions, transcript.Action{Side: side, Kind: transcript.KindChecker, Dice: roll, Steps: play.Steps, RollTickMS: &at})
			board, side = play.Result.Board, 1-side
		}
		if g+1 < len(games) {
			doc.Actions = append(doc.Actions, transcript.Action{Side: side, Kind: transcript.KindDouble}, transcript.Action{Side: 1 - side, Kind: transcript.KindPass})
		}
	}
	return doc, shown
}

func draft(t *testing.T, svc *Service, header transcript.Header, actions []transcript.Action) *State {
	t.Helper()
	st, err := svc.ImportDocument(context.Background(), "", transcript.Document{Header: header, Actions: actions})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// assisted records every batch as a client does, and returns the draft it leaves.
func assisted(t *testing.T, svc *Service, st *State, r AssistRequest) (*State, AssistBatch) {
	t.Helper()
	ctx := context.Background()
	var last AssistBatch
	for b, err := range svc.Assist(ctx, "", st.ID, r, assist.OnCores(cores.Process())) {
		if err != nil {
			t.Fatal(err)
		}
		if b.Revision != st.Revision && last.Revision == 0 {
			t.Fatalf("the first batch is for revision %d, the draft is at %d", b.Revision, st.Revision)
		}
		g := proposal(b)
		if st, err = svc.Apply(ctx, "", st.ID, Expect{}, g); err != nil {
			t.Fatal(err)
		}
		last = b
	}
	if !last.Done {
		t.Fatal("no last batch")
	}
	return st, last
}

// sameFacts compares what was played, whoever wrote it.
func sameFacts(t *testing.T, got, want []transcript.Action) {
	t.Helper()
	gotInfo := transcript.Replay(transcript.Document{Header: transcript.Header{MatchLength: 7}, Actions: got}, 0)
	wantInfo := transcript.Replay(transcript.Document{Header: transcript.Header{MatchLength: 7}, Actions: want}, 0)
	for i := range want {
		if i >= len(got) {
			t.Fatalf("%d actions, want %d", len(got), len(want))
		}
		if got[i].Kind != want[i].Kind || got[i].Side != want[i].Side || gotInfo.Actions[i].After != wantInfo.Actions[i].After {
			t.Fatalf("action %d: %+v, want %+v", i, got[i], want[i])
		}
		if len(gotInfo.Actions[i].Inconsistencies) > 0 {
			t.Errorf("action %d: %+v", i, gotInfo.Actions[i].Inconsistencies)
		}
	}
}

// With the engine's prior, as by default; the others do without: it says nothing of what
// they check and costs nearly all of their time.
func TestAssist_FromAnEmptyDraft(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 9)
	svc := New(newStore(t), Options{})
	st, last := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace})
	got := st.Annotated.Document.Actions
	sameFacts(t, got, doc.Actions[:8])
	for i, a := range got[:8] {
		if a.Assist == nil || a.Assist.State == transcript.AssistUncertain || *a.RollTickMS != *doc.Actions[i].RollTickMS {
			t.Errorf("action %d: %+v", i, a)
		}
	}
	// Both are as clearly seen: what sets them apart is what the engine makes of them.
	if got[1].Assist.State != transcript.AssistSure || got[6].Assist.State != transcript.AssistCheck {
		t.Errorf("a natural play is %s, a poor one %s", got[1].Assist.State, got[6].Assist.State)
	}
	if last.Until != nil || last.MS != trace.DurationMS {
		t.Errorf("the last batch says %+v", last)
	}
}

func TestAssist_FromACorrection(t *testing.T) {
	t.Parallel()
	for name, late := range map[string]int64{
		"a roll marked once it can be read": 1800,
		// Too late to be that event's: it is still known to come before the next one.
		"a roll marked long after": 7000,
	} {
		t.Run(name, func(t *testing.T) {
			doc, trace := filmed(t, 9)
			svc := New(newStore(t), Options{})
			for i := range doc.Actions {
				at := *doc.Actions[i].RollTickMS + late
				doc.Actions[i].RollTickMS = &at
			}
			stale := doc.Actions[0]
			stale.Assist = &transcript.Assist{State: transcript.AssistSure}
			st := draft(t, svc, doc.Header, doc.Actions[:4])
			st = play(t, svc, "", st, []transcript.Gesture{{Kind: transcript.GestureAssistPropose, At: 4, Actions: []transcript.Action{stale, stale}}})
			st, _ = assisted(t, svc, st, AssistRequest{At: 4, Trace: trace, NoPrior: true})
			sameFacts(t, st.Annotated.Document.Actions, doc.Actions[:8])
		})
	}
}

// The commonest correction: the video missed a roll, the user inserts it with the video
// open. The panel gives it the instant of the video, and the decoding goes on from there.
func TestAssist_FromARollTheVideoMissedAndTheUserInserted(t *testing.T) {
	t.Parallel()
	doc, trace := filmedBut(t, 3, 9)
	svc := New(newStore(t), Options{})
	// Where the assistant went wrong: straight to the roll after the one it missed.
	wrong := slices.Clone(doc.Actions[4:6])
	for i := range wrong {
		wrong[i].Assist = &transcript.Assist{State: transcript.AssistCheck}
	}
	st := draft(t, svc, doc.Header, doc.Actions[:3])
	missed := doc.Actions[3]
	tick := *missed.RollTickMS + 1800
	st = play(t, svc, "", st, []transcript.Gesture{
		{Kind: transcript.GestureAssistPropose, At: 3, Actions: wrong},
		{Kind: transcript.GestureCursorTo, At: 3},
		{Kind: transcript.GestureInsertBefore},
		{Kind: transcript.GestureEnterDie, Die: missed.Dice[0], TickMS: tick, HasTick: true},
		{Kind: transcript.GestureEnterDie, Die: missed.Dice[1], TickMS: tick + 300, HasTick: true},
		{Kind: transcript.GestureEnterPlay, Steps: missed.Steps, TickMS: tick + 2000, HasTick: true},
		{Kind: transcript.GestureValidate, TickMS: tick + 2500, HasTick: true},
	})
	inserted := st.Annotated.Document.Actions[3]
	if ms, ok := inserted.Repere(); !ok || ms != tick || inserted.Assist != nil {
		t.Fatalf("the inserted roll: %+v", inserted)
	}
	st, _ = assisted(t, svc, st, AssistRequest{At: 4, Trace: trace, NoPrior: true})
	got := st.Annotated.Document.Actions
	sameFacts(t, got, doc.Actions[:8])
	if len(got) > len(doc.Actions) {
		t.Errorf("%d actions for %d rolls", len(got), len(doc.Actions))
	}
}

func TestAssist_StopsAtTheRollTheUserTyped(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 9)
	svc := New(newStore(t), Options{})
	typed := append(append([]transcript.Action{}, doc.Actions[:2]...), doc.Actions[6:]...)
	// Its play may be the assistant's: the roll stops the decoding all the same.
	typed[2].Assist = &transcript.Assist{State: transcript.AssistSure, PlayOnly: true}
	st, last := assisted(t, svc, draft(t, svc, doc.Header, typed), AssistRequest{At: 2, Trace: trace, NoPrior: true})
	sameFacts(t, st.Annotated.Document.Actions, doc.Actions)
	if last.Until == nil || *last.Until != 6 || last.At != 6 {
		t.Errorf("stopped at %v, the last batch at %d, want 6", last.Until, last.At)
	}
}

var updateFixtures = flag.Bool("update-fixtures", false, "rewrite the fixtures the frontend tests read")

// resumption is what a client and the Service say to each other over a decoding the
// user's rolls stop: assistDecoding.test.js replays it against the panel's client.
type resumption struct {
	Before resumedDraft `json:"before"`
	Runs   []resumedRun `json:"runs"`
}

type resumedDraft struct {
	Revision int64               `json:"revision"`
	Actions  []transcript.Action `json:"actions"`
}

type resumedRun struct {
	At      int            `json:"at"`
	Batches []AssistBatch  `json:"batches"`
	After   []resumedDraft `json:"after"`
}

// The user confirmed 2, 4 and 5 of the plays proposed, not 3, and asks for the video to
// be decoded over again. The first batch removes every Proposition: 2 and 4 are then
// neighbours, and what lies between them is still to be asked for.
func TestAssist_ResumesBetweenTheRollsTheUserConfirmed(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 9)
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
	confirmed := []int{2, 4, 5}
	for _, at := range confirmed {
		st = play(t, svc, "", st, []transcript.Gesture{{Kind: transcript.GestureCursorTo, At: at}, {Kind: transcript.GestureValidate}})
	}
	for i, a := range st.Annotated.Document.Actions {
		if slices.Contains(confirmed, i) != (a.Assist == nil) {
			t.Fatalf("action %d: %+v", i, a.Assist)
		}
	}
	said := resumption{Before: resumedDraft{st.Revision, st.Annotated.Document.Actions}}
	// 5 follows 4 with nothing proposed between them: the one slot not asked for.
	for _, at := range []int{0, 3, 6} {
		run := resumedRun{At: at}
		for b, err := range svc.Assist(context.Background(), "", st.ID, AssistRequest{At: at, Trace: trace, NoPrior: true}, nil) {
			if err != nil {
				t.Fatal(err)
			}
			if st, err = svc.Apply(context.Background(), "", st.ID, Expect{Revision: st.Revision}, proposal(b)); err != nil {
				t.Fatal(err)
			}
			run.Batches = append(run.Batches, b)
			run.After = append(run.After, resumedDraft{st.Revision, st.Annotated.Document.Actions})
		}
		said.Runs = append(said.Runs, run)
	}
	sameFacts(t, st.Annotated.Document.Actions, doc.Actions[:8])

	keepFixture(t, "assist-resume.json", said)
}

// The video shows the board set up again, never the double nor the pass: the game
// is closed by Propositions that say nobody saw it.
func TestAssist_ClosesAGameTheVideoLeaves(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6, 9)
	svc := New(newStore(t), Options{})
	known := doc.Actions[:5]
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, known), AssistRequest{At: 5, Trace: trace, NoPrior: true})
	got := st.Annotated
	if len(got.Games) != 2 || !got.Games[0].Finished || got.Games[0].PointsWon != 1 {
		t.Fatalf("games: %+v", got.Games)
	}
	pass := got.Games[0].Last
	for _, a := range got.Document.Actions[pass-1 : pass+1] {
		if a.Assist == nil || a.Assist.State != transcript.AssistUncertain || a.Assist.Reason != AssistReasonGameEnd {
			t.Errorf("%+v", a)
		}
	}
	if got.Document.Actions[pass-1].Kind != transcript.KindDouble || got.Document.Actions[pass].Kind != transcript.KindPass {
		t.Errorf("the game ends on %v", got.Document.Actions[pass-1:pass+1])
	}
	for i, a := range got.Actions {
		if len(a.Inconsistencies) > 0 {
			t.Errorf("action %d: %+v", i, a.Inconsistencies)
		}
	}
	first := got.Document.Actions[pass+1]
	if want := doc.Actions[8]; first.Side != want.Side || *first.RollTickMS != *want.RollTickMS {
		t.Errorf("the next game opens with %+v, want %+v", first, want)
	}
}

// In the Crawford game nobody doubles.
func TestAssist_ClosesACrawfordGameByAResignation(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6, 9)
	svc := New(newStore(t), Options{})
	known := append([]transcript.Action{}, doc.Actions[:5]...)
	known[0].Score = &[2]int{6, 2}
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, known), AssistRequest{At: 5, Trace: trace, NoPrior: true})
	got := st.Annotated.Document.Actions[st.Annotated.Games[0].Last]
	if got.Kind != transcript.KindResign || got.Assist == nil || got.Assist.State != transcript.AssistUncertain {
		t.Fatalf("the game ends on %+v", got)
	}
}

// samePlay compares the steps whatever die is played first.
func samePlay(a, b []domain.CheckerStep) bool {
	order := func(s []domain.CheckerStep) []domain.CheckerStep {
		return slices.SortedFunc(slices.Values(s), func(x, y domain.CheckerStep) int { return cmp.Or(x.From-y.From, x.To-y.To) })
	}
	return slices.Equal(order(a), order(b))
}

// The picture leans towards a blunder, the prior towards the book play: the batch holds
// the latter and says what was seen. Without the prior, what was seen is played.
func TestAssist_SaysWhatThePriorChanged(t *testing.T) {
	t.Parallel()
	doc, _ := filmed(t, 3)
	pos := domain.InitializePosition()
	pos.DecisionType, pos.PlayerOnRoll, pos.Dice = domain.CheckerAction, domain.Black, doc.Actions[0].Dice
	var book, blunder domain.LegalPlay
	for _, p := range domain.LegalMoves(&pos) {
		switch p.Notation {
		case "8/5 6/5":
			book = p
		case "13/10 6/5":
			blunder = p
		}
	}
	if book.Steps == nil || blunder.Steps == nil {
		t.Fatalf("3-1 is played otherwise: %v", doc.Actions[0].Dice)
	}
	var trace assist.Trace
	if err := trace.UnmarshalJSON(assisttest.Trace([]assisttest.Roll{
		{MS: assisttest.EveryMS, Dice: pos.Dice, Before: pos.Board},
		{MS: 2 * assisttest.EveryMS, Dice: [2]int{6, 5}, Before: book.Result.Board, Leaning: &blunder.Result.Board},
	})); err != nil {
		t.Fatal(err)
	}
	svc := New(newStore(t), Options{})
	for _, noPrior := range []bool{false, true} {
		st := draft(t, svc, doc.Header, nil)
		var actions []transcript.Action
		var seen []AssistSeen
		for b, err := range svc.Assist(context.Background(), "", st.ID, AssistRequest{Trace: trace, NoPrior: noPrior}, nil) {
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range b.Seen {
				s.Index += len(actions)
				seen = append(seen, s)
			}
			actions = append(actions, b.Actions...)
		}
		if len(actions) == 0 {
			t.Fatal("no play")
		}
		if noPrior {
			if !samePlay(actions[0].Steps, blunder.Steps) || len(seen) > 0 || *actions[0].Assist != (transcript.Assist{State: transcript.AssistCheck, Wrong: actions[0].Assist.Wrong}) {
				t.Errorf("without the prior: %v, seen %v, %+v", actions[0].Steps, seen, actions[0].Assist)
			}
			continue
		}
		if !samePlay(actions[0].Steps, book.Steps) || len(seen) == 0 || seen[0].Index != 0 || seen[0].Notation != blunder.Notation || seen[0].Dice != pos.Dice || !samePlay(seen[0].Steps, blunder.Steps) {
			t.Errorf("with the prior: %v, seen %+v", actions[0].Steps, seen)
		}
		// The draft keeps why it is to check, what was seen and how likely it is wrong, for
		// who opens it later.
		wrong := actions[0].Assist.Wrong
		if !(wrong > 0 && wrong < 1) {
			t.Errorf("chance of error %v, want one between 0 and 1", wrong)
		}
		want := transcript.Assist{State: transcript.AssistCheck, Reason: transcript.AssistReasonPrior, Seen: blunder.Notation, Wrong: wrong}
		st, err := svc.Apply(context.Background(), "", st.ID, Expect{}, transcript.Gesture{Kind: transcript.GestureAssistPropose, Actions: actions})
		if err != nil {
			t.Fatal(err)
		}
		if st, err = New(svc.store, Options{}).Open(context.Background(), "", st.ID); err != nil {
			t.Fatal(err)
		}
		if got := st.Annotated.Document.Actions[0].Assist; got == nil || *got != want {
			t.Errorf("the draft holds %+v, want %+v", got, want)
		}
		if got := st.Annotated.Actions[0].Notation; got != book.Notation {
			t.Errorf("the play chosen reads %q, want %q", got, book.Notation)
		}
		for _, a := range actions[1:] {
			if a.Assist.Reason == transcript.AssistReasonPrior || a.Assist.Seen != "" {
				t.Errorf("a play the prior left alone: %+v", a.Assist)
			}
		}
		// The setting turned off, the same slot decoded again leaves none of it.
		st, _ = assisted(t, svc, st, AssistRequest{Trace: trace, NoPrior: true})
		for i, a := range st.Annotated.Document.Actions {
			if a.Assist.Reason == AssistReasonGameEnd {
				continue
			}
			if i == 0 && !samePlay(a.Steps, blunder.Steps) || a.Assist.Reason != "" || a.Assist.Seen != "" {
				t.Errorf("decoded again without the prior, action %d: %v, %+v", i, a.Steps, a.Assist)
			}
		}
	}
}

// The prior also adds rolls and takes some away: the play beside one is to look at
// again, even where the pictures would have chosen no other for its roll.
func TestAssist_SaysWhereThePriorChangedTheRolls(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "assist", "testdata", "synthetic.json"))
	if err != nil {
		t.Fatal(err)
	}
	var drawn struct{ Trace assist.Trace }
	if err := json.Unmarshal(raw, &drawn); err != nil {
		t.Fatal(err)
	}
	doc, _ := filmed(t, 3)
	svc := New(newStore(t), Options{})
	beside := 0
	for b, err := range svc.Assist(context.Background(), "", draft(t, svc, doc.Header, nil).ID, AssistRequest{Trace: drawn.Trace}, assist.OnCores(cores.Process())) {
		if err != nil {
			t.Fatal(err)
		}
		for i, a := range b.Actions {
			told := slices.ContainsFunc(b.Seen, func(s AssistSeen) bool { return s.Index == i })
			if told != (a.Assist.Seen != "") {
				t.Errorf("action %d: %+v, seen %+v", i, a.Assist, b.Seen)
			}
			if a.Assist.Reason == transcript.AssistReasonPrior && !told {
				beside++
			}
		}
	}
	if beside == 0 {
		t.Error("no play says that the prior changed the rolls beside it")
	}
}

// The prior leaves a roll out just before one the user typed: no Proposition comes after
// to tell it, the last one before does.
func TestAssist_SaysWhatThePriorLeftOutBeforeTheUsersRoll(t *testing.T) {
	t.Parallel()
	doc, _ := filmed(t, 3)
	svc := New(newStore(t), Options{})
	legal := func(b domain.Board, side int, dice [2]int) []domain.LegalPlay {
		return domain.LegalMoves(&domain.Position{Board: b, PlayerOnRoll: side, DecisionType: domain.CheckerAction, Dice: dice})
	}
	start := domain.InitializePosition().Board
	first := legal(start, domain.Black, [2]int{3, 1})
	book := first[slices.IndexFunc(first, func(p domain.LegalPlay) bool { return p.Notation == "8/5 6/5" })].Result.Board
	replies := legal(book, domain.White, [2]int{4, 2})
	leftOut := 0
	for k := 0; k < len(replies); k += max(1, len(replies)/7) {
		blunder, six := replies[k].Result.Board, [2]int{6, 5}
		after, leaning := legal(book, domain.White, six)[0].Result.Board, legal(blunder, domain.Black, six)[0].Result.Board
		var trace assist.Trace
		if err := trace.UnmarshalJSON(assisttest.Trace([]assisttest.Roll{
			{MS: assisttest.EveryMS, Dice: [2]int{3, 1}, Before: start},
			{MS: 2 * assisttest.EveryMS, Dice: [2]int{4, 2}, Before: book, LeaningDice: [2]int{6, 2}},
			{MS: 12 * assisttest.EveryMS, Dice: six, Before: book, Leaning: &blunder},
			{MS: 24 * assisttest.EveryMS, Dice: [2]int{4, 3}, Before: after, Leaning: &leaning},
		})); err != nil {
			t.Fatal(err)
		}
		at := int64(12 * assisttest.EveryMS)
		st := draft(t, svc, doc.Header, []transcript.Action{{Side: domain.White, Kind: transcript.KindDance, Dice: six, RollTickMS: &at}})
		var got [2][]transcript.Action
		for n, noPrior := range []bool{false, true} {
			for b, err := range svc.Assist(context.Background(), "", st.ID, AssistRequest{Trace: trace, NoPrior: noPrior}, assist.OnCores(cores.Process())) {
				if err != nil {
					t.Fatal(err)
				}
				got[n] = append(got[n], b.Actions...)
			}
		}
		if len(got[0]) == 0 || len(got[0]) >= len(got[1]) {
			continue
		}
		leftOut++
		if a := got[0][len(got[0])-1].Assist; a.Reason != transcript.AssistReasonPrior || a.State == transcript.AssistSure {
			t.Errorf("%s left out: the last Proposition says %+v", replies[k].Notation, *a)
		}
	}
	if leftOut == 0 {
		t.Error("the prior left no roll out")
	}
}

// The dice and the picture lean towards another roll and its play: the batch and the
// draft say which, and the Proposition is to look at again.
func TestAssist_SaysWhichRollThePriorChanged(t *testing.T) {
	t.Parallel()
	doc, _ := filmed(t, 3)
	after := func(b domain.Board, side int, dice [2]int, notation string) domain.LegalPlay {
		t.Helper()
		for _, p := range domain.LegalMoves(&domain.Position{Board: b, PlayerOnRoll: side, DecisionType: domain.CheckerAction, Dice: dice}) {
			if p.Notation == notation {
				return p
			}
		}
		t.Fatalf("no %v %s", dice, notation)
		return domain.LegalPlay{}
	}
	first := after(domain.InitializePosition().Board, domain.Black, [2]int{3, 1}, "8/5 6/5")
	reply := after(first.Result.Board, domain.White, [2]int{4, 2}, "8/4 6/4")
	book := after(reply.Result.Board, domain.Black, [2]int{6, 2}, "24/18 13/11")
	blunder := after(reply.Result.Board, domain.Black, [2]int{2, 2}, "13/11 6/4(3)")
	var trace assist.Trace
	if err := trace.UnmarshalJSON(assisttest.Trace([]assisttest.Roll{
		{MS: assisttest.EveryMS, Dice: [2]int{3, 1}, Before: domain.InitializePosition().Board},
		{MS: 2 * assisttest.EveryMS, Dice: [2]int{4, 2}, Before: first.Result.Board},
		{MS: 3 * assisttest.EveryMS, Dice: [2]int{6, 2}, LeaningDice: [2]int{2, 2}, Before: reply.Result.Board},
		// A long rest, for the dice not to pass for marks on the board.
		{MS: 12 * assisttest.EveryMS, Dice: [2]int{6, 5}, Before: book.Result.Board, Leaning: &blunder.Result.Board},
	})); err != nil {
		t.Fatal(err)
	}
	svc := New(newStore(t), Options{})
	st := draft(t, svc, doc.Header, nil)
	var seen []AssistSeen
	var actions []transcript.Action
	for b, err := range svc.Assist(context.Background(), "", st.ID, AssistRequest{Trace: trace}, nil) {
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range b.Seen {
			s.Index += len(actions)
			seen = append(seen, s)
		}
		actions = append(actions, b.Actions...)
	}
	if len(actions) < 3 || actions[2].Dice != [2]int{6, 2} || !samePlay(actions[2].Steps, book.Steps) {
		t.Fatalf("got %+v", actions)
	}
	if len(seen) != 1 || seen[0].Index != 2 || seen[0].Dice != [2]int{2, 2} || seen[0].Notation != blunder.Notation || !samePlay(seen[0].Steps, blunder.Steps) {
		t.Errorf("seen %+v", seen)
	}
	want := transcript.Assist{State: transcript.AssistCheck, Reason: transcript.AssistReasonPrior, Seen: "22: 13/11 6/4(3)", Wrong: actions[2].Assist.Wrong}
	st, err := svc.Apply(context.Background(), "", st.ID, Expect{}, transcript.Gesture{Kind: transcript.GestureAssistPropose, Actions: actions})
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Annotated.Document.Actions[2].Assist; got == nil || *got != want {
		t.Errorf("the draft holds %+v, want %+v", got, want)
	}
}

// A roll the video does not show has no instant of its own: it is placed after the one
// before it, and says nothing of when its dice fell.
func TestAssist_PlacesAMissedRollBetweenTheOthers(t *testing.T) {
	t.Parallel()
	doc, trace := filmedBut(t, 3, 9)
	svc := New(newStore(t), Options{})
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
	got := st.Annotated.Document.Actions
	sameFacts(t, got, doc.Actions[:7])
	end := *doc.Actions[2].RollTickMS + assisttest.RollMS
	if a := got[3]; a.RollTickMS != nil || a.TickMS == nil || *a.TickMS != end {
		t.Errorf("the missed roll: %+v, want it at %d ms", a, end)
	}
	// Without the prior the map says nothing: no play is sure.
	for i, a := range got[:7] {
		want := transcript.AssistCheck
		if i == 2 || i == 3 { // no picture between the two, no event for the second
			want = transcript.AssistUncertain
		}
		if a.Assist.State != want {
			t.Errorf("action %d is %s, want %s", i, a.Assist.State, want)
		}
	}
}

// A roll the assistant guessed and the user confirmed is his: decoding again from before it
// neither proposes it a second time nor loses what goes with it.
func TestAssist_KeepsOnceTheGuessTheUserConfirmed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		unseen []int
		// confirm is the guess the user confirms, among those of the assistant.
		confirm int
	}{
		"one roll missed":                        {[]int{3}, 0},
		"two rolls missed, the first confirmed":  {[]int{3, 4}, 0},
		"two rolls missed, the second confirmed": {[]int{3, 4}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			doc, shown := filmedRollsOf(t, 9)
			shown = slices.Delete(shown, c.unseen[0], c.unseen[len(c.unseen)-1]+1)
			var trace assist.Trace
			if err := trace.UnmarshalJSON(assisttest.Trace(shown)); err != nil {
				t.Fatal(err)
			}
			svc := New(newStore(t), Options{})
			st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
			first := st.Annotated.Document.Actions
			guesses := []int{}
			for i, a := range first {
				if a.HasRoll() && a.RollTickMS == nil {
					guesses = append(guesses, i)
				}
			}
			if len(guesses) != len(c.unseen) {
				t.Fatalf("the guesses are %v, want %d", guesses, len(c.unseen))
			}
			at := guesses[c.confirm]
			st = play(t, svc, "", st, []transcript.Gesture{
				{Kind: transcript.GestureCursorTo, At: at}, {Kind: transcript.GestureValidate},
				{Kind: transcript.GestureCursorTo, At: 1}, {Kind: transcript.GestureValidate},
			})
			confirmed := st.Annotated.Document.Actions[at]
			st, last := assisted(t, svc, st, AssistRequest{At: 2, Trace: trace, NoPrior: true})
			if last.Until == nil || *last.Until != at {
				t.Fatalf("the decoding stopped at %v, want %d", last.Until, at)
			}
			st, _ = assisted(t, svc, st, AssistRequest{At: at + 1, Trace: trace, NoPrior: true})
			got := st.Annotated.Document.Actions
			if len(got) != len(first) {
				t.Errorf("%d actions, want %d", len(got), len(first))
			}
			if got[at].Assist != nil || got[at].Dice != confirmed.Dice || !samePlay(got[at].Steps, confirmed.Steps) {
				t.Errorf("the confirmed roll is now %+v, was %+v", got[at], confirmed)
			}
			for i, a := range got {
				if a.Side != first[i].Side || i != at && (a.RollTickMS == nil) != (first[i].RollTickMS == nil) {
					t.Errorf("action %d: %+v, was %+v", i, a, first[i])
				}
			}
			if len(c.unseen) == 1 {
				sameFacts(t, got, first)
			}
		})
	}
}

// Two rolls the video does not show come one after the other: with the second the user's,
// the first is still proposed, and before it.
func TestAssist_GuessesTheRollBeforeTheOneTheUserConfirmed(t *testing.T) {
	t.Parallel()
	doc, trace := filmedBut(t, 3, 9)
	svc := New(newStore(t), Options{})
	gap := *doc.Actions[2].RollTickMS + assisttest.RollMS
	second := transcript.Action{Side: doc.Actions[4].Side, Kind: transcript.KindUnrecorded, Dice: [2]int{6, 6}, TickMS: &gap}
	st := draft(t, svc, doc.Header, append(slices.Clone(doc.Actions[:2]), second))
	st, last := assisted(t, svc, st, AssistRequest{At: 2, Trace: trace, NoPrior: true})
	got := st.Annotated.Document.Actions
	if len(got) != 5 || last.Until == nil || *last.Until != 4 || got[4].Assist != nil {
		t.Fatalf("%d actions, stopped at %v: %+v", len(got), last.Until, got)
	}
	sameFacts(t, got[:4], doc.Actions[:4])
}

// The user recorded the double, without its answer: the game the video leaves there
// ends by the pass alone.
func TestAssist_EndsAGameOnTheDoubleTheUserTyped(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6, 9)
	svc := New(newStore(t), Options{})
	double := doc.Actions[6]
	at := *doc.Actions[5].RollTickMS + assisttest.RollMS + 1000
	double.TickMS = &at
	typed := append(slices.Clone(doc.Actions[:6]), double)
	st, _ := assisted(t, svc, draft(t, svc, doc.Header, typed), AssistRequest{At: 6, Trace: trace, NoPrior: true})
	got := st.Annotated.Document.Actions
	if len(got) < 9 || got[6].Kind != transcript.KindDouble || got[6].Assist != nil ||
		got[7].Kind != transcript.KindPass || got[7].Side != 1-double.Side || got[7].Assist == nil || got[7].Assist.State != transcript.AssistUncertain {
		t.Fatalf("the game ends on %+v", got[6:min(len(got), 9)])
	}
	if g := st.Annotated.Games; len(g) != 2 || g[0].Last != 7 {
		t.Errorf("games: %+v", g)
	}
}

func TestAssist_RefusesWhatItCannotStartFrom(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 6)
	svc := New(newStore(t), Options{})
	first := func(st *State, r AssistRequest) error {
		for _, err := range svc.Assist(context.Background(), "", st.ID, r, nil) {
			return err
		}
		return nil
	}
	double := transcript.Action{Side: doc.Actions[3].Side, Kind: transcript.KindDouble}
	doubled := draft(t, svc, doc.Header, append(append([]transcript.Action{}, doc.Actions[:3]...), double))
	unrecorded := append([]transcript.Action{}, doc.Actions[:3]...)
	unrecorded[1].Kind, unrecorded[1].Steps = transcript.KindUnrecorded, nil
	unknown := draft(t, svc, doc.Header, unrecorded)
	nowhere := append([]transcript.Action{}, doc.Actions[:3]...)
	for i := range nowhere {
		nowhere[i].RollTickMS = nil
	}
	unplaced := draft(t, svc, doc.Header, nowhere)
	for _, c := range []struct {
		name string
		st   *State
		r    AssistRequest
		want error
	}{
		{"a double without an answer", doubled, AssistRequest{At: 4, Trace: trace, NoPrior: true}, ErrDoublePending},
		{"a play nobody wrote", unknown, AssistRequest{At: 3, Trace: trace, NoPrior: true}, ErrBoardUnknown},
		{"rolls without a place in the video", unplaced, AssistRequest{At: 3, Trace: trace, NoPrior: true}, ErrNoRepere},
		{"no trace", doubled, AssistRequest{At: 2}, assist.ErrBadTrace},
		{"no such slot", doubled, AssistRequest{At: 9, Trace: trace, NoPrior: true}, storage.ErrInvalid},
	} {
		if err := first(c.st, c.r); !errors.Is(err, c.want) || !errors.Is(err, storage.ErrInvalid) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestAssist_WritesNothing(t *testing.T) {
	t.Parallel()
	doc, trace := filmed(t, 5)
	svc := New(newStore(t), Options{})
	st := draft(t, svc, doc.Header, nil)
	for _, err := range svc.Assist(context.Background(), "", st.ID, AssistRequest{Trace: trace, NoPrior: true}, nil) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if rev, err := svc.Revision(context.Background(), "", st.ID); err != nil || rev != st.Revision {
		t.Fatalf("revision %d, was %d (%v)", rev, st.Revision, err)
	}
}

// What the user types behind a proposed roll, without the video, stays behind it when
// the decoding starts again higher up: a game he ends there keeps every roll before.
func TestAssist_KeepsWhatTheUserTypedBehindAProposedRoll(t *testing.T) {
	t.Parallel()
	for name, typed := range map[string][]transcript.Gesture{
		"a resignation":   {{Kind: transcript.GestureResign, Level: 1}},
		"a double passed": {{Kind: transcript.GestureDouble}, {Kind: transcript.GesturePass}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			doc, trace := filmed(t, 6, 9)
			svc := New(newStore(t), Options{})
			st, _ := assisted(t, svc, draft(t, svc, doc.Header, nil), AssistRequest{Trace: trace, NoPrior: true})
			st = play(t, svc, "", st, append([]transcript.Gesture{
				{Kind: transcript.GestureCursorTo, At: 3}, {Kind: transcript.GestureInsertAfter}}, typed...))
			st, _ = assisted(t, svc, st, AssistRequest{At: 1, Trace: trace, NoPrior: true})
			got := st.Annotated.Document.Actions
			if len(got) < 4+len(typed) {
				t.Fatalf("%d actions left: %+v", len(got), got)
			}
			for i := range 4 {
				if got[i].Kind != transcript.KindChecker || got[i].Dice != doc.Actions[i].Dice {
					t.Fatalf("action %d is %+v, want the roll %v", i, got[i], doc.Actions[i].Dice)
				}
			}
			for i, g := range typed {
				if k := got[4+i]; k.Assist != nil || string(k.Kind) != string(g.Kind) {
					t.Fatalf("action %d is %+v, want the user's %s", 4+i, k, g.Kind)
				}
			}
			for i, a := range st.Annotated.Actions {
				for _, x := range a.Inconsistencies {
					if x.Kind == transcript.DoubleTurn {
						t.Errorf("action %d: %s", i, x.Detail)
					}
				}
			}
		})
	}
}
