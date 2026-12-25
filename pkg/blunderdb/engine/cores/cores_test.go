// SPDX-License-Identifier: MIT

package cores

import (
	"context"
	"testing"
	"time"
)

// waitCores blocks until ok holds on c, woken by c's own change signal.
func waitCores(t *testing.T, c *Cores, what string, ok func() bool) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for !ok() {
		select {
		case <-c.Changed():
		case <-deadline:
			t.Fatalf("timed out waiting for %s (in use %d of %d)", what, c.InUse(), c.Cap())
		}
	}
}

func parkedNow(c *Cores) int {
	_, parked, _ := c.Counts()
	return parked
}

func heldNow(c *Cores) int {
	held, _, _ := c.Counts()
	return held
}

func holdBackground(t *testing.T, c *Cores) func() {
	t.Helper()
	release, err := c.HoldBackground(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return release
}

// A claim parks a background goroutine at its next roll and lends its token:
// the claimant takes it without waiting, the background resumes once the
// claim ends, and a background Hold waits for the claim rather than take a
// lent token.
func TestCoresClaimLendsTheBackgroundToken(t *testing.T) {
	c := New(1)
	release := holdBackground(t, c)
	end := c.Claim()

	parked := make(chan struct{})
	go func() {
		defer close(parked)
		_ = c.Yield(nil)
	}()
	waitCores(t, c, "the background to park", func() bool { return c.InUse() == 0 })

	got := make(chan struct{})
	go func() {
		defer close(got)
		holdBackground(t, c)()
	}()
	if c.tryTake(true) {
		t.Fatal("a background fork took a token lent to the claim")
	}
	if !c.tryTake(false) {
		t.Fatal("the claimant found no token while the background was parked")
	}
	select {
	case <-parked:
		t.Fatal("the background resumed under the claim")
	default:
	}
	c.give()
	select {
	case <-got:
		t.Fatal("a background Hold took a token lent to the claim")
	default:
	}

	end()
	end() // a second call releases nothing twice
	<-parked
	release()
	<-got
	if c.InUse() != 0 {
		t.Fatalf("in use %d after every release", c.InUse())
	}
}

// Claims stack: the background resumes only once the last is released.
func TestCoresStackedClaimsResumeAfterTheLast(t *testing.T) {
	c := New(1)
	release := holdBackground(t, c)
	defer release()
	first, second := c.Claim(), c.Claim()
	parked := make(chan struct{})
	go func() {
		defer close(parked)
		_ = c.Yield(nil)
	}()
	waitCores(t, c, "the background to park", func() bool { return parkedNow(c) == 1 })
	first()
	select {
	case <-parked:
		t.Fatal("the background resumed while a claim was still open")
	default:
	}
	second()
	<-parked
}

// A claimant still holding a lent token once its claim ends keeps the
// background parked until it gives the token back: the budget is never
// exceeded.
func TestCoresResumeWaitsForTheClaimantsTokens(t *testing.T) {
	c := New(1)
	release := holdBackground(t, c)
	defer release()
	end := c.Claim()
	parked := make(chan struct{})
	go func() {
		defer close(parked)
		_ = c.Yield(nil)
	}()
	waitCores(t, c, "the background to park", func() bool { return parkedNow(c) == 1 })
	lent := c.Hold()
	end()
	select {
	case <-parked:
		t.Fatal("the background resumed while the claimant still ran on its token")
	default:
	}
	if c.InUse() > c.Cap() {
		t.Fatalf("in use %d over a budget of %d", c.InUse(), c.Cap())
	}
	lent()
	<-parked
}

// A parked goroutine woken by its context unwinds at once, the claimant still
// running on the token it was lent, and takes that token back on no account:
// what runs never exceeds the budget, and every token comes back.
func TestCoresCancelledParkedUnwindsOnItsLentToken(t *testing.T) {
	c := New(1)
	release := holdBackground(t, c)
	end := c.Claim()
	defer end()
	done := make(chan struct{})
	unwound := make(chan bool, 1)
	go func() { unwound <- c.Yield(done) != nil }()
	waitCores(t, c, "the background to park", func() bool { return parkedNow(c) == 1 })
	lent := c.Hold()
	close(done)
	if !<-unwound {
		t.Fatal("the cancelled goroutine was not told to unwind")
	}
	if c.InUse() > c.Cap() {
		t.Fatalf("in use %d over a budget of %d", c.InUse(), c.Cap())
	}
	release()
	if c.InUse() > c.Cap() {
		t.Fatalf("in use %d over a budget of %d", c.InUse(), c.Cap())
	}
	lent()
	if heldNow(c) != 0 || parkedNow(c) != 0 {
		t.Fatalf("held %d, parked %d once every token is back", heldNow(c), parkedNow(c))
	}
}

// A background Hold waiting under a claim ends with its context, and takes no token.
func TestCoresCancelledBackgroundHoldTakesNothing(t *testing.T) {
	c := New(1)
	end := c.Claim()
	defer end()
	ctx, cancel := context.WithCancel(context.Background())
	waiting := make(chan error, 1)
	go func() {
		_, err := c.HoldBackground(ctx)
		waiting <- err
	}()
	cancel()
	if err := <-waiting; err == nil {
		t.Fatal("a background Hold under the claim outlived its context")
	}
	if c.InUse() != 0 {
		t.Fatalf("in use %d", c.InUse())
	}
}
