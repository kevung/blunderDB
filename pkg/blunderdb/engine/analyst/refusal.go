package analyst

import (
	"errors"
	"fmt"
)

// Reason says why an engine declines a position, as a value a caller can
// translate; "" is the engine's own words alone.
type Reason string

const (
	// ReasonBeaver: the opponent would beaver, which the engine does not model.
	ReasonBeaver Reason = "beaver"
	// ReasonTable: the library's match equity table is not the engine's.
	ReasonTable Reason = "met"
	// ReasonNoCube: the player on roll may not double.
	ReasonNoCube Reason = "noCube"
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

// CheckTable refuses to value a match score with e in a library whose current
// match equity table is id (0: the built-in one) when e cannot use it: its own
// table would answer in the place of the one the user chose. A money position
// needs no table and is not to be checked.
func CheckTable(e Engine, id int64) error {
	if id == 0 || e.Capabilities().MET {
		return nil
	}
	return refuse(ReasonTable, "%s values a match score with Kazaross-XG2 only, and this library uses another match equity table: make the built-in one current, or choose %s",
		e.Identity().Name, gammonNet{}.Identity().Name)
}
