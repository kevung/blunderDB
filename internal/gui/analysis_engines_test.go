package gui

import (
	"context"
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
