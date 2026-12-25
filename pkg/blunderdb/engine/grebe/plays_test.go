// SPDX-License-Identifier: MIT

package grebe

import (
	"math/rand/v2"
	"testing"
)

// TestPlayValuesAreThoseOfTheRanking: the short way gives the very bits of the
// ranking, whatever the stakes, and asked in any order.
func TestPlayValuesAreThoseOfTheRanking(t *testing.T) {
	short, long := newTestEvaluator(t), newTestEvaluator(t)
	rng := rand.New(rand.NewPCG(3, 9))
	var out []float32
	for _, xgid := range []string{
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:9:10",
		"XGID=-b----E-C---eE---c-e----B-:0:0:-1:00:2:5:0:9:10",
		"XGID=-b----E-C---eE---c-e----B-:1:1:1:00:6:3:1:7:10",
		"XGID=-a-B--D-B---eE---d-e----B-:1:-1:1:00:0:0:0:0:10",
		"XGID=-a-a--E-C---eE---c-e----B-:0:0:1:00:0:0:3:0:10",
		"XGID=-A-B------------------b-c-:0:0:1:00:0:0:0:9:10",
	} {
		p, _ := mustPosition(t, xgid)
		for d1 := 1; d1 <= 6; d1++ {
			for d2 := d1; d2 <= 6; d2++ {
				want, err := long.CheckerAt(Instant, &p, d1, d2)
				if err != nil {
					t.Fatal(err)
				}
				rng.Shuffle(len(want), func(i, j int) { want[i], want[j] = want[j], want[i] })
				after := make([]Pips, len(want))
				for i := range want {
					after[i] = want[i].Board()
				}
				if out, err = short.PlayValues(&p, after, out); err != nil || len(out) != len(want) {
					t.Fatalf("%s, %d-%d: %d values for %d plays, %v", xgid, d1, d2, len(out), len(want), err)
				}
				for i := range want {
					if out[i] != want[i].CubefulEquity {
						t.Errorf("%s, %d-%d %v: %v, the ranking says %v", xgid, d1, d2, want[i].Moves, out[i], want[i].CubefulEquity)
					}
				}
			}
		}
	}
}
