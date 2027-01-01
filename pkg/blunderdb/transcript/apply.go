package transcript

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// GestureKind is one of the acts of fonctionnel.md §2. Each is a pure function of the
// document: [Apply] returns the document the gesture makes, and changes nothing else.
type GestureKind string

const (
	// GestureCreate opens an empty draft. It reads the document it is given only for
	// its length, which a new draft inherits from the last one.
	GestureCreate GestureKind = "create"
	// GestureEnterDie fills the first free die of the Action being typed; once both
	// are full it starts the roll again. On a game's first play the two dice are the
	// opening roll, player 1's die then player 2's: the higher one gives the play to
	// its side, and a double names no one. Retyping the roll a first play already
	// has, in either order, leaves its camp and its order alone.
	GestureEnterDie GestureKind = "enter_die"
	// GestureClearDice empties both dice of an Action not yet validated.
	GestureClearDice GestureKind = "clear_dice"
	// GestureSelectCandidate picks one of [Candidates] as the play that was made.
	GestureSelectCandidate GestureKind = "select_candidate"
	// GestureEnterPlay records a play typed or made on the board rather than picked
	// from the candidates — the one path by which an illegal move enters.
	GestureEnterPlay GestureKind = "enter_play"
	// GestureValidate records the Action being typed at the Cursor.
	GestureValidate GestureKind = "validate"
	// GestureDance records a roll that allowed no play.
	GestureDance GestureKind = "dance"
	// GestureDouble, GestureTake, GesturePass and GestureResign record the cube and
	// the end of a game. The cube validates a play left pending before it; a
	// resignation takes it back: whoever rolled and did not validate is the one who
	// resigns, the roll kept without a play ([resignsOnRoll]).
	GestureDouble GestureKind = "double"
	GestureTake   GestureKind = "take"
	GesturePass   GestureKind = "pass"
	GestureResign GestureKind = "resign"
	// GestureForfeit gives the whole match up (KindForfeit): timed, undone and
	// replayed as a resignation is, and like a won match it ends the document.
	GestureForfeit GestureKind = "forfeit"
	// GestureCursorBack and GestureCursorForward move the Cursor and load the Action
	// it lands on, whose dice and play the next entry corrects in place.
	GestureCursorBack    GestureKind = "cursor_back"
	GestureCursorForward GestureKind = "cursor_forward"
	// GestureCursorTo puts the Cursor at once where walking to the Action
	// Gesture.At names would leave it — the end of the document past the last
	// one, the hole in front of it when Gesture.Hole says so — committing the
	// correction it leaves as a step does. A click is one gesture, not a walk:
	// one round trip and one Replay whatever the distance.
	GestureCursorTo GestureKind = "cursor_to"
	// GestureCorrect loads the Action under the Cursor for correction in place.
	GestureCorrect GestureKind = "correct"
	// GestureInsertBefore and GestureInsertAfter expect a new Action beside the
	// Cursor, proposing the side that keeps the sequence coherent.
	GestureInsertBefore GestureKind = "insert_before"
	GestureInsertAfter  GestureKind = "insert_after"
	// GestureDelete removes the decision being edited (written or being typed) and
	// steps back to the previous one, loaded for correction (ADR-0050). Later
	// Actions keep their side: one local double turn (ADR-0045 rule 4).
	GestureDelete GestureKind = "delete"
	// GestureDeleteMany removes the Actions Gesture.Slots names, in one step to
	// undo, and steps back to the decision before the first of them.
	GestureDeleteMany GestureKind = "delete_many"
	// GestureDoubleTakeBefore writes, before the roll Gesture.At names, the double of
	// the side that rolls and the other side's take, in one step to undo. It is
	// refused where [ActionInfo.MayDouble] is false. Nobody saw when the cube was
	// turned: neither Action gets a Repère, whatever instant the gesture carries, and
	// both keep that of the roll to stay before it ([Action.RollTickMS]).
	GestureDoubleTakeBefore GestureKind = "double_take_before"
	// GestureCubeValue states the cube, Gesture.Cube, at the end of the game whose
	// pass or resignation — or the double that pass answers — Gesture.At names: on a
	// pass the cube before the offer, the points it wins; on a resignation the cube it
	// is multiplied by. A double accepted is what a video shows least, and without it
	// every position after it and the score are wrong. The end becomes the user's;
	// the doubles and takes that reach the value are written as Propositions
	// ([AssistReasonCubeValue]), in one step to undo, as late in the game as the
	// turns allow ([statedCube]). Typing again replaces them; the user's own doubles
	// stay, and a value below them is refused, as one the rules cannot reach.
	GestureCubeValue GestureKind = "cube_value"
	// GestureResignAfterRoll says the side that rolled the dice at Gesture.At resigned
	// there without playing them, at Gesture.Level: the roll stays without its play,
	// the resignation follows it, and every later Action of that game goes, the game
	// being over; later games are untouched. One step to undo. Both Actions are the
	// user's, so that decoding the video again stops at that roll. Nobody timed the
	// resignation: it is placed as any resignation written without an instant.
	GestureResignAfterRoll GestureKind = "resign_after_roll"
	// GestureFlipSide gives the Action under the Cursor to the other camp.
	GestureFlipSide GestureKind = "flip_side"
	// GestureFlipOnward gives the Action under the Cursor and every one after it, to
	// the end of its game, to the other camp: a roll forgotten or typed twice leaves
	// them all on the wrong side. It is the one gesture that moves the side of
	// Actions it was not aimed at (ADR-0045 rule 4).
	GestureFlipOnward GestureKind = "flip_onward"
	// GestureSetLength changes the match length (money included) and states the
	// session's rules. It is the only path to a length; a full Replay follows.
	GestureSetLength GestureKind = "set_length"
	// GestureSwapPlayers exchanges the two players: names, every side, and the board,
	// which is why every play's steps are mirrored with them.
	GestureSwapPlayers GestureKind = "swap_players"
	// GestureSetHeader writes the DESCRIPTIVE head (names, event, place, round,
	// date, transcriber, tournament). Length, rules ([GestureSetLength]) and match
	// id are kept: a form that omitted one would otherwise turn a match into money
	// play, or make a saved draft file a second Match.
	GestureSetHeader GestureKind = "set_header"
	// GestureSetScore declares (or, with a nil Gesture.Score, clears) the score of
	// the game whose first Action is Gesture.At (ADR-0053).
	GestureSetScore GestureKind = "set_score"
	// GestureSetPostCrawford states (Gesture.PostCrawford) whether the document
	// starts after the Crawford game ([Header.PostCrawford]).
	GestureSetPostCrawford GestureKind = "set_post_crawford"
	// GestureSetVideo states the whole video the Repères refer to: the media
	// (Gesture.VideoSource), its internet link (Gesture.VideoURL) and the
	// match's interval in it (Gesture.VideoStartMS, VideoEndMS), each part
	// the gesture leaves empty being cleared (ADR-0082 rule 4).
	GestureSetVideo GestureKind = "set_video"
	// GestureSetTimecode posts Repères on the Action under the Cursor: the
	// instant of the action (Gesture.TickMS, when HasTick) and the instant of
	// the roll (Gesture.RollTickMS, when HasRollTick), a negative value
	// clearing it. It is the explicit gesture of ADR-0082 rule 3.
	GestureSetTimecode GestureKind = "set_timecode"
	// GestureUndo and GestureRedo are named here for one spelling, but [Apply]
	// refuses them: the stack lives in [Editor], and the session layer routes them
	// to [Editor.Undo] and [Editor.Redo].
	GestureUndo GestureKind = "undo"
	GestureRedo GestureKind = "redo"
	// GestureSeekCursor puts the Cursor on the Action Gesture.At names, the end
	// of the document past the last one, as [Editor.SeekCursor] does. Like undo
	// it is a gesture of the session that [Apply] refuses: a Cursor that follows
	// a playing video must not fill the undo stack with steps nobody took.
	GestureSeekCursor GestureKind = "seek_cursor"

	// GestureAssistPropose replaces the Propositions at or after At by Actions,
	// each one a Proposition, and keeps every fact of the user there, a roll he
	// typed included, merged with them by Repère (ADR-0126 rule 6). A proposed play that gives only
	// BoardAfter gets the steps of the legal play reaching it, or stays an
	// illegal play, marked.
	GestureAssistPropose GestureKind = "assist_propose"
	// GestureAssistWithdraw removes the Propositions of [At, To): one, or all. A
	// play proposed on a roll the user typed leaves that roll, its play unrecorded.
	GestureAssistWithdraw GestureKind = "assist_withdraw"
	// GestureAssistAccept makes every Proposition before To a fact of the user,
	// accepted in bulk. Validating one with Enter, or correcting it in place,
	// accepts it on its own.
	GestureAssistAccept GestureKind = "assist_accept"
)

// Gesture is a gesture and what it needs. Only the fields its Kind names are read.
type Gesture struct {
	Kind GestureKind

	// Die is the pip entered by GestureEnterDie.
	Die int
	// Candidate indexes [Candidates] for GestureSelectCandidate, which refuses it when
	// the gesture also gives Steps and they are not that play's.
	Candidate int
	// Steps and BoardAfter carry a play entered by hand (GestureEnterPlay).
	// BoardAfter is kept only when no legal play reaches it.
	Steps      []domain.CheckerStep
	BoardAfter *domain.Board
	// Side names the camp of a cube action or a resignation; HasSide distinguishes
	// "player 1" from "not stated", since the zero value is a real side.
	Side    int
	HasSide bool
	// Level is a resignation's value in games (1, 2 or 3).
	Level int
	// MatchLength is the length GestureCreate and GestureSetLength set. HasLength
	// distinguishes a money session (0) from an unstated length.
	MatchLength int
	HasLength   bool
	// Jacoby and Beaver are the session's rules, read only when HasRules says they
	// were stated: a money draft is Jacoby by default, and a zero value must not
	// silently turn that default off.
	HasRules bool
	Jacoby   bool
	Beaver   bool
	// Header is what GestureSetHeader writes.
	Header Header
	// At is the index of the Action a gesture about one written Action names —
	// the game's first Action for GestureSetScore, the roll for
	// GestureDoubleTakeBefore.
	At int
	// Cube is the value GestureCubeValue states: 1, 2, 4, 8…
	Cube int
	// Score is the score GestureSetScore declares, points of player 1 then of
	// player 2; nil clears the declaration.
	Score *[2]int

	// TickMS is the instant of the video, in milliseconds, the gesture was made
	// at, read only when HasTick says a video is playing: 0 is a real instant.
	// GestureEnterDie posts it as the roll's Repère, GestureEnterPlay,
	// GestureValidate, GestureDance and the cube gestures as the action's —
	// on a NEW Action only, a correction in place keeping the Repères it had
	// (ADR-0082 rule 3). GestureSetTimecode writes it, and RollTickMS when
	// HasRollTick, on the Action under the Cursor, a negative value clearing.
	TickMS      int64
	HasTick     bool
	RollTickMS  int64
	HasRollTick bool
	// VideoSource is the media GestureSetVideo attaches, "" to detach;
	// VideoURL its internet link, VideoStartMS and VideoEndMS the match's
	// interval in it, in milliseconds (nil: the media's start, its end).
	VideoSource  string
	VideoURL     string
	VideoStartMS *int64
	VideoEndMS   *int64
	// PostCrawford is what GestureSetPostCrawford declares.
	PostCrawford bool
	// Shown, for GestureSeekCursor, says the Cursor only shows the Action, nobody
	// having chosen it: the next roll or cube action is written at the end of the
	// document ([Document.Shown]).
	Shown bool
	// Hole, for GestureCursorTo, aims at the hole of a double turn in front of
	// the Action At names rather than at that Action (ADR-0054).
	Hole bool
	// Assist, for GestureSelectCandidate, says the assistant picks the play, in
	// this state: the Entry keeps it, and any gesture that ends the turn writes a
	// Proposition. An empty State gives the line back to the engine. Either way
	// the selection is no step for undo. The user's own pick carries none and
	// clears it; a correction in place, the user's, ignores it.
	Assist *Assist
	// Confirmed, for GestureValidate, says the user looked at the play and takes
	// it as their own, whoever picked it.
	Confirmed bool
	// Actions are the Propositions GestureAssistPropose writes from At on.
	Actions []Action
	// To ends the range of GestureAssistWithdraw ([At, To)) and of
	// GestureAssistAccept ([0, To)), and, with HasTo, the Propositions
	// GestureAssistPropose replaces ([At, To)).
	To    int
	HasTo bool
	// Reviewed, for GestureAssistAccept, says the review by exception is over:
	// the engine refuses the gesture while a Proposition before To is still to
	// look at, so that no doubt is ever accepted unseen.
	Reviewed bool
	// Slots are the indices of the Actions GestureDeleteMany removes, in any order.
	Slots []int
}

var (
	// ErrNoEntry reports a gesture that needs an Action being typed and found none.
	ErrNoEntry = errors.New("transcript: no action is being entered")
	// ErrNoDice reports a play gesture made before the roll was entered.
	ErrNoDice = errors.New("transcript: the roll is not entered")
	// ErrNoCandidate reports a validation with no play selected.
	ErrNoCandidate = errors.New("transcript: no play is selected")
	// ErrNoAction reports a gesture on the Action under the Cursor when there is none.
	ErrNoAction = errors.New("transcript: the cursor is not on an action")
	// ErrNoDoubleHere reports a double asked for before an Action whose side could
	// not double there, or that is no roll.
	ErrNoDoubleHere = errors.New("transcript: no double is possible before this action")
	// ErrNoGameEnd reports a cube value stated on an Action that does not end its
	// game by a pass or a resignation.
	ErrNoGameEnd = errors.New("transcript: the action does not end its game by a pass or a resignation")
	// ErrCubeValue reports a cube value the game cannot reach: below the doubles the
	// user wrote, or past what its turns and rules allow.
	ErrCubeValue = errors.New("transcript: the game cannot reach this cube value")
	// ErrNotPure reports undo, redo or a seek handed to [Apply]. They are gestures
	// of the SESSION, not of the document: only an [Editor] holds the stack they
	// walk or keep clear of.
	// ErrMatchOver: the document's end is past a won match. An Action already there
	// stays, marked past the end (a shortened length, a declared score); none is added.
	ErrMatchOver = errors.New("transcript: the match is already won")
	ErrNotPure   = errors.New("transcript: undo, redo and seek belong to the editor, not to Apply")
	// ErrReviewPending refuses to accept the rest in bulk while a Proposition
	// before it is still to look at.
	ErrReviewPending = errors.New("transcript: a proposition is still to review")
)

// BadGesture is a gesture that says something no document could take — a kind that does
// not exist, a die outside 1 to 6, a negative score, a candidate out of the list: what
// was typed is wrong, whatever the document's state.
type BadGesture struct{ Detail string }

func (e *BadGesture) Error() string { return "transcript: " + e.Detail }

func badGesture(format string, args ...any) error {
	return &BadGesture{Detail: fmt.Sprintf(format, args...)}
}

// Apply returns the document that gesture g makes of doc. It is pure: doc is never
// modified, and the same pair always gives the same result. Undo and redo are not
// here — a stack is state, and it lives in [Editor].
func Apply(doc Document, g Gesture) (Document, error) {
	was := doc
	if doc.Shown && leavesShown(g.Kind) {
		doc = atEnd(doc)
	}
	out, err := apply(doc, g)
	if err != nil {
		return was, err
	}
	out.Shown = was.Shown && keepsShown(g.Kind) && out.Cursor < len(out.Actions)
	if err == nil && movesOnly(g.Kind) && !out.HasTouched {
		// A gesture that wrote nothing leaves the Cursor where it put it:
		// jumping to the first Inconsistency would make every one a wall
		// (ADR-0054).
		out.HoldCursor = true
	}
	return out, err
}

// movesOnly reports whether a gesture moves the Cursor or edits the entry, and
// writes an Action only through the correction a step commits.
func movesOnly(k GestureKind) bool {
	switch k {
	case GestureEnterDie, GestureClearDice, GestureSelectCandidate, GestureEnterPlay,
		GestureCursorBack, GestureCursorForward, GestureCursorTo, GestureCorrect,
		GestureInsertBefore, GestureInsertAfter:
		return true
	}
	return false
}

// leavesShown reports whether a gesture writes a new Action: on an Action the Cursor
// only shows, it is written at the end of the document, never over that Action.
func leavesShown(k GestureKind) bool {
	switch k {
	case GestureEnterDie, GestureDance, GestureDouble, GestureTake, GesturePass, GestureResign, GestureForfeit:
		return true
	}
	return false
}

// keepsShown reports whether a gesture says nothing of the Action under the Cursor,
// or names it without choosing it: it is still only shown afterwards.
func keepsShown(k GestureKind) bool {
	switch k {
	case GestureSetLength, GestureSwapPlayers, GestureSetHeader, GestureSetScore, GestureSetPostCrawford,
		GestureSetVideo, GestureSetTimecode, GestureAssistPropose, GestureAssistWithdraw, GestureAssistAccept,
		GestureValidate:
		return true
	}
	return false
}

// atEnd is doc with the Cursor at its end, nothing being typed.
func atEnd(doc Document) Document {
	doc.Cursor = len(doc.Actions)
	doc.Entry, doc.pendingBoard, doc.Shown = nil, nil, false
	return doc
}

// writesAction reports whether a gesture starts or records an Action at the slot
// where the Cursor or the Entry stands.
func writesAction(k GestureKind) bool {
	switch k {
	case GestureEnterDie, GestureEnterPlay, GestureSelectCandidate, GestureDance,
		GestureDouble, GestureTake, GesturePass, GestureResign, GestureForfeit:
		return true
	}
	return false
}

// pastMatchEnd reports whether the slot being written is a new one behind a won match.
func pastMatchEnd(doc Document) bool {
	at := doc.Cursor
	if doc.Entry != nil {
		at = doc.Entry.At
	}
	return at >= len(doc.Actions) && Replay(doc, 0).Finished
}

// swapPlayers exchanges the two players and mirrors everything written for either side.
func swapPlayers(doc, out Document) Document {
	out.Header.Player1, out.Header.Player2 = out.Header.Player2, out.Header.Player1
	ann := Replay(doc, 0)
	for i := range out.Actions {
		a := &out.Actions[i]
		a.Side = opponent(a.Side)
		// The dice are player 1's then player 2's on a game's first play only;
		// any other roll keeps its cell as written.
		if ann.Actions[i].OpensGame {
			a.Dice[0], a.Dice[1] = a.Dice[1], a.Dice[0]
		}
		if a.Score != nil {
			a.Score[0], a.Score[1] = a.Score[1], a.Score[0]
		}
		for j := range a.Steps {
			a.Steps[j].From = mirrorIndex(a.Steps[j].From)
			a.Steps[j].To = mirrorIndex(a.Steps[j].To)
		}
		if a.BoardAfter != nil {
			b := mirrorBoard(*a.BoardAfter)
			a.BoardAfter = &b
		}
		if a.BoardBefore != nil {
			b := mirrorBoard(*a.BoardBefore)
			a.BoardBefore = &b
		}
	}
	if out.NextScore != nil {
		out.NextScore[0], out.NextScore[1] = out.NextScore[1], out.NextScore[0]
	}
	out.Entry = nil
	return out
}

func apply(doc Document, g Gesture) (Document, error) {
	out := doc.clone()
	// Touched describes the LAST gesture and nothing else: it is cleared here and
	// set again only by the paths that write an Action, so that walking the
	// Cursor never leaves a stale index behind for the next Replay to start from.
	out.HasTouched, out.HoldCursor = false, false
	if writesAction(g.Kind) && pastMatchEnd(out) {
		return doc, ErrMatchOver
	}
	switch g.Kind {
	case GestureCreate:
		// A new draft inherits the length of the one it follows, and 7 when there is
		// none (fonctionnel.md §1.1).
		length := DefaultMatchLength
		if doc.FormatVersion != 0 {
			length = doc.Header.MatchLength
		}
		if g.HasLength {
			length = g.MatchLength
		}
		fresh := New(length)
		if length == 0 && g.HasRules {
			fresh.Header.Jacoby, fresh.Header.Beaver = g.Jacoby, g.Beaver
		}
		return fresh, nil

	case GestureEnterDie:
		return enterDie(doc, out, g)

	case GestureClearDice:
		if out.Entry == nil {
			return doc, ErrNoEntry
		}
		out.Entry.Dice = [2]int{}
		out.Entry.Steps, out.Entry.Selected, out.Entry.Review, out.Entry.Assist = nil, false, false, nil
		return out, nil

	case GestureSelectCandidate:
		return selectCandidate(doc, out, g)

	case GestureEnterPlay:
		e := ensureEntry(&out)
		e.Steps = append([]domain.CheckerStep(nil), g.Steps...)
		e.Selected, e.Assist = true, nil
		if g.HasTick {
			e.TickMS = tickOf(g.TickMS)
		}
		// A board no legal play reaches is what really happened, and it is kept as
		// given; validate() drops it again if the play turns out to be legal.
		out.pendingBoard = nil
		if g.BoardAfter != nil {
			b := *g.BoardAfter
			out.pendingBoard = &b
		}
		return out, nil

	case GestureValidate:
		if g.HasTick && out.Entry != nil {
			out.Entry.TickMS = tickOf(g.TickMS)
		}
		if g.Confirmed && out.Entry != nil {
			out.Entry.Assist = nil
		}
		return validate(out)

	case GestureDance:
		e := ensureEntry(&out)
		if e.Dice[0] == 0 || e.Dice[1] == 0 {
			return doc, ErrNoDice
		}
		if g.HasTick {
			e.TickMS = tickOf(g.TickMS)
		}
		return record(out, Action{Side: e.Side, Kind: KindDance, Dice: e.Dice,
			RollTickMS: e.RollTickMS, TickMS: e.TickMS}), nil

	case GestureDouble, GestureTake, GesturePass, GestureResign, GestureForfeit:
		return cubeGesture(out, g)

	case GestureCursorBack:
		return cursorBack(commitCorrection(out)), nil

	case GestureCursorForward:
		return cursorForward(commitCorrection(out)), nil

	case GestureCursorTo:
		return cursorTo(commitCorrection(out), g.At, g.Hole), nil

	case GestureCorrect:
		if out.Cursor < 0 || out.Cursor >= len(out.Actions) {
			return doc, ErrNoAction
		}
		loadEntry(&out)
		return out, nil

	case GestureInsertBefore, GestureInsertAfter:
		at := out.Cursor
		if g.Kind == GestureInsertAfter && at < len(out.Actions) {
			// "After the last Action" and "end of document" are one slot: not
			// moving on again keeps `a` from erroring at the end.
			at++
		}
		if at < 0 {
			at = 0
		}
		if at > len(out.Actions) {
			at = len(out.Actions)
		}
		side := proposedSide(out, at)
		if g.HasSide {
			side = g.Side
		}
		out.Cursor = at
		out.Entry = &Entry{Side: side, Mode: EntryNew, At: at}
		return out, nil

	case GestureDelete:
		return deleteDecision(doc, out)

	case GestureDeleteMany:
		return deleteMany(doc, out, g)

	case GestureDoubleTakeBefore:
		return doubleTakeBefore(doc, out, g)

	case GestureCubeValue:
		return statedCube(doc, out, g)

	case GestureResignAfterRoll:
		return resignAfterRoll(doc, out, g)

	case GestureFlipSide:
		return flipSide(doc, out)

	case GestureFlipOnward:
		return flipOnward(doc, out)

	case GestureSetLength:
		if !g.HasLength {
			return doc, badGesture("no match length given")
		}
		out.Header.MatchLength = g.MatchLength
		// The session's rules SURVIVE a crossing to match play (no Position
		// carries them there), so money → match → money keeps them. A document
		// reaching money without ever stating them is Jacoby (fonctionnel.md §1.1).
		switch {
		case g.HasRules:
			out.Header.Jacoby, out.Header.Beaver = g.Jacoby, g.Beaver
		case g.MatchLength == 0 && !out.Header.Jacoby && !out.Header.Beaver:
			out.Header.Jacoby = true
		}
		out.Entry = nil
		return out, nil

	case GestureSwapPlayers:
		return swapPlayers(doc, out), nil

	case GestureSetHeader:
		out.Header = mergeHeader(out.Header, g.Header)
		return out, nil

	case GestureSetScore:
		return setScore(doc, out, g)

	case GestureSetPostCrawford:
		out.Header.PostCrawford = g.PostCrawford
		out.HoldCursor = true
		return out, nil

	case GestureSetVideo:
		v := domain.MatchVideo{Source: g.VideoSource, URL: g.VideoURL, StartMS: g.VideoStartMS, EndMS: g.VideoEndMS}.Trimmed()
		if err := v.Validate(); err != nil {
			return doc, err
		}
		out.Header.VideoSource, out.Header.VideoURL = v.Source, v.URL
		out.Header.VideoStartMS, out.Header.VideoEndMS = v.StartMS, v.EndMS
		out.HoldCursor = true
		return out, nil

	case GestureSetTimecode:
		return setTimecode(doc, out, g)

	case GestureAssistPropose:
		return assistPropose(doc, out, g)

	case GestureAssistWithdraw:
		return assistWithdraw(doc, out, g)

	case GestureAssistAccept:
		return assistAccept(doc, out, g)

	case GestureUndo, GestureRedo, GestureSeekCursor:
		return doc, ErrNotPure
	}
	return doc, badGesture("unknown gesture %q", g.Kind)
}

// flipSide is GestureFlipSide: the Action under the Cursor changes camp.
func flipSide(doc, out Document) (Document, error) {
	if out.Cursor < 0 || out.Cursor >= len(out.Actions) {
		return doc, ErrNoAction
	}
	a := &out.Actions[out.Cursor]
	flipAction(a, Replay(out, 0).Actions[out.Cursor].OpensGame)
	// The board given by hand was the first camp's, the steps alone say the new one.
	a.BoardAfter, a.BoardBefore = nil, nil
	// Correcting a Proposition is taking it as one's own.
	a.Assist, a.Accepted = nil, ""
	out.Touched, out.HasTouched = out.Cursor, true
	// Loaded as a walk would: a digit typed next corrects this roll.
	loadEntry(&out)
	return out, nil
}

// flipAction gives an Action to the other camp, its play mirrored: the points of a step
// are absolute.
func flipAction(a *Action, opensGame bool) {
	// A game's first play holds the opening roll in player order: giving it to
	// the other camp gives that camp the higher die. A roll written against its
	// camp is left as it is, so that the flip is what repairs it.
	if opensGame && openingWinner(a.Dice) == a.Side {
		a.Dice[0], a.Dice[1] = a.Dice[1], a.Dice[0]
	}
	a.Side = opponent(a.Side)
	for i := range a.Steps {
		a.Steps[i].From, a.Steps[i].To = mirrorIndex(a.Steps[i].From), mirrorIndex(a.Steps[i].To)
	}
}

// flipOnward is GestureFlipOnward. Everything the Actions carry but the side is kept,
// Repères and Propositions included: the camp was wrong, not what was seen. An answer
// follows its double, and whoever won the game is now the other player, so the next
// games start from another score.
//
// The game ends where it ends once its sides are corrected, and never later than where it
// ended before. The error being corrected is what may hide the end: a last checker borne
// off by the wrong camp ends nothing, and the next game reads as this one going on. Read
// before the flip alone, the range would spill into that next game. Both bounds together
// make the flip its own inverse: what one flip turns, the next turns back.
func flipOnward(doc, out Document) (Document, error) {
	at := out.Cursor
	if at < 0 || at >= len(out.Actions) {
		return doc, ErrNoAction
	}
	was := Replay(doc, 0)
	gi := was.Actions[at].GameIndex
	end := was.Games[gi].Last + 1
	for i := at; i < end; i++ {
		flipActionAndBoards(&out.Actions[i], was.Actions[i].OpensGame)
	}
	now := Replay(out, 0)
	if last := now.Games[now.Actions[at].GameIndex].Last; last+1 < end {
		for i := last + 1; i < end; i++ {
			flipActionAndBoards(&out.Actions[i], was.Actions[i].OpensGame)
		}
		end = last + 1
		now = Replay(out, 0)
	}
	if end < len(out.Actions) {
		g, h := was.Games[gi], now.Games[now.Actions[at].GameIndex]
		next := &out.Actions[end]
		switch {
		case next.Score == nil && !now.Actions[end].OpensGame:
			// A last checker borne off by the other camp may no longer be borne off at
			// all, and the next game would be read as this one going on: its score says
			// where it starts.
			score := g.InitialScore
			if g.Winner >= 0 {
				score = lostBy(g)
			}
			next.Score = &score
		case next.Score != nil && g.Winner < 0 && h.Winner >= 0 && *next.Score == lostBy(h):
			// The score a flip declared there, the game given back its end: the
			// declaration said the outcome this flip reverses.
			next.Score = nil
		}
	}
	out.Touched, out.HasTouched, out.HoldCursor = at, true, true
	out.pendingBoard = nil
	loadEntry(&out)
	return out, nil
}

// lostBy is the score after g had its winner lost it: its points to the other player.
func lostBy(g GameInfo) [2]int {
	score := g.InitialScore
	score[opponent(g.Winner)] += g.PointsWon
	return score
}

// flipActionAndBoards is flipAction with the boards given by hand mirrored along.
func flipActionAndBoards(a *Action, opensGame bool) {
	flipAction(a, opensGame)
	if a.BoardAfter != nil {
		b := mirrorBoard(*a.BoardAfter)
		a.BoardAfter = &b
	}
	if a.BoardBefore != nil {
		b := mirrorBoard(*a.BoardBefore)
		a.BoardBefore = &b
	}
}

// setScore is GestureSetScore. It refuses only the meaningless (not a game's first
// Action, money play, negative); a score past the length is declared and marked
// (ADR-0044). It moves neither the Cursor nor the entry, and holds the Cursor.
//
// At the end slot (At = len(Actions)) it declares the score of the game the next
// Action appended opens, which is where a boundary waiting there is corrected or
// cleared ([Document.NextScore]).
func setScore(doc, out Document, g Gesture) (Document, error) {
	at := g.At
	end := at == len(out.Actions)
	if at < 0 || at > len(out.Actions) || !end && !Replay(out, 0).Actions[at].OpensGame {
		return doc, badGesture("action %d is not the first of a game", at)
	}
	if g.Score == nil {
		if end {
			out.NextScore = nil
		} else {
			out.Actions[at].Score = nil
		}
		out.HoldCursor = true
		return out, nil
	}
	if out.Header.MatchLength <= 0 {
		return doc, badGesture("a money session has no score")
	}
	if g.Score[0] < 0 || g.Score[1] < 0 {
		return doc, badGesture("%d-%d is not a score", g.Score[0], g.Score[1])
	}
	sc := *g.Score
	if end {
		out.NextScore = &sc
	} else {
		out.Actions[at].Score = &sc
	}
	out.HoldCursor = true
	return out, nil
}

// enterDie is GestureEnterDie: one die of the roll being typed. doc is the
// document as it was, returned with an error; out is its working copy.
func enterDie(doc, out Document, g Gesture) (Document, error) {
	if g.Die < 1 || g.Die > 6 {
		return doc, badGesture("%d is not a die", g.Die)
	}
	e := ensureEntry(&out)
	// The roll's Repère is the FIRST die typed: retyping or correcting a
	// die is not the dice falling again.
	if g.HasTick && e.RollTickMS == nil {
		e.RollTickMS = tickOf(g.TickMS)
	}
	switch {
	case e.Dice[0] == 0:
		e.Dice[0] = g.Die
	case e.Dice[1] == 0:
		e.Dice[1] = g.Die
	default:
		e.Dice = [2]int{g.Die, 0}
	}
	e.Steps, e.Selected, e.Review, e.Assist = nil, false, false, nil
	if d := e.Dice; d[1] != 0 && slotOpensGame(Replay(out, 0), e.At, e.Mode == EntryReplace) {
		// The roll the play already has is kept as written — unless it is written
		// against its camp, which retyping it in player order repairs.
		stored := Action{Side: -1}
		if e.Mode == EntryReplace && e.At < len(out.Actions) {
			stored = out.Actions[e.At]
		}
		if sameRoll(d, stored.Dice) && openingWinner(stored.Dice) == stored.Side {
			e.Dice, e.Side = stored.Dice, stored.Side
		} else if w := openingWinner(d); w >= 0 {
			e.Side = w
		}
	}
	reroll(&out)
	return out, nil
}

// selectCandidate is GestureSelectCandidate: the play under the next validation,
// and who picked it.
func selectCandidate(doc, out Document, g Gesture) (Document, error) {
	picked := g.Assist != nil && g.Assist.State != ""
	if picked {
		if err := g.Assist.Check(); err != nil {
			return doc, err
		}
	}
	ensureEntry(&out)
	cands := Candidates(out)
	if len(cands) == 0 {
		return doc, ErrNoDice
	}
	if g.Candidate < 0 || g.Candidate >= len(cands) {
		return doc, badGesture("no candidate %d among %d", g.Candidate, len(cands))
	}
	if len(g.Steps) > 0 && !samePath(g.Steps, cands[g.Candidate].Steps) {
		return doc, badGesture("candidate %d is %s, not the play the gesture names", g.Candidate, cands[g.Candidate].Notation)
	}
	out.Entry.Steps = append([]domain.CheckerStep(nil), cands[g.Candidate].Steps...)
	out.Entry.Selected = true
	out.Entry.Assist = nil
	if picked && out.Entry.Mode != EntryReplace {
		as := *g.Assist
		as.PlayOnly = true
		out.Entry.Assist = &as
	}
	// Review is NOT cleared here but at validation (fonctionnel.md §2): the
	// panel preselects a candidate itself, which would clear it unseen.
	return out, nil
}

// samePath compares where the steps go: a hit follows from the board.
func samePath(a, b []domain.CheckerStep) bool {
	return slices.EqualFunc(a, b, func(a, b domain.CheckerStep) bool { return a.From == b.From && a.To == b.To })
}

// setTimecode is GestureSetTimecode: it writes the Repères the gesture states on
// the Action under the Cursor and nothing else. A Repère out of order is kept and
// marked by the Replay (TimecodeBackwards), never refused (ADR-0082 rule 2).
func setTimecode(doc, out Document, g Gesture) (Document, error) {
	at := out.Cursor
	if at < 0 || at >= len(out.Actions) {
		return doc, ErrNoAction
	}
	a := &out.Actions[at]
	if g.HasRollTick {
		if !rolls(a.Kind) {
			return doc, badGesture("a %s has no roll to time", a.Kind)
		}
		a.RollTickMS = tickOf(g.RollTickMS)
	}
	if g.HasTick {
		a.TickMS = tickOf(g.TickMS)
	}
	// What was written before this roll by its instant follows it; a roll left without
	// one leaves them the last it had.
	if ms, ok := repereOf(*a); ok && rolls(a.Kind) {
		for i := at - 1; i >= 0 && placedByRoll(out.Actions[i].Kind) && out.Actions[i].RollTickMS != nil; i-- {
			out.Actions[i].RollTickMS = &ms
		}
	}
	out.HoldCursor = true
	return out, nil
}

// tickOf is the Repère a gesture states: the instant itself, or nil — cleared —
// for a negative one.
func tickOf(ms int64) *int64 {
	if ms < 0 {
		return nil
	}
	return &ms
}

// rolls reports whether an Action of kind k starts with a roll, and so carries
// the roll's Repère besides the action's.
func rolls(k Kind) bool {
	return k == KindChecker || k == KindDance || k == KindUnrecorded
}

// CandidateDice is the roll as the candidates are generated on: high die first.
// LegalMoves' order depends on the dice's order, and `select_candidate` is an index
// into that order, so the panel and [Candidates] must generate on the same roll
// whichever order the dice were typed, written, or carried by an opening Position.
func CandidateDice(d [2]int) [2]int {
	return [2]int{max(d[0], d[1]), min(d[0], d[1])}
}

// sameRoll reports whether two rolls are the same two dice, in either order.
func sameRoll(a, b [2]int) bool {
	return a == b || a == [2]int{b[1], b[0]}
}

// mergeHeader writes the descriptive fields of `in` over `cur` and keeps length,
// rules and match id (see GestureSetHeader; fonctionnel.md §1.1).
func mergeHeader(cur, in Header) Header {
	out := cur
	out.Player1, out.Player2 = in.Player1, in.Player2
	out.Event, out.Location, out.Round = in.Event, in.Location, in.Round
	out.Date, out.Transcriber = in.Date, in.Transcriber
	out.TournamentID = in.TournamentID
	// A form that does not name the video keeps it: detaching is
	// GestureSetVideo's, so a header form unaware of the video cannot drop it.
	if v := strings.TrimSpace(in.VideoSource); v != "" {
		out.VideoSource = v
	}
	return out
}

// ensureEntry returns the Action being typed, opening one at the Cursor if none is.
func ensureEntry(doc *Document) *Entry {
	if doc.Entry == nil {
		e := proposedEntry(*doc)
		doc.Entry = &e
	}
	return doc.Entry
}

// proposedEntry is the Action the document expects where the Cursor stands: the one
// already recorded there, which a new entry corrects in place, or a new one at the end
// of the document.
func proposedEntry(doc Document) Entry {
	at := doc.Cursor
	if at < 0 {
		at = 0
	}
	if at > len(doc.Actions) {
		at = len(doc.Actions)
	}
	if at < len(doc.Actions) {
		a := doc.Actions[at]
		return Entry{
			Side:     a.Side,
			Dice:     a.Dice,
			Steps:    append([]domain.CheckerStep(nil), a.Steps...),
			Selected: len(a.Steps) > 0,
			Mode:     EntryReplace,
			At:       at,
		}
	}
	return Entry{At: at, Mode: EntryNew, Side: Replay(doc, 0).Next.Side}
}

// deleteDecision is GestureDelete: it removes the decision being edited and steps
// back to the one before (ADR-0050). doc is the document as it was, returned
// unchanged with the error; out is its working copy.
func deleteDecision(doc, out Document) (Document, error) {
	// An unwritten decision (open insertion, continued-game slot, roll typed at
	// the end) is abandoned; nothing written is touched.
	if e := out.Entry; e != nil && e.Mode == EntryNew {
		out.Cursor = clampSlot(e.At, len(out.Actions))
		rolled := e.Dice[0] != 0 && out.Cursor == len(out.Actions)
		out.Entry, out.pendingBoard = nil, nil
		if rolled {
			// A roll mistyped at the end is typed again there: stepping back
			// would put the next roll over the Action before it.
			out.HoldCursor = true
			return out, nil
		}
		stepBack(&out)
		return out, nil
	}
	if out.Cursor >= len(out.Actions) {
		// End of document, nothing typed: step back onto the last Action so
		// that Del held down walks back through what was typed.
		if len(out.Actions) == 0 {
			return doc, ErrNoAction
		}
		out.Cursor = len(out.Actions)
		out.Entry, out.pendingBoard = nil, nil
		stepBack(&out)
		return out, nil
	}
	if out.Cursor < 0 {
		return doc, ErrNoAction
	}
	removeActions(&out, map[int]bool{out.Cursor: true})
	return out, nil
}

// deleteMany is GestureDeleteMany. A correction being typed on an Action that stays is
// written first, as walking away from it does.
func deleteMany(doc, out Document, g Gesture) (Document, error) {
	if len(g.Slots) == 0 {
		return doc, badGesture("no action to delete")
	}
	gone := make(map[int]bool, len(g.Slots))
	for _, at := range g.Slots {
		if at < 0 || at >= len(out.Actions) {
			return doc, badGesture("no action %d in a document of %d actions", at, len(out.Actions))
		}
		gone[at] = true
	}
	if e := out.Entry; e != nil && !gone[e.At] {
		out = commitCorrection(out)
	}
	removeActions(&out, gone)
	return out, nil
}

// doubleTakeBefore is GestureDoubleTakeBefore. The Cursor stays on the roll it names. A
// correction being typed is written first, as walking away from it does.
func doubleTakeBefore(doc, out Document, g Gesture) (Document, error) {
	at := g.At
	if at < 0 || at >= len(out.Actions) {
		return doc, badGesture("no action %d in a document of %d actions", at, len(out.Actions))
	}
	out = commitCorrection(out)
	if !Replay(out, 0).Actions[at].MayDouble {
		return doc, ErrNoDoubleHere
	}
	side := out.Actions[at].Side
	var before *int64
	if ms, ok := repereOf(out.Actions[at]); ok {
		before = &ms
	}
	out.Actions = slices.Insert(out.Actions, at,
		Action{Side: side, Kind: KindDouble, RollTickMS: before},
		Action{Side: opponent(side), Kind: KindTake, RollTickMS: before})
	out.Touched, out.HasTouched = at, true
	out.Cursor, out.Entry, out.pendingBoard = at+2, nil, nil
	loadEntry(&out)
	out.HoldCursor = true
	return out, nil
}

// resignAfterRoll is GestureResignAfterRoll. The Cursor stays on the resignation.
func resignAfterRoll(doc, out Document, g Gesture) (Document, error) {
	at := g.At
	if at < 0 || at >= len(out.Actions) {
		return doc, badGesture("no action %d in a document of %d actions", at, len(out.Actions))
	}
	out = commitCorrection(out)
	roll := out.Actions[at]
	if !rolls(roll.Kind) {
		return doc, badGesture("a %s has no roll to resign after", roll.Kind)
	}
	ann := Replay(out, 0)
	end := at + 1
	for end < len(out.Actions) && ann.Actions[end].GameIndex == ann.Actions[at].GameIndex {
		end++
	}
	// The roll and the cube decision before it happened; the play, and how long it
	// took, did not. A roll placed only by its play's instant keeps it as its own:
	// decoding the video again finds the roll by it.
	kept := Action{Side: roll.Side, Kind: KindUnrecorded, Dice: roll.Dice, Score: roll.Score,
		CubeDecisionMS: roll.CubeDecisionMS}
	if ms, ok := repereOf(roll); ok {
		kept.RollTickMS = tickOf(ms)
	}
	if g := ann.Games[ann.Actions[at].GameIndex]; end < len(out.Actions) && g.Winner < 0 {
		// An unfinished game is kept apart from the next by the score declared there, the
		// one it started at; ended now, its points would contradict it.
		if next := &out.Actions[end]; next.Score != nil && *next.Score == g.InitialScore {
			next.Score = nil
		}
	}
	actions := slices.Concat(out.Actions[:at], []Action{kept}, out.Actions[end:])
	resign := Action{Side: roll.Side, Kind: KindResign, Level: max(g.Level, 1),
		RollTickMS: inheritedRepere(actions, at+1)}
	out.Actions = slices.Insert(actions, at+1, resign)
	out.Touched, out.HasTouched = at, true
	out.Cursor, out.Entry, out.pendingBoard = at+1, nil, nil
	out.HoldCursor = true
	return out, nil
}

// removeActions takes the Actions of gone out of the document and steps back to the
// decision before the first of them. A score declared on a game's first Action goes to
// the first one left of that game, which now opens it: deleting a play is not
// undeclaring a score.
func removeActions(doc *Document, gone map[int]bool) {
	first, declared := len(doc.Actions), false
	for at := range gone {
		first = min(first, at)
		declared = declared || doc.Actions[at].Score != nil
	}
	if declared {
		var score *[2]int
		game := -1
		for i, info := range Replay(*doc, 0).Actions {
			if info.GameIndex != game {
				score, game = nil, info.GameIndex
			}
			switch a := &doc.Actions[i]; {
			case gone[i] && a.Score != nil:
				score = a.Score
			case !gone[i] && score != nil:
				if a.Score == nil {
					a.Score = score
				}
				score = nil
			}
		}
	}
	kept := make([]Action, 0, len(doc.Actions)-len(gone))
	for i, a := range doc.Actions {
		if !gone[i] {
			kept = append(kept, a)
		}
	}
	doc.Actions = kept
	doc.Touched, doc.HasTouched = first, true
	doc.Cursor, doc.Entry, doc.pendingBoard = first, nil, nil
	stepBack(doc)
}

// stepBack puts the Cursor on the decision before the deleted one and loads it for
// correction (ADR-0050); on the first slot it stays on what follows. HoldCursor
// keeps the Replay from pulling it onto the double turn ahead.
func stepBack(doc *Document) {
	if doc.Cursor > 0 {
		doc.Cursor--
	}
	loadEntry(doc)
	doc.HoldCursor = true
}

// cursorBack is GestureCursorBack once the correction it walks away from is
// committed. The hole of a double turn is a stop of its own, between the two
// Actions it separates (ADR-0054).
func cursorBack(out Document) Document {
	if out.Cursor > 0 {
		if !onHole(out) && holeBefore(out, out.Cursor) {
			openHole(&out, out.Cursor)
			return out
		}
		out.Cursor--
	}
	loadEntry(&out)
	return out
}

// cursorForward is GestureCursorForward once the correction it walks away from
// is committed. Past a hole is the Action it stands before, at the same index.
func cursorForward(out Document) Document {
	if !onHole(out) && out.Cursor < len(out.Actions) {
		out.Cursor++
		if holeBefore(out, out.Cursor) {
			openHole(&out, out.Cursor)
			return out
		}
	}
	loadEntry(&out)
	return out
}

// cursorTo is GestureCursorTo once the correction it leaves is committed: the
// Cursor where the steps of cursorBack and cursorForward would stop. The
// commit's Replay must not pull it elsewhere: the clicked cell is where the
// user goes on working.
func cursorTo(out Document, at int, hole bool) Document {
	at = clampSlot(at, len(out.Actions))
	if hole && holeBefore(out, at) {
		openHole(&out, at)
	} else {
		out.Cursor = at
		loadEntry(&out)
	}
	out.HoldCursor = true
	return out
}

// holeBefore reports whether the Action at `at` and the one before it are turns of
// the same side — the Replay's DoubleTurn, read on two Actions — leaving the other
// side's turn missing (ADR-0054).
func holeBefore(doc Document, at int) bool {
	if at <= 0 || at >= len(doc.Actions) {
		return false
	}
	prev, a := doc.Actions[at-1], doc.Actions[at]
	return bearsTurn(prev.Kind) && bearsTurn(a.Kind) && prev.Side == a.Side
}

// turnMissing reports whether an Action lacks in front of the one at `at`: the turn of a
// double turn, the answer to a double or the double of an answer, the roll of a doubler
// whose cube was taken, or the rest of a game the next one follows unfinished. Only the
// drawing of an insertion reads it: the slot is open either way. The caller rules out
// the slot between two games ([slotOpensGame]).
func turnMissing(doc Document, at int) bool {
	if at <= 0 || at >= len(doc.Actions) {
		return false
	}
	prev, a := doc.Actions[at-1], doc.Actions[at]
	answers := a.Kind == KindTake || a.Kind == KindPass
	switch {
	case a.Score != nil:
		return true
	case prev.Kind == KindDouble:
		return !answers
	case a.Kind == KindResign || a.Kind == KindForfeit:
		return false
	case answers:
		return true
	case prev.Kind == KindTake:
		return a.Side == prev.Side
	}
	return holeBefore(doc, at)
}

// onHole reports whether the Cursor stands on the hole in front of the Action it
// names: an insertion open at the Cursor, where a double turn leaves one.
func onHole(doc Document) bool {
	e := doc.Entry
	return e != nil && e.Mode == EntryNew && e.At == doc.Cursor && holeBefore(doc, doc.Cursor)
}

// openHole puts the Cursor on the hole in front of the Action at `at` and opens
// the insertion that fills it, for the side whose turn is missing. Nothing is
// written: walking off the hole abandons the slot, as it does any insertion.
func openHole(doc *Document, at int) {
	doc.Cursor = at
	doc.Entry = &Entry{Side: proposedSide(*doc, at), Mode: EntryNew, At: at}
	doc.pendingBoard = nil
}

// gameEndsAt reports whether the Action at `at` closes its game or the match: a
// Replay of the prefix expects a new game next. It costs a prefix Replay, so it
// runs only on writes INSIDE the document.
func gameEndsAt(doc Document, at int) bool {
	if at < 0 || at >= len(doc.Actions) {
		return false
	}
	prefix := Document{FormatVersion: doc.FormatVersion, Header: doc.Header, Actions: doc.Actions[:at+1]}
	next := Replay(prefix, 0).Next
	return next.MatchOver || next.GameStart
}

// continueGame opens the slot right after `at` when the Action written there leaves
// its game running although the next Action started the next game before the
// correction (a pass turned take, ADR-0050): rolls are INSERTED until the game ends,
// rather than overwriting that game's first play. `nextScore` is the score that
// game started at; it is declared on its first play, so the game being continued
// cannot swallow it.
func continueGame(doc *Document, at int, nextScore *[2]int) bool {
	if nextScore == nil || at+1 >= len(doc.Actions) || gameEndsAt(*doc, at) {
		return false
	}
	if doc.Actions[at+1].Score == nil {
		doc.Actions[at+1].Score = nextScore
	}
	doc.Cursor = at + 1
	doc.Entry, doc.pendingBoard = &Entry{Side: proposedSide(*doc, at+1), Mode: EntryNew, At: at + 1}, nil
	doc.HoldCursor = true
	return true
}

// loadEntry puts the Action under the Cursor into the entry, so the dice and the play
// the panel shows are the ones recorded there, and the next entry corrects them.
func loadEntry(doc *Document) {
	if doc.Cursor < 0 || doc.Cursor >= len(doc.Actions) {
		doc.Entry = nil
		return
	}
	e := proposedEntry(*doc)
	doc.Entry = &e
}

// commitCorrection writes a pending correction back onto the Action it corrects,
// and leaves the Cursor exactly where it was.
//
// Walking away from a correction keeps it, or a user who walked on would silently
// lose the play they picked (ux.md §4.3 budgets). The Cursor does not move on to the
// next decision as a validation's does (`l` is a step, not a validation), and nothing
// is done when the entry equals the Action, so
// reading the Transcript rewrites nothing and pushes no undo entry.
func commitCorrection(doc Document) Document {
	e := doc.Entry
	if e == nil || e.Mode != EntryReplace || e.At < 0 || e.At >= len(doc.Actions) {
		return doc
	}
	if !entryDiffers(doc.Actions[e.At], *e) {
		return doc
	}
	cursor := doc.Cursor
	doc.Cursor = e.At
	out, err := validate(doc)
	if err != nil {
		// An unready correction is left as is; the Action keeps what it had.
		doc.Cursor = cursor
		return doc
	}
	out.Cursor = cursor
	return out
}

// entryDiffers reports whether the entry says anything the Action does not.
func entryDiffers(a Action, e Entry) bool {
	if e.Dice != a.Dice || len(e.Steps) != len(a.Steps) {
		return true
	}
	for i := range e.Steps {
		if e.Steps[i] != a.Steps[i] {
			return true
		}
	}
	return false
}

// reroll decides what play stands under a roll that is being corrected in place
// (fonctionnel.md §2, "corriger un jet").
//
// The recorded play is kept if still legal for the new roll; otherwise the roll's
// first candidate is preselected and the entry marked for review. Nothing is
// written until validation, so the document on disk is always one the user
// validated.
func reroll(doc *Document) {
	e := doc.Entry
	if e == nil || e.Mode != EntryReplace || e.Dice[0] == 0 || e.Dice[1] == 0 {
		return
	}
	if e.At < 0 || e.At >= len(doc.Actions) {
		return
	}
	played := doc.Actions[e.At]
	if played.Kind != KindChecker || len(played.Steps) == 0 {
		return
	}

	pos := entryPosition(*doc)
	pos.Dice, pos.PlayerOnRoll, pos.DecisionType = e.Dice, e.Side, domain.CheckerAction
	legal := domain.LegalMoves(&pos)
	if len(legal) == 0 {
		// The new roll allows nothing: a dance, which the panel records.
		return
	}
	// Both tests are needed: the board says where the play LANDS, diceCoherent
	// that its steps fit the dice (§1.4 "dés incohérents": a 6-1 played as
	// 8/2 6/5 lands where a 6-1 lands, yet is no 5-4).
	steps := played.Steps
	if _, reached := resolveSteps(pos.Board, e.Side, steps); findPlay(legal, reached) != nil &&
		diceCoherent(pos.Board, steps, e.Dice, e.Side) {
		e.Steps = append([]domain.CheckerStep(nil), steps...)
		e.Selected = true
		return
	}
	e.Steps = append([]domain.CheckerStep(nil), legal[0].Steps...)
	e.Selected, e.Review = true, true
}

// proposedSide is the side that keeps the sequence coherent at index at: the camp
// facing the neighbouring Action. It is a PROPOSAL — once recorded, the side belongs
// to the Action and only "change side" moves it.
func proposedSide(doc Document, at int) int {
	if at > 0 && at-1 < len(doc.Actions) {
		prev := doc.Actions[at-1]
		if bearsTurn(prev.Kind) {
			return opponent(prev.Side)
		}
		if prev.Kind == KindTake {
			// After a take the doubler rolls again.
			return opponent(prev.Side)
		}
	}
	if at < len(doc.Actions) {
		return doc.Actions[at].Side
	}
	return Replay(doc, 0).Next.Side
}

// validate records the Action being typed, at the place the entry names.
func validate(doc Document) (Document, error) {
	e := doc.Entry
	if e == nil {
		return doc, ErrNoEntry
	}
	// Enter on a Proposition left as it is accepts it, whatever its kind: a
	// cube Proposition has no dice to confirm.
	if e.Mode == EntryReplace && e.At >= 0 && e.At < len(doc.Actions) &&
		doc.Actions[e.At].Assist != nil && !entryDiffers(doc.Actions[e.At], *e) {
		doc.Actions[e.At].accept(AcceptedOne)
		doc.Cursor = e.At + 1
		doc.pendingBoard = nil
		doc.HoldCursor = true
		loadEntry(&doc)
		return doc, nil
	}
	if e.Dice[0] == 0 || e.Dice[1] == 0 {
		return doc, ErrNoDice
	}
	// Confirming a cell that says exactly what it already holds writes nothing
	// — the rule commitCorrection applies to walking away — but it is still
	// the end of an edit, so the Cursor goes on to the next decision as a real
	// correction does (ADR-0091): Enter means the same with or without a change.
	if e.Mode == EntryReplace && e.At < len(doc.Actions) && !entryDiffers(doc.Actions[e.At], *e) {
		doc.Cursor = e.At + 1
		doc.pendingBoard = nil
		doc.HoldCursor = true
		loadEntry(&doc)
		return doc, nil
	}
	if !e.Selected {
		return doc, ErrNoCandidate
	}
	a := Action{Side: e.Side, Kind: KindChecker, Dice: e.Dice, Steps: e.Steps,
		RollTickMS: e.RollTickMS, TickMS: e.TickMS, Assist: e.Assist}
	if doc.pendingBoard != nil {
		pos := entryPosition(doc)
		pos.Dice, pos.PlayerOnRoll, pos.DecisionType = e.Dice, e.Side, domain.CheckerAction
		if findPlay(domain.LegalMoves(&pos), *doc.pendingBoard) == nil {
			b, before := *doc.pendingBoard, pos.Board
			a.BoardAfter, a.BoardBefore = &b, &before
		}
	}
	return record(doc, a), nil
}

// clampSlot holds an index inside [0, n] — the slots of a document of n Actions,
// the last one being the end.
func clampSlot(at, n int) int {
	if at < 0 {
		return 0
	}
	if at > n {
		return n
	}
	return at
}

// record writes the Action at the place the entry names and moves the Cursor on. A
// correction moves it to the decision that follows, loaded for review (ADR-0091).
func record(doc Document, a Action) Document {
	e := doc.Entry
	at := doc.Cursor
	mode := EntryNew
	if e != nil {
		at, mode = e.At, e.Mode
	}
	if at < 0 {
		at = 0
	}
	if at > len(doc.Actions) {
		at = len(doc.Actions)
	}
	// Only an EDIT names the Action it touched, so the Replay can land on the
	// Inconsistency it made behind the Cursor. An append does not (see
	// Document.Touched).
	if mode == EntryReplace || at < len(doc.Actions) {
		doc.Touched, doc.HasTouched = at, true
	}
	if mode == EntryReplace && at < len(doc.Actions) {
		// A corrected Action keeps the score declared on it: the entry retypes the
		// roll and the play, and they are all it knows about.
		if a.Score == nil {
			a.Score = doc.Actions[at].Score
		}
		// …and its Repères: a correction retypes what was played, not when
		// (ADR-0082 rule 3).
		// What RollTickMS says of a roll and of a cube action is not the same thing.
		was := doc.Actions[at]
		inherited := a.RollTickMS
		a.RollTickMS, a.TickMS = nil, was.TickMS
		if rolls(a.Kind) == rolls(was.Kind) && (rolls(a.Kind) || placedByRoll(a.Kind)) {
			a.RollTickMS = was.RollTickMS
		}
		if a.RollTickMS == nil && a.TickMS == nil && placedByRoll(a.Kind) {
			// What had no instant receives the one that places it, as if typed there.
			a.RollTickMS = inherited
		}
		var nextScore *[2]int
		if at+1 < len(doc.Actions) && gameEndsAt(doc, at) {
			ann := Replay(doc, 0)
			if gi := ann.Actions[at+1].GameIndex; gi >= 0 {
				sc := ann.Games[gi].InitialScore
				nextScore = &sc
			}
		}
		doc.Actions[at] = a
		if continueGame(&doc, at, nextScore) {
			return doc
		}
		// A correction goes on to the decision that follows it, and is held there: the
		// user reviews the match in order, and a jump elsewhere — to a mark the
		// correction left further on — would lose their place. After the last Action
		// that is the end, where the next roll is appended (ADR-0091).
		// The decision there is loaded as a walk would load it: it is under review,
		// and a roll typed next does not overwrite it unnoticed.
		doc.Cursor = at + 1
		doc.HoldCursor = true
		doc.pendingBoard = nil
		loadEntry(&doc)
		return doc
	}
	// Inserted in front of a game's first Action, the new one opens the game in
	// its place and takes over the score declared there.
	if at < len(doc.Actions) && doc.Actions[at].Score != nil && a.Score == nil &&
		slotOpensGame(Replay(doc, 0), at, false) {
		a.Score, doc.Actions[at].Score = doc.Actions[at].Score, nil
	}
	// A boundary waiting at the end goes to the Action that opens the game.
	if at == len(doc.Actions) && doc.NextScore != nil {
		if a.Score == nil {
			a.Score = doc.NextScore
		}
		doc.NextScore = nil
	}
	doc.Actions = append(doc.Actions, Action{})
	copy(doc.Actions[at+1:], doc.Actions[at:])
	doc.Actions[at] = a
	doc.Cursor = at + 1
	// …until the game it fills ends: past that, the next Action is the next
	// game's first play, and the Cursor rests on it rather than slipping a
	// roll of this game in front of it (ADR-0050).
	if doc.Cursor < len(doc.Actions) && !gameEndsAt(doc, at) {
		// An insertion in the MIDDLE goes on inserting: the user is filling
		// a skipped passage, not typing over what follows. The slot is drawn
		// (EntryInfo), so it is a visible state, not a mode.
		doc.Entry, doc.pendingBoard = &Entry{Side: proposedSide(doc, doc.Cursor), Mode: EntryNew, At: doc.Cursor}, nil
		// Held like an append: the inserted Action may carry a mark.
		doc.HoldCursor = true
		return doc
	}
	// Loaded as a walk would load it, so that what the keyboard shows there is what a
	// digit corrects; at the end there is nothing to load.
	doc.pendingBoard = nil
	loadEntry(&doc)
	return doc
}

// resignsOnRoll reports whether a resignation made now is the one of the side that
// rolled: a new roll, or a roll retyped over a written one, that nothing validated. A
// client that names the other side says the play was made.
func resignsOnRoll(doc Document, g Gesture) bool {
	e := doc.Entry
	if e == nil || e.Dice[0] == 0 || e.Dice[1] == 0 || g.HasSide && g.Side != e.Side {
		return false
	}
	return e.Mode == EntryNew || e.At >= len(doc.Actions) || !sameRoll(e.Dice, doc.Actions[e.At].Dice)
}

// resignSide is the side a resignation made now would be given to. next is the side
// expected at the end of the document.
func resignSide(doc Document, next int) int {
	e := doc.Entry
	switch {
	case doc.Shown || e == nil:
		return next
	case resignsOnRoll(doc, Gesture{}):
		return e.Side
	case e.Selected && e.Dice[0] != 0 && e.Dice[1] != 0:
		// The play written there stands, the resignation follows it.
		if e.At+1 < len(doc.Actions) {
			return proposedSide(doc, e.At+1)
		}
	case e.At < len(doc.Actions):
		return e.Side
	}
	return next
}

// cubeGesture records a double, its answer or a resignation. A cube action first
// validates a play left selected but not recorded, which is what "double" means when
// the user has already picked the play they were looking at. A resignation on a roll
// nobody validated ([resignsOnRoll]) writes that roll without a play instead.
//
// It writes at the ENTRY'S SLOT, like a roll: on a walked-back cell `t` replaces
// the pass rather than inserting a take (ADR-0048 decision 1); beside an insertion
// it fills it; at the end it appends.
func cubeGesture(doc Document, g Gesture) (Document, error) {
	mode, at, slotSide := EntryNew, doc.Cursor, -1
	if e := doc.Entry; e != nil {
		mode, at = e.Mode, e.At
		if at < len(doc.Actions) {
			// Inside the document the camp is the SLOT's; Next.Side speaks of
			// the end of the match.
			slotSide = e.Side
		}
	}
	resigns := g.Kind == GestureResign || g.Kind == GestureForfeit
	if resigns && resignsOnRoll(doc, g) {
		e := *doc.Entry
		doc.pendingBoard = nil
		doc = record(doc, Action{Side: e.Side, Kind: KindUnrecorded, Dice: e.Dice, RollTickMS: e.RollTickMS})
		mode, at, slotSide = EntryNew, clampSlot(at+1, len(doc.Actions)), e.Side
	} else if doc.Entry != nil && doc.Entry.Selected && doc.Entry.Dice[0] != 0 && doc.Entry.Dice[1] != 0 {
		v, err := validate(doc)
		if err != nil {
			return doc, err
		}
		doc = v
		// The cube Action FOLLOWS the play just recorded, wherever the
		// validation left the Cursor.
		mode, at = EntryNew, clampSlot(at+1, len(doc.Actions))
		if at >= len(doc.Actions) && Replay(doc, 0).Finished {
			return doc, nil
		}
		slotSide = -1
		if at < len(doc.Actions) {
			slotSide = proposedSide(doc, at)
		}
	} else {
		doc.Entry = nil
	}
	ann := Replay(doc, 0)
	side := ann.Next.Side
	if slotSide == domain.Black || slotSide == domain.White {
		side = slotSide
	}
	switch g.Kind {
	case GestureTake, GesturePass:
		if last := lastActionOfKind(doc, KindDouble); last >= 0 {
			side = opponent(doc.Actions[last].Side)
		}
	}
	if g.HasSide {
		side = g.Side
	}
	a := Action{Side: side}
	if g.HasTick {
		a.TickMS = tickOf(g.TickMS)
	}
	switch g.Kind {
	case GestureDouble:
		a.Kind = KindDouble
	case GestureTake:
		a.Kind = KindTake
	case GesturePass:
		a.Kind = KindPass
	case GestureResign:
		a.Kind, a.Level = KindResign, g.Level
		if a.Level < 1 {
			a.Level = 1
		}
	case GestureForfeit:
		a.Kind = KindForfeit
	}
	if a.TickMS == nil {
		// Placed, not timed: the decision keeps no duration it was not seen taking. A
		// correction keeps the instant it replaces (record), when there was one.
		a.RollTickMS = inheritedRepere(doc.Actions, at)
	}
	doc.Entry = &Entry{Side: side, Mode: mode, At: at}
	return record(doc, a), nil
}

// placedByRoll says whether RollTickMS on an Action of kind k only places it, a cube
// action or an ending having no roll of its own.
func placedByRoll(k Kind) bool { return isCubeAction(k) || k == KindForfeit }

// inheritedRepere is the instant that places a cube action or a resignation written
// at slot at without a Repère of its own (its RollTickMS, as [GestureDoubleTakeBefore]
// places one): halfway between the Repères around it, the last one plus a
// millisecond at the end, that of a cube action it follows. Decoding the video again moves the instants of the actions
// around it, a little either way; halfway keeps it between them, where it was written,
// for the decoder reading the draft as for the merge of what it proposes. Nil when
// nothing before it has a Repère.
func inheritedRepere(actions []Action, at int) *int64 {
	var prev int64
	found, last := false, -1
	for i := min(at, len(actions)) - 1; i >= 0 && !found; i-- {
		prev, found = repereOf(actions[i])
		last = i
	}
	if !found {
		return nil
	}
	if !rolls(actions[last].Kind) {
		// The take of a double, or what follows a cube action, shares its instant.
		return tickOf(prev)
	}
	for i := at; i < len(actions); i++ {
		if next, ok := repereOf(actions[i]); ok {
			if next > prev+1 {
				return tickOf(prev + (next-prev)/2)
			}
			break
		}
	}
	return tickOf(prev + 1)
}

// lastActionOfKind returns the index of the last Action before the Cursor of that
// kind, or -1.
func lastActionOfKind(doc Document, k Kind) int {
	end := doc.Cursor
	if end > len(doc.Actions) {
		end = len(doc.Actions)
	}
	for i := end - 1; i >= 0; i-- {
		if doc.Actions[i].Kind == k {
			return i
		}
	}
	return -1
}

// EntryPosition is the Position the Action being typed would be played from: the one
// under the Cursor when it stands on an Action, and the one the match has reached
// otherwise. It is what the board shows and what [Candidates] reads.
func EntryPosition(doc Document) domain.Position {
	return entryPosition(doc)
}

func entryPosition(doc Document) domain.Position {
	at := doc.Cursor
	if doc.Entry != nil {
		at = doc.Entry.At
	}
	ann := Replay(doc, 0)
	if at >= 0 && at < len(ann.Actions) {
		return ann.Actions[at].Before
	}
	return ann.Next.Position
}

// Candidates lists the legal plays of the roll being entered, in the order the
// generator produces them on [CandidateDice]. They are what the user picks from: the
// engine RANKS and RECOGNISES, it never chooses (ADR-0044).
func Candidates(doc Document) []domain.LegalPlay {
	pos := CandidatePosition(doc)
	return domain.LegalMoves(&pos)
}

// CandidatePosition is the Position the roll being entered is played from,
// side on roll and [CandidateDice] set: the one [Candidates] lists the plays
// of, and the one an engine ranks them in. Dice not both entered stay 0.
func CandidatePosition(doc Document) domain.Position {
	e := proposedEntry(doc)
	if doc.Entry != nil {
		e = *doc.Entry
	}
	pos := entryPosition(doc)
	pos.Dice = CandidateDice(e.Dice)
	pos.PlayerOnRoll = e.Side
	pos.DecisionType = domain.CheckerAction
	return pos
}
