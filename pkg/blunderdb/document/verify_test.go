package document

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func copyDir(t *testing.T, src string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), filepath.Base(src))
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func TestSheetAndDiagramImage(t *testing.T) {
	r := sansPips(t)
	sheet := Sheet(r)
	if len(sheet) != len(r.Entries) {
		t.Fatalf("sheet has %d entries, relevé %d", len(sheet), len(r.Entries))
	}
	s := Summarize(r)
	counts := map[State]int{}
	for _, e := range sheet {
		counts[e.State]++
		if e.State != Sure && len(e.Fields) == 0 {
			t.Errorf("rank %d %s names no field to compare", e.Rank, e.State)
		}
	}
	if counts[Sure] != s.Sure || counts[ToVerify] != s.ToVerify || counts[Uncertain] != s.Uncertain {
		t.Errorf("sheet counts %v, summary %d/%d/%d", counts, s.Sure, s.ToVerify, s.Uncertain)
	}
	e := sheet[0]
	if e.Rect == nil {
		t.Fatal("no rect on the first entry")
	}
	data, err := DiagramImage(context.Background(), "testdata/sans-pips", e.Page, *e.Rect, 300)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if w := img.Bounds().Dx(); w == 0 || w > 300 {
		t.Errorf("thumbnail %d pixels wide, want 1..300", w)
	}
	if _, err := DiagramImage(context.Background(), "testdata/sans-pips", 999, *e.Rect, 300); !errors.Is(err, ErrInvalid) {
		t.Errorf("page out of range: %v, want ErrInvalid", err)
	}
}

func TestDiagramImageBoardFont(t *testing.T) {
	_, err := DiagramImage(context.Background(), "testdata/xg-diagrammes.pdf", 1, Rect{X: 0.1, Y: 0.1, W: 0.5, H: 0.3}, 300)
	if !errors.Is(err, ErrNoPageImage) {
		t.Errorf("a page drawn with a board font: %v, want ErrNoPageImage", err)
	}
}

func TestSetVerified(t *testing.T) {
	r := sansPips(t)
	rank := 0
	for _, e := range r.Entries {
		if !r.Importable(e, false) && e.Position != "" {
			rank = e.Rank
			break
		}
	}
	if rank == 0 {
		t.Skip("no entry to verify in the fixture")
	}
	if err := SetVerified(r, rank, true, ""); err != nil {
		t.Fatal(err)
	}
	if e := r.Entries[rank-1]; !e.Verified || !r.Importable(e, false) {
		t.Fatalf("rank %d not importable once verified", rank)
	}
	if err := SetVerified(r, rank, false, ""); err != nil || r.Entries[rank-1].Verified {
		t.Fatalf("unverify: %v", err)
	}
	// A correction of the context leaves the defaults: the entry keeps its own.
	corrected := "XGID=-b----E-C---eE---c-e----B-:1:1:1:52:0:0:0:5:10"
	if err := SetVerified(r, rank, true, corrected); err != nil {
		t.Fatal(err)
	}
	e := r.Entries[rank-1]
	if e.Position != corrected[len("XGID="):] || !e.Verified {
		t.Fatalf("correction not written: %+v", e)
	}
	before := r.Entries[rank-1]
	if err := SetVerified(r, rank, true, "XGID=nonsense"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a malformed correction: %v, want ErrInvalid", err)
	}
	if r.Entries[rank-1].Position != before.Position {
		t.Error("a refused correction changed the entry")
	}
	if err := SetVerified(r, 10_000, true, ""); !errors.Is(err, ErrNoEntry) {
		t.Errorf("unknown rank: %v", err)
	}
}

func TestSidecar(t *testing.T) {
	dir := copyDir(t, "testdata/sans-pips")
	r, err := AnalyzeFile(dir, AnalyzeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := LoadSidecar(dir); err != nil || got != nil {
		t.Fatalf("no sidecar yet: %v %v", got, err)
	}
	if err := SetVerified(r, 1, true, ""); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(SidecarPath(dir), r); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSidecar(dir)
	if err != nil || got == nil || !got.Entries[0].Verified {
		t.Fatalf("sidecar not read back: %v %v", got, err)
	}
	if SourceOf(SidecarPath(dir)) != filepath.Clean(dir) {
		t.Errorf("SourceOf(%s) = %q", SidecarPath(dir), SourceOf(SidecarPath(dir)))
	}
	// Another version of the document is read anew.
	if err := os.WriteFile(filepath.Join(dir, "p001.png"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadSidecar(dir); err != nil || got != nil {
		t.Errorf("a sidecar of another version: %v %v, want none", got, err)
	}
}

func TestSetVerdicts(t *testing.T) {
	r := sansPips(t)
	var open []int
	for _, e := range r.Entries {
		if !r.Importable(e, false) && e.Position != "" {
			open = append(open, e.Rank)
		}
	}
	if len(open) < 3 {
		t.Skip("too few entries to verify in the fixture")
	}
	a, b, c := open[0], open[1], open[2]
	before := slices.Clone(r.Entries)
	// One rank unknown: nothing of the batch is written.
	if err := SetVerdicts(r, []EntryVerdict{{Rank: a, Verdict: VerdictSampled}, {Rank: 10_000, Verdict: VerdictVerified}}); !errors.Is(err, ErrNoEntry) {
		t.Fatalf("unknown rank in a batch: %v", err)
	}
	if !slices.EqualFunc(before, r.Entries, func(x, y Entry) bool { return x.Sampled == y.Sampled && x.Verified == y.Verified }) {
		t.Fatal("a refused batch changed the relevé")
	}
	if err := SetVerdicts(r, []EntryVerdict{{Rank: a, Verdict: VerdictSampled}, {Rank: b, Verdict: VerdictRejected}, {Rank: c, Verdict: VerdictVerified}}); err != nil {
		t.Fatal(err)
	}
	ea, eb := r.Entries[a-1], r.Entries[b-1]
	if !r.Importable(ea, false) || ea.Verified || !ea.Sampled {
		t.Errorf("sampled entry: %+v", ea)
	}
	if r.Importable(eb, true) || slices.Contains(Unverified(r, false), b) || r.FallbackCertified(eb, true) {
		t.Errorf("rejected entry importable or listed as unverified: %+v", eb)
	}
	s := Summarize(r)
	if s.Sampled != 1 || s.Rejected != 1 || s.Verified != 1 {
		t.Errorf("summary sampled %d rejected %d verified %d, want 1 1 1", s.Sampled, s.Rejected, s.Verified)
	}
	for _, it := range Review(r, ImportOptions{}).Items {
		if it.Rank == b {
			t.Error("a rejected entry is listed for review")
		}
	}
	if err := SetVerdicts(r, []EntryVerdict{{Rank: a, Verdict: VerdictRejected, Position: "XGID=-b----E-C---eE---c-e----B-:0:0:1:52:0:0:0:5:10"}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a correction on a rejected entry: %v, want ErrInvalid", err)
	}
	if err := SetVerdicts(r, []EntryVerdict{{Rank: a, Verdict: "maybe"}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown verdict: %v, want ErrInvalid", err)
	}
	// Withdrawn, the verdicts leave nothing in the file.
	if err := SetVerdicts(r, []EntryVerdict{{Rank: a}, {Rank: b}, {Rank: c}}); err != nil {
		t.Fatal(err)
	}
	data, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`"sampled"`)) || bytes.Contains(data, []byte(`"rejected"`)) {
		t.Error("an entry with no such verdict writes the field: older readers would refuse the relevé")
	}
}

func TestDecodeVerdicts(t *testing.T) {
	r := sansPips(t)
	data, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	old, err := Decode(data)
	if err != nil {
		t.Fatalf("a relevé without the new verdicts: %v", err)
	}
	for _, e := range old.Entries {
		if e.Sampled || e.Rejected {
			t.Fatalf("rank %d read with a verdict it does not carry", e.Rank)
		}
	}
	both := bytes.Replace(data, []byte(`"verified": false`), []byte(`"verified": true, "rejected": true`), 1)
	if bytes.Equal(both, data) {
		t.Skip("no unverified entry in the encoding")
	}
	if _, err := Decode(both); !errors.Is(err, ErrInvalid) {
		t.Errorf("verified and rejected at once: %v, want ErrInvalid", err)
	}
}
