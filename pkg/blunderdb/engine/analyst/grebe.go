package analyst

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/grebe"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// grebeEngine is engine/grebe behind the seam. It has no beaver rule and one
// match equity table, Kazaross-XG2.
type grebeEngine struct{}

// GrebeIdentity is what tells Grebe's stored entries from another engine's:
// its version is the reference build the port reproduces.
var GrebeIdentity = engine.Identity{
	Name:    "Grebe",
	Version: "Grebe " + strings.TrimPrefix(grebe.EngineVersion, "grebe-"),
}

// grebeTier is one of the reference's tiers: its name, which is also the depth
// label its verdicts are stored under, and how an evaluator is set to it.
type grebeTier struct {
	name string
	aim  func(*grebe.Evaluator)
}

// grebeTiers lists the tiers from the fastest to the strongest.
var grebeTiers = []grebeTier{
	{"Quick", func(*grebe.Evaluator) {}},
}

func grebeTierNamed(name string) (grebeTier, error) {
	for _, t := range grebeTiers {
		if t.name == name {
			return t, nil
		}
	}
	return grebeTier{}, noLevel(grebeEngine{}, name)
}

func (grebeEngine) Identity() engine.Identity { return GrebeIdentity }

func (grebeEngine) Capabilities() Capabilities { return Capabilities{} }

func (g grebeEngine) Levels() []Level {
	levels := make([]Level, len(grebeTiers))
	for i, t := range grebeTiers {
		levels[i], _ = g.Level(t.name)
	}
	return levels
}

// Level never answers Instant: the first decision of a long bear-off fills an
// exact table, which takes seconds, and must stay cancellable.
func (grebeEngine) Level(name string) (Level, bool) {
	_, err := grebeTierNamed(name)
	return Level{Name: name, Depth: name}, err == nil
}

func (grebeEngine) NewEvaluator(s Settings, b Budget) (Evaluator, error) {
	if _, err := grebeTierNamed(s.Level); err != nil {
		return nil, err
	}
	ev, err := grebe.NewEvaluator()
	if err != nil {
		return nil, err
	}
	g := &grebeEvaluator{Evaluator: ev, yields: b.Yields}
	ev.SetCheckpoint(g.checkpoint)
	return g, nil
}

type grebeEvaluator struct {
	*grebe.Evaluator
	yields bool
	done   <-chan struct{}
}

// checkpoint runs between two steps of a search: it ends one whose context is
// done, and parks a background one while a visible computation claims the
// process budget.
func (g *grebeEvaluator) checkpoint() error {
	select {
	case <-g.done:
		return gammonnet.ErrCanceled
	default:
	}
	if g.yields {
		return ProcessCores().Yield(g.done)
	}
	return nil
}

func (g *grebeEvaluator) Bind(ctx context.Context) (release func()) {
	g.done = ctx.Done()
	return func() { g.done = nil }
}

// LentTime is nothing: the searches fork no helper.
func (g *grebeEvaluator) LentTime() time.Duration { return 0 }

func (g *grebeEvaluator) Evaluate(pos domain.Position, _ *engine.MET, s Settings) (Verdict, error) {
	tier, err := grebeTierNamed(s.Level)
	if err != nil {
		return Verdict{}, err
	}
	switch {
	case domain.IsResponsePosition(&pos):
		// The doubler's decision the answer is judged by, its chances turned
		// to the answerer, as gammonNet stores it.
		v, err := g.cube(gammonnet.DoublerPosition(pos), tier)
		if err != nil {
			return Verdict{}, err
		}
		v.turn()
		return v, nil
	case hasDice(&pos):
		moves, err := g.plays(pos, tier, nil)
		if s.Candidates > 0 && len(moves) > s.Candidates {
			moves = moves[:s.Candidates]
		}
		return Verdict{Moves: moves}, err
	}
	return g.cube(pos, tier)
}

func (g *grebeEvaluator) EvaluatePlays(pos domain.Position, _ *engine.MET, s Settings, plays []string) ([]domain.CheckerMove, error) {
	tier, err := grebeTierNamed(s.Level)
	if err != nil {
		return nil, err
	}
	if !hasDice(&pos) {
		return nil, fmt.Errorf("analyst: plays need dice, got %v", pos.Dice)
	}
	if len(plays) == 0 {
		return nil, errors.New("analyst: no play to evaluate")
	}
	return g.plays(pos, tier, plays)
}

// plays values the plays of pos the tier searches, best first, or only the
// named ones when there are any. The plays its filter leaves at 0 ply are left
// out: their equity compares with no searched one's.
func (g *grebeEvaluator) plays(pos domain.Position, tier grebeTier, named []string) ([]domain.CheckerMove, error) {
	p, err := grebe.FromDomain(&pos)
	if err != nil {
		return nil, grebeRefusal(err)
	}
	legal := domain.LegalMoves(&pos)
	notations := make(map[moverBoard]string, len(legal))
	hops := make(map[string][]grebe.Move, len(legal))
	for _, l := range legal {
		b := boardOf(&l.Result, pos.PlayerOnRoll)
		if _, seen := notations[b]; !seen {
			notations[b], hops[l.Notation] = l.Notation, hopsOf(l.Steps, pos.PlayerOnRoll)
		}
	}
	var also [][]grebe.Move
	wanted := make(map[string]bool, len(named))
	for _, n := range named {
		h, ok := hops[n]
		if !ok {
			return nil, fmt.Errorf("analyst: %q is not a legal play here", n)
		}
		if !wanted[n] {
			wanted[n], also = true, append(also, h)
		}
	}

	tier.aim(g.Evaluator)
	found, err := g.Checker(&p, pos.Dice[0], pos.Dice[1], also...)
	if err != nil {
		return nil, grebeRefusal(err)
	}
	before := boardOf(&pos, pos.PlayerOnRoll)
	var moves []domain.CheckerMove
	for _, c := range found {
		notation := notations[before.after(c.Moves)]
		if c.Ply == 0 || (named != nil && !wanted[notation]) {
			continue
		}
		m := domain.CheckerMove{
			Index: len(moves), Move: notation, Equity: float64(c.CubefulEquity),
			AnalysisEngine: GrebeIdentity.Version, AnalysisDepth: tier.name,
		}
		if len(moves) > 0 {
			loss := moves[0].Equity - m.Equity
			m.EquityError = &loss
		}
		f := chancesOf(c.Probs)
		m.PlayerWinChance, m.PlayerGammonChance, m.PlayerBackgammonChance = 100*f.PlayerWinChance, 100*f.PlayerGammonChance, 100*f.PlayerBackgammonChance
		m.OpponentWinChance, m.OpponentGammonChance, m.OpponentBackgammonChance = 100*f.OpponentWinChance, 100*f.OpponentGammonChance, 100*f.OpponentBackgammonChance
		moves = append(moves, m)
	}
	return moves, nil
}

// cube is the cube decision of the player on roll at pos, before the dice.
func (g *grebeEvaluator) cube(pos domain.Position, tier grebeTier) (Verdict, error) {
	p, err := grebe.FromDomain(&pos)
	if err != nil {
		return Verdict{}, grebeRefusal(err)
	}
	// The match state the cubeless equity is stated in; a score it does not
	// cover is refused before any search.
	_, state, err := gammonnet.ConfigForPosition(&pos, 0, 0)
	if err != nil {
		return Verdict{}, notEvaluable(err)
	}
	scale, ok := gammonnet.NewEquityScale(state)
	if !ok {
		return Verdict{}, refuse("", "Grebe: no equity referential at score %v", pos.Score)
	}

	tier.aim(g.Evaluator)
	d, ok, err := g.Cube(&p)
	if err != nil {
		return Verdict{}, grebeRefusal(err)
	}
	if !ok {
		return Verdict{}, refuse(ReasonNoCube, "Grebe: the player on roll may not double here, there is no cube decision to value")
	}
	noDouble, take, pass := float64(d.NoDouble), float64(d.DoubleTake), float64(d.DoublePass)
	// The opponent beavers exactly when the doubled cube is worth less than
	// nothing to the doubler; otherwise the rule changes no answer.
	if pos.IsMoney() && pos.HasBeaver == 1 && take < 0 {
		return Verdict{}, refuse(ReasonBeaver, "Grebe does not know the beaver, and the opponent would beaver a double here")
	}
	best := max(noDouble, math.Min(take, pass))

	facts := chancesOf(d.Probs)
	probs := [gammonnet.NumOutputs]float32(d.Probs)
	facts.CubelessEquity = scale.FromSearch(gammonnet.CubelessValue(&probs, state))
	v := Verdict{PreRoll: &facts, Cube: &domain.DoublingCubeAnalysis{
		AnalysisEngine:            GrebeIdentity.Version,
		AnalysisDepth:             tier.name,
		PlayerWinChances:          100 * facts.PlayerWinChance,
		PlayerGammonChances:       100 * facts.PlayerGammonChance,
		PlayerBackgammonChances:   100 * facts.PlayerBackgammonChance,
		OpponentWinChances:        100 * facts.OpponentWinChance,
		OpponentGammonChances:     100 * facts.OpponentGammonChance,
		OpponentBackgammonChances: 100 * facts.OpponentBackgammonChance,
		CubefulNoDoubleEquity:     noDouble,
		CubefulNoDoubleError:      noDouble - best,
		CubefulDoubleTakeEquity:   take,
		CubefulDoubleTakeError:    take - best,
		CubefulDoublePassEquity:   pass,
		CubefulDoublePassError:    pass - best,
	}}
	// The labels gammonNet and the importers write; the suffix of a too good
	// names what the opponent would answer all the same.
	switch d.Verdict {
	case grebe.DoubleTake:
		v.CubeVerdict, v.Cube.BestCubeAction = race.VerdictDoubleTake, "Double, Take"
	case grebe.DoublePass:
		v.CubeVerdict, v.Cube.BestCubeAction = race.VerdictDoublePass, "Double, Pass"
	case grebe.TooGood:
		v.CubeVerdict, v.Cube.BestCubeAction = race.VerdictTooGood, "Too good to double, pass"
		if take <= pass {
			v.Cube.BestCubeAction = "Too good to double, take"
		}
	default:
		v.CubeVerdict, v.Cube.BestCubeAction = race.VerdictNoDouble, "No Double"
	}
	return v, nil
}

// turn gives the chances of a cube verdict to the other side, its equities and
// verdict staying the doubler's.
func (v *Verdict) turn() {
	c, f := v.Cube, v.PreRoll
	c.PlayerWinChances, c.OpponentWinChances = c.OpponentWinChances, c.PlayerWinChances
	c.PlayerGammonChances, c.OpponentGammonChances = c.OpponentGammonChances, c.PlayerGammonChances
	c.PlayerBackgammonChances, c.OpponentBackgammonChances = c.OpponentBackgammonChances, c.PlayerBackgammonChances
	f.PlayerWinChance, f.OpponentWinChance = f.OpponentWinChance, f.PlayerWinChance
	f.PlayerGammonChance, f.OpponentGammonChance = f.OpponentGammonChance, f.PlayerGammonChance
	f.PlayerBackgammonChance, f.OpponentBackgammonChance = f.OpponentBackgammonChance, f.PlayerBackgammonChance
	f.CubelessEquity = -f.CubelessEquity
}

func hasDice(pos *domain.Position) bool {
	return pos.Dice[0] >= 1 && pos.Dice[0] <= 6 && pos.Dice[1] >= 1 && pos.Dice[1] <= 6
}

// chancesOf is a vector of the player it is seen by, without its equity.
func chancesOf(p grebe.Probs) Facts {
	return Facts{
		PlayerWinChance: float64(p[0]), PlayerGammonChance: float64(p[1]), PlayerBackgammonChance: float64(p[2]),
		OpponentWinChance: 1 - float64(p[0]), OpponentGammonChance: float64(p[3]), OpponentBackgammonChance: float64(p[4]),
	}
}

func grebeRefusal(err error) error {
	if errors.Is(err, grebe.ErrNotEvaluable) {
		return Refusal{Err: err}
	}
	return err
}

// moverBoard is a board in the numbering of the player on roll, who enters
// from 25: his checkers counted up, the opponent's down, whose bar is 0.
type moverBoard [26]int

func boardOf(pos *domain.Position, mover int) (b moverBoard) {
	for i, pt := range pos.Board.Points {
		n := pt.Checkers
		if pt.Color != mover {
			n = -n
		}
		b[moverPoint(i, mover)] += n
	}
	return b
}

// after plays hops, which hit where they stop.
func (b moverBoard) after(hops []grebe.Move) moverBoard {
	for _, h := range hops {
		b[h.From]--
		if h.To == 0 {
			continue
		}
		if b[h.To] < 0 {
			b[h.To]++
			b[0]--
		}
		b[h.To]++
	}
	return b
}

func hopsOf(steps []domain.CheckerStep, mover int) []grebe.Move {
	hops := make([]grebe.Move, len(steps))
	for i, s := range steps {
		hops[i].From = int8(moverPoint(s.From, mover))
		if s.To != domain.Off {
			hops[i].To = int8(moverPoint(s.To, mover))
		}
	}
	return hops
}

// moverPoint numbers a board index as mover counts it.
func moverPoint(i, mover int) int {
	if mover == domain.White {
		return 25 - i
	}
	return i
}
