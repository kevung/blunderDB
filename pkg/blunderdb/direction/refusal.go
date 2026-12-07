package direction

import (
	"errors"
	"fmt"

	tournoi "github.com/kevung/nicomaque"
)

// ErrRefused marks a gesture the rules refuse — an empty name, a table already taken, an event
// the engine rejects: the request's fault, never the database's. A caller that answers for the
// gesture (the serve daemon) tells a refusal, which it shows, from a failure, which it hides.
var ErrRefused = errors.New("refused")

// Reason is the stable code of a refusal a client may want to tell from the others without
// reading its message, which is written for a person and may be reworded.
type Reason string

const (
	// ReasonTableTaken: the table is played on, in this event or a sister of its room.
	ReasonTableTaken Reason = "table_taken"
	// ReasonPlayerBusy: a player of the match sits at a match of a sister event.
	ReasonPlayerBusy Reason = "player_busy"
	// ReasonTournamentClosed: the tournament is closed; it takes no decision until reopened.
	ReasonTournamentClosed Reason = "tournament_closed"
	// ReasonPhaseClosed: the phase of the match has handed its players on; its results stand.
	ReasonPhaseClosed Reason = "phase_closed"
	// ReasonPlayerWithdrawn: a player of the match has left the tournament.
	ReasonPlayerWithdrawn Reason = "player_withdrawn"
	// ReasonLaterMatch: a result taken back has served a match launched since — one of its
	// players', or one of a later Swiss round. The result is corrected instead.
	ReasonLaterMatch Reason = "later_match"
	// ReasonLaterBye: a result taken back has served the bye of a later Swiss round.
	ReasonLaterBye Reason = "later_bye"
	// ReasonSidePhaseOpened: a side phase, opened or waived, took its entrants from the round
	// of the result taken back.
	ReasonSidePhaseOpened Reason = "side_phase_opened"
	// ReasonNoSuchTable: the table is beyond the last one of the room.
	ReasonNoSuchTable Reason = "no_such_table"
	// ReasonTableOutside: the table is in no room the event plays in.
	ReasonTableOutside Reason = "table_outside"
	// ReasonTableClosed: the table is reserved, or kept for someone else.
	ReasonTableClosed Reason = "table_closed"
	// ReasonProposalChanged: a proposal of a confirmed list is no longer proposed as listed.
	ReasonProposalChanged Reason = "proposal_changed"
	// ReasonProposalHeld: a proposal of a confirmed list waits for a table or a player, or is
	// a wait: there is nothing to launch.
	ReasonProposalHeld Reason = "proposal_held"
	// ReasonRepechagePending: a passage to the next phase is listed while a repechage between
	// tied candidates waits for the director's choice.
	ReasonRepechagePending Reason = "repechage_pending"
	// ReasonEmptyList: a confirmed list holds no proposal.
	ReasonEmptyList Reason = "empty_list"
	// ReasonInvalidAction: a proposal sent back does not read as one.
	ReasonInvalidAction Reason = "invalid_action"
	// ReasonEngineRefused: the engine's rules refuse the event; its message says which.
	ReasonEngineRefused Reason = "engine_refused"
)

// Reasons lists every Reason a refusal may state, for the contract a server publishes.
var Reasons = []Reason{
	ReasonTableTaken, ReasonPlayerBusy, ReasonNoSuchTable, ReasonTableOutside, ReasonTableClosed,
	ReasonProposalChanged, ReasonProposalHeld, ReasonRepechagePending, ReasonEmptyList,
	ReasonInvalidAction, ReasonEngineRefused, ReasonTournamentClosed, ReasonPhaseClosed,
	ReasonPlayerWithdrawn, ReasonLaterMatch, ReasonLaterBye, ReasonSidePhaseOpened,
}

// engineReason is the Reason of an engine's refusal: a stable code when the engine states one
// a client acts on, engine_refused otherwise.
func engineReason(err error) Reason {
	var w *tournoi.WithdrawalRefusal
	if errors.As(err, &w) {
		switch w.Reason {
		case tournoi.RefusalTournamentClosed:
			return ReasonTournamentClosed
		case tournoi.RefusalPhaseClosed:
			return ReasonPhaseClosed
		case tournoi.RefusalPlayerBusy:
			return ReasonPlayerBusy
		case tournoi.RefusalPlayerWithdrawn:
			return ReasonPlayerWithdrawn
		case tournoi.RefusalLaterMatch:
			return ReasonLaterMatch
		case tournoi.RefusalLaterBye:
			return ReasonLaterBye
		case tournoi.RefusalSidePhaseOpened:
			return ReasonSidePhaseOpened
		}
	}
	return ReasonEngineRefused
}

// refusal keeps its own message and is ErrRefused too.
type refusal struct {
	err    error
	reason Reason
}

func (r refusal) Error() string   { return r.err.Error() }
func (r refusal) Unwrap() []error { return []error{r.err, ErrRefused} }

// ErrorDetails hands the reason to a caller that answers with a structured error.
func (r refusal) ErrorDetails() map[string]any {
	if r.reason == "" {
		return nil
	}
	return map[string]any{"reason": string(r.reason)}
}

// Refusef is a refusal with its message.
func Refusef(format string, args ...any) error {
	return refusal{err: fmt.Errorf(format, args...)}
}

// RefuseAs is Refusef with the reason a client can branch on.
func RefuseAs(reason Reason, format string, args ...any) error {
	return refusal{err: fmt.Errorf(format, args...), reason: reason}
}

// RefusedAs marks err as a refusal stating reason; a refusal already made keeps its own.
func RefusedAs(reason Reason, err error) error {
	if err == nil || errors.Is(err, ErrRefused) {
		return err
	}
	return refusal{err: err, reason: reason}
}

// ReasonOf is the reason of a refusal, empty when it states none or err is not one.
func ReasonOf(err error) Reason {
	var r refusal
	if errors.As(err, &r) {
		return r.reason
	}
	return ""
}

// Refused marks err — an engine's verdict, a malformed request — as a refusal.
func Refused(err error) error {
	if err == nil || errors.Is(err, ErrRefused) {
		return err
	}
	return refusal{err: err}
}
