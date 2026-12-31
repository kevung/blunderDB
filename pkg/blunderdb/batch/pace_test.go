package batch

import (
	"math"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// fakeClock makes the time worked what the test says: a real clock may not
// tick at all over a few calls (Windows).
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newFakeClock() *fakeClock { return &fakeClock{t: time.Unix(1000, 0)} }

func racePosition() domain.Position {
	var p domain.Position
	for i := range p.Board.Points {
		p.Board.Points[i].Color = domain.None
	}
	p.Board.Points[3] = domain.Point{Checkers: 15, Color: domain.Black}
	p.Board.Points[20] = domain.Point{Checkers: 15, Color: domain.White}
	return p
}

func contactPosition() domain.Position {
	p := racePosition()
	p.Board.Points[3], p.Board.Points[20] = p.Board.Points[20], p.Board.Points[3]
	return p
}

func TestNatureOf(t *testing.T) {
	for _, c := range []struct {
		pos  domain.Position
		cube bool
		want Nature
	}{{racePosition(), false, Race}, {racePosition(), true, RaceCube}, {contactPosition(), false, Contact}, {contactPosition(), true, ContactCube}} {
		if c.cube {
			c.pos.DecisionType = domain.CubeAction
		}
		if got := NatureOf(&c.pos); got != c.want {
			t.Errorf("%s, want %s", got, c.want)
		}
	}
}

// Races ten times as long as the contact positions: the speed of each is its
// own, and what is left is worked out from what it is made of.
func TestPace(t *testing.T) {
	race, contact := racePosition(), contactPosition()
	positions := make([]domain.Position, 0, 80)
	for range 40 {
		positions = append(positions, race, contact)
	}
	clock := newFakeClock()
	p := &Pace{now: clock.now}
	if p.Speeds() != nil {
		t.Error("a batch that never started has a speed")
	}
	p.Plan(positions)
	for range 30 {
		p.Took(contact, time.Second)
	}
	p.Stop()
	p.worked = 3 * time.Second // ten goroutines
	if p.Speeds() != nil {
		t.Error("too few evaluations to keep a speed")
	}
	for range 10 {
		p.Took(race, 10*time.Second)
	}
	p.worked = 13 * time.Second
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > want/100 {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	speeds := p.Speeds()
	near("contact per second", speeds[Contact], 10)
	near("races per second", speeds[Race], 1)
	perSecond, left := p.Left()
	near("evaluations per second", perSecond, 40.0/13)
	near("seconds left", left.Seconds(), 30*1+10*0.1)
	for range 30 {
		p.Skipped(race)
	}
	_, left = p.Left()
	near("seconds left without the races", left.Seconds(), 1)

	p.Plan(positions)
	p.Held(func() { clock.advance(30 * time.Second) })
	p.Stop()
	if held := p.worked - 13*time.Second; held != 0 {
		t.Errorf("time held counted: %v", held)
	}
}

// A roll without a legal play is no refusal.
func TestNoMoveIsNoRefusal(t *testing.T) {
	var r Record
	r.Note(1, Refused, analyst.ReasonNoMove)
	r.Note(2, Refused, analyst.ReasonRange)
	if tally := r.Tally(); tally.NoMove != 1 || tally.Refused != 1 || tally.RefusedOther != 0 {
		t.Errorf("%+v", tally)
	}
	if ids := r.IDs(PartRefused); len(ids) != 1 || ids[0] != 2 {
		t.Errorf("refused %v", ids)
	}
	if ids := r.IDs(PartNoMove); len(ids) != 1 || ids[0] != 1 {
		t.Errorf("no move %v", ids)
	}
}

// A held library makes each write wait: the positions evaluated and not yet
// written are still to come, at the pace of the writes.
func TestPaceLeftFollowsSlowWrites(t *testing.T) {
	clock := newFakeClock()
	p := Pace{now: clock.now}
	positions := make([]domain.Position, 100)
	p.Plan(positions)
	for _, pos := range positions[:paceSample] {
		p.Took(pos, time.Microsecond)
	}
	clock.advance(time.Millisecond)
	p.mu.Lock()
	p.saveCost = time.Second
	p.mu.Unlock()
	perSecond, left := p.Left()
	if left < 99*time.Second || perSecond > 1.01 {
		t.Errorf("Left = %v at %v/s, want about 100 s at 1/s", left, perSecond)
	}
	for range 90 {
		p.Wrote()
	}
	if _, left = p.Left(); left > 70*time.Second {
		t.Errorf("Left = %v once 90 are written, want what the others take", left)
	}
}

// The write under way counts for what it has taken so far.
func TestPaceLeftCountsTheWriteUnderWay(t *testing.T) {
	clock := newFakeClock()
	p := Pace{now: clock.now}
	positions := make([]domain.Position, 100)
	p.Plan(positions)
	for _, pos := range positions[:paceSample] {
		p.Took(pos, time.Microsecond)
	}
	clock.advance(time.Millisecond)
	saved := p.Saving()
	defer saved()
	clock.advance(2 * time.Second)
	if _, left := p.Left(); left < 199*time.Second {
		t.Errorf("Left = %v with a write held for 2 s, want at least 200 s", left)
	}
}
