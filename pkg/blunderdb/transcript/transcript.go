// Package transcript is the engine of a Transcription: the move-by-move record of a
// match played somewhere else — at a club, over a real board, from a video or a score
// sheet — while the user writes it down and corrects it.
//
// # What it is, and what it is not
//
// A Transcription is a draft (ADR-0045): a Document of Actions the user records, kept
// apart from the Match it will produce. This package is the whole of its logic — the
// document, the gestures that change it, the Replay that derives everything else, and
// the domain triplet a save or a .mat export is made of. It decides nothing: the dice
// were rolled at a table, the moves were made by two people, and the engine is here to
// rank candidates and to recognise what was played, never to choose it (ADR-0044).
//
// The rules therefore *check*, they never *enforce*. A move that no legal play can
// reach is a fact of the match: it is recorded as played, marked as an Inconsistency,
// and the game goes on from the board it left. Nothing in this package refuses an
// Action, and nothing deletes an Inconsistency.
//
// # Purity
//
// Its one internal dependency is [github.com/kevung/blunderdb/pkg/blunderdb/domain] —
// no SQL, no storage, and deliberately no ingest either, which imports storage. What a
// save needs is returned as domain types by [MatchParts], and it is the caller, on the
// database side, that turns them into an ingest graph and writes them. [FromMAT] adds
// one external dependency, the .mat parser the GnuBG importer already uses.
//
// # The three operations
//
//   - [Apply] takes a Document and one Gesture and returns the Document it becomes. It
//     is pure: the undo stack a user expects lives in [Editor], in memory, because a
//     function of (document, gesture) cannot hold one.
//   - [Replay] plays the Actions again in order and returns an [Annotated] document:
//     the Position each Action was played from, the board it left, the score, the
//     Crawford game, where each game ended and with how many points, the end of the
//     match — and the Inconsistencies. Nothing derived is ever stored on an Action.
//   - [MatchParts] returns the match, its games and its moves, which is exactly what
//     ingest.RenderMAT takes and what a save writes.
//
// # Sides and encodings
//
// An Action's Side is 0 for player 1 and 1 for player 2 — the domain's Black/White,
// player 1 at the bottom of the board. The domain types this package returns keep
// XG's encoding: domain.Move.Player is +1/-1 and domain.Game.Winner is
// domain.WinnerPlayer1/WinnerPlayer2/WinnerUnfinished. The conversion happens once,
// in [MatchParts].
package transcript

import (
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// FormatVersion is the version of the Document's shape. It travels in the document
// itself: a change to the form of a Transcription is a version of the document, never
// a DatabaseVersion migration (ADR-0045 rule 1).
//
// Version 3 has no opening Action: a game starts with its first play, made by the
// winner of the opening roll, and the declared score ([Action.Score], ADR-0053) sits
// on that first Action. A version-1 or -2 document is converted as it is read
// ([Upgrade]); a version-3 document is read as written.
//
// Version 4 adds the provenance of an Action ([Action.Assist], [Action.Accepted],
// ADR-0126 rule 5): a version-3 document reads as version 4 unchanged, every one of
// its Actions a fact of the user. Every document written is version 4, so an older
// binary refuses it rather than read the assistant's Propositions as the user's.
const FormatVersion = 4

// DefaultMatchLength is the length a first draft is offered, when no previous draft
// says otherwise (fonctionnel.md §1.1).
const DefaultMatchLength = 7

// Kind is what an Action is: one player's act at one moment of the match.
type Kind string

const (
	// KindChecker is a roll and the checker play it was used for.
	KindChecker Kind = "checker"
	// KindDance is a roll that allowed no play at all.
	KindDance Kind = "dance"
	// KindUnrecorded is a roll whose play was NOT WRITTEN DOWN (gnubg's "???").
	// It is not a dance: rendering it as one would invent a play. Its board is
	// unknown, so the replay carries the previous one forward and marks the Action
	// (fonctionnel.md §1.4).
	KindUnrecorded Kind = "unrecorded"
	// KindDouble is a double or a redouble. Its answer is a separate Action.
	KindDouble Kind = "double"
	// KindTake accepts the double that precedes it; the cube doubles and changes hands.
	KindTake Kind = "take"
	// KindPass declines it; the game ends at the value the cube had before the offer.
	KindPass Kind = "pass"
	// KindResign gives the game up at Level (1 = single, 2 = gammon, 3 = backgammon).
	// It produces no Move — only the winner and the points of the Game (ADR-0045 §6).
	KindResign Kind = "resign"
	// KindForfeit gives the whole match up: the game in progress — a new one
	// when none is running — ends won by the other side, and nothing follows.
	// At a match score it is worth the points that bring the other side to the
	// length; at money play, a single at the cube's value, Jacoby rule or not.
	// Like a resignation it
	// produces no Move.
	KindForfeit Kind = "forfeit"
)

// UnrecordedNotation is gnubg's "???": the one spelling a KindUnrecorded Action,
// its saved Move and ingest.RenderMAT share, so a .mat round trip keeps it.
const UnrecordedNotation = "???"

// DanceNotation is how a roll without a legal play is written.
const DanceNotation = "Cannot Move"

// Action is one player's act. Side and Kind are common to all of them; the remaining
// fields belong to one Kind each (fonctionnel.md §1.2).
//
// Side is OWNED by the Action: proposed at entry, changed only by the "change side"
// gesture. Inserting or deleting an Action never flips the sides after it — it
// creates one local Inconsistency instead.
type Action struct {
	Side int  `json:"side"`
	Kind Kind `json:"kind"`

	// Dice carries the roll of a checker play or a dance. On a game's first play it
	// is the opening roll, which no double can be.
	Dice [2]int `json:"dice,omitempty"`

	// Steps is the checker play, in absolute board indices (domain.CheckerStep).
	Steps []domain.CheckerStep `json:"steps,omitempty"`

	// BoardAfter is set ONLY when the play is illegal — when no legal play from the
	// previous position reaches it. It is what the board became from BoardBefore, and
	// it holds only while the Replay still reaches the Action on that board: once a
	// correction upstream changes it, the steps are replayed from the new board, so
	// the correction runs down the whole chain instead of stopping at a frozen board.
	BoardAfter *domain.Board `json:"board_after,omitempty"`

	// BoardBefore is the board BoardAfter was entered on. A draft that predates it
	// keeps BoardAfter only where it is what the steps leave from the replayed board.
	BoardBefore *domain.Board `json:"board_before,omitempty"`

	// Level is the resignation's value in games: 1, 2 or 3.
	Level int `json:"level,omitempty"`

	// Score is the score (player 1, player 2) DECLARED at the start of the game this
	// Action opens; nil means the derived one (ADR-0053). An Action that carries one
	// always opens a game — closing, unfinished, a game still running, which is how
	// a .mat game that stops short is kept apart from the next. The Replay plays
	// from it; a mismatch with the derived score is marked (ScoreMismatch), never
	// corrected.
	Score *[2]int `json:"score,omitempty"`

	// DecisionMS is how long the Side took over the decision this Action
	// records, in milliseconds, from the moment it had the trait, delay
	// included (ADR-0073). CubeDecisionMS, on a checker play or a dance only,
	// is the cube decision taken before its roll — from the trait to the roll
	// — when the cube was offered. Only an Arbiter measures them; nil is
	// unknown, never zero: a record typed or imported carries none.
	DecisionMS     *int64 `json:"decision_ms,omitempty"`
	CubeDecisionMS *int64 `json:"cube_decision_ms,omitempty"`

	// RollTickMS and TickMS are the Action's Repères in the Transcription's
	// video, in milliseconds from the start of the media (ADR-0082): the
	// instant the dice fell — on a checker play, a dance or an unrecorded
	// play — and the instant the action was done, on every Kind. nil is
	// unknown, never zero. They are posted by the gestures that write a NEW
	// Action and by [GestureSetTimecode]; a correction in place keeps them,
	// and inserting or deleting an Action moves none. The durations the
	// Replay deduces from them are never written back here.
	//
	// On a double, a take, a pass or a resignation, RollTickMS is no Repère: it is the
	// instant of the roll [GestureDoubleTakeBefore] wrote the cube action before, or
	// the one inherited from the actions around it when it was written among them
	// without one, kept because decoding the video again removes those before it gives
	// them back. It places the action among the Propositions and for the decoder, and
	// nothing else reads it: neither an ActionInfo nor the Match carries it.
	RollTickMS *int64 `json:"roll_tick_ms,omitempty"`
	TickMS     *int64 `json:"tick_ms,omitempty"`

	// Assist marks a Proposition: an Action the assistant wrote and the user has
	// not yet accepted, corrected or withdrawn (ADR-0126 rule 5). nil is a fact
	// of the user. Accepted says how a fact of the user that was once a
	// Proposition became one; "" is typed or corrected by the user. Neither
	// changes what the Action derives: the Replay, the Match and the .mat are
	// the same with or without them ([Action.Verified] alone survives the Match).
	Assist   *Assist    `json:"assist,omitempty"`
	Accepted Acceptance `json:"accepted,omitempty"`
}

// Header is the head of the document (fonctionnel.md §1.1). Only MatchLength is asked
// for at creation; everything else is filled in later or never.
type Header struct {
	// MatchLength is the points the match is played to; 0 is a money session.
	MatchLength int `json:"match_length"`
	// Jacoby and Beaver are rules of the session, asked for in money play only. They
	// are flags posted on every Position and never an Action (ADR-0028, ADR-0044).
	Jacoby bool `json:"jacoby"`
	Beaver bool `json:"beaver"`
	// MaxCube is the session's cube ceiling as a log2 exponent, 0 for none. A double
	// that would pass it is an Inconsistency, never a refusal.
	MaxCube int `json:"max_cube,omitempty"`
	// PostCrawford declares that the document starts after the Crawford game: a
	// transcription taken up mid-match, where a player is already one point away
	// and the Crawford game was played before the first Action. It holds only for
	// the document's first game, and only when a player is one point away there;
	// otherwise it is ignored and the Crawford game is found as usual.
	PostCrawford bool `json:"post_crawford,omitempty"`

	Player1 string `json:"player1,omitempty"`
	Player2 string `json:"player2,omitempty"`

	Event       string    `json:"event,omitempty"`
	Location    string    `json:"location,omitempty"`
	Round       string    `json:"round,omitempty"`
	Date        time.Time `json:"date,omitempty"`
	Transcriber string    `json:"transcriber,omitempty"`

	// TournamentID attaches the saved Match to a tournament; MatchID is the Match this
	// draft owns, posted at the first save and stable from then on.
	TournamentID *int64 `json:"tournament_id,omitempty"`
	MatchID      *int64 `json:"match_id,omitempty"`

	// VideoSource is the media the Repères of the Actions refer to: an http(s)
	// URL or a local path, "" for none (ADR-0082 rule 4). It is carried to the
	// saved Match and back when the Match is reopened as a draft.
	VideoSource string `json:"video_source,omitempty"`
	// VideoURL is the internet link of the same video, played when
	// VideoSource is a local file this machine cannot find; "" for none.
	VideoURL string `json:"video_url,omitempty"`
	// VideoStartMS and VideoEndMS bound the match within the media, in
	// milliseconds; nil for the media's start and end. The assistant reads
	// that interval only and the player keeps to it.
	VideoStartMS *int64 `json:"video_start_ms,omitempty"`
	VideoEndMS   *int64 `json:"video_end_ms,omitempty"`
}

// Document is a Transcription: its header, its Actions in order, and the Cursor — the
// Action the transcription is currently about. It is what one row of the transcription
// table holds, as JSON, rewritten after every gesture that changes an Action.
//
// Entry and the correction's return position are NOT persisted: they are the Action
// being typed, which a crash is allowed to lose. Reopening a draft puts the Cursor at
// the end and replays everything.
type Document struct {
	FormatVersion int      `json:"format_version"`
	Header        Header   `json:"header"`
	Actions       []Action `json:"actions"`
	Cursor        int      `json:"cursor"`

	// NextScore is a game boundary waiting for its first Action: the score the next
	// Action appended at the end declares, opening a game with it (and closing,
	// unfinished, one still running). Only a converted draft whose last opening had
	// no play behind it, or a .mat whose last game has none, leaves one.
	NextScore *[2]int `json:"next_score,omitempty"`

	Entry *Entry `json:"-"`

	// Touched is the index of the Action the last gesture EDITED (replaced,
	// inserted, deleted, side changed); HasTouched says one was. A Replay looks
	// for Inconsistencies from there (fonctionnel.md §1.4).
	//
	// It is not the Cursor: a correction in place sends the Cursor back further
	// on, past the Inconsistency it created. A plain append sets neither: pulling
	// the Cursor onto a just-typed marked play would make the next roll correct
	// it instead of following it.
	Touched    int  `json:"-"`
	HasTouched bool `json:"-"`

	// HoldCursor says the Cursor is where the user goes on working, and the Replay
	// must not pull it onto an Inconsistency (ADR-0050). Marks are still shown.
	HoldCursor bool `json:"-"`

	// Shown says the Cursor is on an Action the video brought it to and nobody chose: a
	// roll or a cube action typed then is written at the end of the document, never
	// over that Action. Any gesture that chooses an Action clears it.
	Shown bool `json:"-"`

	// pendingBoard is the board a hand-entered play left, held until validation
	// decides whether the play was legal — a legal play's board is derived, and only
	// an illegal one is written on the Action.
	pendingBoard *domain.Board
}

// EntryMode says what validating the Entry does to the document.
type EntryMode int

const (
	// EntryNew inserts the Action at At.
	EntryNew EntryMode = iota
	// EntryReplace overwrites the Action at At (a correction in place).
	EntryReplace
)

// Entry is the Action being typed: the dice as they are entered one die at a time and
// the candidate picked for them. It is a draft of a draft — never written to the
// database, never part of a Replay.
type Entry struct {
	Side     int
	Dice     [2]int
	Steps    []domain.CheckerStep
	Selected bool
	Mode     EntryMode
	At       int

	// Review marks a play to look at again: a corrected roll the recorded play no
	// longer fits preselects the roll's first candidate (fonctionnel.md §2). Only
	// the Entry is marked, never the Action; a Replay ignores it.
	Review bool

	// RollTickMS is the instant of the video the first die was typed at, and
	// TickMS the one a hand-entered play was finished at: the Repères a NEW
	// Action receives when it is written (ADR-0082 rule 3). A correction in
	// place ignores them and keeps the Action's own.
	RollTickMS *int64
	TickMS     *int64

	// Assist says the assistant picked the play, nobody else having looked at
	// it: whatever ends the turn without a confirmation writes a Proposition.
	Assist *Assist
}

// New returns an empty draft of the given length, with a game's first play expected. A length of
// 0 is a money session, where Jacoby is on by default and beaver off.
func New(matchLength int) Document {
	return Document{
		FormatVersion: FormatVersion,
		Header: Header{
			MatchLength: matchLength,
			Jacoby:      matchLength == 0,
		},
	}
}

// clone copies a document deeply enough that the copy can be edited without the
// original moving: Apply is pure, and a shared Actions array would break that quietly.
func (d Document) clone() Document {
	out := d
	out.Actions = make([]Action, len(d.Actions))
	for i, a := range d.Actions {
		out.Actions[i] = a.clone()
	}
	if d.NextScore != nil {
		sc := *d.NextScore
		out.NextScore = &sc
	}
	if d.pendingBoard != nil {
		b := *d.pendingBoard
		out.pendingBoard = &b
	}
	if d.Entry != nil {
		e := *d.Entry
		e.Steps = append([]domain.CheckerStep(nil), d.Entry.Steps...)
		if e.Assist != nil {
			as := *e.Assist
			e.Assist = &as
		}
		out.Entry = &e
	}
	return out
}

func (a Action) clone() Action {
	out := a
	out.Steps = append([]domain.CheckerStep(nil), a.Steps...)
	if a.BoardAfter != nil {
		b := *a.BoardAfter
		out.BoardAfter = &b
	}
	if a.BoardBefore != nil {
		b := *a.BoardBefore
		out.BoardBefore = &b
	}
	if a.Score != nil {
		sc := *a.Score
		out.Score = &sc
	}
	if a.Assist != nil {
		as := *a.Assist
		out.Assist = &as
	}
	return out
}

// InitialBoard is the standard opening board, in the domain's absolute geometry: Black
// (player 1) moves 24→1 and bears off past 1, White (player 2) mirrors it.
func InitialBoard() domain.Board {
	var b domain.Board
	for i := range b.Points {
		b.Points[i] = domain.Point{Color: domain.None}
	}
	put := func(idx, n, color int) { b.Points[idx] = domain.Point{Checkers: n, Color: color} }
	put(24, 2, domain.Black)
	put(13, 5, domain.Black)
	put(8, 3, domain.Black)
	put(6, 5, domain.Black)
	put(1, 2, domain.White)
	put(12, 5, domain.White)
	put(17, 3, domain.White)
	put(19, 5, domain.White)
	return b
}

// centredCube is the cube of a game that starts: value 1 (exponent 0), owned by nobody.
func centredCube() domain.Cube { return domain.Cube{Owner: domain.None, Value: 0} }

// cubeValue turns the stored log2 exponent into the value the players say out loud.
func cubeValue(c domain.Cube) int { return 1 << c.Value }

func opponent(side int) int { return 1 - side }

// barOf returns the bar index of a side in the absolute geometry (they differ: Black
// re-enters from 25, White from 0).
func barOf(side int) int {
	if side == domain.Black {
		return domain.BlackBar
	}
	return domain.WhiteBar
}

// mirrorIndex maps a board index to the one it holds when the two players are
// exchanged: a point becomes its mirror, each bar becomes the other, Off stays Off.
func mirrorIndex(idx int) int {
	switch idx {
	case domain.Off:
		return domain.Off
	case domain.BlackBar:
		return domain.WhiteBar
	case domain.WhiteBar:
		return domain.BlackBar
	default:
		return 25 - idx
	}
}

// mirrorBoard turns the board around: every checker changes colour and every point
// becomes its mirror. It is what "swap the players" does to a board, and applying it
// to the steps of every Action is what keeps a swapped document replayable.
func mirrorBoard(b domain.Board) domain.Board {
	var out domain.Board
	for i := range out.Points {
		out.Points[i] = domain.Point{Color: domain.None}
	}
	for i := range b.Points {
		pt := b.Points[i]
		if pt.Checkers == 0 || (pt.Color != domain.Black && pt.Color != domain.White) {
			continue
		}
		out.Points[mirrorIndex(i)] = domain.Point{Checkers: pt.Checkers, Color: opponent(pt.Color)}
	}
	out.Bearoff = [2]int{b.Bearoff[domain.White], b.Bearoff[domain.Black]}
	return out
}
