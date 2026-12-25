package evalmap

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// A map asked again, and every shallower map its phases passed through, is
// served without a search and is, bit for bit, the map computed fresh.
func TestCache_RollMapServesEveryTierBitForBit(t *testing.T) {
	ctx := context.Background()
	for _, xgid := range []string{shortBearoffXGID, ownedCubeMatchXGID} {
		pos := decode(t, xgid)
		cache := NewCache(DefaultCacheBytes)
		first, err := cache.RollMap(ctx, "", pos, nil, at(t, 2), LocalExec(0, at(t, 2)), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, ply := range []int{2, 1, 0} {
			got, err := cache.RollMap(ctx, "", pos, nil, at(t, ply), refusingExec(t), nil)
			if err != nil {
				t.Fatal(err)
			}
			fresh := rollMap(t, pos, ply)
			if !sameRollMap(got, fresh) {
				t.Fatalf("%s: cached %d-ply map %+v, fresh %+v", xgid, ply, got, fresh)
			}
			if ply == 2 && !sameRollMap(got, first) {
				t.Fatalf("%s: the map served again differs from the one computed", xgid)
			}
		}
	}
}

// A deeper request starts from the deepest phase held: the rows arrive at
// once, then only the missing phase is searched.
func TestCache_RollMapResumesFromTheDeepestPhaseHeld(t *testing.T) {
	ctx := context.Background()
	pos := decode(t, shortBearoffXGID)
	cache := NewCache(DefaultCacheBytes)
	if _, err := cache.RollMap(ctx, "", pos, nil, at(t, 1), LocalExec(0, at(t, 1)), nil); err != nil {
		t.Fatal(err)
	}
	var phases atomic.Int32
	var plies []int
	got, err := cache.RollMap(ctx, "", pos, nil, at(t, 2), countingExec(at(t, 2), &phases), func(_ int, r RollMapRow) {
		plies = append(plies, r.Ply)
	})
	if err != nil {
		t.Fatal(err)
	}
	if phases.Load() != 1 {
		t.Fatalf("%d phases searched, want only the 2-ply one", phases.Load())
	}
	if len(plies) != 2*NumRolls || plies[0] != 1 || plies[len(plies)-1] != 2 {
		t.Fatalf("rows arrived at plies %v, want 21 at 1 then 21 at 2", plies)
	}
	fresh := rollMap(t, pos, 2)
	if !sameRollMap(got, fresh) {
		t.Fatal("a map resumed from a held phase differs from the map computed fresh")
	}
}

// Every part of the key keeps its own entry: scope, settings, the
// position's game. Its provenance does not.
func TestCache_KeySeparatesWhatChangesAValue(t *testing.T) {
	pos := decode(t, busyMatchXGID)
	cache := NewCache(DefaultCacheBytes)
	ctx := context.Background()
	if _, err := cache.RollMap(ctx, "tenant-a", pos, nil, at(t, 0), LocalExec(0, at(t, 0)), nil); err != nil {
		t.Fatal(err)
	}

	other := pos
	other.Board.Bearoff[0]++
	other.Board.Points[6].Checkers--

	misses := map[string]func(CellExec) error{
		"another tenant": func(e CellExec) error {
			_, err := cache.RollMap(ctx, "tenant-b", pos, nil, at(t, 0), e, nil)
			return err
		},
		"another pruning width": func(e CellExec) error {
			narrow := at(t, 0)
			narrow.PruneK = 3
			_, err := cache.RollMap(ctx, "tenant-a", pos, nil, narrow, e, nil)
			return err
		},
		"another position": func(e CellExec) error {
			_, err := cache.RollMap(ctx, "tenant-a", other, nil, at(t, 0), e, nil)
			return err
		},
		"another Jacoby rule": func(e CellExec) error {
			p := pos
			p.HasJacoby = 1 - p.HasJacoby
			_, err := cache.RollMap(ctx, "tenant-a", p, nil, at(t, 0), e, nil)
			return err
		},
	}
	for name, run := range misses {
		var phases atomic.Int32
		if err := run(countingExec(at(t, 0), &phases)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if phases.Load() != 1 {
			t.Fatalf("%s was served from the cache", name)
		}
	}

	withID := pos
	withID.ID, withID.Flagged, withID.IndividuallyImported = 42, true, true
	withID.Dice = [2]int{3, 1} // a roll map ignores the dice
	// The engine values with its own table, whatever the library's is.
	met := loadMET(t, "Rockwell-Kazaross.xml")
	if _, err := cache.RollMap(ctx, "tenant-a", withID, met, at(t, 0), refusingExec(t), nil); err != nil {
		t.Fatal(err)
	}
}

// The score map, checker and cube: every tier held is the map computed fresh.
func TestCache_ScoreMapServesEveryTierBitForBit(t *testing.T) {
	ctx := context.Background()
	for _, xgid := range []string{scoreMapCheckerXGID, ownedCubeMatchXGID} {
		pos := decode(t, xgid)
		const length = 3
		cache := NewCache(DefaultCacheBytes)
		if _, err := cache.ScoreMap(ctx, "", pos, nil, length, at(t, 2), LocalExec(0, at(t, 2)), nil); err != nil {
			t.Fatal(err)
		}
		held := []int{2, 1, 0}
		if xgid == ownedCubeMatchXGID {
			held = []int{2, 0} // a cube map has no level between
		}
		for _, ply := range held {
			got, err := cache.ScoreMap(ctx, "", pos, nil, length, at(t, ply), refusingExec(t), nil)
			if err != nil {
				t.Fatal(err)
			}
			fresh := scoreMap(t, pos, length, ply)
			if !sameScoreMap(got, fresh) {
				t.Fatalf("%s: cached %d-ply score map differs from the fresh one", xgid, ply)
			}
		}
		var phases atomic.Int32
		if _, err := cache.ScoreMap(ctx, "", pos, nil, length+1, at(t, 0), countingExec(at(t, 0), &phases), nil); err != nil {
			t.Fatal(err)
		}
		if phases.Load() != 1 {
			t.Fatal("another match length was served from the cache")
		}
	}
}

// A phase cut short is not kept: the next call searches it.
func TestCache_CancelledPhaseIsNotKept(t *testing.T) {
	pos := decode(t, openingXGID)
	cache := NewCache(DefaultCacheBytes)
	ctx, cancel := context.WithCancel(context.Background())
	_, err := cache.RollMap(ctx, "", pos, nil, at(t, 1), LocalExec(1, at(t, 1)), func(_ int, r RollMapRow) {
		if r.Ply == 1 {
			cancel()
		}
	})
	if err == nil {
		t.Fatal("the cancelled map returned no error")
	}
	if cache.Len() != 1 {
		t.Fatalf("%d phases held, want the 0-ply one only", cache.Len())
	}
}

// The budget bounds the cache: old entries go first.
func TestCache_BudgetEvictsTheLeastRecentlyUsed(t *testing.T) {
	ctx := context.Background()
	pos := decode(t, openingXGID)
	one := NewCache(DefaultCacheBytes)
	if _, err := one.RollMap(ctx, "a", pos, nil, at(t, 0), LocalExec(0, at(t, 0)), nil); err != nil {
		t.Fatal(err)
	}
	cache := NewCache(3 * one.used)
	scopes := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	for _, s := range scopes {
		if _, err := cache.RollMap(ctx, s, pos, nil, at(t, 0), LocalExec(0, at(t, 0)), nil); err != nil {
			t.Fatal(err)
		}
	}
	if cache.used > cache.budget {
		t.Fatalf("%d bytes held over a budget of %d", cache.used, cache.budget)
	}
	if n := cache.Len(); n == 0 || n == len(scopes) {
		t.Fatalf("%d entries held, want some evicted", n)
	}
	at0 := rollMapPhases(at(t, 0))[0].settings
	if _, ok := cache.rows(rollMapKey("a", pos, nil, at0)); ok {
		t.Fatal("the oldest entry survived")
	}
}

// skippingExec runs every cell but the first: a phase short of an answer.
func skippingExec(t *testing.T) CellExec {
	ev := evaluator(t, at(t, 0))
	return func(n int, cell func(int, analyst.Evaluator)) error {
		for i := 1; i < n; i++ {
			cell(i, ev)
		}
		return nil
	}
}

// A phase short of a row or a cell returns what it has, but is not kept.
func TestCache_IncompletePhaseIsNotKept(t *testing.T) {
	ctx := context.Background()
	cache := NewCache(DefaultCacheBytes)
	if _, err := cache.RollMap(ctx, "", decode(t, openingXGID), nil, at(t, 0), skippingExec(t), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.ScoreMap(ctx, "", decode(t, scoreMapCheckerXGID), nil, 3, at(t, 0), skippingExec(t), nil); err != nil {
		t.Fatal(err)
	}
	if n := cache.Len(); n != 0 {
		t.Fatalf("%d incomplete phases kept, want none", n)
	}
}

// A map handed out shares nothing with the cache: changing it changes no
// later answer.
func TestCache_ServedMapsAreCopies(t *testing.T) {
	ctx := context.Background()
	cache := NewCache(DefaultCacheBytes)

	rollPos := decode(t, ownedCubeMatchXGID)
	computed, err := cache.RollMap(ctx, "", rollPos, nil, at(t, 0), LocalExec(0, at(t, 0)), nil)
	if err != nil {
		t.Fatal(err)
	}
	served, err := cache.RollMap(ctx, "", rollPos, nil, at(t, 0), refusingExec(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if served.Rows[0].MarketLost == nil {
		t.Fatal("the fixture has no market to lose")
	}
	want := *served.Rows[0].MarketLost
	*computed.Rows[0].MarketLost = !want
	*served.Rows[0].MarketLost = !want
	again, err := cache.RollMap(ctx, "", rollPos, nil, at(t, 0), refusingExec(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if *again.Rows[0].MarketLost != want {
		t.Fatal("changing a roll map handed out changed the cache")
	}

	scorePos := decode(t, scoreMapCheckerXGID)
	first, err := cache.ScoreMap(ctx, "", scorePos, nil, 3, at(t, 0), LocalExec(0, at(t, 0)), nil)
	if err != nil {
		t.Fatal(err)
	}
	k := slices.IndexFunc(first.Cells, func(c ScoreMapCell) bool { return c.Gap != nil })
	if k < 0 {
		t.Fatal("the fixture has no cell with two plays")
	}
	gap := *first.Cells[k].Gap
	*first.Cells[k].Gap = gap + 1
	second, err := cache.ScoreMap(ctx, "", scorePos, nil, 3, at(t, 0), refusingExec(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	*second.Cells[k].Gap = gap + 2
	third, err := cache.ScoreMap(ctx, "", scorePos, nil, 3, at(t, 0), refusingExec(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !same(*third.Cells[k].Gap, gap) {
		t.Fatal("changing a score map handed out changed the cache")
	}
}
