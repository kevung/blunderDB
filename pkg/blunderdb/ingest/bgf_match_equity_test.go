package ingest

import (
	"context"
	"math"
	"path/filepath"
	"testing"

	"github.com/kevung/bgfparser"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

const bgfMatchFile = "../../../testdata/TachiAI_V_player_Nov_2__2025__16_55.bgf"

// A .bgf states its cube decisions in match winning chances. The file is one
// game at a level score, where the chance after a loss is what the chance after
// a win leaves: that gives each equity without BGBlitz's own normalised value
// nor any table, and the equities stored are those.
func TestBGFCubeEquitiesAreNormalisedAtAMatchScore(t *testing.T) {
	m, err := bgfparser.ParseBGF(bgfMatchFile)
	if err != nil {
		t.Fatal(err)
	}
	games := m.Data["games"].([]interface{})
	if len(games) != 1 || bgfGetInt(games[0].(map[string]interface{}), "scoreGreen") != 0 || bgfGetInt(games[0].(map[string]interface{}), "scoreRed") != 0 {
		t.Fatal("the score is not level throughout")
	}
	type equities struct{ cubeless, nd, dt, dp float64 }
	want := map[[2]float64][]equities{} // by the chances of the decision
	key := func(win, gammon float64) [2]float64 {
		return [2]float64{math.Round(win * 1e6), math.Round(gammon * 1e6)}
	}
	for _, raw := range games[0].(map[string]interface{})["moves"].([]interface{}) {
		e := bgfGetMap(raw.(map[string]interface{}), "equity")
		cd := bgfGetMap(e, "cubeDecision")
		if e == nil || cd == nil {
			continue
		}
		win := bgfGetFloat(cd, "eqDoublePass")
		norm := func(name string) float64 { return (2*bgfGetFloat(cd, name) - 1) / (2*win - 1) }
		k := key(bgfGetFloat(e, "myWins"), bgfGetFloat(e, "myGammon"))
		want[k] = append(want[k], equities{norm("eqCubeLess"), norm("eqNoDouble"), norm("eqDoubleTake"), 1})
	}
	g, err := MapBGF(bgfMatchFile)
	if err != nil {
		t.Fatal(err)
	}
	seen, doubles := 0, 0
	eachCubeAnalysis(g, func(_, mv *MoveGraph, d *domain.DoublingCubeAnalysis) {
		seen++
		near := func(a, b float64) bool { return math.Abs(a-b) < 1e-3 }
		found := false
		for _, w := range want[key(d.PlayerWinChances/100, d.PlayerGammonChances/100)] {
			found = found || near(d.CubelessNoDoubleEquity, w.cubeless) && near(d.CubefulNoDoubleEquity, w.nd) &&
				near(d.CubefulDoubleTakeEquity, w.dt) && d.CubefulDoublePassEquity == w.dp
		}
		if !found {
			t.Errorf("win %.2f: %v %v %v %v, want one of %v", d.PlayerWinChances, d.CubelessNoDoubleEquity, d.CubefulNoDoubleEquity,
				d.CubefulDoubleTakeEquity, d.CubefulDoublePassEquity, want[key(d.PlayerWinChances/100, d.PlayerGammonChances/100)])
		}
		if d.BestCubeAction == "Double, Take" {
			doubles++
			if !near(d.CubefulNoDoubleError, d.CubefulNoDoubleEquity-d.CubefulDoubleTakeEquity) || d.CubefulNoDoubleError > -0.1 {
				t.Errorf("the missed double costs %v", d.CubefulNoDoubleError)
			}
		}
	})
	if seen < 20 || doubles == 0 {
		t.Errorf("%d analyses, %d doubles: the file proves nothing", seen, doubles)
	}
}

// Where the cubeless value is the cash, the file's two spellings of it no longer
// give the swing: blunderDB's table does.
func TestBGFSwing(t *testing.T) {
	pos := &domain.Position{DecisionType: domain.CubeAction, Score: [2]int{3, 3}, Cube: domain.Cube{Owner: domain.None}}
	table, ok := cubeless.Swing(pos, nil)
	if !ok || table < 0.15 || table > 0.25 {
		t.Fatalf("swing %v, %v", table, ok)
	}
	if got := bgfSwing(0.48640, -0.14285, 0.59520, pos); math.Abs(got-0.1904) > 1e-4 {
		t.Errorf("read off the file: %v", got)
	}
	if got := bgfSwing(0.59520, 1, 0.59520, pos); got != table {
		t.Errorf("on the cash: %v, want %v", got, table)
	}
	money := &domain.Position{Score: [2]int{-1, -1}}
	if got := bgfSwing(0.5, 1, 0.5, money); got != 0 {
		t.Errorf("at money: %v", got)
	}
}

// The text prints its cubeless equity at money whatever the score; the chances
// beside it give the one of the score.
func TestBGFTextCubelessEquityIsTheScores(t *testing.T) {
	for file, tc := range map[string]struct {
		win, gammon, money float64
	}{
		"02_NDT_FR.txt": {54.1, 17.5, 0.139},
		"04_DP_EN.txt":  {65.6, 40.0, 0.626},
		"06_RT_FR.txt":  {65.9, 15.3, 0.377},
	} {
		g, err := MapBGFTextPosition(filepath.Join("../../../testdata/bgf_positions", file))
		if err != nil {
			t.Fatal(err)
		}
		d := g[0].Analyses[len(g[0].Analyses)-1].DoublingCubeAnalysis
		if d.PlayerWinChances != tc.win || d.PlayerGammonChances != tc.gammon {
			t.Errorf("%s: chances %v %v", file, d.PlayerWinChances, d.PlayerGammonChances)
		}
		nd, double, ok := cubeless.Of(d, g[0].Position, nil)
		if !ok || d.CubelessNoDoubleEquity != nd || d.CubelessDoubleEquity != double {
			t.Errorf("%s: %v %v, want %v %v", file, d.CubelessNoDoubleEquity, d.CubelessDoubleEquity, nd, double)
		}
		if math.Abs(nd-tc.money) < 0.005 {
			t.Errorf("%s: the score's equity is the money one, it proves nothing", file)
		}
	}
}

func TestBGFTextChances(t *testing.T) {
	const green, red = " Green        34.4  8.7   0.1 \r\n", " Red          65.6  40.0  0.3 \r\n"
	for name, tc := range map[string]struct {
		text string
		win  float64
		ok   bool
	}{
		"the mover's row last":  {green + red + " Equity Red (cubeless): 0.626  Std.Dev.: 0.559\r\n", 65.6, true},
		"the mover's row first": {red + green + " Equity Red (cubeless): 0.626  Std.Dev.: 0.559\r\n", 65.6, true},
		"the underdog moves":    {green + red + " Equity Green (cubeless): -0.626\r\n", 34.4, true},
		"no row makes it":       {green + red + " Equity Red (cubeless): 0.226\r\n", 0, false},
		"one row":               {red + " Equity Red (cubeless): 0.626\r\n", 0, false},
		"a tie goes by name":    {" Green 50.0 10.0 0.0\n Red 50.0 10.0 0.0\n Equity Red: 0.000\n", 50, true},
	} {
		own, _, ok := bgfTextChances(tc.text)
		if ok != tc.ok || own[0] != tc.win {
			t.Errorf("%s: %v %v", name, own, ok)
		}
	}
}

// HedgeHog states chances and no cubeless equity: they are priced on the way in.
func TestOGXMCubelessEquities(t *testing.T) {
	g, err := MapOGXM(ogxmRealFile)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	eachCubeAnalysis(g, func(_, mv *MoveGraph, d *domain.DoublingCubeAnalysis) {
		seen++
		nd, double, ok := cubeless.Of(d, mv.Position, nil)
		if !ok || d.CubelessNoDoubleEquity != nd || d.CubelessDoubleEquity != double || nd == 0 && double == 0 {
			t.Errorf("score %v, win %.2f: %v %v, want %v %v", mv.Position.Score, d.PlayerWinChances, d.CubelessNoDoubleEquity, d.CubelessDoubleEquity, nd, double)
		}
	})
	if seen == 0 {
		t.Error("no cube analysis")
	}
}

// A BGBlitz match stored in match winning chances takes its equities from the
// file, once.
func TestReimportNormalisesABGBlitzMatch(t *testing.T) {
	ctx := context.Background()
	s, err := sqlite.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	load := func(former bool) *MatchGraph {
		g, err := MapBGF(bgfMatchFile)
		if err != nil {
			t.Fatal(err)
		}
		if former {
			eachCubeAnalysis(g, func(_, _ *MoveGraph, d *domain.DoublingCubeAnalysis) {
				chance := func(e float64) float64 { return 0.5 + 0.0952*e }
				d.CubefulNoDoubleEquity, d.CubefulDoubleTakeEquity, d.CubefulDoublePassEquity =
					chance(d.CubefulNoDoubleEquity), chance(d.CubefulDoubleTakeEquity), chance(d.CubefulDoublePassEquity)
			})
		}
		return g
	}
	pass := func() (low, high float64) {
		rows, err := s.SQLDB().QueryContext(ctx, `SELECT position_id FROM analysis`)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		rows.Close()
		all, err := s.Analyses().LoadMany(ctx, "", ids)
		if err != nil {
			t.Fatal(err)
		}
		low, high = math.Inf(1), math.Inf(-1)
		for _, a := range all {
			if d := a.DoublingCubeAnalysis; d != nil {
				low, high = min(low, d.CubefulDoublePassEquity), max(high, d.CubefulDoublePassEquity)
			}
		}
		return low, high
	}
	writeGraph(t, s, load(true))
	if low, _ := pass(); low > 0.6 {
		t.Fatalf("a pass is worth %v before: the test proves nothing", low)
	}
	writeGraph(t, s, load(false))
	if low, high := pass(); low != 1 || high != 1 {
		t.Errorf("a pass is worth %v to %v once read again, want 1", low, high)
	}
	again := load(false)
	eachCubeAnalysis(again, func(_, _ *MoveGraph, d *domain.DoublingCubeAnalysis) {
		if e, ok := withCubelessOf(d, d); ok {
			if _, twice := withCubelessOf(&e, d); twice {
				t.Errorf("win %.2f: taken twice", d.PlayerWinChances)
			}
		}
	})
}
