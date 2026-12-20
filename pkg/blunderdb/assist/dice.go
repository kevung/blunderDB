package assist

import (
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

// rollsOf is the log-probability of the 21 rolls given what the two dice of an
// event read. A die lying where something always shows, a logo or the edge of a
// box, counts as any face.
func (c *DiceCache) rollsOf(e Event) (out [nRolls]float64) {
	var q [2][faces]float32
	var decoy [2]float64
	for die := range q {
		q[die] = softmax(e.LogP[die])
		share := c.share(e.Frames, e.Peaks[die])
		decoy[die] = 1 / (1 + math.Exp(-(-decoySlope*math.Log(decoyShare+shareFloor) + decoySlope*math.Log(share+shareFloor))))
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

// share is the share of all the pictures showing a peak where a die of an event lies.
func (c *DiceCache) share(frames, peak []int) float64 {
	xs, ys := make([]float32, len(frames)), make([]float32, len(frames))
	for i, frame := range frames {
		xs[i], ys[i], _ = c.Peak(frame, peak[i])
	}
	x, y := median(xs), median(ys)
	shown := 0
	for frame := range c.MS {
		for k := range peaks {
			px, py, height := c.Peak(frame, k)
			if height >= trackHeat && max(abs(px-x), abs(py-y)) <= decoyNear {
				shown++
				break
			}
		}
	}
	return float64(shown) / float64(len(c.MS))
}

func median(v []float32) float32 {
	slices.Sort(v)
	if n := len(v); n%2 == 0 {
		return (v[n/2-1] + v[n/2]) / 2
	}
	return v[len(v)/2]
}
