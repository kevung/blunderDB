package analyst_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/bearoffgen/bearofftest"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/grebe"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

var (
	quick = analyst.Settings{Engine: "Grebe", Level: "Quick"}
	smart = analyst.Settings{Engine: "Grebe", Level: "Smart"}
)

func decode(t *testing.T, xgid string) domain.Position {
	t.Helper()
	pos, err := domain.DecodeXGID("XGID=" + xgid)
	if err != nil {
		t.Fatal(err)
	}
	return pos
}

func grebeEvaluator(t *testing.T, b analyst.Budget) analyst.Evaluator {
	t.Helper()
	ev, err := quick.NewEvaluator(b)
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

// Grebe's plays come out ranked as Grebe ranks them, each under the notation
// that replays to its board, hits marked, for either colour on roll.
func TestGrebePlaysAreGrebes(t *testing.T) {
	ev, own := grebeEvaluator(t, analyst.Budget{}), func() *grebe.Evaluator {
		e, err := grebe.NewEvaluator()
		if err != nil {
			t.Fatal(err)
		}
		return e
	}()
	hits := 0
	for _, xgid := range []string{
		"-b----E-C---eE---c-e----B-:0:0:1:41:0:0:0:5:10",
		"-b----E-C---eE---c-e----B-:0:0:-1:41:2:3:0:7:10",
		"-b---aE-C---eE---c-d----B-:0:0:1:41:0:0:0:0:10",
		"-b----E-C---eD---c-eA---B-:0:0:-1:41:0:0:0:0:10",
		"a-B-A-E-C----D------b-b---:0:0:1:66:0:0:0:0:10",
	} {
		pos := decode(t, xgid)
		gp, err := grebe.FromDomain(&pos)
		if err != nil {
			t.Fatal(err)
		}
		want, err := own.Checker(&gp, pos.Dice[0], pos.Dice[1])
		if err != nil {
			t.Fatal(err)
		}
		want = slices.DeleteFunc(want, func(c grebe.Candidate) bool { return c.Ply == 0 })
		v, err := ev.Evaluate(pos, nil, quick)
		if err != nil || len(v.Moves) != len(want) || v.Cube != nil {
			t.Fatalf("%s: %d plays of %d, %v", xgid, len(v.Moves), len(want), err)
		}
		for i, m := range v.Moves {
			if m.Equity != float64(want[i].CubefulEquity) || m.PlayerWinChance != 100*float64(want[i].Probs[0]) ||
				m.Index != i || (m.EquityError == nil) != (i == 0) || m.AnalysisDepth != "Quick" {
				t.Errorf("%s: play %d is %+v, want %+v", xgid, i, m, want[i])
			}
			if _, err := engine.ResolveBoard(&pos, m.Move, true); err != nil {
				t.Errorf("%s: %v", xgid, err)
			}
			if strings.Contains(m.Move, "*") {
				hits++
			}
		}
	}
	if hits == 0 {
		t.Error("no play hits: the notation of a hit is not exercised")
	}
}

// Smart searches the plays deeper than Quick and shares its cube; spread over
// several cores it gives the same bits, counts what it borrowed, and ends at
// once when cancelled there.
func TestGrebeSmart(t *testing.T) {
	pos := decode(t, "-b----E-C---eE---c-e----B-:0:0:1:41:0:0:0:5:10")
	p, err := grebe.FromDomain(&pos)
	if err != nil {
		t.Fatal(err)
	}
	own, err := grebe.NewEvaluator()
	if err != nil {
		t.Fatal(err)
	}
	want, err := own.CheckerAt(grebe.Smart, &p, 4, 1)
	if err != nil {
		t.Fatal(err)
	}

	ev, err := smart.NewEvaluator(analyst.Budget{Cores: cores.New(4)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	unbind := ev.Bind(ctx)
	if _, err := ev.Evaluate(pos, nil, smart); !analyst.IsCanceled(err) {
		t.Fatalf("cancelled: %v", err)
	}
	unbind()

	lent := ev.LentTime()
	v, err := ev.Evaluate(pos, nil, smart)
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range v.Moves {
		if m.Equity != float64(want[i].CubefulEquity) || m.AnalysisDepth != "Smart" || want[i].Ply != 2 {
			t.Errorf("play %d is %+v, want %+v", i, m, want[i])
		}
	}
	if ev.LentTime() <= lent {
		t.Error("the cores borrowed cost nothing: a tenant's quota would not count them")
	}

	pos.Dice = [2]int{}
	q, err := grebeEvaluator(t, analyst.Budget{}).Evaluate(pos, nil, quick)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ev.Evaluate(pos, nil, smart)
	if err != nil {
		t.Fatal(err)
	}
	if s.Cube.AnalysisDepth != "Smart" {
		t.Errorf("the cube is stored under %q", s.Cube.AnalysisDepth)
	}
	s.Cube.AnalysisDepth = "Quick"
	if *s.Cube != *q.Cube {
		t.Errorf("cube %+v, Quick's %+v", s.Cube, q.Cube)
	}
}

// A named play the filter leaves out is searched all the same.
func TestGrebeNamedPlays(t *testing.T) {
	ev := grebeEvaluator(t, analyst.Budget{})
	pos := opening(t, "41")
	full, err := ev.Evaluate(pos, nil, quick)
	if err != nil {
		t.Fatal(err)
	}
	searched := map[string]bool{}
	for _, m := range full.Moves {
		searched[m.Move] = true
	}
	left := ""
	for _, l := range domain.LegalMoves(&pos) {
		if !searched[l.Notation] {
			left = l.Notation
		}
	}
	best := full.Moves[0]
	got, err := ev.EvaluatePlays(pos, nil, quick, []string{left, best.Move})
	if err != nil || len(got) != 2 {
		t.Fatalf("%v, %v", got, err)
	}
	if got[0].Move != best.Move || got[0].Equity != best.Equity || got[1].Move != left || *got[1].EquityError <= 0 {
		t.Errorf("named plays: %+v", got)
	}
	if _, err := ev.EvaluatePlays(pos, nil, quick, []string{"24/1"}); err == nil {
		t.Error("an illegal play was valued")
	}
}

// The cube verdict holds together: its best action is the equities', the facts
// are the chances', and a take or pass is judged by the doubler's decision.
func TestGrebeCube(t *testing.T) {
	ev := grebeEvaluator(t, analyst.Budget{})
	seen := map[race.Verdict]bool{}
	for _, xgid := range []string{
		"-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10",
		"-ABBA---------------a-bb--:1:1:1:00:1:3:0:7:10",
		"-BBBBBB------------bbbbbb-:0:0:1:00:0:0:0:0:10",
		"-A-B------------------b-c-:0:0:1:00:0:0:0:0:10",
	} {
		pos := decode(t, xgid)
		v, err := ev.Evaluate(pos, nil, quick)
		if err != nil {
			t.Fatalf("%s: %v", xgid, err)
		}
		c := v.Cube
		seen[v.CubeVerdict] = true
		best := min(c.CubefulNoDoubleError, 0) == 0
		if (v.CubeVerdict == race.VerdictNoDouble || v.CubeVerdict == race.VerdictTooGood) != best {
			t.Errorf("%s: %s with %+v", xgid, v.CubeVerdict, c)
		}
		if v.PreRoll == nil || 100*v.PreRoll.PlayerWinChance != c.PlayerWinChances {
			t.Errorf("%s: facts %+v", xgid, v.PreRoll)
		}
		if c.CubelessNoDoubleEquity != v.PreRoll.CubelessEquity {
			t.Errorf("%s: the cube block's cubeless equity %v, the facts' %v", xgid, c.CubelessNoDoubleEquity, v.PreRoll.CubelessEquity)
		}
		if pos.IsMoney() {
			f := v.PreRoll
			want := 2*f.PlayerWinChance - 1 + f.PlayerGammonChance - f.OpponentGammonChance + f.PlayerBackgammonChance - f.OpponentBackgammonChance
			if d := f.CubelessEquity - want; d > 1e-5 || d < -1e-5 {
				t.Errorf("%s: cubeless equity %v, want %v", xgid, f.CubelessEquity, want)
			}
		}
	}
	if len(seen) < 2 {
		t.Errorf("one verdict only: %v", seen)
	}

	double := decode(t, "-A-B------------------b-c-:0:0:1:00:0:0:0:0:10")
	want, err := ev.Evaluate(double, nil, quick)
	if err != nil {
		t.Fatal(err)
	}
	reply := double
	reply.DecisionType, reply.PlayerOnRoll = domain.CubeAction, 1-double.PlayerOnRoll
	reply.Cube = domain.Cube{Owner: domain.None, Value: 1}
	got, err := ev.Evaluate(reply, nil, quick)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cube.CubefulDoubleTakeEquity != want.Cube.CubefulDoubleTakeEquity || got.Cube.BestCubeAction != want.Cube.BestCubeAction ||
		got.Cube.PlayerWinChances != want.Cube.OpponentWinChances || got.PreRoll.CubelessEquity != -want.PreRoll.CubelessEquity ||
		got.Cube.CubelessNoDoubleEquity != got.PreRoll.CubelessEquity || got.Cube.CubelessDoubleEquity != -want.Cube.CubelessDoubleEquity {
		t.Errorf("the reply %+v, the double %+v", got.Cube, want.Cube)
	}
}

// What Grebe cannot value is refused in its own words, whoever asked, and no
// message sends the user to an engine he cannot choose.
func TestGrebeRefusesWhatItCannotValue(t *testing.T) {
	ev := grebeEvaluator(t, analyst.Budget{})
	score := func(a, b int) domain.Position {
		pos := opening(t, "00")
		pos.Score = [2]int{a, b}
		return pos
	}
	empty := opening(t, "00")
	for i := range empty.Board.Points {
		empty.Board.Points[i] = domain.Point{Color: domain.None}
	}
	for _, tc := range []struct {
		name string
		pos  domain.Position
		want analyst.Reason
		says string
	}{
		{"decided match", score(1, 60), analyst.ReasonRange, "all but decided"},
		{"65-away", score(65, 65), "", "score"},
		{"no checker", empty, "", "checkers in play"},
	} {
		for _, unchosen := range []bool{false, true} {
			s := quick
			s.Unchosen = unchosen
			_, err := analyst.Analyze(ev, tc.pos, nil, s)
			if !errors.Is(err, analyst.ErrNotEvaluable) || analyst.RefusalReason(err) != tc.want {
				t.Fatalf("%s: %v, reason %q, want %q", tc.name, err, analyst.RefusalReason(err), tc.want)
			}
			if !strings.Contains(err.Error(), tc.says) || strings.Contains(err.Error(), "gammonNet") {
				t.Errorf("%s: %q does not say %q, or names gammonNet", tc.name, err, tc.says)
			}
		}
	}
}

// Under another table Grebe values a match score with Kazaross-XG2, says so and
// stores no table; money needs none.
func TestGrebeValuesAScoreWithItsOwnTable(t *testing.T) {
	ev := grebeEvaluator(t, analyst.Budget{})
	other := &engine.MET{Name: "another table"}
	for _, tc := range []struct {
		xgid string
		want bool
	}{
		{"-b----E-C---eE---c-e----B-:0:0:1:00:2:3:0:7:10", true},
		{"-b----E-C---eE---c-e----B-:0:0:1:41:2:3:0:7:10", true},
		{"-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10", false},
	} {
		pos := decode(t, tc.xgid)
		want, err := ev.Evaluate(pos, nil, quick)
		if err != nil || want.BuiltInMET {
			t.Fatalf("%s: %v, table replaced %v", tc.xgid, err, want.BuiltInMET)
		}
		got, err := ev.Evaluate(pos, other, quick)
		if err != nil || got.BuiltInMET != tc.want || analyst.OnBuiltInMET(analyst.Default().Identity(), &pos, other) != tc.want {
			t.Errorf("%s: %v, table replaced %v, want %v", tc.xgid, err, got.BuiltInMET, tc.want)
		}
		got.BuiltInMET = false
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", tc.xgid, got, want)
		}
	}
	if id, met := analyst.Table(analyst.Default().Identity(), 7, other); id != 0 || met != nil {
		t.Errorf("stored under table %d", id)
	}
}

// With beavers the opponent answers a double worth less than nothing by turning
// the cube again: it then costs the doubler twice as much. Nothing else moves,
// and a match has no beaver.
func TestGrebeBeaver(t *testing.T) {
	ev := grebeEvaluator(t, analyst.Budget{})
	cube := func(pos domain.Position, beaver int) analyst.Verdict {
		pos.HasBeaver = beaver
		v, err := ev.Evaluate(pos, nil, quick)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	behind := decode(t, "-a----E-C----E---bbbbbbbB-:0:0:1:00:0:0:0:0:10")
	plain, beavered := cube(behind, 0), cube(behind, 1)
	take := plain.Cube.CubefulDoubleTakeEquity
	if take >= 0 {
		t.Fatalf("no beaver at %v", take)
	}
	if got := beavered.Cube.CubefulDoubleTakeEquity; got != 2*take {
		t.Errorf("a beavered double is worth %v, want twice %v", got, take)
	}
	best := beavered.Cube.CubefulNoDoubleEquity
	if beavered.CubeVerdict != race.VerdictNoDouble || beavered.Cube.CubefulDoubleTakeError != 2*take-best || best != plain.Cube.CubefulNoDoubleEquity {
		t.Errorf("beavered %+v, plain %+v", beavered.Cube, plain.Cube)
	}

	ahead := behind
	ahead.PlayerOnRoll = 1 - behind.PlayerOnRoll
	theirs := behind
	theirs.Cube = domain.Cube{Owner: 1 - behind.PlayerOnRoll, Value: 1}
	match := behind
	match.Score = [2]int{5, 7}
	for name, pos := range map[string]domain.Position{"a double no one beavers": ahead, "their cube": theirs, "a match": match} {
		if p, b := cube(pos, 0), cube(pos, 1); *p.Cube != *b.Cube {
			t.Errorf("%s: %+v under the beaver, %+v without", name, b.Cube, p.Cube)
		}
	}

	// The answerer's side of the same decision.
	reply := behind
	reply.DecisionType, reply.PlayerOnRoll = domain.CubeAction, 1-behind.PlayerOnRoll
	reply.Cube = domain.Cube{Owner: domain.None, Value: 1}
	if got := cube(reply, 1).Cube.CubefulDoubleTakeEquity; got != 2*take {
		t.Errorf("the reply is judged by %v, want %v", got, 2*take)
	}
}

// Instant values every legal play and the cube, at money as at a score, under
// its own label, and is never what an analysis is stored at.
func TestGrebeInstant(t *testing.T) {
	instant := analyst.Settings{Engine: "Grebe", Level: analyst.InstantLevel}
	ev, err := instant.NewEvaluator(analyst.Budget{})
	if err != nil {
		t.Fatal(err)
	}
	_, l, err := instant.Resolve()
	if err != nil || !l.Instant || l.Text() != "0-ply (Instant)" {
		t.Errorf("%+v, %v", l, err)
	}
	for _, l := range analyst.Default().Levels() {
		if l.Instant {
			t.Errorf("%s is offered as a level to analyse at", l.Name)
		}
	}
	pos := opening(t, "41")
	v, err := ev.Evaluate(pos, nil, instant)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(domain.LegalMoves(&pos)); len(v.Moves) != n {
		t.Errorf("%d plays of %d", len(v.Moves), n)
	}
	for i, m := range v.Moves {
		if m.Move == "" || m.AnalysisDepth != "Instant" || (m.EquityError == nil) != (i == 0) {
			t.Errorf("play %d: %+v", i, m)
		}
	}
	pos.Dice = [2]int{}
	if v, err = ev.Evaluate(pos, nil, instant); err != nil || v.Cube.AnalysisDepth != "Instant" || v.PreRoll == nil {
		t.Errorf("cube %+v, %v", v, err)
	}
	if a, err := analyst.Analyze(ev, pos, nil, instant); err == nil {
		t.Errorf("an instant answer to store: %+v", a)
	}
}

// RankPlays adds the plays the filter dropped behind those searched, which it
// leaves as Evaluate gives them; the ones added say they were not searched.
func TestGrebeRanksEveryPlay(t *testing.T) {
	ev := grebeEvaluator(t, analyst.Budget{})
	pos := opening(t, "41")
	searched, err := ev.Evaluate(pos, nil, quick)
	if err != nil {
		t.Fatal(err)
	}
	all, err := ev.(analyst.PlayRanker).RankPlays(pos, nil, quick)
	if err != nil {
		t.Fatal(err)
	}
	n := len(searched.Moves)
	if len(all) != len(domain.LegalMoves(&pos)) || len(all) <= n || !reflect.DeepEqual(all[:n], searched.Moves) {
		t.Fatalf("%d plays, %d of them searched", len(all), n)
	}
	seen := map[string]bool{}
	for i, m := range all {
		if seen[m.Move] || m.Index != i {
			t.Errorf("play %d twice or misplaced: %+v", i, m)
		}
		seen[m.Move] = true
		if i >= n && (m.AnalysisDepth != "Instant" || m.EquityError != nil) {
			t.Errorf("an unsearched play: %+v", m)
		}
	}
}

// before is the value of pos before the roll read off the engine's own answers
// to the 21 rolls. pos must leave a play to every roll.
func beforeTheRoll(t *testing.T, ev analyst.Evaluator, pos domain.Position, s analyst.Settings) float64 {
	t.Helper()
	sum := 0.0
	for d1 := 1; d1 <= 6; d1++ {
		for d2 := d1; d2 <= 6; d2++ {
			pos.Dice = [2]int{d1, d2}
			v, err := ev.Evaluate(pos, nil, s)
			if err != nil || len(v.Moves) == 0 {
				t.Fatalf("%v: %d plays, %v", pos.Dice, len(v.Moves), err)
			}
			weight := 2.0
			if d1 == d2 {
				weight = 1
			}
			sum += weight * v.Moves[0].Equity
		}
	}
	return sum / 36
}

// Where the player on roll may not double, Grebe says what the position is
// worth: its own mean over the 21 rolls, close to gammonNet, and no decision.
func TestGrebeValuesWithoutACubeDecision(t *testing.T) {
	ev := grebeEvaluator(t, analyst.Budget{})
	for name, tc := range map[string]struct {
		xgid string
		// What gammonNet at 2-ply said: the equity, and the winning chances in percent.
		equity, wins float64
	}{
		"their cube, money":         {"-b----E-C---eE---c-e----B-:1:-1:1:00:0:0:0:0:10", -0.0844, 52.63},
		"their cube, a score":       {"-b----E-C---eE---c-e----B-:1:-1:1:00:2:3:0:9:10", -0.0320, 52.62},
		"their cube, White on roll": {"-b----E-C---eE---c-e----B-:1:1:-1:00:2:3:0:9:10", -0.1428, 52.64},
		"their cube, behind":        {"-b-B--D-C---eD---d-d---AA-:2:-1:1:00:0:0:0:0:10", 0.1514, 59.20},
		"Crawford, trailing":        {"-b----E-C---eE---c-e----B-:0:0:1:00:2:6:1:7:10", 0.0729, 52.62},
		"Crawford, leading":         {"-b----E-C---eE---c-e----B-:0:0:1:00:6:2:1:7:10", 0.0353, 52.61},
		"their cube, race":          {"-BBBBBB------------bbbbbb-:1:-1:1:00:0:0:0:0:10", 0.1968, 65.73},
		"their cube, exact race":    {"-ABBA---------------a-bb--:1:-1:1:00:0:0:0:0:10", 0.3065, 70.41},
		"their cube, exact, score":  {"-ABBA---------------a-bb--:1:-1:1:00:1:3:0:7:10", 0.3061, 70.41},
		"Crawford, exact":           {"-ABBA---------------a-bb--:0:0:1:00:6:2:1:7:10", 0.4082, 70.41},
		"a dead cube":               {"-b----E-C---eE---c-e----B-:1:1:1:00:5:3:0:7:10", -0.2119, 52.71},
		"30 points":                 {"-b----E-C---eE---c-e----B-:1:-1:1:00:0:3:0:30:10", -0.0561, 52.59},
	} {
		pos := decode(t, tc.xgid)
		v, err := ev.Evaluate(pos, nil, smart)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		c := v.Cube
		if v.CubeVerdict != race.VerdictNoDouble || c.BestCubeAction != "No Double" || c.CubefulNoDoubleError != 0 || c.CubefulDoubleTakeEquity > c.CubefulNoDoubleEquity {
			t.Errorf("%s: a decision made up: %s, %+v", name, v.CubeVerdict, c)
		}
		// 21 evaluations, the most expensive step under -race: computed once.
		want := beforeTheRoll(t, ev, pos, quick)
		if math.Abs(c.CubefulNoDoubleEquity-want) > 0.01 {
			t.Errorf("%s: %.4f, the 21 rolls give %.4f", name, c.CubefulNoDoubleEquity, want)
		}
		if d := c.CubefulNoDoubleEquity - tc.equity; math.Abs(d) > 0.12 {
			t.Errorf("%s: %.4f, gammonNet %.4f", name, c.CubefulNoDoubleEquity, tc.equity)
		}
		if d := c.PlayerWinChances - tc.wins; math.Abs(d) > 4 {
			t.Errorf("%s: %.1f %% to win, gammonNet %.1f", name, c.PlayerWinChances, tc.wins)
		}
		t.Logf("%s: %.4f, 21 rolls %.4f, gammonNet %.4f; cubeless %.4f", name, c.CubefulNoDoubleEquity, want, tc.equity, v.PreRoll.CubelessEquity)
	}
}

func TestChoose(t *testing.T) {
	zero, one, two, three, twelve := 0, 1, 2, 3, 12
	instant := analyst.Settings{Engine: "Grebe", Level: "Instant"}
	for _, tc := range []struct {
		c    analyst.Choice
		want analyst.Settings
		says string // of the error
	}{
		{analyst.Choice{}, quick, ""},
		{analyst.Choice{Batch: true}, smart, ""},
		{analyst.Choice{Engine: "grebe"}, quick, ""},
		{analyst.Choice{Engine: "grebe", Batch: true}, smart, ""},
		{analyst.Choice{Engine: "Grebe", Level: "quick"}, quick, ""},
		{analyst.Choice{Engine: "Grebe", Level: "smart"}, smart, ""},
		{analyst.Choice{Level: "1-ply", Batch: true}, quick, ""},
		{analyst.Choice{Engine: "Grebe", Level: "2-PLY"}, smart, ""},
		{analyst.Choice{Ply: &zero}, instant, ""},
		{analyst.Choice{Ply: &one}, quick, ""},
		{analyst.Choice{Ply: &two, Batch: true}, smart, ""},
		{analyst.Choice{Level: "0-ply"}, instant, ""},
		{analyst.Choice{Level: "instant"}, instant, ""},
		{analyst.Choice{Level: "0-ply", Batch: true}, analyst.Settings{}, "1-ply (Quick), 2-ply (Smart)"},
		{analyst.Choice{Ply: &three}, analyst.Settings{}, "1-ply (Quick), 2-ply (Smart)"},
		{analyst.Choice{Engine: "Grebe", Level: "4-ply"}, analyst.Settings{}, "1-ply (Quick), 2-ply (Smart)"},
		{analyst.Choice{Level: "-2-ply"}, analyst.Settings{}, "no level"},
		{analyst.Choice{PruneK: &twelve}, analyst.Settings{}, "no pruning width"},
		{analyst.Choice{Level: "Quick", PruneK: &twelve}, analyst.Settings{}, "no pruning width"},
		{analyst.Choice{Level: "2-ply", Ply: &two}, analyst.Settings{}, "not both"},
		{analyst.Choice{Engine: "gammonNet"}, analyst.Settings{}, "Grebe makes the new ones"},
		{analyst.Choice{Engine: "gammonnet", Ply: &two}, analyst.Settings{}, "Grebe makes the new ones"},
		{analyst.Choice{Engine: "nobody"}, analyst.Settings{}, "this build has Grebe"},
	} {
		got, err := tc.c.Choose()
		if want := tc.c.Engine == "" && got.Engine == "Grebe"; got.Unchosen != want {
			t.Errorf("%+v: unchosen %v, want %v", tc.c, got.Unchosen, want)
		}
		got.Unchosen = false
		if got != tc.want || (err == nil) != (tc.says == "") || (err != nil && !strings.Contains(err.Error(), tc.says)) {
			t.Errorf("%+v: %+v, %v; want %+v, %q", tc.c, got, err, tc.want, tc.says)
		}
	}
}

// An entry whose label is empty, or older than the labels, stays gammonNet's
// whichever engine is the default.
func TestUnlabelledEntriesAreGammonNets(t *testing.T) {
	for _, label := range []string{"", "gammonNet 0.0.1", "gammonNet"} {
		a := &domain.PositionAnalysis{AnalysisEngineVersion: label, CheckerAnalysis: &domain.CheckerAnalysis{
			Moves: []domain.CheckerMove{{Move: "6/5", AnalysisEngine: label, AnalysisDepth: "2-ply"}},
		}}
		if got := analyst.Author(a).Name; got != "gammonNet" {
			t.Errorf("%q: by %s", label, got)
		}
	}
	if names := analyst.EngineNames(); !slices.Equal(names, []string{"Grebe"}) {
		t.Errorf("the engines offered: %v", names)
	}
}

// A background search parks while a visible computation claims the cores, ends
// at once when cancelled there, and otherwise resumes to the same answer.
func TestGrebeYieldsAndCancels(t *testing.T) {
	pos := opening(t, "00")
	want, err := grebeEvaluator(t, analyst.Budget{}).Evaluate(pos, nil, quick)
	if err != nil {
		t.Fatal(err)
	}
	budget := analyst.ProcessCores()
	for _, cancelled := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		held, err := budget.HoldBackground(ctx)
		if err != nil {
			t.Fatal(err)
		}
		lift := budget.Claim()
		ev := grebeEvaluator(t, analyst.Budget{Yields: true})
		unbind := ev.Bind(ctx)
		type answer struct {
			v   analyst.Verdict
			err error
		}
		done := make(chan answer, 1)
		go func() {
			v, err := ev.Evaluate(pos, nil, quick)
			done <- answer{v, err}
		}()
		select {
		case a := <-done:
			t.Fatalf("answered under a claim: %+v", a)
		case <-time.After(300 * time.Millisecond):
		}
		if cancelled {
			cancel()
			if a := <-done; !analyst.IsCanceled(a.err) || !errors.Is(a.err, cores.ErrCanceled) {
				t.Errorf("cancelled while parked: %v", a.err)
			}
			lift()
		} else {
			lift()
			if a := <-done; a.err != nil || *a.v.Cube != *want.Cube {
				t.Errorf("resumed: %+v, %v; want %+v", a.v.Cube, a.err, want.Cube)
			}
		}
		unbind()
		held()
	}
}

// A pure bearoff outside the exact money table shows Grebe's own verdict; at
// money play inside it, the table answers.
func TestRaceOfGrebe(t *testing.T) {
	if err := engine.LoadOneSided(bearofftest.OneSidedPath(t)); err != nil {
		t.Fatal(err)
	}
	// The table of the test, never the one this machine may hold.
	dataDir := race.DataDir()
	race.SetDataDir(t.TempDir())
	race.SetExternalPath(bearofftest.TwoSidedPath(t))
	race.Invalidate()
	t.Cleanup(func() {
		race.SetExternalPath("")
		race.SetDataDir(dataDir)
		race.Invalidate()
	})
	ev := grebeEvaluator(t, analyst.Budget{})
	for _, tc := range []struct {
		xgid string
		want bool
	}{
		{"-BBBBBB------------bbbbbb-:0:0:1:00:0:0:0:0:10", true},
		{"-A-B------------------b-c-:0:0:1:00:0:0:0:0:10", false},
		{"-A-B------------------b-c-:0:0:1:00:0:0:0:7:10", true},
		{"-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10", false},
	} {
		pos := decode(t, tc.xgid)
		v, err := ev.Evaluate(pos, nil, quick)
		if err != nil {
			t.Fatalf("%s: %v", tc.xgid, err)
		}
		r := analyst.RaceOf(&pos, v, "Quick")
		if (r != nil) != tc.want {
			t.Errorf("%s: %+v", tc.xgid, r)
			continue
		}
		if r != nil && (r.Depth != "Quick" || r.WinProb != v.PreRoll.PlayerWinChance || r.Money.NoDouble != v.Cube.CubefulNoDoubleEquity || r.Money.Verdict != v.CubeVerdict) {
			t.Errorf("%s: %+v against %+v", tc.xgid, r, v.Cube)
		}
	}
}

// Settings.Searched reaches every question a caller may ask: the exact table no
// longer answers, neither the plays nor the cube nor one roll.
func TestSearchedSettingsLeaveTheExactTable(t *testing.T) {
	pos, err := domain.DecodeXGID("XGID=-BBAA---------------aabb--:0:0:1:00:2:3:0:7:10")
	if err != nil {
		t.Fatal(err)
	}
	rolled := pos
	rolled.Dice = [2]int{2, 1}
	exact := analyst.Settings{Engine: "Grebe", Level: "Smart"}
	searched := exact
	searched.Searched = true
	ev, err := exact.NewEvaluator(analyst.Budget{})
	if err != nil {
		t.Fatal(err)
	}
	ask := func(s analyst.Settings) (out [4]float64) {
		t.Helper()
		cube, err := ev.Evaluate(pos, nil, s)
		if err != nil {
			t.Fatal(err)
		}
		plays, err := ev.Evaluate(rolled, nil, s)
		if err != nil {
			t.Fatal(err)
		}
		if cube.TableSkipped != s.Searched || plays.TableSkipped != s.Searched {
			t.Errorf("Searched %v: cube says %v, plays %v", s.Searched, cube.TableSkipped, plays.TableSkipped)
		}
		named, err := ev.EvaluatePlays(rolled, nil, s, []string{plays.Moves[0].Move})
		if err != nil {
			t.Fatal(err)
		}
		roll, err := ev.(analyst.RollValuer).ValueRoll(rolled, nil, s)
		if err != nil {
			t.Fatal(err)
		}
		return [4]float64{cube.Cube.CubefulNoDoubleEquity, plays.Moves[0].Equity, named[0].Equity, roll.Equity}
	}
	from, by := ask(exact), ask(searched)
	for i, what := range []string{"cube", "plays", "named plays", "roll"} {
		if from[i] == by[i] {
			t.Errorf("%s: %v from the table and by the search alike", what, from[i])
		}
	}
}
