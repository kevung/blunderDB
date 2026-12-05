package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// TestPositionsEPC holds what the route adds to engine.ComputeEPC: a side not
// all home answers a nil EPC and no race zone (verdicts are never estimated,
// ADR-0009), and a body without a position is a 400.
func TestPositionsEPC(t *testing.T) {
	ts := newTestServer(t)
	var pos domain.Position
	for point, n := range map[int]int{1: 3, 2: 3, 3: 3, 4: 2, 5: 2, 6: 2} {
		pos.Board.Points[point] = domain.Point{Color: domain.Black, Checkers: n}
	}
	pos.Board.Points[24] = domain.Point{Color: domain.White, Checkers: 14}
	pos.Board.Points[13] = domain.Point{Color: domain.White, Checkers: 1}

	resp := post(t, ts, "/v1/positions.epc", map[string]any{"position": pos})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("epc: status %d", resp.StatusCode)
	}
	var got race.Result
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Bottom.EPC == nil {
		t.Fatal("bottom is all home: EPC should be computed")
	}
	if got.Top.AllInHome || got.Top.EPC != nil || got.Race != nil {
		t.Fatalf("top has a straggler: allHome=%v epc=%v race=%+v, want none", got.Top.AllInHome, got.Top.EPC, got.Race)
	}

	bad := post(t, ts, "/v1/positions.epc", struct{}{})
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing position: got %d, want 400", bad.StatusCode)
	}
}
