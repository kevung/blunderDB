package document

import (
	"strconv"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/capture"
	"github.com/kevung/blunderdb/pkg/blunderdb/document/structure"
)

// Two shapes of the same aspect, far apart: a figure and another.
var (
	shapeSix   = "8:" + strings.Repeat("0f", 18)
	shapeSixNo = "8:" + strings.Repeat("0f", 16) + "0e0e" // two cells of 144 off: the same mark
	shapeEight = "8:" + strings.Repeat("f0", 18)
)

// familyReleve is a relevé whose four first open entries read the same
// position with one stack a checker short under a figure doubt: three over
// the same figure, one over another. It returns the ranks, the point and the
// position the stack's true height gives.
func familyReleve(t *testing.T) (*Releve, []int, int, string) {
	t.Helper()
	r := sansPips(t)
	var open []int
	for _, e := range r.Entries {
		if !r.Importable(e, false) && e.Position != "" {
			open = append(open, e.Rank)
		}
	}
	if len(open) < 5 {
		t.Skip("too few entries to verify in the fixture")
	}
	base := r.Entries[open[0]-1].Position
	x, ok := splitXGID(base)
	if !ok {
		t.Fatalf("position %q", base)
	}
	p := 0
	for i := 1; i <= 24; i++ {
		if height(x.board[i]) >= 2 {
			p = i
			break
		}
	}
	if p == 0 {
		t.Skip("no stack of two in the fixture's position")
	}
	x.board[p]--
	read := x.String()
	shapes := []string{shapeSix, shapeSixNo, shapeSix, shapeEight, shapeSix}
	for i, k := range open[:5] {
		e := &r.Entries[k-1]
		e.Position = read
		e.Verified, e.Sampled, e.Rejected, e.Complete = false, false, false, false
		e.Doubts = []capture.Doubt{{Field: "point", Point: p, Reason: structure.FigureReason, Shape: shapes[i]}}
	}
	return r, open[:5], p, strings.TrimPrefix(base, "XGID=")
}

func TestProposeReplayFigure(t *testing.T) {
	r, ranks, p, truth := familyReleve(t)
	// The fifth entry was verified as read: a person's verdict stands.
	r.Entries[ranks[4]-1].Verified = true
	rp, err := ProposeReplay(r, ranks[0], "XGID="+truth) // the interface's spelling
	if err != nil {
		t.Fatal(err)
	}
	if len(rp.Rules) != 1 || rp.Rules[0].Field != "point" || rp.Rules[0].Shape != shapeSix {
		t.Fatalf("rules %+v", rp.Rules)
	}
	if rp.Family != 3 || len(rp.Changes) != 2 {
		t.Fatalf("family %d, changes %+v; want 3 members, 2 changed (the other figure and the verified one left)", rp.Family, rp.Changes)
	}
	for i, c := range rp.Changes {
		if c.Rank != ranks[i+1] || c.To != truth || len(c.Fields) != 1 || c.Fields[0] != "point "+strconv.Itoa(p) {
			t.Errorf("change %+v, want rank %d to %s", c, ranks[i+1], truth)
		}
	}
	if err := ApplyReplay(r, rp.Changes); err != nil {
		t.Fatal(err)
	}
	for _, k := range ranks[1:3] {
		e := r.Entries[k-1]
		if e.Position != truth || e.Verified || e.Sampled || r.StateOf(e) == Sure || len(e.Doubts) != 1 {
			t.Errorf("replayed entry %d: %+v, state %s", k, e, r.StateOf(e))
		}
	}
	if r.Entries[ranks[3]-1].Position == truth {
		t.Error("another figure was replayed")
	}
	// Applied twice, the changes no longer find what they change.
	if err := ApplyReplay(r, rp.Changes); err == nil {
		t.Error("a stale replay was applied")
	}
	if err := ApplyReplay(r, InvertReplay(rp.Changes)); err != nil {
		t.Fatal(err)
	}
	if r.Entries[ranks[1]-1].Position == truth {
		t.Error("undo left the replay")
	}
}

func TestProposeReplayNoCause(t *testing.T) {
	r, ranks, _, truth := familyReleve(t)
	// The same correction without a kept mark: nothing is proposed.
	for _, k := range ranks {
		r.Entries[k-1].Doubts[0].Shape = ""
	}
	rp, err := ProposeReplay(r, ranks[0], truth)
	if err != nil || len(rp.Rules) != 0 || len(rp.Changes) != 0 {
		t.Fatalf("no mark: %+v, %v", rp, err)
	}
	// A correction of another point than the doubt's teaches nothing.
	r, ranks, p, _ := familyReleve(t)
	x, _ := splitXGID(r.Entries[ranks[0]-1].Position)
	for i := 1; i <= 24; i++ {
		if i != p && x.board[i] != '-' && height(x.board[i]) >= 2 {
			x.board[i]--
			break
		}
	}
	if rp, _ := ProposeReplay(r, ranks[0], x.String()); len(rp.Rules) != 0 {
		t.Fatalf("a correction beside the doubt made a rule: %+v", rp.Rules)
	}
}

func TestProposeReplayCube(t *testing.T) {
	r, ranks, _, _ := familyReleve(t)
	read := r.Entries[ranks[0]-1].Position
	x, _ := splitXGID(read)
	x.ctx[0], x.ctx[1] = "1", "1"
	owned := x.String()
	for _, k := range ranks {
		r.Entries[k-1].Context = ContextToVerify
		r.Entries[k-1].Doubts = []capture.Doubt{{Field: "cube", Reason: "a cube is drawn on the bottom side: its value is not read, no figure of the document's is found in it (printed light on dark, or smaller); the position says centred", Shape: shapeSix}}
	}
	// The same face drawn on the top side is another family.
	r.Entries[ranks[2]-1].Doubts[0].Reason = strings.Replace(r.Entries[ranks[2]-1].Doubts[0].Reason, "bottom", "top", 1)
	rp, err := ProposeReplay(r, ranks[0], owned)
	if err != nil {
		t.Fatal(err)
	}
	if len(rp.Rules) != 1 || rp.Rules[0].Value != "1:1" {
		t.Fatalf("rules %+v", rp.Rules)
	}
	if len(rp.Changes) != 3 || rp.Changes[0].Rank != ranks[1] || rp.Changes[1].Rank != ranks[3] || rp.Changes[2].Rank != ranks[4] || rp.Changes[0].To != owned {
		t.Fatalf("changes %+v", rp.Changes)
	}
	if err := ApplyReplay(r, rp.Changes); err != nil {
		t.Fatal(err)
	}
	if e := r.Entries[ranks[1]-1]; r.StateOf(e) == Sure || e.Context == ContextRead {
		t.Errorf("a replayed cube is certified: %+v", e)
	}
}

// unreadCubeFamily is familyReleve's entries under one cube doubt over the
// same face, the cube read centred; those of the given indexes keep no
// position, as a diagram the reader could not read as a legal one.
func unreadCubeFamily(t *testing.T, unread ...int) (*Releve, []int, string) {
	t.Helper()
	r, ranks, _, _ := familyReleve(t)
	x, _ := splitXGID(r.Entries[ranks[0]-1].Position)
	x.ctx[0], x.ctx[1] = "1", "1"
	owned := x.String()
	for _, k := range ranks {
		e := &r.Entries[k-1]
		e.Context = ContextToVerify
		e.Doubts = []capture.Doubt{{Field: "cube", Reason: "a cube is drawn on the bottom side: its value is not read", Shape: shapeSix}}
	}
	for _, i := range unread {
		e := &r.Entries[ranks[i]-1]
		e.Position, e.Checkers, e.Context = "", Uncertain, ContextUncertain
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	return r, ranks, owned
}

// A rule is about one field: it holds on an entry whose position was not
// read, as the corrected one or as a member, and such members count in the
// family. A member without position keeps the value beside it, still to
// verify.
func TestProposeReplayUnreadEntries(t *testing.T) {
	r, ranks, owned := unreadCubeFamily(t, 0, 2)
	rp, err := ProposeReplay(r, ranks[0], owned)
	if err != nil {
		t.Fatal(err)
	}
	if len(rp.Rules) != 1 || rp.Rules[0].Value != "1:1" {
		t.Fatalf("an unread corrected entry teaches nothing: rules %+v", rp.Rules)
	}
	if rp.Family != 4 || len(rp.Changes) != 4 || rp.Unread != 1 {
		t.Fatalf("family %d, unread %d, changes %+v; want the 4 others, 1 of them unread", rp.Family, rp.Unread, rp.Changes)
	}
	var blank ReplayChange
	for _, c := range rp.Changes {
		if c.Source != ranks[0] || len(c.Values) != 1 || c.Values[0].Value != "1:1" {
			t.Errorf("change %+v names no source or value", c)
		}
		if c.Rank == ranks[2] {
			blank = c
		}
	}
	if blank.From != "" || blank.To != "" || len(blank.Fields) != 1 || blank.Fields[0] != "cube" {
		t.Fatalf("unread member's change %+v", blank)
	}
	if err := ApplyReplay(r, rp.Changes); err != nil {
		t.Fatal(err)
	}
	e := r.Entries[ranks[2]-1]
	if e.Position != "" || r.StateOf(e) == Sure || len(e.Replayed) != 1 || e.Replayed[0].From != ranks[0] || e.Replayed[0].Values[0].Value != "1:1" {
		t.Fatalf("unread member after the replay: %+v", e)
	}
	if e := r.Entries[ranks[1]-1]; e.Position != owned || r.StateOf(e) == Sure || len(e.Replayed) != 1 {
		t.Fatalf("read member after the replay: %+v", e)
	}
	// Proposed again, the value laid beside the unread entry is not laid twice.
	if again, _ := ProposeReplay(r, ranks[0], owned); len(again.Changes) != 0 || again.Family != 4 {
		t.Fatalf("replayed twice: %+v", again)
	}
	if err := ApplyReplay(r, InvertReplay(rp.Changes)); err != nil {
		t.Fatal(err)
	}
	for _, k := range ranks[1:] {
		if e := r.Entries[k-1]; len(e.Replayed) != 0 {
			t.Errorf("undo left a mark on %d: %+v", k, e.Replayed)
		}
	}
	if r.Entries[ranks[1]-1].Position == owned {
		t.Error("undo left the replayed cube")
	}
}

// A member under a person's verdict is of the family, left as judged.
func TestProposeReplayCountsJudged(t *testing.T) {
	r, ranks, owned := unreadCubeFamily(t, 0)
	for _, k := range ranks[1:] {
		r.Entries[k-1].Verified = true
	}
	rp, err := ProposeReplay(r, ranks[0], owned)
	if err != nil {
		t.Fatal(err)
	}
	if len(rp.Rules) != 1 || len(rp.Changes) != 0 || rp.Family != 4 || rp.Judged != 4 {
		t.Fatalf("%+v; want a rule, 0 of 4, 4 judged", rp)
	}
}

// The sheet names why each field is in doubt and, until a verdict, the
// replays that changed an entry.
func TestSheetReasonsAndReplayed(t *testing.T) {
	r, ranks, owned := unreadCubeFamily(t, 0, 2)
	rp, err := ProposeReplay(r, ranks[0], owned)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyReplay(r, rp.Changes); err != nil {
		t.Fatal(err)
	}
	r.Entries[ranks[3]-1].Verified = true
	sheet := Sheet(r)
	e := sheet[ranks[2]-1]
	if len(e.Replayed) != 1 || e.Replayed[0].From != ranks[0] || !strings.Contains(e.Reasons["cube"], "value is not read") {
		t.Fatalf("sheet entry %+v", e)
	}
	if len(sheet[ranks[3]-1].Replayed) != 0 {
		t.Error("a judged entry still shows its replay")
	}
}
