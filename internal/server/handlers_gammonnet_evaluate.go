package server

import (
	"fmt"
	"net/http"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
)

// gammonnetEvaluateReq is one bare position to evaluate, given whole or as an
// XGID, like cubeMatrix. Nothing is read from or written to the tenant: the
// answer depends on the position alone.
type gammonnetEvaluateReq struct {
	Position *domain.Position `json:"position,omitempty"`
	XGID     string           `json:"xgid,omitempty"`
	// Engine is the analysis engine, "Grebe" or "gammonNet"; analyst.Choice
	// says which one an absent name is.
	Engine string `json:"engine,omitempty"`
	// Level is a level of the engine, "1-ply" (Quick, the default) or "2-ply" (Smart) for Grebe, "2-ply" for
	// gammonNet, in place of Ply.
	Level string `json:"level,omitempty"`
	// Ply is gammonNet's depth, 0 to 2 (default 2, the canonical depth);
	// deeper searches belong to analyzeMissing, which runs one at a time.
	// Refused with an engine whose levels are not plies.
	Ply *int `json:"ply,omitempty"`
	// PruneK is refused with an engine that has no pruning width; gammonNet
	// runs at its own.
	PruneK *int `json:"pruneK,omitempty"`
	// Candidates bounds the checker plays returned, 1 to 20 (default 5).
	Candidates int `json:"candidates"`
	// Moves, when given, values only these plays (dice set), ranked among
	// themselves, as the desktop panel re-runs the plays it has selected;
	// Candidates is then ignored. At most maxMovesEvaluated.
	Moves []string `json:"moves,omitempty"`
}

// maxMovesEvaluated bounds a targeted request: as many plays as Candidates
// may return.
const maxMovesEvaluated = 20

type gammonnetEvaluateResp struct {
	Decision string                       `json:"decision"`
	Depth    string                       `json:"depth"`
	Moves    []domain.CheckerMove         `json:"moves,omitempty"`
	Cube     *domain.DoublingCubeAnalysis `json:"cube,omitempty"`
}

func (s *Server) handleGammonNetEvaluate(w http.ResponseWriter, r *http.Request) {
	var req gammonnetEvaluateReq
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, "invalid JSON body", err)
		return
	}
	pos, err := cubeMatrixPositionOf(cubeMatrixReq{Position: req.Position, XGID: req.XGID})
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	if req.Candidates == 0 {
		req.Candidates = 5
	}
	if req.Candidates < 1 || req.Candidates > 20 {
		writeErrorCode(w, CodeInvalid, "candidates must be between 1 and 20")
		return
	}
	if len(req.Moves) > maxMovesEvaluated {
		writeErrorCode(w, CodeInvalid, fmt.Sprintf("at most %d moves", maxMovesEvaluated))
		return
	}
	settings, err := analyst.Choice{Engine: req.Engine, Level: req.Level, Ply: req.Ply, PruneK: req.PruneK, Candidates: req.Candidates}.Choose(2, 0)
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	// Not the client's: the workers keep an evaluator per pruning width.
	settings.PruneK = 0
	if ply, plies := settings.Ply(); plies && (ply > 2 || (req.Ply != nil && *req.Ply < 0)) {
		writeErrorCode(w, CodeInvalid, "ply must be between 0 and 2")
		return
	}
	scope := scopeOf(r)
	if s.refuseAnalysis(w, scope) {
		return
	}
	eng, _, err := settings.Resolve()
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	// The tenant's table values the verdict, as it values its analyses (ADR-0068).
	metID, met, err := mets.Current(r.Context(), s.opts.Storage, scope)
	if err != nil {
		writeStorageError(w, err)
		return
	}
	if !pos.IsMoney() {
		if err := analyst.CheckTable(eng, metID); err != nil {
			writeErrorCode(w, CodeInvalid, err.Error())
			return
		}
	}
	_, met = analyst.Table(eng, metID, met)
	// One position, queued on the shared workers like a sweep's: it waits its
	// tenant's turn, never more than a position's time per tenant ahead.
	// A client gone before its turn costs neither engine time nor quota.
	var res analyst.Verdict
	ran := s.analysis.run(r.Context(), scope, func(get searcherFor) {
		cost := get.clock()
		ev, release := boundEvaluator(r.Context(), get, settings)
		if ev == nil {
			// The worker could not build one: this says why.
			ev, err = eng.NewEvaluator(settings, analyst.Budget{})
		}
		switch {
		case err != nil:
		case len(req.Moves) > 0:
			res.Moves, err = ev.EvaluatePlays(pos, met, settings, req.Moves)
		default:
			res, err = ev.Evaluate(pos, met, settings)
		}
		release()
		s.quota.charge(scope, cost())
	})
	if !ran {
		if r.Context().Err() != nil {
			return
		}
		writeErrorCode(w, CodeUnavailable, "the daemon is stopping: no evaluation is taken")
		return
	}
	if err != nil {
		writeErrorCode(w, CodeInvalid, fmt.Sprintf("not evaluable: %v", err))
		return
	}
	out := gammonnetEvaluateResp{Decision: "checker", Moves: res.Moves, Cube: res.Cube}
	if res.Cube != nil {
		out.Decision = "cube"
		out.Depth = res.Cube.AnalysisDepth
	} else if len(res.Moves) > 0 {
		out.Depth = res.Moves[0].AnalysisDepth
	}
	writeJSONResp(w, out)
}
