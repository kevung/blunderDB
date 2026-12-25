package server

import (
	"errors"
	"net/http"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/evalmap"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
)

// /v1/gammonnet.cubeMatrix — the cube verdict at every score of a match. The
// grid is a property of a position, not a library: nothing to gather, store
// or scope. It takes a position rather than an id because the board is often
// unsaved, and shares evalmap with the Eval panel.

// cubeMatrixReq asks for one grid. Exactly one of Position or XGID is
// expected; XGID is the form a script or a paste has to hand.
type cubeMatrixReq struct {
	// Engine is an engine of this build, "Grebe", also the one of an absent name.
	Engine   string           `json:"engine,omitempty"`
	Position *domain.Position `json:"position,omitempty"`
	XGID     string           `json:"xgid,omitempty"`
	// MatchLength is the match the grid spans (default 7). Ply is 0 to 2
	// (default 0).
	MatchLength int `json:"matchLength"`
	Ply         int `json:"ply"`
	// PruneK is refused unless 0: no engine prunes.
	PruneK *int `json:"pruneK,omitempty"`
}

func (s *Server) handleGammonNetCubeMatrix(w http.ResponseWriter, r *http.Request) {
	var req cubeMatrixReq
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, "invalid JSON body", err)
		return
	}

	pos, err := cubeMatrixPositionOf(req)
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}
	if req.MatchLength == 0 {
		req.MatchLength = 7
	}
	if req.MatchLength < 1 || req.MatchLength > 25 {
		writeErrorCode(w, CodeInvalid, "matchLength must be between 1 and 25")
		return
	}
	// The depth bound every in-line computation on a bare position keeps
	// (ADR-0116); length and defaults stay the matrix's own.
	settings, err := evalmap.Request{Engine: req.Engine, Ply: req.Ply, PruneK: req.PruneK}.Settings()
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}

	scope := scopeOf(r)
	if s.refuseAnalysis(w, scope) {
		return
	}
	// The tenant's table values the grid, as it values its analyses (ADR-0068).
	_, met, err := mets.Current(r.Context(), s.opts.Storage, scope)
	if err != nil {
		writeStorageError(w, err)
		return
	}
	matrix, err := evalmap.ComputeCubeMatrix(r.Context(), pos, met, req.MatchLength, settings, s.analysisExec(r, scope, settings))
	writeMapResult(w, matrix, err)
}

// cubeMatrixPositionOf reads the one position the request carries, refusing
// both the empty request and the ambiguous one — a body giving a position AND
// an XGID has two answers and no way to say which was meant.
func cubeMatrixPositionOf(req cubeMatrixReq) (domain.Position, error) {
	switch {
	case req.Position != nil && req.XGID != "":
		return domain.Position{}, errors.New("give either position or xgid, not both")
	case req.Position != nil:
		return *req.Position, nil
	case req.XGID != "":
		return domain.DecodeXGID(req.XGID)
	default:
		return domain.Position{}, errors.New("a position or an xgid is required")
	}
}
