package gui

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// The targeted re-run answers only the plays asked for, marked partial, so the
// panel replaces those rows and keeps the rest of its ranking.
func TestEvaluatePlaysAnswersOnlyThePlaysAsked(t *testing.T) {
	pos := racePosition(6, 19, [2]int{2, 1}, domain.White)
	a := &App{}
	full, err := a.EvaluateInstantly(pos, 0)
	if err != nil || len(full.Moves) < 2 {
		t.Fatalf("full evaluation: %v, %d moves", err, len(full.Moves))
	}
	asked := full.Moves[len(full.Moves)-1].Move
	got, err := a.evaluatePlaysLive(context.Background(), pos, analyst.Settings{Engine: "Grebe", Level: "Quick"}, []string{asked})
	if err != nil {
		t.Fatalf("evaluatePlaysLive: %v", err)
	}
	if !got.Partial || len(got.Moves) != 1 || got.Moves[0].Move != asked || got.Moves[0].AnalysisDepth != "Quick" {
		t.Fatalf("got %+v", got)
	}
}
