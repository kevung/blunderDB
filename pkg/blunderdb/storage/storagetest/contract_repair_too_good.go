package storagetest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testRepairLabelsTooGood stores an XG analysis whose too-good verdict is
// folded into "No Double", as the importer once wrote it, and requires the
// repair to file the position under its own label — once: a second pass has
// nothing left to change.
func testRepairLabelsTooGood(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ms := s.Matches()
	matchID, err := ms.Save(ctx, "", &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7,
		MatchDate: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	gameID, err := ms.CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1, Winner: 1, PointsWon: 1})
	if err != nil {
		t.Fatal(err)
	}
	pos := statsDecisionPos(t, 3)
	pos.DecisionType = domain.CubeAction
	pid, err := s.Positions().Save(ctx, "", &pos)
	if err != nil {
		t.Fatal(err)
	}
	mv := domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "cube", PositionID: pid, Player: 1, CubeAction: "No Double"}
	if _, err := ms.CreateMove(ctx, "", &mv); err != nil {
		t.Fatal(err)
	}
	a := domain.PositionAnalysis{AnalysisType: "DoublingCube", PlayedCubeActions: []string{"No Double"},
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisDepth: "4-ply", AnalysisEngine: "XG", BestCubeAction: "No Double",
			CubefulNoDoubleEquity: 1.2, CubefulDoubleTakeEquity: 1.6, CubefulDoublePassEquity: 1.0,
			CubefulDoubleTakeError: 0.4, CubefulDoublePassError: -0.2}}
	if err := s.Analyses().Save(ctx, "", pid, &a); err != nil {
		if errors.Is(err, storage.ErrInternal) {
			t.Skip("Analyses not implemented on this backend")
		}
		t.Fatal(err)
	}
	selected := func(label string) []int64 {
		t.Helper()
		ids, err := s.Stats().PositionIDsBySelection(ctx, "", storage.StatsFilter{DecisionType: -1},
			storage.SelectionSpec{Kind: "cube_action", CubeAction: label})
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	if ids := selected("No Double"); !slices.Equal(ids, []int64{pid}) {
		t.Fatalf("before repair, No Double selects %v, want [%d]", ids, pid)
	}
	if n, err := s.Analyses().RepairDenormalisedColumns(ctx, ""); err != nil || n != 1 {
		t.Fatalf("repair = %d, %v; want 1 row", n, err)
	}
	if ids := selected("Too good to double, pass"); !slices.Equal(ids, []int64{pid}) {
		t.Errorf("after repair, too good selects %v, want [%d]", ids, pid)
	}
	if ids := selected("No Double"); len(ids) != 0 {
		t.Errorf("after repair, No Double still selects %v", ids)
	}
	if n, err := s.Analyses().RepairDenormalisedColumns(ctx, ""); err != nil || n != 0 {
		t.Errorf("second repair = %d, %v; want 0", n, err)
	}
}
