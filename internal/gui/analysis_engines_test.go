package gui

import (
	"context"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
)

// The live panel evaluates with a second engine, alternately with gammonNet:
// the shared evaluator is never the wrong engine's, and an engine that adds
// nothing for the panel still gives its verdict.
func TestSecondEngineInTheLivePanel(t *testing.T) {
	fake := analysttest.Register(t, &analysttest.Fake{})
	a := &App{}
	pos := racePosition(6, 19, [2]int{0, 0}, domain.White)
	for level, depth := range map[string]string{"Quick": "fake shallow", "Smart": "fake deep"} {
		s := analyst.Settings{Engine: analysttest.Name, Level: level}
		got, err := a.evaluateLive(context.Background(), pos, s)
		if err != nil {
			t.Fatal(err)
		}
		if got.Cube == nil || got.Cube.AnalysisEngine != "Fake 1" || got.Cube.AnalysisDepth != depth || got.CubeVerdict == "" {
			t.Errorf("%s: %+v", level, got)
		}
		if got.PreRoll != nil || got.Race != nil {
			t.Errorf("%s: facts nobody gave: %+v", level, got)
		}
		ours, err := a.evaluateGammonNet(pos, 2, 0, 0)
		if err != nil || ours.Cube == nil || ours.Cube.AnalysisEngine != gammonNetEngineVersion {
			t.Errorf("gammonNet after %s: %+v, %v", level, ours, err)
		}
	}
	plays, err := a.evaluatePlaysLive(context.Background(), pos, analyst.Settings{Engine: analysttest.Name, Level: "Smart"}, []string{"6/5"})
	if err != nil || !plays.Partial || len(plays.Moves) != 1 {
		t.Errorf("named plays: %+v, %v", plays, err)
	}
	fake.Refuse = true
	if got, err := a.evaluateLive(context.Background(), pos, analyst.Settings{Engine: analysttest.Name, Level: "Quick"}); err != nil || !got.Refused {
		t.Errorf("a refusal: %+v, %v", got, err)
	}
}

// The panel names its engine by the settings the frontend sends: what the
// engine lacks comes back as a reason to translate, a level too slow for a
// gesture as an error, and every level offered resolves.
func TestEngineChosenFromTheScreen(t *testing.T) {
	a := &App{}
	for _, e := range a.AnalysisEngines() {
		for _, l := range e.Levels {
			if _, err := chosenSettings(analyst.Settings{Engine: e.Name, Level: l.Name, PruneK: 12, Candidates: 5}); err != nil {
				t.Errorf("%s %s: %v", e.Name, l.Name, err)
			}
		}
	}
	grebe := analyst.Settings{Engine: "Grebe", Level: "Quick", PruneK: 12, Candidates: 5}
	pos := domain.InitializePosition()
	pos.Dice = [2]int{3, 1}
	if _, err := a.EvaluatePositionNow(pos, grebe); err == nil {
		t.Error("Grebe ran on a gesture")
	}
	now, err := a.EvaluatePositionNow(pos, analyst.Settings{Level: "0-ply", PruneK: 12, Candidates: 5})
	old, err2 := a.EvaluatePositionImmediate(pos, 12, 5)
	if err != nil || err2 != nil || !reflect.DeepEqual(now, old) {
		t.Errorf("gammonNet at 0 ply: %+v, %v; want %+v, %v", now, err, old, err2)
	}

	s, err := chosenSettings(grebe)
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.evaluateLive(context.Background(), pos, s)
	if err != nil || len(got.Moves) != 5 || got.Moves[0].AnalysisDepth != "Quick" {
		t.Errorf("Grebe: %+v, %v", got, err)
	}
	theirs := pos
	theirs.Dice, theirs.Cube = [2]int{}, domain.Cube{Owner: 1 - pos.PlayerOnRoll, Value: 1}
	if got, err := a.evaluateLive(context.Background(), theirs, s); err != nil || !got.Refused || got.RefusalReason != "noCube" {
		t.Errorf("the opponent's cube: %+v, %v", got, err)
	}
}

// A batch of an engine this build does not have ends in the batch's error.
func TestBatchOfAnUnknownEngine(t *testing.T) {
	a := &App{}
	var events []string
	hook := func(name string, _ ...any) { events = append(events, name) }
	a.emitHook.Store(&hook)
	a.StartEngineBatch(analyst.Settings{Engine: "nobody"})
	a.StartEngineStaleBatch(analyst.Settings{Engine: "Grebe", Level: "3-ply"})
	if len(events) != 2 || events[0] != "gammonnet-batch:error" || events[1] != events[0] {
		t.Errorf("events %v", events)
	}
}
