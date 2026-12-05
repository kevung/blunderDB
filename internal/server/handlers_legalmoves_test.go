package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// TestPositionsLegalMoves holds the route's wiring; the plays themselves are
// domain.LegalMoves' concern (domain/moves_test.go).
func TestPositionsLegalMoves(t *testing.T) {
	ts := newTestServer(t)
	pos := domain.InitializePosition()
	pos.Dice = [2]int{3, 1}
	resp := post(t, ts, "/v1/positions.legalMoves", map[string]any{"position": pos})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legalMoves: status %d", resp.StatusCode)
	}
	var plays []domain.LegalPlay
	if err := json.NewDecoder(resp.Body).Decode(&plays); err != nil || len(plays) == 0 {
		t.Fatalf("opening 3-1: %d plays (%v), want some", len(plays), err)
	}

	bad := post(t, ts, "/v1/positions.legalMoves", struct{}{})
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing position: got %d, want 400", bad.StatusCode)
	}
}
