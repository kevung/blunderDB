package structure

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/document/internal/trace"
)

// Forker are pages that several goroutines can read at once, each through
// its own fork. A fork's pages are the same as the original's, decoded
// under ctx.
type Forker interface {
	Pages
	Fork(ctx context.Context) Pages
}

// ahead reads the pages of a document ahead of the reader, on workers of
// their own, and hands them over one after the other in the pages' order:
// what the reader does with a page never depends on how many read them.
//
// A worker takes a place in the window before it takes a page, so the pages
// being read or waiting are always the next ones the reader asks for: it
// never waits on a page that no worker will read.
type ahead struct {
	pages   Pages
	cal     *calibration
	n       int
	workers int
	geo     atomic.Pointer[geometry]
	done    []chan pageResult // nil when the pages are read on the reader's goroutine
	window  chan struct{}
	next    atomic.Int64
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

type pageResult struct {
	rp  *readPage
	err error
}

// lookahead starts reading pages on workers goroutines (each with its own
// fork of pages) when pages can be forked and workers is more than one;
// otherwise each page is read when the reader asks for it. stop must be
// called once the reading is over.
func lookahead(ctx context.Context, pages Pages, cal *calibration, workers int) *ahead {
	a := &ahead{pages: pages, cal: cal, n: pages.Len()}
	f, ok := pages.(Forker)
	if !ok || workers < 2 || a.n < 2 {
		return a
	}
	workers = min(workers, a.n)
	a.workers = workers
	ctx, a.cancel = context.WithCancel(ctx)
	a.done = make([]chan pageResult, a.n)
	for i := range a.done {
		a.done[i] = make(chan pageResult, 1)
	}
	// Twice as many places as workers: a worker finishing a page finds the
	// next one free while the reader is still on an earlier, slower page.
	a.window = make(chan struct{}, 2*workers)
	for range workers {
		a.wg.Add(1)
		go a.work(ctx, f.Fork(ctx))
	}
	return a
}

func (a *ahead) work(ctx context.Context, pages Pages) {
	defer a.wg.Done()
	for {
		select {
		case a.window <- struct{}{}:
		case <-ctx.Done():
			return
		}
		i := int(a.next.Add(1) - 1)
		if i >= a.n {
			return
		}
		rp, err := readPageAt(pages, i, a.cal)
		if err == nil {
			if g := a.geo.Load(); g != nil {
				rp.readBoards(*g, i)
			}
		}
		a.done[i] <- pageResult{rp, err}
	}
}

// page returns page i, read; the pages are asked for in order, each once.
func (a *ahead) page(i int) (*readPage, error) {
	if a.done == nil {
		return readPageAt(a.pages, i, a.cal)
	}
	r := <-a.done[i]
	<-a.window
	return r.rp, r.err
}

// learned gives the workers the geometry the boards are read with, so that
// the pages read from now on come with their boards, and reads those of the
// pages already read (read) at once on as many goroutines as there are
// workers.
func (a *ahead) learned(geo geometry, read map[int]*readPage) {
	a.geo.Store(&geo)
	if a.workers < 2 {
		return
	}
	var is []int
	for i := range read {
		is = append(is, i)
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(a.workers, len(is)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := int(next.Add(1) - 1); k < len(is); k = int(next.Add(1) - 1) {
				read[is[k]].readBoards(geo, is[k])
			}
		}()
	}
	wg.Wait()
}

// stop cancels the pages still being read and waits for the workers.
func (a *ahead) stop() {
	if a.cancel == nil {
		return
	}
	a.cancel()
	a.wg.Wait()
}

// readBoards reads the checkers of the page's zones with the document's
// geometry, unless they already are.
func (rp *readPage) readBoards(geo geometry, i int) {
	if rp.boards != nil || len(rp.zs) == 0 || rp.pg.Unread != nil {
		return
	}
	t := time.Now()
	rp.boards = make([]boardReading, len(rp.zs))
	for k, z := range rp.zs {
		rp.boards[k] = readBoard(z, geo)
	}
	if trace.On() {
		trace.Event("boards", map[string]any{"page": i + 1, "boards": time.Since(t)})
	}
}

// cornerVote is where the pips are printed, learned under one corner of
// home, and how many diagrams voted for it.
type cornerVote struct {
	slots  []pipSlot
	voters int
}

// pipSlotsOf are the places of the pip counts learned under the corner of
// home that gathers the most voters, the first in corners' order on a tie.
func pipSlotsOf(rds []*boardReading, all [][]printedNumber, cal *calibration, parallel bool) []pipSlot {
	var slots []pipSlot
	voters := 0
	for _, c := range cornerSlots(rds, all, cal, parallel) {
		if c.slots != nil && c.voters > voters {
			slots, voters = c.slots, c.voters
		}
	}
	return slots
}

// cornerSlots learns the places of the pip counts under each of the four
// corners, in their order; at once when parallel, the four relevés reading
// the same readings and writing none.
func cornerSlots(rds []*boardReading, all [][]printedNumber, cal *calibration, parallel bool) []cornerVote {
	out := make([]cornerVote, len(corners))
	learn := func(k int) {
		bare, _ := releve(rds, nil, nil, corners[k], cal)
		out[k].slots, out[k].voters = learnPipSlots(all, bare)
	}
	if !parallel {
		for k := range corners {
			learn(k)
		}
		return out
	}
	var wg sync.WaitGroup
	for k := range corners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			learn(k)
		}()
	}
	wg.Wait()
	return out
}
