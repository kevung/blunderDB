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
	cache   PageCache
	n       int
	workers int
	geo     atomic.Pointer[geometry]
	done    []chan pageResult // nil when the pages are read on the reader's goroutine
	window  chan struct{}
	next    atomic.Int64
	ctx     context.Context // the workers', cancelled by stop or with the reader's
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
func lookahead(ctx context.Context, pages Pages, cal *calibration, workers int, cache PageCache) *ahead {
	a := &ahead{pages: pages, cal: cal, cache: cache, n: pages.Len()}
	f, ok := pages.(Forker)
	if !ok || workers < 2 || a.n < 2 {
		return a
	}
	workers = min(workers, a.n)
	a.workers = workers
	inner, cancel := context.WithCancel(ctx)
	a.ctx, a.cancel = workerContext{inner, ctx}, cancel
	a.done = make([]chan pageResult, a.n)
	for i := range a.done {
		a.done[i] = make(chan pageResult, 1)
	}
	// Twice as many places as workers: a worker finishing a page finds the
	// next one free while the reader is still on an earlier, slower page.
	a.window = make(chan struct{}, 2*workers)
	for range workers {
		a.wg.Add(1)
		go a.work(a.ctx, f.Fork(a.ctx))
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
		// A page taken is always handed over, if only as the reason it
		// was not read: the reader may be waiting for it. A context that
		// says so through Err alone closes no Done: cancelling the
		// workers' own stops the reader waiting for the pages after.
		if err := ctx.Err(); err != nil {
			a.done[i] <- pageResult{nil, err}
			a.cancel()
			return
		}
		rp, err := readPageAt(pages, i, a.cal, a.cache)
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
		return readPageAt(a.pages, i, a.cal, a.cache)
	}
	var r pageResult
	select {
	case r = <-a.done[i]:
	default:
		// The workers may have stopped before taking page i: a
		// cancellation never leaves the reader waiting for it.
		select {
		case r = <-a.done[i]:
		case <-a.ctx.Done():
			return nil, a.ctx.Err()
		}
	}
	<-a.window
	return r.rp, r.err
}

// workerContext is the workers' context: cancelled by stop, and by the
// reader's context, also when that one says so through Err alone.
type workerContext struct {
	context.Context
	reader context.Context
}

func (c workerContext) Err() error {
	if err := c.reader.Err(); err != nil {
		return err
	}
	return c.Context.Err()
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
