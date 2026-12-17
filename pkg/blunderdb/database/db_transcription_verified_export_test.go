package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// The verified bit of a finished transcription stays in the library it was
// finished in: an export carries the match and its moves, never the bits
// (ADR-0007, ADR-0126 rule 5).
func TestExportLeavesTheVerifiedBitBehind(t *testing.T) {
	isolateIdentity(t)
	src := NewDatabase()
	if err := src.SetupDatabase(filepath.Join(t.TempDir(), "src.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	st, err := src.CreateTranscription(transcript.Header{MatchLength: 7, Player1: "Alice", Player2: "Bob"})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range [][2]int{{6, 3}, {5, 4}} {
		for _, g := range []transcript.Gesture{
			{Kind: transcript.GestureEnterDie, Die: d[0]},
			{Kind: transcript.GestureEnterDie, Die: d[1]},
			{Kind: transcript.GestureSelectCandidate},
			{Kind: transcript.GestureValidate},
		} {
			if st, err = src.ApplyTranscriptionGesture(st.ID, g); err != nil {
				t.Fatal(err)
			}
		}
	}
	res, err := src.FinishTranscription(st.ID)
	if err != nil {
		t.Fatal(err)
	}
	var bits int
	if err := src.db.QueryRow(`SELECT COUNT(*) FROM move_verification`).Scan(&bits); err != nil || bits != 2 {
		t.Fatalf("source bits = %d, %v; want one per move", bits, err)
	}
	ids, err := src.GetPositionIDsByMatch(res.MatchID)
	if err != nil {
		t.Fatal(err)
	}
	path := exportTo(t, src, filepath.Join(t.TempDir(), "out.db"), ExportOptions{
		PositionIDs: ids, IncludeMatches: true, MatchIDs: []int64{res.MatchID},
	})
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var moves int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM move`).Scan(&moves); err != nil || moves != 2 {
		t.Fatalf("exported moves = %d, %v; want 2", moves, err)
	}
	if err := raw.QueryRow(`SELECT COUNT(*) FROM move_verification`).Scan(&bits); err == nil && bits != 0 {
		t.Errorf("exported bits = %d; want none", bits)
	}
}
