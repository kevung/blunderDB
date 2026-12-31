package batch

import (
	"sync"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// Nature sorts positions by what an evaluation of them costs: a race and a
// contact position, a play and a cube decision are many times apart.
type Nature string

const (
	Contact     Nature = "contact"
	ContactCube Nature = "contact-cube"
	Race        Nature = "race"
	RaceCube    Nature = "race-cube"
)

// NatureOf sorts one position.
func NatureOf(p *domain.Position) Nature {
	cube := p.DecisionType != domain.CheckerAction
	switch {
	case engine.HasContact(&p.Board) && cube:
		return ContactCube
	case engine.HasContact(&p.Board):
		return Contact
	case cube:
		return RaceCube
	}
	return Race
}

// Below these, a speed mostly times one hard position and the wait for the last.
const (
	paceSample       = 32 // evaluations worth keeping a speed of
	paceNatureSample = 8  // of one nature
	paceLive         = 4  // evaluations before a run says its speed,
	paceLiveTime     = 3 * time.Second
)

type paceTally struct {
	n    int
	busy time.Duration
}

// Pace times a batch: how fast it goes, by nature, and what is left to do. The
// time held at a checkpoint, by a pause or a more urgent computation, does not
// count. It serves every part of a batch that gives its turn away. The zero
// value is ready, a nil one does nothing; safe for concurrent use.
type Pace struct {
	mu      sync.Mutex
	now     func() time.Time // nil is time.Now
	since   time.Time        // the clock runs from here, zero when stopped
	worked  time.Duration
	blocked int
	left    map[Nature]int
	done    map[Nature]paceTally

	// The writing side: a held database makes every write wait, and the
	// positions evaluated but not written are still to come.
	planned, written int
	saving           time.Time     // the write under way, zero when none
	saveCost         time.Duration // what the last writes took, recent ones weighing most
}

func (p *Pace) clock() time.Time {
	if p.now == nil {
		return time.Now()
	}
	return p.now()
}

// Plan starts the clock on the positions to go through, in place of those left
// from before.
func (p *Pace) Plan(positions []domain.Position) {
	if p == nil {
		return
	}
	left := Natures(positions)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.left, p.blocked, p.since = left, 0, p.clock()
	p.planned, p.written, p.saving, p.saveCost = len(positions), 0, time.Time{}, 0
	if p.done == nil {
		p.done = map[Nature]paceTally{}
	}
}

// Stop stops the clock until the next Plan.
func (p *Pace) Stop() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.worked, p.since = p.workedLocked(), time.Time{}
}

func (p *Pace) workedLocked() time.Duration {
	if p.since.IsZero() {
		return p.worked
	}
	return p.worked + p.clock().Sub(p.since)
}

// Took records one position evaluated in d by one goroutine.
func (p *Pace) Took(pos domain.Position, d time.Duration) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	nature := NatureOf(&pos)
	p.left[nature]--
	t := p.done[nature]
	p.done[nature] = paceTally{t.n + 1, t.busy + d}
}

// Skipped records a position gone through without an evaluation.
func (p *Pace) Skipped(pos domain.Position) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.left[NatureOf(&pos)]--
}

// Saving marks one analysis being written; the caller calls what it returns
// once written.
func (p *Pace) Saving() (saved func()) {
	if p == nil {
		return func() {}
	}
	start := p.clock()
	p.mu.Lock()
	p.saving = start
	p.mu.Unlock()
	return func() {
		d := p.clock().Sub(start)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.saving = time.Time{}
		if p.saveCost == 0 {
			p.saveCost = d
		} else {
			p.saveCost = (p.saveCost + d) / 2
		}
	}
}

// Wrote records one position through with, written or not.
func (p *Pace) Wrote() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.written++
}

// Held runs yield, whose time does not count.
func (p *Pace) Held(yield func()) {
	p.mu.Lock()
	if p.blocked++; p.blocked == 1 {
		p.worked, p.since = p.workedLocked(), time.Time{}
	}
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.blocked--; p.blocked == 0 {
			p.since = p.clock()
		}
	}()
	yield()
}

// costsLocked is the seconds of the batch one evaluation of each nature took,
// and of any nature: the time worked, shared out as the goroutines spent it.
func (p *Pace) costsLocked(sample int) (by map[Nature]float64, any float64, n int) {
	var all paceTally
	for _, t := range p.done {
		all.n += t.n
		all.busy += t.busy
	}
	worked := p.workedLocked()
	if all.n == 0 || all.busy <= 0 || worked <= 0 {
		return nil, 0, 0
	}
	scale := worked.Seconds() / all.busy.Seconds()
	by = map[Nature]float64{}
	for nature, t := range p.done {
		if t.n >= sample {
			by[nature] = scale * t.busy.Seconds() / float64(t.n)
		}
	}
	return by, worked.Seconds() / float64(all.n), all.n
}

// Speeds is the evaluations per second of each nature the batch evaluated
// enough of, nil when it evaluated too few in all.
func (p *Pace) Speeds() map[Nature]float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	costs, _, n := p.costsLocked(paceNatureSample)
	if n < paceSample || len(costs) == 0 {
		return nil
	}
	out := map[Nature]float64{}
	for nature, cost := range costs {
		if cost > 0 {
			out[nature] = 1 / cost
		}
	}
	return out
}

// Left is the evaluations per second so far and the time the positions left
// will take, zeros while too little was done to say.
func (p *Pace) Left() (perSecond float64, left time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	costs, mean, n := p.costsLocked(paceLive)
	if n < paceLive || (n < paceSample && p.workedLocked() < paceLiveTime) {
		return 0, 0
	}
	var seconds float64
	for nature, k := range p.left {
		cost, ok := costs[nature]
		if !ok {
			cost = mean
		}
		seconds += cost * float64(max(k, 0))
	}
	// Writes are one at a time: when they are what holds the batch, they set
	// both the speed and the time left.
	cost := p.saveCost
	if !p.saving.IsZero() {
		cost = max(cost, p.clock().Sub(p.saving))
	}
	seconds = max(seconds, cost.Seconds()*float64(max(p.planned-p.written, 0)))
	mean = max(mean, cost.Seconds())
	return 1 / mean, time.Duration(seconds * float64(time.Second))
}

// Natures counts the positions of each nature.
func Natures(positions []domain.Position) map[Nature]int {
	n := map[Nature]int{}
	for i := range positions {
		n[NatureOf(&positions[i])]++
	}
	return n
}
