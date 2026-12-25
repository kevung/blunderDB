package analyst_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

func opening(t *testing.T, dice string) domain.Position {
	t.Helper()
	pos, err := domain.DecodeXGID("XGID=-b----E-C---eE---c-e----B-:0:0:1:" + dice + ":0:0:0:0:10")
	if err != nil {
		t.Fatal(err)
	}
	return pos
}

// The seam adds nothing to gammonNet's answer, whichever level the evaluator
// was built at, and says its refusals and interruptions in the seam's terms.
func TestGammonNetAnswersAsItself(t *testing.T) {
	ev, err := analyst.AtPly(0, 0, 3).NewEvaluator(analyst.Budget{})
	if err != nil {
		t.Fatal(err)
	}
	for _, ply := range []int{0, 1} {
		s := analyst.AtPly(ply, 0, 3)
		for _, dice := range []string{"31", "00"} {
			pos := opening(t, dice)
			want, err := gammonnet.EvaluatePosition(pos, ply, 0, 3)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ev.Evaluate(pos, nil, s)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Moves, want.Moves) || !reflect.DeepEqual(got.Cube, want.Cube) {
				t.Errorf("%s, dice %s: the seam's verdict is not gammonNet's", s.Level, dice)
			}
		}
	}

	beyond := opening(t, "00")
	beyond.Score = [2]int{65, 65}
	_, err = ev.Evaluate(beyond, nil, analyst.AtPly(0, 0, 0))
	if !errors.Is(err, analyst.ErrNotEvaluable) || !errors.Is(err, board.ErrNotEvaluable) {
		t.Errorf("a score beyond the table: %v, want a refusal", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	release := ev.Bind(ctx)
	_, err = ev.Evaluate(opening(t, "00"), nil, analyst.AtPly(2, 0, 0))
	release()
	if !analyst.IsCanceled(err) {
		t.Errorf("a cancelled search: %v", err)
	}
}

// A clamped depth is stored under the depth that ran: compared with the depth
// asked for, the row would be stale forever.
func TestGammonNetLevelIsTheDepthThatRuns(t *testing.T) {
	for name, want := range map[string]string{"2-ply": "2-ply", "9-ply": "4-ply", "-1-ply": "0-ply"} {
		if _, l, err := (analyst.Settings{Engine: "gammonNet", Level: name}).Resolve(); err != nil || l.Depth != want {
			t.Errorf("%s: %+v, %v; want depth %s", name, l, err, want)
		}
	}
	if _, _, err := (analyst.Settings{Engine: "gammonNet", Level: "Quick"}).Resolve(); err == nil {
		t.Error("gammonNet took another engine's level")
	}
	if _, _, err := (analyst.Settings{Engine: "nobody", Level: "2-ply"}).Resolve(); err == nil {
		t.Error("an unknown engine fell back on another one")
	}
}

// Each engine's verdict replaces its own entries and leaves the other's.
func TestSupersedeIsPerEngine(t *testing.T) {
	fake := analysttest.Register(t, &analysttest.Fake{}).Identity().Version
	cube := func(label, depth string, nd float64) domain.PositionAnalysis {
		return domain.PositionAnalysis{AnalysisType: "DoublingCube", DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{
			AnalysisEngine: label, AnalysisDepth: depth, CubefulNoDoubleEquity: nd, BestCubeAction: "No Double"}}
	}
	both := func(a domain.PositionAnalysis) map[string]float64 {
		out := map[string]float64{a.DoublingCubeAnalysis.AnalysisEngine: a.DoublingCubeAnalysis.CubefulNoDoubleEquity}
		for _, c := range a.AllCubeAnalyses {
			out[c.AnalysisEngine] = c.CubefulNoDoubleEquity
		}
		return out
	}

	row := cube(gammonnet.EngineVersion, "2-ply", 0.1)
	row = analyst.Supersede(&row, cube(fake, "Quick", 0.2))
	if got, want := both(row), map[string]float64{gammonnet.EngineVersion: 0.1, fake: 0.2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the second engine beside the first: %v, want %v", got, want)
	}
	row = analyst.Supersede(&row, cube(fake, "Smart", 0.3))
	if got, want := both(row), map[string]float64{gammonnet.EngineVersion: 0.1, fake: 0.3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the second engine again: %v, want %v", got, want)
	}
	row = analyst.Supersede(&row, cube(gammonnet.EngineVersion, "3-ply", 0.4))
	if got, want := both(row), map[string]float64{gammonnet.EngineVersion: 0.4, fake: 0.3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the first engine again: %v, want %v", got, want)
	}
}

// An analysis the user starts again takes the first place from gammonNet, whose
// entry stays beside it, and from no one else; any other verdict stands beside.
func TestRelaunchTakesTheRetiredEnginesPlace(t *testing.T) {
	grebe := analyst.GrebeIdentity.Version
	cube := func(label string, nd float64) domain.PositionAnalysis {
		return domain.PositionAnalysis{AnalysisType: "DoublingCube", AnalysisEngineVersion: label, DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{
			AnalysisEngine: label, AnalysisDepth: "2-ply", CubefulNoDoubleEquity: nd, BestCubeAction: "No Double"}}
	}
	plays := func(label string, equity float64) domain.PositionAnalysis {
		return domain.PositionAnalysis{AnalysisType: "CheckerMove", AnalysisEngineVersion: label, CheckerAnalysis: &domain.CheckerAnalysis{
			Moves: []domain.CheckerMove{{Move: "6/5", Equity: equity, AnalysisEngine: label, AnalysisDepth: "2-ply"}}}}
	}
	main := func(a domain.PositionAnalysis) string {
		if a.CheckerAnalysis != nil {
			if got := engine.CheckerSources(&a)[0].AnalysisEngine; got != a.CheckerAnalysis.Moves[0].AnalysisEngine {
				t.Errorf("the plays shown are %s's, the first source %s's", a.CheckerAnalysis.Moves[0].AnalysisEngine, got)
			}
			return a.CheckerAnalysis.Moves[0].AnalysisEngine
		}
		return a.DoublingCubeAnalysis.AnalysisEngine
	}
	for _, kind := range []func(string, float64) domain.PositionAnalysis{cube, plays} {
		for _, tc := range []struct {
			held             string
			relaunched, kept string
		}{
			{gammonnet.EngineVersion, grebe, gammonnet.EngineVersion},
			{"gammonNet v1.2.1", grebe, "gammonNet v1.2.1"},
			{"XG", "XG", "XG"},
			{"BGBlitz", "BGBlitz", "BGBlitz"},
		} {
			held := kind(tc.held, 0.1)
			saved := analyst.Supersede(&held, kind(grebe, 0.2))
			if got := main(saved); got != tc.kept {
				t.Errorf("a verdict beside %s: %s leads", tc.held, got)
			}
			for from, row := range map[string]*domain.PositionAnalysis{"alone": &held, "with a verdict beside": &saved} {
				again := analyst.Relaunch(row, kind(grebe, 0.3))
				if got := main(again); got != tc.relaunched {
					t.Errorf("relaunched on %s %s: %s leads, want %s", tc.held, from, got, tc.relaunched)
				}
				if len(again.AllCubeAnalyses)+len(again.AllCheckerAnalyses) != 2 || !holds(&again, tc.held) {
					t.Errorf("relaunched on %s %s: %+v", tc.held, from, again)
				}
				// A second run finds nothing to put first, and changes nothing.
				if analyst.Default().Identity().BesideRetired(&again) {
					t.Errorf("relaunched on %s %s: still beside a retired engine", tc.held, from)
				}
				if twice := analyst.Relaunch(&again, kind(grebe, 0.3)); !reflect.DeepEqual(twice, again) {
					t.Errorf("relaunched twice on %s: %+v, once %+v", tc.held, twice, again)
				}
			}
			if got, want := analyst.Default().Identity().BesideRetired(&saved), engine.IsRetired(tc.held); got != want {
				t.Errorf("a verdict beside %s: waiting for a relaunch %v, want %v", tc.held, got, want)
			}
		}
	}
}

func holds(a *domain.PositionAnalysis, label string) bool {
	for _, s := range a.AllCheckerAnalyses {
		if s.AnalysisEngine == label {
			return true
		}
	}
	for _, c := range a.AllCubeAnalyses {
		if c.AnalysisEngine == label {
			return true
		}
	}
	return false
}

// A progressive evaluation answers level by level, says which answer is
// provisional, and falls silent as soon as its position is left.
func TestRefine(t *testing.T) {
	pos := opening(t, "41")
	want := analyst.Settings{Engine: "Grebe", Level: "Smart", Candidates: 3}
	levels := analyst.Progression(want)
	var steps []analyst.Step
	keep := func(s analyst.Step) error { steps = append(steps, s); return nil }
	if err := analyst.Refine(t.Context(), pos, levels, keep); err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || !steps[0].Provisional || !steps[0].Level.Instant || steps[1].Provisional || steps[1].Settings != want {
		t.Fatalf("steps %+v", steps)
	}
	for _, s := range steps {
		if len(s.Verdict.Moves) != 3 || s.Verdict.Moves[0].AnalysisDepth != s.Level.Depth {
			t.Errorf("%s: %+v", s.Level.Name, s.Verdict.Moves)
		}
	}

	// The position changes while the first answer is shown.
	ctx, cancel := context.WithCancel(t.Context())
	steps = nil
	err := analyst.Refine(ctx, pos, levels, func(s analyst.Step) error { cancel(); return keep(s) })
	if !analyst.IsCanceled(err) || len(steps) != 1 {
		t.Errorf("left after one step: %v, %d answers", err, len(steps))
	}

	// It changes during a search, which ends without its answer.
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	fake := analysttest.Register(t, &analysttest.Fake{OnSearch: cancel}).Identity().Name
	steps = nil
	err = analyst.Refine(ctx, pos, []analyst.Settings{{Engine: fake, Level: "Smart"}}, keep)
	if !analyst.IsCanceled(err) || len(steps) != 0 {
		t.Errorf("left during a search: %v, %d answers", err, len(steps))
	}

	decided := opening(t, "00")
	decided.Score = [2]int{1, 60}
	if err := analyst.Refine(t.Context(), decided, levels, keep); !errors.Is(err, analyst.ErrNotEvaluable) || len(steps) != 0 {
		t.Errorf("a refused position: %v, %d answers", err, len(steps))
	}
}

// A play that was made keeps its equity and error past the candidate count and
// past the engine's own filter, whatever notation the match recorded it in; the
// rest of the list is the engine's.
func TestAnalyzeKeepsThePlaysMade(t *testing.T) {
	pos := opening(t, "41")
	for _, s := range []analyst.Settings{analyst.AtPly(1, 0, 3), {Engine: "Grebe", Level: "Quick", Candidates: 3}} {
		ev, err := s.NewEvaluator(analyst.Budget{})
		if err != nil {
			t.Fatal(err)
		}
		bare, err := analyst.Analyze(ev, pos, nil, s)
		if err != nil {
			t.Fatal(err)
		}
		want := bare.CheckerAnalysis.Moves
		// Twice the same bad play, as two matches may write it.
		got, err := analyst.Analyze(ev, pos, nil, s, "6/2 6/5", "6/5 6/2", "", "Cannot Move", want[1].Move)
		if err != nil {
			t.Fatal(err)
		}
		moves := got.CheckerAnalysis.Moves
		if len(want) != 3 || len(moves) != 4 {
			t.Fatalf("%s: %d candidates, then %d with a bad play made", s.Engine, len(want), len(moves))
		}
		for i := range want {
			if moves[i].Move != want[i].Move || moves[i].Equity != want[i].Equity {
				t.Errorf("%s: play %d is %+v, want %+v", s.Engine, i, moves[i], want[i])
			}
		}
		m := engine.PlayedCandidate(&pos, moves, "6/2 6/5")
		if m == nil || m.Index != 3 || m.EquityError == nil || *m.EquityError != moves[0].Equity-m.Equity || *m.EquityError < 0.1 {
			t.Errorf("%s: the play made is %+v", s.Engine, m)
		}
	}
}
