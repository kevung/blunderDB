package analyst

import (
	"errors"
	"fmt"
)

// Reason says what an engine lacks to value a position, as a value a caller can
// translate: gammonNet evaluates what one of them names, save ReasonMixed and
// ReasonNoMove. "" is the engine's own
// words alone, for what no engine of this build evaluates.
type Reason string

const (
	// ReasonBeaver: the opponent would beaver, which the engine does not model.
	ReasonBeaver Reason = "beaver"
	// ReasonTable: the library's match equity table is not the engine's.
	ReasonTable Reason = "met"
	// ReasonRange: the cube stands beyond the last value the engine knows, or
	// the score is too lopsided for its arithmetic.
	ReasonRange Reason = "range"
	// ReasonMixed: the position holds candidate moves of several engines whose
	// sources were not kept, where no engine's verdict may enter
	// (engine.MixesEngines). gammonNet's neither.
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
