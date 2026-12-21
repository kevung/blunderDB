// SPDX-License-Identifier: MIT

package grebe

import (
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

// BenchmarkDecision prices one decision on one core, each on a cold cache,
// beside gammonNet's default level on the same positions.
func BenchmarkDecision(b *testing.B) {
	for _, kind := range []struct {
		name string
		cube bool
	}{{"checker", false}, {"cube", true}} {
		positions := contactDecisions(b, kind.cube)
		b.Run(kind.name+"/grebe", func(b *testing.B) {
			e := newTestEvaluator(b)
			for range b.N {
				for i := range positions {
					clear(e.cache)
					p, err := FromDomain(&positions[i])
					if err != nil {
						b.Fatal(err)
					}
					if kind.cube {
						_, _, err = e.Cube(&p)
					} else {
						_, err = e.Checker(&p, positions[i].Dice[0], positions[i].Dice[1])
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			}
			perDecision(b, len(positions))
		})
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
