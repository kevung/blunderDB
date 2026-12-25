package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/compare"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// /v1/gammonnet.compare — what the engine is worth on this tenant's own
// library: run the engine on positions analysed by someone else and fold the
// samples. What a comparison IS lives in engine/compare, shared with the
// desktop. Not streamed, no job id: it writes nothing and answers one small
// object; `limit` bounds the cost.

// gammonnetCompareReq asks for a comparison. Limit caps the positions looked
// at (0 = all); the search parameters default to the canonical ones (ADR-0013)
// exactly as the sweeps' do.
type gammonnetCompareReq struct {
	// Engine, Level, Ply and PruneK are the evaluate route's, the level
	// defaulting to the deepest.
	Engine string `json:"engine,omitempty"`
	Level  string `json:"level,omitempty"`
	Ply    *int   `json:"ply,omitempty"`
	PruneK *int   `json:"pruneK,omitempty"`
	Limit  int    `json:"limit"`
}

func (s *Server) handleGammonNetCompare(w http.ResponseWriter, r *http.Request) {
	var req gammonnetCompareReq
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeDecodeError(w, "invalid JSON body", err)
			return
		}
	}
	settings, err := analyst.Choice{
		Engine: req.Engine, Level: req.Level, Ply: req.Ply, PruneK: req.PruneK, Candidates: 1,
		Batch: req.Level == "" && req.Ply == nil,
	}.Choose()
	if err != nil {
		writeErrorCode(w, CodeInvalid, err.Error())
		return
	}

	ctx := r.Context()
	scope := scopeOf(r)
	if s.refuseAnalysis(w, scope) {
		return
	}
	positions, stored, err := gammonnetPositionsWithForeignAnalysis(ctx, s.opts.Storage, scope, req.Limit)
	if err != nil {
		writeStorageError(w, err)
		return
	}
	writeJSONResp(w, compareGathered(ctx, s.analysis, scope, positions, stored, settings, s.quota.spender(scope)))
}

// gammonnetCompareResp is the comparison, and whether the tenant's engine
// time ran out before every gathered position was looked at: such a
// comparison folds only some of the Gathered positions, and says so rather
// than pass for the whole library.
type gammonnetCompareResp struct {
	compare.Report
	Gathered      int  `json:"gathered"`
	QuotaExceeded bool `json:"quotaExceeded"`
}

// gammonnetPositionsWithForeignAnalysis returns the positions whose stored
// analysis somebody else than this build wrote, with that analysis — the only ones a
// comparison has anything to compare against.
func gammonnetPositionsWithForeignAnalysis(ctx context.Context, s storage.Storage, scope string, limit int) ([]domain.Position, []*domain.PositionAnalysis, error) {
	all, err := drainPositions(ctx, s, scope)
	if err != nil {
		return nil, nil, err
	}
	var positions []domain.Position
	var analyses []*domain.PositionAnalysis
	for _, p := range all {
		if ctx.Err() != nil {
			break
		}
		if limit > 0 && len(positions) >= limit {
			break
		}
		a, err := s.Analyses().Load(ctx, scope, p.ID)
		switch {
		case err == nil:
			if a != nil && analyst.IsImported(a) {
				positions = append(positions, p)
				analyses = append(analyses, a)
			}
		case errors.Is(err, storage.ErrNotFound):
			continue
		default:
			return nil, nil, err
		}
	}
	return positions, analyses, nil
}

// compareGathered runs the engine over the gathered positions, one unit of
// the shared workers per position, and folds the samples. It stops handing
// out positions once spend says the tenant's engine time is out.
func compareGathered(ctx context.Context, pool *analysisPool, scope string, positions []domain.Position, stored []*domain.PositionAnalysis, settings analyst.Settings, spend func(time.Duration) bool) gammonnetCompareResp {
	total := len(positions)
	if total == 0 {
		return gammonnetCompareResp{Report: compare.Aggregate(settings, nil)}
	}
	results := make([]compare.Sample, total)
	ran := make([]bool, total)
	err := pool.each(ctx, scope, total, spend, func(i int, get searcherFor) {
		ev, release := boundEvaluator(ctx, get, settings)
		defer release()
		if ev == nil {
			return
		}
		results[i] = compare.One(ev, settings, &positions[i], stored[i], positions[i].ID)
		ran[i] = !results[i].Canceled()
	})
	samples := make([]compare.Sample, 0, total)
	for i, ok := range ran {
		if ok {
			samples = append(samples, results[i])
		}
	}
	return gammonnetCompareResp{
		Report:        compare.Aggregate(settings, samples),
		Gathered:      total,
		QuotaExceeded: errors.Is(err, errAnalysisSpent) && len(samples) < total,
	}
}
