package server

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/evalmap"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
)

// /v1/gammonnet.rolls — what each of the 21 rolls does for the player about
// to roll. Like cubeMatrix and evaluate, a property of one position: nothing
// is read from the tenant but its match equity table, nothing is written, and
// the depth stops at 2 ply, the bound evaluate keeps for a request answered
// in line. Each roll is a unit of the shared analysis workers.

type rollsReq struct {
	// Engine is an engine of this build, "Grebe", also the one of an absent name.
	Engine   string           `json:"engine,omitempty"`
	Position *domain.Position `json:"position,omitempty"`
	XGID     string           `json:"xgid,omitempty"`
	// Ply is 0 to 2 (default 2).
	Ply *int `json:"ply,omitempty"`
	// PruneK is refused unless 0: no engine prunes.
	PruneK *int `json:"pruneK,omitempty"`
	// Dice and Move, when Dice is set, play the position first: the answer is
	// then the opponent's replies to that play. Move is any legal play's
	// notation, empty for a roll that dances.
	Dice *[2]int `json:"dice,omitempty"`
	Move string  `json:"move,omitempty"`
}

func (s *Server) handleGammonNetRolls(w http.ResponseWriter, r *http.Request) {
	var req rollsReq
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, "invalid JSON body", err)
		return
	}
	pos, err := cubeMatrixPositionOf(cubeMatrixReq{Position: req.Position, XGID: req.XGID})
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	ply := 2
	if req.Ply != nil {
		ply = *req.Ply
	}
	settings, err := evalmap.Request{Engine: req.Engine, Ply: ply, PruneK: req.PruneK}.Settings()
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	if req.Dice != nil {
		if pos, err = evalmap.PositionAfterPlay(pos, req.Dice[0], req.Dice[1], req.Move); err != nil {
			writeErrorCode(w, CodeInvalid, err.Error())
			return
		}
	} else if req.Move != "" {
		writeErrorCode(w, CodeInvalid, "move needs dice")
		return
	}

	scope := scopeOf(r)
	if s.refuseAnalysis(w, scope) {
		return
	}
	_, met, err := mets.Current(r.Context(), s.opts.Storage, scope)
	if err != nil {
		writeStorageError(w, err)
		return
	}
	m, err := s.maps.RollMap(r.Context(), scope, pos, met, settings, s.analysisExec(r, scope, settings), nil)
	writeMapResult(w, m, err)
}

// analysisExec runs a map's cells as units of the shared analysis workers,
// charged to the tenant. A map is one answer: it is finished and charged even
// if the tenant's time runs out midway.
func (s *Server) analysisExec(r *http.Request, scope string, settings analyst.Settings) evalmap.CellExec {
	charge := s.quota.spender(scope)
	return func(n int, cell func(int, analyst.Evaluator)) error {
		var failed atomic.Pointer[error]
		err := s.analysis.each(r.Context(), scope, n, func(d time.Duration) bool {
			charge(d)
			return true
		}, func(i int, get searcherFor) {
			ev := get.evaluator(settings)
			if ev == nil {
				// The worker could not build one: this says why.
				if _, err := settings.NewEvaluator(analyst.Budget{}); err != nil {
					failed.CompareAndSwap(nil, &err)
				}
				return
			}
			cell(i, ev)
		})
		if f := failed.Load(); err == nil && f != nil {
			return *f
		}
		return err
	}
}

// writeMapResult answers a map request: nothing when the client left, 503
// when the daemon is stopping, the engine's refusal as invalid.
func writeMapResult(w http.ResponseWriter, result any, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		return // nobody is listening
	case errors.Is(err, errPoolClosed):
		writeErrorCode(w, CodeUnavailable, err.Error())
		return
	case err != nil:
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	writeJSONResp(w, result)
}
