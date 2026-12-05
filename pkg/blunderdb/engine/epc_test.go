package engine

import (
	"math"
	"testing"
)

func TestComputeEPC(t *testing.T) {
	tests := []struct {
		name        string
		board       [6]int
		expectedEPC float64
		tolerance   float64
	}{
		{
			// Full jan (2 on each point) plus one extra on 4, 5 and 6: 15 checkers.
			name:        "full jan closed with extra checkers on 4,5,6",
			board:       [6]int{2, 2, 2, 3, 3, 3},
			expectedEPC: 66.47,
			tolerance:   0.1,
		},
		{
			// Full jan closed and 3 checkers off = 12 checkers on points 1-6
			// 2 on each point
			name:        "full jan closed 3 checkers off",
			board:       [6]int{2, 2, 2, 2, 2, 2},
			expectedEPC: 51.94,
			tolerance:   0.1,
		},
		{
			// 6 checkers on point 1
			name:        "6 checkers on point 1",
			board:       [6]int{6, 0, 0, 0, 0, 0},
			expectedEPC: 22.00,
			tolerance:   0.1,
		},
		{
			// Checkers on 4, 5, 6 (12 checkers off)
			// 1 checker on each of points 4, 5, 6 = 3 checkers
			name:        "checkers on 4, 5, 6",
			board:       [6]int{0, 0, 0, 1, 1, 1},
			expectedEPC: 20.31,
			tolerance:   0.1,
		},
		{
			name:        "no checkers left",
			board:       [6]int{},
			expectedEPC: 0,
			tolerance:   0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := ComputeEPC(test.board)
			if err != nil {
				t.Fatalf("ComputeEPC failed: %v", err)
			}
			if math.Abs(result.EPC-test.expectedEPC) > test.tolerance {
				t.Errorf("EPC = %.2f, expected %.2f (tolerance %.2f)", result.EPC, test.expectedEPC, test.tolerance)
			}
		})
	}
}
