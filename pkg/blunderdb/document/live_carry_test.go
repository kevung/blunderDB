package document

import (
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/capture"
)

const (
	carryBoard  = "-b----E-C---eE---c-e----B-"
	carryOther  = "-b----E-C---eE---c-d---aB-" // a checker of point 20 read on point 23
	carryShort  = "-b----D-C---eE---c-e----B-" // the stack of point 6 read a checker short
	carryCtxA   = "0:0:1:00:0:0:0:0:10"
	carryCtxB   = "0:0:1:00:0:0:0:5:10" // a match to 5: the defaults learned otherwise
	carrySHA256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// carryReleve is a Relevé of one page whose entries are given, each at
// its own place on the page, under defaults of context ctx.
func carryReleve(ctx string, confirmed bool, es ...Entry) *Releve {
	r := &Releve{Format: Format, Version: Version, Document: Source{Title: "x", SHA256: carrySHA256, Pages: 1,
		Defaults: &Defaults{Context: ctx, Confirmed: confirmed}}}
	for i, e := range es {
		e.Rank, e.Page = i+1, 1
		e.Rect = &Rect{X: 0.1, Y: 0.2 * float64(i), W: 0.1, H: 0.1}
		r.Entries = append(r.Entries, e)
	}
	return r
}

func carry(t *testing.T, final, former *Releve) Carried {
	t.Helper()
	if err := former.Validate(); err != nil {
		t.Fatalf("former: %v", err)
	}
	if err := final.Validate(); err != nil {
		t.Fatalf("final: %v", err)
	}
	c, err := CarryVerdicts(final, former)
	if err != nil {
		t.Fatal(err)
	}
	if err := final.Validate(); err != nil {
		t.Fatalf("carried: %v", err)
	}
	return c
}

// An entry only replayed, which the final reading reads otherwise and sure,
// keeps the final reading: never the provisional position under the final
// reading's certainty, importable with no verdict.
func TestCarryReplayedReadOtherwiseSure(t *testing.T) {
	doubt := capture.Doubt{Field: "point", Point: 6, Reason: "figure"}
	src := Entry{Position: carryBoard + ":" + carryCtxA, Checkers: ToVerify, Context: ContextRead, Verified: true}
	replayed := Entry{Position: carryBoard + ":" + carryCtxA, Checkers: ToVerify, Context: ContextRead,
		Doubts: []capture.Doubt{doubt}, Replayed: []ReplayMark{{From: 1, Values: []ReplayValue{{Field: "point", Point: 6, Value: "5"}}}}}
	former := carryReleve(carryCtxA, false, src, replayed)
	sure := Entry{Position: carryOther + ":" + carryCtxA, Checkers: Sure, Context: ContextRead}
	final := carryReleve(carryCtxA, false, src, sure)
	final.Entries[0].Verified = false
	c := carry(t, final, former)
	n := final.Entries[1]
	if n.Position != sure.Position || len(n.Replayed) != 0 || n.Verified || n.Sampled {
		t.Errorf("replayed entry carried as %+v", n)
	}
	if c.Entries != 1 || c.Reread != 1 {
		t.Errorf("carried %+v, want 1 verdict and 1 reread", c)
	}

	// The final reading keeps the doubt: the replay is laid on it again.
	final = carryReleve(carryCtxA, false, Entry{Position: src.Position, Checkers: ToVerify, Context: ContextRead},
		Entry{Position: carryShort + ":" + carryCtxA, Checkers: ToVerify, Context: ContextRead, Doubts: []capture.Doubt{doubt}})
	c = carry(t, final, former)
	n = final.Entries[1]
	if n.Position != replayed.Position || len(n.Replayed) != 1 || n.Checkers != ToVerify || final.Importable(n, true) {
		t.Errorf("replay laid again as %+v", n)
	}
	if c.Entries != 2 || c.Reread != 0 {
		t.Errorf("carried %+v, want 2 decisions", c)
	}
}

// A sampled entry the final reading reads otherwise loses its sample: no
// person looked at the position the final reading gives.
func TestCarrySampledReadOtherwise(t *testing.T) {
	former := carryReleve(carryCtxA, false, Entry{Position: carryBoard + ":" + carryCtxA, Checkers: ToVerify, Context: ContextRead, Sampled: true})
	final := carryReleve(carryCtxA, false, Entry{Position: carryOther + ":" + carryCtxA, Checkers: ToVerify, Context: ContextRead, Complete: true})
	c := carry(t, final, former)
	n := final.Entries[0]
	if n.Sampled || n.Position != carryOther+":"+carryCtxA || c.Reread != 1 || c.Entries != 0 {
		t.Errorf("sampled entry carried as %+v, %+v", n, c)
	}
}

// When the end of the reading learns other defaults, the entries decided
// under the former ones — verified, sampled, rejected — are carried into a
// valid Relevé: the rejection alone, the verdicts withdrawn.
func TestCarryDefaultsChanged(t *testing.T) {
	under := func(ctx string) Entry {
		return Entry{Position: carryBoard + ":" + ctx, Checkers: Sure, Context: ContextDefault}
	}
	v, s, rj := under(carryCtxA), under(carryCtxA), under(carryCtxA)
	v.Verified, s.Sampled, rj.Rejected = true, true, true
	former := carryReleve(carryCtxA, true, v, s, rj)
	final := carryReleve(carryCtxB, false, under(carryCtxB), under(carryCtxB), under(carryCtxB))
	c := carry(t, final, former)
	if !c.DefaultsChanged || c.Defaults || c.Entries != 1 || c.Reread != 2 {
		t.Errorf("carried %+v", c)
	}
	for i, n := range final.Entries {
		if n.Position != carryBoard+":"+carryCtxB || n.Verified || n.Sampled || n.Rejected != (i == 2) {
			t.Errorf("entry %d carried as %+v", n.Rank, n)
		}
	}
}

// A person's correction under defaults the end of the reading learns
// otherwise keeps the board they wrote, its context under the new
// defaults, to verify; where the final reading reads what they corrected,
// the correction and its verdict stand.
func TestCarryCorrectionDefaultsChanged(t *testing.T) {
	read := Entry{Position: carryOther + ":" + carryCtxA, Checkers: Sure, Context: ContextDefault}
	former := carryReleve(carryCtxA, true, read)
	if err := SetVerified(former, 1, true, carryBoard+":"+carryCtxA); err != nil {
		t.Fatal(err)
	}
	if e := former.Entries[0]; e.Corrected == nil || *e.Corrected != read.Position {
		t.Fatalf("the correction does not keep the reading it replaced: %+v", e)
	}
	final := carryReleve(carryCtxB, false, Entry{Position: carryOther + ":" + carryCtxB, Checkers: Sure, Context: ContextDefault})
	c := carry(t, final, former)
	n := final.Entries[0]
	if n.Position != carryBoard+":"+carryCtxB || n.Context != ContextDefault || n.Checkers != ToVerify || n.Verified || final.Importable(n, true) {
		t.Errorf("corrected entry carried as %+v", n)
	}
	if c.Reread != 1 || c.Entries != 0 {
		t.Errorf("carried %+v", c)
	}

	final = carryReleve(carryCtxA, false, read)
	c = carry(t, final, former)
	if n := final.Entries[0]; n.Position != carryBoard+":"+carryCtxA || !n.Verified || c.Entries != 1 || c.Reread != 0 {
		t.Errorf("correction of the same reading carried as %+v, %+v", n, c)
	}
}

// A carry that fails leaves the final Relevé as the reading gave it.
func TestCarryFailureKeepsFinal(t *testing.T) {
	former := carryReleve(carryCtxA, false, Entry{Position: carryBoard + ":" + carryCtxA, Checkers: ToVerify, Context: ContextRead, Verified: true})
	former.Document.SHA256 = strings.Repeat("f", 64)
	final := carryReleve(carryCtxA, false, Entry{Position: carryBoard + ":" + carryCtxA, Checkers: ToVerify, Context: ContextRead})
	want, _ := final.Encode()
	if _, err := CarryVerdicts(final, former); err == nil {
		t.Fatal("verdicts carried from another document")
	}
	if got, _ := final.Encode(); string(got) != string(want) {
		t.Error("a failed carry changed the final relevé")
	}
}
