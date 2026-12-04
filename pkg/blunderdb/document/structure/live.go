package structure

import (
	"sync"
	"time"
)

// liveGap is the least time between the end of a partial assembly and the
// start of the next; each waits as well twice as long as the last took, so
// that the partial results never take more than a third of a processor
// from the reading.
var liveGap = time.Second

// LiveInline runs each partial assembly in the reading's goroutine, with
// no gap: the reading then delivers one after each page that adds a
// diagram, for a test that counts them.
var LiveInline = false

// liveReader assembles, while the reading goes on, the pages read so far.
// Each page is kept as an encoded copy (pageSnapshot) once its boards are
// read: a partial assembly decodes its own copies, so it shares nothing
// with the reading, whose result is the same with it or without.
//
// What a partial result says of a diagram is provisional: the figures of
// the document (readNumbers), the places of its pip counts, the colours of
// its checkers, its direction of play and its contexts are learned on every
// diagram read, so a page read later may change them. The checker's shape
// is not among them: it is learned before the first partial result.
type liveReader struct {
	on      func(*Result)
	geo     geometry
	cal     *calibration
	workers int

	// Read by the reading's goroutine only.
	pages    []snapshot
	failed   []PageError
	rejected int
	diagrams int

	mu     sync.Mutex
	busy   bool
	closed bool
	next   time.Time
	sent   int
}

// snapshot is page page of the document, encoded by pageSnapshot.
type snapshot struct {
	page int
	data []byte
}

// startLive is nil, and every method a no-op, when on is nil.
func startLive(on func(*Result), geo geometry, cal *calibration, workers int) *liveReader {
	if on == nil {
		return nil
	}
	return &liveReader{on: on, geo: geo, cal: cal, workers: workers}
}

func (l *liveReader) unread(i int, err error) {
	if l != nil {
		l.failed = append(l.failed, PageError{i, err})
	}
}

// add keeps page rp, its boards read under geo. A page that does not
// encode is left out of the partial results, never out of the reading's.
func (l *liveReader) add(i int, rp *readPage, geo geometry) {
	if l == nil {
		return
	}
	l.rejected += rp.rejected
	if len(rp.zs) == 0 {
		return
	}
	data, err := pageSnapshot(rp, geo)
	if err != nil {
		return
	}
	l.pages = append(l.pages, snapshot{i, data})
	l.diagrams += len(rp.zs)
}

// offer starts the assembly of the read pages, the first read pages of
// the document, when there is something new to show, none is running and
// the gap since the last one is over.
func (l *liveReader) offer(read int) {
	if l == nil {
		return
	}
	l.mu.Lock()
	if l.busy || l.closed || l.diagrams == l.sent || !LiveInline && time.Now().Before(l.next) {
		l.mu.Unlock()
		return
	}
	l.busy, l.sent = true, l.diagrams
	l.mu.Unlock()
	// The slices only grow past what is taken here: their first elements
	// are never written again.
	pages := l.pages[:len(l.pages):len(l.pages)]
	failed := l.failed[:len(l.failed):len(l.failed)]
	rejected := l.rejected
	if LiveInline {
		l.assemble(pages, failed, rejected, read)
		return
	}
	go l.assemble(pages, failed, rejected, read)
}

func (l *liveReader) assemble(pages []snapshot, failed []PageError, rejected, read int) {
	start := time.Now()
	res := &Result{Read: read, Rejected: rejected, Unread: failed}
	var rds []*boardReading
	words := map[int][]Word{}
	for _, p := range pages {
		rp, err := decodePage(p.data)
		if err != nil {
			continue
		}
		rds = rp.readings(p.page, rds)
		if len(rp.pg.Words) > 0 {
			words[p.page] = rp.pg.Words
		}
	}
	if len(rds) > 0 {
		res.Diagrams, res.Profile = assembleDocument(rds, words, l.geo, l.cal, l.workers, startFinish(nil, len(rds)), false)
	}
	took := time.Since(start)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.busy = false
	l.next = time.Now().Add(max(liveGap, 2*took))
	if !l.closed && len(rds) > 0 {
		l.on(res)
	}
}

// close ends the partial results: none is delivered once it returns, and
// one being delivered is over.
func (l *liveReader) close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
}
