package batch

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// Cover says which positions of a reach a batch evaluates.
type Cover string

const (
	// Missing: the positions without an evaluation from any engine.
	Missing Cover = "missing"
	// Other: Missing, and the positions other sources evaluated and the
	// engine asked for did not. Its entry goes beside theirs (ADR-0113), before
	// a retired engine's; a position where it stands behind one is taken again.
	Other Cover = "other"
	// Stale: the positions whose entry by the engine asked for is outdated at
	// the level asked for. It replaces that entry and no other.
	Stale Cover = "stale"
)

// Scope is what an analysis batch works on. At most one of the four reaches is
// given; none at all is the whole library. A reach given empty is a mistake
// (Validate): a caller whose list came out empty asked for nothing, not for
// everything. Decoding keeps a list given empty whatever the tag, so omitempty
// only drops it when Go writes one, and the daemon refuses a body that names no
// reach without "library": true. omitempty is also the one tag Wails reads to
// make a field optional in the TypeScript bindings.
type Scope struct {
	Matches     []int64 `json:"matches,omitempty"`
	Tournaments []int64 `json:"tournaments,omitempty"`
	// Positions is a list the caller holds: a selection, the results on screen.
	Positions []int64 `json:"positions,omitempty"`
	// Query is a search, as the search bar takes it.
	Query *string `json:"query,omitempty"`
	// Cover is Missing when empty.
	Cover Cover `json:"cover,omitempty"`
}

// Validate refuses two reaches at once, a reach given empty, an id that is none
// and an unknown cover: read in silence, each would analyse something else than
// was asked.
func (s Scope) Validate() error {
	n := 0
	for name, ids := range map[string][]int64{"matches": s.Matches, "tournaments": s.Tournaments, "positions": s.Positions} {
		if ids == nil {
			continue
		}
		n++
		if len(ids) == 0 {
			return fmt.Errorf("an empty list of %s names nothing to analyse; give none for the whole library: %w", name, storage.ErrInvalid)
		}
		for _, id := range ids {
			if id <= 0 {
				return fmt.Errorf("%d is no id: %w", id, storage.ErrInvalid)
			}
		}
	}
	if s.Query != nil {
		n++
		if strings.TrimSpace(*s.Query) == "" {
			return fmt.Errorf("an empty query names nothing to analyse; give none for the whole library: %w", storage.ErrInvalid)
		}
	}
	if n > 1 {
		return fmt.Errorf("give matches, tournaments, positions or a query, one of them: %w", storage.ErrInvalid)
	}
	switch s.Cover {
	case "", Missing, Other, Stale:
		return nil
	}
	return fmt.Errorf("unknown cover %q; one of %s, %s, %s: %w", s.Cover, Missing, Other, Stale, storage.ErrInvalid)
}

// Library reports a scope whose reach is the whole library.
func (s Scope) Library() bool {
	return s.Matches == nil && s.Tournaments == nil && s.Positions == nil && s.Query == nil
}

// Work is a scope gathered: the positions a batch goes through.
type Work struct {
	// IDs are ascending, each once.
	IDs []int64
	// mixed holds those no verdict may join (engine.MixesEngines).
	mixed map[int64]struct{}
}

// Refuses reports a position the batch counts as refused, for the reason
// returned, without evaluating it.
func (w Work) Refuses(id int64) (analyst.Reason, bool) {
	if _, ok := w.mixed[id]; ok {
		return analyst.ReasonMixed, true
	}
	return "", false
}

// Evaluates is the positions of w the batch would evaluate: IDs less those it
// Refuses, the count announced before a launch. A refused position stays in IDs
// for the batch to report, but no launch changes it, so counted as work it
// would keep a library that has nothing left to do from ever reading zero.
func (w Work) Evaluates() []int64 {
	return slices.DeleteFunc(slices.Clone(w.IDs), func(id int64) bool {
		_, refused := w.Refuses(id)
		return refused
	})
}

// loadBatch bounds the analyses decoded at once.
const loadBatch = 2000

// Gather lists the positions s names, as the library is now. The result is a
// snapshot: the batch's own writes cannot reappear in it.
func Gather(ctx context.Context, st storage.Storage, tenant string, s Scope, settings analyst.Settings) (Work, error) {
	if err := s.Validate(); err != nil {
		return Work{}, err
	}
	eng, _, err := settings.Resolve()
	if err != nil {
		return Work{}, err
	}
	reach, err := s.reach(ctx, st, tenant)
	if err != nil {
		return Work{}, err
	}
	if s.Cover == Stale {
		ids, err := StaleAnalysisIDs(ctx, st, tenant, settings)
		return Work{IDs: within(ids, reach)}, err
	}
	missing, err := s.missing(ctx, st, tenant, reach)
	if err != nil || s.Cover != Other {
		return Work{IDs: missing}, err
	}
	beside, mixed, err := unheard(ctx, st, tenant, eng, reach)
	if err != nil {
		return Work{}, err
	}
	w := Work{IDs: append(missing, beside...), mixed: mixed}
	slices.Sort(w.IDs)
	return w, nil
}

// reach is the positions s names, nil for the whole library.
func (s Scope) reach(ctx context.Context, st storage.Storage, tenant string) (map[int64]struct{}, error) {
	if s.Library() {
		return nil, nil
	}
	if err := s.exists(ctx, st, tenant); err != nil {
		return nil, err
	}
	if s.Positions != nil {
		return setOf(s.Positions), nil
	}
	var f domain.SearchFilters
	switch {
	case s.Matches != nil:
		f.MatchIDsFilter = idList(s.Matches)
	case s.Tournaments != nil:
		f.TournamentIDsFilter = idList(s.Tournaments)
	default:
		var err error
		if f, err = rollouts.ParseQuery(*s.Query); err != nil {
			return nil, fmt.Errorf("%w: %w", storage.ErrInvalid, err)
		}
	}
	ids, err := st.Search().FindIDs(ctx, tenant, f, storage.ListOpts{})
	return setOf(ids), err
}

// exists refuses a scope naming what the library does not hold, and names all of
// it: gathered in silence, it would read as analysed already.
func (s Scope) exists(ctx context.Context, st storage.Storage, tenant string) error {
	held, err := s.Left(ctx, st, tenant)
	if err != nil {
		return err
	}
	for _, list := range []struct {
		one, many string
		ids, held []int64
	}{
		{"match", "matches", s.Matches, held.Matches},
		{"tournament", "tournaments", s.Tournaments, held.Tournaments},
		{"position", "positions", s.Positions, held.Positions},
	} {
		there := setOf(list.held)
		absent := slices.DeleteFunc(slices.Clone(list.ids), func(id int64) bool { _, ok := there[id]; return ok })
		if len(absent) == 0 {
			continue
		}
		name := list.one
		if len(absent) > 1 {
			name = list.many
		}
		return fmt.Errorf("%s %s: %w", name, strings.ReplaceAll(idList(absent), ";", ", "), storage.ErrNotFound)
	}
	return nil
}

// Left is s without the ids the library holds no more, for a caller that chose to
// go on with the rest. A list of which nothing is left comes out empty, which
// Validate refuses.
func (s Scope) Left(ctx context.Context, st storage.Storage, tenant string) (Scope, error) {
	var err error
	held := func(ids []int64, get func(id int64) error) []int64 {
		if ids == nil {
			return nil
		}
		out := []int64{}
		for _, id := range ids {
			if err != nil {
				break
			}
			switch e := get(id); {
			case e == nil:
				out = append(out, id)
			case !errors.Is(e, storage.ErrNotFound):
				err = e
			}
		}
		return out
	}
	s.Matches = held(s.Matches, func(id int64) error { _, err := st.Matches().Get(ctx, tenant, id); return err })
	s.Tournaments = held(s.Tournaments, func(id int64) error { _, err := st.Tournaments().Get(ctx, tenant, id); return err })
	if err == nil && s.Positions != nil {
		s.Positions, err = Held(ctx, st, tenant, s.Positions)
	}
	return s, err
}

// Held is the ids, in their order, whose position the library still has.
func Held(ctx context.Context, st storage.Storage, tenant string, ids []int64) ([]int64, error) {
	held := []int64{}
	for chunk := range slices.Chunk(ids, loadBatch) {
		positions, err := st.Positions().LoadByIDs(ctx, tenant, chunk)
		if err != nil {
			return nil, err
		}
		there := make(map[int64]struct{}, len(positions))
		for i := range positions {
			there[positions[i].ID] = struct{}{}
		}
		held = append(held, within(slices.Clone(chunk), there)...)
	}
	return held, nil
}

// idList writes ids as an id filter reads them. A comma between two ids would
// be a range.
func idList(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ";")
}

func setOf(ids []int64) map[int64]struct{} {
	set := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

// within is the ids of reach, in their order; all of them when reach is nil.
func within(ids []int64, reach map[int64]struct{}) []int64 {
	if reach == nil {
		return ids
	}
	return slices.DeleteFunc(ids, func(id int64) bool { _, ok := reach[id]; return !ok })
}

func (s Scope) missing(ctx context.Context, st storage.Storage, tenant string, reach map[int64]struct{}) ([]int64, error) {
	// One match has an index of its own; anything else scans the ids.
	if len(s.Matches) == 1 {
		return UnanalysedInMatch(ctx, st, tenant, s.Matches[0])
	}
	if reach != nil && len(reach) == 0 {
		return nil, nil
	}
	ids, err := Unanalysed(ctx, st, tenant)
	return within(ids, reach), err
}

// Unanalysed lists the positions of the library that lack an analysis, ascending:
// those without any, less the rolls without a legal play, which no engine has
// anything to say of and every batch would meet again.
func Unanalysed(ctx context.Context, st storage.Storage, tenant string) ([]int64, error) {
	var ids []int64
	for p, err := range st.Analyses().WithoutAnalysis(ctx, tenant, storage.ListOpts{}) {
		if err != nil {
			return nil, err
		}
		if !domain.NothingToPlay(p) {
			ids = append(ids, p.ID)
		}
	}
	return ids, nil
}

// UnanalysedInMatch is Unanalysed over the positions of one match.
func UnanalysedInMatch(ctx context.Context, st storage.Storage, tenant string, match int64) ([]int64, error) {
	ids, err := st.Analyses().WithoutAnalysisIDsInMatch(ctx, tenant, match)
	if err != nil {
		return nil, err
	}
	idle := map[int64]bool{}
	for chunk := range slices.Chunk(ids, loadBatch) {
		positions, err := st.Positions().LoadByIDs(ctx, tenant, chunk)
		if err != nil {
			return nil, err
		}
		for i := range positions {
			if domain.NothingToPlay(&positions[i]) {
				idle[positions[i].ID] = true
			}
		}
	}
	return slices.DeleteFunc(ids, func(id int64) bool { return idle[id] }), nil
}

// unheard is the positions of reach (nil: the library) some source evaluated
// and eng did not, and those where eng stands behind a retired engine. Left out
// are those another source than a retired engine leads and whose evaluation was
// valued with another match equity table than eng would use now, since one view
// would rank equities of two tables (ADR-0068). mixed is those among them whose
// analyses mix engines: listed so that the batch says it leaves them.
func unheard(ctx context.Context, st storage.Storage, tenant string, eng analyst.Engine, reach map[int64]struct{}) (ids []int64, mixed map[int64]struct{}, err error) {
	mixed = map[int64]struct{}{}
	var led []int64
	keep := func(id int64, a *domain.PositionAnalysis) {
		if hasEvaluation(a) && (!eng.Identity().Holds(a) || eng.Identity().BesideRetired(a)) {
			ids = append(ids, id)
			if analyst.IsImported(a) || analyst.SharesRow(eng, a) {
				led = append(led, id)
			}
			if engine.MixesEngines(a) {
				mixed[id] = struct{}{}
			}
		}
	}
	if reach == nil {
		for rec, err := range st.Analyses().WithEngine(ctx, tenant, "") {
			if err != nil {
				return nil, nil, err
			}
			keep(rec.PositionID, rec.Analysis)
		}
	} else {
		all := make([]int64, 0, len(reach))
		for id := range reach {
			all = append(all, id)
		}
		slices.Sort(all)
		for chunk := range slices.Chunk(all, loadBatch) {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			loaded, err := st.Analyses().LoadMany(ctx, tenant, chunk)
			if err != nil {
				return nil, nil, err
			}
			for _, id := range chunk {
				keep(id, loaded[id])
			}
		}
	}
	if len(led) == 0 {
		return ids, mixed, nil
	}
	current, _, err := mets.Current(ctx, st, tenant)
	if err != nil {
		return nil, nil, err
	}
	metID, _ := analyst.Table(eng.Identity(), current, nil)
	ids, err = sameTable(ctx, st, tenant, ids, led, metID)
	return ids, mixed, err
}

// hasEvaluation reports whether a says anything of its position beyond its XGID.
func hasEvaluation(a *domain.PositionAnalysis) bool {
	return a != nil && ((a.CheckerAnalysis != nil && len(a.CheckerAnalysis.Moves) > 0) || !a.DoublingCubeAnalysis.Blank())
}

// ErrorsAmong is the positions of ids where a decision played in a match of the
// library is an Error, by the threshold and the count of the statistics
// (ADR-0046, ADR-0124).
func ErrorsAmong(ctx context.Context, st storage.Storage, tenant string, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return st.Stats().ErrorsAmong(ctx, tenant, ids)
}

// GatherRollouts is the positions s names that carry no rollout at settings yet,
// less the rolls without a legal play. The cover of s says nothing here.
func GatherRollouts(ctx context.Context, st storage.Storage, tenant string, s Scope, settings rollout.Settings) ([]domain.Position, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	reach, err := s.reach(ctx, st, tenant)
	if err != nil {
		return nil, err
	}
	var positions []domain.Position
	if reach == nil {
		positions, err = rollouts.Gather(ctx, st, tenant, domain.SearchFilters{}, settings)
	} else {
		positions, err = rollouts.GatherIDs(ctx, st, tenant, slices.Sorted(maps.Keys(reach)), settings)
	}
	return slices.DeleteFunc(positions, func(p domain.Position) bool { return domain.NothingToPlay(&p) }), err
}
