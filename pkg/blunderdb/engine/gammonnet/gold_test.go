// SPDX-License-Identifier: MIT

package gammonnet

import (
	"encoding/binary"
	"math"
	"os"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

// BLUNDERDB_GOLD gates TestSearchMatchesTheGoldFile out of the default `go
// test ./...` run: CI never passes `-short`, and under `-race` this already
// parallel search blows up more than 30x, past the whole suite's budget. A
// pre-merge recipe step, like TestIntegrationGate and TestEvalMeasure.

// The gold file: what gammonNet's C reference answers for every decision in the
// corpus, at the canonical configuration — prune k=12, filter (0,1,3).
//
// It is produced by the C, read here verbatim, and regenerated only on a
// deliberate upstream bump. Recomputing both sides from a seed would establish
// nothing if the two implementations had drifted apart.
const (
	goldMagic = "GNGD"
	goldPath  = "testdata/search_gold.bin"
	// stageGoldPath is the same corpus answered with the root staged.
	stageGoldPath = "testdata/search_stage_gold.bin"
	// ply3GoldPath is the corpus's first ten cases at the "ply3" level.
	ply3GoldPath = "testdata/search_ply3_gold.bin"

	// goldTolerance is the equity agreement required. It is also the tie zone:
	// two plays whose equities agree to within it are indistinguishable AT THIS
	// TOLERANCE, so demanding that both engines pick the same one would be
	// demanding more than the tolerance states.
	//
	// Only arithmetic noise justifies the tie zone now: gammonNet sorts
	// stably since v1.3.0, with this port's rule (generation order kept on a
	// tie), so ex aequo no longer depend on a libc. The allowance must stay
	// UNUSED — replayGold fails if it is used — so relying on it is a
	// deliberate act.
	goldTolerance = 1e-6
)

type goldEntry struct {
	total int
	best  []board.Position
	eq    []float64
}

func loadGold(t *testing.T, goldPath string) []goldEntry {
	t.Helper()
	raw, err := os.ReadFile(goldPath)
	if err != nil {
		t.Skipf("no gold file: %v", err)
	}
	if len(raw) < 8 || string(raw[:4]) != goldMagic {
		t.Fatalf("%s: unexpected magic", goldPath)
	}
	n := int(int32(binary.LittleEndian.Uint32(raw[4:])))
	out := make([]goldEntry, n)
	off := 8
	for i := range out {
		out[i].total = int(int32(binary.LittleEndian.Uint32(raw[off:])))
		k := int(int32(binary.LittleEndian.Uint32(raw[off+4:])))
		off += 8
		for c := 0; c < k; c++ {
			var p board.Position
			for j := 0; j < board.NumPoints; j++ {
				p.Points[j] = int8(raw[off+j])
			}
			p.Bar = [2]uint8{raw[off+24], raw[off+25]}
			p.Off = [2]uint8{raw[off+26], raw[off+27]}
			p.Turn = raw[off+28]
			off += 29
			e := math.Float64frombits(binary.LittleEndian.Uint64(raw[off:]))
			off += 8
			out[i].best = append(out[i].best, p)
			out[i].eq = append(out[i].eq, e)
		}
	}
	if off != len(raw) {
		t.Fatalf("%s: %d trailing bytes", goldPath, len(raw)-off)
	}
	return out
}

// The search parity gate: the same chosen move as the C reference, with
// equities agreeing to 1e-6.
func TestSearchMatchesTheGoldFile(t *testing.T) {
	if os.Getenv("BLUNDERDB_GOLD") == "" {
		t.Skip("set BLUNDERDB_GOLD to run the search-parity gold file (85 2-ply decisions; slow, and very slow under -race)")
	}
	raw, err := os.ReadFile(corpusPath)
	if err != nil {
		t.Skipf("no corpus: %v", err)
	}
	t.Run("money-cubeless", func(t *testing.T) { replayGold(t, decodeCorpus(t, raw), loadGold(t, goldPath)) })

	// The same corpus with the root staged through 1 ply, triplet (0, 4,
	// 0.2): the staged path against the C's own (testdata/gold/README.md).
	// The first ten cases at the published "ply3" level: the staged root as
	// DefaultConfig(3) builds it, against gn_search_level("ply3").
	t.Run("ply3", func(t *testing.T) {
		replayGoldWith(t, decodeCorpus(t, raw)[:10], loadGold(t, ply3GoldPath), func(cfg *SearchConfig) {
			*cfg = DefaultConfig(3)
		})
	})

	t.Run("root-stage", func(t *testing.T) {
		replayGoldWith(t, decodeCorpus(t, raw), loadGold(t, stageGoldPath), func(cfg *SearchConfig) {
			if err := cfg.SetRootStage(1, 0, 4, 0.2); err != nil {
				t.Fatal(err)
			}
		})
	})

	// The ADR-0023 corpus: match states and cube states, one searcher per
	// case since the configuration is part of the question.
	raw2, err := os.ReadFile(searchCubeCorpusPath)
	if err != nil {
		t.Skipf("no cube corpus: %v", err)
	}
	t.Run("match-and-cube", func(t *testing.T) { replayGold(t, decodeSearchCubeCorpus(t, raw2), loadGold(t, searchCubeGoldPath)) })
}

func replayGold(t *testing.T, cases []goldCase, gold []goldEntry) {
	t.Helper()
	replayGoldWith(t, cases, gold, func(*SearchConfig) {})
}

// replayGoldWith is replayGold with each case's configuration adjusted by
// tweak, as the C generator adjusted it.
func replayGoldWith(t *testing.T, cases []goldCase, gold []goldEntry, tweak func(*SearchConfig)) {
	t.Helper()
	if len(cases) != len(gold) {
		t.Fatalf("%d cases, %d gold entries — they are not the same question", len(cases), len(gold))
	}

	// One searcher per distinct configuration, reused: building one
	// allocates megabytes. Money cubeless collapses to one per ply.
	searchers := map[SearchConfig]*Searcher{}
	searcherFor := func(c goldCase) *Searcher {
		cfg := c.config()
		tweak(&cfg)
		if s, ok := searchers[cfg]; ok {
			return s
		}
		s, err := NewSearcher(cfg)
		if err != nil {
			t.Fatal(err)
		}
		s = s.WithWorkers(8)
		searchers[cfg] = s
		return s
	}

	out := make([]Candidate, board.MaxPlays)
	var worst float64
	var ties int

	for i, c := range cases {
		g := gold[i]
		pos := c.pos
		n, err := searcherFor(c).Plays(&pos, int(c.d1), int(c.d2), out)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if n != g.total {
			t.Errorf("case %d (%d-ply, roll %d-%d): %d candidates, gold has %d",
				i, c.ply, c.d1, c.d2, n, g.total)
			continue
		}
		if n == 0 {
			continue
		}

		// The chosen move.
		if out[0].Play.Result != g.best[0] {
			d := math.Abs(out[0].Equity - g.eq[0])
			if d <= goldTolerance {
				ties++ // indistinguishable at the stated tolerance
			} else {
				t.Errorf("case %d (%d-ply, roll %d-%d): different best move, and not a tie — ours %.9f, gold %.9f (Δ %.2e)",
					i, c.ply, c.d1, c.d2, out[0].Equity, g.eq[0], d)
				continue
			}
		}

		// Every gold candidate we can find must carry the same equity.
		for c2 := range g.best {
			for j := 0; j < n; j++ {
				if out[j].Play.Result != g.best[c2] {
					continue
				}
				d := math.Abs(out[j].Equity - g.eq[c2])
				if d > worst {
					worst = d
				}
				if d > goldTolerance {
					t.Errorf("case %d (%d-ply): candidate %d equity %.9f, gold %.9f (Δ %.2e)",
						i, c.ply, c2, out[j].Equity, g.eq[c2], d)
				}
				break
			}
		}
	}
	t.Logf("%d decisions replayed against the C reference — max|Δ equity| = %.3e, %d ties within tolerance",
		len(cases), worst, ties)
	if ties > 0 {
		t.Errorf("%d chosen moves differed and were excused as ties within %g. "+
			"Depuis gammonNet v1.3.0 les deux moteurs départagent les ex æquo de la même façon "+
			"(à équité égale, l'ordre de génération est conservé), donc un désaccord de coup ne peut "+
			"plus venir que du bruit arithmétique entre deux coups presque équivalents. "+
			"Si c'est bien le cas ici, dire lequel et pourquoi, et relever ce seuil délibérément ; "+
			"sinon, c'est un défaut d'ordre, et une tolérance numérique ne le verrait pas (leçon T88).",
			ties, goldTolerance)
	}
}
