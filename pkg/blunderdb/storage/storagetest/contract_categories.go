package storagetest

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testStatsCategories checks the categories of a filter: the themes counted
// on its errors, the hiding of a theme below the precision threshold, the
// structures summing to the filter's PR, the positions behind a group, and the
// library reference read back from its cache.
func testStatsCategories(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	if _, err := s.Stats().DateRange(ctx, ""); errors.Is(err, storage.ErrInternal) {
		t.Skip("Stats not implemented on this backend")
	}
	rewritten := SeedCategoryDecisions(t, s)

	// Without waiting, the filter's own figures come back at once; the
	// reference either is ready or is being computed, never half there.
	req := storage.CategoryRequest{Filter: storage.StatsFilter{DecisionType: -1, PlayerName: "Alice"}}
	first, err := s.Stats().CategoryStats(ctx, "", req)
	if err != nil {
		t.Fatalf("CategoryStats: %v", err)
	}
	if first.NumDecisions != 9 {
		t.Errorf("NumDecisions without waiting = %d; want 9", first.NumDecisions)
	}
	if first.ReferencePending && (first.BaseDecisions != 0 || first.ReferenceProgress < 0 || first.ReferenceProgress >= 1) {
		t.Errorf("pending reference: BaseDecisions %d, progress %v", first.BaseDecisions, first.ReferenceProgress)
	}
	if !first.ReferencePending && first.BaseDecisions != 10 {
		t.Errorf("ready reference: BaseDecisions %d; want 10", first.BaseDecisions)
	}
	req.WaitReference = true
	res, err := s.Stats().CategoryStats(ctx, "", req)
	if err != nil {
		t.Fatalf("CategoryStats (waiting): %v", err)
	}
	if res.ReferencePending {
		t.Fatalf("waiting still left the reference pending")
	}
	if res.NumDecisions != 9 || res.BaseDecisions != 10 {
		t.Fatalf("NumDecisions %d, BaseDecisions %d; want 9, 10", res.NumDecisions, res.BaseDecisions)
	}
	group := func(key string) storage.CategoryGroup {
		for _, g := range res.Groups {
			if g.Key == key {
				return g
			}
		}
		t.Fatalf("no group %q in %+v", key, res.Groups)
		return storage.CategoryGroup{}
	}
	cube := group("theme:cube:" + storage.CubeCellOfferMissed)
	if cube.Errors != 2 || !cube.Precision.Exact || len(cube.Hidden) != 1 || cube.Hidden[0] != storage.CategoryHiddenErrors {
		t.Errorf("missed doubles: %+v; want 2 errors, exact, hidden for its errors", cube)
	}
	gammon := group("theme:checker:gammon")
	if gammon.Errors != 6 || gammon.Precision.Exact || !slices.Contains(gammon.Hidden, storage.CategoryHiddenPrecision) {
		t.Errorf("gammon: %+v; want 6 errors, measured precision, hidden for it", gammon)
	}
	if gammon.Excess == nil || gammon.BasePR == nil {
		t.Errorf("gammon has no reference: %+v", gammon)
	}
	var sum float64
	for _, g := range res.Groups {
		if g.Axis == storage.CategoryAxisStructure {
			sum += g.Contribution
		}
	}
	if math.Abs(sum-res.PR) > 1e-9 {
		t.Errorf("structures sum to %v, PR %v", sum, res.PR)
	}
	if len(res.Matches) != 1 || res.Matches[0].Decisions != 9 {
		t.Errorf("Matches %+v; want one of 9 decisions", res.Matches)
	}

	ids, err := s.Stats().CategoryPositionIDs(ctx, "", req, cube.Key, true)
	if err != nil || len(ids) != 2 {
		t.Errorf("CategoryPositionIDs(errors) = %v, %v; want 2 positions", ids, err)
	}
	all, err := s.Stats().CategoryPositionIDs(ctx, "", req, cube.Key, false)
	if err != nil || len(all) == 0 {
		t.Errorf("CategoryPositionIDs(decisions) = %v, %v", all, err)
	}

	again, err := s.Stats().CategoryStats(ctx, "", storage.CategoryRequest{Filter: req.Filter})
	if err != nil {
		t.Fatalf("CategoryStats (cached reference): %v", err)
	}
	if again.ReferencePending {
		t.Errorf("a computed reference is pending again without a write")
	}
	if again.BaseDecisions != res.BaseDecisions || again.BasePR != res.BasePR {
		t.Errorf("cached reference %d/%v, computed %d/%v", again.BaseDecisions, again.BasePR, res.BaseDecisions, res.BasePR)
	}

	// A rewrite in place keeps every id and the blunder count: the figures
	// and the reference must still follow it.
	zero, worse := 0.0, 0.090
	if err := s.Analyses().Save(ctx, "", rewritten, &domain.PositionAnalysis{
		PlayedMoves: []string{"24/14"},
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: "8/5 6/5", Equity: 0.50, EquityError: &zero, PlayerWinChance: 55, PlayerGammonChance: 20},
			{Move: "24/14", Equity: 0.50 - worse, EquityError: &worse, PlayerWinChance: 55, PlayerGammonChance: 20},
		}},
	}); err != nil {
		t.Fatalf("rewrite analysis: %v", err)
	}
	after, err := s.Stats().CategoryStats(ctx, "", req)
	if err != nil {
		t.Fatalf("CategoryStats (after rewrite): %v", err)
	}
	if after.PR <= res.PR || after.BasePR <= res.BasePR || after.BaseDecisions != res.BaseDecisions {
		t.Errorf("after an in-place rewrite: PR %v (was %v), reference %d/%v (was %d/%v); want both PRs up",
			after.PR, res.PR, after.BaseDecisions, after.BasePR, res.BaseDecisions, res.BasePR)
	}

	plan, err := s.Stats().CategoryStats(ctx, "", storage.CategoryRequest{Filter: req.Filter, GameType: "backgame", WaitReference: true})
	if err != nil {
		t.Fatalf("CategoryStats (plan): %v", err)
	}
	if plan.GameType != "backgame" || plan.NumDecisions > res.NumDecisions {
		t.Errorf("plan filter: %+v", plan)
	}
}

// SeedCategoryDecisions saves the decisions testStatsCategories counts: ten,
// nine of them Alice's, over one match. It returns the position whose
// analysis that test rewrites in place.
func SeedCategoryDecisions(t *testing.T, s storage.Storage) int64 {
	t.Helper()
	ctx := context.Background()
	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7,
		MatchDate: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)}
	matchID, err := s.Matches().Save(ctx, "", &m)
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	gameID, err := s.Matches().CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1})
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	for slot := 0; slot < 6; slot++ {
		statsCheckerDecision(t, s, gameID, slot, 1, "24/18 13/11", 0.100+0.020*float64(slot), 8)
	}
	statsCubeDecision(t, s, gameID, 6, 1, "No Double", "Double, Take", 0.40, 0.55, 1.00)
	statsCubeDecision(t, s, gameID, 7, 1, "No Double", "Double, Take", 0.40, 0.60, 1.00)
	rewritten := statsCheckerDecision(t, s, gameID, 8, 1, "24/14", 0.080, 0)
	statsCheckerDecision(t, s, gameID, 9, -1, "24/14", 0.010, 0) // Bob's
	return rewritten
}
