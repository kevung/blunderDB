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
	"time"

	"github.com/adrg/xdg"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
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
	// Library is the file it worked on, and Print what tells that file from
	// another one found at the same path.
	Library  string               `json:"library"`
	Print    database.Fingerprint `json:"print"`
	Scope    batch.Scope          `json:"scope"`
	Settings analyst.Settings     `json:"settings"`
	Kind     jobs.Kind            `json:"kind"`
}

const analysisFormat = 1

// keepInterrupted bounds the folder: libraries never opened again leave theirs.
const keepInterrupted = 32

// analysisLog is that folder, one file an analysis: two instances of the
// application write there without ever rewriting what the other wrote. Without a
// folder it keeps nothing.
type analysisLog struct{ dir string }

func analysisLogDir() string {
	return filepath.Join(xdg.ConfigHome, "blunderDB", "analyses")
}

func (l analysisLog) file(id int64) string {
	return filepath.Join(l.dir, strconv.FormatInt(id, 10)+".json")
}

// entries lists what is kept, the oldest first. A file it cannot read, damaged or
// of another version, is passed over and left where it is.
func (l analysisLog) entries() []interruptedAnalysis {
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
		if err != nil || f.Name() != strconv.FormatInt(id, 10)+".json" {
			continue
		}
		raw, err := os.ReadFile(l.file(id))
		if errors.Is(err, os.ErrNotExist) { // struck out meanwhile
			continue
		}
		var e interruptedAnalysis
		if err == nil {
			err = json.Unmarshal(raw, &e)
		}
		if err != nil || e.Format != analysisFormat {
			slog.Warn("analyses: an interrupted one cannot be read", "file", l.file(id), "format", e.Format, "error", err)
			continue
		}
		e.ID = id
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b interruptedAnalysis) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

func (l analysisLog) add(e interruptedAnalysis) (int64, error) {
	e.Format = analysisFormat
	raw, err := json.Marshal(e)
	if err != nil {
		return 0, err
	}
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
	all := l.entries()
	for _, old := range all[:max(0, len(all)-keepInterrupted)] {
		if err := l.drop(old.ID); err != nil {
			return id, err
		}
	}
	return id, nil
}

func (l analysisLog) drop(id int64) error {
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

// logStart writes run down, before its work: the application may be
// closed, or killed, at any time from here.
func (a *App) logStart(run *analysisRun, db *database.Database) {
	library := libraryFile(db)
	if a.interrupted.dir == "" || library == "" {
		return
	}
	print, err := database.FingerprintOf(context.Background(), db, run.spec.scope)
	if err == nil && len(print.First) > 0 {
		var id int64
		id, err = a.interrupted.add(interruptedAnalysis{
			Library: library, Print: print, Scope: run.spec.scope, Settings: run.spec.settings, Kind: run.spec.kind,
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
			out = append(out, InterruptedAnalysis{ID: e.ID, Label: database.ScopeName(a.batchCtx(), a.db, e.Scope), Detail: run.detail()})
		}
	}
	return out, nil
}

// ResumeAnalysis runs an interrupted analysis again over what is still to do,
// in the library on screen, and returns its task's id. It answers
// ErrAnotherLibrary where that library is not the one it worked on, or one of the
// scope's ids names something else there: nothing is written then.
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
	if err == nil && same {
		same, err = database.SameScope(a.batchCtx(), db, e.Scope, e.Print)
	}
	label := database.ScopeName(a.batchCtx(), db, e.Scope)
	db.Close()
	if err != nil {
		return 0, err
	}
	if !same {
		return 0, ErrAnotherLibrary
	}
	job, err := a.launch(analysisSpec{group: group, scope: e.Scope, settings: settings, kind: e.Kind, label: label, opening: &opening})
	if err != nil {
		return 0, err
	}
	return job, a.interrupted.drop(id)
}

// ForgetAnalysis strikes an interrupted analysis out of the list.
func (a *App) ForgetAnalysis(id int64) error { return a.interrupted.drop(id) }
