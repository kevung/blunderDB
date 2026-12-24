// SPDX-License-Identifier: MIT

package grebe

import "github.com/kevung/blunderdb/pkg/blunderdb/engine"

// maxAway is the match equity table's horizon, in points to go: gammonNet's.
// Kazaross-XG2 stops at 25 points; past it engine.GnuBGGetME answers with the
// Zadeh model, for both engines alike.
const maxAway = engine.MaxScore

// metTable is Kazaross-XG2, extended, in the reference's float32 form. pre is read before
// the Crawford game and for the Crawford game itself; post[a] is the chance of
// a trailer a points away once the leader is one point away and the Crawford
// game is over.
type metTable struct {
	pre  [maxAway + 1][maxAway + 1]float32
	post [maxAway + 1]float32
}

// met is read out of blunderDB's own table, the same published one, so that
// the two engines cannot drift apart on it.
var met = func() (t metTable) {
	const length = maxAway + 1
	after := func(away0, away1, winner int, crawford bool) float32 {
		return float32(engine.GnuBGGetME(length-away0, length-away1, length, 0, 1, winner, crawford))
	}
	for i := 1; i <= maxAway; i++ {
		for j := 1; j <= maxAway; j++ {
			switch {
			case i == 1 && j == 1:
				t.pre[i][j] = 0.5
			case j == 1:
				t.pre[i][j] = after(i, 2, 1, false)
			default:
				t.pre[i][j] = after(i+1, j, 0, false)
			}
		}
		t.post[i] = after(i+1, 1, 0, false)
	}
	return t
}()

// matchScore is a score from one side's view, in points to go.
type matchScore struct {
	my, opp  int
	crawford bool
}

func (s matchScore) flip() matchScore {
	s.my, s.opp = s.opp, s.my
	return s
}

// oneAway reports whether the games after this one are post-Crawford: true in
// the Crawford game as well as after it.
func (s matchScore) oneAway() bool { return s.my == 1 || s.opp == 1 }

// after is the match-winning chance once points are won (positive) or lost.
func (s matchScore) after(points int) float32 {
	my, opp := s.my, s.opp
	if points > 0 {
		if my -= points; my <= 0 {
			return 1
		}
	} else if opp += points; opp <= 0 {
		return 0
	}
	if s.oneAway() {
		if opp == 1 {
			return met.post[my]
		}
		if my == 1 {
			return 1 - met.post[opp]
		}
	}
	return met.pre[my][opp]
}

// anchors are the chances after losing and winning the cube as it stands: −1
// and +1 of the normalised equity scale.
func (s matchScore) anchors(cube int) (lo, hi float32) {
	return s.after(-cube), s.after(cube)
}

// apart reports whether the anchors are far enough from each other for a float32
// chance to be told on the scale they fix: not when one side is some 34 points
// ahead, where the match is as good as over.
func (s matchScore) apart(cube int) bool {
	lo, hi := s.anchors(cube)
	return hi-lo >= 1e-4
}

// normalised maps a match-winning chance onto the scale the anchors fix, which
// are apart.
func normalised(mwc, lo, hi float32) float32 {
	return float32((mwc-lo)/(hi-lo)*2) - 1
}
