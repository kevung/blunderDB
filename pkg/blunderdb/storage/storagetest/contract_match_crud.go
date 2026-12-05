// Contract cases for a match header update and its moves read back in order.
// The table that runs them lives in contract.go.
package storagetest

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testMatchUpdate covers Update (with date parsing) and UpdateComment — paths
// the shared contract suite does not exercise.
func testMatchUpdate(t *testing.T, s storage.Storage) {
	ctx := context.Background()

	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob"}
	id, err := s.Matches().Save(ctx, "", &m)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	if err := s.Matches().Update(ctx, "", id, "Anna", "Ben", "2024-12-25"); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if err := s.Matches().UpdateComment(ctx, "", id, "edited"); err != nil {
		t.Fatalf("UpdateComment: %v", err)
	}

	got, err := s.Matches().Get(ctx, "", id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Player1Name != "Anna" || got.Player2Name != "Ben" {
		t.Errorf("Update players: got %q/%q", got.Player1Name, got.Player2Name)
	}
	if got.Comment != "edited" {
		t.Errorf("UpdateComment: got %q", got.Comment)
	}
	if got.MatchDate.Year() != 2024 || got.MatchDate.Month() != 12 || got.MatchDate.Day() != 25 {
		t.Errorf("Update date: got %v", got.MatchDate)
	}

	if err := s.Matches().Update(ctx, "", id, "x", "y", "not-a-date"); err == nil {
		t.Error("Update with bad date: expected error")
	}
}

// testMatchMovesByMatch checks the one-pass, game-then-move ordered stream of a
// multi-game match (single-tenant SQLite backend, Desktop path).
func testMatchMovesByMatch(t *testing.T, s storage.Storage) {
	ctx := context.Background()

	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob"}
	matchID, _ := s.Matches().Save(ctx, "", &m)
	g1 := domain.Game{MatchID: matchID, GameNumber: 1}
	g1ID, _ := s.Matches().CreateGame(ctx, "", &g1)
	g2 := domain.Game{MatchID: matchID, GameNumber: 2}
	g2ID, _ := s.Matches().CreateGame(ctx, "", &g2)

	// Insert across games and out of move order to prove the ORDER BY.
	for _, mv := range []domain.Move{
		{GameID: g2ID, MoveNumber: 1, MoveType: "checker", CheckerMove: "g2m1"},
		{GameID: g1ID, MoveNumber: 2, MoveType: "checker", CheckerMove: "g1m2"},
		{GameID: g1ID, MoveNumber: 1, MoveType: "checker", CheckerMove: "g1m1"},
	} {
		if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
			t.Fatalf("CreateMove: %v", err)
		}
	}

	var moves []domain.Move
	for mv, err := range s.Matches().MovesByMatch(ctx, "", matchID) {
		if err != nil {
			t.Fatalf("MovesByMatch: %v", err)
		}
		moves = append(moves, *mv)
	}
	if len(moves) != 3 {
		t.Fatalf("MovesByMatch count: got %d, want 3", len(moves))
	}
	want := []struct {
		game int64
		cm   string
	}{{g1ID, "g1m1"}, {g1ID, "g1m2"}, {g2ID, "g2m1"}}
	for i, w := range want {
		if moves[i].GameID != w.game || moves[i].CheckerMove != w.cm {
			t.Errorf("move %d: got game=%d cm=%q, want game=%d cm=%q",
				i, moves[i].GameID, moves[i].CheckerMove, w.game, w.cm)
		}
	}

	// Unknown match → empty stream, no error.
	n := 0
	for _, err := range s.Matches().MovesByMatch(ctx, "", 9999) {
		if err != nil {
			t.Fatalf("MovesByMatch missing: %v", err)
		}
		n++
	}
	if n != 0 {
		t.Errorf("MovesByMatch on missing match: got %d moves, want 0", n)
	}
}
