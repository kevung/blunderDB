// SPDX-License-Identifier: MIT

package gammonnet

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
)

// waitCores blocks until ok holds on c, woken by c's own change signal.
func waitCores(t *testing.T, c *cores.Cores, what string, ok func() bool) {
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

func parkedNow(c *cores.Cores) int {
	_, parked, _ := c.Counts()
	return parked
}

func heldNow(c *cores.Cores) int {
	held, _, _ := c.Counts()
	return held
}

func holdBackground(t *testing.T, c *cores.Cores) func() {
	t.Helper()
	release, err := c.HoldBackground(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return release
}

// A background goroutine parked or waiting under a claim ends as soon as its
// context does, not when the claim ends.
func TestCoresCancelReachesTheParkedBackground(t *testing.T) {
	p := openingPosition(t)
	c := cores.New(2)
	s, err := NewSearcher(DefaultConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	s.WithCores(c).YieldsTo(c)
	ctx, cancel := context.WithCancel(context.Background())
	defer s.BindContext(ctx)()

	release := holdBackground(t, c)
	end := c.Claim()
	defer end()
	done := make(chan error, 1)
	go func() {
		defer release()
		pos := p
		_, _, err := s.BestPlay(&pos, 3, 1)
		done <- err
	}()
	waiting := make(chan error, 1)
	go func() {
		_, err := c.HoldBackground(ctx)
		waiting <- err
	}()
	waitCores(t, c, "the search to park", func() bool { return parkedNow(c) > 0 })
	// The claimant runs on every token, the lent one included, through the
	// cancellation: the search unwinds without waiting for one.
	lent := []func(){c.Hold(), c.Hold()}

	cancel()
	if err := <-done; !cores.IsCanceled(err) {
		t.Fatalf("parked search returned %v, want ErrCanceled", err)
	}
	if c.InUse() > c.Cap() {
		t.Fatalf("in use %d over a budget of %d", c.InUse(), c.Cap())
	}
	for _, give := range lent {
		give()
	}
	if err := <-waiting; err == nil {
		t.Fatal("a background Hold under the claim outlived its context")
	}
	waitCores(t, c, "every token back", func() bool { return c.InUse() == 0 && parkedNow(c) == 0 })
}

type claimAnswer struct {
	m   Candidate
	ok  bool
	err error
}

// A search parked mid-way behind a claim returns, once the claim ends, what
// it returns uninterrupted, bit for bit, on one core or on several.
func TestCoresClaimParksABatchSearchWithoutChangingIt(t *testing.T) {
	p := openingPosition(t)
	want := referencePlay(t, p)
	for _, width := range []int{1, 3} {
		c := cores.New(width)
		s, err := NewSearcher(DefaultConfig(2))
		if err != nil {
			t.Fatal(err)
		}
		s.WithCores(c).YieldsTo(c)

		release := holdBackground(t, c)
		end := c.Claim()
		done := make(chan claimAnswer, 1)
		go func() {
			defer release()
			pos := p
			m, ok, err := s.BestPlay(&pos, 3, 1)
			done <- claimAnswer{m, ok, err}
		}()
		waitCores(t, c, "the batch search to park", func() bool { return c.InUse() == 0 })
		select {
		case <-done:
			t.Fatal("the batch search finished under the claim")
		default:
		}
		end()
		got := <-done
		if got.err != nil || !got.ok || got.m != want {
			t.Fatalf("width %d: parked search answered %+v (%v), want %+v", width, got.m, got.err, want)
		}
	}
}

// Claims opened and lifted again and again while a forked search runs park
// and resume its helpers mid-fork; the answer is the same bit for bit.
func TestCoresRepeatedClaimsMidForkLeaveTheAnswer(t *testing.T) {
	p := openingPosition(t)
	want := referencePlay(t, p)
	c := cores.New(3)
	s, err := NewSearcher(DefaultConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	s.WithCores(c).YieldsTo(c)

	release := holdBackground(t, c)
	var finished atomic.Bool
	done := make(chan claimAnswer, 1)
	go func() {
		defer release()
		pos := p
		m, ok, err := s.BestPlay(&pos, 3, 1)
		finished.Store(true)
		done <- claimAnswer{m, ok, err}
	}()
	claims, parks := 0, 0
	for !finished.Load() {
		// Claim only once the search has helpers out, so the park lands
		// inside a fork.
		waitCores(t, c, "helpers out", func() bool { return heldNow(c) > 1 || finished.Load() })
		end := c.Claim()
		claims++
		waitCores(t, c, "a park or the end", func() bool { return parkedNow(c) > 0 || finished.Load() })
		if parkedNow(c) > 0 && heldNow(c) > 1 {
			parks++ // parked while helpers held tokens: mid-fork
		}
		end()
		waitCores(t, c, "the resumption", func() bool { return parkedNow(c) == 0 || finished.Load() })
	}
	got := <-done
	if got.err != nil || !got.ok || got.m != want {
		t.Fatalf("after %d claims: answered %+v (%v), want %+v", claims, got.m, got.err, want)
	}
	if parks == 0 {
		t.Fatalf("none of %d claims parked the search mid-fork", claims)
	}
}

func referencePlay(t *testing.T, p board.Position) Candidate {
	t.Helper()
	ref, err := NewSearcher(DefaultConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	pos := p
	want, ok, err := ref.BestPlay(&pos, 3, 1)
	if err != nil || !ok {
		t.Fatalf("BestPlay: %v", err)
	}
	return want
}
