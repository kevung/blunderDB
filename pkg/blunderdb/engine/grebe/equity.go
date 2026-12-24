// SPDX-License-Identifier: MIT

package grebe

// The cubeful value of one probability vector, by Janowski's interpolation
// between a dead and a live cube. Ported from HedgeHog's cubeful_equity.c,
// cube_decision.c and equity.h and from Grebe's match_cube.hpp, whose match
// take point corrects HedgeHog's.

// Probs are the five cumulative chances of one side: win, win a gammon, win a
// backgammon, lose a gammon, lose a backgammon. A gammon includes backgammons.
type Probs [5]float32

const (
	win = iota
	winGammon
	winBackgammon
	loseGammon
	loseBackgammon
)

func (p *Probs) flip() Probs {
	return Probs{1 - p[win], p[loseGammon], p[loseBackgammon], p[winGammon], p[winBackgammon]}
}

// ownership is the cube seen by the side whose value is computed.
type ownership uint8

const (
	centred ownership = iota
	ours
	theirs
)

// nobody owns a centred cube; the other owners are the sides themselves.
const nobody = -1

func ownershipFor(owner, side int) ownership {
	switch owner {
	case nobody:
		return centred
	case side:
		return ours
	}
	return theirs
}

// turned is the same cube seen by the other side.
func (o ownership) turned() ownership {
	switch o {
	case ours:
		return theirs
	case theirs:
		return ours
	}
	return centred
}

const epsilon = 0.001

// sane clamps the vector into a genuine nested distribution.
func (p *Probs) sane() Probs {
	s := *p
	s[win] = min(max(s[win], 0), 1)
	loss := 1 - s[win]
	s[winGammon] = min(max(s[winGammon], 0), s[win])
	s[winBackgammon] = min(max(s[winBackgammon], 0), s[winGammon])
	s[loseGammon] = min(max(s[loseGammon], 0), loss)
	s[loseBackgammon] = min(max(s[loseBackgammon], 0), s[loseGammon])
	return s
}

// cubeless is the money equity of the vector.
func (p *Probs) cubeless() float32 {
	return (float32(2*p[win]) - 1) + (p[winGammon] - p[loseGammon]) + (p[winBackgammon] - p[loseBackgammon])
}

// moneyValue is the cubeful money equity per unit of cube. x is the cube's
// efficiency. Under Jacoby a centred cube wins and loses single games only.
func moneyValue(p *Probs, x float32, own ownership, jacoby bool) float32 {
	s := p.sane()
	q := s[win]
	dead := float32(2*q) + s[winGammon] + s[winBackgammon] - 1 - s[loseGammon] - s[loseBackgammon]
	w, l := float32(1), float32(1)
	if q >= epsilon {
		w = (q + s[winGammon] + s[winBackgammon]) / q
	}
	if loss := 1 - q; loss >= epsilon {
		l = (loss + s[loseGammon] + s[loseBackgammon]) / loss
	}
	take := (l - 0.5) / (w + l + 0.5)
	cash := 1 - (w-0.5)/(l+w+0.5)

	var live float32
	switch own {
	case ours:
		if q <= cash {
			live = -l
			if cash >= epsilon {
				live = -l + q*(l+1)/cash
			}
		} else {
			live = aboveCash(q, cash, w)
		}
	case theirs:
		if q <= take {
			live = belowTake(q, take, l)
		} else if denom := 1 - take; denom < epsilon {
			live = w
		} else {
			live = -1 + (q-take)*(w+1)/denom
		}
	default:
		if jacoby {
			dead = float32(2*q) - 1
		}
		switch {
		case q <= take:
			live = -1
			if !jacoby {
				live = belowTake(q, take, l)
			}
		case q >= cash:
			live = 1
			if !jacoby {
				live = aboveCash(q, cash, w)
			}
		case cash-take < epsilon:
			live = 0
		default:
			live = -1 + (q-take)*2/(cash-take)
		}
	}
	return float32(dead*(1-x)) + float32(live*x)
}

func belowTake(q, take, l float32) float32 {
	if take < epsilon {
		return -l
	}
	return -l + q*(l-1)/take
}

func aboveCash(q, cash, w float32) float32 {
	denom := 1 - cash
	if denom < epsilon {
		return w
	}
	return 1 + (q-cash)*(w-1)/denom
}

// gammonRates are the shares of wins and of losses that are gammons and
// backgammons.
type gammonRates struct{ gw, bw, gl, bl float32 }

// ratesOf reads the rates of a sane vector.
func ratesOf(s *Probs) (g gammonRates) {
	if p := s[win]; p > epsilon {
		g.gw, g.bw = s[winGammon]/p, s[winBackgammon]/p
	}
	if q := 1 - s[win]; q > epsilon {
		g.gl, g.bl = s[loseGammon]/q, s[loseBackgammon]/q
	}
	return g
}

// won and lost are the average match-winning chances of a won and of a lost
// game at cube value cube.
func (g gammonRates) won(s matchScore, cube int) float32 {
	return float32((1-g.gw)*s.after(cube)) + float32((g.gw-g.bw)*s.after(cube*2)) + float32(g.bw*s.after(cube*3))
}

func (g gammonRates) lost(s matchScore, cube int) float32 {
	return float32((1-g.gl)*s.after(-cube)) + float32((g.gl-g.bl)*s.after(-cube*2)) + float32(g.bl*s.after(-cube*3))
}

// takePoint is the live-cube take point of the side facing a double from cube
// to twice cube: where its live curve after the take, from a lost game to its
// own cash, crosses the value of passing. The recursion on the opponent ends
// when the next cube decides the match, with the dead-cube point.
func takePoint(e *Probs, s matchScore, cube int) float32 {
	doubled := cube * 2
	sane := e.sane()
	g := ratesOf(&sane)
	pass, lost := s.after(-cube), g.lost(s, doubled)
	top, cash := float32(0), float32(1)
	if doubled > s.my*4 || doubled > s.opp*4 || cube >= 64 {
		top = g.won(s, doubled)
	} else {
		top = s.after(doubled)
		other := e.flip()
		cash = 1 - takePoint(&other, s.flip(), doubled)
	}
	if top-lost < epsilon {
		return 0.5
	}
	return min(max((pass-lost)/(top-lost)*cash, 0), 1)
}

// cubeInert reports whether the cube has no leverage at this score: the
// Crawford game, a cube that already decides the match for both, 2-away
// 2-away.
func cubeInert(s matchScore, cube int) bool {
	return s.crawford || (s.my <= cube && s.opp <= cube) || (s.my == 2 && s.opp == 2)
}

// deadMWC is the match-winning chance with the cube out of play.
func deadMWC(p *Probs, s matchScore, cube int) float32 {
	e := p.sane()
	return float32((e[win]-e[winGammon])*s.after(cube)) +
		float32((e[winGammon]-e[winBackgammon])*s.after(cube*2)) +
		float32(e[winBackgammon]*s.after(cube*3)) +
		float32(((1-e[win])-e[loseGammon])*s.after(-cube)) +
		float32((e[loseGammon]-e[loseBackgammon])*s.after(-cube*2)) +
		float32(e[loseBackgammon]*s.after(-cube*3))
}

// matchValue is the cubeful match-winning chance.
func matchValue(p *Probs, x float32, s matchScore, cube int, own ownership) float32 {
	dead := deadMWC(p, s, cube)
	if cubeInert(s, cube) {
		return dead
	}
	e := p.sane()
	q := e[win]
	g := ratesOf(&e)
	flipped := p.flip()
	lost, won := g.lost(s, cube), g.won(s, cube)
	atTake, atCash := s.after(-cube), s.after(cube)

	var live float32
	switch own {
	case ours:
		cash := 1 - takePoint(&flipped, s.flip(), cube)
		if q <= cash {
			live = lost
			if cash >= epsilon {
				live = lost + q*(atCash-lost)/cash
			}
		} else {
			live = segment(q, cash, 1, atCash, won)
		}
	case theirs:
		take := takePoint(p, s, cube)
		live = aroundTake(q, take, -1, lost, atTake, atCash, won)
	default:
		take := takePoint(p, s, cube)
		cash := 1 - takePoint(&flipped, s.flip(), cube)
		if take >= cash {
			return dead
		}
		live = aroundTake(q, take, cash, lost, atTake, atCash, won)
	}
	return float32(dead*(1-x)) + float32(live*x)
}

// segment is the line from (a, va) to (b, vb) at q, or vb when it is too short
// to divide by.
func segment(q, a, b, va, vb float32) float32 {
	denom := b - a
	if denom < epsilon {
		return vb
	}
	return va + (q-a)*(vb-va)/denom
}

// aroundTake is the live curve of a side that has a take point: up to it, then
// up to the cash point where one exists beyond it, then up to a certain win.
func aroundTake(q, take, cash, lost, atTake, atCash, won float32) float32 {
	hasCash := cash > take+epsilon
	switch {
	case q <= take:
		if take < epsilon {
			return lost
		}
		return lost + q*(atTake-lost)/take
	case hasCash && q >= cash:
		return segment(q, cash, 1, atCash, won)
	case hasCash:
		return segment(q, take, cash, atTake, atCash)
	}
	return segment(q, take, 1, atTake, won)
}

// crawfordKey is the normalised equity the search ranks plays by in the
// Crawford game: the cubeless one, written with the prices of a gammon and of
// a backgammon as the reference does, whose rounding differs from
// normalising deadMWC.
type crawfordKey struct{ gw, bw, gl, bl float32 }

func newCrawfordKey(s matchScore, cube int) crawfordKey {
	unit := (s.after(cube) - s.after(-cube)) * 0.5
	price := func(lo, hi int) float32 {
		return max((s.after(hi*cube)-s.after(lo*cube))/unit, 0)
	}
	return crawfordKey{gw: price(1, 2), bw: price(2, 3), gl: price(-2, -1), bl: price(-3, -2)}
}

func (k *crawfordKey) of(p *Probs) float32 {
	return float32(2*p[win]) - 1 + float32(k.gw*p[winGammon]) + float32(k.bw*p[winBackgammon]) -
		float32(k.gl*p[loseGammon]) - float32(k.bl*p[loseBackgammon])
}
