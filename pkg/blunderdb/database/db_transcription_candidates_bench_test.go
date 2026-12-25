package database

import (
	"context"
	"fmt"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

// BenchmarkRankTranscribedPlays is what a typed roll costs before its plays show.
func BenchmarkRankTranscribedPlays(b *testing.B) {
	rank := func(ctx context.Context, pos domain.Position, ply int) ([]domain.CheckerMove, error) {
		return rankTranscribedPlays(ctx, pos, nil, ply)
	}
	for _, xgid := range []string{
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:31:0:0:0:7:10",
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:11:0:0:0:7:10",
		"XGID=-a-BaBBBA---bB---bbbbaA-A-:0:0:1:22:0:0:0:7:10",
	} {
		pos, err := domain.DecodePositionID(xgid)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("%d plays", len(domain.LegalMoves(&pos))), func(b *testing.B) {
			for b.Loop() {
				if got := transcription.RankCandidates(context.Background(), pos, 0, rank); got.Unranked {
					b.Fatal("unranked")
				}
			}
		})
	}
}
