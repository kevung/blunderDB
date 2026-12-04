package storagetest

import (
	"context"
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testStatsCategoriesState checks that the categories, and the library
// reference they are compared to, follow everything they are read from
// without a write to the analysed rows: the Error threshold, the current
// match equity table, a match's tournament. It also checks that a
// transaction leaves no reference computing behind it.
func testStatsCategoriesState(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	if _, err := s.Stats().DateRange(ctx, ""); errors.Is(err, storage.ErrInternal) {
		t.Skip("Stats not implemented on this backend")
	}
	rewritten := SeedCategoryDecisions(t, s)
	alice := storage.StatsFilter{DecisionType: -1, PlayerName: "Alice"}
	stats := func(what string, filter storage.StatsFilter) *storage.CategoryStats {
		t.Helper()
		res, err := s.Stats().CategoryStats(ctx, "", storage.CategoryRequest{Filter: filter, WaitReference: true})
		if err != nil {
			t.Fatalf("CategoryStats (%s): %v", what, err)
		}
		return res
	}

	t.Run("ErrorThreshold", func(t *testing.T) {
		before := stats("default threshold", alice)
		settings, err := s.LibrarySettings().Load(ctx, "")
		if err != nil {
			t.Fatalf("Load settings: %v", err)
		}
		was := settings.ErrorThresholdMP
		raised := min(settings.BlunderThresholdMP, was+30)
		settings.ErrorThresholdMP = raised
		if err := s.LibrarySettings().Save(ctx, "", settings); err != nil {
			t.Fatalf("Save settings: %v", err)
		}
		defer func() {
			settings.ErrorThresholdMP = was
			_ = s.LibrarySettings().Save(ctx, "", settings)
		}()
		after := stats("raised threshold", alice)
		if before.ThresholdMP != was || after.ThresholdMP != raised {
			t.Errorf("ThresholdMP %d then %d; want %d then %d", before.ThresholdMP, after.ThresholdMP, was, raised)
		}
	})

	t.Run("CurrentMET", func(t *testing.T) {
		before := stats("built-in table", alice)
		if before.NumDecisions == 0 || before.BaseDecisions == 0 {
			t.Fatalf("no decision under the built-in table: %d/%d", before.NumDecisions, before.BaseDecisions)
		}
		metID, err := s.MatchEquityTables().Save(ctx, "", ValidMET("Other", 5))
		if err != nil {
			t.Fatalf("Save MET: %v", err)
		}
		if err := s.MatchEquityTables().SetCurrent(ctx, "", metID); err != nil {
			t.Fatalf("SetCurrent: %v", err)
		}
		defer func() { _ = s.MatchEquityTables().SetCurrent(ctx, "", 0) }()
		// Every analysis was valued with the built-in table: under another
		// one, no match-play decision is comparable any more.
		after := stats("imported table", alice)
		if after.NumDecisions != 0 || after.BaseDecisions != 0 {
			t.Errorf("under another table: NumDecisions %d, BaseDecisions %d; want 0, 0", after.NumDecisions, after.BaseDecisions)
		}
	})

	t.Run("MatchTournament", func(t *testing.T) {
		tid, err := s.Tournaments().Create(ctx, "", "Open", "2025-06-01", "")
		if err != nil {
			t.Fatalf("Create tournament: %v", err)
		}
		inTournament := alice
		inTournament.TournamentIDs = []int64{tid}
		if n := stats("empty tournament", inTournament).NumDecisions; n != 0 {
			t.Fatalf("an empty tournament counts %d decisions", n)
		}
		all := stats("all of Alice's", alice)
		if len(all.Matches) != 1 {
			t.Fatalf("Alice's matches: %+v; want one", all.Matches)
		}
		if err := s.Tournaments().AddMatch(ctx, "", tid, all.Matches[0].MatchID); err != nil {
			t.Fatalf("AddMatch: %v", err)
		}
		if n := stats("tournament with the match", inTournament).NumDecisions; n != 9 {
			t.Errorf("after the match joins the tournament: %d decisions; want 9", n)
		}
	})

	t.Run("Transaction", func(t *testing.T) {
		// Nothing started on a transaction may outlive it: the reference is
		// read on the spot, never left computing.
		tx, err := s.BeginTx(ctx)
		if err != nil {
			t.Fatalf("Begin: %v", err)
		}
		defer func() { _ = tx.Rollback() }()
		// A write in the transaction: no reference cached before it holds.
		zero, worse := 0.0, 0.090
		if err := tx.Analyses().Save(ctx, "", rewritten, &domain.PositionAnalysis{
			PlayedMoves: []string{"24/14"},
			CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
				{Move: "8/5 6/5", Equity: 0.50, EquityError: &zero, PlayerWinChance: 55, PlayerGammonChance: 20},
				{Move: "24/14", Equity: 0.50 - worse, EquityError: &worse, PlayerWinChance: 55, PlayerGammonChance: 20},
			}},
		}); err != nil {
			t.Fatalf("rewrite analysis in the transaction: %v", err)
		}
		res, err := tx.Stats().CategoryStats(ctx, "", storage.CategoryRequest{Filter: alice})
		if err != nil {
			t.Fatalf("CategoryStats in a transaction: %v", err)
		}
		if res.ReferencePending || res.BaseDecisions == 0 {
			t.Errorf("in a transaction: pending %v, BaseDecisions %d; want the reference read on the spot", res.ReferencePending, res.BaseDecisions)
		}
	})
}
