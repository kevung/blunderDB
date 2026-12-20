package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

// assistRun is the decoding of a video in flight: one at a time, a new one
// cancelling the old, since a correction makes its Propositions stale.
type assistRun struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	seq    uint64
}

// begin cancels the run in flight and registers a new one; end forgets it, unless a
// newer one took its place.
func (r *assistRun) begin(parent context.Context) (ctx context.Context, end func()) {
	ctx, cancel := context.WithCancel(parent)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
	r.cancel = cancel
	r.seq++
	seq := r.seq
	return ctx, func() {
		cancel()
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.seq == seq {
			r.cancel = nil
		}
	}
}

func (r *assistRun) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
}

// TranscriptionAssistBatch is what a "transcription-assist:batch" event carries. Tag
// echoes StartTranscriptionAssist's: a batch can land after the run that replaced
// its own was started. ID is the draft's.
type TranscriptionAssistBatch struct {
	transcription.AssistBatch
	ID  int64 `json:"id"`
	Tag int   `json:"tag"`
}

// StartTranscriptionAssist decodes the video of a draft in the background,
// cancelling any decoding in flight. request is the JSON of a
// transcription.AssistRequest, the body transcriptions.assist takes without its id.
// It emits "transcription-assist:batch" for each batch, the last one Done, then
// nothing; or "transcription-assist:cancelled", or "transcription-assist:error"
// with a message, each carrying tag. The webview records the batches.
func (a *App) StartTranscriptionAssist(id int64, request string, tag int) error {
	var r transcription.AssistRequest
	if err := json.Unmarshal([]byte(request), &r); err != nil {
		return fmt.Errorf("reading the request: %w", err)
	}
	ctx, end := a.assistRun.begin(a.batchCtx())
	go func() {
		defer recoverBackground(a.ctx, "transcription assist")
		defer end()
		defer a.beginVisibleComputation()()
		err := assistTranscription(ctx, a.db, id, r, func(b transcription.AssistBatch) {
			a.emitBatch("transcription-assist:batch", TranscriptionAssistBatch{AssistBatch: b, ID: id, Tag: tag})
		})
		switch {
		case ctx.Err() != nil:
			a.emitBatch("transcription-assist:cancelled", map[string]int{"tag": tag})
		case err != nil:
			a.emitBatch("transcription-assist:error", map[string]any{"message": err.Error(), "tag": tag})
		}
	}()
	return nil
}

// CancelTranscriptionAssist stops the decoding in flight, if any.
func (a *App) CancelTranscriptionAssist() { a.assistRun.stop() }

func assistTranscription(ctx context.Context, db *database.Database, id int64, r transcription.AssistRequest, emit func(transcription.AssistBatch)) error {
	batches, err := database.AssistTranscription(ctx, db, id, r)
	if err != nil {
		return err
	}
	for b, err := range batches {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		emit(b)
	}
	return nil
}
