package assist

import (
	"context"
	"math"
)

const (
	// places are the 24 points, then player 1's bar and player 2's.
	places = 26
	// contents are what a point can hold: 15 checkers of player 1 down to 15 of
	// player 2. A bar only has the first barCounts.
	contents = 2*checkers + 1
	// impossible is the log-probability of a content a bar cannot have.
	impossible = -50
)

// holding is what a board holds at each place.
type holding [places]uint8

func holdingOf(b *board) (h holding) {
	for i := 1; i <= bands; i++ {
		h[i-1] = uint8(b[i] + checkers)
	}
	h[bands], h[bands+1] = uint8(min(-b[blackBar], barCounts-1)), uint8(min(b[whiteBar], barCounts-1))
	return h
}

// stay is, for each place, what it holds and the first picture at rest showing it
// so: the checker reader repeats its mistakes as long as nothing moves there, so a
// whole stay is right or wrong at once.
type stay struct {
	since [places]int32
	holds holding
}

// on is s once h is on the board, its changes first shown by picture i.
func (s *stay) on(h *holding, i int) (out stay) {
	out = stay{since: s.since, holds: *h}
	for p := range out.since {
		if h[p] != s.holds[p] {
			out.since[p] = int32(i)
		}
	}
	return out
}

type places31 [places][contents]float64

// persistence scores stays against the pictures at rest.
type persistence struct {
	right, wrong float64
	// sums[j] is the log-probability of each content over the pictures before j.
	sums []places31
	// scored[j][i] is the score over the pictures i to j-1 of each content; nil
	// until asked for.
	scored [][]*places31
}

// newPersistence reads rests, one for each event, nil where there is none.
func newPersistence(ctx context.Context, rests []*Reading, v View, p params) (*persistence, error) {
	n := len(rests)
	m := &persistence{right: math.Log1p(-p.persistent), wrong: math.Log(p.persistent),
		sums: make([]places31, n+3), scored: make([][]*places31, n+3)}
	for i := range n + 2 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m.sums[i+1] = m.sums[i]
		if i >= n || rests[i] == nil {
			continue
		}
		logs := rests[i].contents(v, p)
		for place := range logs {
			for c := range logs[place] {
				m.sums[i+1][place][c] += logs[place][c]
			}
		}
	}
	return m, nil
}

// unscored is m for a second decoding, which forgets at its own pace.
func (m *persistence) unscored() *persistence {
	out := *m
	out.scored = make([][]*places31, len(m.scored))
	return &out
}

// contents is the log-probability of what each place holds, tempered and floored:
// a single reading never vetoes a board.
func (r *Reading) contents(v View, p params) (out places31) {
	dark := v.colorOf(0)
	for i := 1; i <= bands; i++ {
		band := v.bandOf(i)
		if r.Seen[band] < minSeen {
			continue
		}
		at := r.Points[band*colors*counts:]
		var lp [contents]float64
		lp[checkers] = float64(at[0])
		for n := 1; n <= checkers; n++ {
			lp[checkers-n] = float64(at[(1+dark)*counts+n])
			lp[checkers+n] = float64(at[(2-dark)*counts+n])
		}
		temper(lp[:], p.pointHeat, p.floor)
		out[i-1] = lp
	}
	for b, color := range [2]int{dark, 1 - dark} {
		var lp [barCounts]float64
		for n := range lp {
			lp[n] = float64(r.Bar[color*barCounts+n])
		}
		temper(lp[:], p.barHeat, p.floor)
		for c := range out[bands+b] {
			out[bands+b][c] = impossible
		}
		copy(out[bands+b][:], lp[:])
	}
	return out
}

func temper(lp []float64, heat, floor float64) {
	normalize(lp)
	for i := range lp {
		lp[i] /= heat
	}
	normalize(lp)
	for i := range lp {
		lp[i] = math.Log((1-floor)*math.Exp(lp[i]) + floor/float64(len(lp)))
	}
}

func normalize(lp []float64) {
	sum := lp[0]
	for _, v := range lp[1:] {
		sum = logAdd(sum, v)
	}
	for i := range lp {
		lp[i] -= sum
	}
}

// logAdd is log(exp(a) + exp(b)).
func logAdd(a, b float64) float64 {
	if a == b {
		return a + math.Ln2
	}
	if a > b {
		return a + math.Log1p(math.Exp(b-a))
	}
	return b + math.Log1p(math.Exp(a-b))
}

// prepare makes the scores of pictures i to j-1; it must run before any read of
// them, which then needs no lock.
func (m *persistence) prepare(j, i int) {
	if m.scored[j] == nil {
		m.scored[j] = make([]*places31, len(m.sums))
	}
	if m.scored[j][i] != nil {
		return
	}
	m.scored[j][i] = m.over(j, i)
}

// over is the score of each content over the pictures i to j-1.
func (m *persistence) over(j, i int) *places31 {
	out := new(places31)
	for place := range out {
		var s [contents]float64
		top, next := math.Inf(-1), math.Inf(-1)
		for c := range s {
			s[c] = m.sums[j][place][c] - m.sums[i][place][c]
			if s[c] > top {
				top, next = s[c], top
			} else {
				next = max(next, s[c])
			}
		}
		for c := range s {
			rival := top
			if s[c] == top {
				rival = next
			}
			out[place][c] = logAdd(m.right+s[c], m.wrong+rival)
		}
	}
	return out
}

// forget drops the scores nothing reads once the decoder is past picture j.
func (m *persistence) forget(j int) { m.scored[j] = nil }

// until is the log-likelihood of the pictures before j under s.
func (m *persistence) until(j int, s *stay) float64 {
	scored := m.scored[j]
	var v [places]float64
	for p := range v {
		v[p] = scored[s.since[p]][p][s.holds[p]]
	}
	return addPairwise(&v)
}

// shown is what picture i adds to s.
func (m *persistence) shown(i int, s *stay) float64 { return m.until(i+1, s) - m.until(i, s) }

// addPairwise adds in numpy's order: two boards the pictures cannot tell apart
// must score the same to the last bit, as they do in the reference.
func addPairwise(v *[places]float64) float64 {
	var r [8]float64
	copy(r[:], v[:8])
	for i := 8; i < 24; i += 8 {
		for k := range r {
			r[k] += v[i+k]
		}
	}
	return ((r[0] + r[1]) + (r[2] + r[3])) + ((r[4] + r[5]) + (r[6] + r[7])) + v[24] + v[25]
}
