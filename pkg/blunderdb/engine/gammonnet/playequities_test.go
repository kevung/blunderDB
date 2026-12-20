package gammonnet

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// The decoder of a video asks PlayEquities what the rest of the application asks
// RankAllPlaysWithMET: the two must say the same.
func TestPlayEquities_AreThoseOfTheRanking(t *testing.T) {
	for _, dice := range [][2]int{{3, 1}, {6, 5}, {2, 2}} {
		for _, score := range [][2]int{{9, 9}, {2, 5}, {-1, -1}} {
			pos := domain.InitializePosition()
			pos.Dice, pos.Score, pos.DecisionType = dice, score, domain.CheckerAction
			want, err := RankAllPlaysWithMET(nil, pos, nil)
			if err != nil {
				t.Fatal(err)
			}
			got, err := PlayEquities(nil, &pos, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(want) || len(got) == 0 {
				t.Fatalf("%v at %v: %d plays, the ranking has %d", dice, score, len(got), len(want))
			}
			for i := range got {
				if got[i].Equity != want[i].Equity {
					t.Errorf("%v at %v, play %s: %v, the ranking says %v", dice, score, want[i].Move, got[i].Equity, want[i].Equity)
				}
			}
		}
	}
}
