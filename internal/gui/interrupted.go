package gui

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adrg/xdg"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// The analyses the closing of the application or of their library interrupted
// (ADR-0131). Each has a file on this machine, written when it starts and removed
// when it ends or is cancelled: what is left was interrupted, a crash included. A
// definition is kept, never a progress: its scope gathered anew gives what is
// still to do. Nothing goes into the library.

// interruptedAnalysis is one analysis as its file keeps it. It names nobody: what
// it works on is read again in the library.
type interruptedAnalysis struct {
	// Format is the version of this record; another one is left as it is found.
	Format int `json:"format"`
	// ID is the file's name.
	ID int64 `json:"-"`
	// Library is the file it worked on, and Print what tells that library from
	// another one found at the same path.
	Library  string               `json:"library"`
	Print    database.Fingerprint `json:"print"`
	Scope    batch.Scope          `json:"scope"`
	Settings analyst.Settings     `json:"settings"`
	Kind     jobs.Kind            `json:"kind"`
	// Rollout is analysisSpec.rollout.
	Rollout string `json:"rollout,omitempty"`
	// Record and Left are written when a closing stops the run: what it had
	// done, so that taking it up again reports the whole, and how many
	// positions it still had to go through. A crash leaves them as they were.
	Record *batch.Snapshot `json:"record,omitempty"`
	Left   int             `json:"left,omitempty"`
}

// A rollout has a format of its own: a version that knows none would take its
// file for an evaluation.
const (
	analysisFormat = 1
	rolloutFormat  = 2
)

// spec is what e runs again.
func (e interruptedAnalysis) spec() (analysisSpec, error) {
	s := analysisSpec{scope: e.Scope, kind: e.Kind}
	if e.Rollout != "" {
		return s.rollingOut(e.Rollout)
	}
	var err error
	s.settings, err = chosenSettings(e.Settings, true)
	return s, err
}

// keepInterrupted bounds the folder: libraries never opened again leave theirs.
const keepInterrupted = 32

// analysisLog is that folder, one file an analysis: two instances of the
// application write there without ever rewriting what the other wrote. Without a
// folder it keeps nothing.
type analysisLog struct {
	dir string
	// mu makes a file and its owner one: a file is seen only once its run is over.
	mu sync.Mutex
	// running are the files of this instance's runs under way.
	running map[int64]bool
}

func analysisLogDir() string {
	return filepath.Join(xdg.ConfigHome, "blunderDB", "analyses")
}

func (l *analysisLog) file(id int64) string {
	return filepath.Join(l.dir, strconv.FormatInt(id, 10)+".json")
}

// entries lists what is kept and no run of this instance is at, the oldest first.
// A file it cannot read, damaged or of another version, is passed over and left
// where it is.
func (l *analysisLog) entries() []interruptedAnalysis {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.entriesLocked()
}

func (l *analysisLog) entriesLocked() []interruptedAnalysis {
	if l.dir == "" {
		return nil
	}
	files, err := os.ReadDir(l.dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("analyses: the interrupted ones cannot be listed", "folder", l.dir, "error", err)
	}
	var out []interruptedAnalysis
	for _, f := range files {
		id, err := strconv.ParseInt(strings.TrimSuffix(f.Name(), ".json"), 10, 64)
		if err != nil || f.Name() != strconv.FormatInt(id, 10)+".json" || l.running[id] {
			continue
		}
		raw, err := os.ReadFile(l.file(id))
		if errors.Is(err, os.ErrNotExist) { // struck out by another instance
			continue
		}
		var e interruptedAnalysis
		if err == nil {
			err = json.Unmarshal(raw, &e)
		}
		if err != nil || (e.Format != analysisFormat && e.Format != rolloutFormat) {
			slog.Warn("analyses: an interrupted one cannot be read", "file", l.file(id), "format", e.Format, "error", err)
			continue
		}
		e.ID = id
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b interruptedAnalysis) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// add writes e down as a run under way.
func (l *analysisLog) add(e interruptedAnalysis) (int64, error) {
	e.Format = analysisFormat
	if e.Rollout != "" {
		e.Format = rolloutFormat
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return 0, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return 0, err
	}
	id := time.Now().UnixMicro() // a number JavaScript holds exactly
	f, err := os.OpenFile(l.file(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	for errors.Is(err, os.ErrExist) {
		id++
		f, err = os.OpenFile(l.file(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	}
	if err != nil {
		return 0, err
	}
	_, err = f.Write(raw)
	if err := errors.Join(err, f.Close()); err != nil {
		return 0, errors.Join(err, os.Remove(l.file(id)))
	}
	l.holdLocked(id)
	all := l.entriesLocked()
	for _, old := range all[:max(0, len(all)-keepInterrupted+1)] {
		if err := os.Remove(l.file(old.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return id, err
		}
	}
	return id, nil
}

func (l *analysisLog) holdLocked(id int64) {
	if l.running == nil {
		l.running = map[int64]bool{}
	}
	l.running[id] = true
}

// take gives the entry id to a run, false when there is none left to take.
func (l *analysisLog) take(id int64) (interruptedAnalysis, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	all := l.entriesLocked()
	i := slices.IndexFunc(all, func(e interruptedAnalysis) bool { return e.ID == id })
	if i < 0 {
		return interruptedAnalysis{}, false
	}
	l.holdLocked(id)
	return all[i], true
}

// update rewrites the file of the run id with where it stopped. left < 0 keeps
// the count the file has.
func (l *analysisLog) update(id int64, record *batch.Snapshot, left int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	raw, err := os.ReadFile(l.file(id))
	if err != nil {
		return err
	}
	var e interruptedAnalysis
	if err := json.Unmarshal(raw, &e); err != nil {
		return err
	}
	e.Record = record
	if left >= 0 {
		e.Left = left
	}
	if raw, err = json.Marshal(e); err != nil {
		return err
	}
	// Renamed into place: a process ending here leaves the file whole.
	tmp := l.file(id) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, l.file(id))
}

// release offers id again: its run did not reach its end.
func (l *analysisLog) release(id int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.running, id)
}

func (l *analysisLog) drop(id int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.running, id)
	if err := os.Remove(l.file(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// libraryFile is the path of db's library in one spelling, "" for a library in
// memory.
func libraryFile(db *database.Database) string {
	path := database.OpenPath(db)
	if path == "" || path == ":memory:" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return path
}

// logStart writes run down, before its work: the application may be closed, or
// killed, at any time from here. A run taken up again keeps the file it has.
func (a *App) logStart(ctx context.Context, run *analysisRun, db *database.Database) {
	library := libraryFile(db)
	if run.spec.logged != 0 || a.interrupted.dir == "" || library == "" {
		return
	}
	print, err := database.FingerprintOf(ctx, db, run.spec.scope)
	if errors.Is(err, storage.ErrNotFound) { // an empty library
		return
	}
	if err == nil {
		run.spec.logged, err = a.interrupted.add(interruptedAnalysis{
			Library: library, Print: print, Scope: run.spec.scope, Settings: run.spec.settings, Kind: run.spec.kind, Rollout: run.spec.rollout,
		})
	}
	if err != nil && ctx.Err() == nil {
		slog.Warn("analysis: it will not be offered again if it is interrupted", "error", err)
	}
}

// logEnd strikes run out, or leaves it to be offered when a closing stopped it
// before its end. It comes before the task ends: whoever sees it ended finds the
// list right.
func (a *App) logEnd(run *analysisRun, err error, done, total int) {
	id := run.spec.logged
	if id == 0 {
		return
	}
	if err != nil && run.stop.Load() == stoppedByClosing {
		left := -1
		if total > 0 {
			left = total - done
		}
		if err := a.interrupted.update(id, run.record.Snapshot(), left); err != nil {
			slog.Warn("analysis: what it had done will not be reported when it is taken up again", "error", err)
		}
		a.interrupted.release(id)
		return
	}
	if err := a.interrupted.drop(id); err != nil {
		slog.Warn("analysis: striking it out of the interrupted ones failed", "error", err)
	}
}

// InterruptedAnalysis is an analysis of the library on screen a closing
// interrupted.
type InterruptedAnalysis struct {
	ID     int64          `json:"id"`
	Label  string         `json:"label"`
	Detail AnalysisDetail `json:"detail"`
	// Left is how many positions it still had to go through, 0 when unknown.
	Left int `json:"left"`
}

// InterruptedAnalyses lists what ResumeAnalysis can take up in the library on
// screen, none for one open read-only: another instance may be at it.
func (a *App) InterruptedAnalyses() ([]InterruptedAnalysis, error) {
	out := []InterruptedAnalysis{}
	all := a.interrupted.entries()
	if a.db == nil || len(all) == 0 || a.db.IsReadOnly() {
		return out, nil
	}
	library := libraryFile(a.db)
	for _, e := range all {
		if e.Library != library {
			continue
		}
		same, err := database.SameWork(a.batchCtx(), a.db, e.Scope, e.Print)
		if err != nil {
			return out, err
		}
		if same {
			run := analysisRun{spec: analysisSpec{scope: e.Scope, settings: e.Settings, rollout: e.Rollout}}
			out = append(out, InterruptedAnalysis{ID: e.ID, Label: database.ScopeName(a.batchCtx(), a.db, e.Scope), Detail: run.detail(), Left: e.Left})
		}
	}
	return out, nil
}

// ResumeAnalysis runs an interrupted analysis again over what is still to do,
// in the library on screen, and returns its task's id. It answers
// ErrAnotherLibrary where that library is not the one it worked on, or one of the
// scope's ids names something else there: nothing is written then. The entry
// passes to the new run, which strikes it out at its end.
func (a *App) ResumeAnalysis(id int64) (int64, error) {
	e, ok := a.interrupted.take(id)
	if !ok {
		return 0, jobs.ErrUnknown
	}
	job, err := a.resume(e)
	if err != nil {
		a.interrupted.release(id)
	}
	return job, err
}

func (a *App) resume(e interruptedAnalysis) (int64, error) {
	spec, err := e.spec()
	if err != nil {
		return 0, err
	}
	a.libs.mu.Lock()
	group, db, err := a.borrowLibraryLocked(0)
	a.libs.mu.Unlock()
	if err != nil {
		return 0, err
	}
	opening := database.Opening(db)
	same := libraryFile(db) == e.Library
	if same {
		same, err = database.SameWork(a.batchCtx(), db, e.Scope, e.Print)
	}
	db.Close()
	if err != nil {
		return 0, err
	}
	if !same {
		return 0, ErrAnotherLibrary
	}
	spec.group, spec.opening, spec.logged, spec.resumed = group, &opening, e.ID, true
	spec.record = e.Record
	return a.launch(spec)
}

// ForgetAnalysis strikes an interrupted analysis out of the list.
func (a *App) ForgetAnalysis(id int64) error { return a.interrupted.drop(id) }
