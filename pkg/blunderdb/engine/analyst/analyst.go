// Package analyst is the seam an analysis engine is chosen through. Whatever
// values a position to show it or to store it — the live panel, the analysis
// batch, the CLI, the daemon — holds an Engine and never the package that
// implements it, so a second engine is one more entry in the registry.
//
// What is built on gammonNet's own search stays on engine/gammonnet, though no
// analysis is made with it any more: the Duel, the transcription and its
// assistant. A rollout has its own seam, engine/rollout's player.
package analyst

import (
	"context"
	"errors"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// Cores is the budget of cores every engine shares: a batch of one engine and
// the live panel of another must not oversubscribe the machine together.
type Cores = cores.Cores

// ProcessCores is the process's one budget.
func ProcessCores() *Cores { return cores.Process() }

// ErrNotEvaluable marks a position the engine declines to answer for, as
// opposed to a malformed position or a breakage: a refusal is an answer
// (ADR-0019 rule 4).
var ErrNotEvaluable = errors.New("analyst: not evaluable")

// IsCanceled reports whether err comes from an interrupted search. An
// engine's own cancellation error wraps context.Canceled.
func IsCanceled(err error) bool { return errors.Is(err, context.Canceled) }

// Engine is one analysis engine of this build. It is stateless and safe for
// concurrent use; the state of a search is its Evaluator's.
type Engine interface {
	// Identity names the engine and tells its stored entries from others'.
	Identity() engine.Identity
	Capabilities() Capabilities
	// Levels lists what the engine proposes, from the fastest to the
	// strongest.
	Levels() []Level
	// Level resolves a name; false when the engine has no such level. It may
	// accept names Levels does not list.
	Level(name string) (Level, bool)
	// NewEvaluator builds the engine's own evaluator, searching at s's level.
	// Callers go through Settings.NewEvaluator.
	NewEvaluator(s Settings, b Budget) (Evaluator, error)
}

// Capabilities is what a caller may ask of an engine. What an engine lacks is
// refused where it would change the answer (Refusal, Choose), or replaced and
// said to be (Verdict.BuiltInMET), never approximated in silence.
type Capabilities struct {
	// Beavers: the verdict of a money cube accounts for the session's beaver
	// rule. Without it, a position where the opponent would beaver is refused.
	Beavers bool
	// MET: the engine values a match score with the library's match equity
	// table. Without it the engine's table is fixed, and must be Kazaross-XG2
	// (see Table), which then values a match score whatever the library's is.
	MET bool
	// Pruning: Settings.PruneK means something.
	Pruning bool
}

// InstantLevel names the level of a first answer on the screen: the bare
// network, on all the legal plays or on the cube. An engine may have it without
// listing it in Levels, since no analysis is stored at it (Analyze).
const InstantLevel = "Instant"

// Level is one strength an engine runs at. A level is a name, not a number of
// plies: an engine whose depth varies with the phase of the game or the kind
// of decision has levels all the same.
type Level struct {
	Name string
	// Depth is the AnalysisDepth label a verdict at this level is stored
	// under, for every kind of decision: a stored entry with another label is
	// stale at this level (engine.Identity.IsStale).
	Depth string
	// Instant: cheap enough to run on a gesture. It searches serially, takes
	// no token of the budget and must never wait behind a deeper search.
	Instant bool
}

// Text is the level as a user reads it, its depth first: "2-ply (Smart)", or
// the name alone when it is a depth already.
func (l Level) Text() string {
	if t := domain.AnalysisDepthText(l.Depth); t != l.Depth {
		return t + " (" + l.Name + ")"
	}
	return l.Name
}

// Settings is what one evaluation is asked to run.
type Settings struct {
	// Engine is an engine's name; "" is the default engine.
	Engine string `json:"engine"`
	// Level is one of the engine's level names.
	Level string `json:"level"`
	// PruneK is the pruning width of an engine that prunes, 0 for its own.
	PruneK int `json:"pruneK"`
	// Candidates bounds the checker plays returned, 0 for all of them.
	Candidates int `json:"candidates"`
	// Unchosen: no one chose Engine, it is the default. It says so on the screen
	// and changes no answer.
	Unchosen bool `json:"unchosen,omitempty"`
	// Searched: no exact table answers, only the search. For a caller that asks
	// one position at many scores: an engine may hold a table a score, tens of
	// megabytes each (engine/grebe). No user chooses it.
	Searched bool `json:"-"`
}

// Resolve finds the engine and the level s names.
func (s Settings) Resolve() (Engine, Level, error) {
	e, ok := ByName(s.Engine)
	if !ok {
		e, ok = retiredNamed(s.Engine)
	}
	if !ok {
		return nil, Level{}, unknownEngine(s.Engine)
	}
	l, ok := e.Level(s.Level)
	if !ok {
		return nil, Level{}, noLevel(e, s.Level)
	}
	return e, l, nil
}

// NewEvaluator resolves s and builds its engine's evaluator, with what stands
// in for the capabilities it lacks: the one way a caller gets an evaluator.
func (s Settings) NewEvaluator(b Budget) (Evaluator, error) {
	e, _, err := s.Resolve()
	if err != nil {
		return nil, err
	}
	ev, err := e.NewEvaluator(s, b)
	if err != nil || e.Capabilities().MET {
		return ev, err
	}
	return fixedTable{ev}, nil
}

// Budget is where an evaluator's searches take the cores they fork into.
type Budget struct {
	// Cores is the budget; nil is ProcessCores.
	Cores *Cores
	// Yields parks the searches while a visible computation claims the
	// process budget (Cores.Claim): a batch's evaluators do, ADR-0120.
	Yields bool
}

// Evaluator runs the searches of one goroutine, one after the other, and
// keeps its buffers and caches between them. It is not safe for concurrent
// use. Whatever it keeps never changes an answer.
//
// Each call names its settings: an evaluator answers at any level of its
// engine, with the PruneK it was built with.
type Evaluator interface {
	// Evaluate values pos: its plays when dice are set, its cube otherwise,
	// in pos's own referential (ADR-0019). met is the library's match equity
	// table (nil: the built-in one); an engine without the MET capability is
	// never given one. A refusal wraps ErrNotEvaluable.
	Evaluate(pos domain.Position, met *engine.MET, s Settings) (Verdict, error)
	// EvaluatePlays values only the named plays of pos, best first among
	// themselves. A name that is not a legal play is an error.
	EvaluatePlays(pos domain.Position, met *engine.MET, s Settings, plays []string) ([]domain.CheckerMove, error)
	// Bind ties the searches run until release to ctx: once it is done, the
	// search in flight returns an error IsCanceled recognises.
	Bind(ctx context.Context) (release func())
	// LentTime is the time helpers have spent on this evaluator's searches so
	// far, which a caller that prices engine time adds to its own.
	LentTime() time.Duration
}

// Verdict is what evaluating a position gives: Moves when dice are set, Cube
// otherwise, never both, and neither when there is nothing to decide.
type Verdict struct {
	Moves []domain.CheckerMove
	Cube  *domain.DoublingCubeAnalysis
	// CubeVerdict is the cube verdict as a value, beside the English string
	// Cube carries (ADR-0019 rule 6); "" without Cube.
	CubeVerdict race.Verdict
	// PreRoll is the position's fact vector before the dice, when the
	// evaluation had it for free.
	PreRoll *Facts
	// BuiltInMET: Kazaross-XG2 valued this match score in the place of the
	// library's table, which the engine cannot use (OnBuiltInMET).
	BuiltInMET bool
}

// Facts is a position's fact vector before any dice are rolled: chances of
// the player on roll and cubeless equity, in the position's own referential
// (ADR-0017, ADR-0019).
type Facts struct {
	PlayerWinChance          float64
	PlayerGammonChance       float64
	PlayerBackgammonChance   float64
	OpponentWinChance        float64
	OpponentGammonChance     float64
	OpponentBackgammonChance float64
	CubelessEquity           float64
}

// PanelEvaluator is what gammonNet adds for the live panel, beside the decision
// itself. Another engine's lines are read off its verdict on the position
// before the dice (PreRoller, RaceOf).
type PanelEvaluator interface {
	// PreRollFacts is the fact vector of a pos whose dice are set, before
	// they were rolled; nil when the engine has none to give. It may cost a
	// search.
	PreRollFacts(pos *domain.Position, met *engine.MET, s Settings) *Facts
	// RaceRegime is the "evaluated" regime of the race panel (ADR-0012), nil
	// when pos is no pure bearoff or the exact table answers better.
	RaceRegime(pos *domain.Position, met *engine.MET, s Settings) *race.Eval
}
