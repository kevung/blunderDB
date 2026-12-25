package analyst

import (
	"errors"
	"fmt"
)

// Reason says why a position gets no verdict, as a value a caller can
// translate. "" is the engine's own words alone.
type Reason string

const (
	// ReasonBeaver: the opponent would beaver, which the engine does not model.
	// Grebe does.
	ReasonBeaver Reason = "beaver"
	// ReasonTable: the library's match equity table is not the engine's. Grebe
	// values the score with its own (Verdict.BuiltInMET).
	ReasonTable Reason = "met"
	// ReasonRange: the score is too lopsided for the engine's arithmetic, the
	// match being all but decided.
	ReasonRange Reason = "range"
	// ReasonMixed: the position holds candidate moves of several engines whose
	// sources were not kept, where no engine's verdict may enter
	// (engine.MixesEngines).
	ReasonMixed Reason = "mixed"
	// ReasonNoMove: the roll has no legal play. Nothing is lacking, there is
	// nothing to decide, and no refusal is counted.
	ReasonNoMove Reason = "no-move"
)

// Refusal is an engine declining a position: ErrNotEvaluable, with its reason.
type Refusal struct {
	Reason Reason
	Err    error
}

func (r Refusal) Error() string        { return r.Err.Error() }
func (r Refusal) Is(target error) bool { return target == ErrNotEvaluable }
func (r Refusal) Unwrap() error        { return r.Err }

// RefusalReason is the reason of the refusal err wraps, "" when it names none.
func RefusalReason(err error) Reason {
	var r Refusal
	if errors.As(err, &r) {
		return r.Reason
	}
	return ""
}

func refuse(reason Reason, format string, args ...any) error {
	return Refusal{reason, fmt.Errorf(format, args...)}
}
