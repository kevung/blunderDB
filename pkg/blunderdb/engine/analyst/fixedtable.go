package analyst

import (
	"fmt"
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// PreRoller is an evaluator that also values a position whose dice are set as
// it was before they were rolled, for the live panel.
type PreRoller interface {
	// PreRoll is the verdict on pos without its dice; its Cube is nil when the
	// engine gives the facts and declines the decision. It costs a search.
	PreRoll(pos domain.Position, met *engine.MET, s Settings) (Verdict, error)
}

// PlayRanker is an evaluator that values every legal play, for whoever offers
// them all rather than the best ones.
type PlayRanker interface {
	// RankPlays is Evaluate for a roll, with the plays the search left out too.
	// They follow the searched ones, best first, under the depth of
	// InstantLevel and without an EquityError: their equities compare with one
	// another and with no searched one's. At InstantLevel they all compare.
	RankPlays(pos domain.Position, met *engine.MET, s Settings) ([]domain.CheckerMove, error)
}

// RollValuer is an evaluator that values one roll, for a map of the 21.
type RollValuer interface {
	// ValueRoll is the best play of pos, whose dice are set, as Evaluate ranks
	// it, or the dance that Evaluate leaves out.
	ValueRoll(pos domain.Position, met *engine.MET, s Settings) (Roll, error)
}

// Roll is what a roll is worth to the player who makes it.
type Roll struct {
	// Move is the best play, "" when the roll dances.
	Move   string
	Dance  bool
	Equity float64
	// MarketLost: after it, the opponent would pass a double. nil when the
	// player has no cube to turn.
	MarketLost *bool
}

// UsesLibraryTable reports whether an engine of this build values a match score
// with the library's table: without one, choosing another than the built-in
// table would change no number.
func UsesLibraryTable() bool {
	return slices.ContainsFunc(Engines(), func(e Engine) bool { return e.Capabilities().MET })
}

// OnBuiltInMET reports whether by values pos with Kazaross-XG2 while met, the
// library's current table (nil: that same one), is another.
func OnBuiltInMET(by engine.Identity, pos *domain.Position, met *engine.MET) bool {
	return met != nil && !takesLibraryTable(by) && !pos.IsMoney()
}

// fixedTable is the evaluator of an engine without the MET capability. It
// never hands the engine a table, and says when that changed the numbers.
type fixedTable struct{ Evaluator }

func (f fixedTable) Evaluate(pos domain.Position, met *engine.MET, s Settings) (Verdict, error) {
	v, err := f.Evaluator.Evaluate(pos, nil, s)
	v.BuiltInMET = met != nil && !pos.IsMoney()
	return v, err
}

func (f fixedTable) EvaluatePlays(pos domain.Position, _ *engine.MET, s Settings, plays []string) ([]domain.CheckerMove, error) {
	return f.Evaluator.EvaluatePlays(pos, nil, s, plays)
}

func (f fixedTable) RankPlays(pos domain.Position, _ *engine.MET, s Settings) ([]domain.CheckerMove, error) {
	r, ok := f.Evaluator.(PlayRanker)
	if !ok {
		return nil, fmt.Errorf("%s ranks no more plays than it searches", s.Engine)
	}
	return r.RankPlays(pos, nil, s)
}

func (f fixedTable) PreRoll(pos domain.Position, met *engine.MET, s Settings) (Verdict, error) {
	pos.Dice = [2]int{}
	return f.Evaluate(pos, met, s)
}

func (f fixedTable) ValueRoll(pos domain.Position, _ *engine.MET, s Settings) (Roll, error) {
	r, ok := f.Evaluator.(RollValuer)
	if !ok {
		return Roll{}, fmt.Errorf("%s values no roll on its own", s.Engine)
	}
	return r.ValueRoll(pos, nil, s)
}
