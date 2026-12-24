package storagetest

import (
	"context"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// unevenError is what the play of unevenAnalysis costs: 0.5004 − 0.4356 is
// 64.8 mp, 65 stored. The equities are stored 0.500 and 0.436, 64 mp apart.
const unevenError = 65

const unevenPlayed = "13/11 6/4"

// unevenAnalysis is one engine's evaluation, its equities unrounded and its
// play kept at a shallower depth, as XG keeps its weaker candidates.
func unevenAnalysis(label, depth, shallow string, shift float64) domain.PositionAnalysis {
	return domain.PositionAnalysis{AnalysisType: "CheckerMove", AnalysisEngineVersion: label,
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: "8/6 6/4", Equity: 0.5004 + shift, AnalysisEngine: label, AnalysisDepth: depth},
			{Index: 1, Move: unevenPlayed, Equity: 0.4356, AnalysisEngine: label, AnalysisDepth: shallow},
			{Index: 2, Move: "24/20", Equity: 0.3012, AnalysisEngine: label, AnalysisDepth: shallow},
		}}}
}

// testErrorOfAPlayIsTheFirstWrites: the error a source gave a play when it was
// alone stays, to the millipoint, whatever joins it, in whatever order and by
// whichever path, and so do the statistics read from it.
func testErrorOfAPlayIsTheFirstWrites(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	grebe, gammonNet := analyst.GrebeIdentity.Version, gammonnet.EngineVersion

	type step func(t *testing.T, posID int64)
	verdict := func(label, depth string, shift float64) step {
		return func(t *testing.T, posID int64) {
			t.Helper()
			a := unevenAnalysis(label, depth, depth, shift)
			if err := rollouts.SaveValuedAnalysis(ctx, s, "", posID, &a, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	saved := func(label, depth, shallow string, shift float64) step {
		return func(t *testing.T, posID int64) {
			t.Helper()
			if err := storage.SaveMergedAnalysis(ctx, s.Analyses(), "", posID, unevenAnalysis(label, depth, shallow, shift)); err != nil {
				t.Fatal(err)
			}
		}
	}
	savedBack := func(t *testing.T, posID int64) {
		t.Helper()
		a, err := s.Analyses().Load(ctx, "", posID)
		if err != nil {
			t.Fatal(err)
		}
		if err := storage.SaveMergedAnalysis(ctx, s.Analyses(), "", posID, *a); err != nil {
			t.Fatal(err)
		}
	}
	rolledOut := func(t *testing.T, posID int64) {
		t.Helper()
		set := rollout.Fast()
		set.Seed = 7
		if err := rollouts.Store(ctx, s, "", posID, movesRollout(set, unevenPlayed, 0.9)); err != nil {
			t.Fatal(err)
		}
	}
	// brought merges in the analysis another library stored.
	brought := func(a domain.PositionAnalysis) step {
		return func(t *testing.T, posID int64) {
			t.Helper()
			m := storage.MergeSavedAnalysis(nil, a)
			engine.RoundAnalysisForStorage(&m)
			tx, err := s.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := ingest.MergeDBAnalysis(ctx, tx, "", posID, &m, 0); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}

	xg := saved("XG", "3-ply", "3-ply", 0)
	for _, tc := range []struct {
		name  string
		alone step
		steps []step
	}{
		{"a verdict after XG", xg, []step{xg, verdict(grebe, "Quick", 0.15)}},
		{"both verdicts after XG", xg, []step{xg, verdict(grebe, "Quick", 0.15), verdict(gammonNet, "1-ply", 0.12), verdict(grebe, "Smart", 0.02)}},
		{"XG after a verdict", xg, []step{verdict(gammonNet, "4-ply", 0.12), xg}},
		{"XG saved back beside a verdict", xg, []step{xg, verdict(grebe, "Quick", 0.15), savedBack}},
		{"XG saved back alone", xg, []step{xg, savedBack}},
		{"a rollout after XG", xg, []step{xg, rolledOut}},
		{"XG brought by a library, then a verdict", xg, []step{brought(unevenAnalysis("XG", "3-ply", "3-ply", 0)), verdict(gammonNet, "1-ply", 0.12)}},
		{"gammonNet after Grebe", verdict(grebe, "Quick", 0), []step{verdict(grebe, "Quick", 0), verdict(gammonNet, "1-ply", 0.12)}},
		{"Grebe after gammonNet", verdict(gammonNet, "2-ply", 0), []step{verdict(gammonNet, "2-ply", 0), verdict(grebe, "Quick", 0.12)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The match's figures and those of the whole library, without what
			// names the run: its id, and the engines the merged view shows.
			run := func(steps ...step) any {
				t.Helper()
				matchID, posID := unevenMatch(t, s)
				defer func() {
					if err := s.Matches().DeleteCascade(ctx, "", matchID); err != nil {
						t.Fatal(err)
					}
				}()
				for _, st := range steps {
					st(t, posID)
				}
				losses, err := s.Stats().MatchDecisionLosses(ctx, "", matchID)
				if err != nil || len(losses) != 1 || losses[0].ErrorMP == nil || *losses[0].ErrorMP != unevenError {
					t.Errorf("the play costs %+v (%v), want %d mp", losses, err, unevenError)
				}
				rows, err := s.Stats().MatchStats(ctx, "", []int64{matchID})
				if err != nil {
					t.Fatal(err)
				}
				for i := range rows {
					rows[i].MatchID, rows[i].AnalysisEngine, rows[i].AnalysisDepth = 0, "", 0
				}
				all, err := s.Stats().Compute(ctx, "", storage.StatsFilter{DecisionType: -1})
				if err != nil {
					t.Fatal(err)
				}
				return []any{rows, all.PRGlobal, all.PRChecker, all.MWCGlobal, all.MWCChecker}
			}
			want, got := run(tc.alone), run(tc.steps...)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("statistics %+v\nalone %+v", got, want)
			}
		})
	}
}

// unevenMatch is a match of one checker decision, not analysed yet.
func unevenMatch(t *testing.T, s storage.Storage) (matchID, posID int64) {
	t.Helper()
	ctx := context.Background()
	matchID, err := s.Matches().Save(ctx, "", &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
	if err != nil {
		t.Fatal(err)
	}
	gameID, err := s.Matches().CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1})
	if err != nil {
		t.Fatal(err)
	}
	pos := statsDecisionPos(t, 0)
	if posID, err = s.Positions().Save(ctx, "", &pos); err != nil {
		t.Fatal(err)
	}
	mv := domain.Move{GameID: gameID, MoveNumber: 1, Player: 1, MoveType: "checker", CheckerMove: unevenPlayed, PositionID: posID}
	if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
		t.Fatal(err)
	}
	return matchID, posID
}
