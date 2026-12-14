package storagetest

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

func xgMove(move string, eq, pw, pg, pb, ow, og, ob float64) domain.CheckerMove {
	return domain.CheckerMove{AnalysisEngine: "XG", AnalysisDepth: "4-ply", Move: move, Equity: eq,
		PlayerWinChance: pw, PlayerGammonChance: pg, PlayerBackgammonChance: pb,
		OpponentWinChance: ow, OpponentGammonChance: og, OpponentBackgammonChance: ob}
}

func tradedSides(moves []domain.CheckerMove) []domain.CheckerMove {
	out := make([]domain.CheckerMove, len(moves))
	for i, m := range moves {
		m.PlayerWinChance, m.OpponentWinChance = m.OpponentWinChance, m.PlayerWinChance
		m.PlayerGammonChance, m.OpponentGammonChance = m.OpponentGammonChance, m.PlayerGammonChance
		m.PlayerBackgammonChance, m.OpponentBackgammonChance = m.OpponentBackgammonChance, m.PlayerBackgammonChance
		out[i] = m
	}
	return out
}

// testRepairXGCheckerSides pins the repair of XG checker analyses pasted with
// the top player on roll while the parser still traded Player and Opponent:
// the reversed paste is listed then swapped back, XG sources only; a sound
// paste, one with the bottom player on roll, a match import, a match's
// position, a lone move and a sound paste whose equities the cube turned
// negative are never touched; a second pass finds nothing.
func testRepairXGCheckerSides(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ps, as, ms := s.Positions(), s.Analyses(), s.Matches()

	// XG's own lines for a 21 with the top player on roll.
	right := []domain.CheckerMove{
		xgMove("22/21 8/6", -0.124, 46.97, 10.97, 0.22, 53.03, 13.41, 0.36),
		xgMove("8/5", -0.180, 45.35, 10.89, 0.20, 54.65, 13.65, 0.38),
		xgMove("8/7 8/6", -0.319, 41.62, 10.91, 0.20, 58.38, 16.36, 0.60),
	}
	reversed := tradedSides(right)
	// Ahead on the chances, behind on the equity: the opponent owns the cube.
	cubeOwned := []domain.CheckerMove{
		xgMove("24/22", -0.050, 55, 10, 0.5, 45, 8, 0.3),
		xgMove("13/11", -0.090, 53, 10, 0.5, 47, 9, 0.4),
	}
	gnMove := domain.CheckerMove{AnalysisEngine: "gammonNet", AnalysisDepth: "2-ply", Move: "6/4", Equity: -0.4,
		PlayerWinChance: 40, OpponentWinChance: 60}

	slot := 0
	save := func(what string, onRoll int, version string, a domain.PositionAnalysis) int64 {
		t.Helper()
		p := cubePos()
		p.DecisionType = domain.CheckerAction
		p.Dice = [2]int{2, 1}
		p.Score = [2]int{slot + 2, 4}
		slot++
		p.PlayerOnRoll = onRoll
		p.IndividuallyImported = true
		a.XGID = domain.EncodeXGID(&p) // says who was on roll; the stored row will not
		a.AnalysisType = "CheckerMove"
		a.AnalysisEngineVersion = version
		id, err := ps.Save(ctx, "", &p)
		if err != nil {
			t.Fatalf("Save %s: %v", what, err)
		}
		if err := as.Save(ctx, "", id, &a); err != nil {
			t.Fatalf("Save the analysis of %s: %v", what, err)
		}
		return id
	}
	view := func(moves []domain.CheckerMove) domain.PositionAnalysis {
		return domain.PositionAnalysis{CheckerAnalysis: &domain.CheckerAnalysis{Moves: append([]domain.CheckerMove(nil), moves...)}}
	}
	const pasted = "eXtreme Gammon Version: 2.19.211.pre-release, MET: Kazaross XG2"

	// The reversed paste later met gammonNet: its move sits in the merged
	// view and in a source of its own, neither to be traded.
	merged := view(append(append([]domain.CheckerMove(nil), reversed...), gnMove))
	merged.AllCheckerAnalyses = []domain.CheckerSourceAnalysis{
		{AnalysisEngine: "XG", AnalysisDepth: "4-ply", Moves: append([]domain.CheckerMove(nil), reversed...)},
		{AnalysisEngine: "gammonNet", AnalysisDepth: "2-ply", Moves: []domain.CheckerMove{gnMove}},
	}
	oldPaste := save("the old paste", domain.White, pasted, merged)
	sound := save("a sound paste", domain.White, pasted, view(right))
	bottom := save("a paste with the bottom player on roll", domain.Black, pasted, view(reversed))
	lone := save("a lone reversed move", domain.White, pasted, view(reversed[:1]))
	owned := save("a sound paste under the opponent's cube", domain.White, pasted, view(cubeOwned))
	mixed := view(reversed)
	mixed.AllCheckerAnalyses = []domain.CheckerSourceAnalysis{
		{AnalysisEngine: "XG", AnalysisDepth: "4-ply", Moves: append([]domain.CheckerMove(nil), reversed...)},
		{AnalysisEngine: "XG", AnalysisDepth: "2-ply", Moves: append([]domain.CheckerMove(nil), right...)},
	}
	twoPastes := save("a reversed paste beside a sound one", domain.White, pasted, mixed)
	imported := save("a match's position", domain.White, "XG", view(reversed))
	reached := save("a paste a match reaches", domain.White, pasted, view(reversed))

	mid, err := ms.Save(ctx, "", &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 9})
	if err != nil {
		t.Fatal(err)
	}
	gid, err := ms.CreateGame(ctx, "", &domain.Game{MatchID: mid, GameNumber: 1})
	if err != nil {
		t.Fatal(err)
	}
	for n, id := range []int64{imported, reached} {
		if _, err := ms.CreateMove(ctx, "", &domain.Move{GameID: gid, MoveNumber: int32(n + 1), MoveType: "checker", PositionID: id, Player: -1}); err != nil {
			t.Fatal(err)
		}
	}

	ids := func(cs []storage.XGSideCase) []int64 {
		out := []int64{}
		for _, c := range cs {
			out = append(out, c.PositionID)
		}
		return out
	}
	check := func(what string, rep storage.XGCheckerSidesReport, cand, amb, match []int64, healthy, n int) {
		t.Helper()
		if !equalIDs(ids(rep.Candidates), cand) || !equalIDs(ids(rep.Ambiguous), amb) ||
			!equalIDs(ids(rep.FromMatch), match) || rep.Healthy != healthy || rep.Swapped != n {
			t.Fatalf("%s: candidates %v ambiguous %v fromMatch %v healthy %d swapped %d; want %v %v %v %d %d",
				what, ids(rep.Candidates), ids(rep.Ambiguous), ids(rep.FromMatch), rep.Healthy, rep.Swapped,
				cand, amb, match, healthy, n)
		}
	}
	load := func(id int64) *domain.PositionAnalysis {
		t.Helper()
		a, err := as.Load(ctx, "", id)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	sameMoves := func(a, b []domain.CheckerMove) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].Move != b[i].Move || a[i].PlayerWinChance != b[i].PlayerWinChance ||
				a[i].OpponentGammonChance != b[i].OpponentGammonChance || a[i].PlayerBackgammonChance != b[i].PlayerBackgammonChance {
				return false
			}
		}
		return true
	}
	before := map[int64]*domain.PositionAnalysis{}
	for _, id := range []int64{sound, bottom, lone, owned, twoPastes, imported, reached} {
		before[id] = load(id)
	}

	amb := []int64{lone, owned, twoPastes}
	dry, err := storage.RepairXGCheckerSides(ctx, s, "", false)
	if err != nil {
		t.Fatal(err)
	}
	check("dry run", dry, []int64{oldPaste}, amb, []int64{reached}, 1, 0)
	if got := load(oldPaste).CheckerAnalysis.Moves[0].PlayerWinChance; got != reversed[0].PlayerWinChance {
		t.Fatalf("the dry run wrote: player wins %.2f%%", got)
	}

	applied, err := storage.RepairXGCheckerSides(ctx, s, "", true)
	if err != nil {
		t.Fatal(err)
	}
	check("apply", applied, []int64{oldPaste}, amb, []int64{reached}, 1, 1)
	got := load(oldPaste)
	if !sameMoves(got.CheckerAnalysis.Moves[:3], right) || !sameMoves(got.AllCheckerAnalyses[0].Moves, right) {
		t.Errorf("XG moves after the repair = %+v / %+v; want the player on roll's chances", got.CheckerAnalysis.Moves, got.AllCheckerAnalyses[0].Moves)
	}
	for _, m := range []domain.CheckerMove{got.CheckerAnalysis.Moves[3], got.AllCheckerAnalyses[1].Moves[0]} {
		if m.PlayerWinChance != gnMove.PlayerWinChance || m.OpponentWinChance != gnMove.OpponentWinChance {
			t.Errorf("gammonNet's move was traded: %+v", m)
		}
	}
	for id, was := range before {
		now := load(id)
		if !sameMoves(now.CheckerAnalysis.Moves, was.CheckerAnalysis.Moves) {
			t.Errorf("position %d was touched: %+v, was %+v", id, now.CheckerAnalysis.Moves, was.CheckerAnalysis.Moves)
		}
	}

	again, err := storage.RepairXGCheckerSides(ctx, s, "", true)
	if err != nil {
		t.Fatal(err)
	}
	check("second pass", again, []int64{}, amb, []int64{reached}, 2, 0)
	if got := load(oldPaste).CheckerAnalysis.Moves[0].PlayerWinChance; got != right[0].PlayerWinChance {
		t.Fatalf("the second pass traded again: player wins %.2f%%", got)
	}
}
