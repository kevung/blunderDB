// SPDX-License-Identifier: MIT

//go:build measure

package gammonnet

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/neural"
)

// TestProbeVisibleLatencyUnderBatch mesure le délai entre la demande d'un
// calcul visible et son premier résultat pendant qu'un lot 2-ply occupe toute
// la machine : une décision 2-ply qui se répartit sur les cœurs libres
// (l'évaluation au repos) et une décision qui prend d'abord un jeton (la case
// d'une carte), sans puis avec la réquisition (Claim).
//
//	BLUNDERDB_PROBE=1 go test -tags measure -run TestProbeVisibleLatencyUnderBatch -v ./pkg/blunderdb/engine/gammonnet/
func TestProbeVisibleLatencyUnderBatch(t *testing.T) {
	if os.Getenv("BLUNDERDB_PROBE") == "" {
		t.Skip("set BLUNDERDB_PROBE to measure; this test asserts nothing")
	}
	p := openingPosition(t)
	reps := 6
	width := runtime.GOMAXPROCS(0)
	fmt.Printf("noyau %s, GOMAXPROCS=%d, %d répétitions\n\n", neural.KernelName(), width, reps)

	for _, claim := range []bool{false, true} {
		c := cores.New(width)
		var stop atomic.Bool
		var wg sync.WaitGroup
		for range width {
			s, err := NewSearcher(DefaultConfig(2))
			if err != nil {
				t.Fatal(err)
			}
			s.WithCores(c)
			if claim {
				s.YieldsTo(c)
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				for !stop.Load() {
					var release func()
					if claim {
						release, _ = c.HoldBackground(context.Background())
					} else {
						release = c.Hold()
					}
					// A batch position: the move and its two neighbours.
					for _, d := range [][2]int{{3, 1}, {6, 4}, {5, 2}} {
						coldCaches(s)
						pos := p
						_, _, _ = s.BestPlay(&pos, d[0], d[1])
					}
					release()
				}
			}()
		}
		waitCores(t, c, "the batch to fill the budget", func() bool { return c.InUse() == width })

		visible, err := NewSearcher(DefaultConfig(2))
		if err != nil {
			t.Fatal(err)
		}
		visible.WithCores(c)
		var forked, held []time.Duration
		for range reps {
			for _, hold := range []bool{false, true} {
				coldCaches(visible)
				start := time.Now()
				end := func() {}
				if claim {
					end = c.Claim()
				}
				release := func() {}
				if hold {
					release = c.Hold()
				}
				pos := p
				if _, ok, err := visible.BestPlay(&pos, 4, 2); err != nil || !ok {
					t.Fatalf("BestPlay: %v", err)
				}
				d := time.Since(start)
				release()
				end()
				if hold {
					held = append(held, d)
				} else {
					forked = append(forked, d)
				}
			}
		}
		stop.Store(true)
		wg.Wait()

		label := "sans réquisition"
		if claim {
			label = "avec réquisition"
		}
		for _, row := range []struct {
			name string
			d    []time.Duration
		}{{"décision répartie", forked}, {"case avec jeton", held}} {
			sort.Slice(row.d, func(i, j int) bool { return row.d[i] < row.d[j] })
			fmt.Printf("%-18s %-18s p50 %8s  p95 %8s  max %8s\n", label, row.name,
				quantile(row.d, 0.5).Round(time.Millisecond), quantile(row.d, 0.95).Round(time.Millisecond),
				row.d[len(row.d)-1].Round(time.Millisecond))
		}
	}
}
