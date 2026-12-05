package gui

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// ADR-0012: the race panel's third regime. racePosition(24, 1, ...) puts 15
// checkers a side on each colour's ace point: all home, far outside TS-06-06,
// so always "evaluated".

// Race ignores the dice, so it is populated alongside Moves too.
func TestEvaluateGammonNetRacePopulatedAlongsideMoves(t *testing.T) {
	pos := racePosition(24, 1, [2]int{6, 5}, domain.White)

	result, err := (&App{}).evaluateGammonNet(pos, 0, 0, 0)
	if err != nil {
		t.Fatalf("evaluateGammonNet: %v", err)
	}
	if len(result.Moves) == 0 {
		t.Fatal("expected candidate moves for a position with dice set")
	}
	if result.Race == nil {
		t.Fatal("expected the race evaluation alongside the candidate moves — dice on the board are ignored for the race question")
	}
	if result.Race.Regime != race.RegimeEvaluated {
		t.Errorf("Regime = %q, want %q", result.Race.Regime, race.RegimeEvaluated)
	}
}
