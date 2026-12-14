package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// A real XG checker-play export where the top player (lowercase in the XGID,
// field 3 = -1) is on roll. XG prints each candidate's chances from the player
// on roll, and blunderDB stores them on that side: the best play keeps
// X's 46.97 % as Player, in line with its negative equity.
func TestParseCheckerText_TopPlayerOnRollKeepsPlayerSide(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "xg_checker_x_on_roll_top.txt"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParsePosition(string(raw))
	if err != nil {
		t.Fatalf("ParsePosition: %v", err)
	}
	if r.Position.PlayerOnRoll != domain.White {
		t.Fatalf("PlayerOnRoll = %d, want White (XGID field 3 = -1)", r.Position.PlayerOnRoll)
	}
	if r.Analysis.CheckerAnalysis == nil || len(r.Analysis.CheckerAnalysis.Moves) != 5 {
		t.Fatalf("checker analysis = %+v, want 5 moves", r.Analysis.CheckerAnalysis)
	}
	best := r.Analysis.CheckerAnalysis.Moves[0]
	if best.Move != "22/21 8/6" {
		t.Fatalf("best move = %q", best.Move)
	}
	want := domain.CheckerMove{PlayerWinChance: 46.97, PlayerGammonChance: 10.97, PlayerBackgammonChance: 0.22,
		OpponentWinChance: 53.03, OpponentGammonChance: 13.41, OpponentBackgammonChance: 0.36}
	got := best
	got.Index, got.AnalysisDepth, got.AnalysisEngine, got.Move, got.Equity, got.EquityError = 0, "", "", "", 0, nil
	if got != want {
		t.Errorf("chances = %+v, want %+v", got, want)
	}
}
