package gui

import (
	"path/filepath"
	"testing"
)

// The preview sorts the selection's positions by what the destination holds,
// and agrees with the transfer it previews: before the copy every position
// is added, after it every one is already there. A Whole batch carries the
// source's whole library, matches included.
func TestPlanTransferToGroup_AgreesWithTheWholeTransfer(t *testing.T) {
	a, _ := twoGroups(t)
	if s, err := a.ImportFilesIn(1, []string{filepath.Join("..", "..", "testdata", "test.mat")}, "test"); err != nil || s.Succeeded != 1 {
		t.Fatalf("import into A: %+v, %v", s, err)
	}
	before := countsOf(t, a, 1)
	whole := []TransferBatch{{Group: 1, Whole: true}}

	plan, err := a.PlanTransferToGroup(2, whole)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Positions != before.positions || plan.Added != before.positions || plan.Held != 0 {
		t.Fatalf("plan before the copy: %+v, want %d positions all added", plan, before.positions)
	}
	if len(plan.Groups) != 1 || plan.Groups[0].Group != 1 || len(plan.Groups[0].Added) != before.positions {
		t.Fatalf("plan ids: %+v", plan.Groups)
	}

	sum, err := a.TransferToGroup(2, whole)
	if err != nil || len(sum.Errors) != 0 || sum.Positions != plan.Added {
		t.Fatalf("whole transfer: %+v, %v; plan said %d added", sum, err, plan.Added)
	}
	if got := countsOf(t, a, 2); got != before {
		t.Fatalf("B after the whole copy holds %+v, want A's %+v", got, before)
	}

	plan, err = a.PlanTransferToGroup(2, whole)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Added != 0 || plan.Held != before.positions {
		t.Fatalf("plan after the copy: %+v, want %d all held", plan, before.positions)
	}
}

// A batch of the destination itself has nothing to preview.
func TestPlanTransferToGroup_SkipsTheDestinationsOwnBatch(t *testing.T) {
	a, _ := twoGroups(t)
	plan, err := a.PlanTransferToGroup(1, []TransferBatch{{Group: 1, Whole: true}})
	if err != nil || plan.Positions != 0 || len(plan.Groups) != 0 {
		t.Fatalf("plan of a self copy: %+v, %v", plan, err)
	}
}

// Past the bound the plan reads no position: it counts them, exactly for one
// base, and says it did not sort them.
func TestPlanTransferToGroup_PastTheBoundCountsWithoutSorting(t *testing.T) {
	a, _ := twoGroups(t)
	if s, err := a.ImportFilesIn(1, []string{filepath.Join("..", "..", "testdata", "test.mat")}, "test"); err != nil || s.Succeeded != 1 {
		t.Fatalf("import into A: %+v, %v", s, err)
	}
	before := countsOf(t, a, 1)
	saved := maxTransferPlanSplit
	maxTransferPlanSplit = before.positions - 1
	t.Cleanup(func() { maxTransferPlanSplit = saved })

	plan, err := a.PlanTransferToGroup(2, []TransferBatch{{Group: 1, Whole: true}})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Positions != before.positions || plan.Added != -1 || plan.Held != -1 || plan.AtMost {
		t.Fatalf("plan past the bound: %+v, want %d positions counted, not sorted, exact", plan, before.positions)
	}
}

// One base giving two selections — a tournament beside the positions a lot
// names — may carry a position twice: past the bound its count is a ceiling.
func TestPlanTransferToGroup_PastTheBoundTwoSelectionsOfOneBaseAreACeiling(t *testing.T) {
	a, _ := twoGroups(t)
	if s, err := a.ImportFilesIn(1, []string{filepath.Join("..", "..", "testdata", "test.mat")}, "test"); err != nil || s.Succeeded != 1 {
		t.Fatalf("import into A: %+v, %v", s, err)
	}
	saved := maxTransferPlanSplit
	maxTransferPlanSplit = 0
	t.Cleanup(func() { maxTransferPlanSplit = saved })

	plan, err := a.PlanTransferToGroup(2, []TransferBatch{{Group: 1, PositionIDs: []int64{1}, TournamentIDs: []int64{1}}})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Added != -1 || !plan.AtMost {
		t.Fatalf("plan of two selections past the bound: %+v, want a ceiling", plan)
	}
}

// Families left behind narrow the copy and its preview alike: the whole base
// without its matches still carries every position (a whole library stays
// one), and a lot naming only a match, matches left behind, plans and copies
// nothing. An unknown family is refused before anything is written.
func TestTransferToGroup_LeavesTheFamiliesBehind(t *testing.T) {
	a, _ := twoGroups(t)
	if s, err := a.ImportFilesIn(1, []string{filepath.Join("..", "..", "testdata", "test.mat")}, "test"); err != nil || s.Succeeded != 1 {
		t.Fatalf("import into A: %+v, %v", s, err)
	}
	before := countsOf(t, a, 1)
	matchOnly := []TransferBatch{{Group: 1, MatchIDs: everything(t, a, 1).MatchIDs[:1], Without: []string{"matches"}}}
	plan, err := a.PlanTransferToGroup(2, matchOnly)
	if err != nil || plan.Positions != 0 {
		t.Fatalf("plan of a match left behind: %+v, %v", plan, err)
	}
	if sum, err := a.TransferToGroup(2, matchOnly); err != nil || len(sum.Errors) != 0 || sum.Positions != 0 || sum.Matches != 0 {
		t.Fatalf("copy of a match left behind: %+v, %v", sum, err)
	}

	if _, err := a.TransferToGroup(2, []TransferBatch{{Group: 1, Whole: true, Without: []string{"nope"}}}); err == nil {
		t.Fatal("an unknown family was accepted")
	}
	if _, err := a.PlanTransferToGroup(2, []TransferBatch{{Group: 1, Whole: true, Without: []string{"nope"}}}); err == nil {
		t.Fatal("an unknown family was planned")
	}

	whole := []TransferBatch{{Group: 1, Whole: true, Without: []string{"matches", "tournaments"}}}
	plan, err = a.PlanTransferToGroup(2, whole)
	if err != nil || plan.Added != before.positions {
		t.Fatalf("plan without matches: %+v, %v, want %d added", plan, err, before.positions)
	}
	if sum, err := a.TransferToGroup(2, whole); err != nil || len(sum.Errors) != 0 || sum.Matches != 0 {
		t.Fatalf("copy without matches: %+v, %v", sum, err)
	}
	if got := countsOf(t, a, 2); got.positions != before.positions || got.matches != 0 {
		t.Fatalf("B holds %+v, want %d positions and no match", got, before.positions)
	}
}

// A tournament carries its matches even with the matches family left behind
// (TransferFamily.CarriedBy): the export plan announces them and the copy
// brings them, for a lot naming the tournament as for the whole base.
func TestTransferToGroup_ATournamentCarriesTheMatchesLeftBehind(t *testing.T) {
	for _, tc := range []struct {
		name  string
		batch func(tid int64) TransferBatch
	}{
		{"lot", func(tid int64) TransferBatch { return TransferBatch{Group: 1, TournamentIDs: []int64{tid}} }},
		{"whole", func(int64) TransferBatch { return TransferBatch{Group: 1, Whole: true} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := twoGroups(t)
			tid, matches := tournamentInA(t, a)
			b := tc.batch(tid)
			b.Without = []string{"matches"}
			opts, err := b.options()
			if err != nil {
				t.Fatal(err)
			}
			plan, err := libraryOf(t, a, 1).PlanExport(opts)
			if err != nil || plan.Matches != len(matches) {
				t.Fatalf("plan: %d matches, %v; want %d", plan.Matches, err, len(matches))
			}
			sum, err := a.TransferToGroup(2, []TransferBatch{b})
			if err != nil || len(sum.Errors) != 0 || sum.Matches != plan.Matches {
				t.Fatalf("copy: %+v, %v; the plan said %d matches", sum, err, plan.Matches)
			}
		})
	}
}
