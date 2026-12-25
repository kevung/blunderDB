package database

import (
	"context"
	"errors"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// The outcomes SaveDisplayedEvaluation returns, for the caller to say. Plain
// strings, not a named type: the Wails binding would name a type it never
// generates.
const (
	// EvaluationWritten: the verdict now stands on the position.
	EvaluationWritten = "written"
	// EvaluationKept: the position already carried an evaluation, kept whole.
	EvaluationKept = "kept"
	// EvaluationMETChanged: the library's match equity table changed since
	// the verdict was computed; it would be labelled with a table that did
	// not value it (ADR-0068), so nothing is written.
	EvaluationMETChanged = "metChanged"
	// EvaluationProvisional: the verdict is the first answer of a progressive
	// evaluation, never stored.
	EvaluationProvisional = "provisional"
)

// SaveDisplayedEvaluation writes a verdict the Eval panel computed
// on the board (the moves when dice are set, the cube otherwise) onto a
// stored position, unless that position already carries an evaluation.
// metID is the table the verdict was valued with (0: the built-in one).
//
// The verdict is the engine's own output, the one the
// batch writes, so it is already on the storage scale (ADR-0019); it is
// written by the batch's rule (analyst.Supersede) with its table id.
//
// An existing evaluation — any engine, any depth, a rollout — is kept
// whole: a 0-ply verdict on screen must never replace an imported XG
// analysis or a deeper one of ours. Only a position another engine of this
// build alone has analysed also receives the verdict, beside that one, as a
// second source (roomBeside), and never in its place: saving a board is no
// analysis the user asked for. A row holding only an XGID (a scratch
// board saved before) counts as unevaluated and receives the verdict.
func (d *Database) SaveDisplayedEvaluation(positionID int64, verdict PositionAnalysis, metID int64) (string, error) {
	hasMoves := verdict.CheckerAnalysis != nil && len(verdict.CheckerAnalysis.Moves) > 0
	if !hasMoves && verdict.DoublingCubeAnalysis == nil {
		return "", errors.New("save displayed evaluation: the verdict holds neither moves nor a cube analysis")
	}

	author := analyst.Author(&verdict)
	if provisional(&verdict) {
		return EvaluationProvisional, nil
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	ctx := context.Background()

	stored, err := d.store.Analyses().Load(ctx, "", positionID)
	switch {
	case err == nil:
		if analysisHasEvaluation(stored) {
			room, err := d.roomBeside(ctx, positionID, stored, author, metID)
			if err != nil {
				return "", err
			}
			if !room {
				return EvaluationKept, nil
			}
		}
	case !errors.Is(err, storage.ErrNotFound):
		return "", err
	}

	current, _, err := mets.Current(ctx, d.store, "")
	if err != nil {
		return "", err
	}
	if current, _ = analyst.Table(author, current, nil); current != metID {
		return EvaluationMETChanged, nil
	}

	out := PositionAnalysis{AnalysisEngineVersion: author.Identity().Version}
	if hasMoves {
		out.AnalysisType = "CheckerMove"
		out.CheckerAnalysis = &CheckerAnalysis{Moves: verdict.CheckerAnalysis.Moves}
	} else {
		out.AnalysisType = "DoublingCube"
		cube := *verdict.DoublingCubeAnalysis
		out.DoublingCubeAnalysis = &cube
	}
	if err := d.saveAnalysisLocked(positionID, out, &metID, analyst.Supersede); err != nil {
		return "", err
	}
	return EvaluationWritten, nil
}

// provisional reports a verdict holding an instant answer, the first of a
// progressive evaluation: shown, never stored (ADR-0132). One such play is
// enough, wherever it ranks: a search leaves out the plays it did not take
// deeper, so it can only come from a list still being refined.
func provisional(verdict *PositionAnalysis) bool {
	if verdict.CheckerAnalysis != nil {
		for _, m := range verdict.CheckerAnalysis.Moves {
			if domain.AnalysisDepthRank(m.AnalysisDepth) == 0 {
				return true
			}
		}
	}
	_, depth, _ := engine.AnalysisProvenance(verdict)
	return depth == 0
}

// roomBeside reports whether author's verdict may join stored as a second
// source: stored holds entries of other engines of this build only, none of
// author's, no imported one and no rollout, all valued with the table metID.
// Two tables in one merged view would rank equities that do not compare.
func (d *Database) roomBeside(ctx context.Context, positionID int64, stored *PositionAnalysis, author analyst.Engine, metID int64) (bool, error) {
	if len(stored.Rollouts) > 0 || analyst.IsImported(stored) || author.Identity().Holds(stored) {
		return false, nil
	}
	table, err := d.store.MatchEquityTables().OfAnalysis(ctx, "", positionID)
	return table == metID, err
}

// analysisHasEvaluation reports whether a stored analysis says something
// about the position beyond its identity.
func analysisHasEvaluation(a *PositionAnalysis) bool {
	if a == nil {
		return false
	}
	if a.CheckerAnalysis != nil && len(a.CheckerAnalysis.Moves) > 0 {
		return true
	}
	if len(a.AllCubeAnalyses) > 0 || len(a.Rollouts) > 0 {
		return true
	}
	return !a.DoublingCubeAnalysis.Blank()
}
