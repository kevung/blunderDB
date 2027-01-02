package transcript

import (
	"reflect"
	"slices"
)

// Editor is the undo stack around [Apply]. The stack is in memory and nowhere else: a
// crash loses it, and reopening a draft replays the document as it was last written
// (ADR-0045 rule 1).
//
// It counts in turns, not in gestures (ADR-0127). What is being typed is taken back die by die;
// once written, the dice, the choice of the play and its validation are one step. A move
// of the Cursor is none, whoever made it.
type Editor struct {
	Doc    Document
	past   []undoStep
	future []undoStep

	// turn is the document before the first gesture of the turn being typed, nil when
	// nothing is.
	turn *Document

	// held says undo put the Cursor where the undone step was made, and the Replay must
	// not pull it onto an Inconsistency.
	held bool

	// moved is the gesture the step the last Undo or Redo went over was made of.
	moved GestureKind

	// replayer is the session's incremental [Replayer]: one session, one cache,
	// so a gesture replays only what it changed.
	replayer Replayer
}

// undoStep is one press of undo: the document it gives back, and the one redo does. A
// typing step writes nothing, and turn is then the document its turn started from.
type undoStep struct {
	before, after Document
	typing        bool
	turn          Document
	// left says the Cursor left the turn there, its dice typed and not written.
	left bool
	// kind is the gesture that made the step, the last one of a turn.
	kind GestureKind
}

// NewEditor starts an editing session on doc.
func NewEditor(doc Document) *Editor { return &Editor{Doc: doc} }

// Replay annotates the session's document, incrementally. `from` is where the
// Cursor starts looking for an Inconsistency to land on — the Action the last
// gesture touched, which [Document.Touched] names.
func (e *Editor) Replay(from int) Annotated { return e.replayer.Replay(e.Doc, from) }

// From is where a Replay after the last gesture must start looking: the Action
// that gesture wrote, else the Cursor (see Document.Touched). A held Cursor
// (Document.HoldCursor) answers the end of the document, so it stays put.
func (e *Editor) From() int {
	if e.Doc.HoldCursor || e.held {
		return len(e.Doc.Actions)
	}
	if e.Doc.HasTouched {
		return e.Doc.Touched
	}
	return e.Doc.Cursor
}

// SeekCursor puts the Cursor on an Action and loads it into the entry, as walking
// there would. It is NOT a gesture: the Cursor is not a fact of the match. It applies
// the Replay's jump to the session's document. An Action only shown there is chosen.
func (e *Editor) SeekCursor(at int) {
	was := e.Doc
	e.Doc.Shown = false
	if at < 0 {
		at = 0
	}
	if at > len(e.Doc.Actions) {
		at = len(e.Doc.Actions)
	}
	if at == e.Doc.Cursor {
		return
	}
	e.Doc.Cursor = at
	loadEntry(&e.Doc)
	e.walked(was)
}

// ShowCursor is [Editor.SeekCursor] for a Cursor nobody placed, the one that follows
// the video: the Action it lands on is only shown ([Document.Shown]). The one it is
// already on stays as it was, shown or chosen.
func (e *Editor) ShowCursor(at int) {
	was, shown := e.Doc.Cursor, e.Doc.Shown
	e.SeekCursor(at)
	e.Doc.Shown = e.Doc.Cursor < len(e.Doc.Actions) && (shown || e.Doc.Cursor != was)
}

// CanUndo reports whether there is a step to undo.
func (e *Editor) CanUndo() bool { return len(e.past) > 0 }

// CanRedo reports whether a step has been undone and not redone.
func (e *Editor) CanRedo() bool { return len(e.future) > 0 }

// Moved is the gesture the last [Editor.Undo] or [Editor.Redo] took back or gave again,
// "" when there was none: a client cannot tell from two documents a batch of
// Propositions undone from a play the user takes back.
func (e *Editor) Moved() GestureKind { return e.moved }

// Apply makes the gesture and counts it on the undo stack. A gesture that fails
// changes nothing, stack included.
func (e *Editor) Apply(g Gesture) error {
	was := e.Doc
	if was.Shown && leavesShown(g.Kind) {
		// The gesture goes to the end of the document, and so does its undo.
		was = atEnd(was)
	}
	next, err := Apply(e.Doc, g)
	if err != nil {
		return err
	}
	wrote := !sameWritten(was, next)
	if !wrote {
		next = keepWrong(was, next)
	}
	e.Doc, e.held = next, false
	switch {
	case wrote && besideTyping(g.Kind) && e.typed() && e.beneath(g):
	case wrote:
		e.written(was, g)
	case besideTyping(g.Kind):
	case g.Kind == GestureSelectCandidate && g.Assist != nil:
		// Nobody made this gesture: undo goes back to what the user did.
	case typesTurn(g.Kind) && sameTyping(was, next):
	case typesTurn(g.Kind):
		// The choice of a play belongs to the roll typed just before it.
		choice := g.Kind == GestureSelectCandidate || g.Kind == GestureEnterPlay
		if !choice || !e.typed() {
			e.typing(was, g.Kind)
		}
	default:
		e.walked(was)
	}
	return nil
}

// typesTurn reports whether a gesture that writes nothing is part of typing a turn.
func typesTurn(k GestureKind) bool {
	switch k {
	case GestureEnterDie, GestureClearDice, GestureSelectCandidate, GestureEnterPlay, GestureInsertBefore, GestureInsertAfter:
		return true
	}
	return false
}

// besideTyping reports whether a gesture writes something else than the turn being
// typed and leaves it as it is: the assistant's batches arrive between two dice.
func besideTyping(k GestureKind) bool {
	switch k {
	case GestureSetHeader, GestureSetScore, GestureSetPostCrawford, GestureSetVideo, GestureSetTimecode,
		GestureAssistPropose, GestureAssistWithdraw, GestureAssistAccept:
		return true
	}
	return false
}

// endsTurn reports whether a gesture is what writes the turn being typed: its
// validation, or the walk that commits a correction.
func endsTurn(k GestureKind) bool {
	switch k {
	case GestureValidate, GestureDance, GestureCursorBack, GestureCursorForward, GestureCursorTo:
		return true
	}
	return false
}

// typed reports whether the last step is one of the turn being typed.
func (e *Editor) typed() bool {
	return e.turn != nil && len(e.past) > 0 && e.past[len(e.past)-1].typing
}

// written counts a gesture that changed what is written, made on was.
func (e *Editor) written(was Document, g Gesture) {
	e.future = nil
	if played := e.playedFirst(was, g); played != nil {
		// A double on a play still pending writes two things, undone one by one.
		e.fold(was, *played, GestureValidate)
		if !sameWritten(*played, e.Doc) {
			e.past = append(e.past, undoStep{before: *played, after: e.Doc, kind: g.Kind})
		}
		return
	}
	if endsTurn(g.Kind) || !unwrittenDice(was) {
		e.fold(was, e.Doc, g.Kind)
		return
	}
	// Anything else made on a roll under way gives that roll back.
	e.past = append(e.past, undoStep{before: was, after: e.Doc, kind: g.Kind})
	e.turn = nil
	if en := e.Doc.Entry; besideTyping(g.Kind) && en != nil {
		rest := e.Doc
		if en.Mode == EntryNew {
			rest.Entry = &Entry{Side: en.Side, Mode: EntryNew, At: en.At}
		} else {
			loadEntry(&rest)
		}
		rest.pendingBoard = nil
		e.turn = &rest
	}
}

// playedFirst is the document with the pending play a cube action or a resignation
// validates on its way, nil when it validates none.
func (e *Editor) playedFirst(was Document, g Gesture) *Document {
	switch g.Kind {
	case GestureDouble, GestureTake, GesturePass, GestureResign, GestureForfeit:
	default:
		return nil
	}
	resigns := g.Kind == GestureResign || g.Kind == GestureForfeit
	if en := was.Entry; en == nil || !en.Selected || resigns && resignsOnRoll(was, g) {
		return nil
	}
	played, err := Apply(was, Gesture{Kind: GestureValidate})
	if err != nil || sameWritten(was, played) {
		return nil
	}
	return &played
}

// fold makes one step of the turn being typed and what wrote it: undo gives back the
// document as it was before the first of its dice.
func (e *Editor) fold(was, after Document, kind GestureKind) {
	if e.turn != nil {
		was = *e.turn
	}
	e.dropTyping()
	e.past = append(e.past, undoStep{before: was, after: after, kind: kind})
	e.turn = nil
}

// typing counts one gesture of a turn not written yet.
func (e *Editor) typing(was Document, kind GestureKind) {
	if e.turn == nil {
		// What is left of a turn walked away from goes once another starts.
		e.dropTyping()
		e.turn = &was
	}
	e.future = nil
	e.past = append(e.past, undoStep{before: was, after: e.Doc, typing: true, turn: *e.turn, kind: kind})
}

// walked ends the turn being typed: the Cursor left it. That is no step, unless dice
// were typed and not written: undo gives them back, where they were.
func (e *Editor) walked(was Document) {
	switch {
	case e.turn == nil:
	case unwrittenDice(was):
		e.typing(was, GestureEnterDie)
		e.past[len(e.past)-1].left = true
	default:
		e.dropTyping()
	}
	e.turn = nil
}

func (e *Editor) dropTyping() {
	for len(e.past) > 0 && e.past[len(e.past)-1].typing {
		e.past = e.past[:len(e.past)-1]
	}
}

// beneath counts a gesture made beside the turn being typed as if it came before it, so
// that undo still takes back the last die first. It reports false, and changes
// nothing, when the gesture does not read the same without that turn, or leaves a
// step of it showing nothing.
func (e *Editor) beneath(g Gesture) bool {
	first := len(e.past)
	for first > 0 && e.past[first-1].typing {
		first--
	}
	redo := func(doc Document) (Document, bool) {
		next, err := Apply(doc, g)
		return next, err == nil && sameWritten(next, e.Doc)
	}
	turn, ok := redo(*e.turn)
	if !ok {
		return false
	}
	steps := []undoStep{{before: *e.turn, after: turn, kind: g.Kind}}
	for _, s := range e.past[first:] {
		before, ok1 := redo(s.before)
		after, ok2 := redo(s.after)
		// A step the gesture empties typed on what it took away: there is no turn left
		// to keep above it.
		if !ok1 || !ok2 || sameTyping(before, after) {
			return false
		}
		steps = append(steps, undoStep{before: before, after: after, typing: true, turn: turn, kind: s.kind})
	}
	e.past = append(e.past[:first:first], steps...)
	e.turn, e.future = &turn, nil
	return true
}

// Undo gives back the last turn, or the last die of the one being typed, reporting
// whether there was one. The Cursor goes where that was done.
func (e *Editor) Undo() bool {
	e.moved = ""
	if len(e.past) == 0 {
		return false
	}
	s := e.past[len(e.past)-1]
	e.past = e.past[:len(e.past)-1]
	if s.typing && e.turn != nil {
		// With the play chosen since.
		s.after = e.Doc
	}
	e.future = append(e.future, s)
	e.Doc, e.held, e.turn, e.moved = s.before, true, nil, s.kind
	if len(e.past) > 0 && e.past[len(e.past)-1].typing {
		turn := e.past[len(e.past)-1].turn
		e.turn = &turn
	}
	return true
}

// Redo steps forward again, reporting whether there was anything to redo.
func (e *Editor) Redo() bool {
	e.moved = ""
	if len(e.future) == 0 {
		return false
	}
	s := e.future[len(e.future)-1]
	e.future = e.future[:len(e.future)-1]
	e.past = append(e.past, s)
	e.Doc, e.held, e.turn, e.moved = s.after, false, nil, s.kind
	if s.typing && !s.left {
		turn := s.turn
		e.turn = &turn
	}
	return true
}

// SetMatchID states which Match the draft has produced, on the document AND on
// every document of the undo stack. It is a fact about the library, not a
// gesture: undoing past a save must not forget the Match, or the next save
// would create a second one. It pushes nothing.
func (e *Editor) SetMatchID(id *int64) {
	set := func(doc *Document) {
		if id == nil {
			doc.Header.MatchID = nil
			return
		}
		v := *id
		doc.Header.MatchID = &v
	}
	set(&e.Doc)
	if e.turn != nil {
		set(e.turn)
	}
	for _, steps := range [][]undoStep{e.past, e.future} {
		for i := range steps {
			set(&steps[i].before)
			set(&steps[i].after)
			set(&steps[i].turn)
		}
	}
}

// unwrittenDice reports whether a roll is being typed that no Action carries yet.
func unwrittenDice(doc Document) bool {
	e := doc.Entry
	if e == nil || e.Dice[0] == 0 {
		return false
	}
	return e.Mode == EntryNew || e.At >= len(doc.Actions) || e.Dice != doc.Actions[e.At].Dice
}

// sameTyping reports whether two documents that write the same show the same thing being
// typed: a slot opened at the end is where the Cursor already was.
func sameTyping(a, b Document) bool {
	entry := func(doc Document) Entry {
		if doc.Entry == nil {
			return proposedEntry(doc)
		}
		return *doc.Entry
	}
	x, y := entry(a), entry(b)
	return a.Cursor == b.Cursor && a.Shown == b.Shown && x.At == y.At && x.Mode == y.Mode && x.Side == y.Side &&
		x.Dice == y.Dice && x.Selected == y.Selected && slices.Equal(x.Steps, y.Steps) && sameBoard(a.pendingBoard, b.pendingBoard)
}

// sameWritten reports whether two documents write the same row: header, Actions and the
// boundary waiting at the end, everything but the Cursor and the Entry.
func sameWritten(a, b Document) bool {
	if len(a.Actions) != len(b.Actions) || a.FormatVersion != b.FormatVersion ||
		!reflect.DeepEqual(a.Header, b.Header) || !reflect.DeepEqual(a.NextScore, b.NextScore) {
		return false
	}
	for i := range a.Actions {
		if !sameFact(a.Actions[i], b.Actions[i]) {
			return false
		}
	}
	return true
}

// sameFact is [sameAction] and what a Replay does not read: Repères, durations,
// provenance. A Proposition's chance of error is left out: a batch decoded again that
// only measures it anew writes nothing.
func sameFact(a, b Action) bool {
	ms := func(p, q *int64) bool { return p == q || p != nil && q != nil && *p == *q }
	return sameAction(a, b) && ms(a.RollTickMS, b.RollTickMS) && ms(a.TickMS, b.TickMS) &&
		ms(a.DecisionMS, b.DecisionMS) && ms(a.CubeDecisionMS, b.CubeDecisionMS) &&
		a.Accepted == b.Accepted && (a.Assist == nil) == (b.Assist == nil) &&
		(a.Assist == nil || a.Assist.sameBut(*b.Assist))
}

// sameBut reports whether two Assists say the same but for their chance of error.
func (a Assist) sameBut(b Assist) bool {
	a.Wrong, b.Wrong = 0, 0
	return a == b
}

// keepWrong is next, which writes what was writes, with was's chances of error: a
// gesture that writes nothing leaves the stored draft as it is.
func keepWrong(was, next Document) Document {
	if len(was.Actions) != len(next.Actions) {
		return next
	}
	cloned := false
	for i := range next.Actions {
		a, b := was.Actions[i].Assist, next.Actions[i].Assist
		if a == nil || b == nil || a.Wrong == b.Wrong {
			continue
		}
		if !cloned {
			// The Actions may be shared with was or with a step of the history.
			next.Actions, cloned = slices.Clone(next.Actions), true
		}
		kept := *b
		kept.Wrong = a.Wrong
		next.Actions[i].Assist = &kept
	}
	return next
}
