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

	// A cube beyond 64 is valued like any other, dice or not.
	for _, p := range []domain.Position{pos, bare} {
		p.Cube = domain.Cube{Owner: p.PlayerOnRoll, Value: 7}
		if got, err := a.evaluateLive(context.Background(), p, s); err != nil || got.Refused || got.PreRoll == nil {
			t.Errorf("a cube at 128: %+v, %v", got, err)
		}
	}
	decided := bare
	decided.Score = [2]int{1, 60}
	if got, err := a.evaluateLive(context.Background(), decided, s); err != nil || !got.Refused || got.RefusalReason != "range" {
		t.Errorf("a match all but decided: %+v, %v", got, err)
	}
	if _, err := chosenSettings(analyst.Settings{Engine: "gammonNet", Level: "2-ply"}, true); err == nil {
		t.Error("a retired engine was chosen")
	}
}

// A refined evaluation answers at once, under its level and as provisional, then
// at the level asked; the position left, or the slot taken, ends it.
func TestRefinedEvaluation(t *testing.T) {
	a := &App{}
	pos := domain.InitializePosition()
	pos.Dice = [2]int{4, 1}
	s := analyst.Settings{Engine: "Grebe", Level: "Smart", Candidates: 4}
	ctx, end := a.beginEvaluationAtRest()
	var got []GammonNetEvalResult
	if err := a.refineLive(ctx, pos, s, func(r GammonNetEvalResult) { got = append(got, r) }); err != nil {
		t.Fatal(err)
	}
	if end() {
		t.Error("cancelled")
	}
	if len(got) != 2 || !got[0].Provisional || got[0].Level != "0-ply (Instant)" || got[1].Provisional || got[1].Level != "2-ply (Smart)" {
		t.Fatalf("%+v", got)
	}
	for _, r := range got {
		if len(r.Moves) != 4 || r.PreRoll == nil {
			t.Errorf("%s: %d plays, facts %v", r.Level, len(r.Moves), r.PreRoll)
		}
	}
	direct, err := a.evaluateLive(context.Background(), pos, s)
	if err != nil || direct.Moves[0].Equity != got[1].Moves[0].Equity || *direct.PreRoll != *got[1].PreRoll {
		t.Errorf("the last answer is not the level's own: %+v, %+v, %v", got[1], direct, err)
	}

	ctx, end = a.beginEvaluationAtRest()
	defer end()
	got = nil
	err = a.refineLive(ctx, pos, s, func(r GammonNetEvalResult) { got = append(got, r); a.CancelEvaluationAtRest() })
	if !analyst.IsCanceled(err) || len(got) != 1 {
		t.Errorf("the position left after the first answer: %v, %d answers", err, len(got))
	}
}

// The search at rest runs at the depth asked, on gammonNet: the detail of a map
// cell waits for its "done". A retired engine sent as a choice ends in an error.
func TestEvaluationAtRestAnswers(t *testing.T) {
	a := &App{}
	type event struct {
		name    string
		payload any
	}
	events := make(chan event, 4)
	hook := func(name string, payload ...any) { events <- event{name, payload[0]} }
	a.emitHook.Store(&hook)
	pos := domain.InitializePosition()
	pos.Dice, pos.Score = [2]int{3, 1}, [2]int{3, 5}

	if now, err := a.EvaluateInstantly(pos, 3); err != nil || len(now.Moves) != 3 || now.Moves[0].AnalysisDepth != "Instant" {
		t.Errorf("instantly: %+v, %v", now, err)
	}
	a.StartEngineEvaluation(pos, analyst.Settings{Engine: "Grebe", Level: "Quick", Candidates: 3}, 7)
	e := <-events
	got, ok := e.payload.(GammonNetEvalResult)
	if e.name != "gammonnet-eval:done" || !ok || got.Tag != 7 || len(got.Moves) != 3 || got.Moves[0].AnalysisDepth != "Quick" || got.Moves[0].AnalysisEngine != analyst.GrebeIdentity.Version {
		t.Errorf("%s: %+v", e.name, e.payload)
	}
	a.StartEngineEvaluation(pos, analyst.Settings{Engine: "gammonNet", Level: "1-ply"}, 8)
	if e := <-events; e.name != "gammonnet-eval:error" || e.payload.(map[string]any)["tag"] != 8 {
		t.Errorf("%s: %+v", e.name, e.payload)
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
