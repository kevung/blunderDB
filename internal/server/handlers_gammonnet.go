package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"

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
// composed here from the Storage contract's existing accessors
// (Positions().List, Analyses().Load/Save) rather than a new contract method,
// since both backends already satisfy them identically
// (storagetest/contract.go).
//
// /v1/gammonnet.sweepStale is the same shell run against a different gather:
// every position whose stored analysis is entirely gammonNet's own but stale
// at the requested ply — engine.Identity.IsStale is the single predicate
// the GUI/CLI batch (database/db_gammonnet_batch.go) and this route both
// call, never a second copy (CLI/GUI/server parity).
//
// gammonNetJobs reuses importRegistry's cancel-by-id bookkeeping under a
// separate instance, so cancelling an analysis run can never be confused with
// cancelling an import. The same registry, and the same
// /v1/gammonnet.analyzeMissing.cancel route, cancels either sweep by job id.

type gammonnetAnalyzeReq struct {
	// Engine is the analysis engine, "Grebe" or "gammonNet"; analyst.Choice
	// says which one an absent name is.
	Engine string `json:"engine,omitempty"`
	// Level is a level of the engine, "1-ply" (Quick) or "2-ply" (Smart, the default) for Grebe, "2-ply" for
	// gammonNet, in place of Ply.
	Level string `json:"level,omitempty"`
	// Ply and PruneK are gammonNet's depth and pruning width, refused with an
	// engine that has none.
	Ply        *int `json:"ply,omitempty"`
	PruneK     int  `json:"pruneK"`
	Candidates int  `json:"candidates"`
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

// gammonnetGather snapshots the positions one sweep run should process, from
// the settings it evaluates with (sweepStale needs them to compute its
// staleness target; analyzeMissing ignores them).
type gammonnetGather func(ctx context.Context, s storage.Storage, scope string, settings analyst.Settings) ([]domain.Position, error)

// handleGammonNetAnalyzeMissing streams NDJSON progress exactly like
// handleImport: {"event":"started",...} once, {"event":"progress",...} as
// positions complete, then {"event":"done",...} or {"event":"error",...}.
func (s *Server) handleGammonNetAnalyzeMissing(w http.ResponseWriter, r *http.Request) {
	s.runGammonNetSweep(w, r, func(ctx context.Context, st storage.Storage, scope string, _ analyst.Settings) ([]domain.Position, error) {
		return gammonnetPositionsWithoutAnalysis(ctx, st, scope)
	})
}

// handleGammonNetSweepStale is analyzeMissing's twin for re-analysis: same
// NDJSON shape, same worker pool, the only difference is which
// positions get gathered — every one whose analysis is entirely gammonNet's
// own but stale at the requested ply, instead of every one with no analysis
// at all.
func (s *Server) handleGammonNetSweepStale(w http.ResponseWriter, r *http.Request) {
	s.runGammonNetSweep(w, r, gammonnetPositionsWithStaleAnalysis)
}

// runGammonNetSweep decodes the request the two routes share and runs the sweep.
func (s *Server) runGammonNetSweep(w http.ResponseWriter, r *http.Request, gather gammonnetGather) {
	var req gammonnetAnalyzeReq
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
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
	}.Choose(0, 12)
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	s.runAnalysisSweep(w, r, settings, gather)
}

// runAnalysisSweep is the shell every sweep shares, whatever the engine:
// register a cancellable job, gather the positions to process
// (the only thing that differs between the two routes), evaluate them on
// NumCPU goroutines, and stream NDJSON progress. Evaluated/refused/failed are
// counted and reported in the final event — a nil analysis with a nil error
// (a dance) or analyst.ErrNotEvaluable (a match score beyond the MET's
// horizon) is "refused", not "failed": the two, and a genuine stall, must
// stay distinguishable from each other.
func (s *Server) runAnalysisSweep(w http.ResponseWriter, r *http.Request, settings analyst.Settings, gather gammonnetGather) {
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

	positions, err := gather(ctx, s.opts.Storage, scope, settings)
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
	type outcome int
	const (
		outcomeEvaluated outcome = iota
		outcomeRefused
		outcomeFailed
	)

	type analysed struct {
		pos      domain.Position
		analysis *domain.PositionAnalysis
		outcome  outcome
		reason   analyst.Reason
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
			known := s.refused.Known(scope, pos, settings, metID)
			if !known {
				analysis, err = analyst.Analyze(ev, pos, met, settings, played[pos.ID]...)
			}
			release()
			if !spend(cost()) {
				quotaSpent.Store(true)
			}
			if analyst.IsCanceled(err) {
				return // not a failure: the position is picked up on the next sweep
			}
			oc := outcomeEvaluated
			switch {
			case known:
				oc = outcomeRefused
			case errors.Is(err, analyst.ErrNotEvaluable):
				oc = outcomeRefused
			case err != nil:
				oc = outcomeFailed
				slog.Warn("analysis sweep: evaluating a position failed", "engine", eng.Identity().Version, "position_id", pos.ID, "error", err)
			case analysis == nil:
				oc = outcomeRefused
			}
			if oc == outcomeRefused && !known {
				s.refused.Note(scope, pos, settings, metID)
			}
			results <- analysed{pos: pos, analysis: analysis, outcome: oc, reason: analyst.RefusalReason(err)}
		}, true
	})
	go func() {
		job.wait()
		close(results)
	}()

	var done, evaluated, recourse, refused, failed int
	var refusals analyst.Refusals
	for res := range results {
		oc := res.outcome
		if oc == outcomeEvaluated {
			by, _ := analyst.Table(analyst.Author(res.analysis), metID, met)
			if err := rollouts.SaveValuedAnalysis(ctx, s.opts.Storage, scope, res.pos.ID, res.analysis, by, eng); err != nil {
				oc = outcomeFailed
				slog.Warn("analysis sweep: saving the computed analysis failed", "engine", eng.Identity().Version, "position_id", res.pos.ID, "error", err)
			}
		}
		switch oc {
		case outcomeEvaluated:
			evaluated++
			if analyst.ByRecourse(settings, res.analysis) {
				recourse++
			}
		case outcomeRefused:
			refused++
			refusals.Count(res.reason)
		case outcomeFailed:
			failed++
		}
		// Monotone over positions PROCESSED, refused and failed included: a
		// sweep with unevaluable positions must still visibly reach total.
		done++
		progress.Done, progress.Evaluated, progress.Refused, progress.Failed = done, evaluated, refused, failed
		s.sweeps.set(scope, progress)
		emit(map[string]any{"event": "progress", "done": done, "total": total})
	}

	// The final event, however the sweep ends: what was done, the part gammonNet
	// did in the default engine's place, and the refusals it would evaluate.
	tally := func(event string) map[string]any {
		return map[string]any{
			"event": event, "done": done, "total": total, "evaluated": evaluated, "recourse": recourse,
			"refused": refused, "refusedBeaver": refusals.RefusedBeaver, "refusedTable": refusals.RefusedTable,
			"refusedRange": refusals.RefusedRange, "failed": failed,
		}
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

// gammonnetPositionsWithoutAnalysis snapshots every position in scope that has
// no analysis row at all (ADR-0013's gap rule: not "no gammonNet analysis" —
// a Position already analysed by XG/GNUbg/BGBlitz is never touched).
//
// One query, not one per position: with the SQLite backend's single
// connection, Load cannot run while List still holds its rows, so listing
// then probing each one would serialize a round trip per row instead of
// letting the database state the gap in one join.
//
// Still a snapshot rather than a live cursor, and deliberately so: the sweep
// writes the analyses it computes, so a position it has just filled must not
// be a row the cursor has yet to reach. Draining first is also the resume
// mechanism ADR-0013 asks for — a fresh call finds whatever is still missing,
// with no journal.
func gammonnetPositionsWithoutAnalysis(ctx context.Context, s storage.Storage, scope string) ([]domain.Position, error) {
	var missing []domain.Position
	for p, err := range s.Analyses().WithoutAnalysis(ctx, scope, storage.ListOpts{}) {
		if err != nil {
			return nil, err
		}
		if ctx.Err() != nil {
			return missing, nil
		}
		missing = append(missing, *p)
	}
	return missing, nil
}

// gammonnetPositionsWithStaleAnalysis snapshots the positions
// rollouts.StaleAnalysisIDs lists, the desktop's and the CLI's list too. A
// position with no analysis at all is left to analyzeMissing.
func gammonnetPositionsWithStaleAnalysis(ctx context.Context, s storage.Storage, scope string, settings analyst.Settings) ([]domain.Position, error) {
	staleIDs, err := rollouts.StaleAnalysisIDs(ctx, s, scope, settings)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil || len(staleIDs) == 0 {
		return nil, nil
	}
	return s.Positions().LoadByIDs(ctx, scope, staleIDs)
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
