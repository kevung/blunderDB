package assist

import (
	_ "embed"
	"encoding/json"
	"math"
)

// Uncertain is a play written without being seen: no event shows its roll, or no
// picture shows the board it leaves.
const Uncertain Doubt = "uncertain"

const (
	// traitCap bounds the traits that compare two boards: past it a lead says no more.
	traitCap = 12
	// missedNear is how many events back a missed roll still tells on a play.
	missedNear = 5
	// lastPictures is how many events' pictures show the last board of a decoding.
	lastPictures = 3
)

// traitNames name what the doubt of a play is drawn from, in the order of a traits.
var traitNames = [...]string{
	"resid1", "resid", "before", "count", "dcount",
	"dice_rank", "dice_gap", "dice_logp",
	"missed", "missed_near", "prior_gap",
	"margin_play", "margin_roll", "skipped", "unshown", "changed",
}

const nTraits = len(traitNames)

// traits are the measures of one play; NaN is one that does not apply.
type traits [nTraits]float64

// doubtModel is a logistic regression of "this play is wrong" over the traits.
type doubtModel struct {
	Names []string `json:"names"`
	// Missing stands for a NaN; Mean and Scale normalise.
	Missing []float64 `json:"missing"`
	Mean    []float64 `json:"mean"`
	Scale   []float64 `json:"scale"`
	Weights []float64 `json:"weights"`
	Bias    float64   `json:"bias"`
	// Threshold is the highest chance of being wrong a sure play may have.
	Threshold float64 `json:"threshold"`
	// Prior is the priorVersion that was on when the map was fitted: the engine and
	// the settings of the prior. Under another one the map says nothing, and no play is sure.
	Prior string `json:"prior"`
}

// The map was fitted on the matches of the campaign by vision-proto's doubt/fit.py,
// with the engine's prior on, a transcriber correcting each first error: two sure
// plays in a hundred at most are wrong when all that precedes them is right. After
// an error left there, more are. It names the engine it was fitted under: when that
// one changes, nothing is sure until the map is fitted again.
//
//go:embed doubt.json
var doubtJSON []byte

var fitted = func() (m doubtModel) {
	if err := json.Unmarshal(doubtJSON, &m); err != nil {
		panic(err)
	}
	return m
}()

// wrong is the chance that a play with these traits is wrong.
func (m *doubtModel) wrong(x *traits) float64 {
	z := m.Bias
	for i, v := range x {
		if math.IsNaN(v) {
			v = m.Missing[i]
		}
		z += m.Weights[i] * (v - m.Mean[i]) / m.Scale[i]
	}
	return 1 / (1 + math.Exp(-z))
}

// walk follows the settled steps of a decoding: the board before the next one, how
// long each place has held its content, and the rolls missed on the way.
type walk struct {
	board board
	stay  stay
	// next is the first event no step has reached yet.
	next   int
	missed []int
}

func walkFrom(event int, b board) walk {
	return walk{board: b, stay: startAt(event, b, player1).stay, next: event}
}

// ends is the first event after s.
func (s step) ends() int {
	if s.kind == rolled {
		return s.event + 1
	}
	return s.event
}

func (w *walk) take(s step) {
	h := holdingOf(&s.board)
	w.stay = w.stay.on(&h, s.event+1)
	w.board, w.next = s.board, s.ends()
	if s.kind == missed {
		w.missed = append(w.missed, s.event)
	}
}

// pictures are those taken while the board s left stood, from included and to not:
// the one before a step no event shows may already show that step.
func (d *decoder) pictures(s step, next *node) (from, to int) {
	from = s.event + 1
	switch {
	case next == nil:
		return from, max(from, min(s.event+lastPictures+1, len(d.dice)))
	case next.step.kind == rolled:
		return from, max(from, next.step.event+1)
	}
	return from, max(from, next.step.event)
}

// logs is the log-probability picture i alone gives to each content.
func (m *persistence) logs(i int) *places31 {
	out := new(places31)
	for p := range out {
		for c := range out[p] {
			out[p][c] = m.sums[i+1][p][c] - m.sums[i][p][c]
		}
	}
	return out
}

// residual is how far b is below the best the picture could show.
func (b *places31) residual(h *holding) (sum float64) {
	for p, c := range h {
		sum += highest(b[p][:]) - b[p][c]
	}
	return sum
}

// counts are the checkers of each side on the points the picture shows, as read
// and as h has them.
func (b *places31) counts(h *holding) (read, held [2]int) {
	add := func(to *[2]int, c int) {
		if n := c - checkers; n < 0 {
			to[0] -= n
		} else {
			to[1] += n
		}
	}
	for p := range bands {
		top, low := 0, b[p][0]
		for c, v := range b[p] {
			if v > b[p][top] {
				top = c
			}
			low = min(low, v)
		}
		if low == b[p][top] {
			continue // out of the picture
		}
		add(&read, top)
		add(&held, int(h[p]))
	}
	return read, held
}

func away(a, b [2]int) float64 {
	return math.Abs(float64(a[0]-b[0])) + math.Abs(float64(a[1]-b[1]))
}

func capped(v float64) float64 { return max(-traitCap, min(traitCap, v)) }

// traitsOf measures the step s, taken after w, with next the one that followed;
// changed says the prior chose the roll, the play or what surrounds it against the
// pictures.
func (d *decoder) traitsOf(w *walk, s step, next *node, changed bool) (x traits) {
	for i := range x {
		x[i] = math.NaN()
	}
	before, after := holdingOf(&w.board), holdingOf(&s.board)
	from, to := d.pictures(s, next)
	sum, shown := 0.0, 0
	for i := from; i < to; i++ {
		if !d.shown[i] {
			continue
		}
		logs := d.rests.logs(i)
		r := logs.residual(&after)
		if shown++; shown == 1 {
			x[0] = r
			x[2] = capped(r - logs.residual(&before))
			read, held := logs.counts(&after)
			x[3] = away(read, held)
			if d.shown[s.event] {
				readBefore, heldBefore := d.rests.logs(s.event).counts(&before)
				moved := func(a, b [2]int) [2]int { return [2]int{a[0] - b[0], a[1] - b[1]} }
				x[4] = away(moved(read, readBefore), moved(held, heldBefore))
			}
		}
		sum += r
	}
	if shown > 0 {
		x[1] = sum / float64(shown)
	}

	if s.kind == rolled {
		dice := d.dice[s.event]
		lp, rank := dice[s.roll], 0
		for _, v := range dice {
			if v > lp {
				rank++
			}
		}
		x[5], x[6], x[7] = float64(rank), highest(dice[:])-lp, lp
	}

	x[8], x[9] = 0, 0
	if s.kind == missed {
		x[8] = 1
	}
	for _, e := range w.missed {
		if e >= s.event-missedNear {
			x[9]++
		}
	}
	if next != nil && next.step.kind == missed {
		x[9]++
	}

	// The rivals: what each roll could leave, weighed by the pictures and the prior.
	early, late := new(places31), new(places31)
	fill := func(j int, out *places31) {
		byStart := map[int32]*places31{}
		for p := range out {
			for _, since := range [2]int32{w.stay.since[p], int32(from)} {
				if byStart[since] == nil {
					byStart[since] = d.rests.over(j, int(since))
				}
			}
			for c := range out[p] {
				since := int32(from)
				if uint8(c) == before[p] {
					since = w.stay.since[p]
				}
				out[p][c] = byStart[since][p][c]
			}
		}
	}
	fill(from, early)
	fill(to, late)
	score := func(b *board) float64 {
		h := holdingOf(b)
		return late.of(&h) - early.of(&h)
	}
	mine, sameRoll, otherRoll := 0.0, math.Inf(-1), math.Inf(-1)
	dice := d.chances(s, &w.board)
	for r := range rolls {
		p := d.cache.plays(&w.board, s.side, r)
		prior := make([]float64, len(p.boards))
		if d.prior {
			prior = d.cache.priced(p, &w.board, s.side, r)
		}
		for k := range p.boards {
			at := dice[r] + prior[k] + score(&p.boards[k])
			switch {
			case r != int(s.roll):
				otherRoll = max(otherRoll, at)
			case p.boards[k] == s.board:
				mine = at
				x[10] = highest(prior) - prior[k]
			default:
				sameRoll = max(sameRoll, at)
			}
		}
	}
	x[11], x[12] = capped(mine-sameRoll), capped(mine-otherRoll)

	until := len(d.dice)
	if next != nil {
		until = next.step.event
	}
	x[13] = float64(s.event - w.next + until - s.ends())
	x[14], x[15] = 0, 0
	if shown == 0 {
		x[14] = 1
	}
	if changed {
		x[15] = 1
	}
	return x
}

// doubtOf says how sure a play with these traits is, and the chance it is wrong.
// The map was measured with one engine's prior on: without that prior no play is
// sure, and the chance, measured under another decoding, is none (zero).
func (d *decoder) doubtOf(x *traits) (Doubt, float64) {
	p := fitted.wrong(x)
	calibrated := d.prior && fitted.Prior == priorVersion
	wrong := p
	if !calibrated {
		wrong = 0
	}
	switch {
	case x[8] == 1 || x[14] == 1:
		return Uncertain, wrong
	case x[15] == 1 || !calibrated || !(p <= fitted.Threshold):
		return Check, wrong
	}
	return Sure, wrong
}
