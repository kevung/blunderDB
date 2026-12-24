package analyst_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/bearoffgen/bearofftest"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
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

	ev, err := smart.NewEvaluator(analyst.Budget{Cores: gammonnet.NewCores(4)})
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
		got.Cube.PlayerWinChances != want.Cube.OpponentWinChances || got.PreRoll.CubelessEquity != -want.PreRoll.CubelessEquity {
		t.Errorf("the reply %+v, the double %+v", got.Cube, want.Cube)
	}
}

// What Grebe lacks is refused by name, never answered as if it had it.
func TestGrebeRefusesWhatItLacks(t *testing.T) {
	ev := grebeEvaluator(t, analyst.Budget{})
	behind := decode(t, "-a----E-C----E---bbbbbbbB-:0:0:1:00:0:0:0:0:10")
	behind.HasBeaver = 0
	if _, err := ev.Evaluate(behind, nil, quick); err != nil {
		t.Fatal(err)
	}
	behind.HasBeaver = 1
	ahead := behind
	ahead.PlayerOnRoll = 1 - behind.PlayerOnRoll
	if _, err := ev.Evaluate(ahead, nil, quick); err != nil {
		t.Errorf("a double no one beavers: %v", err)
	}
	theirs := opening(t, "00")
	theirs.Cube = domain.Cube{Owner: 1 - theirs.PlayerOnRoll, Value: 1}
	theirs.DecisionType = domain.CheckerAction
	far := opening(t, "00")
	far.Score = [2]int{30, 30}
	for _, tc := range []struct {
		name string
		pos  domain.Position
		want analyst.Reason
	}{{"beaver", behind, analyst.ReasonBeaver}, {"their cube", theirs, analyst.ReasonNoCube}, {"30-away", far, ""}} {
		_, err := ev.Evaluate(tc.pos, nil, quick)
		if !errors.Is(err, analyst.ErrNotEvaluable) || analyst.RefusalReason(err) != tc.want {
			t.Errorf("%s: %v, reason %q, want %q", tc.name, err, analyst.RefusalReason(err), tc.want)
		}
	}

	e, _ := analyst.ByName("Grebe")
	g, _ := analyst.ByName("gammonNet")
	if err := analyst.CheckTable(e, 3); analyst.RefusalReason(err) != analyst.ReasonTable {
		t.Errorf("another match equity table: %v", err)
	}
	if analyst.CheckTable(e, 0) != nil || analyst.CheckTable(g, 3) != nil {
		t.Error("a table the engine can use is refused")
	}
}

func TestChoose(t *testing.T) {
	three, twelve := 3, 12
	for _, tc := range []struct {
		c    analyst.Choice
		want analyst.Settings
	}{
		{analyst.Choice{}, quick},
		{analyst.Choice{Engine: "gammonNet"}, analyst.AtPly(2, 12, 0)},
		{analyst.Choice{Ply: &three}, analyst.AtPly(3, 12, 0)},
		{analyst.Choice{PruneK: &twelve, Batch: true}, analyst.AtPly(2, 12, 0)},
		{analyst.Choice{Level: "0-ply"}, analyst.AtPly(0, 12, 0)},
		{analyst.Choice{Level: "4-PLY", Batch: true}, analyst.AtPly(4, 12, 0)},
		{analyst.Choice{Engine: "gammonnet", Ply: &three}, analyst.AtPly(3, 12, 0)},
		{analyst.Choice{Level: "1-ply", Batch: true}, quick},
		{analyst.Choice{Engine: "gammonNet", Level: "1-ply", Candidates: 4}, analyst.AtPly(1, 12, 4)},
		{analyst.Choice{Engine: "grebe"}, quick},
		{analyst.Choice{Engine: "Grebe", Level: "quick"}, quick},
		{analyst.Choice{Engine: "Grebe", Level: "smart"}, smart},
		{analyst.Choice{Engine: "Grebe", Ply: &three}, analyst.Settings{}},
		{analyst.Choice{Engine: "grebe", Batch: true}, smart},
		{analyst.Choice{Batch: true}, smart},
		{analyst.Choice{Engine: "Grebe", Level: "1-ply", Batch: true}, quick},
		{analyst.Choice{Engine: "Grebe", Level: "2-PLY"}, smart},
		{analyst.Choice{Engine: "Grebe", Level: "0-ply"}, analyst.Settings{}},
		{analyst.Choice{Engine: "Grebe", Level: "3-ply"}, analyst.Settings{}},
		{analyst.Choice{Engine: "Grebe", PruneK: &twelve}, analyst.Settings{}},
		{analyst.Choice{Level: "Quick"}, quick},
		{analyst.Choice{Level: "Quick", PruneK: &twelve}, analyst.Settings{}},
		{analyst.Choice{Level: "2-ply", Ply: &three}, analyst.Settings{}},
		{analyst.Choice{Level: "7-ply"}, analyst.Settings{}},
		{analyst.Choice{Level: "-2-ply"}, analyst.Settings{}},
		{analyst.Choice{Engine: "nobody"}, analyst.Settings{}},
	} {
		got, err := tc.c.Choose(2, 12)
		if got != tc.want || (err == nil) != (tc.want != analyst.Settings{}) {
			t.Errorf("%+v: %+v, %v; want %+v", tc.c, got, err, tc.want)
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
		if got := analyst.Author(a).Identity().Name; got != "gammonNet" {
			t.Errorf("%q: by %s", label, got)
		}
	}
	if got := analyst.Default().Identity().Name; got != "Grebe" {
		t.Errorf("the default engine: %s", got)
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
	cores := analyst.ProcessCores()
	for _, cancelled := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		held, err := cores.HoldBackground(ctx)
		if err != nil {
			t.Fatal(err)
		}
		lift := cores.Claim()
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
			if a := <-done; !analyst.IsCanceled(a.err) || !errors.Is(a.err, gammonnet.ErrCanceled) {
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
