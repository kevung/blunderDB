package transcript

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// AssistState is how sure the assistant is of a Proposition (ADR-0126 rule 7): a
// calibrated measure in three states. The panel calls the last two "doubtful".
type AssistState string

const (
	// AssistSure is a Proposition under the threshold where the measured error
	// rate of the sure ones stays under the plan's target.
	AssistSure AssistState = "sure"
	// AssistCheck is a Proposition to look at again.
	AssistCheck AssistState = "check"
	// AssistUncertain is a Proposition the assistant could not see: written to
	// close a game it did not watch end, or a play whose roll or board no picture
	// shows.
	AssistUncertain AssistState = "uncertain"
)

// Valid reports whether s is one of the three states.
func (s AssistState) Valid() bool {
	return s == AssistSure || s == AssistCheck || s == AssistUncertain
}

// Doubtful reports whether the panel shows a Proposition in this state as doubtful.
func (s AssistState) Doubtful() bool { return s == AssistCheck || s == AssistUncertain }

// AssistReasonPrior is the Reason of a play the pictures alone would not have chosen:
// the engine's prior preferred it (ADR-0126 rule 4).
const AssistReasonPrior = "prior"

// Assist is what a Proposition carries: its state and why.
type Assist struct {
	State AssistState `json:"state"`
	// Reason is a key the panel words, [AssistReasonPrior] for one, or a text it
	// shows as it is.
	Reason string `json:"reason,omitempty"`
	// Seen is the play the pictures alone show, in notation, where the prior
	// preferred the Action's; its roll goes first, "62: 24/18 13/11", when it is not
	// the Action's either.
	Seen string `json:"seen,omitempty"`
	// PlayOnly says the user typed the roll: the play alone is proposed, and the
	// roll and its Repère outlive it. The engine sets it, never the caller.
	PlayOnly bool `json:"play_only,omitempty"`
	// Wrong is the chance, from 0 to 1, that the play is not the one played, all
	// that precedes it being right: the panel grades its doubtful ones by it. The
	// State is not drawn from it alone, so a play to check may have a low one.
	Wrong float64 `json:"wrong,omitempty"`
}

// Check refuses a state that does not exist, and a sure one on a play the prior
// changed: that one is always shown as to look at again.
func (a Assist) Check() error {
	if !a.State.Valid() {
		return badGesture("assist state %q is none of sure, check, uncertain", a.State)
	}
	if a.State == AssistSure && (a.Reason == AssistReasonPrior || a.Seen != "") {
		return badGesture("a play the engine's prior changed is never sure")
	}
	if !(a.Wrong >= 0 && a.Wrong <= 1) {
		return badGesture("assist wrong %v is no chance between 0 and 1", a.Wrong)
	}
	return nil
}

// Acceptance says how a Proposition became a fact of the user.
type Acceptance string

const (
	// AcceptedOne is a Proposition validated by Enter, one at a time: the user
	// looked at it, so it is verified.
	AcceptedOne Acceptance = "one"
	// AcceptedBulk is a Proposition accepted with every one before it
	// ([GestureAssistAccept]): nobody looked at it on its own.
	AcceptedBulk Acceptance = "bulk"
)

// Provenance is who wrote an Action and how the user took it (ADR-0126 rule 5).
type Provenance string

const (
	// ProvenanceUser is typed or corrected by the user.
	ProvenanceUser Provenance = "user"
	// ProvenanceAcceptedOne is a Proposition accepted one at a time (Enter).
	ProvenanceAcceptedOne Provenance = "accepted_one"
	// ProvenanceAcceptedBulk is a Proposition accepted in bulk.
	ProvenanceAcceptedBulk Provenance = "accepted_bulk"
	// ProvenanceProposed is a Proposition nobody has reviewed.
	ProvenanceProposed Provenance = "proposed"
)

// Provenance returns the Action's provenance. An Accepted value no version
// writes reads as a bulk acceptance: never verified by mistake.
func (a Action) Provenance() Provenance {
	switch {
	case a.Assist != nil:
		return ProvenanceProposed
	case a.Accepted == "":
		return ProvenanceUser
	case a.Accepted == AcceptedOne:
		return ProvenanceAcceptedOne
	}
	return ProvenanceAcceptedBulk
}

// Verified is the one bit of provenance the Match keeps: true when the user typed
// or corrected the Action, or accepted it on its own. It is what local learning
// reads (ADR-0126 rule 9), never what an analysis or a statistic does.
func (a Action) Verified() bool {
	p := a.Provenance()
	return p == ProvenanceUser || p == ProvenanceAcceptedOne
}

// WhollyProposed says whether nothing of a comes from the user: a Proposition whose
// roll he did not type either.
func (a Action) WhollyProposed() bool { return a.Assist != nil && !a.Assist.PlayOnly }

// accept makes a Proposition a fact of the user, as how says.
func (a *Action) accept(how Acceptance) {
	if a.Assist != nil {
		a.Assist, a.Accepted = nil, how
	}
}

// AssistCount counts the document's Propositions, and among them the doubtful ones.
func AssistCount(doc Document) (proposals, doubtful int) {
	for _, a := range doc.Actions {
		if a.Assist == nil {
			continue
		}
		proposals++
		if a.Assist.State.Doubtful() {
			doubtful++
		}
	}
	return proposals, doubtful
}

// assistPropose is GestureAssistPropose: the Propositions at or after g.At are
// replaced by g.Actions; every fact of the user there stays, in its order,
// merged with the new ones by Repère. With g.HasTo only those before g.To are
// replaced: the ones from it on stay, as the user's facts do.
func assistPropose(doc, out Document, g Gesture) (Document, error) {
	if g.At < 0 || g.At > len(out.Actions) {
		return doc, badGesture("no slot %d in a document of %d actions", g.At, len(out.Actions))
	}
	to := len(out.Actions)
	if g.HasTo {
		if g.To < g.At || g.To > len(out.Actions) {
			return doc, badGesture("no slots [%d, %d) in a document of %d actions", g.At, g.To, len(out.Actions))
		}
		to = g.To
	}
	proposed := make([]Action, len(g.Actions))
	for i, a := range g.Actions {
		if err := checkProposition(a); err != nil {
			return doc, err
		}
		proposed[i] = a.clone()
		proposed[i].Accepted, proposed[i].Assist.PlayOnly = "", false
	}
	// A correction typed over a Proposition about to be replaced is the user's:
	// it is written first, so it is kept with the other facts of the user.
	if e := out.Entry; e != nil && e.Mode == EntryReplace && e.At >= g.At && e.At < to &&
		out.Actions[e.At].Assist != nil {
		out = commitCorrection(out)
	}

	tail := out.Actions[g.At:]
	merged, slotOf := mergeProposed(out.Actions, g.At, to, proposed)

	remap := func(at int) int {
		if at < g.At {
			return at
		}
		return slotOf[min(at-g.At, len(tail))]
	}
	out.Actions = merged
	out.Cursor = remap(clampSlot(out.Cursor, len(tail)+g.At))
	if e := out.Entry; e != nil {
		replacing := e.Mode == EntryReplace && e.At >= g.At && e.At < to
		if replacing && tail[e.At-g.At].replaceable() {
			// An unready correction of a replaced Proposition has nothing left
			// to correct.
			out.Entry = nil
		} else {
			e.At = remap(clampSlot(e.At, g.At+len(tail)))
		}
	}
	resolveBoards(&out, g.At)
	settleAssist(&out, g.At)
	return out, nil
}

// MergeProposed is actions once the Propositions from slot at on are replaced by
// proposed, as [GestureAssistPropose] does: for a caller that follows what its
// gestures will leave without paying for each one's Replay.
func MergeProposed(actions []Action, at int, proposed []Action) []Action {
	return MergeProposedUntil(actions, at, len(actions), proposed)
}

// MergeProposedUntil is MergeProposed replacing only the Propositions in [at, to): those
// from slot to on stay, as the user's facts do.
func MergeProposedUntil(actions []Action, at, to int, proposed []Action) []Action {
	merged, _ := mergeProposed(actions, at, to, proposed)
	return merged
}

// mergeProposed also says where the slots from at on go: slotOf[i] for slot at+i,
// the end being the last one.
func mergeProposed(actions []Action, at, to int, proposed []Action) (merged []Action, slotOf []int) {
	tail := actions[at:]
	merged = make([]Action, 0, len(actions)+len(proposed))
	merged = append(merged, actions[:at]...)
	slotOf = make([]int, len(tail)+1)
	after := at // the slot right after the last fact of the user placed so far
	i, j := 0, 0
	for i < len(tail) || j < len(proposed) {
		for i < len(tail) && at+i < to && tail[i].replaceable() {
			slotOf[i] = after
			i++
		}
		if i >= len(tail) && j >= len(proposed) {
			break
		}
		if i < len(tail) && (j >= len(proposed) || userFirst(tail[i], proposed[j])) {
			slotOf[i] = len(merged)
			merged = append(merged, tail[i])
			after = len(merged)
			i++
			continue
		}
		merged = append(merged, proposed[j])
		j++
	}
	slotOf[len(tail)] = after
	return merged, slotOf
}

// checkProposition refuses an Action that does not say it is a Proposition.
func checkProposition(a Action) error {
	if a.Assist == nil {
		return badGesture("a proposed %s carries no assist", a.Kind)
	}
	if err := a.Assist.Check(); err != nil {
		return err
	}
	switch a.Kind {
	case KindChecker, KindDance, KindUnrecorded, KindDouble, KindTake, KindPass, KindResign, KindForfeit:
	default:
		return badGesture("unknown action kind %q", a.Kind)
	}
	if a.Side != domain.Black && a.Side != domain.White {
		return badGesture("side %d is neither 0 nor 1", a.Side)
	}
	return nil
}

// repereOf is the instant an Action is placed at when merged: the dice's fall for a
// roll, the action's own instant otherwise, and for a cube action without one that of
// the roll it was written before. ok is false when it has none.
func repereOf(a Action) (ms int64, ok bool) {
	first, second := a.TickMS, a.RollTickMS
	if rolls(a.Kind) {
		first, second = second, first
	}
	switch {
	case first != nil:
		return *first, true
	case second != nil:
		return *second, true
	}
	return 0, false
}

// Repere is the instant a is placed at in the video; ok is false when it has none.
func (a Action) Repere() (ms int64, ok bool) { return repereOf(a) }

// HasRoll says whether a starts with a roll.
func (a Action) HasRoll() bool { return rolls(a.Kind) }

// userFirst says whether the fact of the user u goes before the Proposition p. An
// Action without a Repère keeps its place behind the one before it; at the same
// instant a double goes before a roll, and the user before the assistant.
func userFirst(u, p Action) bool {
	um, uok := repereOf(u)
	pm, pok := repereOf(p)
	switch {
	case !uok:
		return true
	case !pok:
		return false
	case precedesItsRoll(u, p, um, pm):
		return true
	case um != pm:
		return um < pm
	case p.Kind == KindDouble && rolls(u.Kind):
		return false
	}
	return true
}

// reDecodeDrift is how much earlier a roll decoded again may be placed than the instant a
// cube action written before it kept.
const reDecodeDrift = 1000

// precedesItsRoll says whether the cube action u, placed only by the instant of the roll
// it was written before, still goes before the roll p of the side that doubled decoded a
// little earlier: decoding again moves the instants, not what was played.
func precedesItsRoll(u, p Action, um, pm int64) bool {
	if u.TickMS != nil || !rolls(p.Kind) || pm >= um || um-pm > reDecodeDrift {
		return false
	}
	switch u.Kind {
	case KindDouble:
		return p.Side == u.Side
	case KindTake:
		return p.Side == opponent(u.Side)
	}
	return false
}

// resolveBoards gives the steps to every Proposition from `from` on that states
// only the board it reaches: the legal play reaching it, or, when none does, the
// board kept as an illegal play, which the Replay marks.
func resolveBoards(doc *Document, from int) {
	s := newState(doc.Header)
	for i := range doc.Actions {
		a := &doc.Actions[i]
		if i >= from && a.Assist != nil && a.Kind == KindChecker && len(a.Steps) == 0 && a.BoardAfter != nil {
			probe := s.clone()
			info := probe.step(i, *a)
			if info.HasPosition {
				before := info.Before
				if play := findPlay(domain.LegalMoves(&before), *a.BoardAfter); play != nil {
					a.Steps = append([]domain.CheckerStep(nil), play.Steps...)
					a.BoardAfter, a.BoardBefore = nil, nil
				} else {
					b := before.Board
					a.BoardBefore = &b
				}
			}
		}
		s.step(i, *a)
	}
}

// settleAssist ends an assist gesture that rewrote the document from `at`: the
// Replay looks for marks from there without pulling the Cursor, and a Cursor
// left on an Action with nothing being typed has it loaded, as a walk would.
func settleAssist(doc *Document, at int) {
	doc.Touched, doc.HasTouched = clampSlot(at, len(doc.Actions)), true
	doc.HoldCursor = true
	doc.pendingBoard = nil
	if doc.Entry == nil {
		loadEntry(doc)
	}
}

// assistWithdraw is GestureAssistWithdraw: the Propositions in [g.At, g.To) are
// removed; nothing of the user's moves. Where he typed the roll, only the play goes.
// The doubles written for a stated cube value go only when nothing else is withdrawn
// with them, each with its take: withdrawing every Proposition must not silently
// bring a value the user typed back to 1.
func assistWithdraw(doc, out Document, g Gesture) (Document, error) {
	n := len(out.Actions)
	if g.At < 0 || g.To > n || g.At >= g.To {
		return doc, badGesture("no actions in [%d, %d) of a document of %d", g.At, g.To, n)
	}
	pairs := statedCubeWithdrawn(out.Actions, g.At, g.To)
	slotOf := make([]int, n+1)
	kept := make([]Action, 0, n)
	removed, unplayed := false, n
	for i, a := range out.Actions {
		slotOf[i] = len(kept)
		if pairs[i] {
			removed = true
			continue
		}
		if i >= g.At && i < g.To && a.Assist != nil && !a.forStatedCube() {
			removed = true
			if a.WhollyProposed() {
				continue
			}
			unplayed = min(unplayed, i)
			a = Action{Side: a.Side, Kind: KindUnrecorded, Dice: a.Dice, Score: a.Score,
				RollTickMS: a.RollTickMS, TickMS: a.TickMS}
		}
		kept = append(kept, a)
	}
	slotOf[n] = len(kept)
	if !removed {
		return out, nil
	}
	if e := out.Entry; e != nil {
		if e.Mode == EntryReplace && e.At >= 0 && e.At < n && out.Actions[e.At].Assist != nil &&
			e.At >= g.At && e.At < g.To {
			out.Entry = nil
		} else {
			e.At = slotOf[clampSlot(e.At, n)]
		}
	}
	out.Cursor = slotOf[clampSlot(out.Cursor, n)]
	out.Actions = kept
	if unplayed < n {
		keepGames(&out, Replay(doc, 0).Games, unplayed, slotOf)
	}
	settleAssist(&out, slotOf[g.At])
	return out, nil
}

// keepGames declares the score of each game after the Action unplayed that its play, now
// gone, no longer lets open: on a board nobody knows a bear-off ends nothing, and the
// next game would be taken for the same one. games are those before the withdrawal, and
// slotOf says where each of their Actions went.
func keepGames(doc *Document, games []GameInfo, unplayed int, slotOf []int) {
	for _, g := range games {
		if g.First <= unplayed || slotOf[g.First] == slotOf[g.First+1] {
			continue
		}
		if at := slotOf[g.First]; doc.Actions[at].Score == nil && !Replay(*doc, 0).Actions[at].OpensGame {
			score := g.InitialScore
			doc.Actions[at].Score = &score
		}
	}
}

// assistAccept is GestureAssistAccept: every Proposition before g.To becomes a
// fact of the user, accepted in bulk. Nothing is rewritten but the provenance, so
// nothing is replayed and the Cursor stays.
func assistAccept(doc, out Document, g Gesture) (Document, error) {
	if g.To < 0 || g.To > len(out.Actions) {
		return doc, badGesture("no slot %d in a document of %d actions", g.To, len(out.Actions))
	}
	if g.Reviewed && ReviewPendingBefore(Replay(out, 0), g.To) {
		return doc, ErrReviewPending
	}
	for i := range out.Actions[:g.To] {
		// A double written for a stated cube value stays one, so that typing a lower
		// value can still take it back: accepting in bulk is no look at it.
		if !out.Actions[i].forStatedCube() {
			out.Actions[i].accept(AcceptedBulk)
		}
	}
	out.HoldCursor = true
	return out, nil
}
