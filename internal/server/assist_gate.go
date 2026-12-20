package server

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

// assistWait is how long a decoding waits for the one its tenant already runs: a
// correction closes that one and asks anew at once, before the daemon sees it gone.
var assistWait = 5 * time.Second

// assistGate runs one decoding of a video at a time for each tenant: one holds half a
// gigabyte, and reads its trace outside the shared workers. For the same reason the
// slots bound those of every tenant together.
type assistGate struct {
	mu    sync.Mutex
	held  map[string]chan struct{}
	slots chan struct{}
}

func newAssistGate(slots int) *assistGate {
	return &assistGate{held: map[string]chan struct{}{}, slots: make(chan struct{}, slots)}
}

var assists = newAssistGate(4)

func assistBusy(why string) error {
	return &simulationUnavailable{reason: "assist_busy", retryAfter: busyRetryAfter,
		message: "assist busy: " + why + "; retry shortly"}
}

// acquire takes the tenant's turn, then a slot, or answers a simulationUnavailable:
// busy. The release it returns is called once.
func (g *assistGate) acquire(ctx context.Context, tenant string, wait time.Duration) (func(), error) {
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	for {
		g.mu.Lock()
		running := g.held[tenant]
		if running == nil {
			done := make(chan struct{})
			g.held[tenant] = done
			g.mu.Unlock()
			leave := func() {
				g.mu.Lock()
				defer g.mu.Unlock()
				delete(g.held, tenant)
				close(done)
			}
			select {
			case g.slots <- struct{}{}:
				return func() { <-g.slots; leave() }, nil
			case <-ctx.Done():
				leave()
				return nil, clientGone{ctx.Err()}
			case <-deadline.C:
				leave()
				return nil, assistBusy("the server decodes as many videos as it can")
			}
		}
		g.mu.Unlock()
		select {
		case <-running:
		case <-ctx.Done():
			return nil, clientGone{ctx.Err()}
		case <-deadline.C:
			return nil, assistBusy("this tenant already has a video decoded")
		}
	}
}

// assist answers transcriptions.assist through the gate.
func (s *Server) assist(ctx context.Context, scope string, req transcriptionAssistReq) iterAssist {
	return func(yield func(transcription.AssistBatch, error) bool) {
		release, err := assists.acquire(ctx, scope, assistWait)
		if err != nil {
			yield(transcription.AssistBatch{}, err)
			return
		}
		defer release()
		r := transcription.AssistRequest{At: req.At, Trace: req.Trace, NoPrior: req.NoPrior}
		for b, err := range s.transcripts().Assist(ctx, scope, req.ID, r, s.assistCores(scope)) {
			if err != nil && errors.Is(err, context.Canceled) {
				err = clientGone{err}
			}
			if !yield(b, err) {
				return
			}
		}
	}
}
