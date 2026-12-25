package evalmap

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// prefetchParent is the opening's 1-ply map: the rows a prefetch descends.
func prefetchParent(t *testing.T) (domain.Position, []RollMapRow) {
	t.Helper()
	pos := decode(t, openingXGID)
	m := rollMap(t, pos, 1)
	return pos, m.Rows
}

func childOf(t *testing.T, pos domain.Position, r RollMapRow) domain.Position {
	t.Helper()
	child, err := PositionAfterPlay(pos, r.Die1, r.Die2, r.Move)
	if err != nil {
		t.Fatal(err)
	}
	return child
}

// The oracle, on the desktop's executor: a descent after a prefetch is served
// without a search and is, bit for bit, the map computed fresh — every child
// at 0 and 1 ply, the child looked at at 2 ply, and no other child past 1 ply;
// a child not looked at, asked at 2 ply as the display asks it, replays its
// held phase and searches only the 2-ply one.
func TestPrefetcher_DescentIsTheFreshMapBitForBit(t *testing.T) {
	pos, rows := prefetchParent(t)
	const focus = 4
	// The 2-ply children are the slow part; the 1-ply prefetch exercises the
	// same paths.
	ply := 2
	if testing.Short() {
		ply = 1
	}
	cache := NewCache(DefaultCacheBytes)
	p := NewPrefetcher(cache, "", BackgroundExec, nil)
	var mu sync.Mutex
	held := map[[2]int]bool{}
	<-p.Start(context.Background(), PrefetchRequest{Pos: pos, Rows: rows, Settings: at(t, ply), Focus: focus}, func(i, ply int) {
		mu.Lock()
		held[[2]int{i, ply}] = true
		mu.Unlock()
	})
	want := 2 * NumRolls
	if ply == 2 {
		want++
	}
	if len(held) != want || !held[[2]int{focus, ply}] {
		t.Fatalf("progress %v, want every child at 0 and 1 ply and the focus at 2", held)
	}

	for i, r := range rows {
		child := childOf(t, pos, r)
		plies := []int{0, 1}
		if i == focus && ply == 2 {
			plies = append(plies, 2)
		}
		for _, ply := range plies {
			got, err := cache.RollMap(context.Background(), "", child, nil, at(t, ply), refusingExec(t), nil)
			if err != nil {
				t.Fatal(err)
			}
			fresh := rollMap(t, child, ply)
			if !sameRollMap(got, fresh) {
				t.Fatalf("row %d: the prefetched %d-ply map differs from the fresh one", i, ply)
			}
		}
		if i != focus {
			if _, ok := cache.rows(rollMapKey("", child, nil, rollMapPhases(at(t, 2))[2].settings)); ok {
				t.Fatalf("row %d is not looked at, yet its 2-ply map was prefetched", i)
			}
		}
	}
	if ply < 2 {
		return
	}

	other := childOf(t, pos, rows[(focus+1)%NumRolls])
	var phases atomic.Int32
	var plies []int
	got, err := cache.RollMap(context.Background(), "", other, nil, at(t, 2), countingExec(at(t, 2), &phases), func(_ int, r RollMapRow) {
		plies = append(plies, r.Ply)
	})
	if err != nil {
		t.Fatal(err)
	}
	if phases.Load() != 1 {
		t.Fatalf("%d phases searched for a prefetched child, want only the 2-ply one", phases.Load())
	}
	if len(plies) != 2*NumRolls || plies[0] != 1 || plies[NumRolls-1] != 1 || plies[NumRolls] != 2 {
		t.Fatalf("rows arrived at plies %v, want the held 1-ply phase, then 2-ply", plies)
	}
	fresh := rollMap(t, other, 2)
	if !sameRollMap(got, fresh) {
		t.Fatal("a 2-ply descent on a prefetched child differs from the fresh map")
	}
}

// gatedExec holds every phase until gate is closed, and counts them.
func gatedExec(gate <-chan struct{}, phases *atomic.Int32) PrefetchExec {
	return func(_ context.Context, s analyst.Settings) CellExec {
		exec := LocalExec(0, s)
		return func(n int, cell func(int, analyst.Evaluator)) error {
			<-gate
			phases.Add(1)
			return exec(n, cell)
		}
	}
}

// The same request twice while it runs is one run.
func TestPrefetcher_IdenticalRequestsInFlightRunOnce(t *testing.T) {
	pos, rows := prefetchParent(t)
	gate := make(chan struct{})
	var phases atomic.Int32
	p := NewPrefetcher(NewCache(DefaultCacheBytes), "", gatedExec(gate, &phases), nil)
	req := PrefetchRequest{Pos: pos, Rows: rows, Settings: at(t, 1), Focus: -1}
	first := p.Start(context.Background(), req, nil)
	again := req
	again.Pos.Dice = [2]int{3, 1} // the dice on the board are not the map's
	second := p.Start(context.Background(), again, nil)
	if first != second {
		t.Fatal("an identical request in flight started a second run")
	}
	close(gate)
	<-first
	if n := phases.Load(); n != 2*NumRolls {
		t.Fatalf("%d phases searched, want %d", n, 2*NumRolls)
	}
}

// Another branch cancels the one running: it searches nothing more, and the
// new one runs to its end.
func TestPrefetcher_NewBranchCancelsTheRunningOne(t *testing.T) {
	pos, rows := prefetchParent(t)
	gate := make(chan struct{})
	var phases atomic.Int32
	cache := NewCache(DefaultCacheBytes)
	p := NewPrefetcher(cache, "", gatedExec(gate, &phases), nil)
	var old atomic.Int32
	first := p.Start(context.Background(), PrefetchRequest{Pos: pos, Rows: rows, Settings: at(t, 1), Focus: -1}, func(int, int) { old.Add(1) })

	child := childOf(t, pos, rows[0])
	sub := rollMap(t, child, 1)
	var fresh atomic.Int32
	second := p.Start(context.Background(), PrefetchRequest{Pos: child, Rows: sub.Rows, Settings: at(t, 1), Focus: -1}, func(int, int) { fresh.Add(1) })
	close(gate)
	<-first
	<-second
	if old.Load() != 0 {
		t.Fatalf("the cancelled branch went on to %d children", old.Load())
	}
	if fresh.Load() == 0 {
		t.Fatal("the new branch computed nothing")
	}
	if cache.Len() > int(fresh.Load()) {
		t.Fatalf("%d phases held, want only the new branch's %d", cache.Len(), fresh.Load())
	}
}

// While a visible computation claims the cores, the background, started and
// waiting for its tokens, runs no cell; released, it runs them all. A phase
// cancelled while it waits runs nothing and says so.
func TestBackgroundExec_YieldsToAClaim(t *testing.T) {
	budget := analyst.ProcessCores()
	release := budget.Claim()
	_, _, before := budget.Counts()
	const cells = 40
	var ran atomic.Int32
	done := make(chan error)
	go func() {
		done <- BackgroundExec(context.Background(), at(t, 0))(cells, func(int, analyst.Evaluator) { ran.Add(1) })
	}()
	workers := min(max(budget.Cap(), 1), cells)
	for queued := before; queued < before+workers; runtime.Gosched() {
		_, _, queued = budget.Counts()
	}
	if ran.Load() != 0 {
		t.Fatalf("%d cells ran under a claim", ran.Load())
	}
	release()
	if err := <-done; err != nil || ran.Load() != cells {
		t.Fatalf("%d cells ran once the claim ended, want %d (%v)", ran.Load(), cells, err)
	}

	release = budget.Claim()
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := BackgroundExec(ctx, at(t, 0))(5, func(int, analyst.Evaluator) { ran.Add(1) }); err == nil || ran.Load() != cells {
		t.Fatalf("a phase cancelled while waiting for a token: %v, %d cells", err, ran.Load()-cells)
	}
}

// A panic in a worker reaches the caller of the phase, and the Prefetcher
// hands it to onPanic: the request ends, the process does not.
func TestPrefetcher_PanicGoesToOnPanic(t *testing.T) {
	pos, rows := prefetchParent(t)
	boom := func(ctx context.Context, s analyst.Settings) CellExec {
		exec := BackgroundExec(ctx, s)
		return func(n int, cell func(int, analyst.Evaluator)) error {
			return exec(n, func(int, analyst.Evaluator) { panic("boom") })
		}
	}
	got := make(chan any, 1)
	p := NewPrefetcher(NewCache(DefaultCacheBytes), "", boom, func(r any) { got <- r })
	<-p.Start(context.Background(), PrefetchRequest{Pos: pos, Rows: rows, Settings: at(t, 1), Focus: -1}, nil)
	if r := <-got; r != "boom" {
		t.Fatalf("onPanic got %v", r)
	}
}
