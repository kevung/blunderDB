package batch

import (
	"slices"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// Outcome is what became of one position.
type Outcome int

const (
	// Evaluated: a new analysis was computed and written.
	Evaluated Outcome = iota
	// Refused: nothing to write, and not a failure — a dance, or an engine
	// declining the position. Kept apart from Failed so it is not retried as a
	// failure forever.
	Refused
	// Failed: the position could not be loaded, evaluated or saved. The next
	// run finds it again.
	Failed
)

// Part names a part of what a batch did, to list its positions.
type Part string

const (
	PartEvaluated     Part = "evaluated"
	PartErrors        Part = "errors"
	PartRecourse      Part = "recourse"
	PartRefused       Part = "refused"
	PartRefusedBeaver Part = "refused-beaver"
	PartRefusedTable  Part = "refused-met"
	PartRefusedRange  Part = "refused-range"
	// PartRefusedMixed is the positions whose analyses mix engines
	// (analyst.ReasonMixed).
	PartRefusedMixed Part = "refused-mixed"
	// PartRefusedOther is what no engine of this build evaluates, a refusal
	// without a reason of its own.
	PartRefusedOther Part = "refused-other"
	PartFailed       Part = "failed"
	// PartNoMove is the rolls without a legal play: nothing to evaluate, and no
	// refusal.
	PartNoMove Part = "no-move"
)

// partOfReason is the part a refusal belongs to.
func partOfReason(r analyst.Reason) Part {
	switch r {
	case analyst.ReasonBeaver:
		return PartRefusedBeaver
	case analyst.ReasonTable:
		return PartRefusedTable
	case analyst.ReasonRange:
		return PartRefusedRange
	case analyst.ReasonMixed:
		return PartRefusedMixed
	case analyst.ReasonNoMove:
		return PartNoMove
	}
	return PartRefusedOther
}

// Tally counts what a batch did. Refused is the sum of its five reasons.
type Tally struct {
	Evaluated int `json:"evaluated"`
	// Recourse is the part of Evaluated gammonNet answered for in the place of
	// the engine asked.
	Recourse int `json:"recourse"`
	// Errors is the part of Evaluated where a decision played is an Error
	// (ErrorsAmong), known once the batch has ended.
	Errors        int `json:"errors"`
	Refused       int `json:"refused"`
	RefusedBeaver int `json:"refusedBeaver"`
	RefusedTable  int `json:"refusedTable"`
	RefusedRange  int `json:"refusedRange"`
	RefusedMixed  int `json:"refusedMixed"`
	RefusedOther  int `json:"refusedOther"`
	Failed        int `json:"failed"`
	// NoMove counts the rolls without a legal play, in none of the others.
	NoMove int `json:"noMove"`
	// FailedReason is what the last failure said, empty when there is none.
	FailedReason string `json:"failedReason,omitempty"`
}

// Record is what a batch did, position by position, whatever ended it. A
// position met twice, by a batch that gave its turn away and came back, counts
// once, with its last outcome. The zero value is ready; safe for concurrent use.
type Record struct {
	mu      sync.Mutex
	outcome map[int64]Part
	// recourse holds the evaluated positions gammonNet answered for in the
	// place of the engine asked.
	recourse map[int64]struct{}
	errors   []int64
	failure  string
	// counts holds the length of each part, kept as the notes come: a caller
	// reads the tally after every position.
	counts map[Part]int
}

// Note records the outcome of position id; why is the reason of a refusal.
// NoteRecourse and NoteFailure say more of an evaluation and of a failure.
func (r *Record) Note(id int64, o Outcome, why analyst.Reason) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch o {
	case Evaluated:
		r.fileLocked(id, PartEvaluated)
	case Refused:
		r.fileLocked(id, partOfReason(why))
	default:
		r.fileLocked(id, PartFailed)
	}
}

// NoteRecourse records that id was evaluated by gammonNet, in the place of the
// engine asked.
func (r *Record) NoteRecourse(id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fileLocked(id, PartEvaluated)
	if r.recourse == nil {
		r.recourse = map[int64]struct{}{}
	}
	r.recourse[id] = struct{}{}
}

// NoteFailure records that id failed, and why.
func (r *Record) NoteFailure(id int64, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fileLocked(id, PartFailed)
	if err != nil {
		r.failure = err.Error()
	}
}

func (r *Record) fileLocked(id int64, p Part) {
	if r.outcome == nil {
		r.outcome, r.counts = map[int64]Part{}, map[Part]int{}
	}
	r.dropLocked(id)
	r.counts[p]++
	r.outcome[id] = p
}

func (r *Record) dropLocked(id int64) {
	if was, ok := r.outcome[id]; ok {
		r.counts[was]--
		delete(r.outcome, id)
		delete(r.recourse, id)
	}
}

// Forget removes ids from every part: positions the library no longer has.
func (r *Record) Forget(ids []int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range ids {
		r.dropLocked(id)
	}
	r.errors = slices.DeleteFunc(slices.Clone(r.errors), func(id int64) bool { return slices.Contains(ids, id) })
}

// SetErrors records the errors found among the positions evaluated.
func (r *Record) SetErrors(ids []int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errors = slices.Clone(ids)
}

// Tally counts the record.
func (r *Record) Tally() Tally {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.counts
	t := Tally{
		Evaluated: c[PartEvaluated], Recourse: len(r.recourse), Errors: len(r.errors), Failed: c[PartFailed], NoMove: c[PartNoMove],
		Refused:       c[PartRefusedBeaver] + c[PartRefusedTable] + c[PartRefusedRange] + c[PartRefusedMixed] + c[PartRefusedOther],
		RefusedBeaver: c[PartRefusedBeaver], RefusedTable: c[PartRefusedTable],
		RefusedRange: c[PartRefusedRange], RefusedMixed: c[PartRefusedMixed], RefusedOther: c[PartRefusedOther],
	}
	if t.Failed > 0 {
		t.FailedReason = r.failure
	}
	return t
}

// IDs lists the positions of one part, ascending.
func (r *Record) IDs(part Part) []int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := []int64{}
	switch part {
	case PartErrors:
		ids = append(ids, r.errors...)
	case PartRecourse:
		for id := range r.recourse {
			ids = append(ids, id)
		}
	default:
		for id, p := range r.outcome {
			if p == part || (part == PartRefused && p != PartFailed && p != PartEvaluated && p != PartNoMove) {
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	return ids
}
