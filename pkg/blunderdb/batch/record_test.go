package batch

import (
	"errors"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// Every count of a record is the length of the list it opens, a position met
// twice counting once with its last outcome.
func TestRecordCountsWhatItLists(t *testing.T) {
	var r Record
	r.Note(5, Refused, analyst.ReasonBeaver)
	r.Note(5, Refused, analyst.ReasonBeaver)
	r.Note(4, Refused, "")
	r.Note(3, Refused, analyst.ReasonTable)
	r.Note(2, Failed, "")
	r.Note(2, Evaluated, "")
	r.Note(1, Evaluated, "")
	r.Note(1, Evaluated, "")
	r.NoteRecourse(1)
	r.NoteRecourse(7)
	r.Note(7, Evaluated, "")
	r.NoteFailure(6, errors.New("disk"))
	r.NoteRecourse(8)
	r.Note(9, Refused, analyst.ReasonMixed)
	r.SetErrors([]int64{1, 8})
	r.Forget([]int64{8, 99})
	tally := r.Tally()
	for _, tc := range []struct {
		part Part
		n    int
		want []int64
	}{
		{PartEvaluated, tally.Evaluated, []int64{1, 2, 7}},
		{PartRecourse, tally.Recourse, []int64{1}},
		{PartErrors, tally.Errors, []int64{1}},
		{PartRefused, tally.Refused, []int64{3, 4, 5, 9}},
		{PartRefusedBeaver, tally.RefusedBeaver, []int64{5}},
		{PartRefusedTable, tally.RefusedTable, []int64{3}},
		{PartRefusedRange, tally.RefusedRange, []int64{}},
		{PartRefusedMixed, tally.RefusedMixed, []int64{9}},
		{PartRefusedOther, tally.RefusedOther, []int64{4}},
		{PartFailed, tally.Failed, []int64{6}},
	} {
		if got := r.IDs(tc.part); !slices.Equal(got, tc.want) || tc.n != len(got) {
			t.Errorf("%s: lists %v and counts %d, want %v", tc.part, got, tc.n, tc.want)
		}
	}
	if tally.FailedReason != "disk" {
		t.Errorf("last failure %q, want its reason", tally.FailedReason)
	}
	if r.Note(6, Evaluated, ""); r.Tally().FailedReason != "" {
		t.Error("a reason stays with no failure left")
	}
}
