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
