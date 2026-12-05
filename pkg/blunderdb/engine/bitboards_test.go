package engine

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// initialBoard returns the standard starting backgammon position.
// Black (0) moves from 24→1. White (1) moves from 1→24.
// Board indices 0=WhiteBar, 1..24=board points, 25=BlackBar.
func initialBoard() domain.Board {
	var b domain.Board
	// Black checkers
	b.Points[24] = domain.Point{Checkers: 2, Color: domain.Black}
	b.Points[13] = domain.Point{Checkers: 5, Color: domain.Black}
	b.Points[8] = domain.Point{Checkers: 3, Color: domain.Black}
	b.Points[6] = domain.Point{Checkers: 5, Color: domain.Black}
	// White checkers
	b.Points[1] = domain.Point{Checkers: 2, Color: domain.White}
	b.Points[12] = domain.Point{Checkers: 5, Color: domain.White}
	b.Points[17] = domain.Point{Checkers: 3, Color: domain.White}
	b.Points[19] = domain.Point{Checkers: 5, Color: domain.White}
	return b
}

// TestOccupancyMasks: occ marks every occupied point, pt only the made ones
// (two checkers or more), one mask per colour.
func TestOccupancyMasks(t *testing.T) {
	var blot, prime domain.Board
	blot.Points[10] = domain.Point{Checkers: 1, Color: domain.Black}
	for i := 11; i <= 15; i++ {
		prime.Points[i] = domain.Point{Checkers: 2, Color: domain.Black}
	}
	blackStart := uint32(1<<6 | 1<<8 | 1<<13 | 1<<24)
	whiteStart := uint32(1<<1 | 1<<12 | 1<<17 | 1<<19)
	const fivePrime = uint32(1<<11 | 1<<12 | 1<<13 | 1<<14 | 1<<15)
	for _, tc := range []struct {
		name                 string
		board                domain.Board
		occ1, occ2, pt1, pt2 uint32
	}{
		{"initial position", initialBoard(), blackStart, whiteStart, blackStart, whiteStart},
		{"a blot is not a point", blot, 1 << 10, 0, 0, 0},
		{"five-prime", prime, fivePrime, 0, fivePrime, 0},
	} {
		occ1, occ2, pt1, pt2 := OccupancyMasks(&tc.board)
		if occ1 != tc.occ1 || occ2 != tc.occ2 || pt1 != tc.pt1 || pt2 != tc.pt2 {
			t.Errorf("%s: occ 0x%08x/0x%08x pt 0x%08x/0x%08x, want occ 0x%08x/0x%08x pt 0x%08x/0x%08x",
				tc.name, occ1, occ2, pt1, pt2, tc.occ1, tc.occ2, tc.pt1, tc.pt2)
		}
	}
}

func TestCheckerStructureMasks_RoundTrip(t *testing.T) {
	// Build a filter with Black anchor on point 20 (2 checkers).
	filter := domain.Position{}
	filter.Board.Points[20] = domain.Point{Checkers: 2, Color: domain.Black}

	occ1Req, pt1Req, occ2Req, pt2Req, tight := CheckerStructureMasks(filter)

	if tight {
		t.Error("tight should be false for exactly-2 checkers")
	}

	// A board that satisfies the filter.
	var b domain.Board
	b.Points[20] = domain.Point{Checkers: 2, Color: domain.Black}
	b.Points[5] = domain.Point{Checkers: 2, Color: domain.White}

	if !MatchesCheckerStructure(&b, occ1Req, pt1Req, occ2Req, pt2Req) {
		t.Error("board satisfying the filter should match")
	}

	// A board that doesn't (Black blot on 20, not a point).
	var b2 domain.Board
	b2.Points[20] = domain.Point{Checkers: 1, Color: domain.Black}

	if MatchesCheckerStructure(&b2, occ1Req, pt1Req, occ2Req, pt2Req) {
		t.Error("board with blot should not match pt1Req")
	}
}

func TestCheckerStructureMasks_TightFlag(t *testing.T) {
	// Template with 3 Black checkers → tight should be true.
	filter := domain.Position{}
	filter.Board.Points[7] = domain.Point{Checkers: 3, Color: domain.Black}

	_, _, _, _, tight := CheckerStructureMasks(filter)
	if !tight {
		t.Error("tight should be true when template has >2 checkers on a point")
	}
}
