package sqlshared

import (
	"context"
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// blockingRun stands for a reference read that lasts until it is cancelled.
func blockingRun(ctx context.Context, _ func(float64)) (*storage.CategoryReference, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func readyRun(context.Context, func(float64)) (*storage.CategoryReference, error) {
	return &storage.CategoryReference{}, nil
}

// A reference asked for under a newer state cancels the one still computed
// under the older state of the same library and scope: the full reads do not
// pile up while an import writes.
func TestReferenceJobsNewerStateCancelsOlder(t *testing.T) {
	var jobs referenceJobs
	bg := NewBackground()
	defer bg.Stop()
	ctx := context.Background()
	old := jobs.start(ctx, bg, "", "epoch-1", blockingRun)
	other := jobs.start(ctx, bg, "other scope", "epoch-1", blockingRun)
	newer := jobs.start(ctx, bg, "", "epoch-2", readyRun)
	<-old.done
	if !errors.Is(old.err, context.Canceled) {
		t.Fatalf("older job ended with %v; want cancelled", old.err)
	}
	<-newer.done
	if newer.err != nil {
		t.Fatalf("newer job: %v", newer.err)
	}
	if got := jobs.start(ctx, bg, "", "epoch-2", blockingRun); got != newer {
		t.Error("the newer job is not the one found under its state")
	}
	select {
	case <-other.done:
		t.Error("another scope's job was cancelled")
	default:
	}
}

// A job cancelled when its library is closed is not kept: the library opened
// again (a vacuum swaps the file and reopens it) computes afresh instead of
// finding the cancellation.
func TestReferenceJobsCancelledJobNotKept(t *testing.T) {
	var jobs referenceJobs
	ctx := context.Background()
	closed := NewBackground()
	j := jobs.start(ctx, closed, "", "epoch-1", blockingRun)
	closed.Stop()
	<-j.done
	if jobs.start(ctx, closed, "", "epoch-1", readyRun) != nil {
		t.Error("a closed library started a job")
	}
	reopened := NewBackground()
	defer reopened.Stop()
	again := jobs.start(ctx, reopened, "", "epoch-1", readyRun)
	<-again.done
	if again.err != nil {
		t.Fatalf("after reopening: %v", again.err)
	}
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	for slot := range jobs.jobs {
		if slot.bg == closed {
			t.Error("the closed library's job is still listed")
		}
	}
}
