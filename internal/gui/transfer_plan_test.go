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
