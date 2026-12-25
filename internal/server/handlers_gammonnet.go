package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// gammonNet's catch-up sweep (ADR-0013, ADR-0015): "blunderdb serve operates
// on a library. gammonnet serve evaluates a position." This is the library
// operation — analyse every position of the caller's tenant that has no
// analysis at all — never a stateless eval(xgid) endpoint. The same gap rule
// and conversion (analyst.Analyze) the GUI
// (internal/gui/gammonnet_batch.go) and the CLI (blunderdb analyze) use;
// batch.Gather lists the positions for the three modes, so a request can narrow
// the sweep to matches, tournaments, positions or a query as they do.
//
// /v1/gammonnet.sweepStale is the same shell under batch.Stale: every position
// whose entry by the engine asked for is outdated at the level asked for.
//
// gammonNetJobs reuses importRegistry's cancel-by-id bookkeeping under a
// separate instance, so cancelling an analysis run can never be confused with
// cancelling an import. The same registry, and the same
// /v1/gammonnet.analyzeMissing.cancel route, cancels either sweep by job id.

type gammonnetAnalyzeReq struct {
	// Engine is the analysis engine, "Grebe", also the one of an absent name.
	Engine string `json:"engine,omitempty"`
	// Level is a level of the engine, "1-ply" (Quick) or "2-ply" (Smart, the default), in place of Ply.
	Level string `json:"level,omitempty"`
	// Ply is the level's depth, 1 or 2. PruneK is refused: no engine prunes.
	Ply        *int `json:"ply,omitempty"`
	PruneK     int  `json:"pruneK"`
	Candidates int  `json:"candidates"`
	// Library asks for the tenant's whole library. A body that names no reach
	// without it is refused: a list null, misspelt or lost on the way would
	// otherwise sweep everything.
	Library bool `json:"library,omitempty"`
	// The positions to sweep in the place of the library; a reach given empty is
	// refused.
	// "cover" is "missing" (the default) or "other" on analyzeMissing, and is
	// always "stale" on sweepStale.
	batch.Scope
}

// gammonNetOnly is the "engine" a request may name on a route that runs on
// gammonNet alone: any other name is an invalid body, never ignored.
type gammonNetOnly string

// UnmarshalJSON implements json.Unmarshaler.
func (e *gammonNetOnly) UnmarshalJSON(b []byte) error {
	var name string
	if err := json.Unmarshal(b, &name); err != nil {
		return err
	}
	if name != "" && !strings.EqualFold(name, gammonnet.Identity.Name) {
		return fmt.Errorf("this route runs on %s only, not on %q", gammonnet.Identity.Name, name)
	}
	*e = gammonNetOnly(name)
	return nil
}

func (s *Server) gammonnetRoutes() []route {
	return []route{
		{http.MethodPost, "/v1/gammonnet.analyzeMissing", s.handleGammonNetAnalyzeMissing},
		{http.MethodPost, "/v1/gammonnet.analyzeMissing.cancel", s.handleGammonNetAnalyzeCancel},
		{http.MethodPost, "/v1/gammonnet.sweepStale", s.handleGammonNetSweepStale},
		{http.MethodPost, "/v1/gammonnet.compare", s.handleGammonNetCompare},
		{http.MethodPost, "/v1/gammonnet.cubeMatrix", s.handleGammonNetCubeMatrix},
		{http.MethodPost, "/v1/gammonnet.evaluate", s.handleGammonNetEvaluate},
		{http.MethodPost, "/v1/gammonnet.rolls", s.handleGammonNetRolls},
		{http.MethodPost, "/v1/gammonnet.scoreMap", s.handleGammonNetScoreMap},
	}
}

// handleGammonNetAnalyzeMissing streams NDJSON progress exactly like
// handleImport: {"event":"started",...} once, {"event":"progress",...} as
// positions complete, then {"event":"done",...} or {"event":"error",...}.
func (s *Server) handleGammonNetAnalyzeMissing(w http.ResponseWriter, r *http.Request) {
	s.runGammonNetSweep(w, r, batch.Missing, batch.Other)
}

// handleGammonNetSweepStale is analyzeMissing's twin for re-analysis: same
// NDJSON shape, same worker pool, over the positions whose entry by the engine
// asked for is outdated.
func (s *Server) handleGammonNetSweepStale(w http.ResponseWriter, r *http.Request) {
	s.runGammonNetSweep(w, r, batch.Stale)
}

// runGammonNetSweep decodes the request the two routes share and runs the sweep
// over one of covers, the first when the request names none.
func (s *Server) runGammonNetSweep(w http.ResponseWriter, r *http.Request, covers ...batch.Cover) {
	var req gammonnetAnalyzeReq
	if r.ContentLength != 0 {
		if err := decodeStrictJSON(r, &req); err != nil {
			writeDecodeError(w, "invalid JSON body", err)
			return
		}
	}
	// Canonical parameters (ADR-0013) when unset — the engine already clamps
	// ply, but pruneK/candidates of 0 would mean "no limit" to the
	// searcher/renderer rather than "use the canonical default", so pin them here.
	var pruneK *int
	if req.PruneK > 0 {
		pruneK = &req.PruneK
	}
	if req.Candidates <= 0 {
		req.Candidates = 10
	}
	settings, err := analyst.Choice{
		Engine: req.Engine, Level: req.Level, Ply: req.Ply, PruneK: pruneK, Candidates: req.Candidates, Batch: true,
	}.Choose()
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	if req.Cover == "" {
		req.Cover = covers[0]
	}
	if err := req.Validate(); err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	if whole := req.Scope.Library(); whole != req.Library {
		msg := `name what to analyse: "matches", "tournaments", "positions", "query", or "library": true for the whole library`
		if req.Library {
			msg = `"library" is the whole library: it combines with no "matches", "tournaments", "positions" or "query"`
		}
		writeErrorCode(w, CodeInvalid, msg)
		return
	}
	if !slices.Contains(covers, req.Cover) {
		writeErrorCode(w, CodeInvalid, fmt.Sprintf("this route has no cover %q", req.Cover))
		return
	}
	if req.Query != nil {
		if _, err := rollouts.ParseQuery(*req.Query); err != nil {
			writeErrorCode(w, CodeInvalid, err.Error())
			return
		}
	}
	s.runAnalysisSweep(w, r, settings, req.Scope)
}

// runAnalysisSweep is the shell every sweep shares, whatever the engine:
// register a cancellable job, gather the positions to process
// (batch.Gather, the desktop's and the CLI's list too), evaluate them on
// NumCPU goroutines, and stream NDJSON progress. Evaluated/refused/failed are
// counted and reported in the final event — a nil analysis with a nil error
// (a dance) or analyst.ErrNotEvaluable (a match score beyond the MET's
// horizon) is "refused", not "failed": the two, and a genuine stall, must
// stay distinguishable from each other.
func (s *Server) runAnalysisSweep(w http.ResponseWriter, r *http.Request, settings analyst.Settings, what batch.Scope) {
	eng, _, err := settings.Resolve()
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	scope := scopeOf(r)
	if s.refuseAnalysis(w, scope) {
		return
	}
	// One sweep per tenant: two do not go twice as fast, they halve each
	// other's cores while both write analyses into the rows the other is
	// reading as missing. The refusal comes BEFORE the NDJSON stream opens,
	// so the caller gets an ordinary 409 rather than an error event inside a
	// 200.
	jobID, err := s.gammonnetJobs.startExclusive(scope, cancel)
	if err != nil {
		writeStorageError(w, err)
		return
	}
	defer s.gammonnetJobs.finish(jobID)
	progress := sweepProgress{State: "running"}
	s.sweeps.set(scope, progress)
	end := func(state string) {
		progress.State = state
		s.sweeps.set(scope, progress)
	}

	w.Header().Set("Content-Type", ndjsonContentType)
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	fl, _ := w.(http.Flusher)
	emit := func(v any) {
		_ = enc.Encode(v)
		if fl != nil {
			fl.Flush()
		}
	}
	emit(map[string]any{"event": "started", "job_id": jobID})

	work, err := batch.Gather(ctx, s.opts.Storage, scope, what, settings)
	var positions []domain.Position
	if err == nil {
		positions, err = s.opts.Storage.Positions().LoadByIDs(ctx, scope, work.IDs)
	}
	if err != nil && ctx.Err() != nil {
		end("cancelled")
		emit(map[string]any{"event": "cancelled", "done": 0, "total": 0})
		return
	}
	if err != nil {
		end("error")
		emit(map[string]any{"event": "error", "error": errorBodyFor(w, err)})
		return
	}
	total := len(positions)
	progress.Total = total
	s.sweeps.set(scope, progress)

	// The sweep is valued with the tenant's table current at its start, and
	// each analysis records it (ADR-0068).
	metID, met, err := mets.Current(ctx, s.opts.Storage, scope)
	if err != nil {
		end("error")
		emit(map[string]any{"event": "error", "error": errorBodyFor(w, err)})
		return
	}

	ids := make([]int64, total)
	for i := range positions {
		ids[i] = positions[i].ID
	}
	played, err := storage.PlayedCheckerMoves(ctx, s.opts.Storage, scope, ids, nil)
	if err != nil {
		end("error")
		emit(map[string]any{"event": "error", "error": errorBodyFor(w, err)})
		return
	}

	// The positions of a sweep are independent: the daemon's shared engine
	// workers take them one at a time (analysisPool), in turn with the other
	// tenants' work, each on its own reused evaluator.
	//
	// Writing and emitting stay on THIS goroutine. http.ResponseWriter is
	// not safe for concurrent use, and a single writer also keeps the
	// progress count monotone under parallelism. The results channel holds
	// every position, so a slow client never holds up a shared worker.
	type analysed struct {
		pos      domain.Position
		analysis *domain.PositionAnalysis
		outcome  batch.Outcome
		reason   analyst.Reason
		known    bool // refused without a search, by an earlier sweep or by batch.Work.Refuses
		err      error
	}

	var quotaSpent atomic.Bool
	spend := s.quota.spender(scope)
	results := make(chan analysed, total)
	next := 0
	job := s.analysis.submit(scope, func() (func(searcherFor), bool) {
		if next >= total || ctx.Err() != nil || quotaSpent.Load() {
			return nil, false
		}
		pos := positions[next]
		next++
		return func(get searcherFor) {
			cost := get.clock()
			ev, release := boundEvaluator(ctx, get, settings)
			var analysis *domain.PositionAnalysis
			var err error
			why, known := work.Refuses(pos.ID)
			if !known {
				why, known = s.refused.Known(scope, pos, settings, metID)
			}
			if !known {
				analysis, err = analyst.Analyze(ev, pos, met, settings, played[pos.ID]...)
				why = analyst.RefusalReason(err)
			}
			release()
			if !spend(cost()) {
				quotaSpent.Store(true)
			}
			if analyst.IsCanceled(err) {
				return // not a failure: the position is picked up on the next sweep
			}
			oc := batch.Evaluated
			switch {
			case known:
				oc = batch.Refused
			case errors.Is(err, analyst.ErrNotEvaluable):
				oc = batch.Refused
			case err != nil:
				oc = batch.Failed
			case analysis == nil:
				oc, why = batch.Refused, analyst.ReasonNoMove
			}
			if oc == batch.Refused && !known {
				s.refused.Note(scope, pos, settings, metID, why)
			}
			results <- analysed{pos: pos, analysis: analysis, outcome: oc, reason: why, known: known, err: err}
		}, true
	})
	go func() {
		job.wait()
		close(results)
	}()

	var done, evaluated, refused, failed, noMove int
	var refusals analyst.Refusals
	var record batch.Record
	for res := range results {
		oc := res.outcome
		if oc == batch.Evaluated {
			by, _ := analyst.Table(analyst.Author(res.analysis), metID, met)
			if err := rollouts.SaveRelaunchedAnalysis(ctx, s.opts.Storage, scope, res.pos.ID, res.analysis, by); err != nil {
				oc, res.err = batch.Failed, err
				slog.Warn("analysis sweep: saving the computed analysis failed", "engine", eng.Identity().Version, "position_id", res.pos.ID, "error", err)
			}
		}
		if res.outcome == batch.Failed {
			slog.Warn("analysis sweep: evaluating a position failed", "engine", eng.Identity().Version, "position_id", res.pos.ID, "error", res.err)
		}
		switch oc {
		case batch.Evaluated:
			evaluated++
		case batch.Refused:
			if res.reason == analyst.ReasonNoMove {
				noMove++
				break
			}
			refused++
			if !res.known {
				refusals.Count(res.reason)
			}
		case batch.Failed:
			failed++
		}
		if oc == batch.Failed {
			record.NoteFailure(res.pos.ID, res.err)
		} else {
			record.Note(res.pos.ID, oc, res.reason)
		}
		if oc == batch.Evaluated && analyst.OnBuiltInMET(eng, &res.pos, met) {
			record.NoteBuiltInMET(res.pos.ID)
		}
		// Monotone over positions PROCESSED, refused and failed included: a
		// sweep with unevaluable positions must still visibly reach total.
		done++
		progress.Done, progress.Evaluated, progress.Refused, progress.Failed, progress.NoMove = done, evaluated, refused, failed, noMove
		s.sweeps.set(scope, progress)
		emit(map[string]any{"event": "progress", "done": done, "total": total})
	}

	// The final event, however the sweep ends: what was done, the refusals by
	// reason, and the positions evaluated where a decision played is an Error.
	// "recourse" is always 0, no engine standing in for another. "builtInMet"
	// counts batch.PartBuiltInMET, and "builtInMetNotice" says what follows.
	tally := func(event string) map[string]any {
		// Of a sweep cancelled too: what it wrote is there to be read.
		found, err := batch.ErrorsAmong(context.WithoutCancel(ctx), s.opts.Storage, scope, record.IDs(batch.PartEvaluated))
		if err != nil {
			slog.Warn("analysis sweep: reading the errors found failed", "error", err)
		}
		if found == nil {
			found = []int64{}
		}
		counts := record.Tally()
		out := map[string]any{
			"errors": len(found), "errorIds": found,
			"event": event, "done": done, "total": total, "evaluated": evaluated, "recourse": 0, "builtInMet": counts.BuiltInMET,
			"refused": refused, "refusedBeaver": refusals.RefusedBeaver, "refusedTable": refusals.RefusedTable,
			"refusedRange": refusals.RefusedRange, "refusedMixed": counts.RefusedMixed,
			"failed": failed, "failedReason": counts.FailedReason, "noMove": noMove,
		}
		if counts.BuiltInMET > 0 {
			out["builtInMetNotice"] = batch.BuiltInMETNotice + ` Make the built-in table current (met.setCurrent, id 0), then run analyzeMissing with "cover": "other".`
		}
		return out
	}
	if ctx.Err() != nil {
		end("cancelled")
		emit(tally("cancelled"))
		return
	}
	if quotaSpent.Load() && done < total {
		// The tenant's engine time for the day ran out mid-sweep: what was
		// computed is saved, the rest waits for tomorrow's allowance.
		end("quota_exceeded")
		ev := tally("quota_exceeded")
		ev["quota"] = "analysisSecondsPerDay"
		emit(ev)
		return
	}
	end("done")
	emit(tally("done"))
}

type gammonnetCancelReq struct {
	JobID string `json:"jobId"`
}

func (s *Server) handleGammonNetAnalyzeCancel(w http.ResponseWriter, r *http.Request) {
	var req gammonnetCancelReq
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, "invalid JSON body", err)
		return
	}
	if req.JobID == "" {
		writeErrorCode(w, CodeInvalid, "jobId is required")
		return
	}
	if !s.gammonnetJobs.cancel(scopeOf(r), req.JobID) {
		writeErrorCode(w, CodeNotFound, "no in-flight job with that id")
		return
	}
	writeJSONResp(w, okResp{OK: true})
}

func drainPositions(ctx context.Context, s storage.Storage, scope string) ([]domain.Position, error) {
	var all []domain.Position
	for p, err := range s.Positions().List(ctx, scope, storage.ListOpts{}) {
		if err != nil {
			return nil, err
		}
		all = append(all, *p)
	}
	return all, nil
}
