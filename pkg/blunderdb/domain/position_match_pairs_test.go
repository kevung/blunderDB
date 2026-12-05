package domain

import (
	"strings"
	"testing"
)

// The five P1/P2 predicate pairs of position_match.go answer the same on
// mirror boards: each case is written once for P1, and its P2 twin is the
// board's Mirror() (point i to 25-i, colours and bearoffs swapped) asked
// with the upper-case filter. An off-by-one in a P2 point range, or a colour
// check copied without flipping, makes the two halves of a case disagree.

type pairCase struct {
	name   string
	board  Position
	filter string // the P1 filter; P2 is asked its upper-case form
	want   bool
}

func checkMirrorPairs(t *testing.T, cases []pairCase, p1, p2 func(*Position, string) bool) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := p1(&c.board, c.filter); got != c.want {
				t.Errorf("P1(%q) = %v, want %v", c.filter, got, c.want)
			}
			m := c.board.Mirror()
			if got := p2(&m, strings.ToUpper(c.filter)); got != c.want {
				t.Errorf("P2 on the mirror (%q) = %v, want %v", strings.ToUpper(c.filter), got, c.want)
			}
		})
	}
}

func off(n int) Position { return Position{Board: Board{Bearoff: [2]int{n, 0}}} }

func TestMatchesCheckerOffMirrorPairs(t *testing.T) {
	checkMirrorPairs(t, []pairCase{
		{"o> above threshold", off(5), "o>3", true},
		{"o> at threshold", off(3), "o>3", true},
		{"o> below threshold", off(2), "o>3", false},
		{"o< below threshold", off(2), "o<3", true},
		{"o< above threshold", off(4), "o<3", false},
		{"single value oX means oX,X", off(4), "o4", true},
		{"single value oX excludes neighbours", off(3), "o4", false},
		{"range o2,5 inside", off(3), "o2,5", true},
		{"range o2,5 outside", off(6), "o2,5", false},
		{"range reversed bounds o5,2 still works", off(3), "o5,2", true},
		{"malformed value", off(3), "o>x", false},
		{"unrelated prefix", off(3), "z>1", false},
	}, (*Position).MatchesPlayer1CheckerOff, (*Position).MatchesPlayer2CheckerOff)
}

// BackChecker: P1 points 19-24 Black; P2 points 1-6 White.
func TestMatchesBackCheckerMirrorPairs(t *testing.T) {
	checkMirrorPairs(t, []pairCase{
		{"one back checker at the edge of the zone (pt 19)", posPts(map[int]int{19: 1}), "k1", true},
		{"one back checker at the deep edge (pt 24)", posPts(map[int]int{24: 1}), "k1", true},
		{"checker just outside the zone (pt 18) does not count", posPts(map[int]int{18: 3}), "k1", false},
		{"multiple back checkers, range filter", posPts(map[int]int{20: 2, 23: 1}), "k2,3", true},
		{"back checkers outside range filter", posPts(map[int]int{20: 4}), "k1,2", false},
	}, (*Position).MatchesPlayer1BackChecker, (*Position).MatchesPlayer2BackChecker)
}

// CheckerInZone: P1 points 0-12 Black; P2 points 13-25 White.
func TestMatchesCheckerInZoneMirrorPairs(t *testing.T) {
	checkMirrorPairs(t, []pairCase{
		{"checker on the low edge of the zone (pt 0)", posPts(map[int]int{0: 1}), "z1", true},
		{"checker on the high edge of the zone (pt 12)", posPts(map[int]int{12: 1}), "z1", true},
		{"checker just outside the zone (pt 13) does not count", posPts(map[int]int{13: 5}), "z1", false},
		{"range filter matches", posPts(map[int]int{3: 2, 8: 1}), "z2,3", true},
	}, (*Position).MatchesPlayer1CheckerInZone, (*Position).MatchesPlayer2CheckerInZone)
}

// OutfieldBlot: points 7-18, a single checker, for either side.
func TestMatchesOutfieldBlotMirrorPairs(t *testing.T) {
	checkMirrorPairs(t, []pairCase{
		{"single blot at the low edge (pt 7)", posPts(map[int]int{7: 1}), "bo1,1", true},
		{"single blot at the high edge (pt 18)", posPts(map[int]int{18: 1}), "bo1,1", true},
		{"a made point (2 checkers) is not a blot", posPts(map[int]int{10: 2}), "bo1,1", false},
		{"blot just outside the outfield (pt 6) does not count", posPts(map[int]int{6: 1}), "bo1,1", false},
		{"two blots, range filter", posPts(map[int]int{9: 1, 14: 1}), "bo2,2", true},
	}, (*Position).MatchesPlayer1OutfieldBlot, (*Position).MatchesPlayer2OutfieldBlot)
}

// JanBlot: P1 points 1-6 Black; P2 points 19-24 White.
func TestMatchesJanBlotMirrorPairs(t *testing.T) {
	checkMirrorPairs(t, []pairCase{
		{"blot at the low edge (pt 1)", posPts(map[int]int{1: 1}), "bj1,1", true},
		{"blot at the high edge (pt 6)", posPts(map[int]int{6: 1}), "bj1,1", true},
		{"a made point is not a blot", posPts(map[int]int{3: 2}), "bj1,1", false},
		{"blot just outside the jan (pt 7) does not count", posPts(map[int]int{7: 1}), "bj1,1", false},
	}, (*Position).MatchesPlayer1JanBlot, (*Position).MatchesPlayer2JanBlot)
}
