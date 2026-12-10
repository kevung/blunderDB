package storagetest

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testRepairXGCubeSides pins the repair of XG cube analyses pasted with O on
// roll while the parser still put the opponent's chances on Player's side:
// the swapped paste is listed then swapped, a sound paste, a match's
// position and an undecidable one are never touched, and a second pass finds
// nothing.
func testRepairXGCubeSides(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ps, as, ms := s.Positions(), s.Analyses(), s.Matches()

	// Player on roll wins 70.10% (G 20.00, B 1.00) against 29.90% (G 5.00, B 0.20).
	right := domain.DoublingCubeAnalysis{AnalysisEngine: "XG", AnalysisDepth: "XG Roller++",
		PlayerWinChances: 70.1, PlayerGammonChances: 20, PlayerBackgammonChances: 1,
		OpponentWinChances: 29.9, OpponentGammonChances: 5, OpponentBackgammonChances: 0.2,
		CubelessNoDoubleEquity: 0.555, CubelessDoubleEquity: 1.11, CubefulNoDoubleEquity: 0.6}
	swapped := right
	swapped.PlayerWinChances, swapped.OpponentWinChances = right.OpponentWinChances, right.PlayerWinChances
	swapped.PlayerGammonChances, swapped.OpponentGammonChances = right.OpponentGammonChances, right.PlayerGammonChances
	swapped.PlayerBackgammonChances, swapped.OpponentBackgammonChances = right.OpponentBackgammonChances, right.PlayerBackgammonChances
	// Won less often than lost, yet worth more than zero through its gammons:
	// read sound by one witness and swapped by the other.
	split := domain.DoublingCubeAnalysis{AnalysisEngine: "XG",
		PlayerWinChances: 52, PlayerGammonChances: 5, OpponentWinChances: 48, OpponentGammonChances: 20,
		CubelessNoDoubleEquity: 0.05}

	save := func(what string, slot int, onRoll int, version string, d domain.DoublingCubeAnalysis) int64 {
		t.Helper()
		p := cubePos()
		p.Score = [2]int{slot + 2, 4}
		p.PlayerOnRoll = onRoll
		p.IndividuallyImported = true
		xgid := domain.EncodeXGID(&p) // says who was on roll; the stored row will not
		id, err := ps.Save(ctx, "", &p)
		if err != nil {
			t.Fatalf("Save %s: %v", what, err)
		}
		a := &domain.PositionAnalysis{XGID: xgid, AnalysisType: "DoublingCube", AnalysisEngineVersion: version,
			DoublingCubeAnalysis: &d, AllCubeAnalyses: []domain.DoublingCubeAnalysis{d}}
		if err := as.Save(ctx, "", id, a); err != nil {
			t.Fatalf("Save the analysis of %s: %v", what, err)
		}
		return id
	}
	const pasted = "eXtreme Gammon Version: 2.19.211.pre-release"
	oldPaste := save("the old paste", 0, domain.White, pasted, swapped)
	sound := save("a sound paste", 1, domain.White, pasted, right)
	xOnRoll := save("a paste with X on roll", 2, domain.Black, pasted, swapped)
	unclear := save("an undecidable paste", 3, domain.White, pasted, split)
	imported := save("a match's position", 4, domain.White, "XG", swapped)
	reached := save("a paste a match reaches", 5, domain.White, pasted, swapped)

	mid, err := ms.Save(ctx, "", &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
	if err != nil {
		t.Fatal(err)
	}
	gid, err := ms.CreateGame(ctx, "", &domain.Game{MatchID: mid, GameNumber: 1})
	if err != nil {
		t.Fatal(err)
	}
	for n, id := range []int64{imported, reached} {
		if _, err := ms.CreateMove(ctx, "", &domain.Move{GameID: gid, MoveNumber: int32(n + 1), MoveType: "cube", PositionID: id, Player: -1}); err != nil {
			t.Fatal(err)
		}
	}

	ids := func(cs []storage.XGCubeSideCase) []int64 {
		out := []int64{}
		for _, c := range cs {
			out = append(out, c.PositionID)
		}
		return out
	}
	check := func(what string, rep storage.XGCubeSidesReport, cand, amb, match []int64, healthy, n int) {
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
	before := map[int64]*domain.PositionAnalysis{}
	for _, id := range []int64{sound, xOnRoll, unclear, imported, reached} {
		before[id] = load(id)
	}

	dry, err := storage.RepairXGCubeSides(ctx, s, "", false)
	if err != nil {
		t.Fatal(err)
	}
	check("dry run", dry, []int64{oldPaste}, []int64{unclear}, []int64{reached}, 1, 0)
	if got := load(oldPaste).DoublingCubeAnalysis.PlayerWinChances; got != swapped.PlayerWinChances {
		t.Fatalf("the dry run wrote: player wins %.2f%%", got)
	}

	applied, err := storage.RepairXGCubeSides(ctx, s, "", true)
	if err != nil {
		t.Fatal(err)
	}
	check("apply", applied, []int64{oldPaste}, []int64{unclear}, []int64{reached}, 1, 1)
	got := load(oldPaste)
	for i, d := range append([]domain.DoublingCubeAnalysis{*got.DoublingCubeAnalysis}, got.AllCubeAnalyses...) {
		if d.PlayerWinChances != right.PlayerWinChances || d.OpponentGammonChances != right.OpponentGammonChances ||
			d.PlayerBackgammonChances != right.PlayerBackgammonChances || d.CubelessNoDoubleEquity != right.CubelessNoDoubleEquity {
			t.Errorf("entry %d after the repair = %+v; want the player on roll's chances %+v", i, d, right)
		}
	}
	for id, was := range before {
		now := load(id)
		if *now.DoublingCubeAnalysis != *was.DoublingCubeAnalysis {
			t.Errorf("position %d was touched: %+v, was %+v", id, *now.DoublingCubeAnalysis, *was.DoublingCubeAnalysis)
		}
	}

	again, err := storage.RepairXGCubeSides(ctx, s, "", true)
	if err != nil {
		t.Fatal(err)
	}
	check("second pass", again, []int64{}, []int64{unclear}, []int64{reached}, 2, 0)
}
