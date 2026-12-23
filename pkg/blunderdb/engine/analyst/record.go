package analyst

import (
	"errors"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// Analyze evaluates pos on ev and shapes the verdict into the analysis to
// store, which it does not write. A nil analysis with a nil error means
// "nothing to write, and that is not a failure": a dance, or a position the
// engine declines (ErrNotEvaluable). A nil ev builds one for this position.
func Analyze(ev Evaluator, pos domain.Position, met *engine.MET, s Settings) (*domain.PositionAnalysis, error) {
	e, _, err := s.Resolve()
	if err != nil {
		return nil, err
	}
	if ev == nil {
		if ev, err = e.NewEvaluator(s, Budget{}); err != nil {
			return nil, err
		}
	}
	v, err := ev.Evaluate(pos, met, s)
	if err != nil {
		if errors.Is(err, ErrNotEvaluable) {
			return nil, nil
		}
		return nil, err
	}
	a := &domain.PositionAnalysis{
		PositionID:            int(pos.ID),
		AnalysisEngineVersion: e.Identity().Version,
	}
	switch {
	case len(v.Moves) > 0:
		a.AnalysisType = "CheckerMove"
		a.CheckerAnalysis = &domain.CheckerAnalysis{Moves: v.Moves}
	case v.Cube != nil:
		a.AnalysisType = "DoublingCube"
		a.DoublingCubeAnalysis = v.Cube
	default:
		return nil, nil
	}
	return a, nil
}

// Table is the match equity table e values a verdict with, given the
// library's current one, and the id the verdict is stored under. An engine
// without the MET capability gets none and stores 0, which reads as the
// built-in Kazaross-XG2 (ADR-0068): its fixed table must be that one, or its
// verdicts would claim a table that did not value them.
func Table(e Engine, id int64, met *engine.MET) (int64, *engine.MET) {
	if !e.Capabilities().MET {
		return 0, nil
	}
	return id, met
}

// Supersede is what verdict leaves on a row holding existing (nil: none), by
// its author's rule: only that engine's earlier entries go
// (engine.Identity.Supersede).
func Supersede(existing *domain.PositionAnalysis, verdict domain.PositionAnalysis) domain.PositionAnalysis {
	return Author(&verdict).Identity().Supersede(existing, verdict)
}

// TagsRow reports whether a row holding merged, what verdict left there,
// is to be tagged with the table verdict was valued with. The tag speaks for
// the entry the row's columns are read from: when that one is another engine's
// of this build, the row's own tag stays.
func TagsRow(merged, verdict *domain.PositionAnalysis) bool {
	return Author(merged).Identity().Name == Author(verdict).Identity().Name
}

// IsStale is engine.Identity.IsStale for e at level depth among the engines of
// this build.
func IsStale(e Engine, a *domain.PositionAnalysis, depth string) bool {
	return e.Identity().IsStale(a, depth, identities()...)
}

// IsImported reports whether a's primary view holds an entry no engine of this
// build wrote.
func IsImported(a *domain.PositionAnalysis) bool { return !engine.OwnedBy(a, identities()...) }

// LabelPrefixes is what the rows IsStale may answer true for carry in their
// provenance column: the label of any engine of this build, since a row two of
// them analysed is labelled by one only.
func LabelPrefixes() []string {
	var out []string
	for _, id := range identities() {
		out = append(out, id.LabelPrefix())
	}
	return out
}

func identities() []engine.Identity {
	var ids []engine.Identity
	for _, e := range Engines() {
		ids = append(ids, e.Identity())
	}
	return ids
}
