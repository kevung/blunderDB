//go:build measure

package ingest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// BenchmarkReEnrichIdenticalMatch measures a cross-format re-import of a
// match whose analyses are all already stored: the path where every merge is
// a no-op.
func BenchmarkReEnrichIdenticalMatch(b *testing.B) {
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(b.TempDir(), "bench.db"), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	write := func(g *MatchGraph) {
		tx, err := s.BeginTx(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := WriteMatch(ctx, tx, "", g, nil); err != nil {
			b.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
	xg, err := MapXG("../../../testdata/charlot1-charlot2_7p_2025-11-08-2305.xg")
	if err != nil {
		b.Fatal(err)
	}
	write(xg)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		g, err := MapGnuBG("../../../testdata/charlot1-charlot2_7p_2025-11-08-2305.sgf")
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		write(g)
	}
}

// What a re-imported file costs before and after: decoding it to find its
// fingerprint, against its digest (the whole cost of a file the journal knows).
func BenchmarkReimportDecode(b *testing.B) {
	p := filepath.Join("..", "..", "..", "testdata", "HsbtMarseille_main_ronde4_LamourDeCaslouGildas_UngerKevin_7p.xg")
	for i := 0; i < b.N; i++ {
		if _, _, err := mapFile(p); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReimportDigest(b *testing.B) {
	p := filepath.Join("..", "..", "..", "testdata", "HsbtMarseille_main_ronde4_LamourDeCaslouGildas_UngerKevin_7p.xg")
	for i := 0; i < b.N; i++ {
		if _, _, err := digestFile(p); err != nil {
			b.Fatal(err)
		}
	}
}
