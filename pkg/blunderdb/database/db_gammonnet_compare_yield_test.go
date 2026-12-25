package database

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/compare"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
)

// seedComparePositions writes n opening checker decisions, each carrying an
// analysis another engine wrote, so a comparison searches every one of them.
func seedComparePositions(t *testing.T, d *Database, n int) {
	t.Helper()
	openings := []struct {
		dice [2]int
		best string
	}{{[2]int{3, 1}, "8/5 6/5"}, {[2]int{4, 2}, "8/4 6/4"}, {[2]int{6, 5}, "24/13"}, {[2]int{6, 1}, "13/7 8/7"}}
	for i := 0; i < n; i++ {
		pos, err := domain.DecodeXGID("XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10")
		if err != nil {
			t.Fatal(err)
		}
		pos.DecisionType = domain.CheckerAction
		pos.Dice = openings[i].dice
		pos.Score = [2]int{-1, -1}
		id, err := d.SavePosition(&pos)
		if err != nil {
			t.Fatalf("SavePosition %d: %v", i, err)
		}
		a := &domain.PositionAnalysis{AnalysisType: "CheckerMove", CheckerAnalysis: &domain.CheckerAnalysis{
			Moves: []domain.CheckerMove{{Move: openings[i].best, AnalysisEngine: "XG 2.0", AnalysisDepth: "2-ply"}},
		}}
		if err := d.store.Analyses().Save(context.Background(), "", id, a); err != nil {
			t.Fatalf("Save analysis %d: %v", i, err)
		}
	}
}

// A comparison is background work: a visible computation's claim parks its
// search at its next roll and bars its next position, the claimant gets every core
// of the budget without waiting (the comparison holds none a resume would
// wait for), cancelling it under the claim ends it at once with nothing
// counted as failed, and once the claim is lifted it finishes with the very
// answer it gives unclaimed. Not parallel: it owns ProcessCores.
func TestCompareWithImportedYieldsToAClaim(t *testing.T) {
	const total = 4
	settings := analyst.Settings{Engine: "Grebe", Level: "Smart"}
	d := newBatchTestDB(t)
	seedComparePositions(t, d, total)
	want, err := d.CompareWithImported(context.Background(), settings, 1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want.Compared != total {
		t.Fatalf("reference run compared %d of %d (refused %d, failed %d)", want.Compared, total, want.Refused, want.Failed)
	}

	cores := cores.Process()
	for _, cancelled := range []bool{false, true} {
		name := map[bool]string{false: "resumes", true: "cancelled"}[cancelled]
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			type outcome struct {
				cmp compare.Report
				err error
			}
			done := make(chan outcome, 1)
			// The claim lands while the worker (jobs = 1) holds the token
			// of its second position and has not searched yet: that search
			// parks at its first roll, and nothing else is compared before
			// the claim is lifted.
			claimed := make(chan func(), 1)
			compareTokenTaken = func(i int64) {
				if i == 1 {
					claimed <- cores.Claim()
				}
			}
			t.Cleanup(func() { compareTokenTaken = nil })
			var progress atomic.Int64
			go func() {
				cmp, err := d.CompareWithImported(ctx, settings, 1, 0, func(n, _ int) { progress.Store(int64(n)) })
				done <- outcome{cmp, err}
			}()
			var endClaim func()
			select {
			case endClaim = <-claimed:
			case <-time.After(60 * time.Second):
				t.Fatal("the comparison never reached its second position")
			}
			defer endClaim()

			// The claimant takes the whole budget: the comparison's token, if
			// it was searching, is lent to it.
			held := make(chan []func(), 1)
			go func() {
				var rs []func()
				for range cores.Cap() {
					rs = append(rs, cores.Hold())
				}
				held <- rs
			}()
			var tokens []func()
			select {
			case tokens = <-held:
				defer func() {
					for _, r := range tokens {
						r()
					}
				}()
			case <-time.After(10 * time.Second):
				t.Fatalf("the claimant waited for the comparison's cores (in use %d of %d)", cores.InUse(), cores.Cap())
			}
			if n := progress.Load(); n > 1 {
				t.Fatalf("the comparison went on under the claim: %d samples", n)
			}

			if cancelled {
				cancel()
				select {
				case got := <-done:
					if !errors.Is(got.err, context.Canceled) {
						t.Errorf("cancelled comparison returned %v", got.err)
					}
					if got.cmp.Failed != 0 || got.cmp.Compared > 1 {
						t.Errorf("cancelled comparison counted %+v", got.cmp)
					}
				case <-time.After(10 * time.Second):
					t.Fatal("cancelling a comparison parked behind a claim did not end it")
				}
				return
			}

			for _, r := range tokens {
				r()
			}
			tokens = nil
			endClaim()
			select {
			case got := <-done:
				if got.err != nil {
					t.Fatal(got.err)
				}
				if !reflect.DeepEqual(got.cmp, want) {
					t.Errorf("claimed comparison = %+v, want %+v", got.cmp, want)
				}
			case <-time.After(60 * time.Second):
				t.Fatal("the comparison did not resume once the claim was lifted")
			}
		})
	}
	waitIdle(t, cores)
}

// waitIdle checks that every token went back, the cancelled run's included.
func waitIdle(t *testing.T, c *cores.Cores) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for c.InUse() != 0 {
		select {
		case <-c.Changed():
		case <-deadline:
			t.Fatalf("%d tokens still in use", c.InUse())
		}
	}
}
