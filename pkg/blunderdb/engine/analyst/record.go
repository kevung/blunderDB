package analyst

import (
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// Analyze evaluates pos on ev and shapes the verdict into the analysis to
// store, which it does not write. A nil analysis with a nil error is a position
// with nothing to decide, a dance; one the engine declines is an
// ErrNotEvaluable, with its reason (RefusalReason). Neither is a failure. A nil
// ev builds one for this position.
//
// played names the checker plays made at pos, in any importer's notation. Each
// is kept past s.Candidates and searched when the engine's own filter drops it:
// a played move without an equity is a decision no statistic counts.
func Analyze(ev Evaluator, pos domain.Position, met *engine.MET, s Settings, played ...string) (*domain.PositionAnalysis, error) {
	_, level, err := s.Resolve()
	if err != nil {
		return nil, err
	}
	if level.Name == InstantLevel {
		return nil, fmt.Errorf("the %s level is a first answer for the screen, never stored: choose %s", level.Name, levelNames(Default()))
	}
	if ev == nil {
		if ev, err = s.NewEvaluator(Budget{}); err != nil {
			return nil, err
		}
	}
	all := s
	all.Candidates = 0
	v, err := ev.Evaluate(pos, met, all)
	if err == nil && len(v.Moves) > 0 {
		v.Moves, err = keepPlayed(ev, pos, met, s, v.Moves, played)
	}
	if err != nil {
		return nil, err
	}
	a := &domain.PositionAnalysis{PositionID: int(pos.ID)}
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
	a.AnalysisEngineVersion = Author(a).Version
	return a, nil
}

// keepPlayed cuts moves, best first, to s.Candidates without losing a played
// one, and adds those moves lacks.
func keepPlayed(ev Evaluator, pos domain.Position, met *engine.MET, s Settings, moves []domain.CheckerMove, played []string) ([]domain.CheckerMove, error) {
	kept := make(map[string]bool)
	var legal []domain.CheckerMove
	var lacking []string
	for _, p := range played {
		if p == "" {
			continue
		}
		if m := engine.PlayedCandidate(&pos, moves, p); m != nil {
			kept[m.Move] = true
			continue
		}
		if legal == nil {
			for _, l := range domain.LegalMoves(&pos) {
				legal = append(legal, domain.CheckerMove{Move: l.Notation, AnalysisEngine: moves[0].AnalysisEngine})
			}
		}
		if m := engine.PlayedCandidate(&pos, legal, p); m != nil && !kept[m.Move] {
			kept[m.Move], lacking = true, append(lacking, m.Move)
		}
	}
	if s.Candidates > 0 && len(moves) > s.Candidates {
		cut := moves[:s.Candidates:s.Candidates]
		for _, m := range moves[s.Candidates:] {
			if kept[m.Move] {
				m.Index = len(cut)
				cut = append(cut, m)
			}
		}
		moves = cut
	}
	if len(lacking) == 0 {
		return moves, nil
	}
	added, err := ev.EvaluatePlays(pos, met, s, lacking)
	if err != nil {
		return nil, err
	}
	moves = append(moves, added...)
	engine.RankCheckerMoves(moves)
	return moves, nil
}

// Table is the match equity table by values a verdict with, given the library's
// current one, and the id the verdict is stored under: by is the engine that gave
// it (Author), not the one that was asked. An engine
// without the MET capability gets none and stores 0, which reads as the
// built-in Kazaross-XG2 (ADR-0068): its fixed table must be that one, or its
// verdicts would claim a table that did not value them.
func Table(by engine.Identity, id int64, met *engine.MET) (int64, *engine.MET) {
	if !takesLibraryTable(by) {
		return 0, nil
	}
	return id, met
}

// takesLibraryTable reports whether by values a match score with the library's
// table. A retired engine did.
func takesLibraryTable(by engine.Identity) bool {
	e, ok := ByName(by.Name)
	return !ok || e.Capabilities().MET
}

// Supersede is what verdict leaves on a row holding existing (nil: none), by
// its author's rule: only that engine's earlier entries go
// (engine.Identity.Supersede).
func Supersede(existing *domain.PositionAnalysis, verdict domain.PositionAnalysis) domain.PositionAnalysis {
	return Author(&verdict).Supersede(existing, verdict)
}

// Relaunch is Supersede for a verdict of an analysis the user started, a batch's:
// it takes the first place from a retired engine (engine.Identity.Relaunch).
func Relaunch(existing *domain.PositionAnalysis, verdict domain.PositionAnalysis) domain.PositionAnalysis {
	return Author(&verdict).Relaunch(existing, verdict)
}

// TagsRow reports whether a row holding merged, what verdict left there,
// is to be tagged with the table verdict was valued with. The tag speaks for
// the entry the row's columns are read from: when that one is another engine's
// of this build, or the verdict left nothing there, the row's own tag stays.
func TagsRow(merged, verdict *domain.PositionAnalysis) bool {
	return Author(verdict).Holds(merged) && Author(merged).Name == Author(verdict).Name
}

// IsStale is engine.Identity.IsStale for e at level depth among the engines of
// this build.
func IsStale(e Engine, a *domain.PositionAnalysis, depth string) bool {
	return e.Identity().IsStale(a, depth, identities()...)
}

// SharesRow reports whether a holds entries of another engine of this build
// than e, beside which e's would stay. Beside a retired engine's alone, a
// relaunched verdict of e leads and the row speaks for it.
func SharesRow(e Engine, a *domain.PositionAnalysis) bool {
	for _, other := range Engines() {
		if id := other.Identity(); id.Name != e.Identity().Name && id.Holds(a) {
			return true
		}
	}
	return false
}

// IsImported reports whether a's primary view holds an entry neither an engine
// of this build nor a retired one wrote.
func IsImported(a *domain.PositionAnalysis) bool { return !engine.OwnedBy(a, identities()...) }

// LabelPrefixes is what the rows IsStale may answer true for carry in their
// provenance column: the label of any engine of this build or retired, since a
// row two of them analysed is labelled by one only.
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
	return append(ids, engine.Retired()...)
}
