package batch

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// Every count of a record is the length of the list it opens, a position met
// twice counting once with its last outcome.
func TestRecordCountsWhatItLists(t *testing.T) {
	var r Record
	r.Note(5, Refused, analyst.ReasonRange)
	r.Note(5, Refused, analyst.ReasonRange)
	r.Note(4, Refused, "")
	r.Note(3, Refused, "")
	r.Note(2, Failed, "")
	r.Note(2, Evaluated, "")
	r.Note(1, Evaluated, "")
	r.Note(1, Evaluated, "")
	r.Note(7, Evaluated, "")
	r.NoteFailure(6, errors.New("disk"))
	r.Note(8, Evaluated, "")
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
		{PartErrors, tally.Errors, []int64{1}},
		{PartRefused, tally.Refused, []int64{3, 4, 5, 9}},
		{PartRefusedRange, tally.RefusedRange, []int64{5}},
		{PartRefusedMixed, tally.RefusedMixed, []int64{9}},
		{PartRefusedOther, tally.RefusedOther, []int64{3, 4}},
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

func TestRecordSnapshotRestores(t *testing.T) {
	var r Record
	r.Note(1, Evaluated, "")
	r.NoteBuiltInMET(1)
	r.Note(2, Refused, analyst.ReasonRange)
	r.NoteFailure(3, errors.New("locked"))
	raw, err := json.Marshal(r.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var s Snapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	var again Record
	again.Restore(&s)
	again.Note(4, Evaluated, "")
	want := Tally{Evaluated: 2, BuiltInMET: 1, Refused: 1, RefusedRange: 1, Failed: 1, FailedReason: "locked"}
	if got := again.Tally(); got != want {
		t.Errorf("Tally = %+v, want %+v", got, want)
	}
	var empty Record
	if empty.Snapshot() != nil {
		t.Error("an empty record has a snapshot")
	}
}
