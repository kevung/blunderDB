// SPDX-License-Identifier: MIT

package grebe

import (
	"runtime"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// normalPly is gammonNet's `normal` level: canonical 2 ply.
const normalPly = 2

// contactDecisions are contact positions, at money and at a score, alternating
// checker plays and cube decisions.
func contactDecisions(b *testing.B, cube bool) (out []domain.Position) {
	for _, a := range readLines[wireAnswer](b, "recorded.jsonl.gz")[:96] {
		p, dp := mustPosition(b, a.XGID)
		if p.board.contact() && (dp.Dice[0] == 0) == cube {
			out = append(out, dp)
		}
	}
	return out[:16]
}

func perDecision(b *testing.B, n int) {
	b.ReportMetric(float64(b.Elapsed().Milliseconds())/float64(b.N*n), "ms/decision")
}

// BenchmarkDecision prices one decision, each on a cold cache, on one core and on
// all of them, beside gammonNet's default level on the same positions and one
// core.
func BenchmarkDecision(b *testing.B) {
	for _, kind := range []struct {
		name string
		cube bool
		tier Tier
	}{{"quick", false, Quick}, {"smart", false, Smart}, {"cube", true, Quick}} {
		positions := contactDecisions(b, kind.cube)
		run := func(b *testing.B, cores *gammonnet.Cores) {
			e := newTestEvaluator(b)
			e.SetCores(cores, false)
			for range b.N {
				for i := range positions {
					clear(e.cache.entries)
					p, err := FromDomain(&positions[i])
					if err != nil {
						b.Fatal(err)
					}
					if kind.cube {
						_, _, err = e.Cube(&p)
					} else {
						_, err = e.CheckerAt(kind.tier, &p, positions[i].Dice[0], positions[i].Dice[1])
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			}
			perDecision(b, len(positions))
			b.ReportMetric(float64(e.computed)/float64(b.N*len(positions)), "leaves/decision")
		}
		b.Run(kind.name+"/1 core", func(b *testing.B) { run(b, nil) })
		b.Run(kind.name+"/all cores", func(b *testing.B) { run(b, gammonnet.NewCores(runtime.GOMAXPROCS(0)-1)) })
		if kind.tier == Smart {
			continue
		}
		b.Run(kind.name+"/gammonnet", func(b *testing.B) {
			for range b.N {
				for i := range positions {
					cfg, _, err := gammonnet.ConfigForPosition(&positions[i], normalPly, 0)
					if err != nil {
						b.Fatal(err)
					}
					s, err := gammonnet.NewSearcher(cfg)
					if err != nil {
						b.Fatal(err)
					}
					if _, err := gammonnet.EvaluatePositionWith(s, positions[i], normalPly, 0, 0); err != nil {
						b.Fatal(err)
					}
				}
			}
			perDecision(b, len(positions))
		})
	}
}
