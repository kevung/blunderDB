package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/parser"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// TestCLIRepairXGCheckerSides runs the repair on a real XG checker paste with
// the top player on roll, stored as the parser once stored it, Player and
// Opponent traded: the dry run lists it and writes nothing, --apply swaps it
// back, a second pass finds nothing.
func TestCLIRepairXGCheckerSides(t *testing.T) {
	text, err := os.ReadFile("pkg/blunderdb/parser/testdata/xg_checker_x_on_roll_top.txt")
	if err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(t.TempDir(), "repair.db")
	db := NewDatabase()
	if err := db.SetupDatabase(dbPath); err != nil {
		t.Fatalf("SetupDatabase: %v", err)
	}
	res, err := parser.ParsePosition(string(text))
	if err != nil {
		t.Fatalf("ParsePosition: %v", err)
	}
	for i := range res.Analysis.CheckerAnalysis.Moves {
		m := &res.Analysis.CheckerAnalysis.Moves[i]
		m.PlayerWinChance, m.OpponentWinChance = m.OpponentWinChance, m.PlayerWinChance
		m.PlayerGammonChance, m.OpponentGammonChance = m.OpponentGammonChance, m.PlayerGammonChance
		m.PlayerBackgammonChance, m.OpponentBackgammonChance = m.OpponentBackgammonChance, m.PlayerBackgammonChance
	}
	id, err := db.SavePosition(&res.Position)
	if err != nil {
		t.Fatalf("SavePosition: %v", err)
	}
	if err := db.SaveAnalysis(id, *res.Analysis); err != nil {
		t.Fatalf("SaveAnalysis: %v", err)
	}
	db.Close()

	cli := NewCLI()
	t.Cleanup(func() {
		if cli.db != nil {
			cli.db.Close()
		}
	})
	run := func(args ...string) storage.XGCheckerSidesReport {
		t.Helper()
		out := captureOut(t, cli, func() {
			if err := cli.runRepair(append([]string{"--db", dbPath, "--xg-checker-sides", "--format", "json"}, args...)); err != nil {
				t.Fatalf("runRepair: %v", err)
			}
		})
		var rep storage.XGCheckerSidesReport
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("not the JSON report: %v\n%s", err, out)
		}
		return rep
	}

	if rep := run(); len(rep.Candidates) != 1 || rep.Candidates[0].PositionID != id || rep.Swapped != 0 {
		t.Fatalf("dry run = %+v; want position %d listed, nothing swapped", rep, id)
	}
	if rep := run("--apply"); rep.Swapped != 1 {
		t.Fatalf("apply = %+v; want 1 swapped", rep)
	}
	a, err := cli.db.LoadAnalysis(id)
	if err != nil {
		t.Fatalf("LoadAnalysis: %v", err)
	}
	if m := a.CheckerAnalysis.Moves[0]; m.PlayerWinChance != 46.97 || m.OpponentGammonChance != 13.41 {
		t.Errorf("best move after the repair: player %.2f%%, opponent gammons %.2f%%; want 46.97%% and 13.41%%",
			m.PlayerWinChance, m.OpponentGammonChance)
	}
	if rep := run("--apply"); len(rep.Candidates) != 0 || rep.Swapped != 0 || rep.Healthy != 1 {
		t.Fatalf("second pass = %+v; want nothing to swap, one sound paste", rep)
	}

	out := captureOut(t, cli, func() {
		if err := cli.runRepair([]string{"--db", dbPath, "--xg-checker-sides"}); err != nil {
			t.Fatalf("runRepair (text): %v", err)
		}
	})
	if !strings.Contains(out, "Nothing to swap.") {
		t.Errorf("text report = %q", out)
	}
	if err := cli.runRepair([]string{"--db", dbPath, "--xg-checker-sides", "--xg-cube-sides"}); err == nil {
		t.Error("both repairs at once: want an error")
	}
}
