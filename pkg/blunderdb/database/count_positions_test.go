package database

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestCountPositionsAfterImports(t *testing.T) {
	t.Parallel()
	xgFile := filepath.Join("testdata", "test.xg")
	sgfFile := filepath.Join("testdata", "test.sgf")
	matFile := filepath.Join("testdata", "test.mat")

	tmpDir := tempDir(t)
	dbPath := filepath.Join(tmpDir, "test.db")

	db := NewDatabase()
	if err := db.SetupDatabase(dbPath); err != nil {
		t.Fatalf("Failed to setup database: %v", err)
	}
	closeOnCleanup(t, db)

	countPositions := func() int {
		var count int
		if err := db.db.QueryRow(`SELECT COUNT(*) FROM position`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	// countSemanticDuplicates checks that no two positions share the same semantic key
	// (board, cube, score, player_on_roll, decision_type, dice)
	countSemanticDuplicates := func() int {
		rows, _ := db.db.Query(`SELECT ` + positionSelectCols + ` FROM position`)
		defer rows.Close()
		seen := make(map[string]int)
		for rows.Next() {
			var state string
			pos, _ := scanPositionRowWithState(rows, &state)
			key := fmt.Sprintf("%v|%v|%v|%d|%d|%v",
				pos.Board, pos.Cube, pos.Score,
				pos.PlayerOnRoll, pos.DecisionType, pos.Dice)
			seen[key]++
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		dupes := 0
		for _, count := range seen {
			if count > 1 {
				dupes += count - 1
			}
		}
		return dupes
	}

	// Import MAT first
	_, err := db.ImportGnuBGMatch(matFile)
	if err != nil {
		t.Fatalf("Failed to import MAT: %v", err)
	}
	countAfterMAT := countPositions()
	t.Logf("After MAT import: %d positions", countAfterMAT)

	// Import SGF (canonical dup - may add genuinely new positions but no duplicates)
	_, err = db.ImportGnuBGMatch(sgfFile)
	if err != nil {
		t.Fatalf("Failed to import SGF: %v", err)
	}
	countAfterSGF := countPositions()
	t.Logf("After SGF import: %d positions (added %d genuinely new)", countAfterSGF, countAfterSGF-countAfterMAT)

	// Import XG (canonical dup - may add genuinely new positions but no duplicates)
	_, err = db.ImportXGMatch(xgFile)
	if err != nil {
		t.Fatalf("Failed to import XG: %v", err)
	}
	countAfterXG := countPositions()
	t.Logf("After XG import: %d positions (added %d genuinely new)", countAfterXG, countAfterXG-countAfterSGF)

	// Verify no semantic duplicates exist
	dupes := countSemanticDuplicates()
	if dupes > 0 {
		t.Errorf("Found %d semantic duplicate positions (same board/cube/score/player/decision/dice)", dupes)
	}

	// Verify importing the same file again adds zero positions
	countBefore2ndSGF := countPositions()
	_, err = db.ImportGnuBGMatch(sgfFile)
	if err != nil {
		t.Fatalf("Failed to re-import SGF: %v", err)
	}
	countAfter2ndSGF := countPositions()
	if countAfter2ndSGF != countBefore2ndSGF {
		t.Errorf("Re-importing SGF should not create any positions: had %d, now %d", countBefore2ndSGF, countAfter2ndSGF)
	}

	t.Logf("Final: %d total positions, 0 semantic duplicates", countAfterXG)
}
