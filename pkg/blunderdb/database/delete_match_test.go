package database

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// assertTableCount checks that the number of rows in the table matches expected.
func assertTableCount(t *testing.T, rawDB *sql.DB, table string, expected int) {
	t.Helper()
	actual := countRows(t, rawDB, table)
	if actual != expected {
		t.Errorf("table %s: expected %d rows, got %d", table, expected, actual)
	}
}

// countRows is already defined in export_test.go (same package)
// assertTableCount uses countRows + fmt from this file's imports

// TestDeleteMatchKeepsFlaggedPosition wires Database.DeleteMatch to the
// shared retention rule: a position flagged for study (ADR-0006) survives,
// the one only the match held is purged. Every holder of the rule is covered
// on the three backends by storagetest's testMatchDeleteCascadeRetention; this
// test only guards the GUI and CLI path that reaches it through Database.
func TestDeleteMatchKeepsFlaggedPosition(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db := NewDatabase()
	if err := db.SetupDatabase(filepath.Join(dir, "keep-flagged.db")); err != nil {
		t.Fatalf("SetupDatabase: %v", err)
	}
	defer func() { _ = db.Close() }()

	matchOnly := InitializePosition()
	matchOnly.Dice = [2]int{6, 5}
	matchOnlyID, err := db.SavePosition(&matchOnly)
	if err != nil {
		t.Fatalf("SavePosition: %v", err)
	}

	flagged := InitializePosition()
	flagged.Dice = [2]int{3, 1}
	flagged.Flagged = true
	flaggedID, err := db.SavePosition(&flagged)
	if err != nil {
		t.Fatalf("SavePosition (flagged): %v", err)
	}

	matchRes, err := db.db.Exec(`INSERT INTO match (player1_name, player2_name, match_length, match_date, import_date, game_count, match_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, "Alice", "Bob", 7, time.Now(), time.Now(), 1, "hash-keep-flagged-test")
	if err != nil {
		t.Fatalf("insert match: %v", err)
	}
	matchID, _ := matchRes.LastInsertId()
	gameRes, err := db.db.Exec(`INSERT INTO game (match_id, game_number, initial_score_1, initial_score_2, winner, points_won, move_count)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, matchID, 1, 0, 0, 1, 1, 2)
	if err != nil {
		t.Fatalf("insert game: %v", err)
	}
	gameID, _ := gameRes.LastInsertId()
	for i, pid := range []int64{matchOnlyID, flaggedID} {
		if _, err := db.db.Exec(`INSERT INTO move (game_id, move_number, move_type, position_id, player, dice_1, dice_2)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, gameID, i+1, "checker", pid, 0, 3, 1); err != nil {
			t.Fatalf("insert move %d: %v", i, err)
		}
	}

	if err := db.DeleteMatch(matchID); err != nil {
		t.Fatalf("DeleteMatch: %v", err)
	}

	var stillThere int
	if err := db.db.QueryRow(`SELECT COUNT(*) FROM position WHERE id = ?`, flaggedID).Scan(&stillThere); err != nil {
		t.Fatalf("count flagged position: %v", err)
	}
	if stillThere != 1 {
		t.Error("deleting the match destroyed a position flagged for study (ADR-0006)")
	}

	if err := db.db.QueryRow(`SELECT COUNT(*) FROM position WHERE id = ?`, matchOnlyID).Scan(&stillThere); err != nil {
		t.Fatalf("count match-only position: %v", err)
	}
	if stillThere != 0 {
		t.Error("a position only the match held survived its deletion; the orphan purge is not running")
	}
}
