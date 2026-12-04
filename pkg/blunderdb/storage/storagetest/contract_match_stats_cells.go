package storagetest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/statsequal"
)

// testMatchStatsSharedPositions: a position reached by several matches is
// one position of the totals, whichever order the matches were computed in.
// The second match reaches the first's positions after the first was
// computed with them private; the totals must not count them twice.
func testMatchStatsSharedPositions(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	totals := func(label string, f storage.StatsFilter, positions, decisions, matches int) {
		t.Helper()
		res, err := s.Stats().Compute(ctx, "", f)
		if err != nil {
			t.Fatalf("%s: Compute: %v", label, err)
		}
		got := res.Totals
		if got.NumPositions != positions || got.NumDecisions != decisions || got.NumMatches != matches {
			t.Errorf("%s: positions %d, decisions %d, matches %d; want %d, %d, %d",
				label, got.NumPositions, got.NumDecisions, got.NumMatches, positions, decisions, matches)
		}
	}
	all := storage.StatsFilter{DecisionType: -1}

	statsFixtureMatch(t, s, 0, "Ann", "Abe")
	totals("one match", all, 2, 2, 1)

	matchB, _ := statsFixtureMatch(t, s, 0, "Bea", "Bob")
	totals("a second match on the same positions", all, 2, 4, 2)
	totals("one seat of each", storage.StatsFilter{DecisionType: -1, PlayerName: "Ann", PlayerAliases: []string{"Bea"}}, 1, 2, 2)

	statsFixtureMatch(t, s, 10, "Cid", "Cal")
	totals("a third match on other positions", all, 4, 6, 3)

	if err := s.Matches().DeleteCascade(ctx, "", matchB); err != nil {
		t.Fatal(err)
	}
	totals("the second match deleted", all, 4, 4, 2)
	totals("its players gone", storage.StatsFilter{DecisionType: -1, PlayerName: "Bea"}, 0, 0, 0)
}

// testMatchStatsImportLeavesNoMatchToFill: computing a match's rows, as an
// import does, leaves every earlier match its rows, even one whose private
// position the new match reaches; the figures are those of a table rebuilt
// from scratch. A reader would otherwise pay the statistics of every match
// an import had touched.
func testMatchStatsImportLeavesNoMatchToFill(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	// Each match is written then computed, as an import does: the second
	// and fourth reach both positions of the first, the third one of them.
	for i, m := range []struct {
		slot   int
		p1, p2 string
	}{{0, "Ann", "Abe"}, {1, "Cid", "Cal"}, {0, "Bea", "Bob"}, {0, "Dee", "Dan"}} {
		id, _ := statsFixtureMatch(t, s, m.slot, m.p1, m.p2)
		if err := s.Stats().RefreshMatchStats(ctx, "", []int64{id}); err != nil {
			t.Fatalf("RefreshMatchStats of match %d: %v", id, err)
		}
		missing, err := s.Stats().MissingMatchStats(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(missing) != 0 {
			t.Fatalf("after importing %d match(es): %v left without statistics", i+1, missing)
		}
	}
	res, err := s.Stats().Compute(ctx, "", storage.StatsFilter{DecisionType: -1})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Totals; got.NumPositions != 3 || got.NumDecisions != 8 || got.NumMatches != 4 {
		t.Errorf("positions %d, decisions %d, matches %d; want 3, 8, 4", got.NumPositions, got.NumDecisions, got.NumMatches)
	}
	one, err := s.Stats().Compute(ctx, "", storage.StatsFilter{DecisionType: -1, PlayerName: "Ann"})
	if err != nil {
		t.Fatal(err)
	}
	if got := one.Totals; got.NumPositions != 1 || got.NumDecisions != 1 {
		t.Errorf("one seat: positions %d, decisions %d; want 1, 1", got.NumPositions, got.NumDecisions)
	}
	statsMatchRebuild(t, s, "after four refreshes")
}

// statsMatchRebuild fails when the figures Compute reads from match_stats and
// its cells differ from the figures of a table rebuilt from scratch: a write
// that changed what a row summarises without dropping it left it stale.
func statsMatchRebuild(t *testing.T, s storage.Storage, label string) {
	t.Helper()
	ctx := context.Background()
	f := storage.StatsFilter{DecisionType: -1}
	got, err := s.Stats().Compute(ctx, "", f)
	if err != nil {
		t.Fatalf("%s: Compute: %v", label, err)
	}
	if _, err := s.Stats().RebuildMatchStats(ctx, "", nil); err != nil {
		t.Fatalf("%s: RebuildMatchStats: %v", label, err)
	}
	want, err := s.Stats().Compute(ctx, "", f)
	if err != nil {
		t.Fatalf("%s: Compute after rebuild: %v", label, err)
	}
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if ok, err := statsequal.JSON(string(g), string(w)); err != nil || !ok {
		t.Errorf("%s: stale per-match figures (%v)\n kept    %s\n rebuilt %s", label, err, g, w)
	}
}

// testMatchStatsPositionUpdateInvalidates: rewriting a position rewrites the
// cube, phase and decision type the cells count by (the distances of a played
// position stay its game's: Positions/EditScoreOfPlayedPosition).
func testMatchStatsPositionUpdateInvalidates(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	_, pos := statsFixtureMatch(t, s, 0, "Ann", "Abe")
	statsMatchRebuild(t, s, "filled")
	p, err := s.Positions().Load(ctx, "", pos[0])
	if err != nil {
		t.Fatal(err)
	}
	p.Cube = domain.Cube{Owner: domain.Black, Value: 2}
	if err := s.Positions().Update(ctx, "", p); err != nil {
		t.Fatal(err)
	}
	statsMatchRebuild(t, s, "after the cube edit")
}

// testMatchStatsBestCubeActionInvalidates: the best cube action is the key of
// a cube cell; an analysis that changes it alone must drop the match's rows.
func testMatchStatsBestCubeActionInvalidates(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	m := domain.Match{Player1Name: "Ann", Player2Name: "Abe", MatchLength: 7,
		MatchDate: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)}
	matchID, err := s.Matches().Save(ctx, "", &m)
	if err != nil {
		t.Fatal(err)
	}
	gameID, err := s.Matches().CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1, Winner: 1, PointsWon: 1})
	if err != nil {
		t.Fatal(err)
	}
	pos := statsDecisionPos(t, 0)
	pos.DecisionType = domain.CubeAction
	pos.Dice = [2]int{0, 0}
	posID, err := s.Positions().Save(ctx, "", &pos)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Matches().CreateMove(ctx, "", &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "cube",
		PositionID: posID, Player: 1, CubeAction: "Double"}); err != nil {
		t.Fatal(err)
	}
	analysis := func(best string) *domain.PositionAnalysis {
		return &domain.PositionAnalysis{
			PlayedCubeActions: []string{"Double"},
			DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{
				CubefulNoDoubleEquity: 0.60, CubefulDoubleTakeEquity: 0.40, CubefulDoublePassEquity: 1.0,
				CubefulDoubleTakeError: -0.20, BestCubeAction: best,
			},
		}
	}
	if err := s.Analyses().Save(ctx, "", posID, analysis("No Double")); err != nil {
		t.Fatal(err)
	}
	statsMatchRebuild(t, s, "filled")
	if err := s.Analyses().Save(ctx, "", posID, analysis("Too Good, Pass")); err != nil {
		t.Fatal(err)
	}
	statsMatchRebuild(t, s, "after the best action changed alone")
}

// testMatchStatsMETClearedInvalidates: the analysis upsert drops met_id for a
// verdict that is not gammonNet's, and met_id is a dimension of the cells.
func testMatchStatsMETClearedInvalidates(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	_, pos := statsFixtureMatch(t, s, 0, "Ann", "Abe")
	mt := s.MatchEquityTables()
	id, err := mt.Save(ctx, "", ValidMET("Rockwell-Kazaross", 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := mt.SetCurrent(ctx, "", id); err != nil {
		t.Fatal(err)
	}
	if err := mt.TagAnalyses(ctx, "", id, pos[:]); err != nil {
		t.Fatal(err)
	}
	statsMatchRebuild(t, s, "filled")
	a, err := s.Analyses().Load(ctx, "", pos[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Analyses().Save(ctx, "", pos[0], a); err != nil {
		t.Fatal(err)
	}
	if got, err := mt.OfAnalysis(ctx, "", pos[0]); err != nil || got != 0 {
		t.Fatalf("OfAnalysis after the upsert = %d, %v; want 0", got, err)
	}
	statsMatchRebuild(t, s, "after the upsert cleared met_id")
}

// testStatsOpponentFilter: the opponent filter keeps the matches played
// against the name, in the seat opposite the player when one is named.
func testStatsOpponentFilter(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	statsFixtureMatch(t, s, 0, "Ann", "Abe")
	statsFixtureMatch(t, s, 4, "Bea", "Ann")
	statsFixtureMatch(t, s, 8, "Cid", "Cal")
	for _, c := range []struct {
		name               string
		f                  storage.StatsFilter
		decisions, matches int
	}{
		{"opponent alone, both seats", storage.StatsFilter{OpponentName: "Abe"}, 2, 1},
		{"opponent spellings add up", storage.StatsFilter{OpponentName: "Abe", OpponentAliases: []string{"Bea"}}, 4, 2},
		{"player and opponent, the player's seat", storage.StatsFilter{PlayerName: "Ann", OpponentName: "Abe"}, 1, 1},
		{"player in either seat", storage.StatsFilter{PlayerName: "Ann", OpponentName: "Bea"}, 1, 1},
		{"never met", storage.StatsFilter{PlayerName: "Ann", OpponentName: "Cal"}, 0, 0},
		{"a player is not its own opponent's seat", storage.StatsFilter{PlayerName: "Abe", OpponentName: "Abe"}, 0, 0},
	} {
		c.f.DecisionType = -1
		res, err := s.Stats().Compute(ctx, "", c.f)
		if err != nil {
			t.Fatalf("%s: Compute: %v", c.name, err)
		}
		if res.Totals.NumDecisions != c.decisions || res.Totals.NumMatches != c.matches {
			t.Errorf("%s: decisions %d, matches %d; want %d, %d", c.name, res.Totals.NumDecisions, res.Totals.NumMatches, c.decisions, c.matches)
		}
	}
}
