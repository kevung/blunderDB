package transcription

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// TestTranscriptCanonicalHashMatchesImport holds the promise of the canonical
// hash across the two ways a match enters the library: a match imported from a
// file, then reopened as a transcription the way EditMatch does it (stored,
// rendered to .mat, parsed back) and finished, hashes canonically like the
// file. Otherwise a later import of the same match would add a second copy of a
// transcribed one instead of enriching it.
func TestTranscriptCanonicalHashMatchesImport(t *testing.T) {
	// One match in each of the three formats, so that a difference is the format's;
	// then BGF, a resignation, dropped cubes and another length.
	fixtures := []string{
		"charlot1-charlot2_7p_2025-11-08-2305.mat",
		"charlot1-charlot2_7p_2025-11-08-2305.sgf",
		"charlot1-charlot2_7p_2025-11-08-2305.xg",
		"TachiAI_V_player_Nov_2__2025__16_55.bgf",
		"gnubg_roll_then_resign_1p.mat",
		"gnubg_selfplay_drops_7p.mat",
		"2024-08-10-Aachen-1x11pt-1x7pt-2x7ptDoubleConsultation/main-intermediate/1-Intermediate-Round1-Unger-Kozoman-11pt.xg",
	}
	for _, rel := range fixtures {
		path := filepath.Join("..", "..", "..", "testdata", filepath.FromSlash(rel))
		t.Run(rel, func(t *testing.T) {
			t.Parallel()
			var g *ingest.MatchGraph
			var err error
			switch strings.ToLower(filepath.Ext(path)) {
			case ".xg":
				g, err = ingest.MapXG(path)
			case ".bgf":
				g, err = ingest.MapBGF(path)
			default:
				g, err = ingest.MapGnuBG(path)
			}
			if err != nil {
				t.Fatal(err)
			}
			want := g.Match.CanonicalHash

			ctx := context.Background()
			st := newStore(t)
			tx, err := st.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			res, err := ingest.WriteMatch(ctx, tx, "1", g, nil)
			if err != nil {
				_ = tx.Rollback()
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}

			m, games, moves, err := ingest.ReadMatchForMAT(ctx, st, "1", res.MatchID)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := transcript.FromMAT(ingest.RenderMAT(m, games, moves))
			if err != nil {
				t.Fatalf("FromMAT: %v", err)
			}
			_, got := MatchHashes(transcript.Build(doc))
			if got != want {
				t.Errorf("canonical hash: transcription %s, import %s", got, want)
			}
		})
	}
}
