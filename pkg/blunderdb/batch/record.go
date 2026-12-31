package batch

import (
	"maps"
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
	PartEvaluated    Part = "evaluated"
	PartErrors       Part = "errors"
	PartRefused      Part = "refused"
	PartRefusedRange Part = "refused-range"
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
	// PartBuiltInMET is the part of the evaluated positions valued with the
	// built-in match equity table while the library's current one is another.
	PartBuiltInMET Part = "built-in-met"
)

// BuiltInMETNotice is what a count of PartBuiltInMET means for the user; the
// remedy is in each mode's own words.
const BuiltInMETNotice = "valued with Kazaross-XG2, not with the current match equity table: the statistics leave their matches out."

// partOfReason is the part a refusal belongs to.
func partOfReason(r analyst.Reason) Part {
	switch r {
	case analyst.ReasonRange:
		return PartRefusedRange
	case analyst.ReasonMixed:
		return PartRefusedMixed
	case analyst.ReasonNoMove:
		return PartNoMove
	}
	return PartRefusedOther
}

// Tally counts what a batch did. Refused is the sum of its three reasons.
type Tally struct {
	Evaluated int `json:"evaluated"`
	// BuiltInMET is the part of Evaluated in PartBuiltInMET.
	BuiltInMET int `json:"builtInMet"`
	// Errors is the part of Evaluated where a decision played is an Error
	// (ErrorsAmong), known once the batch has ended.
	Errors       int `json:"errors"`
	Refused      int `json:"refused"`
	RefusedRange int `json:"refusedRange"`
	RefusedMixed int `json:"refusedMixed"`
	RefusedOther int `json:"refusedOther"`
	Failed       int `json:"failed"`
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
	errors  []int64
	builtIn map[int64]struct{}
	failure string
	// counts holds the length of each part, kept as the notes come: a caller
	// reads the tally after every position.
	counts map[Part]int
}

// Note records the outcome of position id; why is the reason of a refusal.
// NoteFailure says more of a failure.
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

// NoteBuiltInMET adds that id, noted as evaluated, was valued with the built-in
// table in the place of the current one.
func (r *Record) NoteBuiltInMET(id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.builtIn == nil {
		r.builtIn = map[int64]struct{}{}
	}
	r.builtIn[id] = struct{}{}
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
		delete(r.builtIn, id)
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

// Snapshot is a record as it is kept outside the process, to be taken up with
// the rest of an interrupted batch. It leaves the errors out: they are read
// again among the positions evaluated.
type Snapshot struct {
	Parts   map[Part][]int64 `json:"parts,omitempty"`
	BuiltIn []int64          `json:"builtIn,omitempty"`
	Failure string           `json:"failure,omitempty"`
}

// Snapshot copies the record, nil when it holds nothing.
func (r *Record) Snapshot() *Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.outcome) == 0 {
		return nil
	}
	s := &Snapshot{Parts: map[Part][]int64{}, Failure: r.failure}
	for id, p := range r.outcome {
		s.Parts[p] = append(s.Parts[p], id)
	}
	s.BuiltIn = slices.Sorted(maps.Keys(r.builtIn))
	return s
}

// Restore notes again what s holds; a nil s holds nothing.
func (r *Record) Restore(s *Snapshot) {
	if s == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for p, ids := range s.Parts {
		for _, id := range ids {
			r.fileLocked(id, p)
		}
	}
	for _, id := range s.BuiltIn {
		if r.builtIn == nil {
			r.builtIn = map[int64]struct{}{}
		}
		r.builtIn[id] = struct{}{}
	}
	r.failure = s.Failure
}

// Tally counts the record.
func (r *Record) Tally() Tally {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.counts
	t := Tally{
		Evaluated: c[PartEvaluated], BuiltInMET: len(r.builtIn), Errors: len(r.errors), Failed: c[PartFailed], NoMove: c[PartNoMove],
		Refused:      c[PartRefusedRange] + c[PartRefusedMixed] + c[PartRefusedOther],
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
	case PartBuiltInMET:
		ids = slices.AppendSeq(ids, maps.Keys(r.builtIn))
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
