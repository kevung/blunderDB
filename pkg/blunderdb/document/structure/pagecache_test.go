package structure

import (
	"context"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
)

// memCache is a PageCache in memory.
type memCache struct {
	mu    sync.Mutex
	pages map[int][]byte
}

func (c *memCache) Load(i int) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.pages[i]
	return d, ok
}

func (c *memCache) Store(i int, d []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pages[i] = d
}

// loggedPages count the loads of each page.
type loggedPages struct {
	memPages
	loads []atomic.Int64
}

func (l *loggedPages) Fork(context.Context) Pages { return l }

func (l *loggedPages) Page(i int) (Page, error) {
	l.loads[i].Add(1)
	return l.memPages.Page(i)
}

// TestReadCachedResumed: a reading cancelled, then started again on its
// cache, gives the result of a reading carried through at once. Stopped
// after the checker was learned, it loads none of the pages it read; stopped
// while it was being learned, it read their boards under a geometry learned
// on too few diagrams, and loads them again.
func TestReadCachedResumed(t *testing.T) {
	if raceEnabled {
		t.Skip("five readings of a long book: tenfold under the race detector")
	}
	src := longBook(t)
	want, err := ReadParallel(context.Background(), src, nil, nil, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	var cache *memCache
	for _, c := range []struct {
		workers, stop int
		learned       bool
	}{{1, 4, false}, {4, src.Len() - 1, true}} {
		cache = &memCache{pages: map[int][]byte{}}
		ctx, cancel := context.WithCancel(context.Background())
		part, err := ReadCached(ctx, src, nil, func(done, _ int) {
			if done == c.stop {
				cancel()
			}
		}, nil, c.workers, cache, nil)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if len(cache.pages) != part.Read || part.Read == 0 || part.Read == src.Len() {
			t.Fatalf("%+v: %d pages cached, %d read of %d", c, len(cache.pages), part.Read, src.Len())
		}
		pages := &loggedPages{memPages: src, loads: make([]atomic.Int64, src.Len())}
		got, err := ReadCached(context.Background(), pages, nil, nil, nil, c.workers, cache, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%+v: the resumed reading differs", c)
		}
		for i := range part.Read {
			if n := pages.loads[i].Load(); c.learned && n != 0 {
				t.Errorf("%+v: page %d cached but loaded %d times", c, i+1, n)
			}
		}
	}
	checkDamageRefused(t, cache.pages[0])
}

// checkDamageRefused: a page cut or changed is refused; one whole gives back
// what it kept.
func checkDamageRefused(t *testing.T, data []byte) {
	t.Helper()
	rp, err := decodePage(data)
	if err != nil || len(rp.zs) == 0 || rp.boards == nil || rp.holes == nil || rp.geo == nil {
		t.Fatalf("page 1: %v, %+v", err, rp)
	}
	for _, bad := range [][]byte{nil, data[:len(data)-1], append([]byte("bdp0"), data[4:]...)} {
		if _, err := decodePage(bad); err == nil {
			t.Errorf("%d bytes decoded", len(bad))
		}
	}
	flipped := append([]byte(nil), data...)
	flipped[len(flipped)/2] ^= 1
	if _, err := decodePage(flipped); err == nil {
		t.Error("a changed byte decoded")
	}
	whole, err := encodePage(rp)
	if err != nil {
		t.Fatal(err)
	}
	if back, err := decodePage(whole); err != nil || !reflect.DeepEqual(back, rp) {
		t.Fatalf("a page encoded again: %v", err)
	}
}
