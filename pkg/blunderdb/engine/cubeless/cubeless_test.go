package cubeless_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

func at(own, other, cube, owner int) *domain.Position {
	return &domain.Position{DecisionType: domain.CubeAction, Score: [2]int{own, other}, Cube: domain.Cube{Value: cube, Owner: owner}}
}

func chances(w, wg, wb, lg, lb float64) domain.DoublingCubeAnalysis {
	return domain.DoublingCubeAnalysis{PlayerWinChances: w, PlayerGammonChances: wg, PlayerBackgammonChances: wb,
		OpponentWinChances: 100 - w, OpponentGammonChances: lg, OpponentBackgammonChances: lb}
}

// The two equities are those of the engine that states them, at every score,
// Crawford and after included, and with a table of the library.
func TestOfAgreesWithTheEngine(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 4000 {
		w := float64(rng.IntN(10001)) / 100
		wg, lg := w*rng.Float64(), (100-w)*rng.Float64()
		d := chances(w, engine.RoundToHundredthPercent(wg), engine.RoundToHundredthPercent(wg*rng.Float64()),
			engine.RoundToHundredthPercent(lg), engine.RoundToHundredthPercent(lg*rng.Float64()))
		pos := at(rng.IntN(15), rng.IntN(15), rng.IntN(4), domain.None)
		if rng.IntN(5) == 0 {
			pos.Score = [2]int{-1, -1}
		}
		pos.PlayerOnRoll = rng.IntN(2)
		asked := *pos
		sign := 1.0
		probs := [board.NumOutputs]float32{float32(d.PlayerWinChances / 100), float32(d.PlayerGammonChances / 100),
			float32(d.PlayerBackgammonChances / 100), float32(d.OpponentGammonChances / 100), float32(d.OpponentBackgammonChances / 100)}
		if domain.IsResponsePosition(pos) {
			asked, sign = board.DoublerPosition(*pos), -1
			probs = [board.NumOutputs]float32{float32(d.OpponentWinChances / 100), probs[3], probs[4], probs[1], probs[2]}
		}
		var state *board.MatchState
		if !pos.IsMoney() {
			st, ok := board.MatchStateFromPosition(&asked)
			if !ok {
				t.Fatalf("%+v is no match state", asked.Score)
			}
			state = &st
		}
		scale, ok := board.NewEquityScale(state)
		nd, double, priced := cubeless.Of(&d, pos, nil)
		if ok != priced {
			t.Fatalf("score %v cube %d: priced %v, the engine %v", pos.Score, pos.Cube.Value, priced, ok)
		}
		if !ok {
			continue
		}
		wantND, wantDouble := scale.CubelessEquities(&probs, state)
		if math.Abs(nd-sign*wantND) > 1e-5 || math.Abs(double-sign*wantDouble) > 1e-5 {
			t.Fatalf("score %v on roll %d cube %v, %+v: %v %v, want %v %v", pos.Score, pos.PlayerOnRoll, pos.Cube, d, nd, double, sign*wantND, sign*wantDouble)
		}
	}
}

// What XG prints for its own chances: the no-double equity to the digit, and
// that of a double when both evaluations are one.
func TestOfGivesWhatXGPrints(t *testing.T) {
	for _, tc := range []struct {
		pos        *domain.Position
		d          domain.DoublingCubeAnalysis
		nd, double float64
	}{
		{at(3, 7, 1, domain.Black), chances(71.13, 0, 0, 0, 0), 0.423, 0.602},
		{at(7, 5, 0, domain.None), chances(66.65, 41.35, 1.87, 8.60, 0.55), 0.680, 1.462},
	} {
		nd, double, ok := cubeless.Of(&tc.d, tc.pos, nil)
		if !ok || math.Abs(nd-tc.nd) > 0.001 || math.Abs(double-tc.double) > 0.001 {
			t.Errorf("score %v: %v %v %v, XG prints %v %v", tc.pos.Score, nd, double, ok, tc.nd, tc.double)
		}
	}
	d := chances(55.02, 13, 0.5, 11, 0.4)
	for _, score := range []int{-1, 99999} {
		if nd, double, ok := cubeless.Of(&d, at(score, score, 0, domain.None), nil); !ok || math.Abs(nd-0.1214) > 1e-9 || double != 2*nd {
			t.Errorf("score %d: %v %v %v, want 0.1214 and twice it", score, nd, double, ok)
		}
	}
	if _, _, ok := cubeless.Of(&domain.DoublingCubeAnalysis{}, at(7, 7, 0, domain.None), nil); ok {
		t.Error("an analysis without chances was priced")
	}
}

func TestRepair(t *testing.T) {
	score := at(7, 5, 0, domain.None)
	d := chances(66.65, 41.35, 1.87, 8.60, 0.55)
	nd, double, _ := cubeless.Of(&d, score, nil)
	nd, double = engine.RoundToMillipoint(nd), engine.RoundToMillipoint(double)
	entry := func(engine string, nd, double float64) domain.DoublingCubeAnalysis {
		e := d
		e.AnalysisEngine, e.CubelessNoDoubleEquity, e.CubelessDoubleEquity = engine, nd, double
		return e
	}
	response := at(5, 7, 1, domain.None) // the answerer is 5 away, on roll
	turned := chances(33.35, 8.60, 0.55, 41.35, 1.87)
	answer := func(nd, double float64) domain.DoublingCubeAnalysis {
		e := turned
		e.AnalysisEngine, e.CubelessNoDoubleEquity, e.CubelessDoubleEquity = "XG", nd, double
		return e
	}
	money := at(-1, -1, 0, domain.None)
	mnd := 0.6665 - 0.3335 + 0.4135 - 0.0860 + 0.0187 - 0.0055
	mnd = engine.RoundToMillipoint(mnd)
	afterTake := at(5, 7, 1, domain.White) // the doubler plays, the taker holds the cube
	afterTake.Score, afterTake.DecisionType = [2]int{7, 5}, domain.CheckerAction
	// Without gammons the equity before the double is the same at both cubes, the
	// double is not.
	eitherTake := at(5, 2, 1, domain.White)
	eitherTake.DecisionType = domain.CheckerAction
	eitherD := chances(69.5, 0, 0, 0, 0)
	end, edouble, _ := cubeless.Of(&eitherD, at(5, 2, 0, domain.None), nil)
	if atTwo, _, _ := cubeless.Of(&eitherD, eitherTake, nil); math.Abs(atTwo-end) > 0.002 {
		t.Fatalf("%v and %v tell the two cubes apart", atTwo, end)
	}
	eitherD.AnalysisEngine, eitherD.CubelessNoDoubleEquity, eitherD.CubelessDoubleEquity = "XG", engine.RoundToMillipoint(end), engine.RoundToMillipoint(end)
	individual := *score
	individual.IndividuallyImported = true
	flat := *at(2, 2, 0, domain.None)
	flat.IndividuallyImported = true
	flatD := chances(50.5, 10, 0.5, 9, 0.5)
	flatD.AnalysisEngine = "XG"
	fnd, fdouble, _ := cubeless.Of(&flatD, &flat, nil)
	flatD.CubelessNoDoubleEquity, flatD.CubelessDoubleEquity = engine.RoundToMillipoint(fnd), engine.RoundToMillipoint(2*fnd)
	if math.Abs(flatD.CubelessDoubleEquity-fdouble) < 0.001 {
		t.Fatal("the flat position proves nothing")
	}

	for name, tc := range map[string]struct {
		row        cubeless.Row
		e          domain.DoublingCubeAnalysis
		xgid       string
		nd, double float64
	}{
		"gammonNet left at zero":                    {cubeless.Row{Position: score}, entry("gammonNet v1.9.0", 0, 0), "", nd, double},
		"gammonNet under a table nothing tells":     {cubeless.Row{Position: score, TableUnknown: true}, entry("gammonNet v1.9.0", 0, 0), "", 0, 0},
		"gammonNet at money needs no table":         {cubeless.Row{Position: money, TableUnknown: true}, entry("gammonNet v1.9.0", 0, 0), "", mnd, 2 * mnd},
		"Grebe values with the built-in table":      {cubeless.Row{Position: score, TableUnknown: true}, entry("Grebe 1.2", 0, 0), "", nd, double},
		"gammonNet written right":                   {cubeless.Row{Position: score}, entry("gammonNet v1.9.0", 0.7, 1.5), "", 0.7, 1.5},
		"XG, the no-double equity copied":           {cubeless.Row{Position: score}, entry("XG", nd, nd), "", nd, double},
		"XG, twice the no-double equity":            {cubeless.Row{Position: score}, entry("XG", nd, 2*nd), "", nd, double},
		"XG's own double":                           {cubeless.Row{Position: score}, entry("XG", nd, 1.49), "", nd, 1.49},
		"XG pasted":                                 {cubeless.Row{Position: score}, entry("XG", nd, nd), "XGID=x", nd, nd},
		"XG, another score's equity":                {cubeless.Row{Position: score}, entry("XG", nd+0.05, nd+0.05), "", nd + 0.05, nd + 0.05},
		"XG, the answer to a double":                {cubeless.Row{Position: response}, answer(nd, 2*nd), "", -nd, -double},
		"XG, the answer already turned":             {cubeless.Row{Position: response}, answer(-nd, -double), "", -nd, -double},
		"XG, the play after the take":               {cubeless.Row{Position: afterTake}, entry("XG", nd, nd), "", nd, double},
		"XG, the play after the take, either cube":  {cubeless.Row{Position: eitherTake}, eitherD, "", end, edouble},
		"XG brought in alone, no text says that":    {cubeless.Row{Position: &individual}, entry("XG", nd, nd), "", nd, double},
		"XG brought in alone, a text could say it":  {cubeless.Row{Position: &flat}, flatD, "", flatD.CubelessNoDoubleEquity, flatD.CubelessDoubleEquity},
		"gnubg, the no-double equity copied":        {cubeless.Row{Position: score}, entry("GNUbg", nd, nd), "", nd, double},
		"BGBlitz's winning chances, its own table":  {cubeless.Row{Position: score}, entry("BGBlitz", 0.63, 0.63), "", 0.63, 0.63},
		"BGBlitz at money":                          {cubeless.Row{Position: money}, entry("BGBlitz", mnd, mnd), "", mnd, 2 * mnd},
		"HedgeHog left at zero":                     {cubeless.Row{Position: score}, entry("HedgeHog", 0, 0), "", nd, double},
		"XG at money, twice is the right double":    {cubeless.Row{Position: money}, entry("XG", mnd+0.004, 2*mnd+0.008), "", mnd + 0.004, 2*mnd + 0.008},
		"XG of unknown age, twice may be its own":   {cubeless.Row{Position: score, AgeUnknown: true}, entry("XG", nd, 2*nd), "", nd, 2 * nd},
		"XG of unknown age, a copy is a fault":      {cubeless.Row{Position: score, AgeUnknown: true}, entry("XG", nd, nd), "", nd, double},
		"an engine blunderDB does not know, zeroed": {cubeless.Row{Position: score}, entry("Snowie", 0, 0), "", 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			a := domain.PositionAnalysis{XGID: tc.xgid, DoublingCubeAnalysis: &tc.e, AllCubeAnalyses: []domain.DoublingCubeAnalysis{tc.e}}
			before := tc.e
			changed := cubeless.Repair(&a, tc.row)
			for _, got := range []domain.DoublingCubeAnalysis{*a.DoublingCubeAnalysis, a.AllCubeAnalyses[0]} {
				if math.Abs(got.CubelessNoDoubleEquity-tc.nd) > 0.0011 || math.Abs(got.CubelessDoubleEquity-tc.double) > 0.0021 {
					t.Errorf("%v %v, want %v %v", got.CubelessNoDoubleEquity, got.CubelessDoubleEquity, tc.nd, tc.double)
				}
				rest := got
				rest.CubelessNoDoubleEquity, rest.CubelessDoubleEquity = before.CubelessNoDoubleEquity, before.CubelessDoubleEquity
				if rest != before {
					t.Errorf("another field moved: %+v", got)
				}
				if (got != before) != changed {
					t.Errorf("changed = %v", changed)
				}
			}
			if cubeless.Repair(&a, tc.row) {
				t.Error("a second pass changed the analysis")
			}
		})
	}
}

// The sign of an equity near zero tells nothing of the side it was written for:
// source and chances may fall on either side of it. The double tells then.
func TestRepairAnswerNearZero(t *testing.T) {
	pos := at(4, 2, 1, domain.None)
	d := chances(61.76, 12, 0, 20, 0)
	d.AnalysisEngine = "XG"
	nd, double, ok := cubeless.Of(&d, pos, nil)
	if !ok || math.Abs(nd) > 0.002 || math.Abs(double) < 0.3 {
		t.Fatalf("%v %v: the answer is not near zero", nd, double)
	}
	opposite := math.Copysign(0.001, -nd)
	for _, unknown := range []bool{false, true} {
		right := d
		right.CubelessNoDoubleEquity, right.CubelessDoubleEquity = opposite, engine.RoundToMillipoint(double)
		a := domain.PositionAnalysis{DoublingCubeAnalysis: &right}
		if cubeless.Repair(&a, cubeless.Row{Position: pos, AgeUnknown: unknown}) {
			t.Errorf("right, turned into %v %v", right.CubelessNoDoubleEquity, right.CubelessDoubleEquity)
		}
		copied := d
		copied.CubelessNoDoubleEquity, copied.CubelessDoubleEquity = opposite, opposite
		a.DoublingCubeAnalysis = &copied
		if !cubeless.Repair(&a, cubeless.Row{Position: pos, AgeUnknown: unknown}) || copied.CubelessNoDoubleEquity != -opposite ||
			math.Abs(copied.CubelessDoubleEquity-double) > 0.004 {
			t.Errorf("copied, left at %v %v", copied.CubelessNoDoubleEquity, copied.CubelessDoubleEquity)
		}
	}
}

// The table of a row is the one it names; an empty name is the built-in one
// while gammonNet signs the row, or in a library without a table.
func TestTablesRow(t *testing.T) {
	pos := at(7, 5, 0, domain.None)
	with := cubeless.Tables{3: &engine.MET{}, 4: nil}
	for _, tc := range []struct {
		tables  cubeless.Tables
		met     int64
		engine  string
		table   *engine.MET
		unknown bool
	}{
		{cubeless.Tables{}, 0, "XG", nil, false},
		{with, 0, "gammonNet v1.9.0", nil, false},
		{with, 0, "XG", nil, true},
		{with, 3, "gammonNet v1.9.0", with[3], false},
		{with, 4, "gammonNet v1.9.0", nil, true},
	} {
		if r := tc.tables.Row(pos, tc.met, tc.engine); r.Table != tc.table || r.TableUnknown != tc.unknown {
			t.Errorf("table %d under %s: %+v", tc.met, tc.engine, r)
		}
	}
}

// The labels Repair looks for are those the engines sign with today.
func TestRepairKnowsTheEnginesLabels(t *testing.T) {
	for _, id := range []engine.Identity{gammonnet.Identity, analyst.GrebeIdentity} {
		a := domain.PositionAnalysis{DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: id.Version, PlayerWinChances: 60, OpponentWinChances: 40}}
		if !cubeless.Repair(&a, cubeless.Row{Position: at(7, 5, 0, domain.None)}) {
			t.Errorf("%s is not known", id.Version)
		}
	}
}

// A local verdict stands beside an imported main source; repairing both writes
// their equities and leaves which one leads.
func TestRepairKeepsTheMainSource(t *testing.T) {
	pos := at(7, 5, 0, domain.None)
	xg := chances(66.65, 41.35, 1.87, 8.60, 0.55)
	xg.AnalysisEngine, xg.AnalysisDepth, xg.CubelessNoDoubleEquity, xg.CubelessDoubleEquity = "XG", "3-ply", 0.680, 0.680
	stored := domain.PositionAnalysis{AnalysisType: "DoublingCube", AnalysisEngineVersion: "XG", DoublingCubeAnalysis: &xg}
	own := chances(66, 41, 1.8, 8.7, 0.6)
	own.AnalysisEngine, own.AnalysisDepth = gammonnet.EngineVersion, "2-ply"
	a := gammonnet.Identity.Supersede(&stored, domain.PositionAnalysis{AnalysisType: "DoublingCube", DoublingCubeAnalysis: &own})

	if !cubeless.Repair(&a, cubeless.Row{Position: pos}) {
		t.Fatal("nothing repaired")
	}
	if a.DoublingCubeAnalysis.AnalysisEngine != "XG" || a.AnalysisEngineVersion != "XG" {
		t.Errorf("main source %s", a.DoublingCubeAnalysis.AnalysisEngine)
	}
	entries := append([]domain.DoublingCubeAnalysis{*a.DoublingCubeAnalysis}, a.AllCubeAnalyses...)
	seen := map[string]bool{}
	for _, d := range entries {
		seen[d.AnalysisEngine] = true
		nd, double, _ := cubeless.Of(&d, pos, nil)
		if math.Abs(d.CubelessNoDoubleEquity-nd) > 0.001 || math.Abs(d.CubelessDoubleEquity-double) > 0.001 {
			t.Errorf("%s: %v %v, want %v %v", d.AnalysisEngine, d.CubelessNoDoubleEquity, d.CubelessDoubleEquity, nd, double)
		}
	}
	if !seen["XG"] || !seen[gammonnet.EngineVersion] {
		t.Errorf("sources %v", seen)
	}
}
