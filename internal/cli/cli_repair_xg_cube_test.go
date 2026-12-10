package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/parser"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// An XG cube decision with O on roll, as XG writes it to the clipboard.
const xgCubeOOnRoll = `XGID=-ABBBCBA------b---bbBcbbb-:0:0:-1:00:0:0:0:7:6

X:Player 1   O:Player 2
Score is X:0 O:0 7 point match
Cube: 1
O on roll, cube action

Analyzed in XG Roller++
Player Winning Chances:   69.61% (G:1.53% B:0.02%)
Opponent Winning Chances: 30.39% (G:0.41% B:0.01%)

Cubeless Equities: No Double=+0.394, Double=+0.788

Cubeful Equities:
       No double:     +0.585 (-0.092)
       Double/Take:   +0.677
       Double/Pass:   +1.000 (+0.323)

Best Cube action: Double / Take

eXtreme Gammon Version: 2.19`

// TestCLIRepairXGCubeSides runs the repair on a real paste stored as the
// parser once stored it, Player and Opponent traded: the dry run lists it and
// writes nothing, --apply swaps it back, a second pass finds nothing.
func TestCLIRepairXGCubeSides(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "repair.db")
	db := NewDatabase()
	if err := db.SetupDatabase(dbPath); err != nil {
		t.Fatalf("SetupDatabase: %v", err)
	}
	res, err := parser.ParsePosition(xgCubeOOnRoll)
	if err != nil {
		t.Fatalf("ParsePosition: %v", err)
	}
	d := res.Analysis.DoublingCubeAnalysis
	d.PlayerWinChances, d.OpponentWinChances = d.OpponentWinChances, d.PlayerWinChances
	d.PlayerGammonChances, d.OpponentGammonChances = d.OpponentGammonChances, d.PlayerGammonChances
	d.PlayerBackgammonChances, d.OpponentBackgammonChances = d.OpponentBackgammonChances, d.PlayerBackgammonChances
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
	run := func(args ...string) storage.XGCubeSidesReport {
		t.Helper()
		out := captureOut(t, cli, func() {
			if err := cli.runRepair(append([]string{"--db", dbPath, "--xg-cube-sides", "--format", "json"}, args...)); err != nil {
				t.Fatalf("runRepair: %v", err)
			}
		})
		var rep storage.XGCubeSidesReport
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
	if got := a.DoublingCubeAnalysis.PlayerWinChances; got != 69.61 {
		t.Errorf("player on roll wins %.2f%% after the repair, want 69.61%%", got)
	}
	if rep := run("--apply"); len(rep.Candidates) != 0 || rep.Swapped != 0 || rep.Healthy != 1 {
		t.Fatalf("second pass = %+v; want nothing to swap, one sound paste", rep)
	}

	text := captureOut(t, cli, func() {
		if err := cli.runRepair([]string{"--db", dbPath, "--xg-cube-sides"}); err != nil {
			t.Fatalf("runRepair (text): %v", err)
		}
	})
	if !strings.Contains(text, "Nothing to swap.") {
		t.Errorf("text report = %q", text)
	}
}
