// SPDX-License-Identifier: MIT

package grebe

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
)

// decided is every bit of the answer to a position at Smart.
func decided(e *Evaluator, xgid string, t testing.TB) (string, error) {
	p, dp := mustPosition(t, xgid)
	if dp.Dice[0] == 0 {
		d, ok, err := e.Cube(&p)
		return fmt.Sprintf("%x %v", d, ok), err
	}
	c, err := e.CheckerAt(Smart, &p, dp.Dice[0], dp.Dice[1])
	return fmt.Sprintf("%x", c), err
}

// untiled is s as a machine without the tiled kernel holds it.
func untiled(s *shared) *shared { return &shared{net: s.net, one: s.one, two: s.two} }

var parallelPositions = []string{
	"XGID=-b----E-C---eE---c-e----B-:0:0:1:41:0:0:0:5:10",
	"XGID=-b----E-C---eE---c-e----B-:0:0:1:00:2:1:0:7:10",
	"XGID=-AACC-C--------ba-c-aa-ca-:2:1:1:32:2:3:0:11:10",
}

// Neither the cores, nor the cache, nor the tiled kernel may move a bit. The
// answer wanted comes from one goroutine, gammonnet's kernel, and a cache of one
// leaf, too small to answer anything but an immediate repeat.
func TestCoresAndCacheKeepEveryBit(t *testing.T) {
	positions := parallelPositions
	if testing.Short() {
		positions = positions[1:2]
	}
	for _, xgid := range positions {
		bare := newTestEvaluator(t)
		bare.cache = newLeafCache(0)
		bare.shared = untiled(bare.shared)
		p, dp := mustPosition(t, xgid)
		var want string
		if dp.Dice[0] == 0 {
			d, ok, err := bare.Cube(&p)
			want = fmt.Sprintf("%x %v", d, ok)
			if err != nil {
				t.Fatal(err)
			}
		} else {
			c, err := bare.checker(&p, dp.Dice[0], dp.Dice[1], 2, checkerEfficiency, nil)
			want = fmt.Sprintf("%x", c)
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, n := range []int{0, 2, 15} {
			e := newTestEvaluator(t)
			c := cores.New(n)
			e.SetCores(c, false)
			for range 2 {
				if got, err := decided(e, xgid, t); err != nil || got != want {
					t.Errorf("%s with %d helpers (%v): %s, want %s", xgid, n, err, got, want)
				}
				if e.asked != bare.asked {
					t.Errorf("%s with %d helpers: %d leaves, want %d", xgid, n, e.asked, bare.asked)
				}
				e.leafCounts = leafCounts{}
			}
			if (e.LentTime() > 0) != (n > 0) || c.InUse() != 0 {
				t.Errorf("%d helpers worked %v and kept %d tokens", n, e.LentTime(), c.InUse())
			}
		}
	}
}

// One goroutine's checkpoint stops them all, with that error, and the evaluator
// then answers as one never interrupted.
func TestForkedDecisionIsCancelled(t *testing.T) {
	xgid := parallelPositions[1]
	want, err := decided(newTestEvaluator(t), xgid, t)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []int64{1, 40, 200} {
		e := newTestEvaluator(t)
		c := cores.New(7)
		e.SetCores(c, true)
		var calls atomic.Int64
		// The error is given once: the others must not need their own.
		e.SetCheckpoint(func() error {
			if calls.Add(1) == at {
				return context.Canceled
			}
			return nil
		})
		if _, err := decided(e, xgid, t); !errors.Is(err, context.Canceled) {
			t.Errorf("cancelled at checkpoint %d: %v", at, err)
		}
		if n := calls.Load(); n > at+8 {
			t.Errorf("cancelled at checkpoint %d, still running at %d", at, n)
		}
		if c.InUse() != 0 {
			t.Errorf("cancelled at checkpoint %d: %d tokens kept", at, c.InUse())
		}
		if got, err := decided(e, xgid, t); err != nil || got != want {
			t.Errorf("cancelled at checkpoint %d: then %s (%v), want %s", at, got, err, want)
		}
	}
}

// The tiled kernel and gammonnet's are one arithmetic, whatever shares the batch.
func TestTilesAreGammonnets(t *testing.T) {
	e := newTestEvaluator(t)
	if e.tiles == nil {
		t.Skip("no tiled kernel here")
	}
	plain := newTestEvaluator(t)
	plain.shared = untiled(e.shared)
	n := 0
	for i, a := range readLines[wireAnswer](t, "recorded.jsonl.gz") {
		p, _ := mustPosition(t, a.XGID)
		encode(&p.board, i%2, &e.x[n])
		if n++; n < 1+i%leafBatch {
			continue
		}
		plain.x = e.x
		if err := errors.Join(e.network(n), plain.network(n)); err != nil {
			t.Fatal(err)
		}
		for r := range n {
			if e.y[r] != plain.y[r] {
				t.Fatalf("row %d of %d: %x, want %x", r, n, e.y[r], plain.y[r])
			}
		}
		n = 0
	}
}

// Claims opened and closed through a forked background search park it again and
// again, and move no bit of its answer.
func TestRepeatedClaimsKeepEveryBit(t *testing.T) {
	xgid := parallelPositions[1]
	want, err := decided(newTestEvaluator(t), xgid, t)
	if err != nil {
		t.Fatal(err)
	}
	c := cores.New(3)
	release, err := c.HoldBackground(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	e := newTestEvaluator(t)
	e.SetCores(c, true)
	e.SetCheckpoint(func() error { return c.Yield(nil) })
	type answer struct {
		got string
		err error
	}
	done := make(chan answer, 1)
	go func() {
		got, err := decided(e, xgid, t)
		release()
		done <- answer{got, err}
	}()
	parks := 0
	for {
		end := c.Claim()
		// Parked, or finished before it met the claim.
		for {
			if _, parked, _ := c.Counts(); parked > 0 {
				parks++
				break
			}
			select {
			case a := <-done:
				end()
				if a.err != nil || a.got != want {
					t.Errorf("%s (%v), want %s", a.got, a.err, want)
				}
				if parks < 2 {
					t.Errorf("parked %d times: the claims reached nothing", parks)
				}
				if c.InUse() != 0 {
					t.Errorf("%d tokens kept", c.InUse())
				}
				return
			case <-c.Changed():
			}
		}
		end()
	}
}
