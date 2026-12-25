// SPDX-License-Identifier: MIT

// Package cores is the budget of processor cores every engine shares, and the
// error of a computation interrupted before its end.
//
// Cores is a pool of tokens. The process-wide budget (Process) is shared by
// every search that runs at once: a batch job holds one token per position it
// searches (Cores.HoldBackground), and the tail of the batch, the live panel or
// a lone server request picks up whatever tokens are idle through its forks
// (Cores.TryHold), which never wait for one. Nothing ever asks for more
// goroutines than the budget, whatever stacks. A computation on screen claims
// the budget (Cores.Claim): the batch's goroutines park at their next roll and
// lend it their tokens until it ends.
package cores

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// ErrCanceled is what a search interrupted by its context returns. It
// wraps context.Canceled so a caller that only knows contexts recognises it.
var ErrCanceled = fmt.Errorf("search canceled: %w", context.Canceled)

// IsCanceled reports whether err comes from an interrupted search.
func IsCanceled(err error) bool { return errors.Is(err, ErrCanceled) }

// Cores is a budget of goroutines that searches may run on at once.
//
// A visible computation outranks the batches on the cores themselves
// (ADR-0120): while one claims the budget (Claim), a background goroutine
// (one that took its token with HoldBackground and searches with YieldsTo)
// parks at its next roll and lends its token to the claimant. Once the last
// claim has ended and the claimants have given back every token they took
// beyond the budget, the parked goroutines take theirs back together, without
// queueing, and their searches resume where they stopped: nothing computed is
// lost and the budget is never exceeded.
//
// The background never takes a token while a claim is open, nor while parked
// goroutines are waiting to resume: so the background alone never holds more
// than the budget, and the resumption only waits for claimants, which never
// wait for the background.
type Cores struct {
	mu  sync.Mutex
	cap int
	// held tokens are taken; parked of them belong to goroutines parked
	// behind a claim and are lent: held-parked is what runs.
	held, parked int
	// waiters queue for a token in arrival order; one that yields waits
	// out a claim in place, without losing its turn to those behind it.
	waiters []*coreWaiter
	claims  int
	// lift is closed when the parked goroutines resume; nil while none is
	// parked and no claim is open.
	lift chan struct{}
	// forfeit of the parked tokens belong to goroutines their context woke
	// while the token was lent: they unwind without taking it back, so the
	// token stays lent until the next one given back retires it.
	forfeit int
	// claimed mirrors claims > 0 for the roll checkpoint's lock-free read.
	claimed atomic.Bool
	// changed holds one pending signal once a token was taken or given
	// back, so a display follows the budget without polling it.
	changed chan struct{}
}

type coreWaiter struct {
	ready      chan struct{}
	background bool
}

// NewCores is a budget of n tokens, for a component that must stay within a
// core count of its own (the server's AnalysisWorkers); everything else shares
// ProcessCores.
func New(n int) *Cores {
	return &Cores{cap: max(n, 0), changed: make(chan struct{}, 1)}
}

var processCores = sync.OnceValue(func() *Cores { return New(runtime.GOMAXPROCS(0)) })

// ProcessCores is the budget the whole process shares: GOMAXPROCS tokens.
func Process() *Cores { return processCores() }

// Hold blocks until a token is free and takes it, in arrival order, for a job
// that keeps a core busy on its own (one server request, a cell of a visible
// map). release gives it back; call it once.
func (c *Cores) Hold() (release func()) {
	release, _ = c.acquire(context.Background(), false)
	return release
}

// HoldBackground is Hold for a goroutine that yields to visible computations
// (one position of a batch): it is not served while a claim is open or parked
// goroutines wait to resume, so a batch starts no position on a core the
// claimant was lent. It gives up once ctx is done and returns ctx's error,
// holding nothing.
func (c *Cores) HoldBackground(ctx context.Context) (release func(), err error) {
	return c.acquire(ctx, true)
}

func (c *Cores) acquire(ctx context.Context, background bool) (func(), error) {
	c.mu.Lock()
	w := &coreWaiter{ready: make(chan struct{}), background: background}
	c.waiters = append(c.waiters, w)
	c.grantLocked()
	c.mu.Unlock()
	select {
	case <-w.ready:
	case <-ctx.Done():
		c.mu.Lock()
		if i := slices.Index(c.waiters, w); i >= 0 {
			c.waiters = slices.Delete(c.waiters, i, i+1)
			c.mu.Unlock()
			return nil, ctx.Err()
		}
		c.mu.Unlock()
		c.give() // granted meanwhile: hand it on
		return nil, ctx.Err()
	}
	c.signal()
	var once sync.Once
	return func() { once.Do(c.give) }, nil
}

// backgroundBarredLocked reports that the background may take no token: a
// claim is open, or parked goroutines are still to resume.
func (c *Cores) backgroundBarredLocked() bool { return c.claims > 0 || c.parked > 0 }

// grantLocked resumes the parked goroutines once no claim is open and the
// claimants are back within the budget, then hands free tokens to the
// waiters in order, passing over the background ones while they are barred.
// While goroutines wait to resume, nobody else is served: the tokens freeing
// up are theirs.
func (c *Cores) grantLocked() {
	if c.claims == 0 && c.lift != nil {
		if c.parked > 0 && c.held > c.cap {
			return
		}
		c.parked, c.forfeit = 0, 0
		close(c.lift)
		c.lift = nil
	}
	kept := c.waiters[:0]
	for _, w := range c.waiters {
		if c.held-c.parked < c.cap && (!w.background || !c.backgroundBarredLocked()) {
			c.held++
			close(w.ready)
			continue
		}
		kept = append(kept, w)
	}
	clear(c.waiters[len(kept):])
	c.waiters = kept
}

// Claim gives the computation on screen precedence over the background until
// release (once; later calls do nothing): background goroutines park at their
// next roll and their tokens go to the claimant's forks and Holds. Claims
// stack; the background resumes after the last one is released.
func (c *Cores) Claim() (release func()) {
	c.mu.Lock()
	if c.lift == nil {
		c.lift = make(chan struct{})
	}
	c.claims++
	c.claimed.Store(true)
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			c.claims--
			if c.claims == 0 {
				c.claimed.Store(false)
			}
			c.grantLocked()
			c.mu.Unlock()
			c.signal()
		})
	}
}

// Yield is what a background search calls between two steps: it parks a
// goroutine that holds a token (HoldBackground) while a claim is open, until the
// parked goroutines resume or done (its search's context) fires. Its token stays
// counted as held, lent meanwhile: on resuming it takes no token, so a parked
// helper never waits for one the fork that lent it holds. Woken by done, it
// returns ErrCanceled and its search must unwind without evaluating anything
// more: it does so at once, on no core of the budget, its token staying lent to
// the claimant (forfeit).
func (c *Cores) Yield(done <-chan struct{}) error {
	if !c.claimed.Load() {
		return nil
	}
	c.mu.Lock()
	if c.claims == 0 {
		c.mu.Unlock()
		return nil
	}
	lift := c.lift
	c.parked++
	c.grantLocked()
	c.mu.Unlock()
	c.signal()
	select {
	case <-lift:
		return nil
	case <-done:
		c.mu.Lock()
		if c.lift == lift {
			c.forfeit++
		}
		c.mu.Unlock()
		return ErrCanceled
	}
}

// Cap is the number of tokens of the budget, fixed when it was made (for
// ProcessCores, GOMAXPROCS at first use, whatever it has become since).
func (c *Cores) Cap() int { return c.cap }

// InUse is the number of tokens running at this instant: a token lent by a
// parked goroutine counts once, for the claimant that uses it.
func (c *Cores) InUse() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.held - c.parked
}

// Counts is the budget at one instant: the tokens taken, those of them parked
// behind a claim and lent, and the goroutines queued for one.
func (c *Cores) Counts() (held, parked, waiting int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.held, c.parked, len(c.waiters)
}

// Changed receives once after the tokens taken have changed, however many
// changes happened since it was last read: a reader that reads InUse after
// it misses no final state.
func (c *Cores) Changed() <-chan struct{} { return c.changed }

// signal never waits: a pending signal already covers this change.
func (c *Cores) signal() {
	select {
	case c.changed <- struct{}{}:
	default:
	}
}

// tryTake never waits and never overtakes a waiter: tokens are granted the
// moment they free up, so a free token has no eligible waiter. A background
// fork (one whose searcher yields) takes none while the background is barred.
func (c *Cores) tryTake(background bool) bool {
	c.mu.Lock()
	if c.held-c.parked >= c.cap || (c.claims == 0 && c.parked > 0) || (background && c.backgroundBarredLocked()) {
		c.mu.Unlock()
		return false
	}
	c.held++
	c.mu.Unlock()
	c.signal()
	return true
}

// TryHold is Hold for a fork: it takes a token only if one is
// free, none for a background fork while a visible computation claims the
// budget. release gives it back; call it once.
func (c *Cores) TryHold(background bool) (release func(), ok bool) {
	if !c.tryTake(background) {
		return nil, false
	}
	return c.give, true
}

func (c *Cores) give() {
	c.mu.Lock()
	c.held--
	if c.forfeit > 0 {
		// A forfeited token is still run by the claimant: the first one
		// given back, whoever's, retires it, so what runs never grows.
		c.forfeit--
		c.parked--
	}
	c.grantLocked()
	c.mu.Unlock()
	c.signal()
}
