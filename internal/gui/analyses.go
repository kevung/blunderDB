package gui

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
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
	// rollout is the preset (rollout.Preset) that rolls the positions out in the
	// place of evaluating them, "" for an evaluation.
	rollout string
	// label is what the user launched it on: the players, the tournament.
	label    string
	priority jobs.Priority
	// replaces: an automatic batch, one in flight at a time. The user's own
	// analyses queue instead.
	replaces bool
	// opening is the library a run again must still find (analysisRun.opening),
	// nil for a first launch.
	opening *uint64
	// logged is its entry among the interrupted analyses (interrupted.go), 0
	// for none.
	logged int64
	// resumed: taken up after an interruption, over what is still there of its
	// scope (database.AnalysisRun.Resumed).
	resumed bool
	// record is what an interrupted analysis had done before the one taken up.
	record *batch.Snapshot
	// restartOf is the ended task this one runs again, 0 for none.
	restartOf int64
	// work is what a test runs in place of database.Analyze.
	work batchRun
}

// rolling is the rollout spec asks for, nil when it evaluates.
func (s analysisSpec) rolling() *rollout.Settings {
	if r, ok := rollout.Preset(s.rollout); ok {
		return &r
	}
	return nil
}

// rateLevel is what the speed of spec is kept under.
func (s analysisSpec) rateLevel() string {
	if s.rollout != "" {
		return "rollout-" + s.rollout
	}
	return s.settings.Level
}

// matches is what the batch's events name.
func (s analysisSpec) matches() []int64 { return append([]int64{}, s.scope.Matches...) }

// analysisRun is a task's definition and record.
type analysisRun struct {
	spec analysisSpec
	// opening is the library its ids name positions of (database.Opening): a
	// group may open another, at the same path even.
	opening uint64
	record  batch.Record
	pace    batch.Pace
	task    *jobs.Job
	// stop is what stopped it first.
	stop atomic.Int32
	// caughtUp: a later run left nothing of this one's scope to do.
	caughtUp atomic.Bool
}

const (
	stoppedByUser    = 1 // cancelled, or replaced by a newer automatic batch
	stoppedByClosing = 2 // the application or the library closing
)

// AnalysisDetail is the Detail of an analysis task.
type AnalysisDetail struct {
	Engine string `json:"engine"`
	Level  string `json:"level"`
	// Rollout is the preset of a task that rolls out, in the place of Level.
	Rollout string `json:"rollout,omitempty"`
	Cover   string `json:"cover"`
	// Reach is what the scope names (library, matches, tournaments, positions,
	// query), and ReachCount how many of them: what a task without a label is
	// called by.
	Reach      string `json:"reach"`
	ReachCount int    `json:"reachCount"`
	// PerSecond and SecondsLeft are the speed and the time left of a run under
	// way, 0 while too little was done to say.
	PerSecond   float64 `json:"perSecond"`
	SecondsLeft float64 `json:"secondsLeft"`
	// CaughtUp: nothing is left for a restart to do.
	CaughtUp bool `json:"caughtUp,omitempty"`
	batch.Tally
}

// reachOf names the reach of a scope, and counts it.
func reachOf(s batch.Scope) (string, int) {
	switch {
	case s.Matches != nil:
		return "matches", len(s.Matches)
	case s.Tournaments != nil:
		return "tournaments", len(s.Tournaments)
	case s.Positions != nil:
		return "positions", len(s.Positions)
	case s.Query != nil:
		return "query", 1
	}
	return "library", 1
}

func (r *analysisRun) detail() AnalysisDetail {
	cover := r.spec.scope.Cover
	if cover == "" {
		cover = batch.Missing
	}
	reach, n := reachOf(r.spec.scope)
	perSecond, left := r.pace.Left()
	return AnalysisDetail{
		Engine: r.spec.settings.Engine, Level: r.spec.settings.Level, Rollout: r.spec.rollout, Cover: string(cover),
		Reach: reach, ReachCount: n, PerSecond: perSecond, SecondsLeft: left.Seconds(), Tally: r.record.Tally(), CaughtUp: r.caughtUp.Load(),
	}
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

// closing marks the runs of a library group (0: every one) as stopped by its
// closing, but those stopped already.
func (s *analysisRuns) closing(group int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.byID {
		if group == 0 || r.spec.group == group {
			r.stop.CompareAndSwap(0, stoppedByClosing)
		}
	}
}

// covered lists the other runs that done covers, in the library it read.
func (s *analysisRuns) covered(done *analysisRun) []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []int64
	for id, r := range s.byID {
		if r != done && r.opening == done.opening && done.spec.covers(r.spec) {
			ids = append(ids, id)
		}
	}
	return ids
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

// borrowOpeningLocked is borrowLibraryLocked for ids read in one opening of a
// library (database.Opening): the handle lent is on that one, or the answer is
// ErrAnotherLibrary. The opening is read on the handle lent, so nothing can open
// another file between the check and the loan.
func (a *App) borrowOpeningLocked(group int, opening uint64) (int, *database.Database, error) {
	group, db, err := a.borrowLibraryLocked(group)
	var busy *database.BusyError
	switch {
	case errors.As(err, &busy):
		return group, nil, err
	case err != nil:
		return group, nil, ErrAnotherLibrary
	case database.Opening(db) != opening:
		db.Close()
		return group, nil, ErrAnotherLibrary
	}
	return group, db, nil
}

// AnalysisRequest is an analysis as the user launches it.
type AnalysisRequest struct {
	// Group is the library group the scope was read in, 0 for the one on
	// screen.
	Group    int              `json:"group"`
	Scope    batch.Scope      `json:"scope"`
	Settings analyst.Settings `json:"settings"`
	Label    string           `json:"label"`
	// Rollout is a preset, "fast" or "standard", that rolls the positions out in
	// the place of evaluating them; Settings and the cover are then unread.
	Rollout string `json:"rollout,omitempty"`
}

// spec reads req, its engine and level or its rollout.
func (req AnalysisRequest) spec() (analysisSpec, error) {
	s := analysisSpec{group: req.Group, scope: req.Scope, kind: jobs.Analysis, label: req.Label}
	if req.Rollout == "" {
		var err error
		s.settings, err = chosenSettings(req.Settings, true)
		return s, err
	}
	return s.rollingOut(req.Rollout)
}

// rollingOut is s rolling out at preset.
func (s analysisSpec) rollingOut(preset string) (analysisSpec, error) {
	settings, ok := rollout.Preset(preset)
	if !ok {
		return s, fmt.Errorf("unknown rollout %q", preset)
	}
	s.rollout, s.kind, s.scope.Cover = preset, jobs.RolloutBatch, ""
	s.settings = analyst.Settings{Engine: settings.Engine}
	return s, nil
}

// AnalysisScopeIDs lists the positions the analysis req describes would
// evaluate now. A list asked for the same cover while one is read replaces it:
// the one before ends with an error, its answer being for a choice no longer
// on screen.
func (a *App) AnalysisScopeIDs(req AnalysisRequest) ([]int64, error) {
	spec, err := req.spec()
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
	ctx, done := a.counts.begin(a.batchCtx(), req.Scope.Cover)
	defer done()
	if r := spec.rolling(); r != nil {
		return database.GatherRollouts(ctx, db, spec.scope, *r)
	}
	return database.GatherAnalysis(ctx, db, spec.scope, spec.settings)
}

// CancelAnalysisScope stops the lists AnalysisScopeIDs is reading.
func (a *App) CancelAnalysisScope() { a.counts.cancel() }

// scopeReads holds the lists being read, one per cover: decoding the analyses
// of a large library takes minutes of the cores the launch is about to need.
type scopeReads struct {
	mu   sync.Mutex
	stop map[batch.Cover]*context.CancelFunc
}

func (r *scopeReads) begin(ctx context.Context, cover batch.Cover) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	if was := r.stop[cover]; was != nil {
		(*was)()
	}
	if r.stop == nil {
		r.stop = map[batch.Cover]*context.CancelFunc{}
	}
	r.stop[cover] = &cancel
	return ctx, func() {
		cancel()
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.stop[cover] == &cancel {
			delete(r.stop, cover)
		}
	}
}

func (r *scopeReads) cancel() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, stop := range r.stop {
		(*stop)()
	}
}

// StartAnalysis runs the analysis req describes in the background and returns
// its task's id. It takes its turn in its library's queue, ahead of the
// automatic batches, and cancels none.
func (a *App) StartAnalysis(req AnalysisRequest) (int64, error) {
	spec, err := req.spec()
	if err != nil {
		return 0, err
	}
	if err := spec.scope.Validate(); err != nil {
		return 0, err
	}
	return a.launch(spec)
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
	r, err := a.analyses.get(id)
	if err != nil {
		return 0, err
	}
	for _, j := range a.jobs.List() {
		if j.ID == id && !j.State.Finished() {
			return 0, fmt.Errorf("task %d has not ended", id)
		}
	}
	spec := r.spec
	spec.opening, spec.logged, spec.record, spec.restartOf = &r.opening, 0, nil, id
	return a.launch(spec)
}

// covers reports whether a run of s that ran to its end leaves nothing for a
// restart of o to do: the same definition, or the whole library over o's cover.
func (s analysisSpec) covers(o analysisSpec) bool {
	if s.group != o.group || s.rollout != o.rollout || s.settings.Engine != o.settings.Engine || s.settings.Level != o.settings.Level {
		return false
	}
	return reflect.DeepEqual(s.scope, o.scope) || (s.scope.Library() && s.scope.Cover == o.scope.Cover)
}

// markCaughtUp flags the ended task id, so its restart is offered no more.
func (a *App) markCaughtUp(id int64) {
	r, err := a.analyses.get(id)
	if err != nil {
		return
	}
	for _, j := range a.jobs.List() {
		if j.ID == id && j.State.Finished() {
			r.caughtUp.Store(true)
			r.task.Describe(j.Done, j.Total, r.detail())
		}
	}
}

// markCovered marks every ended analysis that done, which ran to its end over
// its whole scope, has caught up with.
func (a *App) markCovered(done *analysisRun) {
	if done.record.Tally().Failed > 0 {
		return
	}
	for _, id := range a.analyses.covered(done) {
		a.markCaughtUp(id)
	}
}

// AnalysisIDs lists the positions behind one count of the analysis task id
// (batch.Part), while it runs as once it has ended.
func (a *App) AnalysisIDs(id int64, part string) ([]int64, error) {
	r, err := a.analyses.get(id)
	if err != nil {
		return nil, err
	}
	a.libs.mu.Lock()
	_, db, err := a.borrowOpeningLocked(r.spec.group, r.opening)
	a.libs.mu.Unlock()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	ids := r.record.IDs(batch.Part(part))
	// A match deleted since took its positions with it: the counts follow, and
	// say what the lists open.
	held, err := database.HeldPositions(a.batchCtx(), db, ids)
	if err != nil || len(held) == len(ids) {
		return held, err
	}
	all := slices.Concat(r.record.IDs(batch.PartEvaluated), r.record.IDs(batch.PartNoMove), r.record.IDs(batch.PartRefused), r.record.IDs(batch.PartFailed))
	left, err := database.HeldPositions(a.batchCtx(), db, all)
	if err != nil {
		return nil, err
	}
	there := make(map[int64]bool, len(left))
	for _, id := range left {
		there[id] = true
	}
	r.record.Forget(slices.DeleteFunc(all, func(id int64) bool { return there[id] }))
	for _, j := range a.jobs.List() {
		if j.ID == id && j.State.Finished() { // a running task says its counts itself
			r.task.Describe(j.Done, j.Total, r.detail())
		}
	}
	return held, nil
}

// analysisRateEvent carries the AnalysisRate a run has shown; the frontend
// keeps it in the configuration of this machine.
const analysisRateEvent = "analysis:rate"

// AnalysisRate is the speed of a batch at one level of one engine: evaluations
// per second, by nature of position.
type AnalysisRate struct {
	Engine    string                   `json:"engine"`
	Level     string                   `json:"level"`
	PerSecond map[batch.Nature]float64 `json:"perSecond"`
}

// AnalysisNatures counts the positions of ids by nature: what the time of an
// analysis is worked out from. The caller sends a sample of a long list.
func (a *App) AnalysisNatures(ids []int64) (map[string]int, error) {
	if a.db == nil {
		return nil, errors.New("no database handle")
	}
	positions, err := a.db.LoadPositionsByIDs(ids)
	natures := map[string]int{}
	for nature, n := range batch.Natures(positions) {
		natures[string(nature)] = n
	}
	return natures, err
}
