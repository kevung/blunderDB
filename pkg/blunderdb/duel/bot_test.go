package duel

import (
	"context"
	"errors"
	"math/rand/v2"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

func emptyBoard() domain.Board {
	var b domain.Board
	for i := range b.Points {
		b.Points[i] = domain.Point{Color: domain.None}
	}
	return b
}

// TestTwoBotsPlayAMatchInOneCall: a Duel of two Bots is played whole by the
// call that creates it, through the default resolver, and the Match names
// each delegated Side by its Configuration, whatever name was asked.
func TestTwoBotsPlayAMatchInOneCall(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	svc := New(st, Options{Rand: fixedRand(5)})
	bot := SideSpec{Kind: SideBot, Level: "0-ply", Name: "ignored"}
	s, err := svc.Create(ctx, "", Settings{MatchLength: 3, Sides: [2]SideSpec{bot, bot}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if s.Awaiting != nil || s.Ended == nil || s.Ended.MatchID == 0 {
		t.Fatalf("two Bots end the match in the call that creates it: %+v", s)
	}
	if s.Score[0] < 3 && s.Score[1] < 3 {
		t.Fatalf("score %v: the match is not won", s.Score)
	}
	m, err := st.Matches().Get(ctx, "", s.Ended.MatchID)
	if err != nil || m.Player1Name != "Grebe 0-ply" || m.Player2Name != "Grebe 0-ply" {
		t.Fatalf("match = %+v, %v", m, err)
	}
	o, err := st.Duels().Origin(ctx, "", s.Ended.MatchID)
	if err != nil || o.BotLevel != "0-ply" || o.BotEngine != analyst.GrebeIdentity.Version {
		t.Fatalf("origin = %+v, %v; want the Bots' level and engine", o, err)
	}
}

// TestBotAgainstAnExternalSide: the Bot plays in the same operation as the
// external Side's Play that gives it the turn; only the external Side's
// Decisions are ever awaited.
func TestBotAgainstAnExternalSide(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	svc := New(st, Options{Rand: fixedRand(9)})
	s, err := svc.Create(ctx, "", Settings{MatchLength: 1,
		Sides: [2]SideSpec{external("Alice"), {Kind: SideBot, Level: "0-ply"}}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	for i := 0; s.Ended == nil; i++ {
		if i > 500 {
			t.Fatal("the match never ended")
		}
		if s.Awaiting == nil || s.Awaiting.Side != domain.Black {
			t.Fatalf("only the external Side is awaited: %+v", s.Awaiting)
		}
		if s, err = svc.Play(ctx, "", s.ID, s.Revision, answer(*s.Awaiting)); err != nil {
			t.Fatalf("Play: %v", err)
		}
	}
	m, err := st.Matches().Get(ctx, "", s.Ended.MatchID)
	if err != nil || m.Player1Name != "Alice" || m.Player2Name != "Grebe 0-ply" {
		t.Fatalf("match = %+v, %v", m, err)
	}
	o, err := st.Duels().Origin(ctx, "", s.Ended.MatchID)
	if err != nil || o.BotLevel != "0-ply" || o.BotEngine != analyst.GrebeIdentity.Version || o.DeclaredBots != nil {
		t.Fatalf("origin = %+v, %v; want the Bot's level and engine", o, err)
	}
}

// TestExternalSideDeclaresItsBot: an external Side that declares a Bot is
// named after it unless it has a name, played as any external Side, and its
// declaration reaches the origin apart from what the Arbiter played itself.
func TestExternalSideDeclaresItsBot(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	svc := newService(t, st, 5)
	declared := &DeclaredBot{Configuration: "thorough", Engine: "v1.6.0"}
	s, err := svc.Create(ctx, "", Settings{MatchLength: 5,
		Sides: [2]SideSpec{external("Alice"), {Kind: SideExternal, Declared: declared}}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if s.Header.Player2 != "gammonNet thorough" || s.Sides[1].Declared == nil {
		t.Fatalf("player 2 = %q, side %+v", s.Header.Player2, s.Sides[1])
	}
	for range 3 {
		if s, err = svc.Play(ctx, "", s.ID, s.Revision, answer(*s.Awaiting)); err != nil {
			t.Fatalf("Play: %v", err)
		}
	}
	kept, err := svc.Forfeit(ctx, "", s.ID, s.Revision, 0)
	if err != nil || kept.Ended == nil {
		t.Fatalf("Forfeit: %+v, %v", kept, err)
	}
	o, err := ReadOrigin(ctx, st, "", kept.Ended.MatchID)
	if err != nil || o == nil {
		t.Fatalf("ReadOrigin: %+v, %v", o, err)
	}
	want := []storage.DeclaredBot{{Player: 2, Configuration: "thorough", Engine: "v1.6.0"}}
	if !reflect.DeepEqual(o.DeclaredBots, want) || o.BotLevel != "" || o.BotEngine != "" {
		t.Errorf("origin = %+v; want only the declared Bot", o.MatchOrigin)
	}

	named, err := svc.Create(ctx, "", Settings{MatchLength: 3,
		Sides: [2]SideSpec{{Kind: SideExternal, Name: "Carol", Declared: declared}, external("Bob")}})
	if err != nil || named.Header.Player1 != "Carol" {
		t.Fatalf("a declared Bot with a name: %+v, %v", named, err)
	}
}

// TestDeclaredBotRefusals: only an external Side declares, and with bounded,
// non-empty texts.
func TestDeclaredBotRefusals(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newStore(t), 5)
	for name, side := range map[string]SideSpec{
		"on a Bot":         {Kind: SideBot, Level: "0-ply", Declared: &DeclaredBot{Configuration: "normal", Engine: "v1"}},
		"no configuration": {Kind: SideExternal, Declared: &DeclaredBot{Engine: "v1"}},
		"no engine":        {Kind: SideExternal, Declared: &DeclaredBot{Configuration: "normal", Engine: " "}},
		"too long":         {Kind: SideExternal, Declared: &DeclaredBot{Configuration: "normal", Engine: strings.Repeat("v", maxDeclared+1)}},
	} {
		if _, err := svc.Create(ctx, "", Settings{MatchLength: 3, Sides: [2]SideSpec{external("A"), side}}); !errors.Is(err, storage.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

// TestBotOrigin: the origin names a Bot's level and engine only when a Bot
// played, keeps both levels of two Bots that differ, and every engine that
// answered, in order.
func TestBotOrigin(t *testing.T) {
	bot := func(l string) SideSpec { return SideSpec{Kind: SideBot, Level: l} }
	grebe := analyst.GrebeIdentity.Version
	for _, c := range []struct {
		sides         [2]SideSpec
		engines       []string
		level, engine string
		playing       string
	}{
		{[2]SideSpec{external("A"), external("B")}, nil, "", "", ""},
		{[2]SideSpec{bot("2-ply"), external("B")}, nil, "2-ply", grebe, grebe},
		{[2]SideSpec{bot("2-ply"), bot("2-ply")}, []string{grebe}, "2-ply", grebe, grebe},
		{[2]SideSpec{bot("0-ply"), bot("1-ply")}, []string{grebe}, "0-ply/1-ply", grebe, grebe},
		{[2]SideSpec{bot("0-ply"), external("B")}, []string{"Grebe older"}, "0-ply", "Grebe older", "Grebe older → " + grebe},
		// Begun with gammonNet and given up before Grebe answered: it is not
		// credited with a play it did not make.
		{[2]SideSpec{bot("normal"), external("B")}, nil, "normal", formerEngine, formerEngine + " → " + grebe},
		{[2]SideSpec{external("A"), bot("thorough")}, []string{grebe}, "thorough", formerEngine + " → " + grebe, formerEngine + " → " + grebe},
	} {
		doc := document{Sides: c.sides, BotEngines: c.engines}
		if l, e := doc.botOrigin(); l != c.level || e != c.engine {
			t.Errorf("botOrigin(%+v) = %q, %q; want %q, %q", c.sides, l, e, c.level, c.engine)
		}
		if p := joinEngines(doc.playing()); p != c.playing {
			t.Errorf("playing(%+v) = %q, want %q", c.sides, p, c.playing)
		}
	}
}

// TestFormerLevels: a level of the gammonNet Bot plays at Grebe's of the same
// depth, and a Duel created now records the level that plays.
func TestFormerLevels(t *testing.T) {
	for former, level := range map[string]string{"instant": analyst.InstantLevel, "normal": "Smart", "thorough": "Smart"} {
		b, err := NewBot(former)
		if err != nil || b.settings.Level != level || b.settings.Engine != "Grebe" {
			t.Errorf("NewBot(%s) = %+v, %v; want Grebe %s", former, b, err, level)
		}
	}
	s, err := New(newStore(t), Options{Rand: fixedRand(5)}).Create(context.Background(), "",
		Settings{MatchLength: 3, Sides: [2]SideSpec{external("A"), {Kind: SideBot, Level: "normal"}}})
	if err != nil || s.Sides[1].Level != "2-ply" || s.Header.Player2 != "Grebe 2-ply" || s.BotEngine != analyst.GrebeIdentity.Version {
		t.Fatalf("Create at a former level: %+v, %v", s, err)
	}
}

// TestBotRefusesAnUnknownLevel: no weakened or misspelt level stands in for a
// named one (ADR-0072 rule 7).
func TestBotRefusesAnUnknownLevel(t *testing.T) {
	if _, err := Resolve(SideSpec{Kind: SideBot, Level: "weak"}); !errors.Is(err, ErrUnknownLevel) {
		t.Fatalf("Resolve(weak) = %v, want ErrUnknownLevel", err)
	}
}

// TestBotDecisions: each kind of Decision the Arbiter hands a Side gets the
// Play it calls for, translated to the Arbiter's terms.
func TestBotDecisions(t *testing.T) {
	ctx := context.Background()
	bot, err := NewBot("0-ply")
	if err != nil {
		t.Fatal(err)
	}

	// A double at the opening, answered by White: the Decision is the
	// taker's, the cube turned to 2 and owned by them.
	opening := domain.Position{Board: transcript.InitialBoard(), Score: [2]int{5, 5},
		PlayerOnRoll: domain.White, DecisionType: domain.CubeAction,
		Cube: domain.Cube{Owner: domain.White, Value: 1}}
	if p, ok, err := bot.Decide(ctx, Decision{Side: domain.White, Kind: DecideAnswer, Position: opening}); err != nil || !ok || p.Kind != PlayTake {
		t.Errorf("opening double: %+v, %v, %v; want a take", p, ok, err)
	}

	// Black, fifteen checkers on the 8-point, nothing off; White one checker
	// on its ace point. White is off next roll whatever the dice, and Black
	// cannot bear one checker off first: a certain gammon.
	lost := emptyBoard()
	lost.Points[8] = domain.Point{Checkers: 15, Color: domain.Black}
	lost.Points[24] = domain.Point{Checkers: 1, Color: domain.White}
	lost.Bearoff = [2]int{0, 14}
	pos := domain.Position{Board: lost, Score: [2]int{5, 5}, PlayerOnRoll: domain.Black,
		DecisionType: domain.CubeAction, Cube: domain.Cube{Owner: domain.None}}
	if p, ok, err := bot.Decide(ctx, Decision{Side: domain.Black, Kind: DecideCube, Position: pos}); err != nil || !ok || p.Kind != PlayResign || p.Level != 2 {
		t.Errorf("certain gammon: %+v, %v, %v; want a resignation at 2", p, ok, err)
	}

	// The opening 3-1 has a best play: its steps are one of the legal plays.
	move := opening
	move.PlayerOnRoll, move.Cube = domain.Black, domain.Cube{Owner: domain.None}
	move.Dice, move.DecisionType = [2]int{3, 1}, domain.CheckerAction
	p, ok, err := bot.Decide(ctx, Decision{Side: domain.Black, Kind: DecideMove, Position: move})
	if err != nil || !ok || p.Kind != PlayMove || len(p.Steps) != 2 {
		t.Fatalf("opening 3-1: %+v, %v, %v", p, ok, err)
	}
}

// TestTwoBotsRefuseAMoneySession: no call would end a money session between
// two delegated Sides, so it is refused at creation, by name.
func TestTwoBotsRefuseAMoneySession(t *testing.T) {
	svc := New(newStore(t), Options{Rand: fixedRand(5)})
	bot := SideSpec{Kind: SideBot, Level: "0-ply"}
	_, err := svc.Create(context.Background(), "", Settings{MatchLength: 0, Sides: [2]SideSpec{bot, bot}})
	if refusalKind(t, err) != RefusedEndless {
		t.Fatalf("Create = %v, want %s", err, RefusedEndless)
	}
}

// TestBotResignsWhereNoDecisionIsPosed: the cube is the opponent's, so the
// Arbiter poses no cube decision before Black's roll; a Bot is asked anyway
// and resigns its certain gammon, an external Side is never asked.
func TestBotResignsWhereNoDecisionIsPosed(t *testing.T) {
	lost := emptyBoard()
	lost.Points[8] = domain.Point{Checkers: 15, Color: domain.Black}
	lost.Points[24] = domain.Point{Checkers: 1, Color: domain.White}
	lost.Bearoff = [2]int{0, 14}
	start := &domain.Position{Board: lost, Score: [2]int{7, 7}, PlayerOnRoll: domain.Black,
		DecisionType: domain.CheckerAction, Cube: domain.Cube{Owner: domain.White, Value: 1}}

	ctx := context.Background()
	for _, tc := range []struct {
		black  SideSpec
		resign bool
	}{{SideSpec{Kind: SideBot, Level: "0-ply"}, true}, {external("Alice"), false}} {
		svc := New(newStore(t), Options{Rand: fixedRand(5)})
		s, err := svc.Create(ctx, "", Settings{MatchLength: 7, Start: start,
			Sides: [2]SideSpec{tc.black, external("Bob")}})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		resigned := len(s.Actions) > 0 && s.Actions[0].Kind == transcript.KindResign
		if resigned != tc.resign || (resigned && (s.Actions[0].Side != domain.Black || s.Actions[0].Level != 2)) {
			t.Errorf("%s: actions %+v, want a resignation: %v", tc.black.Kind, s.Actions, tc.resign)
		}
	}
}

// TestLevelsAreNamedByDepth: a level is named by the depth of the analysis's
// level it plays at, which exists, and is offered in order of depth.
func TestLevelsAreNamedByDepth(t *testing.T) {
	if len(BotLevels) != 3 {
		t.Fatalf("levels %v", BotLevels)
	}
	for i, l := range botLevels {
		if _, _, err := (analyst.Settings{Engine: "Grebe", Level: l.engine}).Resolve(); err != nil {
			t.Error(err)
		}
		if l.name != strconv.Itoa(i)+"-ply" || BotLevels[i] != l.name || domain.AnalysisDepthText(l.engine) != l.name {
			t.Errorf("level %d is %s, played at %s", i, BotLevels[i], l.engine)
		}
	}
}

// watched counts what a Bot answers and holds it to the rules of the cube on
// top of the Arbiter's own refusals.
type watched struct {
	*Bot
	t    *testing.T
	seen map[string]int
}

func (w *watched) Decide(ctx context.Context, d Decision) (Play, bool, error) {
	p, ok, err := w.Bot.Decide(ctx, d)
	w.seen[string(p.Kind)]++
	pos := d.Position
	if s, match := board.MatchStateFromPosition(&pos); match {
		switch {
		case s.Crawford:
			w.seen["crawford"]++
		case s.AwayOnRoll == 1 || s.AwayOpponent == 1:
			w.seen["post-crawford"]++
		}
		if p.Kind == PlayDouble && (s.Crawford || s.Cube >= s.AwayOnRoll) {
			w.t.Errorf("doubles a dead cube at score %v, cube %d", pos.Score, s.Cube)
		}
	}
	if p.Kind == PlayDouble && pos.Cube.Owner == 1-d.Side {
		w.t.Error("doubles the opponent's cube")
	}
	if p.Kind == PlayResign && !w.t.Failed() {
		checkCertain(w.t, pos, p.Level)
	}
	return p, ok, err
}

// checkCertain plays pos to its end many times, the resigner at random: a
// certain loss is one it never escapes, whatever the dice.
func checkCertain(t *testing.T, pos domain.Position, level int) {
	t.Helper()
	b, err := board.FromDomain(&pos)
	if err != nil {
		t.Fatal(err)
	}
	loser := b.Turn
	rng := rand.New(rand.NewPCG(1, uint64(level)))
	var gen board.Generator
	plays := make([]board.Play, board.MaxPlays)
	for range 200 {
		p := b
		for !p.IsOver() {
			if n := gen.LegalPlays(&p, rng.IntN(6)+1, rng.IntN(6)+1, plays); n > 0 {
				p = plays[rng.IntN(n)].Result
			} else {
				p.SwapTurn()
			}
		}
		if p.Winner() == int(loser) {
			t.Fatalf("resigned a game it can win: %s", domain.EncodeXGID(&pos))
		}
	}
}

// TestBotsPlayWholeDuels: at every level, whole matches and a money game end
// without a refusal, an error or a dead cube turned, Crawford game and games
// after it included.
func TestBotsPlayWholeDuels(t *testing.T) {
	for i, level := range BotLevels {
		seeds := []byte{3, 4, 5, 6}
		if i > 0 || raceEnabled {
			seeds = seeds[:1]
		}
		// These Duels are played by one goroutine: the detector has nothing to
		// find there and multiplies their cost.
		if i > 1 && testing.Short() || i > 0 && raceEnabled {
			continue
		}
		t.Run(level, func(t *testing.T) {
			b, err := NewBot(level)
			if err != nil {
				t.Fatal(err)
			}
			w := &watched{Bot: b, t: t, seen: map[string]int{}}
			resolve := func(SideSpec) (Side, error) { return w, nil }
			bots := [2]SideSpec{{Kind: SideBot, Level: level}, {Kind: SideBot, Level: level}}
			opening := func(away [2]int) *domain.Position {
				return &domain.Position{Board: transcript.InitialBoard(), Score: away, PlayerOnRoll: domain.Black,
					DecisionType: domain.CheckerAction, Cube: domain.Cube{Owner: domain.None}}
			}
			for _, seed := range seeds {
				for name, set := range map[string]Settings{
					"match to 3":     {MatchLength: 3},
					"Crawford":       {MatchLength: 3, Start: opening([2]int{1, 3}), SingleGame: i > 0},
					"after Crawford": {MatchLength: 5, Start: opening([2]int{0, 4}), SingleGame: i > 0},
					"money":          {SingleGame: true, Jacoby: true},
				} {
					set.Sides = bots
					s, err := New(newStore(t), Options{Sides: resolve, Rand: fixedRand(seed)}).Create(t.Context(), "", set)
					if err != nil {
						t.Fatalf("%s, seed %d: %v", name, seed, err)
					}
					if s.Ended == nil || s.Ended.MatchID == 0 || s.Ended.Winner < 0 {
						t.Fatalf("%s, seed %d: not played to its end: %+v", name, seed, s.Ended)
					}
				}
			}
			t.Log(w.seen)
			want := []string{"move", "roll", "double", "crawford", "post-crawford"}
			if i == 0 && !raceEnabled {
				want = append(want, "take", "pass", "resign")
			}
			for _, k := range want {
				if w.seen[k] == 0 {
					t.Errorf("no %q in these Duels: they show nothing of it", k)
				}
			}
		})
	}
}

// TestBotStopsWhileItFillsATable: the exact bear-off table of a score takes
// seconds the first time it is met. Given up there, the Bot stops at once, and
// what it left behind changes none of its answers.
func TestBotStopsWhileItFillsATable(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("fills an exact table")
	}
	pos := domain.Position{PlayerOnRoll: domain.Black, DecisionType: domain.CubeAction, Score: [2]int{11, 13}, Cube: domain.Cube{Owner: domain.None}}
	for i := range pos.Board.Points {
		pos.Board.Points[i].Color = domain.None
	}
	// The farthest six checkers a side reach the whole table.
	pos.Board.Points[6] = domain.Point{Checkers: 6, Color: domain.Black}
	pos.Board.Points[19] = domain.Point{Checkers: 6, Color: domain.White}
	pos.Board.Bearoff = [2]int{9, 9}
	d := Decision{Side: domain.Black, Kind: DecideCube, Position: pos}
	bot, err := NewBot("2-ply")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var givenUp time.Time
	time.AfterFunc(100*time.Millisecond, func() { givenUp = time.Now(); cancel() })
	if p, ok, err := bot.Decide(ctx, d); ok || !(analyst.IsCanceled(err) || errors.Is(err, context.Canceled)) {
		t.Fatalf("Decide = %+v, %v, %v; want a cancellation while the table is filled", p, ok, err)
	}
	if late := time.Since(givenUp); late > 2*time.Second {
		t.Fatalf("the Bot stopped %v after it was given up", late)
	} else {
		t.Logf("stopped after %v", late)
	}
	start := time.Now()
	after, ok, err := bot.Decide(t.Context(), d)
	if err != nil || !ok {
		t.Fatalf("after a cancellation: %+v, %v, %v", after, ok, err)
	}
	t.Logf("the whole answer took %v", time.Since(start))
	fresh, err := NewBot("2-ply")
	if err != nil {
		t.Fatal(err)
	}
	if want, _, err := fresh.Decide(t.Context(), d); err != nil || after.Kind != want.Kind {
		t.Fatalf("after a cancellation the Bot plays %s, a fresh one %s (%v)", after.Kind, want.Kind, err)
	}
}

// TestBotAnswersAtEveryScore: no score a match the Arbiter accepts can reach is
// refused by the engine, which would leave the Duel stuck.
func TestBotAnswersAtEveryScore(t *testing.T) {
	bot, err := NewBot("0-ply")
	if err != nil {
		t.Fatal(err)
	}
	if raceEnabled {
		t.Skip("one goroutine, thousands of evaluations")
	}
	const longest = 25
	pos := domain.Position{Board: transcript.InitialBoard(), PlayerOnRoll: domain.Black, DecisionType: domain.CubeAction}
	for a := 0; a <= longest; a++ {
		for b := 0; b <= longest; b++ {
			if a+b == 0 || (a == 0 && b == 1) || (a == 1 && b == 0) {
				continue // both one away is one score, 1-1
			}
			for cube := 0; cube <= 6; cube++ {
				pos.Score, pos.Dice = [2]int{a, b}, [2]int{}
				if pos.Cube = (domain.Cube{Owner: domain.Black, Value: cube}); cube == 0 {
					pos.Cube.Owner = domain.None
				}
				p, _, err := bot.Decide(t.Context(), Decision{Side: domain.Black, Kind: DecideCube, Position: pos})
				if err != nil {
					t.Fatalf("score %d-%d, cube %d: %v", a, b, 1<<cube, err)
				}
				if dead := a == 1 || b == 1 || 1<<cube >= max(a, 1); dead && p.Kind != PlayRoll {
					t.Fatalf("score %d-%d, cube %d: %s on a dead cube", a, b, 1<<cube, p.Kind)
				}
				pos.Dice = [2]int{6, 1}
				if _, _, err := bot.Decide(t.Context(), Decision{Side: domain.Black, Kind: DecideMove, Position: pos}); err != nil {
					t.Fatalf("score %d-%d, cube %d, to move: %v", a, b, 1<<cube, err)
				}
			}
		}
	}
}

// TestBotResignsOnlyWhatIsCertain: a game all but lost, and a gammon all but
// lost, are played on for what the dice can still give.
func TestBotResignsOnlyWhatIsCertain(t *testing.T) {
	lost := func(own, checkers, off int) domain.Position {
		b := emptyBoard()
		b.Points[own] = domain.Point{Checkers: checkers, Color: domain.Black}
		b.Points[24] = domain.Point{Checkers: 1, Color: domain.White}
		b.Bearoff = [2]int{off, 14}
		return domain.Position{Board: b, Score: [2]int{5, 5}, PlayerOnRoll: domain.Black, DecisionType: domain.CubeAction,
			Cube: domain.Cube{Owner: domain.None}}
	}
	for _, c := range []struct {
		name  string
		pos   domain.Position
		level int
	}{
		{"five checkers left: no roll wins", lost(1, 5, 10), 1},
		{"four left on the ace point: a double wins", lost(1, 4, 11), 0},
		{"four left on the six point: 6-6 wins", lost(6, 4, 11), 0},
	} {
		for _, level := range BotLevels {
			b, err := NewBot(level)
			if err != nil {
				t.Fatal(err)
			}
			p, _, err := b.Decide(t.Context(), Decision{Side: domain.Black, Kind: DecideCube, Position: c.pos})
			if err != nil || (p.Kind == PlayResign) != (c.level > 0) || p.Level != c.level {
				t.Errorf("%s, %s: %+v, %v; want level %d", c.name, level, p, err, c.level)
			}
			if got, err := b.ResignBeforeRoll(t.Context(), c.pos); err != nil || got != c.level {
				t.Errorf("%s, %s: before the roll %d, %v; want %d", c.name, level, got, err, c.level)
			}
		}
	}
}

// TestBotStopsWhenItsCallerDoes: a search in flight is abandoned, and the Bot
// answers the next Decision.
func TestBotStopsWhenItsCallerDoes(t *testing.T) {
	bot, err := NewBot("2-ply")
	if err != nil {
		t.Fatal(err)
	}
	d := Decision{Side: domain.Black, Kind: DecideMove, Position: domain.Position{Board: transcript.InitialBoard(), Score: [2]int{5, 5},
		PlayerOnRoll: domain.Black, Dice: [2]int{2, 2}}}
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	if p, ok, err := bot.Decide(ctx, d); ok || !(analyst.IsCanceled(err) || errors.Is(err, context.DeadlineExceeded)) {
		t.Fatalf("Decide = %+v, %v, %v; want a cancellation", p, ok, err)
	}
	if p, ok, err := bot.Decide(t.Context(), d); err != nil || !ok || len(p.Steps) != 4 {
		t.Fatalf("after a cancellation: %+v, %v, %v", p, ok, err)
	}
}
