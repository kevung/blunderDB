// SPDX-License-Identifier: MIT

package grebe

import (
	"math"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// bitCases pins the exact bits of whole decisions, one digest a case, so that a
// change says which part of the engine moved: every candidate at 0, 1 and 2 ply,
// and the cube at 1 and 2. Re-pinned as evaluationDigest is.
var bitCases = []struct {
	name, xgid string
	dice       [2]int
	digest     uint64
}{
	{"money", "XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10", [2]int{4, 1}, 0x4e4d8847423a137a},
	{"bear-off against a race, jacoby", "XGID=-AACC-C--------ba-c-aa-ca-:0:0:1:00:0:0:1:0:10", [2]int{6, 6}, 0x7f74e0308ee7cca9},
	{"money, cube owned", "XGID=-a-B--D-B---eE---d-e----B-:1:1:1:00:0:0:0:0:10", [2]int{3, 2}, 0xeed06c7abc2cb528},
	{"money, cube against", "XGID=-a-B--D-B---eE---d-e----B-:1:-1:1:00:0:0:0:0:10", [2]int{5, 4}, 0x7bdb8f57207e1d},
	{"money, white on roll", "XGID=-a-B--D-B---eE---d-e----B-:0:0:-1:00:0:0:0:0:10", [2]int{6, 1}, 0x79e85214c1c42a32},
	{"match", "XGID=-a-B--D-B---eE---d-e----B-:0:0:1:00:2:3:0:11:10", [2]int{3, 2}, 0xd1543256c9aa0297},
	{"match, cube owned", "XGID=-b----E-C---eE---c-e----B-:1:1:1:00:2:1:0:5:10", [2]int{3, 1}, 0x89dbd295b3e0ec88},
	{"crawford", "XGID=-a-B--D-B---eE---d-e----B-:0:0:1:00:6:3:1:7:10", [2]int{3, 2}, 0x79cfed5dfea9a09a},
	{"after crawford", "XGID=-a-B--D-B---eE---d-e----B-:0:0:1:00:3:6:0:7:10", [2]int{3, 2}, 0x869ec8d5ffd8113a},
	{"race", "XGID=---BBCDB-A----bb-ccca-a---:0:0:1:00:0:0:0:0:10", [2]int{6, 3}, 0x77a3851795ce4a9c},
	{"race in a match", "XGID=---BBCDB-A----bb-ccca-a---:0:0:1:00:2:3:0:7:10", [2]int{6, 3}, 0xfb1694680bf90a72},
	{"bear-off, one-sided", "XGID=-BCCBAC------------bbccbc-:0:0:1:00:0:0:0:0:10", [2]int{5, 2}, 0x4908fd8f4ece0a0d},
	{"bear-off, two-sided", "XGID=-BBAA---------------aabb--:0:0:1:00:0:0:0:0:10", [2]int{2, 1}, 0x5f2dbdc597dcd129},
	{"bear-off, two-sided, in a match", "XGID=-BBAA---------------aabb--:0:0:1:00:2:3:0:7:10", [2]int{2, 1}, 0xad1e4f75ee7664b0},
}

func TestEvaluationIsBitIdenticalByKind(t *testing.T) {
	for _, c := range bitCases {
		for _, helpers := range []int{0, 7} {
			e := newTestEvaluator(t)
			if helpers > 0 {
				e.SetCores(gammonnet.NewCores(helpers), false)
			}
			if got := decisionBits(t, e, c.xgid, c.dice); got != c.digest {
				t.Errorf("%s, %d helpers: digest %#x, want %#x", c.name, helpers, got, c.digest)
			}
		}
	}
}

func decisionBits(t *testing.T, e *Evaluator, xgid string, dice [2]int) uint64 {
	t.Helper()
	p, _ := mustPosition(t, xgid)
	digest := uint64(14695981039346656037)
	word := func(v uint32) { digest = (digest ^ uint64(v)) * 1099511628211 }
	mix := func(probs *Probs, v ...float32) {
		for _, x := range append(probs[:], v...) {
			word(math.Float32bits(x))
		}
	}
	for ply := range 3 {
		plays, err := e.checker(&p, dice[0], dice[1], ply, checkerEfficiency, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(plays) == 0 {
			t.Fatalf("%s: no play", xgid)
		}
		for i := range plays {
			c := &plays[i]
			for _, n := range c.board.pips {
				word(uint32(n))
			}
			mix(&c.Probs, c.CubelessEquity, c.CubefulEquity)
		}
	}
	for ply := 1; ply <= 2; ply++ {
		for _, leafDecision := range []bool{true, false} {
			d, ok, err := e.cube(&p, ply, cubeEfficiency, leafDecision)
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				word(1)
			}
			mix(&d.Probs, d.NoDouble, d.DoubleTake, d.DoublePass)
		}
	}
	d, _, err := e.Cube(&p)
	if err != nil {
		t.Fatal(err)
	}
	mix(&d.Probs, d.NoDouble, d.DoubleTake, d.DoublePass)
	return digest
}
