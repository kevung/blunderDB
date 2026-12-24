package analyst

import (
	"context"
	"errors"
	"hash/maphash"
	"sync"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// recourseOf is what values the positions the engine of s declines, when no one
// chose that engine: gammonNet, at its canonical depth. A user who did choose
// one is answered by it alone.
func recourseOf(s Settings) Settings { return AtPly(gammonnet.DefaultPly, 0, s.Candidates) }

// PreRoller is an evaluator that also values a position whose dice are set as
// it was before they were rolled, for the live panel.
type PreRoller interface {
	// PreRoll is the verdict on pos without its dice; its Cube is nil when the
	// engine gives the facts and declines the decision. It costs a search.
	PreRoll(pos domain.Position, met *engine.MET, s Settings) (Verdict, error)
}

// answering is the evaluator of an engine that lacks a capability, and the one
// place where what it lacks is dealt with: a match score under a table the
// engine cannot use is refused, and any refusal goes to the recourse when
// Settings.Unchosen says so. The verdict carries the label of whoever gave it
// (Author).
type answering struct {
	Evaluator
	engine Engine
	budget Budget

	// recourse is built on the first refusal, bound to ctx like the engine's.
	recourse Evaluator
	ctx      context.Context
	unbind   func()
}

// table is the match equity table the engine is handed for pos, or its refusal.
func (a *answering) table(pos *domain.Position, met *engine.MET) (*engine.MET, error) {
	if met == nil || a.engine.Capabilities().MET {
		return met, nil
	}
	if pos.IsMoney() {
		return nil, nil
	}
	return nil, refuse(ReasonTable, "%s values a match score with Kazaross-XG2 only, and this library uses another match equity table: make the built-in one current, or choose %s",
		a.engine.Identity().Name, gammonnet.Identity.Name)
}

func (a *answering) Evaluate(pos domain.Position, met *engine.MET, s Settings) (Verdict, error) {
	v, err := a.own(pos, met, s)
	if r := a.instead(s, err); r != nil {
		return r.Evaluate(pos, met, recourseOf(s))
	}
	return v, err
}

func (a *answering) own(pos domain.Position, met *engine.MET, s Settings) (Verdict, error) {
	met, err := a.table(&pos, met)
	if err != nil {
		return Verdict{}, err
	}
	return a.Evaluator.Evaluate(pos, met, s)
}

func (a *answering) EvaluatePlays(pos domain.Position, met *engine.MET, s Settings, plays []string) ([]domain.CheckerMove, error) {
	own, err := a.table(&pos, met)
	var moves []domain.CheckerMove
	if err == nil {
		moves, err = a.Evaluator.EvaluatePlays(pos, own, s, plays)
	}
	if r := a.instead(s, err); r != nil {
		return r.EvaluatePlays(pos, met, recourseOf(s), plays)
	}
	return moves, err
}

func (a *answering) PreRoll(pos domain.Position, met *engine.MET, s Settings) (Verdict, error) {
	pos.Dice = [2]int{}
	v, err := a.own(pos, met, s)
	if v.PreRoll != nil {
		return v, nil
	}
	if r := a.instead(s, err); r != nil {
		return r.Evaluate(pos, met, recourseOf(s))
	}
	return v, err
}

// instead is the recourse when err is a refusal it answers for, else nil.
func (a *answering) instead(s Settings, err error) Evaluator {
	if !s.Unchosen || !errors.Is(err, ErrNotEvaluable) {
		return nil
	}
	if a.recourse == nil {
		r, err := gammonNet{}.NewEvaluator(recourseOf(s), a.budget)
		if err != nil {
			return nil
		}
		a.recourse = r
		if a.ctx != nil {
			a.unbind = r.Bind(a.ctx)
		}
	}
	return a.recourse
}

func (a *answering) Bind(ctx context.Context) (release func()) {
	own := a.Evaluator.Bind(ctx)
	a.ctx = ctx
	if a.recourse != nil {
		a.unbind = a.recourse.Bind(ctx)
	}
	return func() {
		own()
		if a.unbind != nil {
			a.unbind()
		}
		a.ctx, a.unbind = nil, nil
	}
}

func (a *answering) LentTime() time.Duration {
	d := a.Evaluator.LentTime()
	if a.recourse != nil {
		d += a.recourse.LentTime()
	}
	return d
}

// ByRecourse reports whether a verdict asked with s was given by the recourse.
func ByRecourse(s Settings, verdict *domain.PositionAnalysis) bool {
	return s.Unchosen && Author(verdict).Identity().Name != s.Engine
}

// Refusals counts the positions an engine declined and gammonNet evaluates, by
// what the engine lacks. A refusal without a Reason is in none: no engine of
// this build answers it.
type Refusals struct {
	// RefusedBeaver, RefusedTable and RefusedRange count ReasonBeaver,
	// ReasonTable and ReasonRange.
	RefusedBeaver int `json:"refusedBeaver,omitempty"`
	RefusedTable  int `json:"refusedTable,omitempty"`
	RefusedRange  int `json:"refusedRange,omitempty"`
}

// Count adds one refusal.
func (r *Refusals) Count(reason Reason) {
	switch reason {
	case ReasonBeaver:
		r.RefusedBeaver++
	case ReasonTable:
		r.RefusedTable++
	case ReasonRange:
		r.RefusedRange++
	}
}

// Add adds o's refusals.
func (r *Refusals) Add(o Refusals) {
	r.RefusedBeaver += o.RefusedBeaver
	r.RefusedTable += o.RefusedTable
	r.RefusedRange += o.RefusedRange
}

// Total is how many positions gammonNet would evaluate.
func (r Refusals) Total() int { return r.RefusedBeaver + r.RefusedTable + r.RefusedRange }

// RefusalMemo remembers the positions a pass declined for as long as the
// process lives, so that the next one, which finds them still without an
// analysis, neither searches them again nor reports them as news, and still
// tells why. The zero
// value is ready; safe for concurrent use.
type RefusalMemo struct {
	mu sync.Mutex
	// seen is keyed by hashes: a library may have a million positions refused.
	seen map[uint64]Reason
	seed maphash.Seed
}

func (m *RefusalMemo) key(library string, pos domain.Position, s Settings, metID int64) uint64 {
	if m.seen == nil {
		m.seen, m.seed = map[uint64]Reason{}, maphash.MakeSeed()
	}
	s.Candidates = 0
	return maphash.Comparable(m.seed, struct {
		library string
		pos     domain.Position
		s       Settings
		metID   int64
	}{library, pos, s, metID})
}

// Note records that s declined pos in library under its table metID, and why.
func (m *RefusalMemo) Note(library string, pos domain.Position, s Settings, metID int64, why Reason) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := m.key(library, pos, s, metID)
	m.seen[k] = why
}

// Known is the reason Note was given for the same position, false when it was
// not called for it.
func (m *RefusalMemo) Known(library string, pos domain.Position, s Settings, metID int64) (Reason, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	why, ok := m.seen[m.key(library, pos, s, metID)]
	return why, ok
}
