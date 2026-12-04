package document

import (
	"errors"
	"strings"
	"testing"
)

func TestPatchPosition(t *testing.T) {
	const start = "XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10"
	got, err := PatchPosition(start, ContextPatch{Dice: "63", Cube: "1:-1", Turn: "-1", Score: "2:0:0:5"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "-b----E-C---eE---c-e----B-:1:-1:-1:63:2:0:0:5:10"; got != want {
		t.Errorf("patched %q, want %q", got, want)
	}
	// A field left empty keeps the entry's own reading.
	if got, _ := PatchPosition(start, ContextPatch{Dice: "52"}); !strings.HasSuffix(got, ":0:0:1:52:0:0:0:0:10") {
		t.Errorf("dice only: %q", got)
	}
	for _, bad := range []ContextPatch{{Dice: "73"}, {Score: "2:0"}, {Cube: "1"}} {
		if _, err := PatchPosition(start, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v accepted: %v", bad, err)
		}
	}
}

func TestSetContext(t *testing.T) {
	r := sansPips(t)
	var open []int
	for _, e := range r.Entries {
		if e.Position != "" && !e.Verified && !e.Sampled && !e.Rejected {
			open = append(open, e.Rank)
		}
	}
	if len(open) < 3 {
		t.Skip("too few entries in the fixture")
	}
	a, b, c := open[0], open[1], open[2]
	if err := SetVerdicts(r, []EntryVerdict{{Rank: c, Verdict: VerdictRejected}}); err != nil {
		t.Fatal(err)
	}
	// A range corrects the reading of what is not judged, and leaves it to verify.
	changed, err := SetContext(r, []int{a, b, c}, ContextPatch{Score: "2:0:0:5"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 2 || changed[0] != a || changed[1] != b {
		t.Errorf("changed %v, want [%d %d]", changed, a, b)
	}
	for _, k := range []int{a, b} {
		e := r.Entries[k-1]
		if e.Verified || !strings.Contains(e.Position, ":2:0:0:5:") {
			t.Errorf("rank %d: %+v", k, e)
		}
	}
	if r.Entries[c-1].Position != "" && strings.Contains(r.Entries[c-1].Position, ":2:0:0:5:") {
		t.Error("a rejected entry was patched")
	}
	// Applied and validated: each entry is verified with its patched position.
	if _, err := SetContext(r, []int{a}, ContextPatch{Dice: "63"}, true); err != nil {
		t.Fatal(err)
	}
	if e := r.Entries[a-1]; !e.Verified || !strings.Contains(e.Position, ":63:") {
		t.Errorf("verified patch: %+v", e)
	}
	if _, err := SetContext(r, []int{10_000}, ContextPatch{Dice: "63"}, false); !errors.Is(err, ErrNoEntry) {
		t.Errorf("unknown rank: %v", err)
	}
	if got := RanksOnPages(r, r.Entries[0].Page, r.Entries[0].Page); len(got) == 0 || got[0] != r.Entries[0].Rank {
		t.Errorf("ranks on the first page: %v", got)
	}
}
