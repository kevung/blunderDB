package sqlshared

import (
	"context"
	"sync"
)

// Background is the work a library runs past the call that started it, such
// as the category reference. The storage that owns the connections stops it
// on Close, before closing them: a read left running would hold a connection
// (and, on SQLite, the file) open after the library is closed.
type Background struct {
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	wg     sync.WaitGroup
	closed bool
}

// NewBackground returns a running Background.
func NewBackground() *Background {
	ctx, cancel := context.WithCancel(context.Background())
	return &Background{ctx: ctx, cancel: cancel}
}

// Go runs f in a goroutine, with a context that keeps ctx's values and is
// cancelled by Stop. It reports false, running nothing, once Stop was called.
func (b *Background) Go(ctx context.Context, f func(context.Context)) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return false
	}
	b.wg.Add(1)
	jctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(b.ctx, cancel)
	go func() {
		defer b.wg.Done()
		defer stop()
		defer cancel()
		f(jctx)
	}()
	return true
}

// Stop cancels the running work and waits for it to return.
func (b *Background) Stop() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	b.cancel()
	b.wg.Wait()
}

// backgrounder is implemented by an Execer whose storage owns a Background.
type backgrounder interface {
	Background() *Background
}

// backgroundOf is db's Background, nil for a handle without one (a
// transaction): work started there would outlive the transaction, and nothing
// would stop it.
func backgroundOf(db Execer) *Background {
	if b, ok := db.(backgrounder); ok {
		return b.Background()
	}
	return nil
}

// stopped reports whether Stop was called.
func (b *Background) stopped() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed
}
