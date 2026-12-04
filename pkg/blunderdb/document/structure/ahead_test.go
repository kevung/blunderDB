package structure

import (
	"context"
	"errors"
	"math/rand"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

// forkedPages are pages drawn in memory that workers read at once; loading
// counts the loads in progress.
type forkedPages struct {
	memPages
	loading *atomic.Int64
}

func (f forkedPages) Fork(context.Context) Pages { return f }

func (f forkedPages) Page(i int) (Page, error) {
	f.loading.Add(1)
	defer f.loading.Add(-1)
	return f.memPages.Page(i)
}

// longBook has more diagrams than the shape is learned on, so that pages
// are read after the learning, their boards with them.
func longBook(t *testing.T) memPages {
	r := rand.New(rand.NewSource(5))
	var pages []synthPage
	for range minLearned/2 + 1 {
		o := drawOpts{p: 36, numbering: true, inkPips: true}
		pages = append(pages, synthPage{pos: []synthPos{randomPos(r), randomPos(r)}, opts: []drawOpts{o, o}})
	}
	src, _ := book(t, pages, 3)
	return src
}

// TestReadParallelSameReading: read ahead by several workers, a document
// gives the same result and the same progress, page after page, as read
// one page at a time.
func TestReadParallelSameReading(t *testing.T) {
	src := longBook(t)
	type step struct{ done, diagrams int }
	read := func(workers int) (*Result, []step) {
		var steps []step
		res, err := ReadParallel(context.Background(), forkedPages{src, new(atomic.Int64)}, nil,
			func(done, diagrams int) { steps = append(steps, step{done, diagrams}) },
			// The end of the reading counts its steps alike, as negatives.
			func(done, total, _ int) { steps = append(steps, step{-done, -total}) }, workers)
		if err != nil {
			t.Fatal(err)
		}
		return res, steps
	}
	if raceEnabled {
		// The race detector slows the reading tenfold: the workers are
		// run for it to watch, without the page-by-page reference.
		read(4)
		return
	}
	want, wantSteps := read(1)
	if len(want.Diagrams) <= minLearned {
		t.Fatalf("%d diagrams, want more than %d", len(want.Diagrams), minLearned)
	}
	for _, w := range []int{3, 8} {
		got, steps := read(w)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%d workers: another reading", w)
		}
		if !reflect.DeepEqual(steps, wantSteps) {
			t.Errorf("%d workers: progress %v, want %v", w, steps, wantSteps)
		}
	}
}

// TestReadParallelCancelled: a cancellation keeps the pages handed over
// before it, as one page at a time would, and no worker is still loading
// a page once the reading has returned.
func TestReadParallelCancelled(t *testing.T) {
	src := inkBook(t, 0)
	loading := new(atomic.Int64)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const at = 3
	res, err := ReadParallel(ctx, forkedPages{src, loading}, nil, func(done, _ int) {
		if done == at {
			cancel()
		}
	}, nil, 4)
	if err != nil || res.Read != at || len(res.Diagrams) == 0 {
		t.Fatalf("a cancelled read: %v, want the %d pages handed over", err, at)
	}
	for _, d := range res.Diagrams {
		if d.Page >= at {
			t.Errorf("a diagram of page %d, after the cancellation", d.Page+1)
		}
	}
	if n := loading.Load(); n != 0 {
		t.Errorf("%d pages still loading after the reading returned", n)
	}
}

// cancelledErr is a context cancelled through Err alone: its Done never
// closes.
type cancelledErr struct{ context.Context }

func (cancelledErr) Err() error { return context.Canceled }

// TestLookaheadCancelledNeverWaits: under a context cancelled before the
// workers start, whether through Done or through Err alone, the reader asks
// for every page and is answered at once, with the cancellation.
func TestLookaheadCancelledNeverWaits(t *testing.T) {
	src := inkBook(t, 0)
	cal, err := calibrate(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	for name, ctx := range map[string]context.Context{"Done": done, "Err": cancelledErr{context.Background()}} {
		a := lookahead(ctx, forkedPages{src, new(atomic.Int64)}, cal, 4, nil)
		if a.done == nil {
			t.Fatal("the pages are not read ahead")
		}
		answered := make(chan error)
		go func() {
			var last error
			for i := range a.n {
				if _, err := a.page(i); err != nil {
					last = err
				}
			}
			answered <- last
		}()
		select {
		case err := <-answered:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("%s: the last page answers %v", name, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: the reader still waits for a page", name)
		}
		a.stop()
	}
}
