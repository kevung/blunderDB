package ingest

import "testing"

// TestConvertGnuBGMoveToString tests the move notation converter.
func TestConvertGnuBGMoveToString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		move     [8]int
		player   int
		expected string
	}{
		{
			name:     "Simple move player 0",
			move:     [8]int{12, 7, 12, 9, -1, -1, -1, -1},
			player:   0,
			expected: "13/8 13/10",
		},
		{
			name:     "Simple move player 1",
			move:     [8]int{12, 7, 12, 9, -1, -1, -1, -1},
			player:   1,
			expected: "12/17 12/15",
		},
		{
			name:     "Bar entry player 0",
			move:     [8]int{24, 22, -1, -1, -1, -1, -1, -1},
			player:   0,
			expected: "bar/23",
		},
		{
			name:     "Bear off player 0",
			move:     [8]int{3, 25, -1, -1, -1, -1, -1, -1},
			player:   0,
			expected: "4/off",
		},
		{
			name:     "Cannot move",
			move:     [8]int{-1, -1, -1, -1, -1, -1, -1, -1},
			player:   0,
			expected: "Cannot Move",
		},
		{
			name:     "Bear off player 1",
			move:     [8]int{3, 25, -1, -1, -1, -1, -1, -1},
			player:   1,
			expected: "21/off",
		},
		{
			name:     "Bar entry player 1",
			move:     [8]int{24, 20, -1, -1, -1, -1, -1, -1},
			player:   1,
			expected: "bar/4",
		},
		{
			name:     "Double move from bar",
			move:     [8]int{24, 20, 20, 14, -1, -1, -1, -1},
			player:   0,
			expected: "bar/21 21/15",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := convertGnuBGMoveToString(tc.move, tc.player)
			if result != tc.expected {
				t.Errorf("Expected %q, got %q", tc.expected, result)
			}
		})
	}
}
