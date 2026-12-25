// SPDX-License-Identifier: MIT

package grebe

import (
	"runtime"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
)

// contactDecisions are the contact positions of Grebe's published answers, at
// money and at a score. The recorded ones are random boards, whose rolls have
// several times the plays of a game's.
func contactDecisions(b *testing.B, cube bool) (out []domain.Position) {
	for _, a := range publishedAnswers(b) {
		p, dp := mustPosition(b, a.XGID)
		if a.Tier == "quick" && p.board.contact() && (dp.Dice[0] == 0) == cube {
			out = append(out, dp)
		}
	}
	return out
}

func perDecision(b *testing.B, n int) {
	b.ReportMetric(b.Elapsed().Seconds()*1e3/float64(b.N*n), "ms/decision")
}

// onCores runs f on one core, then on all of them.
func onCores(b *testing.B, name string, f func(b *testing.B, cores *cores.Cores)) {
	b.Run(name+"/cores=1", func(b *testing.B) { f(b, nil) })
	b.Run(name+"/cores=all", func(b *testing.B) { f(b, cores.New(runtime.GOMAXPROCS(0)-1)) })
}

// BenchmarkDecision prices one decision, each on a cold cache, on one core and
// on all of them.
func BenchmarkDecision(b *testing.B) {
	for _, kind := range []struct {
		name string
		cube bool
	}{{"checker", false}, {"cube", true}} {
		positions := contactDecisions(b, kind.cube)
		for _, tier := range append([]Tier{Instant}, Tiers()...) {
			if kind.cube && tier == Smart {
				continue // Quick's decision
			}
			if tier == Smart && testing.Short() {
				continue // minutes on one core
			}
			onCores(b, kind.name+"/"+tier.Name(), func(b *testing.B, cores *cores.Cores) {
				e := newTestEvaluator(b)
				e.SetCores(cores, false)
				for range b.N {
					for i := range positions {
						clear(e.cache.entries)
						p, err := FromDomain(&positions[i])
						if err != nil {
							b.Fatal(err)
						}
						switch {
						case kind.cube && tier == Instant:
							_, _, err = e.InstantCube(&p)
						case kind.cube:
							_, _, err = e.Cube(&p)
						default:
							_, err = e.CheckerAt(tier, &p, positions[i].Dice[0], positions[i].Dice[1])
						}
						if err != nil {
							b.Fatal(err)
						}
					}
				}
				perDecision(b, len(positions))
				b.ReportMetric(float64(len(positions)), "positions")
				b.ReportMetric(float64(e.computed)/float64(b.N*len(positions)), "leaves/decision")
			})
		}
	}
}
