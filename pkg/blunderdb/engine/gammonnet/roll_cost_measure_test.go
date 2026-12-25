// SPDX-License-Identifier: MIT

//go:build measure

package gammonnet

import (
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

// TestProbeRollCost mesure le coût de chacun des 21 lancers, pour fonder
// l'ordre LPT : le nombre de coups légaux générés à la racine du lancer, le
// nombre total d'évaluations que son sous-arbre déclenche, et son temps.
func TestProbeRollCost(t *testing.T) {
	if os.Getenv("BLUNDERDB_PROBE") == "" {
		t.Skip("set BLUNDERDB_PROBE to measure; this test asserts nothing")
	}
	var positions []board.Position
	for _, c := range buildCorpus() {
		if c.pos.IsOver() {
			continue
		}
		positions = append(positions, c.pos)
		if len(positions) == 24 {
			break
		}
	}

	rolls := buildRolls()
	var plays, evals [NumRolls]uint64
	var elapsed [NumRolls]time.Duration

	s, err := NewSearcher(DefaultConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	gen := s.genAt(0)
	buf := make([]board.Play, board.MaxPlays)
	cands := make([]Candidate, board.MaxPlays)

	for _, p := range positions {
		for r := 0; r < NumRolls; r++ {
			pos := p
			n := gen.LegalPlays(&pos, int(rolls[r].d1), int(rolls[r].d2), buf)
			if n > 0 {
				plays[r] += uint64(n)
			}
			s.ResetCounters()
			coldCaches(s)
			start := time.Now()
			_, _ = s.oneRoll(&pos, 2, 0, r, nil, board.CubeCentred, cands)
			elapsed[r] += time.Since(start)
			e, pe, _ := s.Counters()
			evals[r] += e + pe
		}
	}

	type row struct {
		r     int
		plays uint64
		evals uint64
		d     time.Duration
	}
	rows := make([]row, 0, NumRolls)
	for r := 0; r < NumRolls; r++ {
		rows = append(rows, row{r, plays[r], evals[r], elapsed[r]})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].d > rows[j].d })

	fmt.Printf("%d positions, coût par lancer, trié par temps décroissant\n\n", len(positions))
	fmt.Printf("%3s %6s %10s %12s %12s\n", "idx", "dés", "coups", "évals", "temps")
	order := make([]int, 0, NumRolls)
	for _, x := range rows {
		fmt.Printf("%3d %6s %10d %12d %12s\n", x.r,
			fmt.Sprintf("%d-%d", rolls[x.r].d1, rolls[x.r].d2), x.plays, x.evals, x.d.Round(time.Millisecond))
		order = append(order, x.r)
	}
	fmt.Printf("\nordre par temps décroissant : %v\n", order)

	sort.SliceStable(rows, func(i, j int) bool { return rows[i].plays > rows[j].plays })
	order = order[:0]
	for _, x := range rows {
		order = append(order, x.r)
	}
	fmt.Printf("ordre par coups décroissants : %v\n", order)

	sort.SliceStable(rows, func(i, j int) bool { return rows[i].evals > rows[j].evals })
	order = order[:0]
	for _, x := range rows {
		order = append(order, x.r)
	}
	fmt.Printf("ordre par évals décroissantes : %v\n", order)
}
