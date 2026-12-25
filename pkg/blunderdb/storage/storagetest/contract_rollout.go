package storagetest

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
	"github.com/kevung/blunderdb/pkg/blunderdb/searchquery"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// movesRollout is a finished checker rollout with s's Configuration, built by
// hand: the contract is about what is stored, not about the games.
func movesRollout(s rollout.Settings, best string, winChance float64) *rollout.Result {
	est := func(eq float64, jsd float64) rollout.Estimate {
		e := rollout.Estimate{Equity: eq, StdErr: 0.01, CI95: 0.0196, Games: s.MaxGames, JSD: jsd}
		e.Chances[0] = winChance
		return e
	}
	return &rollout.Result{
		Kind: rollout.KindMoves, EngineVersion: s.EngineVersion(), Settings: s, Signature: s.Signature(),
		Candidates: []rollout.Candidate{{Move: best, Estimate: est(0.2, 0)}, {Move: "24/23 13/10", Estimate: est(0.1, 3.5)}},
		Games:      s.MaxGames, Stop: rollout.StopMaxGames, CubefulBias: true,
	}
}

// testRolloutIsASecondAnalysis: a rollout lands beside an imported analysis
// and moves none of it — neither its entries nor the columns the search
// reads (ADR-0013, ADR-0060); a rerun of the same Configuration replaces it,
// another Configuration sits beside it; a cancelled one is refused.
func testRolloutIsASecondAnalysis(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	p := checkerPos()
	id, err := s.Positions().Save(ctx, "", &p)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	imported := &domain.PositionAnalysis{
		AnalysisType: "CheckerMove", AnalysisEngineVersion: "XG",
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: "8/5 6/5", Equity: 0.15, AnalysisEngine: "XG", AnalysisDepth: "XG Roller++", PlayerWinChance: 55},
		}},
	}
	if err := s.Analyses().Save(ctx, "", id, imported); err != nil {
		t.Fatalf("Save imported analysis: %v", err)
	}

	fast := rollout.Fast()
	if err := rollouts.Store(ctx, s, "", id, movesRollout(fast, "13/10 6/5", 0.80)); err != nil {
		t.Fatalf("Store: %v", err)
	}
	got, err := s.Analyses().Load(ctx, "", id)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if m := got.CheckerAnalysis.Moves; len(m) != 1 || m[0].Move != "8/5 6/5" || m[0].AnalysisEngine != "XG" {
		t.Errorf("imported entries moved: %+v", m)
	}
	if len(got.Rollouts) != 1 {
		t.Fatalf("rollouts: got %d, want 1", len(got.Rollouts))
	}
	r := got.Rollouts[0]
	if r.Signature != fast.Signature() || r.AnalysisEngine != fast.EngineVersion() || r.AnalysisDepth != fast.DepthLabel() ||
		r.Settings.MaxGames != fast.MaxGames || r.Kind != domain.RolloutKindMoves || !r.CubefulBias {
		t.Errorf("rollout configuration not kept: %+v", r)
	}
	if c := r.Candidates; len(c) != 2 || c[0].CI95 != 0.0196 || c[1].JSD != 3.5 || c[0].PlayerWinChance != 80 {
		t.Errorf("candidates not kept: %+v", c)
	}

	// The search still reads the imported analysis (55 % to win), not the
	// rollout (80 %).
	if ids := findQuery(t, s, "w>70"); len(ids) != 0 {
		t.Errorf("w>70 found %v: the rollout moved the imported columns", ids)
	}

	if err := rollouts.Store(ctx, s, "", id, movesRollout(fast, "13/10 6/5", 0.80)); err != nil {
		t.Fatalf("Store again: %v", err)
	}
	if err := rollouts.Store(ctx, s, "", id, movesRollout(rollout.Standard(), "13/10 6/5", 0.80)); err != nil {
		t.Fatalf("Store standard: %v", err)
	}
	list, err := rollouts.List(ctx, s, "", id)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Errorf("rollouts after a rerun and another Configuration: got %d, want 2", len(list))
	}

	cancelled := movesRollout(fast, "13/10 6/5", 0.8)
	cancelled.Stop = rollout.StopCancelled
	if err := rollouts.Store(ctx, s, "", id, cancelled); err == nil {
		t.Error("a cancelled rollout was stored")
	}

	// Saving the analysis again without its rollouts — what an import or the
	// GUI does — goes through the caller's merge; the plain Save replaces, so
	// the rollouts must ride along with whatever was loaded.
	got, _ = s.Analyses().Load(ctx, "", id)
	if err := s.Analyses().Save(ctx, "", id, got); err != nil {
		t.Fatalf("re-Save: %v", err)
	}
	if list, _ := rollouts.List(ctx, s, "", id); len(list) != 2 {
		t.Errorf("rollouts lost on a re-Save of the loaded analysis: %d", len(list))
	}
}

// testRolloutAloneFeedsTheSearch: a position whose only analysis is a rollout
// is found by the search through it, and the gap-filling sweep counts it as
// analysed, so it is not offered again.
func testRolloutAloneFeedsTheSearch(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	p := checkerPos()
	id, err := s.Positions().Save(ctx, "", &p)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	fast := rollout.Fast()
	if err := rollouts.Store(ctx, s, "", id, movesRollout(fast, "13/10 6/5", 0.80)); err != nil {
		t.Fatalf("Store: %v", err)
	}
	if ids := findQuery(t, s, "w>70"); len(ids) != 1 || ids[0] != id {
		t.Errorf("w>70: got %v, want [%d]", ids, id)
	}
	todo, err := rollouts.Gather(ctx, s, "", domain.SearchFilters{}, fast)
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	if len(todo) != 0 {
		t.Errorf("Gather offers %d position(s) already rolled out with this Configuration", len(todo))
	}
	if todo, _ := rollouts.Gather(ctx, s, "", domain.SearchFilters{}, rollout.Standard()); len(todo) != 1 {
		t.Errorf("Gather with another Configuration: got %d, want 1", len(todo))
	}
}

// testFormerRolloutIsKeptAndNotPlayedOn: a rollout gammonNet played, whose
// settings name no engine, is read as it was stored and stays gammonNet's: the
// same settings played by Grebe still find the position to do, and their rollout
// stands beside it, however few or many games either played.
func testFormerRolloutIsKeptAndNotPlayedOn(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	p := checkerPos()
	id, err := s.Positions().Save(ctx, "", &p)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	fast := rollout.Fast()
	former := fast
	former.Engine = ""
	const label = "blunderDB rollout v1 / gammonNet v1.8.1"
	old := movesRollout(former, "13/10 6/5", 0.80)
	old.EngineVersion = label
	old.Signature = label + strings.TrimPrefix(old.Signature, former.EngineVersion())
	if err := rollouts.Store(ctx, s, "", id, old); err != nil {
		t.Fatalf("Store: %v", err)
	}
	stored := func() []domain.RolloutAnalysis {
		t.Helper()
		list, err := rollouts.List(ctx, s, "", id)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		return list
	}
	before := stored()
	if len(before) != 1 || before[0].AnalysisEngine != label || before[0].Signature != old.Signature || before[0].Candidates[0].Move != "13/10 6/5" || before[0].Games != fast.MaxGames {
		t.Fatalf("the former rollout reads %+v", before)
	}

	if _, err := rollouts.Gather(ctx, s, "", domain.SearchFilters{}, former); err == nil {
		t.Error("Gather looks for positions to play without an engine")
	}
	if _, err := rollouts.GatherIDs(ctx, s, "", []int64{id}, former); err == nil {
		t.Error("GatherIDs looks for positions to play without an engine")
	}
	if todo, err := rollouts.Gather(ctx, s, "", domain.SearchFilters{}, fast); err != nil || len(todo) != 1 {
		t.Errorf("Gather: %d positions, %v; gammonNet's rollout passes for Grebe's", len(todo), err)
	}

	short := movesRollout(fast, "8/5 6/5", 0.6)
	short.Games = fast.MinGames
	if err := rollouts.Store(ctx, s, "", id, short); err != nil {
		t.Fatalf("Store Grebe's: %v", err)
	}
	after := stored()
	if len(after) != 2 {
		t.Fatalf("%d rollouts, want gammonNet's and Grebe's", len(after))
	}
	i := slices.IndexFunc(after, func(r domain.RolloutAnalysis) bool { return r.AnalysisEngine == label })
	if i < 0 || !reflect.DeepEqual(after[i], before[0]) {
		t.Errorf("the former rollout became %+v, was %+v", after, before[0])
	} else if after[1-i].AnalysisEngine != fast.EngineVersion() || after[1-i].Games != fast.MinGames {
		t.Errorf("Grebe's rollout reads %+v", after[1-i])
	}
}

func findQuery(t *testing.T, s storage.Storage, q string) []int64 {
	t.Helper()
	f, _ := searchquery.Parse(q)
	var ids []int64
	for pos, err := range s.Search().Find(context.Background(), "", f, storage.ListOpts{}) {
		if err != nil {
			t.Fatalf("Find(%q): %v", q, err)
		}
		ids = append(ids, pos.ID)
	}
	return ids
}

// testConcurrentRolloutsAllKept: rollouts of different Configurations stored
// at once on one position all stay — each Store reads and writes the analysis
// in one guarded transaction, so none writes over a row another just changed.
func testConcurrentRolloutsAllKept(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	p := checkerPos()
	id, err := s.Positions().Save(ctx, "", &p)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	const writers = 8
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			set := rollout.Fast()
			set.Seed = uint64(i + 1)
			errs <- rollouts.Store(ctx, s, "", id, movesRollout(set, "13/10 6/5", 0.8))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Store: %v", err)
		}
	}
	got, err := s.Analyses().Load(ctx, "", id)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Rollouts) != writers {
		t.Errorf("%d rollouts kept of %d stored at once", len(got.Rollouts), writers)
	}
}

// testRepairCrawfordMergeKeepsRollouts: when the Crawford repair folds a
// stale row into its stored twin, the twin's analysis wins but the stale
// row's rollouts move over beside it (ADR-0060 §8).
func testRepairCrawfordMergeKeepsRollouts(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	twinID, staleID := crawfordTwins(t, s)
	fast := rollout.Fast()
	if err := rollouts.Store(ctx, s, "", staleID, movesRollout(fast, "8/5 6/5", 0.5)); err != nil {
		t.Fatalf("Store rollout: %v", err)
	}

	if _, err := s.Positions().RepairCrawfordSentinel(ctx, ""); err != nil {
		t.Fatalf("RepairCrawfordSentinel: %v", err)
	}
	a, err := s.Analyses().Load(ctx, "", twinID)
	if err != nil {
		t.Fatalf("Load twin analysis: %v", err)
	}
	if len(a.Rollouts) != 1 || a.Rollouts[0].Signature != fast.Signature() {
		t.Errorf("twin's rollouts after the merge: %+v", a.Rollouts)
	}
	if a.CheckerAnalysis == nil || len(a.CheckerAnalysis.Moves) != 1 || a.CheckerAnalysis.Moves[0].AnalysisEngine != "XG" {
		t.Errorf("twin's own analysis did not win: %+v", a.CheckerAnalysis)
	}
}

// crawfordTwins stores a position at the post-Crawford score with an imported
// analysis (the twin) and the same position stored at the stale Crawford
// sentinel (the stale row), played in a post-Crawford game: the repair folds
// the stale row into the twin.
func crawfordTwins(t *testing.T, s storage.Storage) (twinID, staleID int64) {
	t.Helper()
	ctx := context.Background()
	ps, ms := s.Positions(), s.Matches()

	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7, MatchHash: "crawford-rollouts"}
	matchID, err := ms.Save(ctx, "", &m)
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	var postCrawfordGame int64
	for i, initial := range [2][2]int32{{6, 2}, {6, 3}} {
		g := domain.Game{MatchID: matchID, GameNumber: int32(i + 1), InitialScore: initial}
		if postCrawfordGame, err = ms.CreateGame(ctx, "", &g); err != nil {
			t.Fatalf("CreateGame %d: %v", i+1, err)
		}
	}
	twin := statsDecisionPos(t, 0)
	twin.Score = [2]int{domain.PostCrawford, 4}
	twinID, err = ps.Save(ctx, "", &twin)
	if err != nil {
		t.Fatalf("Save twin: %v", err)
	}
	stale := statsDecisionPos(t, 0)
	stale.Score = [2]int{domain.Crawford, 4}
	staleID, err = ps.Save(ctx, "", &stale)
	if err != nil || staleID == twinID {
		t.Fatalf("Save stale: %d, %v", staleID, err)
	}
	mv := domain.Move{GameID: postCrawfordGame, MoveNumber: 1, MoveType: "checker",
		PositionID: staleID, Player: 1, Dice: [2]int32{3, 1}, CheckerMove: "8/5 6/5"}
	if _, err := ms.CreateMove(ctx, "", &mv); err != nil {
		t.Fatalf("CreateMove: %v", err)
	}

	imported := domain.PositionAnalysis{PositionID: int(twinID), AnalysisType: "CheckerMove",
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{{Move: "8/5 6/5", Equity: 0.1, AnalysisEngine: "XG", AnalysisDepth: "XG Roller++"}}}}
	if err := s.Analyses().Save(ctx, "", twinID, &imported); err != nil {
		t.Fatalf("Save twin analysis: %v", err)
	}
	return twinID, staleID
}

// testImportMergeAndRolloutsAllKept: an import folding fragments into an
// analysis (AnalysisStore.Merge, in its own transaction) and rollouts stored
// on the same position at the same moment lose nothing of each other — the
// import's entries and every rollout are all there at the end.
func testImportMergeAndRolloutsAllKept(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	p := checkerPos()
	id, err := s.Positions().Save(ctx, "", &p)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	moves := []string{"8/5 6/5", "13/10 6/5", "24/21 13/10", "13/7", "24/18", "8/2 6/2", "13/8 13/10", "24/20 13/10"}
	var wg sync.WaitGroup
	errs := make(chan error, 2*len(moves))
	for i, move := range moves {
		wg.Add(2)
		go func() {
			defer wg.Done()
			set := rollout.Fast()
			set.Seed = uint64(i + 1)
			errs <- rollouts.Store(ctx, s, "", id, movesRollout(set, "13/10 6/5", 0.8))
		}()
		go func() {
			defer wg.Done()
			tx, err := s.BeginTx(ctx)
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := tx.Analyses().Merge(ctx, "", id, nil, func(a *domain.PositionAnalysis) *domain.PositionAnalysis {
				if a == nil {
					a = &domain.PositionAnalysis{AnalysisType: "CheckerMove"}
				}
				if a.CheckerAnalysis == nil {
					a.CheckerAnalysis = &domain.CheckerAnalysis{}
				}
				a.AnalysisType = "CheckerMove"
				a.CheckerAnalysis.Moves = append(a.CheckerAnalysis.Moves, domain.CheckerMove{Move: move, Equity: 0.1, AnalysisEngine: "XG"})
				return a
			}); err != nil {
				errs <- err
				return
			}
			errs <- tx.Commit()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent write: %v", err)
		}
	}
	got, err := s.Analyses().Load(ctx, "", id)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Rollouts) != len(moves) {
		t.Errorf("%d rollouts kept of %d stored", len(got.Rollouts), len(moves))
	}
	if got.CheckerAnalysis == nil || len(got.CheckerAnalysis.Moves) != len(moves) {
		t.Errorf("import entries kept: %+v, want %d", got.CheckerAnalysis, len(moves))
	}
}
