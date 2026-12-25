package database

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

// Transcriptions (ADR-0045, ADR-0057): a façade over transcription.Service,
// the one implementation the desktop, the CLI and the daemon share. The
// desktop is one user in one process: its sessions never expire, and its
// gestures name no revision, so the session's own is the expectation and a
// write still fails if anything else moved the row.

// TranscriptionSummary is one line of the drafts list. Its facts are decoded
// from the document rather than duplicated in columns that could drift.
type TranscriptionSummary struct {
	ID            int64  `json:"id"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	FormatVersion string `json:"format_version"`
	// MatchID is the Match this draft has already produced, 0 while it has
	// produced none.
	MatchID int64  `json:"match_id"`
	Label   string `json:"label"`

	Player1 string `json:"player1"`
	Player2 string `json:"player2"`
	// MatchLength is 0 for a money session, as in transcript.Header.
	MatchLength int `json:"match_length"`
	ActionCount int `json:"action_count"`
}

// TranscriptionState is what every gesture binding hands back: the row's id
// and the annotated document. The panel derives nothing itself (ADR-0045
// rule 9).
type TranscriptionState struct {
	ID int64 `json:"id"`
	// Revision advances with every write of the document: the batches of a decoding
	// are for one revision, and worth nothing on another.
	Revision  int64                `json:"revision"`
	Annotated transcript.Annotated `json:"annotated"`
	// CanUndo and CanRedo are the two sides of the session's stack, which is
	// in memory and nowhere else (ADR-0045 rule 1): they are false again the
	// moment the application is restarted, and that is the promise, not a gap.
	CanUndo bool `json:"can_undo"`
	CanRedo bool `json:"can_redo"`
	// Moved is the gesture an undo took back or a redo gave again, "" after any other.
	Moved string `json:"moved"`
	// Conflict: another writer changed the draft, the gesture was NOT
	// recorded, and this is the draft as it now stands, its undo stack reset.
	// The panel redraws it and says so.
	Conflict bool `json:"conflict"`
}

// transcriptService returns the service over the open library, made on first
// use. Caller holds d.mu; transcriptMu guards the pointer, lock ORDER
// mu -> transcriptMu, and forgetTranscriptSessions takes transcriptMu alone.
//
// forgetTranscriptSessions runs before d.mu is taken, so a call slipping in
// between can make a service on the library about to be replaced; it is
// recognised here by its store and dropped with its sessions, which name rows
// of that library.
func (d *Database) transcriptService() *transcription.Service {
	d.transcriptMu.Lock()
	defer d.transcriptMu.Unlock()
	if d.transcriptSvc != nil && d.transcriptOn != d.store {
		d.transcriptSvc.Forget()
		d.transcriptSvc = nil
	}
	if d.transcriptSvc == nil {
		d.transcriptSvc = transcription.New(d.store, transcription.Options{})
		d.transcriptOn = d.store
	}
	return d.transcriptSvc
}

// withTranscripts runs a read on the service under the read lock, so the
// library cannot be closed or replaced under it.
func (d *Database) withTranscripts(fn func(*transcription.Service) error) error {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return fn(d.transcriptService())
}

// writeTranscripts runs a gesture that may write under the write lock, as
// every other write of the legacy wrapper does.
func (d *Database) writeTranscripts(fn func(*transcription.Service) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.db == nil {
		return fmt.Errorf("no database is currently open")
	}
	return fn(d.transcriptService())
}

// ListTranscriptions returns the drafts, most recently updated first.
func (d *Database) ListTranscriptions() ([]TranscriptionSummary, error) {
	var out []TranscriptionSummary
	err := d.withTranscripts(func(svc *transcription.Service) error {
		rows, err := svc.List(context.Background(), "")
		for _, r := range rows {
			out = append(out, TranscriptionSummary{
				ID: r.ID, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, FormatVersion: r.FormatVersion,
				MatchID: r.MatchID, Label: r.Label, Player1: r.Player1, Player2: r.Player2,
				MatchLength: r.MatchLength, ActionCount: r.ActionCount,
			})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []TranscriptionSummary{}
	}
	return out, nil
}

// CreateTranscription opens a new draft and returns it, ready to type into.
func (d *Database) CreateTranscription(header transcript.Header) (*TranscriptionState, error) {
	return d.transcriptState(func(svc *transcription.Service) (*transcription.State, error) {
		return svc.Create(context.Background(), "", header)
	})
}

// OpenTranscription loads a draft and returns it replayed in full, Cursor at
// the end of the document; a draft already open keeps its session.
func (d *Database) OpenTranscription(id int64) (*TranscriptionState, error) {
	return d.transcriptState(func(svc *transcription.Service) (*transcription.State, error) {
		return svc.Open(context.Background(), "", id)
	})
}

// ApplyTranscriptionGesture records one gesture and returns the draft. When
// another writer changed the draft first, the gesture is not recorded and
// the draft comes back as it now stands, flagged Conflict.
func (d *Database) ApplyTranscriptionGesture(id int64, g transcript.Gesture) (*TranscriptionState, error) {
	// What is typed makes the ranking under way pointless. The assistant's batches
	// come on their own: they would restart a long one for ever.
	if g.Kind != transcript.GestureAssistPropose {
		d.ranking.stop()
	}
	return d.transcriptState(func(svc *transcription.Service) (*transcription.State, error) {
		return svc.Apply(context.Background(), "", id, transcription.Expect{}, g)
	})
}

// TranscriptionCandidates lists the plays of the roll being entered in the
// draft's session, both dice typed: every legal play, ranked at ply (the
// transcription depth, 0 to 2) without pruning, as the daemon's
// transcriptions.candidates ranks them. It never waits for a core a batch holds (rankTranscribedPlays). Writes nothing.
//
// The library is held only while the draft is read: beyond 0 ply a bear-off can
// fill an exact table for seconds, which a gesture waiting for the write lock would
// sit through. The next gesture, or the next call, ends the ranking instead, and
// the overtaken call returns an error analyst.IsCanceled recognises.
func (d *Database) TranscriptionCandidates(id int64, ply int) (*transcription.Candidates, error) {
	return d.transcriptionCandidates(id, ply, rankTranscribedPlays)
}

// playRanking ranks the plays of a position with a match equity table.
type playRanking func(ctx context.Context, pos domain.Position, met *engine.MET, ply int) ([]domain.CheckerMove, error)

func (d *Database) transcriptionCandidates(id int64, ply int, rank playRanking) (*transcription.Candidates, error) {
	ctx, done := d.ranking.begin()
	defer done()
	var pos domain.Position
	var met *engine.MET
	err := d.withTranscripts(func(svc *transcription.Service) (err error) {
		if pos, err = svc.CandidatePosition(ctx, "", id, ""); err != nil {
			return err
		}
		_, met, err = mets.Current(ctx, d.store, "")
		return err
	})
	if err != nil {
		return nil, err
	}
	out := transcription.RankCandidates(ctx, pos, ply, func(ctx context.Context, pos domain.Position, ply int) ([]domain.CheckerMove, error) {
		return rank(ctx, pos, met, ply)
	})
	if ctx.Err() != nil {
		return nil, cores.ErrCanceled
	}
	return out, nil
}

// latest is a computation of which only the last one asked is wanted.
type latest struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

// begin ends the computation under way and starts the next; done releases it.
func (l *latest) begin() (ctx context.Context, done func()) {
	ctx, cancel := context.WithCancel(context.Background())
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cancel != nil {
		l.cancel()
	}
	l.cancel = cancel
	return ctx, cancel
}

// stop ends the computation under way, if any.
func (l *latest) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
}

// ReadTranscribedPlay says which play of a typed roll the video shows, from what
// the webview read on its pictures (ADR-0126). It touches neither the library
// nor the draft: the panel selects the play, by an ordinary gesture.
func (d *Database) ReadTranscribedPlay(r assist.PlayRequest) (assist.PlayAnswer, error) {
	return assist.ReadPlay(r)
}

// TranscriptionEvents finds the rolls in what the webview read of a video's dice:
// its second pass reads the board at rest before each. trace is the JSON of an
// assist.Trace, its rests left out.
func (d *Database) TranscriptionEvents(trace string) ([]assist.Event, error) {
	t, err := assist.ParseTrace([]byte(trace))
	if err != nil {
		return nil, err
	}
	return t.Events()
}

// AssistTranscription is transcription.Service.Assist on the open library: the
// Propositions the trace of a draft's video gives from a slot on. The library is
// held only while the draft is read, not while the video is decoded. A function, not
// a method: the webview binds every method of Database, and cannot iterate.
func AssistTranscription(ctx context.Context, d *Database, id int64, r transcription.AssistRequest) (iter.Seq2[transcription.AssistBatch, error], error) {
	var out iter.Seq2[transcription.AssistBatch, error]
	err := d.withTranscripts(func(svc *transcription.Service) error {
		out = svc.Assist(ctx, "", id, r, assist.OnCores(cores.Process()))
		return nil
	})
	return out, err
}

// candidateEvaluators keeps the evaluators of rankTranscribedPlays, by depth.
var candidateEvaluators [transcription.MaxCandidatePly + 1]sync.Pool

// rankTranscribedPlays is the desktop's Ranker, on met, the library's current table.
//
// It takes no token of cores.Process, unlike a search of a batch: waiting for one
// behind a saturating batch would stall a keystroke for a whole deep position,
// whereas a ranking overruns the budget by one goroutine, until the next keystroke
// at most. The daemon does queue it, on its own analysis pool, for tenant fairness.
func rankTranscribedPlays(ctx context.Context, pos domain.Position, met *engine.MET, ply int) ([]domain.CheckerMove, error) {
	s, err := transcription.CandidateSettings(ply)
	if err != nil {
		return nil, err
	}
	pool := &candidateEvaluators[min(max(ply, 0), transcription.MaxCandidatePly)]
	ev, ok := pool.Get().(analyst.Evaluator)
	if !ok {
		if ev, err = s.NewEvaluator(analyst.Budget{}); err != nil {
			return nil, err
		}
	}
	defer pool.Put(ev)
	return transcription.RankPlays(ctx, ev, pos, met, s)
}

// TranscriptionMAT renders the draft as .mat text through the library's own
// renderer. Writes nothing.
func (d *Database) TranscriptionMAT(id int64) (string, error) {
	var text string
	err := d.withTranscripts(func(svc *transcription.Service) (err error) {
		text, err = svc.MAT(context.Background(), "", id)
		return err
	})
	return text, err
}

// CloseTranscription releases the in-memory session only; the draft resumes
// from the drafts list and leaves only by Finish or Abandon (ADR-0045 §2).
func (d *Database) CloseTranscription(id int64) error {
	d.ranking.stop()
	d.transcriptMu.Lock()
	svc := d.transcriptSvc
	d.transcriptMu.Unlock()
	if svc != nil {
		_ = svc.Close("", id, "")
	}
	return nil
}

// AbandonTranscription deletes the draft without a Match (ADR-0045 §3); the
// caller confirms beforehand.
func (d *Database) AbandonTranscription(id int64) error {
	return d.writeTranscripts(func(svc *transcription.Service) error {
		return svc.Abandon(context.Background(), "", id, transcription.Expect{})
	})
}

// SuggestTranscriptionMatFilename is the default file name of a draft's .mat.
func (d *Database) SuggestTranscriptionMatFilename(id int64) (string, error) {
	var name string
	err := d.withTranscripts(func(svc *transcription.Service) (err error) {
		name, err = svc.SuggestMATFilename(context.Background(), "", id)
		return err
	})
	return name, err
}

// ExportTranscriptionMAT writes the draft's .mat to outputPath.
func (d *Database) ExportTranscriptionMAT(id int64, outputPath string) error {
	text, err := d.TranscriptionMAT(id)
	if err != nil {
		return err
	}
	return os.WriteFile(outputPath, []byte(text), 0o644)
}

// transcriptState runs a gesture that opens or changes a draft under the
// write lock. A conflict carrying the fresh draft is handed back as that
// draft, flagged, rather than as an error the panel could only print.
func (d *Database) transcriptState(fn func(*transcription.Service) (*transcription.State, error)) (*TranscriptionState, error) {
	var st *transcription.State
	err := d.writeTranscripts(func(svc *transcription.Service) (err error) {
		st, err = fn(svc)
		return err
	})
	if fresh := conflictState(err); fresh != nil {
		return fresh, nil
	}
	if err != nil {
		return nil, err
	}
	return &TranscriptionState{ID: st.ID, Revision: st.Revision, Annotated: st.Annotated, CanUndo: st.CanUndo, CanRedo: st.CanRedo, Moved: string(st.Moved)}, nil
}

// conflictState is the fresh draft a conflict carries, flagged Conflict, or
// nil when err is not such a conflict.
func conflictState(err error) *TranscriptionState {
	var stale *transcription.StaleError
	if !errors.As(err, &stale) || stale.State == nil {
		return nil
	}
	st := stale.State
	return &TranscriptionState{ID: st.ID, Revision: st.Revision, Annotated: st.Annotated, CanUndo: st.CanUndo, CanRedo: st.CanRedo, Conflict: true}
}

// forgetTranscriptSessions drops every open draft when the handle is replaced
// or closed, BEFORE d.mu is taken; otherwise a row id of the previous library
// would answer for the next one.
func (d *Database) forgetTranscriptSessions() {
	d.ranking.stop()
	d.transcriptMu.Lock()
	defer d.transcriptMu.Unlock()
	if d.transcriptSvc != nil {
		d.transcriptSvc.Forget()
	}
	d.transcriptSvc = nil
	d.transcriptOn = nil
}
