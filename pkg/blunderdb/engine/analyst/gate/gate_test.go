// SPDX-License-Identifier: MIT

package gate

import (
	"math"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
)

// The blocking lines of ADR-0014. Never loosened to let an engine through: a
// failure is written down above TestIntegrationGate, with what was ruled out.
const (
	// costBlock: no chosen play costs more than this, in XG's stored equities.
	costBlock = 0.05
	// candidacyBlockRate: at most this share of chosen plays outside gnubg's
	// candidate list. One miss is a signal, not a severity — the list is not
	// exhaustive — but a flipped colour or perspective misses at a high rate.
	candidacyBlockRate = 0.05
)

// The corpus: one 7-point match analysed by both arbiters, plus gnubg's own
// sample. Tracked by git, so every run judges the same decisions.
var (
	gnubgFiles = []string{
		"../../../../../testdata/test.sgf",
		"../../../../../testdata/charlot1-charlot2_7p_2025-11-08-2305.sgf",
	}
	xgFile = "../../../../../testdata/charlot1-charlot2_7p_2025-11-08-2305.xg"
)

// TestIntegrationGate (ADR-0014) replays real matches at real scores with real
// cubes through an engine of the registry and judges its answers by XG's
// stored equities; unit tests and reference files prove an engine's parity
// with its upstream, not that blunderDB hands it the right position. A swapped
// colour, a turned perspective, permuted dice or an ignored score each cost
// 0.1 to 0.5 equity, and show here.
//
// A step before a merge, not part of `go test ./...`:
//
//	BLUNDERDB_GATE=1          runs it;
//	BLUNDERDB_GATE_ENGINE     an engine's name, the registry's default if unset;
//	BLUNDERDB_GATE_LEVEL      one of its levels or depths ("Quick", "1-ply"),
//	                          its strongest if unset;
//	BLUNDERDB_GATE_LIMIT=n    keeps the first n decisions of each corpus, for a
//	                          short pass.
//
// Blocking: a chosen play costing more than costBlock, a No Double <-> Double,
// Pass disagreement, more than candidacyBlockRate of chosen plays outside
// gnubg's candidates. Reported only: agreement with XG and the PR the engine
// would score by XG's equities.
//
// Grebe FAILS criterion 1 by two checker decisions, both in the Crawford
// game at away score [1, 5], on 669 decisions (151 plays and 91 cubes judged
// by XG, 426 plays by gnubg's candidates), ~90 s on 16 cores at Smart:
//
//	dice 4-3: bar/22 21/17 costs 0.0552 at Smart and at Quick;
//	dice 5-2: 21/16 13/11 costs 0.0827 at Smart (21/16 16/14, 0.0860, at Quick).
//
// The 4-3 is the board, the move and the cost on which gammonNet failed: two
// networks trained apart agree against XG there. The position does carry the
// Crawford game (away 1, which grebe.FromDomain reads as Crawford), and a
// deeper level does not move it. What is left is the networks' judgement on
// these boards: left failing, never loosened. Everything else holds: no
// ND<->DP flip, no play outside gnubg's candidates; agreement 134/151 plays
// and 90/91 cubes, PR 0.59 by XG's equities.
func TestIntegrationGate(t *testing.T) {
	if os.Getenv("BLUNDERDB_GATE") == "" {
		t.Skip("set BLUNDERDB_GATE=1 to run the integration gate (ADR-0014)")
	}
	settings, err := analyst.Choice{
		Engine: os.Getenv("BLUNDERDB_GATE_ENGINE"),
		Level:  os.Getenv("BLUNDERDB_GATE_LEVEL"),
		Batch:  true,
	}.Choose()
	if err != nil {
		t.Fatal(err)
	}
	ev, err := settings.NewEvaluator(analyst.Budget{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("engine %s, level %s", settings.Engine, settings.Level)

	gnubgDecisions := load(t, gnubgFiles, ingest.MapGnuBG)
	xgDecisions := load(t, []string{xgFile}, ingest.MapXG)
	if n, err := strconv.Atoi(os.Getenv("BLUNDERDB_GATE_LIMIT")); err == nil && n > 0 {
		gnubgDecisions = gnubgDecisions[:min(n, len(gnubgDecisions))]
		xgDecisions = xgDecisions[:min(n, len(xgDecisions))]
	}
	t.Logf("gnubg fixtures: %d decisions; xg fixture: %d decisions", len(gnubgDecisions), len(xgDecisions))
	start := time.Now()
	g := judge{t: t, ev: ev, s: settings}

	// Candidacy, against the gnubg fixtures: they store the widest list.
	var candChecked, candMissing int
	for _, d := range gnubgDecisions {
		if d.kind != "checker" {
			continue
		}
		ours, ok := g.play(d)
		if !ok {
			continue
		}
		candChecked++
		if _, found := equityFor(&d.pos, ours, d.analysis.CheckerAnalysis.Moves); !found {
			candMissing++
			t.Logf("candidacy: score %v, dice %v: %q not among gnubg's %d candidates",
				d.pos.Score, d.pos.Dice, ours.move, len(d.analysis.CheckerAnalysis.Moves))
		}
	}
	if candChecked > 0 {
		if rate := float64(candMissing) / float64(candChecked); rate > candidacyBlockRate {
			t.Errorf("candidacy: %d/%d (%.1f%%) chosen plays outside gnubg's candidates, over the %.0f%% line",
				candMissing, candChecked, 100*rate, 100*candidacyBlockRate)
		}
	}
	t.Logf("criterion 3 (candidacy): %d checked, %d missing", candChecked, candMissing)

	// Cost and cube, against XG.
	var costs, errs []float64
	var costChecked, outsideXG, agreeChecker int
	var cubeChecked, flips, adjacent, agreeCube int
	for _, d := range xgDecisions {
		switch d.kind {
		case "checker":
			ours, ok := g.play(d)
			if !ok {
				continue
			}
			moves := d.analysis.CheckerAnalysis.Moves
			best := bestEquity(moves)
			eq, found := equityFor(&d.pos, ours, moves)
			if !found {
				outsideXG++
				t.Logf("cost: score %v, dice %v: %q outside xg's %d candidates, not judged",
					d.pos.Score, d.pos.Dice, ours.move, len(moves))
				continue
			}
			costChecked++
			cost := best - eq
			costs = append(costs, cost)
			errs = append(errs, cost)
			if cost < 1e-9 {
				agreeChecker++
			}
			if cost > costBlock {
				t.Errorf("cost: score %v, cube %d, dice %v: %q costs %.4f (xg best %.4f, ours %.4f)",
					d.pos.Score, d.pos.Cube.Value, d.pos.Dice, ours.move, cost, best, eq)
			}
		case "cube":
			ours, ok := g.cube(d)
			if !ok {
				continue
			}
			c := d.analysis.DoublingCubeAnalysis
			xg, ok := bucket(c.BestCubeAction)
			if !ok {
				t.Logf("cube: unrecognised xg label %q, skipped", c.BestCubeAction)
				continue
			}
			cubeChecked++
			errs = append(errs, cubeError(c, ours))
			switch {
			case ours == xg:
				agreeCube++
			case ours != doubleTake && xg != doubleTake:
				flips++
				t.Errorf("cube: score %v, cube %d: %s says %s, xg says %s — ND<->DP flip",
					d.pos.Score, d.pos.Cube.Value, settings.Engine, ours, xg)
			default:
				adjacent++
			}
		}
	}
	sort.Float64s(costs)
	t.Logf("criterion 1 (cost vs xg): %d checked, %d outside xg's candidates, max %.4f, median %.4f",
		costChecked, outsideXG, quantile(costs, 1), quantile(costs, 0.5))
	t.Logf("criterion 2 (cube vs xg): %d checked, %d ND<->DP flips, %d adjacent disagreements",
		cubeChecked, flips, adjacent)
	t.Logf("reported: agreement %d/%d plays, %d/%d cubes; PR by xg's equities %.2f over %d decisions; %s",
		agreeChecker, costChecked, agreeCube, cubeChecked, pr(errs), len(errs), time.Since(start).Round(time.Second))
}

// decision is one analysed checker play or doubler's cube decision, its
// position ready for the engine: dice set for a play, cleared for a cube.
type decision struct {
	kind     string // "checker" or "cube"
	pos      domain.Position
	analysis *domain.PositionAnalysis
}

func load(t *testing.T, paths []string, mapper func(string) (*ingest.MatchGraph, error)) []decision {
	t.Helper()
	var out []decision
	for _, path := range paths {
		mg, err := mapper(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		out = append(out, decisions(mg)...)
	}
	return out
}

// decisions keeps the analysed decisions of a match where there is something
// to choose: a play among two or more candidates, or the doubler's own cube
// node — a synthesized Take/Pass node answers the responder's question.
// The importers write the Crawford game into the away score
// (domain.AwayScoresWithCrawford), so the position alone carries the score.
func decisions(mg *ingest.MatchGraph) []decision {
	var out []decision
	for _, g := range mg.Games {
		for _, mv := range g.Moves {
			if mv.Position == nil || len(mv.Analyses) == 0 {
				continue
			}
			an := mv.Analyses[0]
			pos := *mv.Position
			switch mv.Move.MoveType {
			case "checker":
				if an.CheckerAnalysis == nil || len(an.CheckerAnalysis.Moves) < 2 {
					continue
				}
				pos.Dice = [2]int{int(mv.Move.Dice[0]), int(mv.Move.Dice[1])}
			case "cube":
				if an.DoublingCubeAnalysis == nil || (mv.Move.CubeAction != "No Double" && mv.Move.CubeAction != "Double") {
					continue
				}
				pos.Dice = [2]int{}
			default:
				continue
			}
			out = append(out, decision{kind: mv.Move.MoveType, pos: pos, analysis: an})
		}
	}
	return out
}

// judge asks the engine under test, through the analyst seam alone.
type judge struct {
	t  *testing.T
	ev analyst.Evaluator
	s  analyst.Settings
}

// play is a chosen play in its engine's dialect: whether it writes its hits.
type play struct {
	move  string
	marks bool
}

// play is the engine's chosen play; false when it refused or failed, which is
// logged: a gate that skips silently proves nothing.
func (g judge) play(d decision) (play, bool) {
	v, err := g.ev.Evaluate(d.pos, nil, g.s)
	if err != nil || len(v.Moves) == 0 {
		g.t.Logf("no play: score %v, dice %v: %v", d.pos.Score, d.pos.Dice, err)
		return play{}, false
	}
	best := v.Moves[0]
	return play{best.Move, engine.CandidateMarksHits(v.Moves)[best.AnalysisEngine]}, true
}

// cube is the engine's cube verdict, bucketed like XG's.
func (g judge) cube(d decision) (cubeAction, bool) {
	if domain.IsResponsePosition(&d.pos) {
		g.t.Logf("cube: score %v reads as a response position, skipped", d.pos.Score)
		return 0, false
	}
	v, err := g.ev.Evaluate(d.pos, nil, g.s)
	if err != nil || v.Cube == nil {
		g.t.Logf("no cube verdict: score %v, cube %d: %v", d.pos.Score, d.pos.Cube.Value, err)
		return 0, false
	}
	a, ok := bucket(v.Cube.BestCubeAction)
	if !ok {
		g.t.Logf("cube: unrecognised %s label %q", g.s.Engine, v.Cube.BestCubeAction)
	}
	return a, ok
}

type cubeAction int

const (
	noDouble cubeAction = iota
	doubleTake
	doublePass
)

func (a cubeAction) String() string {
	return [...]string{"No Double", "Double/Take", "Double/Pass"}[a]
}

// bucket reads a cube label, any engine's or importer's, through
// engine.BestCubeVerdict; too good folds into No Double (ADR-0014).
func bucket(label string) (cubeAction, bool) {
	v, ok := engine.BestCubeVerdict(label)
	switch {
	case !ok:
		return 0, false
	case !v.ShouldDouble:
		return noDouble, true
	case v.ShouldPass:
		return doublePass, true
	}
	return doubleTake, true
}

// cubeError is what XG's stored equities charge the engine's cube action.
func cubeError(c *domain.DoublingCubeAnalysis, a cubeAction) float64 {
	double := math.Min(c.CubefulDoubleTakeEquity, c.CubefulDoublePassEquity)
	best := math.Max(c.CubefulNoDoubleEquity, double)
	if a == noDouble {
		return best - c.CubefulNoDoubleEquity
	}
	return best - double
}

// pr is XG's performance rating: the mean error per decision, times 500.
func pr(errs []float64) float64 {
	if len(errs) == 0 {
		return 0
	}
	var sum float64
	for _, e := range errs {
		sum += e
	}
	return 500 * sum / float64(len(errs))
}

// equityFor is the stored equity of the candidate that leaves the board ours
// leaves from pos. Notation is not compared: XG writes "13/8" where another
// engine writes "13/9 9/8", and gnubg omits the hits (engine.SamePlay).
func equityFor(pos *domain.Position, ours play, moves []domain.CheckerMove) (float64, bool) {
	marks := engine.CandidateMarksHits(moves)
	for _, m := range moves {
		if same, ok := engine.SamePlay(pos, ours.move, ours.marks, m.Move, marks[m.AnalysisEngine]); ok && same {
			return m.Equity, true
		}
	}
	return 0, false
}

func bestEquity(moves []domain.CheckerMove) float64 {
	best := math.Inf(-1)
	for _, m := range moves {
		best = math.Max(best, m.Equity)
	}
	return best
}

func quantile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[int(q*float64(len(sorted)-1))]
}
