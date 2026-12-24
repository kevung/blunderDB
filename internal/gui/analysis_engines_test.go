package gui

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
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
			if _, err := chosenSettings(analyst.Settings{Engine: e.Name, Level: l.Name, PruneK: 12, Candidates: 5}, false); err != nil {
				t.Errorf("%s %s: %v", e.Name, l.Name, err)
			}
		}
	}
	grebe := analyst.Settings{Engine: "Grebe", Level: "Quick", PruneK: 12, Candidates: 5}
	pos := domain.InitializePosition()
	pos.Dice = [2]int{3, 1}
	// The first decision of a long bear-off takes seconds: never on a gesture.
	for _, e := range a.AnalysisEngines() {
		for _, l := range e.Levels {
			if e.Name == "Grebe" && l.Instant {
				t.Errorf("Grebe %s is offered as instant", l.Name)
			}
		}
	}

	s, err := chosenSettings(grebe, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.evaluateLive(context.Background(), pos, s)
	if err != nil || len(got.Moves) != 5 || got.Moves[0].AnalysisDepth != "Quick" {
		t.Errorf("Grebe: %+v, %v", got, err)
	}
	// The line before the roll is Grebe's too, the same it gives without dice.
	bare := pos
	bare.Dice = [2]int{}
	if before, err := a.evaluateLive(context.Background(), bare, s); err != nil || got.PreRoll == nil || before.PreRoll == nil || *got.PreRoll != *before.PreRoll {
		t.Errorf("before the roll: %+v, %+v, %v", got.PreRoll, before.PreRoll, err)
	}
	theirs := pos
	theirs.Dice, theirs.Cube = [2]int{}, domain.Cube{Owner: 1 - pos.PlayerOnRoll, Value: 1}
	if got, err := a.evaluateLive(context.Background(), theirs, s); err != nil || got.Refused || got.PreRoll == nil || got.Cube == nil || got.CubeVerdict != race.VerdictNoDouble {
		t.Errorf("the opponent's cube: %+v, %v", got, err)
	}

	// Chosen, Grebe refuses a cube beyond 64; the default engine leaves it to
	// gammonNet, dice or not, and says so by the label.
	for _, p := range []domain.Position{pos, bare} {
		p.Cube = domain.Cube{Owner: p.PlayerOnRoll, Value: 7}
		if got, err := a.evaluateLive(context.Background(), p, s); err != nil || !got.Refused || got.RefusalReason != "range" {
			t.Errorf("a cube at 128: %+v, %v", got, err)
		}
		unchosen, err := chosenSettings(analyst.Settings{Engine: "Grebe", Level: "Quick", Candidates: 5, Unchosen: true}, false)
		if err != nil {
			t.Fatal(err)
		}
		got, err := a.evaluateLive(context.Background(), p, unchosen)
		label := ""
		if got.Cube != nil {
			label = got.Cube.AnalysisEngine
		} else if len(got.Moves) > 0 {
			label = got.Moves[0].AnalysisEngine
		}
		if err != nil || got.Refused || got.PreRoll == nil || label != gammonNetEngineVersion {
			t.Errorf("a cube at 128, no engine chosen: %+v, %v", got, err)
		}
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
