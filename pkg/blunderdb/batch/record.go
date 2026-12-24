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
	PartRefused       Part = "refused"
	PartRefusedBeaver Part = "refused-beaver"
	PartRefusedTable  Part = "refused-met"
	PartRefusedRange  Part = "refused-range"
	// PartRefusedOther is what no engine of this build evaluates: nothing to
	// decide, or a refusal without a reason of its own.
	PartRefusedOther Part = "refused-other"
	PartFailed       Part = "failed"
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
	}
	return PartRefusedOther
}

// Tally counts what a batch did. Refused is the sum of its four parts.
type Tally struct {
	Evaluated int `json:"evaluated"`
	// Errors is the part of Evaluated where a decision played is an Error
	// (ErrorsAmong), known once the batch has ended.
	Errors        int `json:"errors"`
	Refused       int `json:"refused"`
	RefusedBeaver int `json:"refusedBeaver"`
	RefusedTable  int `json:"refusedTable"`
	RefusedRange  int `json:"refusedRange"`
	RefusedOther  int `json:"refusedOther"`
	Failed        int `json:"failed"`
}

// Record is what a batch did, position by position, whatever ended it. A
// position met twice, by a batch that gave its turn away and came back, counts
// once, with its last outcome. The zero value is ready; safe for concurrent use.
type Record struct {
	mu        sync.Mutex
	evaluated []int64
	errors    []int64
	other     map[int64]Part
	// counts holds the length of each part, kept as the notes come: a caller
	// reads the tally after every position.
	counts map[Part]int
}

// Note records the outcome of position id; why is the reason of a refusal.
func (r *Record) Note(id int64, o Outcome, why analyst.Reason) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch o {
	case Evaluated:
		r.setLocked(id, "")
		r.evaluated = append(r.evaluated, id)
		return
	case Refused:
		r.setLocked(id, partOfReason(why))
	default:
		r.setLocked(id, PartFailed)
	}
}

// setLocked files id under p, "" for none.
func (r *Record) setLocked(id int64, p Part) {
	if r.other == nil {
		r.other, r.counts = map[int64]Part{}, map[Part]int{}
	}
	if was, ok := r.other[id]; ok {
		r.counts[was]--
		delete(r.other, id)
	}
	if p != "" {
		r.counts[p]++
		r.other[id] = p
	}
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
	return Tally{
		Evaluated: len(r.evaluated), Errors: len(r.errors), Failed: c[PartFailed],
		Refused:       c[PartRefusedBeaver] + c[PartRefusedTable] + c[PartRefusedRange] + c[PartRefusedOther],
		RefusedBeaver: c[PartRefusedBeaver], RefusedTable: c[PartRefusedTable],
		RefusedRange: c[PartRefusedRange], RefusedOther: c[PartRefusedOther],
	}
}

// IDs lists the positions of one part, ascending.
func (r *Record) IDs(part Part) []int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := []int64{}
	switch part {
	case PartEvaluated:
		ids = append(ids, r.evaluated...)
	case PartErrors:
		ids = append(ids, r.errors...)
	default:
		for id, p := range r.other {
			if p == part || (part == PartRefused && p != PartFailed) {
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	return ids
}
