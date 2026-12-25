// SPDX-License-Identifier: MIT

package board

// NumOutputs is the width of the probability vector.
const NumOutputs = 5

// The five outputs, in the order the reference engine establishes. They are
// NESTED, not exclusive: PWinGammon counts backgammons too.
//
// The order is forced by the equity identity E = 2·p0 + p1 + p2 − p3 − p4 − 1,
// which holds for this reading and no other.
const (
	PWin = iota
	PWinGammon
	PWinBackgammon
	PLoseGammon
	PLoseBackgammon
)

// The six mutually exclusive outcomes denested from the network's five
// nested probabilities.
const (
	OutWinSingle = iota
	OutWinGammon
	OutWinBackgammon
	OutLoseSingle
	OutLoseGammon
	OutLoseBackgammon
	NumOutcomes
)

// Exclusive denests the five nested probabilities into six mutually
// exclusive outcome masses — gn_infer_reference.c's gn_probs_exclusive.
// Naive subtraction yields negative masses on real positions; they are
// floored at zero here, once, so no use site reimplements it.
func Exclusive(probs *[NumOutputs]float32) [NumOutcomes]float64 {
	win := float64(probs[PWin])
	winG := float64(probs[PWinGammon])
	winBG := float64(probs[PWinBackgammon])
	loseG := float64(probs[PLoseGammon])
	loseBG := float64(probs[PLoseBackgammon])

	values := [NumOutcomes]float64{
		win - winG,
		winG - winBG,
		winBG,
		(1.0 - win) - loseG,
		loseG - loseBG,
		loseBG,
	}
	for i, v := range values {
		if v < 0 {
			values[i] = 0
		}
	}
	return values
}

// MoneyEquity reduces a distribution to cubeless money equity.
//
//	  1·(p0−p1) + 2·(p1−p2) + 3·p2            winning single, gammon, backgammon
//	− 1·((1−p0)−p3) − 2·(p3−p4) − 3·p4        losing the same three ways
//	= 2·p0 + p1 + p2 − p3 − p4 − 1
func MoneyEquity(p *[NumOutputs]float32) float32 {
	return 2*p[PWin] + p[PWinGammon] + p[PWinBackgammon] - p[PLoseGammon] - p[PLoseBackgammon] - 1
}
