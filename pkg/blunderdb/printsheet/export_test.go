package printsheet

import "testing"

// The pure Go PDF prototype is compared on the fixtures of the e2e suite.
func FixtureMatch(t *testing.T) *MatchSheet { return fixtureMatch(t) }

func FixtureList(t *testing.T, n int, long map[int]int, codes bool) *PositionList {
	l := fixtureList(t, n, long)
	if codes {
		l.Codes = fixtureCodes(t, l)
	}
	return l
}
