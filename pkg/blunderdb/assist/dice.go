package assist

import (
	"context"
	"math"
	"slices"
)

// The reading of a pair of dice, fixed by the campaign (its chantier SD, setting
// "leurres"): they belong to version 0 of the dice networks.
const (
	// diceDoubt is the share of the prior kept in every reading: a sure and wrong
	// one must not forbid the roll.
	diceDoubt = 0.03
	// decoyShare is the share of the video's pictures showing something where a
	// die lies from which it is as likely part of the scenery as a die, and
	// decoySlope how sharp that is.
	decoyShare = 0.03
	decoySlope = 4
	// decoyNear is how far, in pixels, something still lies where the die does.
	decoyNear = 4
	// shareFloor keeps the logarithm of a share finite.
	shareFloor = 1e-3
)

// rollPrior is the chance of each roll, double or not.
var rollPrior = func() (out [nRolls]float64) {
	for i, r := range rolls {
		out[i] = 2. / 36
		if r[0] == r[1] {
			out[i] = 1. / 36
		}
	}
	return out
}()

// rolls is, for each event, the log-probability of the 21 rolls given what its two
// dice read. A die lying where something always shows, a logo or the edge of a box,
// counts as any face.
func (c *DiceCache) rolls(ctx context.Context, events []Event) ([][nRolls]float64, error) {
	shares, err := c.shares(ctx, events)
	if err != nil {
		return nil, err
	}
	out := make([][nRolls]float64, len(events))
	for i, e := range events {
		out[i] = rollsOf(e, shares[i])
	}
	return out, nil
}

// rollsOf weighs the 21 rolls of an event, share being that of the pictures showing
// something where each die lies.
func rollsOf(e Event, share [2]float64) (out [nRolls]float64) {
	var q [2][faces]float32
	var decoy [2]float64
	for die := range q {
		q[die] = softmax(e.LogP[die])
		decoy[die] = 1 / (1 + math.Exp(-(-decoySlope*math.Log(decoyShare+shareFloor) + decoySlope*math.Log(share[die]+shareFloor))))
	}
	sum := 0.0
	for i, r := range rolls {
		a, b := r[0]-1, r[1]-1
		both, first, second := q[0][a]*q[1][b], q[0][a], q[1][a]
		if a != b {
			both += q[0][b] * q[1][a]
			first += q[0][b]
			second += q[1][b]
		}
		d0, d1 := decoy[0], decoy[1]
		out[i] = (1-d0)*(1-d1)*float64(both) + (1-d0)*d1*float64(first/faces) + d0*(1-d1)*float64(second/faces) + d0*d1*rollPrior[i]
		sum += out[i]
	}
	for i := range out {
		out[i] = math.Log((1-diceDoubt)*(out[i]/sum) + diceDoubt*rollPrior[i])
	}
	return out
}

func softmax(logp [faces]float32) (out [faces]float32) {
	top, sum := slices.Max(logp[:]), float32(0)
	for i, lp := range logp {
		out[i] = float32(math.Exp(float64(lp - top)))
		sum += out[i]
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}

// spot is a place a die of an event lies at.
type spot struct {
	x, y float32
	// shown counts the pictures with a peak there, last being the latest of them.
	shown, last int
}

// cell is a square of the picture, twice decoyNear wide: what is near a spot is in
// its cell or in one of the eight around it.
type cell struct{ x, y float64 }

func cellOf(x, y float32) cell {
	return cell{math.Floor(float64(x) / (2 * decoyNear)), math.Floor(float64(y) / (2 * decoyNear))}
}

// shares is, for each die of each event, the share of all the pictures showing a
// peak where it lies. The pictures are read once, whatever the number of events.
func (c *DiceCache) shares(ctx context.Context, events []Event) ([][2]float64, error) {
	spots := make([][2]*spot, len(events))
	at := map[[2]float32]*spot{}
	near := map[cell][]*spot{}
	for i, e := range events {
		for die := range e.Peaks {
			x, y := c.placeOf(e.Frames, e.Peaks[die])
			s := at[[2]float32{x, y}]
			if s == nil {
				s = &spot{x: x, y: y, last: -1}
				at[[2]float32{x, y}] = s
				k := cellOf(x, y)
				near[k] = append(near[k], s)
			}
			spots[i][die] = s
		}
	}
	for frame := range c.MS {
		if frame%256 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for k := range peaks {
			x, y, height := c.Peak(frame, k)
			if height < trackHeat {
				continue
			}
			mid := cellOf(x, y)
			for dx := -1.; dx <= 1; dx++ {
				for dy := -1.; dy <= 1; dy++ {
					for _, s := range near[cell{mid.x + dx, mid.y + dy}] {
						if s.last != frame && max(abs(x-s.x), abs(y-s.y)) <= decoyNear {
							s.last = frame
							s.shown++
						}
					}
				}
			}
		}
	}
	out := make([][2]float64, len(events))
	for i := range out {
		for die, s := range spots[i] {
			out[i][die] = float64(s.shown) / float64(len(c.MS))
		}
	}
	return out, nil
}

// placeOf is the median place of a die over the pictures of its event.
func (c *DiceCache) placeOf(frames, peak []int) (x, y float32) {
	xs, ys := make([]float32, len(frames)), make([]float32, len(frames))
	for i, frame := range frames {
		xs[i], ys[i], _ = c.Peak(frame, peak[i])
	}
	return median(xs), median(ys)
}

func median(v []float32) float32 {
	slices.Sort(v)
	if n := len(v); n%2 == 0 {
		return (v[n/2-1] + v[n/2]) / 2
	}
	return v[len(v)/2]
}
