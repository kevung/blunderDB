package transcription

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/grebe"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

var (
	// ErrDoublePending refuses to decode after a double nobody answered: who plays
	// next, and whether the game goes on, is not known.
	ErrDoublePending = errors.New("transcription: the double before this slot has no answer")
	// ErrBoardUnknown refuses to decode after a play the record does not carry.
	ErrBoardUnknown = errors.New("transcription: the board before this slot is not known")
	// ErrBoardImpossible refuses to decode from a board no game can reach.
	ErrBoardImpossible = errors.New("transcription: the board before this slot does not hold fifteen checkers a side")
	// ErrNoRepere refuses to decode after a roll nobody placed in the video: where
	// to go on from is not known, and what was played would be proposed again.
	ErrNoRepere = errors.New("transcription: the roll before this slot has no place in the video")
)

// AssistReasonGameEnd is the Reason of the Propositions that close a game whose end
// the video does not show. It is a key, as transcript.AssistReasonPrior and the
// reasons of assist.Verdict are: the panel words it.
const AssistReasonGameEnd = "gameEnd"

// AssistRequest asks what the video shows from a slot of a draft on.
type AssistRequest struct {
	// At is the slot to decode from: what precedes it is taken as known.
	At    int          `json:"at"`
	Trace assist.Trace `json:"trace"`
	// NoPrior leaves the engine's prior out: the pictures and the rules alone decide.
	NoPrior bool `json:"noPrior,omitempty"`
}

// AssistBatch is a run of Propositions that nothing later in the video can change.
// Nothing is written: the client records each batch, the last one included, with an
// assist_propose gesture of these At and Actions, or drops the rest when a
// correction makes them stale.
type AssistBatch struct {
	// Revision is the draft's when it was read. The first batch is proposed on it,
	// each next one on the revision the previous gesture left.
	Revision int64 `json:"revision"`
	// At is the slot of the batch once the batches before it are recorded.
	At int `json:"at"`
	// To is the slot the Propositions the batch replaces end at, the gesture's To with
	// HasTo: those it has not gone past stay until a batch does. Absent, all from At on.
	To      *int                `json:"to,omitempty"`
	Actions []transcript.Action `json:"actions"`
	// Seen lists the rolls and the plays the prior changed; each one's Action says it too.
	// It is silent where the prior only added or took away a roll beside the play: the
	// Action's Reason alone tells it.
	Seen []AssistSeen `json:"seen,omitempty"`
	// MS is the instant of the video the decoding has reached, of DurationMS.
	MS         int64 `json:"ms"`
	DurationMS int64 `json:"durationMs"`
	// Done marks the last batch, which holds no Action.
	Done bool `json:"done"`
	// Until is, on the last batch, the slot of the user's roll that stopped the
	// decoding, once every batch is recorded; absent when the video or the match
	// ended. What follows that roll is asked for from the next slot.
	Until *int `json:"until,omitempty"`
}

// AssistSeen is the roll and the play the pictures alone show where the prior preferred
// another.
type AssistSeen struct {
	// Index is the Action's place in the batch.
	Index int `json:"index"`
	// Dice is the roll seen, the higher die first: the prior may have changed it too.
	Dice [2]int `json:"dice"`
	// Steps is the play, none for a dance, and Notation says it as a transcript does.
	Steps    []domain.CheckerStep `json:"steps"`
	Notation string               `json:"notation"`
}

// Assist decodes the video of a draft from slot r.At on and yields the
// Propositions as they become certain not to change. It writes nothing: the draft is
// read before Assist returns and the iteration never comes back to the store. Ending
// ctx, or the iteration, stops it. each lends the cores, nil for the caller's alone.
//
// The decoding stops at the first roll the user typed past r.At: the plays after
// it are already known.
func (s *Service) Assist(ctx context.Context, scope string, id int64, r AssistRequest, each assist.EachFunc) iter.Seq2[AssistBatch, error] {
	doc, rev, err := s.read(ctx, scope, id)
	return func(yield func(AssistBatch, error) bool) {
		if err == nil {
			err = assistFrom(ctx, doc, rev, r, each, func(b AssistBatch) bool { return yield(b, nil) })
		}
		if err != nil {
			yield(AssistBatch{}, err)
		}
	}
}

func assistFrom(ctx context.Context, doc transcript.Document, rev int64, r AssistRequest, each assist.EachFunc, yield func(AssistBatch) bool) error {
	if r.At < 0 || r.At > len(doc.Actions) {
		return fmt.Errorf("no slot %d in a draft of %d actions: %w", r.At, len(doc.Actions), storage.ErrInvalid)
	}
	known := doc
	known.Actions = doc.Actions[:r.At]
	ann := transcript.Replay(known, r.At)
	last := AssistBatch{Revision: rev, At: r.At, Actions: []transcript.Action{}, DurationMS: r.Trace.DurationMS, Done: true}
	if ann.Next.MatchOver {
		// Nothing can follow: the Propositions up to the user's first roll go.
		to := firstUserRoll(doc.Actions, r.At)
		last.MS, last.To = last.DurationMS, &to
		yield(last)
		return nil
	}
	if ann.Next.Expects == transcript.KindTake {
		return fmt.Errorf("%w: %w", storage.ErrInvalid, ErrDoublePending)
	}
	for i := len(ann.Actions) - 1; i >= 0 && !ann.Next.GameStart && ann.Actions[i].GameIndex == ann.Actions[len(ann.Actions)-1].GameIndex; i-- {
		if ann.Actions[i].Kind == transcript.KindUnrecorded {
			return fmt.Errorf("%w: %w", storage.ErrInvalid, ErrBoardUnknown)
		}
	}
	if !ann.Next.GameStart && !ann.Next.Position.Board.Whole() {
		return fmt.Errorf("%w: %w", storage.ErrInvalid, ErrBoardImpossible)
	}
	decoder, err := assist.NewDecoder(ctx, &r.Trace, assist.Options{NoPrior: r.NoPrior, Each: each})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("%w: %w", storage.ErrInvalid, err)
	}
	// The Propositions up to the user's first roll are replaced whatever is found, each
	// once a batch goes past it.
	p := &proposer{doc: doc, client: slices.Clone(doc.Actions), at: r.At, events: decoder.Events(), last: last, yield: yield, opening: ann.Next.GameStart, chances: gameChances, rollChance: decoder.RollChance}
	from, until, ok := p.bounds()
	if !ok {
		return fmt.Errorf("%w: %w", storage.ErrInvalid, ErrNoRepere)
	}
	if p.until >= 0 && until <= from {
		p.end()
		return nil
	}
	p.rolled = from - 1
	a := assist.Anchor{Event: from, Board: ann.Next.Position.Board, Side: ann.Next.Side}
	if ann.Next.GameStart {
		a.Board, a.Side, a.NewGame = domain.InitializePosition().Board, domain.None, r.At > 0
	}
	p.noPrior = r.NoPrior
	err = decoder.Decode(ctx, a, func(plays []assist.Play) bool {
		b := AssistBatch{Revision: rev, At: p.at, DurationMS: p.last.DurationMS}
		more := true
		for _, play := range plays {
			if p.until >= 0 && !p.untilUnseen && play.Event == until && play.Kind != assist.PlaySeen {
				p.guesses = append(p.guesses, play)
				continue
			}
			if p.until >= 0 && (play.Event > until || play.Event == until && p.reaches(play)) {
				p.stop(&play, until, &b)
				more = false
				break
			}
			if more = p.emit(play, &b); !more {
				break
			}
		}
		if len(b.Actions) > 0 && !p.send(&b) {
			p.gone = true
		}
		return more && !p.gone
	})
	if err != nil || p.gone {
		return err
	}
	if len(p.guesses) > 0 || p.held != nil {
		b := AssistBatch{Revision: rev, At: p.at, MS: p.last.MS, DurationMS: p.last.DurationMS}
		if len(p.guesses) == 0 || p.stop(nil, until, &b) {
			if p.held != nil {
				p.take(*p.held, &b)
			}
		}
		if len(b.Actions) > 0 && !p.send(&b) {
			return nil
		}
	}
	if p.until < 0 && len(p.events) > 0 && !p.closeVideo() {
		return nil
	}
	p.end()
	return nil
}

// closeVideo ends the game the video stops in, as closeGame does at a new game, when
// its last roll is a Proposition: a user who typed it transcribes as the video goes,
// and the end is his to write. false when the caller wants no more.
func (p *proposer) closeVideo() bool {
	e := len(p.events)
	ann := p.replay(e)
	if ann.Next.GameStart || ann.Next.MatchOver {
		return true
	}
	v := p.view()
	for _, a := range slices.Backward(v.Actions[:p.reach(v, e)]) {
		if a.HasRoll() {
			if !a.WhollyProposed() {
				return true
			}
			break
		}
	}
	b := AssistBatch{Revision: p.last.Revision, At: p.at, MS: p.last.MS, DurationMS: p.last.DurationMS}
	p.closeGame(e, ann, &b)
	return len(b.Actions) == 0 || p.send(&b)
}

// proposer turns plays into Propositions, on a copy of the draft that receives
// them as the client's will.
type proposer struct {
	doc transcript.Document
	at  int
	// client is the draft as the client holds it once the batches sent are recorded;
	// doc is it once the batch being made is too, computed from client by the very
	// gesture the client will apply: the two cannot part. Every slot is one of doc's.
	// The Propositions no batch has gone past are still in both; the decoder reads
	// view, without them.
	client []transcript.Action
	events []assist.Event
	// until is the first roll of the user at or after the slot asked for, in doc; -1
	// when there is none.
	until int
	// untilUnseen says that no event shows that roll.
	untilUnseen bool
	last        AssistBatch
	yield       func(AssistBatch) bool
	// gone says the caller wants no more.
	gone     bool
	replayer transcript.Replayer
	// held is the last play before the user's roll, as far as is known: what the prior
	// left out between the two is told by it, the user's roll being no Proposition.
	held *assist.Play
	// opening says a game starts with the next play.
	opening bool
	// guesses are the plays guessed at the event of the user's roll, not proposed until
	// it is known which of them is his.
	guesses []assist.Play
	noPrior bool
	// chances are a side's chances on a board, gameChances unless a test says otherwise.
	chances func(pos domain.Position, side int) (grebe.Probs, bool)
	// rollChance is the chance of the likeliest roll of an event, from its dice alone.
	rollChance func(e int) float64
	// rolled is the last event a Proposition took its roll from, or passed by.
	rolled int
}

// stopSlot is the slot of the user's roll the decoding stops at, the end of doc without one.
func (p *proposer) stopSlot() int {
	if p.until >= 0 {
		return p.until
	}
	return len(p.doc.Actions)
}

// firstUserRoll is the slot of the first roll of the user from at on, len(actions)
// without one.
func firstUserRoll(actions []transcript.Action, at int) int {
	for at < len(actions) && (!actions[at].HasRoll() || actions[at].WhollyProposed()) {
		at++
	}
	return at
}

// toOf is the To of b in client: the first Proposition past its last Action; for the
// last batch, the user's roll the decoding stops at, nothing being left to decode
// before it.
func (p *proposer) toOf(b *AssistBatch) int {
	end := len(p.client) - (len(p.doc.Actions) - p.stopSlot())
	if b.Done {
		return end
	}
	var reach int64
	for _, a := range b.Actions {
		if ms, ok := a.Repere(); ok {
			reach = max(reach, ms)
		}
	}
	for i := b.At; i < end; i++ {
		if ms, ok := p.client[i].Repere(); ok && p.client[i].WhollyProposed() && ms > reach {
			return i
		}
	}
	return end
}

// record makes doc client with b recorded, the gesture the client applies, and
// returns the gesture's To.
func (p *proposer) record(b *AssistBatch) int {
	rest := len(p.doc.Actions) - p.stopSlot()
	to := p.toOf(b)
	p.doc.Actions = transcript.MergeProposedUntil(p.client, b.At, to, b.Actions)
	if p.until >= 0 {
		p.until = len(p.doc.Actions) - rest
	}
	written := len(p.doc.Actions) - (len(p.client) - to)
	p.at = afterProposed(p.doc.Actions[:written], b.At)
	return to
}

// send yields b, recorded as the client will.
func (p *proposer) send(b *AssistBatch) bool {
	to := p.record(b)
	b.To = &to
	// The client reads Until on the draft the batch leaves, not on the one it found.
	if b.Done && p.until >= 0 {
		at := p.until
		b.Until = &at
	}
	p.client = slices.Clone(p.doc.Actions)
	return p.yield(*b)
}

// view is the draft the decoder reads: doc without the Propositions it decodes again.
func (p *proposer) view() transcript.Document {
	v := p.doc
	v.Actions = transcript.MergeProposedUntil(p.doc.Actions, p.at, p.stopSlot(), nil)
	return v
}

// end yields the last batch.
func (p *proposer) end() {
	p.last.At = p.at
	if p.until < 0 {
		p.last.MS = p.last.DurationMS
	}
	p.send(&p.last)
}

// bounds is the first event after what the draft holds before the slot, and the one
// of the first roll of the user after it, where the decoding stops. ok is false when
// the last roll before the slot has no place in the video.
func (p *proposer) bounds() (from, until int, ok bool) {
	p.until = -1
	rolls := []int{}
	for i, a := range p.doc.Actions[:p.at] {
		if a.HasRoll() {
			rolls = append(rolls, i)
		}
	}
	before := len(rolls)
	for i := p.at; i < len(p.doc.Actions) && p.until < 0; i++ {
		if a := p.doc.Actions[i]; a.HasRoll() && !a.WhollyProposed() {
			p.until = i
			rolls = append(rolls, i)
		}
	}
	paired := pairRolls(p.doc.Actions, rolls, p.events)
	ok = true
	for i := range rolls[:before] {
		ms, placed := p.doc.Actions[rolls[i]].Repere()
		if paired[i] >= 0 {
			from = paired[i] + 1
		} else if placed {
			from = max(from, p.after(ms))
		}
		ok = paired[i] >= 0 || placed
	}
	if p.until >= 0 {
		// A roll nobody can place in the video stops the decoding at once.
		until = from
		e := paired[before]
		p.untilUnseen = e < 0
		if e >= 0 {
			until = e
		} else if ms, ok := p.doc.Actions[p.until].Repere(); ok {
			until = p.after(ms)
		}
	}
	return from, until, ok
}

// reaches says whether play, at the event of the roll the decoding stops at, is that
// roll or comes after it. A roll the video does not show comes just before its event,
// where the decoder guesses it too: of the guesses there the user's is the first of
// his side, the one before it is the other side's.
func (p *proposer) reaches(play assist.Play) bool {
	return play.Kind == assist.PlaySeen ||
		p.untilUnseen && play.Kind == assist.PlayMissed && play.Side == p.doc.Actions[p.until].Side
}

// emit proposes play, or holds it while the prior may still tell of it.
func (p *proposer) emit(play assist.Play, b *AssistBatch) bool {
	if p.until >= 0 && !p.noPrior {
		held, last := p.held, play
		if p.held = &last; held == nil {
			return true
		}
		play = *held
	}
	b.MS = p.events[play.Event].T0
	p.last.MS = b.MS
	return p.take(play, b)
}

// stop ends the decoding at the user's roll, placed on the event until; at is the first
// play that reaches it, nil when the decoding ended first. The guesses held at until
// come before what it shows: the last of them is the user's roll when it may be, his
// side and his dice, and the dice until shows are not his: then it shows another roll,
// his coming just before it. The others are proposed, a roll like his among them. It
// reports whether what was proposed leaves the match going.
func (p *proposer) stop(at *assist.Play, until int, b *AssistBatch) bool {
	guesses := p.guesses
	p.guesses = nil
	user := p.doc.Actions[p.until]
	if n := len(guesses); n > 0 {
		last := guesses[n-1]
		showsUser := until < len(p.events) && sameRoll(readDice(p.events[until]), user.Dice)
		if last.Kind == assist.PlayMissed && last.Side == user.Side && sameRoll(last.Dice, user.Dice) && !showsUser {
			guesses, at = guesses[:n-1], &last
		}
	}
	for _, g := range guesses {
		if !p.emit(g, b) {
			return false
		}
	}
	if at != nil {
		p.leftOutBefore(*at)
	}
	return true
}

// readDice is the dice an event shows, each its likeliest face, the smaller first.
func readDice(e assist.Event) [2]int {
	var d [2]int
	for die := range d {
		d[die] = 1 + slices.Index(e.LogP[die][:], slices.Max(e.LogP[die][:]))
	}
	if d[0] > d[1] {
		d[0], d[1] = d[1], d[0]
	}
	return d
}

// sameRoll says whether the dice of a play, the smaller first, are those of an Action.
func sameRoll(play, action [2]int) bool {
	return play == action || play == [2]int{action[1], action[0]}
}

// leftOutBefore marks the play held when the prior left something out before play, the
// user's roll.
func (p *proposer) leftOutBefore(play assist.Play) {
	if p.held == nil || !play.LeftOut {
		return
	}
	p.held.Changed = true
	if p.held.Doubt == assist.Sure {
		p.held.Doubt = assist.Check
	}
}

// after is the first event starting after ms.
func (p *proposer) after(ms int64) int {
	at, _ := slices.BinarySearchFunc(p.events, ms, func(e assist.Event, ms int64) int {
		if e.T0 > ms {
			return 1
		}
		return -1
	})
	return at
}

// The Repère of a roll typed by hand falls some 2 s after the dice do: the user
// marks it once it can be read. The campaign paired its transcriptions so.
const (
	rollEarlyMS = 1500
	rollLateMS  = 5000
	rollUsualMS = 2000
)

// pairRolls finds the event of each roll, -1 where the video shows none: one to
// one, in order, the nearest to the usual delay first. A Proposition's Repère is the
// instant of its event.
func pairRolls(actions []transcript.Action, rolls []int, events []assist.Event) []int {
	type pair struct {
		gap         int64
		roll, event int
	}
	var pairs []pair
	for i, at := range rolls {
		tick := actions[at].RollTickMS
		if tick == nil {
			continue
		}
		for e, ev := range events {
			switch {
			case *tick == ev.T0:
				pairs = append(pairs, pair{-1, i, e})
			case ev.T0-rollEarlyMS <= *tick && *tick <= ev.T0+rollLateMS:
				pairs = append(pairs, pair{max(*tick-ev.T0-rollUsualMS, ev.T0+rollUsualMS-*tick), i, e})
			}
		}
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(a.gap, b.gap), cmp.Compare(a.roll, b.roll), cmp.Compare(a.event, b.event))
	})
	out := make([]int, len(rolls))
	for i := range out {
		out[i] = -1
	}
	taken := map[int]bool{}
	for _, c := range pairs {
		if out[c.roll] < 0 && !taken[c.event] {
			out[c.roll], taken[c.event] = c.event, true
		}
	}
	last := -1
	for i, e := range out {
		if e >= 0 && e <= last {
			out[i] = -1
		}
		last = max(last, out[i])
	}
	return out
}

// take adds to b the Propositions of play; false ends the decoding.
func (p *proposer) take(play assist.Play, b *AssistBatch) bool {
	ann := p.replay(play.Event)
	if play.Kind == assist.PlayNewGame {
		if !ann.Next.GameStart && !ann.Next.MatchOver {
			ann = p.closeGame(play.Event, ann, b)
		}
		p.opening = true
		return !ann.Next.MatchOver
	}
	if ann.Next.MatchOver {
		return false
	}
	if ann.Next.GameStart && !p.opening {
		// The game is over: what is seen before the next one is no play.
		return true
	}
	p.opening = false
	a := transcript.Action{Side: play.Side, Kind: transcript.KindChecker, Dice: [2]int{play.Dice[1], play.Dice[0]}, Steps: play.Steps,
		Assist: &transcript.Assist{State: transcript.AssistState(play.Doubt)}}
	if len(play.Steps) == 0 {
		a.Kind = transcript.KindDance
	}
	if play.Side == domain.White && ann.Next.GameStart {
		// The opening roll is written player 1's die first, and the higher one plays.
		a.Dice[0], a.Dice[1] = a.Dice[1], a.Dice[0]
	}
	if play.Kind == assist.PlaySeen {
		at := p.events[play.Event].T0
		a.RollTickMS = &at
	} else {
		at := p.before(play.Event)
		if p.until >= 0 {
			// At the same instant the user's roll would go first.
			if ms, ok := p.doc.Actions[p.until].Repere(); ok && ms > 0 {
				at = min(at, ms-1)
			}
		}
		a.TickMS = &at
	}
	if play.Changed {
		a.Assist.Reason = transcript.AssistReasonPrior
	}
	if s := play.Seen; s != nil {
		seen := AssistSeen{Index: len(b.Actions), Dice: [2]int{play.SeenDice[1], play.SeenDice[0]}, Steps: s.Steps, Notation: s.Notation}
		if len(s.Steps) == 0 {
			seen.Steps, seen.Notation = []domain.CheckerStep{}, transcript.DanceNotation
		}
		a.Assist.Seen = seen.Notation
		if play.SeenDice != play.Dice {
			a.Assist.Seen = fmt.Sprintf("%d%d: %s", seen.Dice[0], seen.Dice[1], seen.Notation)
		}
		b.Seen = append(b.Seen, seen)
	}
	p.add(b, a)
	if play.Kind == assist.PlaySeen {
		p.rolled = max(p.rolled, play.Event)
	} else {
		p.rolled = max(p.rolled, play.Event-1)
	}
	return true
}

// before is an instant before event e and after the one it follows.
func (p *proposer) before(e int) int64 {
	if e == 0 {
		return 0
	}
	return p.events[e-1].T1
}

// add puts actions in b and on the copy of the draft.
func (p *proposer) add(b *AssistBatch, actions ...transcript.Action) {
	b.Actions = append(b.Actions, actions...)
	p.record(b)
}

// afterProposed is the slot after the last Proposition from at on. What the user
// did there without a roll, a double, stays where its Repère puts it.
func afterProposed(actions []transcript.Action, at int) int {
	for i := len(actions); i > at; i-- {
		if actions[i-1].WhollyProposed() {
			return i
		}
	}
	return at
}

// reach is the slot after the Propositions so far and what the user did after them,
// before event e.
func (p *proposer) reach(v transcript.Document, e int) int {
	at := p.at
	for at < len(v.Actions) && !v.Actions[at].HasRoll() {
		if ms, ok := v.Actions[at].Repere(); ok && e < len(p.events) && ms > p.events[e].T0 {
			break
		}
		at++
	}
	return at
}

// replay is the draft before event e.
func (p *proposer) replay(e int) transcript.Annotated {
	doc := p.view()
	doc.Actions = doc.Actions[:p.reach(doc, e)]
	return p.replayer.Replay(doc, len(doc.Actions))
}

// closeGame ends the game the video leaves unfinished when the board is set up
// again before event e, or when the video stops (e the number of events). Nobody saw
// how: the side Grebe sees ahead is taken for the winner, the endings of gameEndings
// tried in turn.
func (p *proposer) closeGame(e int, ann transcript.Annotated, b *AssistBatch) transcript.Annotated {
	side := ann.Next.Side
	c, ok := p.chances(ann.Next.Position, side)
	endings := gameEndings(side, c, ok, p.rollSeen(e))
	if ann.Next.Expects == transcript.KindTake {
		endings = [][]transcript.Action{{{Side: side, Kind: transcript.KindPass}}}
	}
	v := p.view()
	ms, at := p.before(e), p.reach(v, e)
	if at > 0 {
		if last, ok := v.Actions[at-1].Repere(); ok {
			ms = max(ms, last)
		}
	}
	doc := v
	for _, ending := range endings {
		for i := range ending {
			ending[i].TickMS = &ms
			ending[i].Assist = &transcript.Assist{State: transcript.AssistUncertain, Reason: AssistReasonGameEnd}
		}
		doc.Actions = append(slices.Clone(v.Actions[:at]), ending...)
		closed := p.replayer.Replay(doc, len(doc.Actions))
		forbidden := slices.ContainsFunc(closed.Actions[at:], func(i transcript.ActionInfo) bool {
			return slices.ContainsFunc(i.Inconsistencies, func(x transcript.Inconsistency) bool { return x.Kind == transcript.ImpossibleCube })
		})
		if (closed.Next.GameStart || closed.Next.MatchOver) && !forbidden {
			p.add(b, ending...)
			return closed
		}
	}
	return ann
}

// rollSeen says the dice show a roll after the last one proposed and before event e:
// a roll nobody played.
func (p *proposer) rollSeen(e int) bool {
	for k := p.rolled + 1; k < e; k++ {
		if p.rollChance(k) >= rollSeenChance {
			return true
		}
	}
	return false
}

// rollSeenChance is the chance of its likeliest roll from which an event shows a roll,
// not a hand or a die picked up: few cube gestures reach it.
const rollSeenChance = 0.7

// gameEndings are the ways a game left unfinished with side to play may have
// ended, the likeliest first, given side's chances c (ok false: unknown) and whether
// side rolled without playing.
//
// A player doubles before rolling, never after, and only while ahead: the side to
// play that is behind resigned, whether it had rolled or not. Ahead after rolling,
// the other resigned. Ahead before rolling, it doubled and the other passed, the
// usual way, or the other resigned where the rules forbid the double. The level is
// the likeliest result of the game played out.
func gameEndings(side int, c grebe.Probs, ok, rolled bool) [][]transcript.Action {
	if ok && c[chanceWin] < behind {
		return [][]transcript.Action{{{Side: side, Kind: transcript.KindResign, Level: resignLevel(c[chanceLoseGammon], c[chanceLoseBackgammon])}}}
	}
	level := 1
	if ok {
		level = resignLevel(c[chanceWinGammon], c[chanceWinBackgammon])
	}
	if rolled {
		return [][]transcript.Action{{{Side: 1 - side, Kind: transcript.KindResign, Level: level}}}
	}
	return [][]transcript.Action{
		{{Side: side, Kind: transcript.KindDouble}, {Side: 1 - side, Kind: transcript.KindPass}},
		{{Side: 1 - side, Kind: transcript.KindResign, Level: level}},
	}
}

// behind is the chance to win under which the side to play is taken for the loser.
const behind = 0.5

// The places of grebe.Probs.
const (
	chanceWin = iota
	chanceWinGammon
	chanceWinBackgammon
	chanceLoseGammon
	chanceLoseBackgammon
)

func resignLevel(gammon, backgammon float32) int {
	switch {
	case backgammon >= 0.5:
		return 3
	case gammon >= 0.5:
		return 2
	}
	return 1
}

// endEvaluators serve gameChances to the decodings of the process.
var endEvaluators = sync.Pool{New: func() any {
	e, err := grebe.NewEvaluator()
	if err != nil {
		return err
	}
	return e
}}

// gameChances are side's chances on pos at Grebe's instant tier, cube and score
// aside: who is ahead, and by how much, is all closeGame asks.
func gameChances(pos domain.Position, side int) (grebe.Probs, bool) {
	e, ok := endEvaluators.Get().(*grebe.Evaluator)
	if !ok {
		return grebe.Probs{}, false
	}
	defer endEvaluators.Put(e)
	pos.PlayerOnRoll = side
	pos.Score = [2]int{-1, -1}
	pos.Cube = domain.Cube{Owner: domain.None}
	at, err := grebe.FromDomain(&pos)
	if err != nil {
		return grebe.Probs{}, false
	}
	w, err := e.Worth(&at, 0)
	if err != nil {
		return grebe.Probs{}, false
	}
	return w.Probs, true
}
