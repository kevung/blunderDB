package gui

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// The analyses the user launches, and what every analysis task leaves behind
// (ADR-0129): its definition, to run it again, and its record, to open what it
// did. Both live as long as the task is listed.

// analysisSpec defines one analysis task. Run again, it resumes: its scope is
// gathered anew.
type analysisSpec struct {
	group    int
	scope    batch.Scope
	settings analyst.Settings
	kind     jobs.Kind
	// label is what the user launched it on: the players, the tournament.
	label    string
	priority jobs.Priority
	// replaces: an automatic batch, one in flight at a time. The user's own
	// analyses queue instead.
	replaces bool
	// work is what a test runs in place of database.Analyze.
	work batchRun
}

// matches is what the batch's events name.
func (s analysisSpec) matches() []int64 { return append([]int64{}, s.scope.Matches...) }

// analysisRun is a task's definition and record.
type analysisRun struct {
	spec analysisSpec
	// path is the file its ids name positions of: a group may open another.
	path   string
	record batch.Record
}

// AnalysisDetail is the Detail of an analysis task.
type AnalysisDetail struct {
	Engine string `json:"engine"`
	Level  string `json:"level"`
	Cover  string `json:"cover"`
	batch.Tally
}

func (r *analysisRun) detail() AnalysisDetail {
	cover := r.spec.scope.Cover
	if cover == "" {
		cover = batch.Missing
	}
	return AnalysisDetail{Engine: r.spec.settings.Engine, Level: r.spec.settings.Level, Cover: string(cover), Tally: r.record.Tally()}
}

// findErrors records the errors among what the run evaluated, whatever ended
// it; false when it evaluated nothing.
func (r *analysisRun) findErrors(db *database.Database) bool {
	ids := r.record.IDs(batch.PartEvaluated)
	if len(ids) == 0 {
		return false
	}
	found, err := database.ErrorsAmong(context.Background(), db, ids)
	if err != nil {
		slog.Warn("analysis: reading the errors found failed", "error", err)
		return false
	}
	r.record.SetErrors(found)
	return true
}

// analysisRuns holds the runs of the tasks listed.
type analysisRuns struct {
	mu   sync.Mutex
	byID map[int64]*analysisRun
}

func (s *analysisRuns) add(id int64, r *analysisRun) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byID == nil {
		s.byID = map[int64]*analysisRun{}
	}
	s.byID[id] = r
}

func (s *analysisRuns) forget(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byID, id)
}

func (s *analysisRuns) get(id int64) (*analysisRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.byID[id]; ok {
		return r, nil
	}
	return nil, jobs.ErrUnknown
}

// ErrAnotherLibrary refuses a task's positions once its group has opened
// another file: the ids would name other positions there.
var ErrAnotherLibrary = errors.New("the library this analysis worked on is no longer open")

// openRun is the run of task id, its library still open.
func (a *App) openRun(id int64) (*analysisRun, error) {
	r, err := a.analyses.get(id)
	if err != nil {
		return nil, err
	}
	a.libs.mu.Lock()
	defer a.libs.mu.Unlock()
	a.libs.init()
	carrier := a.db
	if r.spec.group != a.libs.active {
		carrier = a.libs.parked[r.spec.group]
	}
	if carrier == nil || database.OpenPath(carrier) != r.path {
		return nil, ErrAnotherLibrary
	}
	return r, nil
}

// AnalysisRequest is an analysis as the user launches it.
type AnalysisRequest struct {
	// Group is the library group the scope was read in, 0 for the one on
	// screen.
	Group    int              `json:"group"`
	Scope    batch.Scope      `json:"scope"`
	Settings analyst.Settings `json:"settings"`
	Label    string           `json:"label"`
}

// AnalysisScopeIDs lists the positions the analysis req describes would
// evaluate now.
func (a *App) AnalysisScopeIDs(req AnalysisRequest) ([]int64, error) {
	settings, err := chosenSettings(req.Settings, true)
	if err != nil {
		return nil, err
	}
	a.libs.mu.Lock()
	_, db, err := a.borrowLibraryLocked(req.Group)
	a.libs.mu.Unlock()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return database.GatherAnalysis(a.batchCtx(), db, req.Scope, settings)
}

// StartAnalysis runs the analysis req describes in the background and returns
// its task's id. It takes its turn in its library's queue, ahead of the
// automatic batches, and cancels none.
func (a *App) StartAnalysis(req AnalysisRequest) (int64, error) {
	settings, err := chosenSettings(req.Settings, true)
	if err != nil {
		return 0, err
	}
	if err := req.Scope.Validate(); err != nil {
		return 0, err
	}
	return a.launch(analysisSpec{group: req.Group, scope: req.Scope, settings: settings, kind: jobs.Analysis, label: req.Label})
}

func (a *App) launch(spec analysisSpec) (int64, error) {
	if a.db == nil {
		return 0, errors.New("no database handle")
	}
	spec.priority, spec.replaces = jobs.Requested, false
	_, id, err := a.startAnalysis(spec)
	return id, err
}

// RestartAnalysis runs again the analysis of the ended task id, over what is
// still to do, and returns the new task's id.
func (a *App) RestartAnalysis(id int64) (int64, error) {
	r, err := a.openRun(id)
	if err != nil {
		return 0, err
	}
	for _, j := range a.jobs.List() {
		if j.ID == id && !j.State.Finished() {
			return 0, fmt.Errorf("task %d has not ended", id)
		}
	}
	return a.launch(r.spec)
}

// AnalysisIDs lists the positions behind one count of the analysis task id
// (batch.Part), while it runs as once it has ended.
func (a *App) AnalysisIDs(id int64, part string) ([]int64, error) {
	r, err := a.openRun(id)
	if err != nil {
		return nil, err
	}
	return r.record.IDs(batch.Part(part)), nil
}

// analysisRateEvent carries the AnalysisRate a run has shown; the frontend
// keeps it in the configuration of this machine.
const analysisRateEvent = "analysis:rate"

// AnalysisRate is the speed of a batch at one level of one engine.
type AnalysisRate struct {
	Engine    string  `json:"engine"`
	Level     string  `json:"level"`
	PerSecond float64 `json:"perSecond"`
}

// rateSample is how many evaluations make a speed worth keeping: fewer mostly
// time one hard position and the wait for the last.
const rateSample = 32

// rateMeter times a run without the time it is held at its checkpoint, by a
// pause or by a more urgent computation.
type rateMeter struct {
	mu      sync.Mutex
	began   time.Time
	blocked int
	since   time.Time
	lost    time.Duration
}

// start marks the first evaluation; later calls do nothing.
func (m *rateMeter) start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.began.IsZero() {
		m.began = time.Now()
	}
}

// held runs yield, whose time does not count.
func (m *rateMeter) held(yield func()) {
	m.mu.Lock()
	if m.blocked++; m.blocked == 1 {
		m.since = time.Now()
	}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.blocked--; m.blocked == 0 {
			m.lost += time.Since(m.since)
		}
	}()
	yield()
}

// rate is n evaluations per second of the time worked, 0 when they are too few
// to say.
func (m *rateMeter) rate(n int) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	worked := time.Since(m.began) - m.lost
	if m.began.IsZero() || n < rateSample || worked <= 0 {
		return 0
	}
	return float64(n) / worked.Seconds()
}
