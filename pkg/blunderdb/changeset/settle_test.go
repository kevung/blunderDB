package changeset

import (
	"encoding/json"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// On a tie the digest names the winner, not what is known of its values: the
// evaluation held without a doubt stays, whichever side it is on.
func TestMergeKeepsTheUndoubtedEvaluation(t *testing.T) {
	content := func(level string) json.RawMessage {
		raw, err := json.Marshal(positionPayload{Position: domain.InitializePosition(), Analysis: &domain.PositionAnalysis{AnalysisEngineVersion: "XG",
			CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{{Move: "8/5 6/5", AnalysisEngine: "XG", AnalysisDepth: level, Equity: 0.1}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	right, doubtful := content("XG Roller+"), content("XG Roller")
	for _, pair := range [][2]json.RawMessage{{right, doubtful}, {doubtful, right}} {
		merged, err := positionCodec.merge(pair[0], pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if tieKey("update", merged) != tieKey("update", right) {
			t.Errorf("merged into %s", merged)
		}
	}
}
