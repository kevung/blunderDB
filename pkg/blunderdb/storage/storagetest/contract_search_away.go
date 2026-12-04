package storagetest

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testSearchFilterByAway pins the `aw`, `AW`, `cr` and `pcr` filters on both
// backends: `aw` bounds the distance to victory of the player (player 1, on
// roll as stored), `AW` the opponent's, the Crawford sentinels 0 and 1 being
// one point each and money play never matching; `cr` and `pcr` tell the
// Crawford game from the games after it. Mirror search swaps `aw` and `AW`.
func testSearchFilterByAway(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ids := map[string]int64{}
	for name, score := range map[string][2]int{
		"money":   {domain.Unlimited, domain.Unlimited},
		"post-2":  {domain.PostCrawford, 2},
		"craw-3":  {domain.Crawford, 3},
		"2-2":     {2, 2},
		"2-3":     {2, 3},
		"3-9":     {3, 9},
		"craw-1":  {domain.Crawford, domain.Crawford},
		"post-cr": {domain.PostCrawford, domain.Crawford},
		"4-4":     {4, 4},
		"11-post": {11, domain.PostCrawford},
	} {
		p := domain.InitializePosition()
		p.DecisionType = domain.CheckerAction
		p.Score = score
		id, err := s.Positions().Save(ctx, "", &p)
		if err != nil {
			t.Fatalf("Save %s: %v", name, err)
		}
		ids[name] = id
	}

	cases := []struct {
		f    domain.SearchFilters
		want []string
	}{
		{domain.SearchFilters{AwayFilter: "aw<1"}, []string{"post-2", "craw-3", "craw-1", "post-cr"}},
		{domain.SearchFilters{AwayFilter: "aw:1"}, []string{"post-2", "craw-3", "craw-1", "post-cr"}},
		{domain.SearchFilters{AwayFilter: "aw:2,3"}, []string{"2-2", "2-3", "3-9"}},
		{domain.SearchFilters{AwayFilter: "aw>4"}, []string{"4-4", "11-post"}},
		{domain.SearchFilters{AwayFilter: "aw:0"}, nil},
		{domain.SearchFilters{OpponentAwayFilter: "AW:1"}, []string{"craw-1", "post-cr", "11-post"}},
		{domain.SearchFilters{OpponentAwayFilter: "AW>3"}, []string{"craw-3", "2-3", "3-9", "4-4"}},
		{domain.SearchFilters{AwayFilter: "aw:2", OpponentAwayFilter: "AW:3"}, []string{"2-3"}},
		{domain.SearchFilters{AwayFilter: "aw:4", OpponentAwayFilter: "AW:4"}, []string{"4-4"}},
		{domain.SearchFilters{CrawfordFilter: domain.CrawfordGame}, []string{"craw-3", "craw-1", "post-cr"}},
		{domain.SearchFilters{CrawfordFilter: domain.CrawfordAfter}, []string{"post-2", "post-cr", "11-post"}},
		{domain.SearchFilters{CrawfordFilter: domain.CrawfordNone}, nil},
		{domain.SearchFilters{AwayFilter: "aw:1", CrawfordFilter: domain.CrawfordAfter}, []string{"post-2", "post-cr"}},
		{domain.SearchFilters{OpponentAwayFilter: "AW:1", CrawfordFilter: domain.CrawfordAfter}, []string{"post-cr", "11-post"}},
		// Mirror search reads the position or its mirror, so `aw` and `AW`
		// swap: 3-away against 2-away is met by "2-3" seen from the other side.
		{domain.SearchFilters{AwayFilter: "aw:3", OpponentAwayFilter: "AW:2", MirrorFilter: true}, []string{"2-3"}},
		{domain.SearchFilters{AwayFilter: "aw>4", MirrorFilter: true}, []string{"3-9", "4-4", "11-post"}},
		{domain.SearchFilters{CrawfordFilter: domain.CrawfordGame, MirrorFilter: true}, []string{"craw-3", "craw-1", "post-cr"}},
	}
	for _, c := range cases {
		var want []int64
		for _, n := range c.want {
			want = append(want, ids[n])
		}
		got := searchIDs(t, s, c.f)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("aw %q AW %q cr %q M %v: got %v, want %v (ids %v)",
				c.f.AwayFilter, c.f.OpponentAwayFilter, c.f.CrawfordFilter, c.f.MirrorFilter, got, want, ids)
		}
	}
}

// testSearchAwayBeyondMatchLength pins the shortcut of an away bound past the
// longest match admitted: in a 7-point match no side stands 8 away, and at 7
// away both sides stand at its first decision.
func testSearchAwayBeyondMatchLength(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	matchID, err := s.Matches().Save(ctx, "", &domain.Match{Player1Name: "A", Player2Name: "B", MatchLength: 7})
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	gameID, err := s.Matches().CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1, Winner: 1, PointsWon: 1})
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	p := domain.InitializePosition()
	p.DecisionType = domain.CheckerAction
	p.Score = [2]int{7, 7}
	id, err := s.Positions().Save(ctx, "", &p)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	mv := domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "checker", PositionID: id, Player: 1, CheckerMove: "13/11 6/4"}
	if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
		t.Fatalf("CreateMove: %v", err)
	}
	for _, c := range []struct {
		f    domain.SearchFilters
		want []int64
	}{
		{domain.SearchFilters{MatchLengthFilter: "ml:7", AwayFilter: "aw:8"}, nil},
		{domain.SearchFilters{MatchLengthFilter: "ml:7", AwayFilter: "aw:7"}, []int64{id}},
		{domain.SearchFilters{MatchLengthFilter: "ml:7", OpponentAwayFilter: "AW:8"}, nil},
		{domain.SearchFilters{MatchLengthFilter: "ml:7", OpponentAwayFilter: "AW:7"}, []int64{id}},
	} {
		if got := searchIDs(t, s, c.f); !slices.Equal(got, c.want) {
			t.Errorf("ml:7 aw %q AW %q: got %v, want %v", c.f.AwayFilter, c.f.OpponentAwayFilter, got, c.want)
		}
	}
}

// testSearchAwayAcrossGames pins the away filters joined to a match-level one
// over games played at different scores: each position answers by its own
// score, whichever player is on roll, the Crawford game and the games after it
// standing one point away, whatever the games read to find it.
func testSearchAwayAcrossGames(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	matchID, err := s.Matches().Save(ctx, "", &domain.Match{Player1Name: "A", Player2Name: "B", MatchLength: 9})
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	// Each game starts on a score; its position carries the two distances, the
	// player on roll's first.
	games := []struct {
		initial [2]int32
		player  int
		score   [2]int
	}{
		{[2]int32{0, 0}, 1, [2]int{9, 9}},
		{[2]int32{4, 6}, 2, [2]int{3, 5}},
		{[2]int32{4, 6}, 1, [2]int{5, 3}},
		{[2]int32{8, 7}, 1, [2]int{domain.Crawford, 2}},
		{[2]int32{7, 8}, 1, [2]int{2, domain.PostCrawford}},
		{[2]int32{8, 0}, 1, [2]int{domain.Crawford, 9}},
		// A score past the length, as some match files carry: the game says
		// nothing of its distances, so its position answers by its own score.
		{[2]int32{10, 6}, 1, [2]int{domain.PostCrawford, 3}},
	}
	ids := make([]int64, len(games))
	for i, g := range games {
		gameID, err := s.Matches().CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: int32(i + 1), InitialScore: g.initial, Winner: 1, PointsWon: 1})
		if err != nil {
			t.Fatalf("CreateGame: %v", err)
		}
		p := domain.InitializePosition()
		p.DecisionType = domain.CheckerAction
		p.Score = g.score
		if ids[i], err = s.Positions().Save(ctx, "", &p); err != nil {
			t.Fatalf("Save position: %v", err)
		}
		mv := domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "checker", PositionID: ids[i], Player: int32(g.player), CheckerMove: "13/11 6/4"}
		if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
			t.Fatalf("CreateMove: %v", err)
		}
	}
	pick := func(is ...int) []int64 {
		out := []int64{}
		for _, i := range is {
			out = append(out, ids[i])
		}
		return out
	}
	for _, c := range []struct {
		f    domain.SearchFilters
		want []int64
	}{
		{domain.SearchFilters{AwayFilter: "aw:9"}, pick(0)},
		{domain.SearchFilters{AwayFilter: "aw:5"}, pick(2)},
		{domain.SearchFilters{AwayFilter: "aw:3"}, pick(1)},
		{domain.SearchFilters{OpponentAwayFilter: "AW:5"}, pick(1)},
		{domain.SearchFilters{AwayFilter: "aw:3", OpponentAwayFilter: "AW:5"}, pick(1)},
		{domain.SearchFilters{AwayFilter: "aw:5", OpponentAwayFilter: "AW:5"}, pick()},
		{domain.SearchFilters{AwayFilter: "aw:1"}, pick(3, 5, 6)},
		{domain.SearchFilters{OpponentAwayFilter: "AW:1"}, pick(4)},
		{domain.SearchFilters{AwayFilter: "aw<3"}, pick(1, 3, 4, 5, 6)},
		{domain.SearchFilters{AwayFilter: "aw<2"}, pick(3, 4, 5, 6)},
		{domain.SearchFilters{AwayFilter: "aw:1", OpponentAwayFilter: "AW:3"}, pick(6)},
		{domain.SearchFilters{OpponentAwayFilter: "AW:2"}, pick(3)},
		{domain.SearchFilters{AwayFilter: "aw>4"}, pick(0, 2)},
		{domain.SearchFilters{AwayFilter: "aw:4,6"}, pick(2)},
		{domain.SearchFilters{AwayFilter: "aw:4"}, pick()},
		{domain.SearchFilters{OpponentAwayFilter: "AW:9"}, pick(0, 5)},
	} {
		for _, match := range []domain.SearchFilters{
			{MatchLengthFilter: "ml:9"},
			{PlayerFilter: `pl"A"`},
			{PlayerFilter: `pl"B"`},
		} {
			f := c.f
			f.MatchLengthFilter, f.PlayerFilter = match.MatchLengthFilter, match.PlayerFilter
			got := searchIDs(t, s, f)
			window, err := s.Search().FindIDs(ctx, "", f, storage.ListOpts{Limit: 24})
			if err != nil {
				t.Fatalf("FindIDs(%+v): %v", f, err)
			}
			if !slices.Equal(got, c.want) || !slices.Equal(window, got) && len(got)+len(window) > 0 {
				t.Errorf("%s%s aw %q AW %q: Find %v, FindIDs %v, want %v", f.MatchLengthFilter, f.PlayerFilter, f.AwayFilter, f.OpponentAwayFilter, got, window, c.want)
			}
		}
	}
}

// testEditScoreOfPlayedPosition pins the rule the away search across games
// rests on: the score of a position played in a match is its game's. An edit
// giving it other distances is refused and leaves the row as it was; the
// sides swapped, or one Crawford sentinel for the other, are the same
// distances; a position played nowhere takes any score, and is found by it.
func testEditScoreOfPlayedPosition(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	matchID, err := s.Matches().Save(ctx, "", &domain.Match{Player1Name: "A", Player2Name: "B", MatchLength: 9})
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	gameID, err := s.Matches().CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1, InitialScore: [2]int32{8, 4}, Winner: 1, PointsWon: 1})
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	played := domain.InitializePosition()
	played.DecisionType = domain.CheckerAction
	played.Score = [2]int{domain.Crawford, 5}
	id, err := s.Positions().Save(ctx, "", &played)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	mv := domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "checker", PositionID: id, Player: 1, CheckerMove: "13/11 6/4"}
	if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
		t.Fatalf("CreateMove: %v", err)
	}
	match := func(aw string) []int64 {
		return searchIDs(t, s, domain.SearchFilters{MatchLengthFilter: "ml:9", AwayFilter: aw})
	}

	edited := played
	edited.ID = id
	edited.Score = [2]int{3, 5}
	if err := s.Positions().Update(ctx, "", &edited); !errors.Is(err, storage.ErrScoreOfPlayedPosition) {
		t.Fatalf("Update of a played position's score: got %v, want ErrScoreOfPlayedPosition", err)
	}
	if got := match("aw:1"); !slices.Equal(got, []int64{id}) {
		t.Errorf("after the refused edit, ml:9 aw:1 = %v, want [%d]", got, id)
	}
	if got := match("aw:3"); len(got) != 0 {
		t.Errorf("after the refused edit, ml:9 aw:3 = %v, want none", got)
	}

	for _, score := range [][2]int{{domain.PostCrawford, 5}, {5, domain.Crawford}} {
		edited.Score = score
		if err := s.Positions().Update(ctx, "", &edited); err != nil {
			t.Fatalf("Update to the same distances %v: %v", score, err)
		}
	}
	if got := match("aw:5"); !slices.Equal(got, []int64{id}) {
		t.Errorf("sides swapped, ml:9 aw:5 = %v, want [%d]", got, id)
	}

	alone := domain.InitializePosition()
	alone.DecisionType = domain.CheckerAction
	alone.Score = [2]int{7, 7}
	aloneID, err := s.Positions().Save(ctx, "", &alone)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	alone.ID = aloneID
	alone.Score = [2]int{4, 6}
	if err := s.Positions().Update(ctx, "", &alone); err != nil {
		t.Fatalf("Update of a position played nowhere: %v", err)
	}
	if got := searchIDs(t, s, domain.SearchFilters{AwayFilter: "aw:4", OpponentAwayFilter: "AW:6"}); !slices.Equal(got, []int64{aloneID}) {
		t.Errorf("aw:4 AW:6 = %v, want [%d]", got, aloneID)
	}
}
