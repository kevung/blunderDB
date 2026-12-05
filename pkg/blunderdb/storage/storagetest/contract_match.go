// Contract cases for matches: lookup by hash, listing, copy-on-write swaps, the
// match/game/move cascade and per-move luck.
// The table that runs them lives in contract.go.
package storagetest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

func testMatchFindByHash(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ms := s.Matches()

	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7,
		MatchHash: "h1", CanonicalHash: "c1"}
	id, err := ms.Save(ctx, "", &m)
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}

	if got, found, err := ms.FindByHash(ctx, "", "h1", ""); err != nil || !found || got != id {
		t.Fatalf("FindByHash(match_hash): got=%d found=%v err=%v, want id=%d found", got, found, err, id)
	}
	if got, found, err := ms.FindByHash(ctx, "", "", "c1"); err != nil || !found || got != id {
		t.Fatalf("FindByHash(canonical): got=%d found=%v err=%v, want id=%d found", got, found, err, id)
	}
	if _, found, err := ms.FindByHash(ctx, "", "nope", "nope"); err != nil || found {
		t.Fatalf("FindByHash(absent): found=%v err=%v, want not found", found, err)
	}

	// Two hash-less matches must both store (NULL canonical_hash, not '',
	// so the UNIQUE index does not reject the second).
	for i := range 2 {
		hm := domain.Match{Player1Name: "X", Player2Name: "Y", MatchLength: 3}
		if _, err := ms.Save(ctx, "", &hm); err != nil {
			t.Fatalf("Save hash-less match %d: %v", i, err)
		}
	}
}

// testMatchListFilterSortPaginate pins the filter/sort/pagination contract of
// MatchStore.List across backends. Data: three matches with distinct dates,
// lengths and players; Alice plays two of them, one of which is in a tournament.
func testMatchListFilterSortPaginate(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ms := s.Matches()

	date := func(iso string) time.Time {
		tm, err := time.Parse("2006-01-02", iso)
		if err != nil {
			t.Fatalf("parse date %q: %v", iso, err)
		}
		return tm
	}
	// Save oldest→newest so ids and dates disagree with default (date-desc) order.
	old := domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7, MatchDate: date("2023-06-15")}
	mid := domain.Match{Player1Name: "Carol", Player2Name: "Dave", MatchLength: 3, MatchDate: date("2024-06-15")}
	// A late-in-the-day timestamp guards the inclusive DateTo boundary.
	recent := domain.Match{Player1Name: "Eve", Player2Name: "Alice", MatchLength: 11, MatchDate: date("2025-06-15").Add(23 * time.Hour)}
	oldID, err := ms.Save(ctx, "", &old)
	if err != nil {
		t.Fatalf("Save old: %v", err)
	}
	midID, err := ms.Save(ctx, "", &mid)
	if err != nil {
		t.Fatalf("Save mid: %v", err)
	}
	recentID, err := ms.Save(ctx, "", &recent)
	if err != nil {
		t.Fatalf("Save recent: %v", err)
	}

	tID, err := s.Tournaments().Create(ctx, "", "Cup", "2024-01-01", "Paris")
	if err != nil {
		t.Fatalf("Create tournament: %v", err)
	}
	if err := s.Tournaments().AddMatch(ctx, "", tID, midID); err != nil {
		t.Fatalf("AddMatch: %v", err)
	}

	ids := func(opts storage.MatchListOpts) []int64 {
		t.Helper()
		var out []int64
		for m, err := range ms.List(ctx, "", opts) {
			if err != nil {
				t.Fatalf("List(%+v): %v", opts, err)
			}
			out = append(out, m.ID)
		}
		return out
	}
	eq := func(name string, got, want []int64) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
			return
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: got %v, want %v", name, got, want)
				return
			}
		}
	}

	// Default: every match, most recent first.
	eq("default order", ids(storage.MatchListOpts{}), []int64{recentID, midID, oldID})
	// Sort keys.
	eq("date_asc", ids(storage.MatchListOpts{Sort: "date_asc"}), []int64{oldID, midID, recentID})
	eq("length_desc", ids(storage.MatchListOpts{Sort: "length_desc"}), []int64{recentID, oldID, midID})
	eq("length_asc", ids(storage.MatchListOpts{Sort: "length_asc"}), []int64{midID, oldID, recentID})
	// Player filter: Alice is player 1 of `old` and player 2 of `recent`.
	eq("player Alice", ids(storage.MatchListOpts{PlayerName: "Alice"}), []int64{recentID, oldID})
	// Substring filter, for a search box: case-insensitive, either seat, and
	// LIKE's wildcards taken literally. The exact filter stays exact.
	eq("contains lic", ids(storage.MatchListOpts{PlayerNameContains: "lic"}), []int64{recentID, oldID})
	eq("contains aLI", ids(storage.MatchListOpts{PlayerNameContains: "aLI"}), []int64{recentID, oldID})
	eq("contains ave", ids(storage.MatchListOpts{PlayerNameContains: "ave"}), []int64{midID})
	eq("contains %", ids(storage.MatchListOpts{PlayerNameContains: "%"}), nil)
	eq("contains _", ids(storage.MatchListOpts{PlayerNameContains: "_"}), nil)
	eq("exact Ali", ids(storage.MatchListOpts{PlayerName: "Ali"}), nil)
	// Date filters, inclusive on the day (recent is at 23:00 on the DateTo day).
	eq("from 2024-01-01", ids(storage.MatchListOpts{DateFrom: "2024-01-01"}), []int64{recentID, midID})
	eq("to 2024-12-31", ids(storage.MatchListOpts{DateTo: "2024-12-31"}), []int64{midID, oldID})
	eq("year 2025", ids(storage.MatchListOpts{DateFrom: "2025-01-01", DateTo: "2025-12-31"}), []int64{recentID})
	// Match length.
	eq("length 3 or 7", ids(storage.MatchListOpts{MatchLength: []int{3, 7}, Sort: "date_asc"}), []int64{oldID, midID})
	// Tournament.
	eq("tournament", ids(storage.MatchListOpts{TournamentIDs: []int64{tID}}), []int64{midID})
	eq("ids", ids(storage.MatchListOpts{IDs: []int64{oldID, recentID}}), []int64{recentID, oldID})
	eq("ids empty", ids(storage.MatchListOpts{IDs: []int64{}}), nil)
	// Pagination over the default order.
	eq("limit 2", ids(storage.MatchListOpts{Limit: 2}), []int64{recentID, midID})
	eq("limit 2 offset 1", ids(storage.MatchListOpts{Limit: 2, Offset: 1}), []int64{midID, oldID})
	eq("offset 2", ids(storage.MatchListOpts{Offset: 2}), []int64{oldID})
	// Combined: Alice's matches, oldest first, first one only.
	eq("combined", ids(storage.MatchListOpts{PlayerName: "Alice", Sort: "date_asc", Limit: 1}), []int64{oldID})
	// Search box: players, tournament name and date, case-insensitively.
	eq("text player", ids(storage.MatchListOpts{Text: "aLI"}), []int64{recentID, oldID})
	eq("text tournament", ids(storage.MatchListOpts{Text: "CUP"}), []int64{midID})
	eq("text date", ids(storage.MatchListOpts{Text: "2024-06"}), []int64{midID})
	eq("text length", ids(storage.MatchListOpts{Text: "7"}), []int64{oldID})
	eq("text two-digit length", ids(storage.MatchListOpts{Text: "11"}), []int64{recentID})
	// The day, not the timestamp: 23:00 on the 15th still reads as the 15th.
	eq("text full date", ids(storage.MatchListOpts{Text: "2025-06-15"}), []int64{recentID})
	eq("text wildcard literal", ids(storage.MatchListOpts{Text: "%"}), nil)
	eq("unassigned", ids(storage.MatchListOpts{Unassigned: true}), []int64{recentID, oldID})
	// Name sorts, both directions, id as tiebreaker.
	eq("player1", ids(storage.MatchListOpts{Sort: "player1"}), []int64{oldID, midID, recentID})
	eq("player1_desc", ids(storage.MatchListOpts{Sort: "player1_desc"}), []int64{recentID, midID, oldID})
	eq("player2", ids(storage.MatchListOpts{Sort: "player2"}), []int64{recentID, oldID, midID})
	eq("tournament sort", ids(storage.MatchListOpts{Sort: "tournament"}), []int64{oldID, recentID, midID})
	// Count ignores the page and answers the filter.
	for _, c := range []struct {
		opts storage.MatchListOpts
		want int
	}{
		{storage.MatchListOpts{}, 3},
		{storage.MatchListOpts{Limit: 1, Offset: 1}, 3},
		{storage.MatchListOpts{Text: "ali"}, 2},
		{storage.MatchListOpts{Unassigned: true, Text: "bob"}, 1},
		{storage.MatchListOpts{IDs: []int64{midID}}, 1},
	} {
		got, err := ms.Count(ctx, "", c.opts)
		if err != nil || got != c.want {
			t.Errorf("Count(%+v) = %d, %v; want %d", c.opts, got, err, c.want)
		}
	}
}

func testMatchCreateGameMove(t *testing.T, s storage.Storage) {
	ctx := context.Background()

	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7}
	matchID, err := s.Matches().Save(ctx, "", &m)
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	if matchID == 0 || m.ID != matchID {
		t.Fatalf("Save match id: id=%d m.ID=%d", matchID, m.ID)
	}

	g := domain.Game{MatchID: matchID, GameNumber: 1, Winner: 1, PointsWon: 2}
	gameID, err := s.Matches().CreateGame(ctx, "", &g)
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}

	p := checkerPos()
	posID, err := s.Positions().Save(ctx, "", &p)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	mv := domain.Move{
		GameID: gameID, MoveNumber: 1, MoveType: "checker", PositionID: posID,
		Player: 1, Dice: [2]int32{3, 1}, CheckerMove: "8/5 6/5",
	}
	moveID, err := s.Matches().CreateMove(ctx, "", &mv)
	if err != nil {
		t.Fatalf("CreateMove: %v", err)
	}
	if moveID == 0 {
		t.Fatal("CreateMove returned id 0")
	}

	got, err := s.Matches().Get(ctx, "", matchID)
	if err != nil {
		t.Fatalf("Get match: %v", err)
	}
	if got.Player1Name != "Alice" || got.MatchLength != 7 {
		t.Errorf("Get match: %+v", got)
	}

	var games []domain.Game
	for g, err := range s.Matches().Games(ctx, "", matchID) {
		if err != nil {
			t.Fatalf("Games: %v", err)
		}
		games = append(games, *g)
	}
	if len(games) != 1 || games[0].Winner != 1 || games[0].PointsWon != 2 {
		t.Fatalf("Games: %+v", games)
	}

	var moves []domain.Move
	for mv, err := range s.Matches().Moves(ctx, "", gameID) {
		if err != nil {
			t.Fatalf("Moves: %v", err)
		}
		moves = append(moves, *mv)
	}
	if len(moves) != 1 || moves[0].CheckerMove != "8/5 6/5" || moves[0].PositionID != posID {
		t.Fatalf("Moves: %+v", moves)
	}

	var mps []domain.MatchMovePosition
	for mp, err := range s.Matches().MovePositions(ctx, "", matchID) {
		if err != nil {
			t.Fatalf("MovePositions: %v", err)
		}
		mps = append(mps, *mp)
	}
	if len(mps) != 1 {
		t.Fatalf("MovePositions count: got %d, want 1", len(mps))
	}
	// Move stored with XG player 1 maps to blunderDB player 0.
	if mps[0].PlayerOnRoll != 0 {
		t.Errorf("MovePositions PlayerOnRoll: got %d, want 0", mps[0].PlayerOnRoll)
	}
	if mps[0].Player1Name != "Alice" || mps[0].CheckerMove != "8/5 6/5" {
		t.Errorf("MovePositions context: %+v", mps[0])
	}
}

// testMovePositionsOrderAndPlayers pins what MovePositions streams over several
// moves: chronological order whatever the insertion order, XG player 1 read as
// blunderDB player 0 and XG player -1 as 1, and ErrNotFound for a match that
// does not exist.
func testMovePositionsOrderAndPlayers(t *testing.T, s storage.Storage) {
	ctx := context.Background()

	matchID, err := s.Matches().Save(ctx, "",
		&domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	gameID, err := s.Matches().CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1})
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	// Inserted out of order: the stream must follow move_number.
	for _, c := range []struct {
		n      int32
		player int32
		move   string
	}{
		{3, 1, "6/3 6/5"},
		{1, 1, "8/5 6/5"},
		{2, -1, "24/21 13/11"},
	} {
		p := provenancePos(int(c.n))
		posID, err := s.Positions().Save(ctx, "", &p)
		if err != nil {
			t.Fatalf("Save position %d: %v", c.n, err)
		}
		if _, err := s.Matches().CreateMove(ctx, "", &domain.Move{
			GameID: gameID, MoveNumber: c.n, MoveType: "checker", PositionID: posID,
			Player: c.player, Dice: [2]int32{3, 1}, CheckerMove: c.move,
		}); err != nil {
			t.Fatalf("CreateMove %d: %v", c.n, err)
		}
	}

	var gotMoves []string
	var gotPlayers []int32
	for mp, err := range s.Matches().MovePositions(ctx, "", matchID) {
		if err != nil {
			t.Fatalf("MovePositions: %v", err)
		}
		gotMoves = append(gotMoves, mp.CheckerMove)
		gotPlayers = append(gotPlayers, mp.PlayerOnRoll)
	}
	wantMoves := []string{"8/5 6/5", "24/21 13/11", "6/3 6/5"}
	wantPlayers := []int32{0, 1, 0}
	if fmt.Sprint(gotMoves) != fmt.Sprint(wantMoves) {
		t.Errorf("order: got %v, want %v", gotMoves, wantMoves)
	}
	if fmt.Sprint(gotPlayers) != fmt.Sprint(wantPlayers) {
		t.Errorf("players: got %v, want %v", gotPlayers, wantPlayers)
	}

	for _, err := range s.Matches().MovePositions(ctx, "", matchID+1000) {
		if !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("absent match: got %v, want ErrNotFound", err)
		}
	}
}

// testMoveLuckRoundTrip pins the three states move.luck_mp has to keep apart on
// both backends: a lucky roll, an unlucky one, and a roll whose luck is
// unknown. A NULL read back as 0 would turn "unknown" into "exactly fair";
// a lost sign would still look plausible on a lucky roll.
func testMoveLuckRoundTrip(t *testing.T, s storage.Storage) {
	ctx := context.Background()

	matchID, err := s.Matches().Save(ctx, "",
		&domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	gameID, err := s.Matches().CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1})
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}

	lucky, unlucky := int32(214), int32(-329)
	cases := []struct {
		name string
		want *int32
	}{
		{"lucky", &lucky},
		{"unlucky", &unlucky},
		{"unknown", nil},
	}
	for i, c := range cases {
		mv := domain.Move{GameID: gameID, MoveNumber: int32(i), MoveType: "checker",
			Player: 1, Dice: [2]int32{3, 1}, CheckerMove: "8/5 6/5", LuckMP: c.want}
		if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
			t.Fatalf("CreateMove(%s): %v", c.name, err)
		}
	}

	var got []*int32
	for mv, err := range s.Matches().Moves(ctx, "", gameID) {
		if err != nil {
			t.Fatalf("Moves: %v", err)
		}
		got = append(got, mv.LuckMP)
	}
	if len(got) != len(cases) {
		t.Fatalf("Moves: got %d moves, want %d", len(got), len(cases))
	}
	for i, c := range cases {
		switch {
		case c.want == nil && got[i] != nil:
			t.Errorf("%s roll: got luck %d, want unknown (NULL)", c.name, *got[i])
		case c.want != nil && got[i] == nil:
			t.Errorf("%s roll: got unknown, want luck %d", c.name, *c.want)
		case c.want != nil && *got[i] != *c.want:
			t.Errorf("%s roll: got luck %d, want %d", c.name, *got[i], *c.want)
		}
	}

	// MovesByMatch reads the same column through a different query; it must
	// agree with Moves rather than quietly drop the value.
	var byMatch []*int32
	for mv, err := range s.Matches().MovesByMatch(ctx, "", matchID) {
		if err != nil {
			t.Fatalf("MovesByMatch: %v", err)
		}
		byMatch = append(byMatch, mv.LuckMP)
	}
	if len(byMatch) != len(got) {
		t.Fatalf("MovesByMatch: got %d moves, want %d", len(byMatch), len(got))
	}
	for i := range got {
		if (byMatch[i] == nil) != (got[i] == nil) ||
			(got[i] != nil && *byMatch[i] != *got[i]) {
			t.Errorf("move %d: MovesByMatch and Moves disagree on luck", i)
		}
	}
}

// testMoveDecisionTimeRoundTrip: a decision's duration survives the trip on
// both backends, through both move reads, and an unknown one stays unknown —
// a NULL read back as 0 would say "decided at once" (ADR-0073). Zero is a
// duration like any other.
func testMoveDecisionTimeRoundTrip(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	matchID, err := s.Matches().Save(ctx, "",
		&domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	gameID, err := s.Matches().CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1})
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	long, short, zero := int64(9_000_000_000), int64(2_350), int64(0)
	cases := []struct {
		name           string
		decision, cube *int64
	}{
		{"timed with its cube decision", &short, &long},
		{"timed, no cube decision", &zero, nil},
		{"unknown", nil, nil},
	}
	for i, c := range cases {
		mv := domain.Move{GameID: gameID, MoveNumber: int32(i), MoveType: "checker", Player: 1,
			Dice: [2]int32{3, 1}, CheckerMove: "8/5 6/5", DecisionMS: c.decision, CubeDecisionMS: c.cube}
		if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
			t.Fatalf("CreateMove(%s): %v", c.name, err)
		}
	}
	same := func(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	check := func(read string, moves []*domain.Move) {
		if len(moves) != len(cases) {
			t.Fatalf("%s: %d moves, want %d", read, len(moves), len(cases))
		}
		for i, c := range cases {
			if !same(moves[i].DecisionMS, c.decision) || !same(moves[i].CubeDecisionMS, c.cube) {
				t.Errorf("%s, %s: got %v/%v", read, c.name, moves[i].DecisionMS, moves[i].CubeDecisionMS)
			}
		}
	}
	var byGame, byMatch []*domain.Move
	for mv, err := range s.Matches().Moves(ctx, "", gameID) {
		if err != nil {
			t.Fatalf("Moves: %v", err)
		}
		byGame = append(byGame, mv)
	}
	for mv, err := range s.Matches().MovesByMatch(ctx, "", matchID) {
		if err != nil {
			t.Fatalf("MovesByMatch: %v", err)
		}
		byMatch = append(byMatch, mv)
	}
	check("Moves", byGame)
	check("MovesByMatch", byMatch)
}

// testMatchZeroDateSortsByImportDate pins that a match saved without a date
// sorts by its import date, among dated matches, in both backends.
func testMatchZeroDateSortsByImportDate(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ms := s.Matches()
	save := func(name string, d time.Time) int64 {
		t.Helper()
		id, err := ms.Save(ctx, "", &domain.Match{Player1Name: name, Player2Name: "Z", MatchLength: 5, MatchDate: d})
		if err != nil {
			t.Fatalf("Save %s: %v", name, err)
		}
		return id
	}
	past := save("past", time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC))
	undated := save("undated", time.Time{})
	future := save("future", time.Date(2999, 1, 1, 0, 0, 0, 0, time.UTC))

	check := func(when string) {
		t.Helper()
		var got []int64
		for m, err := range ms.List(ctx, "", storage.MatchListOpts{}) {
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			got = append(got, m.ID)
		}
		want := []int64{future, undated, past}
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Errorf("%s: order = %v, want %v (undated sorts by its import date)", when, got, want)
		}
	}
	check("saved")
	// A client echoes an undated match's zero time back as the year-1 day.
	if err := ms.Update(ctx, "", undated, "undated", "Z", "0001-01-01"); err != nil {
		t.Fatalf("Update: %v", err)
	}
	check("edited with the year-1 day")
	m, err := ms.Get(ctx, "", undated)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !m.MatchDate.IsZero() {
		t.Errorf("edited undated match reads date %v, want none", m.MatchDate)
	}
}
