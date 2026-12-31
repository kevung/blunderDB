package transcription

import (
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist/assisttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// A roll the video does not show, guessed by the assistant and confirmed by the user, is
// the user's: decoding again before it proposes it no second time.
func TestAssist_AGuessedRollConfirmedIsNotProposedAgain(t *testing.T) {
	t.Parallel()
	const missed = 3
	doc, shown := filmedRollsOf(t, 9)
	shown = slices.Delete(shown, missed, missed+1)
	x := newExchange(t, doc, shown, 0)
	x.decode(0)
	guessed := x.actions()[missed]
	if guessed.Assist == nil || guessed.Dice != doc.Actions[missed].Dice {
		t.Fatalf("the assistant did not guess roll %d: %+v", missed, guessed)
	}
	// The user confirms it, and marks when he sees it played, just before the next roll.
	x.does(transcript.Gesture{Kind: transcript.GestureCursorTo, At: missed}, transcript.Gesture{Kind: transcript.GestureValidate},
		transcript.Gesture{Kind: transcript.GestureCursorTo, At: missed},
		transcript.Gesture{Kind: transcript.GestureSetTimecode, HasRollTick: true, RollTickMS: shown[missed].MS - 1000,
			HasTick: true, TickMS: shown[missed].MS - 500})
	if x.actions()[missed].Assist != nil {
		t.Fatalf("roll %d is not confirmed: %+v", missed, x.actions()[missed])
	}

	// A correction before it decodes again from there.
	x.decode(1)
	x.decode(missed + 1)
	sameFacts(t, x.actions(), doc.Actions[:8])
	for i, a := range x.actions() {
		if (i == missed) != (a.Assist == nil) {
			t.Errorf("action %d: %+v", i, a.Assist)
		}
	}
}

// Two rolls the video does not show come before the user's roll it shows, the first of
// his side with his dice: what the event shows is his, so a guess like it is proposed.
func TestAssist_AGuessLikeTheUsersRollBeforeItIsProposed(t *testing.T) {
	t.Parallel()
	dice := [][2]int{{3, 1}, {6, 5}, {4, 2}, {6, 1}, {4, 2}, {4, 1}, {6, 4}, {5, 2}}
	var doc transcript.Document
	var shown []assisttest.Roll
	doc.Header.MatchLength = 7
	board, side := domain.InitializePosition().Board, domain.Black
	for i, roll := range dice {
		pos := domain.Position{Board: board, PlayerOnRoll: side, DecisionType: domain.CheckerAction, Dice: roll}
		play := domain.LegalMoves(&pos)[0]
		at := int64(i+1) * assisttest.EveryMS
		shown = append(shown, assisttest.Roll{MS: at, Dice: roll, Before: board})
		doc.Actions = append(doc.Actions, transcript.Action{Side: side, Kind: transcript.KindChecker, Dice: roll, Steps: play.Steps, RollTickMS: &at})
		board, side = play.Result.Board, 1-side
	}
	const user = 4
	x := newExchange(t, doc, slices.Delete(slices.Clone(shown), 2, 4), 0)
	x.st = draft(t, x.svc, doc.Header, []transcript.Action{doc.Actions[0], doc.Actions[user]})
	x.decode(1)
	got := x.actions()
	at := slices.IndexFunc(got, func(a transcript.Action) bool {
		return a.Assist == nil && a.RollTickMS != nil && *a.RollTickMS == *doc.Actions[user].RollTickMS
	})
	if at < 0 {
		t.Fatalf("the user's roll is gone: %+v", got)
	}
	like := slices.IndexFunc(got[:at], func(a transcript.Action) bool {
		return a.Assist != nil && a.Side == domain.Black && sameRoll([2]int{2, 4}, a.Dice)
	})
	if like < 0 {
		t.Errorf("no Black 4-2 proposed before the user's roll: %+v", got)
	}
}
