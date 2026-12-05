package database

import (
	"slices"
	"testing"
)

// TestImplicitBearoffConversion: XG encodes a bear-off as any destination
// below 1 from the home board (-1 implicit, -2 explicit, or the raw
// from-minus-die); each reads as "off". The same destination from outside the
// home board is invalid data, not a bear-off.
func TestImplicitBearoffConversion(t *testing.T) {
	t.Parallel()
	db := &Database{}
	cases := []struct {
		move [8]int32
		want []string // accepted renderings: sub-move order may vary
	}{
		{[8]int32{4, -1, -1, -1, -1, -1, -1, -1}, []string{"4/off"}},
		{[8]int32{5, -2, -1, -1, -1, -1, -1, -1}, []string{"5/off"}},
		{[8]int32{5, 2, 5, -1, -1, -1, -1, -1}, []string{"5/off 5/2", "5/2 5/off"}},
		{[8]int32{13, 8, -1, -1, -1, -1, -1, -1}, []string{"13/8"}},
		{[8]int32{13, -1, -1, -1, -1, -1, -1, -1}, []string{"Cannot Move"}},
		{[8]int32{1, 0, -1, -1, -1, -1, -1, -1}, []string{"1/off"}},
		{[8]int32{2, -3, -1, -1, -1, -1, -1, -1}, []string{"2/off"}},
		{[8]int32{4, -1, 3, -2, -1, -1, -1, -1}, []string{"4/off 3/off", "3/off 4/off"}},
		{[8]int32{4, -1, 3, -1, -1, -1, -1, -1}, []string{"4/off 3/off", "3/off 4/off"}},
	}
	for _, c := range cases {
		if got := db.convertXGMoveToString(c.move, 1); !slices.Contains(c.want, got) {
			t.Errorf("%v: got %q, want one of %q", c.move, got, c.want)
		}
	}
}
