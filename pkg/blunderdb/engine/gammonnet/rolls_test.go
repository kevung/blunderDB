// SPDX-License-Identifier: MIT

package gammonnet

import (
	"math"
	"testing"
)

// The 21 distinct rolls and their weights.
//
// The C header claims they "sum to exactly 1 — 6 * (1/36) + 15 * (2/36)", and
// that is true of the GROUPED expression. Summed one roll at a time, in roll
// order, they give 1.0000000000000002. Both are correct; they are different
// computations.
//
// The search accumulates `sum += weight * best` in ascending roll order, in
// float64: this test pins that order and type, and checks the total to a few
// ulps rather than an equality only one grouping satisfies.
func TestRollTableMatchesTheReference(t *testing.T) {
	rolls := buildRolls()
	if len(rolls) != 21 {
		t.Fatalf("%d rolls, want 21", len(rolls))
	}
	// Order: (1,1)(1,2)...(1,6)(2,2)...(2,6)(3,3)...(6,6).
	if rolls[0] != roll(1, 1, 1.0/36.0) || rolls[1] != roll(1, 2, 2.0/36.0) {
		t.Errorf("roll order starts %v %v", rolls[0], rolls[1])
	}
	if rolls[6] != roll(2, 2, 1.0/36.0) || rolls[20] != roll(6, 6, 1.0/36.0) {
		t.Errorf("roll order ends %v ... %v", rolls[6], rolls[20])
	}

	var sum float64
	for _, r := range rolls {
		sum += r.weight
	}
	if d := math.Abs(sum - 1); d > 4*math.Nextafter(1, 2)-4 {
		t.Errorf("weights sum to %v (off by %v)", sum, sum-1)
	}
	var doubles int
	for _, r := range rolls {
		if r.d1 == r.d2 {
			doubles++
		}
	}
	if doubles != 6 {
		t.Errorf("%d doubles, want 6", doubles)
	}
}

func roll(d1, d2 int8, w float64) diceRoll { return diceRoll{d1: d1, d2: d2, weight: w} }
