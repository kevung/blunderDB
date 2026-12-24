package gui

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/adrg/xdg"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// The analyses the closing of the application or of their library interrupted
// (ADR-0131). Each is written in a file of this machine when it starts, and
// struck out when it ends or is cancelled: what is left was interrupted, a crash
// included. A definition is kept, never a progress: its scope gathered anew
// gives what is still to do. Nothing goes into the library.

// interruptedAnalysis is one analysis as the file keeps it.
type interruptedAnalysis struct {
	ID int64 `json:"id"`
	// Library is the file it worked on, and Print what tells that file from
	// another one found at the same path.
	Library  string               `json:"library"`
	Print    database.Fingerprint `json:"print"`
	Scope    batch.Scope          `json:"scope"`
	Settings analyst.Settings     `json:"settings"`
	Kind     jobs.Kind            `json:"kind"`
	Label    string               `json:"label"`
}

// keepInterrupted bounds the file: libraries never opened again leave theirs.
const keepInterrupted = 32

// analysisLog is that file. Without a path it keeps nothing.
type analysisLog struct {
	mu   sync.Mutex
	path string
}

func analysisLogPath() string {
	return filepath.Join(xdg.ConfigHome, "blunderDB", "analyses.json")
}

func (l *analysisLog) read() []interruptedAnalysis {
	var out []interruptedAnalysis
	if raw, err := os.ReadFile(l.path); err == nil {
		if err := json.Unmarshal(raw, &out); err != nil {
			slog.Warn("analyses: the file of the interrupted ones cannot be read", "path", l.path, "error", err)
			return nil
		}
	}
	return out
}

func (l *analysisLog) entries() []interruptedAnalysis {
	if l.path == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.read()
}

// change rewrites the file, read anew: another instance may have written it.
func (l *analysisLog) change(edit func([]interruptedAnalysis) []interruptedAnalysis) error {
	if l.path == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	raw, err := json.Marshal(edit(l.read()))
	if err != nil {
		return err
	}
	return replaceFile(l.path, raw)
}

func (l *analysisLog) add(e interruptedAnalysis) (int64, error) {
	e.ID = time.Now().UnixMicro() // a number JavaScript holds exactly
	err := l.change(func(all []interruptedAnalysis) []interruptedAnalysis {
		for slices.ContainsFunc(all, func(o interruptedAnalysis) bool { return o.ID == e.ID }) {
			e.ID++
		}
		all = append(all, e)
		return all[max(0, len(all)-keepInterrupted):]
	})
	return e.ID, err
}

func (l *analysisLog) drop(id int64) error {
	return l.change(func(all []interruptedAnalysis) []interruptedAnalysis {
		return slices.DeleteFunc(all, func(o interruptedAnalysis) bool { return o.ID == id })
	})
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

// logStart writes run in the file, before its work: the application may be
// closed, or killed, at any time from here.
func (a *App) logStart(run *analysisRun, db *database.Database) {
	library := libraryFile(db)
	if a.interrupted.path == "" || library == "" {
		return
	}
	print, err := database.FingerprintOf(context.Background(), db)
	if err == nil && len(print) > 0 {
		var id int64
		id, err = a.interrupted.add(interruptedAnalysis{
			Library: library, Print: print, Scope: run.spec.scope, Settings: run.spec.settings, Kind: run.spec.kind, Label: run.spec.label,
		})
		run.logged.Store(id)
	}
	if err != nil {
		slog.Warn("analysis: it will not be offered again if it is interrupted", "error", err)
	}
}

// logEnd strikes run out, unless a closing stopped it before its end.
func (a *App) logEnd(run *analysisRun, err error) {
	id := run.logged.Swap(0)
	if id == 0 || (err != nil && run.stop.Load() == stoppedByClosing) {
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
		if e.Library != library || a.analyses.logs(e.ID) {
			continue
		}
		same, err := database.SameLibrary(a.batchCtx(), a.db, e.Print)
		if err != nil {
			return out, err
		}
		if same {
			run := analysisRun{spec: analysisSpec{scope: e.Scope, settings: e.Settings}}
			out = append(out, InterruptedAnalysis{ID: e.ID, Label: e.Label, Detail: run.detail()})
		}
	}
	return out, nil
}

// ResumeAnalysis runs an interrupted analysis again over what is still to do,
// in the library on screen, and returns its task's id. It answers
// ErrAnotherLibrary where that library is not the one it worked on.
func (a *App) ResumeAnalysis(id int64) (int64, error) {
	all := a.interrupted.entries()
	i := slices.IndexFunc(all, func(e interruptedAnalysis) bool { return e.ID == id })
	if i < 0 {
		return 0, jobs.ErrUnknown
	}
	e := all[i]
	settings, err := chosenSettings(e.Settings, true)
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
	same, err := database.SameLibrary(a.batchCtx(), db, e.Print)
	same = same && libraryFile(db) == e.Library
	db.Close()
	if err != nil {
		return 0, err
	}
	if !same {
		return 0, ErrAnotherLibrary
	}
	job, err := a.launch(analysisSpec{group: group, scope: e.Scope, settings: settings, kind: e.Kind, label: e.Label, opening: &opening})
	if err != nil {
		return 0, err
	}
	return job, a.interrupted.drop(id)
}

// ForgetAnalysis strikes an interrupted analysis out of the list.
func (a *App) ForgetAnalysis(id int64) error { return a.interrupted.drop(id) }

// replaceFile writes raw at path in one move: a reader sees the file before or
// after, never half of it.
func replaceFile(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
