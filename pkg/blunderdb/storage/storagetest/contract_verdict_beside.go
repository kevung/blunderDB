package storagetest

import (
	"context"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// besideFixture is a match of one checker and one cube decision, each analysed
// by the engine label, the play made costing 200 mP.
func besideFixture(t *testing.T, s storage.Storage, label string) (matchID int64, ids [2]int64) {
	t.Helper()
	return besideFixtureAt(t, s, label, 0)
}

// besideFixtureAt is besideFixture on positions first apart from another's.
func besideFixtureAt(t *testing.T, s storage.Storage, label string, first int) (matchID int64, ids [2]int64) {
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
	for i, a := range besideAnalyses(label, "3-ply", 0) {
		pos := statsDecisionPos(t, first+i)
		mv := domain.Move{GameID: gameID, MoveNumber: int32(i + 1), Player: 1, MoveType: "checker", CheckerMove: "13/11 6/4"}
		if a.DoublingCubeAnalysis != nil {
			pos.DecisionType, pos.Dice = domain.CubeAction, [2]int{}
			pos.Cube = domain.Cube{Owner: domain.None}
			// Without dice, the score is what tells one fixture's from another's.
			pos.Score = [2]int{4 + first/8, 4 + first/2%4}
			mv.MoveType, mv.CheckerMove, mv.CubeAction = "cube", "", "Double"
			a.PlayedCubeActions = []string{"Double"}
		} else {
			a.PlayedMoves = []string{"13/11 6/4"}
		}
		if ids[i], err = s.Positions().Save(ctx, "", &pos); err != nil {
			t.Fatal(err)
		}
		mv.PositionID = ids[i]
		if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
			t.Fatal(err)
		}
		if err := s.Analyses().Save(ctx, "", ids[i], &a); err != nil {
			t.Fatal(err)
		}
	}
	return matchID, ids
}

// besideAnalyses is what one engine says of the two decisions: shift moves the
// best answer's equity and the cost of the play made, so that two engines never
// agree on a number, and with shift the checker's best play is one the
// reference did not list.
func besideAnalyses(label, depth string, shift float64) [2]domain.PositionAnalysis {
	cost := 0.2 - shift
	first := "8/6 6/4"
	if shift != 0 {
		first = "24/22 6/4"
	}
	return [2]domain.PositionAnalysis{
		{AnalysisType: "CheckerMove", AnalysisEngineVersion: label, CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: first, Equity: 0.5 + shift, AnalysisEngine: label, AnalysisDepth: depth, PlayerWinChance: 60 + 100*shift},
			{Index: 1, Move: "13/11 6/4", Equity: 0.5 + shift - cost, EquityError: &cost, AnalysisEngine: label, AnalysisDepth: depth},
		}}},
		{AnalysisType: "DoublingCube", AnalysisEngineVersion: label, DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{
			AnalysisEngine: label, AnalysisDepth: depth, BestCubeAction: "No Double", PlayerWinChances: 60 + 100*shift,
			CubefulNoDoubleEquity: 0.5, CubefulDoubleTakeEquity: 0.5 - cost, CubefulDoublePassEquity: 1,
			CubefulDoubleTakeError: -cost, CubefulDoublePassError: 0.5}},
	}
}

// besideState is everything a statistic, a search or a badge reads of the match.
func besideState(t *testing.T, s storage.Storage, matchID int64, ids [2]int64) map[string]any {
	t.Helper()
	ctx := context.Background()
	state := map[string]any{}
	put := func(name string, v any, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		state[name] = v
	}
	st, err := s.Stats().Compute(ctx, "", storage.StatsFilter{DecisionType: -1})
	put("statistics", st, err)
	ms, err := s.Stats().MatchStats(ctx, "", []int64{matchID})
	put("match statistics", ms, err)
	eng, err := s.Stats().AnalysisEngines(ctx, "")
	put("engines", eng, err)
	errs, err := s.Stats().ErrorsAmong(ctx, "", ids[:])
	put("errors", errs, err)
	loss, err := s.Stats().MatchDecisionLosses(ctx, "", matchID)
	put("losses", loss, err)
	for _, q := range []domain.SearchFilters{{MoveErrorFilter: "E>150"}, {WinRateFilter: "w>61"}} {
		put("search "+q.MoveErrorFilter+q.WinRateFilter, searchIDs(t, s, q), nil)
	}
	return state
}

// testVerdictBesideAnotherSource: a verdict of an engine of this build joins
// the source in place and moves nothing derived from it, for a play as for the
// cube, whichever engine is in place; its own later verdict still replaces its
// own entry, and only that.
func testVerdictBesideAnotherSource(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	grebe := analyst.GrebeIdentity.Version
	for _, tc := range []struct{ name, inPlace, verdict string }{
		{"XG", "XG", grebe},
		{"GNUbg", "GNUbg", gammonnet.EngineVersion},
		{"gammonNet", gammonnet.EngineVersion, grebe},
		{"Grebe", grebe, gammonnet.EngineVersion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			matchID, ids := besideFixture(t, s, tc.inPlace)
			t.Cleanup(func() {
				if err := s.Matches().DeleteCascade(ctx, "", matchID); err != nil {
					t.Fatal(err)
				}
			})
			before := besideState(t, s, matchID, ids)
			for _, depth := range []string{"4-ply", "2-ply"} {
				for i, a := range besideAnalyses(tc.verdict, depth, 0.15) {
					if err := rollouts.SaveValuedAnalysis(ctx, s, "", ids[i], &a, 0); err != nil {
						t.Fatal(err)
					}
				}
				after := besideState(t, s, matchID, ids)
				for name, was := range before {
					if !reflect.DeepEqual(after[name], was) {
						t.Errorf("%s verdict, %s: %+v, was %+v", depth, name, after[name], was)
					}
				}
				play, err := s.Analyses().Load(ctx, "", ids[0])
				if err != nil {
					t.Fatal(err)
				}
				cube, err := s.Analyses().Load(ctx, "", ids[1])
				if err != nil {
					t.Fatal(err)
				}
				if len(play.AllCheckerAnalyses) != 2 || len(cube.AllCubeAnalyses) != 2 {
					t.Fatalf("%d sources of the play, %d of the cube; want 2 and 2", len(play.AllCheckerAnalyses), len(cube.AllCubeAnalyses))
				}
				for _, src := range play.AllCheckerAnalyses {
					if src.AnalysisEngine == tc.verdict && src.AnalysisDepth != depth {
						t.Errorf("the verdict's play is kept at %s, want %s", src.AnalysisDepth, depth)
					}
				}
				for _, src := range cube.AllCubeAnalyses {
					if src.AnalysisEngine == tc.verdict && src.AnalysisDepth != depth {
						t.Errorf("the verdict's cube is kept at %s, want %s", src.AnalysisDepth, depth)
					}
				}
			}
			// The engine in place, run again, stays the main one with its new numbers.
			if tc.inPlace == "XG" || tc.inPlace == "GNUbg" {
				return
			}
			for i, a := range besideAnalyses(tc.inPlace, "3-ply", 0.1) {
				if err := rollouts.SaveValuedAnalysis(ctx, s, "", ids[i], &a, 0); err != nil {
					t.Fatal(err)
				}
			}
			losses, err := s.Stats().MatchDecisionLosses(ctx, "", matchID)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range losses {
				if d.ErrorMP == nil || *d.ErrorMP != 100 {
					t.Errorf("run again, the engine in place costs %+v, want 100 mP", d.ErrorMP)
				}
			}
		})
	}
}
