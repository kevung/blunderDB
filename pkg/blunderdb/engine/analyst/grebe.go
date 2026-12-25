package analyst

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/grebe"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// grebeEngine is engine/grebe behind the seam. It has one match equity table,
// Kazaross-XG2.
type grebeEngine struct{}

// GrebeIdentity is what tells Grebe's stored entries from another engine's:
// its version is the reference build the port reproduces.
var GrebeIdentity = engine.Identity{
	Name:    "Grebe",
	Version: "Grebe " + strings.TrimPrefix(grebe.EngineVersion, "grebe-"),
}

// grebeTierNamed is the tier of that name, which is also the depth label its
// verdicts are stored under.
func grebeTierNamed(name string) (grebe.Tier, error) {
	if name == InstantLevel {
		return grebe.Instant, nil
	}
	for _, t := range grebe.Tiers() {
		if t.Name() == name {
			return t, nil
		}
	}
	return 0, noLevel(grebeEngine{}, name)
}

func (grebeEngine) Identity() engine.Identity { return GrebeIdentity }

func (grebeEngine) Capabilities() Capabilities { return Capabilities{Beavers: true} }

func (g grebeEngine) Levels() []Level {
	levels := make([]Level, len(grebe.Tiers()))
	for i, t := range grebe.Tiers() {
		levels[i], _ = g.Level(t.Name())
	}
	return levels
}

// Level answers Instant for the bare network alone: at any other level the first
// decision of a long bear-off fills an exact table, which takes seconds, and must
// stay cancellable.
func (grebeEngine) Level(name string) (Level, bool) {
	t, err := grebeTierNamed(name)
	return Level{Name: name, Depth: name, Instant: t == grebe.Instant}, err == nil
}

func (grebeEngine) NewEvaluator(s Settings, b Budget) (Evaluator, error) {
	if _, err := grebeTierNamed(s.Level); err != nil {
		return nil, err
	}
	ev, err := grebe.NewEvaluator()
	if err != nil {
		return nil, err
	}
	cores := b.Cores
	if cores == nil {
		cores = ProcessCores()
	}
	ev.SetCores(cores, b.Yields)
	g := &grebeEvaluator{Evaluator: ev, yields: b.Yields}
	ev.SetCheckpoint(g.checkpoint)
	return g, nil
}

type grebeEvaluator struct {
	*grebe.Evaluator
	yields bool
	done   <-chan struct{}
}

// checkpoint runs between two steps of a search, on every goroutine it forked
// into, each holding a token: it ends one whose context is
// done, and parks a background one while a visible computation claims the
// process budget.
func (g *grebeEvaluator) checkpoint() error {
	select {
	case <-g.done:
		return cores.ErrCanceled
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

func (g *grebeEvaluator) Evaluate(pos domain.Position, _ *engine.MET, s Settings) (Verdict, error) {
	tier, err := grebeTierNamed(s.Level)
	if err != nil {
		return Verdict{}, err
	}
	switch {
	case domain.IsResponsePosition(&pos):
		// The doubler's decision the answer is judged by, its chances turned
		// to the answerer, as gammonNet stores it.
		v, err := g.cube(board.DoublerPosition(pos), tier, s.Searched)
		if err != nil {
			return Verdict{}, err
		}
		v.turn()
		return v, nil
	case hasDice(&pos):
		moves, err := g.plays(pos, tier, nil, false, s.Searched)
		if s.Candidates > 0 && len(moves) > s.Candidates {
			moves = moves[:s.Candidates]
		}
		return Verdict{Moves: moves, TableSkipped: skipsTable(&pos, tier, s, false)}, err
	}
	return g.cube(pos, tier, s.Searched)
}

// skipsTable reports whether s.Searched kept the exact table from answering
// pos; an instant level reads none anyway.
func skipsTable(pos *domain.Position, tier grebe.Tier, s Settings, cube bool) bool {
	if !s.Searched || tier == grebe.Instant {
		return false
	}
	p, err := grebePosition(pos, true)
	return err == nil && p.SkipsTable(cube)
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
	return g.plays(pos, tier, plays, false, s.Searched)
}

func (g *grebeEvaluator) RankPlays(pos domain.Position, _ *engine.MET, s Settings) ([]domain.CheckerMove, error) {
	tier, err := grebeTierNamed(s.Level)
	if err != nil {
		return nil, err
	}
	if !hasDice(&pos) {
		return nil, fmt.Errorf("analyst: plays need dice, got %v", pos.Dice)
	}
	return g.plays(pos, tier, nil, true, s.Searched)
}

// plays values the plays of pos the tier searches, best first, or only the
// named ones when there are any. The plays its filter leaves at 0 ply are left
// out unless all is set: their equity compares with no searched one's.
func (g *grebeEvaluator) plays(pos domain.Position, tier grebe.Tier, named []string, all, searched bool) ([]domain.CheckerMove, error) {
	p, err := grebePosition(&pos, searched)
	if err != nil {
		return nil, err
	}
	notations, hops := notationsOf(&pos)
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

	found, err := g.CheckerAt(tier, &p, pos.Dice[0], pos.Dice[1], also...)
	if err != nil {
		return nil, grebeRefusal(err)
	}
	before := boardOf(&pos, pos.PlayerOnRoll)
	var moves []domain.CheckerMove
	for _, c := range found {
		notation := notations[before.after(c.Moves)]
		searched := c.Ply > 0 || tier == grebe.Instant
		if (!searched && !all) || (named != nil && !wanted[notation]) {
			continue
		}
		m := domain.CheckerMove{
			Index: len(moves), Move: notation, Equity: float64(c.CubefulEquity),
			AnalysisEngine: GrebeIdentity.Version, AnalysisDepth: tier.Name(),
		}
		if !searched {
			m.AnalysisDepth = grebe.Instant.Name()
		} else if len(moves) > 0 {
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

// notationsOf names the boards the legal plays of pos leave, and gives the hops
// of each name.
func notationsOf(pos *domain.Position) (map[moverBoard]string, map[string][]grebe.Move) {
	legal := domain.LegalMoves(pos)
	notations := make(map[moverBoard]string, len(legal))
	hops := make(map[string][]grebe.Move, len(legal))
	for _, l := range legal {
		b := boardOf(&l.Result, pos.PlayerOnRoll)
		if _, seen := notations[b]; !seen {
			notations[b], hops[l.Notation] = l.Notation, hopsOf(l.Steps, pos.PlayerOnRoll)
		}
	}
	return notations, hops
}

func (g *grebeEvaluator) ValueRoll(pos domain.Position, _ *engine.MET, s Settings) (Roll, error) {
	tier, err := grebeTierNamed(s.Level)
	if err != nil {
		return Roll{}, err
	}
	if !hasDice(&pos) {
		return Roll{}, fmt.Errorf("analyst: a roll needs dice, got %v", pos.Dice)
	}
	p, err := grebePosition(&pos, s.Searched)
	if err != nil {
		return Roll{}, err
	}
	found, err := g.CheckerAt(tier, &p, pos.Dice[0], pos.Dice[1])
	var best grebe.Candidate
	switch {
	case err != nil:
	case len(found) > 0:
		best = found[0]
	default:
		best, err = g.Dance(tier, &p)
	}
	if err != nil {
		return Roll{}, grebeRefusal(err)
	}
	r := Roll{Dance: len(found) == 0, Equity: float64(best.CubefulEquity)}
	if !r.Dance {
		notations, _ := notationsOf(&pos)
		r.Move = notations[boardOf(&pos, pos.PlayerOnRoll).after(best.Moves)]
	}
	if lost, may := p.WouldPass(&best); may {
		r.MarketLost = &lost
	}
	return r, nil
}

// grebePosition is pos as Grebe reads it, or its refusal.
func grebePosition(pos *domain.Position, searched bool) (grebe.Position, error) {
	p, err := grebe.FromDomain(pos)
	if searched {
		p = p.Searched()
	}
	if errors.Is(err, grebe.ErrOutOfRange) {
		return p, Refusal{ReasonRange, err}
	}
	return p, grebeRefusal(err)
}

// cube is the cube decision of the player on roll at pos, before the dice, the
// same at every tier but Instant. Where that player may not double there is
// none: the verdict is no double, and the double is worth no more.
func (g *grebeEvaluator) cube(pos domain.Position, tier grebe.Tier, searched bool) (Verdict, error) {
	p, err := grebePosition(&pos, searched)
	if err != nil {
		return Verdict{}, err
	}
	// The match state the cubeless equity is stated in; a score it does not
	// cover is refused before any search.
	state, err := board.StateOf(&pos, nil)
	if err != nil {
		return Verdict{}, grebeRefusal(err)
	}
	scale, ok := board.NewEquityScale(state)
	if !ok {
		return Verdict{}, refuse("", "Grebe: no equity referential at score %v", pos.Score)
	}

	decide := g.Cube
	if tier == grebe.Instant {
		decide = g.InstantCube
	}
	d, may, err := decide(&p)
	if err != nil {
		return Verdict{}, grebeRefusal(err)
	}
	if may && pos.IsMoney() && pos.HasBeaver == 1 {
		d = d.UnderBeaver()
	}
	noDouble, take, pass := float64(d.NoDouble), float64(d.DoubleTake), float64(d.DoublePass)
	facts := chancesOf(d.Probs)
	probs := [board.NumOutputs]float32(d.Probs)
	cubelessNoDouble, cubelessDouble := scale.CubelessEquities(&probs, state)
	facts.CubelessEquity = cubelessNoDouble
	best := max(noDouble, math.Min(take, pass))

	v := Verdict{TableSkipped: tier != grebe.Instant && p.SkipsTable(true), PreRoll: &facts, Cube: &domain.DoublingCubeAnalysis{
		AnalysisEngine:            GrebeIdentity.Version,
		AnalysisDepth:             tier.Name(),
		PlayerWinChances:          100 * facts.PlayerWinChance,
		PlayerGammonChances:       100 * facts.PlayerGammonChance,
		PlayerBackgammonChances:   100 * facts.PlayerBackgammonChance,
		OpponentWinChances:        100 * facts.OpponentWinChance,
		OpponentGammonChances:     100 * facts.OpponentGammonChance,
		OpponentBackgammonChances: 100 * facts.OpponentBackgammonChance,
		CubelessNoDoubleEquity:    cubelessNoDouble,
		CubelessDoubleEquity:      cubelessDouble,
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

// turn gives the chances of a cube verdict, and the cubeless equities they make,
// to the other side; its cubeful equities and verdict stay the doubler's.
func (v *Verdict) turn() {
	c, f := v.Cube, v.PreRoll
	c.PlayerWinChances, c.OpponentWinChances = c.OpponentWinChances, c.PlayerWinChances
	c.PlayerGammonChances, c.OpponentGammonChances = c.OpponentGammonChances, c.PlayerGammonChances
	c.PlayerBackgammonChances, c.OpponentBackgammonChances = c.OpponentBackgammonChances, c.PlayerBackgammonChances
	c.CubelessNoDoubleEquity, c.CubelessDoubleEquity = -c.CubelessNoDoubleEquity, -c.CubelessDoubleEquity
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
	if errors.Is(err, grebe.ErrNotEvaluable) || errors.Is(err, board.ErrNotEvaluable) {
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
