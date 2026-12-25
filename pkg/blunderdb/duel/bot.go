package duel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// RefusedEndless: a Duel no call would end — a money session between two
// delegated Sides, where no Decision is ever awaited from outside.
const RefusedEndless transcript.RefusalKind = "endless"

// ErrUnknownLevel: a Bot is asked to play at a level blunderDB does not name.
var ErrUnknownLevel = errors.New("unknown bot level")

// botLevel is a level a Bot plays at: named by how deep it searches its plays,
// and by nothing it would say of its strength.
type botLevel struct {
	name string
	// engine is Grebe's level of that depth.
	engine string
}

var botLevels = []botLevel{
	{"0-ply", analyst.InstantLevel},
	{"1-ply", "Quick"},
	{"2-ply", "Smart"},
}

// formerLevels are the levels a Bot had when gammonNet played it, and the level
// of the same depth that plays in their place: a Duel begun then goes on.
var formerLevels = map[string]string{"instant": "0-ply", "normal": "2-ply", "thorough": "2-ply"}

// formerEngine is what the origin of a Duel begun at a former level names: the
// last gammonNet policy a Bot played.
const formerEngine = "gammonNet v1.9.0"

// BotLevels are the names of the levels a Bot plays at, the fastest first.
var BotLevels = func() (names []string) {
	for _, l := range botLevels {
		names = append(names, l.name)
	}
	return names
}()

// currentLevel is the name a Duel created now records for level: a former one
// is the level that plays in its place, anything else is left as it is.
func currentLevel(level string) string {
	if now, former := formerLevels[level]; former {
		return now
	}
	return level
}

// BotName is the name a Bot's Side carries in the Match: the Configuration
// it plays with.
func BotName(level string) string { return analyst.GrebeIdentity.Name + " " + level }

// declaredName names a Side after the Bot it declares: by the engine the
// declaration names, gammonNet for a bare version.
func declaredName(b DeclaredBot) string {
	if strings.HasPrefix(b.Engine, analyst.GrebeIdentity.Name) {
		return BotName(b.Configuration)
	}
	return "gammonNet " + b.Configuration
}

// botEngine is the version of the engine that plays the Bots of this build.
func botEngine() string { return analyst.GrebeIdentity.Version }

// botEngines are the engines that played the Bots of the Duel, in order: those
// the draft records, after gammonNet when the Duel was begun with it.
func (doc *document) botEngines() []string {
	bot, former := false, false
	for _, s := range doc.Sides {
		if s.Kind == SideBot {
			bot = true
			former = former || currentLevel(s.Level) != s.Level
		}
	}
	switch {
	case !bot:
		return nil
	case former:
		return append([]string{formerEngine}, doc.BotEngines...)
	case len(doc.BotEngines) == 0:
		return []string{botEngine()}
	}
	return doc.BotEngines
}

// playing is botEngines up to the engine that answers the next Decision, whether
// it has answered one yet or not.
func (doc *document) playing() []string {
	engines := doc.botEngines()
	if n := len(engines); n > 0 && engines[n-1] != botEngine() {
		engines = append(slices.Clip(engines), botEngine())
	}
	return engines
}

// botPlayed records the engine that has just answered for side, when side is a
// Bot's and the engine is not the last recorded.
func (doc *document) botPlayed(side int) {
	if doc.Sides[side].Kind != SideBot {
		return
	}
	if n := len(doc.BotEngines); n == 0 || doc.BotEngines[n-1] != botEngine() {
		doc.BotEngines = append(slices.Clip(doc.BotEngines), botEngine())
	}
}

// joinEngines is a sequence of engines as the origin and the state write it.
func joinEngines(engines []string) string { return strings.Join(engines, " → ") }

// botOrigin is what the Match's origin says of its Bots: their level, as the
// Duel was created with, and the engines that played them; both empty when no
// Bot played. Two Bots at different levels read "p1level/p2level", in player
// order, so that neither level is lost.
func (doc *document) botOrigin() (level, engine string) {
	var levels []string
	for _, s := range doc.Sides {
		if s.Kind == SideBot {
			levels = append(levels, s.Level)
		}
	}
	if len(levels) == 2 && levels[0] == levels[1] {
		levels = levels[:1]
	}
	return strings.Join(levels, "/"), joinEngines(doc.botEngines())
}

// declaredOrigin is what the Match's origin says of the Bots external Sides
// declared, in player order; nil when none did.
func declaredOrigin(sides [2]SideSpec) []storage.DeclaredBot {
	var out []storage.DeclaredBot
	for i, s := range sides {
		if s.Kind == SideExternal && s.Declared != nil {
			out = append(out, storage.DeclaredBot{Player: i + 1, Configuration: s.Declared.Configuration, Engine: s.Declared.Engine})
		}
	}
	return out
}

// Bot is a delegated Side: Grebe at one level, the same from the first Decision
// of the Duel to the last. It answers every Decision at once, so the Arbiter
// goes on in the same call.
type Bot struct {
	settings analyst.Settings
}

// NewBot returns the Bot playing at level, refusing a level blunderDB does not
// name rather than defaulting. A former level plays at the one in its place.
func NewBot(level string) (*Bot, error) {
	for _, l := range botLevels {
		if l.name == currentLevel(level) {
			return &Bot{analyst.Settings{Engine: analyst.GrebeIdentity.Name, Level: l.engine, Candidates: 1}}, nil
		}
	}
	return nil, fmt.Errorf("bot level %q: %w", level, ErrUnknownLevel)
}

// player is what one Decision needs and one goroutine at a time may use.
type player struct {
	evaluator analyst.Evaluator
	resign    *board.ResignReader
}

// players holds the idle ones: an evaluator is megabytes, so a Decide borrows
// one rather than building it. An evaluator answers at every level.
var players sync.Pool

func (b *Bot) borrow() (*player, error) {
	if p, ok := players.Get().(*player); ok {
		return p, nil
	}
	ev, err := b.settings.NewEvaluator(analyst.Budget{})
	if err != nil {
		return nil, err
	}
	return &player{evaluator: ev, resign: board.NewResignReader()}, nil
}

// Decide plays the Bot's Action for d.
func (b *Bot) Decide(ctx context.Context, d Decision) (Play, bool, error) {
	if err := ctx.Err(); err != nil {
		return Play{}, false, err
	}
	p, err := b.borrow()
	if err != nil {
		return Play{}, false, err
	}
	defer players.Put(p)
	defer p.evaluator.Bind(ctx)()

	play := Play{Side: d.Side}
	switch d.Kind {
	case DecideMove:
		play.Kind = PlayMove
		play.Steps, err = b.move(p, d.Position)
	case DecideCube:
		play.Kind, play.Level, err = b.cube(p, d.Position)
	case DecideAnswer:
		pos := d.Position
		pos.PlayerOnRoll = d.Side
		play.Kind, err = b.answer(p, pos)
	default:
		err = fmt.Errorf("no answer to a %q decision", d.Kind)
	}
	if err != nil {
		return Play{}, false, fmt.Errorf("bot: %w", err)
	}
	return play, true, nil
}

// move is the best play of the dice on pos, nil when it has none.
func (b *Bot) move(p *player, pos domain.Position) ([]domain.CheckerStep, error) {
	legal := domain.LegalMoves(&pos)
	if len(legal) == 0 {
		return nil, nil
	}
	v, err := p.evaluator.Evaluate(pos, nil, b.settings)
	if err != nil {
		return nil, err
	}
	if len(v.Moves) == 0 {
		return nil, errors.New("the engine gives no play on a roll that has some")
	}
	for _, l := range legal {
		if l.Notation == v.Moves[0].Move {
			return l.Steps, nil
		}
	}
	return nil, fmt.Errorf("the engine's play %q is not a legal one", v.Moves[0].Move)
}

// cube decides before the roll: resign a certain loss, double or roll.
func (b *Bot) cube(p *player, pos domain.Position) (PlayKind, int, error) {
	if level, err := p.certainLoss(&pos); err != nil || level > 0 {
		return PlayResign, level, err
	}
	if !mayGain(&pos) {
		return PlayRoll, 0, nil
	}
	c, err := b.value(p, pos)
	if err != nil {
		return "", 0, err
	}
	// Strictly better: a double worth what the roll is worth risks the cube for
	// nothing.
	if min(c.CubefulDoubleTakeEquity, c.CubefulDoublePassEquity) > c.CubefulNoDoubleEquity {
		return PlayDouble, 0, nil
	}
	return PlayRoll, 0, nil
}

// mayGain reports whether doubling could bring the player on roll anything:
// not in the Crawford game, on the opponent's cube, or when the points the cube
// already stands for win him the match.
func mayGain(pos *domain.Position) bool {
	if pos.Cube.Owner != domain.None && pos.Cube.Owner != pos.PlayerOnRoll {
		return false
	}
	if pos.IsMoney() {
		return true
	}
	state, ok := board.MatchStateFromPosition(pos)
	return ok && !state.Crawford && state.Cube < state.AwayOnRoll
}

// answer takes or passes the double pos.PlayerOnRoll owes an answer to, from
// what the double is worth to the doubler.
func (b *Bot) answer(p *player, pos domain.Position) (PlayKind, error) {
	c, err := b.value(p, board.DoublerPosition(pos))
	if err != nil {
		return "", err
	}
	if c.CubefulDoubleTakeEquity <= c.CubefulDoublePassEquity {
		return PlayTake, nil
	}
	return PlayPass, nil
}

// value is the cube decision on pos, the player on roll before the double.
func (b *Bot) value(p *player, pos domain.Position) (*domain.DoublingCubeAnalysis, error) {
	pos.Dice = [2]int{}
	pos.DecisionType = domain.CubeAction
	pos.HasBeaver = 0 // a Duel has none, whatever its Start was played under
	v, err := p.evaluator.Evaluate(pos, nil, b.settings)
	if err != nil {
		return nil, err
	}
	if v.Cube == nil {
		return nil, errors.New("the engine gives no cube decision")
	}
	return v.Cube, nil
}

// certainLoss is what the player on roll resigns for: 0 unless the game is lost
// and its value settled whatever the dice. An exact reading, never an estimate.
func (p *player) certainLoss(pos *domain.Position) (int, error) {
	b, err := board.FromDomain(pos)
	if err != nil {
		return 0, err
	}
	level := p.resign.CertainLoss(&b)
	if level > 1 && pos.IsMoney() && pos.HasJacoby != 0 && pos.Cube.Owner == domain.None {
		level = 1 // an unturned cube under Jacoby pays a single game
	}
	return level, nil
}

// ResignBeforeRoll is certainLoss on pos, the player on roll before the roll:
// the Arbiter asks it where the cube is not available and it poses no Decision.
func (b *Bot) ResignBeforeRoll(ctx context.Context, pos domain.Position) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	p, err := b.borrow()
	if err != nil {
		return 0, err
	}
	defer players.Put(p)
	level, err := p.certainLoss(&pos)
	if err != nil {
		return 0, fmt.Errorf("bot: %w", err)
	}
	return level, nil
}
