package gui

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// maxTransferPlanSplit bounds how many positions a transfer's preview sorts
// into added and already held: each one is read from its source and looked up
// in the destination by hash. A larger selection is counted, not sorted.
var maxTransferPlanSplit = 20 * ingest.MaxPlannedIDs

// TransferPlan is the preview of TransferToGroup for the same batches: the
// positions the selection carries, those the destination does not hold yet
// and those it holds already (Added and Held are -1 when the selection is
// too large to sort). A position two selections both carry counts once — but
// past the bound, where nothing is read but the plan: AtMost then says the
// total may count such a position twice. Two selections are two bases, or
// two parts of one (a tournament beside the positions a lot names, which a
// match of that tournament may play); one selection of one base is exact.
type TransferPlan struct {
	Positions int                 `json:"positions"`
	Added     int                 `json:"added"`
	Held      int                 `json:"held"`
	AtMost    bool                `json:"atMost"`
	Groups    []TransferPlanGroup `json:"groups"`
}

// TransferPlanGroup names, in one source group's library, the positions behind
// the plan's two counts, at most ingest.MaxPlannedIDs of each, so a count can
// open what it counts.
type TransferPlanGroup struct {
	Group int     `json:"group"`
	Added []int64 `json:"added"`
	Held  []int64 `json:"held"`
}

// PlanTransferToGroup previews TransferToGroup(dst, batches): the export plan
// of each batch, its positions sorted by whether dst holds their board.
// Nothing is written anywhere.
func (a *App) PlanTransferToGroup(dst int, batches []TransferBatch) (TransferPlan, error) {
	plan := TransferPlan{Groups: []TransferPlanGroup{}}
	a.libs.mu.Lock()
	dst, to, err := a.borrowLibraryLocked(dst)
	if err != nil {
		a.libs.mu.Unlock()
		return plan, err
	}
	defer to.Close()
	from := map[int]*database.Database{}
	for _, b := range batches {
		if b.Group == dst || b.empty() || from[b.Group] != nil {
			continue
		}
		_, d, err := a.borrowLibraryLocked(b.Group)
		if err != nil {
			a.libs.mu.Unlock()
			for _, d := range from {
				d.Close()
			}
			return plan, err
		}
		from[b.Group] = d
	}
	a.libs.mu.Unlock()
	defer func() {
		for _, d := range from {
			d.Close()
		}
	}()

	dstStore, _ := database.CurrentStore(to)
	if dstStore == nil {
		return plan, fmt.Errorf("no library open in group %d", dst)
	}
	ctx := context.Background()
	seen := map[uint64]bool{}
	split := true
	selections := 0
	byGroup := map[int]*TransferPlanGroup{}
	for _, b := range batches {
		src := from[b.Group]
		if src == nil {
			continue
		}
		g := byGroup[b.Group]
		if g == nil {
			g = &TransferPlanGroup{Group: b.Group, Added: []int64{}, Held: []int64{}}
			byGroup[b.Group] = g
		}
		for _, part := range b.parts() {
			opts, err := part.options()
			if err != nil {
				return plan, err
			}
			if database.SelectsNothing(opts) {
				continue
			}
			selections++
			if split, err = planPart(ctx, &plan, g, seen, split, src, dstStore, opts); err != nil {
				return plan, err
			}
		}
	}
	for _, b := range batches {
		if g := byGroup[b.Group]; g != nil {
			plan.Groups = append(plan.Groups, *g)
			delete(byGroup, b.Group)
		}
	}
	if !split {
		plan.Added, plan.Held = -1, -1
		plan.AtMost = selections > 1
	}
	return plan, nil
}

// planPart adds one export selection of src to the plan, from one walk of its
// export plan. Its positions are sorted while the plan stays under
// maxTransferPlanSplit; past it, they are only counted, and it says so.
func planPart(ctx context.Context, plan *TransferPlan, g *TransferPlanGroup, seen map[uint64]bool, split bool, src *database.Database, dst storage.Storage, opts database.ExportOptions) (bool, error) {
	all, err := database.PlanExportAllIDs(ctx, src, opts, ingest.PlanPositions)
	if err != nil {
		return split, err
	}
	if !split || plan.Positions+len(all) > maxTransferPlanSplit {
		plan.Positions += len(all)
		return false, nil
	}
	srcStore, _ := database.CurrentStore(src)
	if srcStore == nil {
		return split, fmt.Errorf("no library open in group %d", g.Group)
	}
	for start := 0; start < len(all); start += ingest.MaxPlannedIDs {
		page := all[start:min(start+ingest.MaxPlannedIDs, len(all))]
		positions, err := srcStore.Positions().LoadByIDs(ctx, "", page)
		if err != nil {
			return split, err
		}
		hashes := make([]uint64, 0, len(positions))
		ids := make([]int64, 0, len(positions))
		for i := range positions {
			z := storage.ZobristOf(&positions[i])
			if seen[z] {
				continue
			}
			seen[z] = true
			hashes = append(hashes, z)
			ids = append(ids, positions[i].ID)
		}
		held, err := dst.Positions().ExistsMany(ctx, "", hashes)
		if err != nil {
			return split, err
		}
		for i, z := range hashes {
			plan.Positions++
			if _, ok := held[z]; ok {
				plan.Held++
				if len(g.Held) < ingest.MaxPlannedIDs {
					g.Held = append(g.Held, ids[i])
				}
			} else {
				plan.Added++
				if len(g.Added) < ingest.MaxPlannedIDs {
					g.Added = append(g.Added, ids[i])
				}
			}
		}
	}
	return true, nil
}
