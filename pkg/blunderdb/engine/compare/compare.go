// Package compare measures what an engine of this build is worth on a user's own
// library: where it disagrees with the imported analyses, and what the
// disagreement costs.
//
// It holds the comparison (what counts as the same answer, pricing,
// aggregation); each storage mode gathers its own ids and feeds One. Nothing
// here writes: ADR-0013 protects an imported analysis unconditionally, so the
// comparison can run on any library.
package compare

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

// Report is what one comparison sweep found.
//
// Rates are over the decisions actually compared: a position with no stored
// move, or that the engine declines, is counted (Refused) and left out.
type Report struct {
	// Engine and Level are what was compared with the imported analyses.
	Engine string `json:"engine"`
	Level  string `json:"level"`
	// Compared is the number of decisions both engines answered.
	Compared int `json:"compared"`
	// Refused is how many positions the engine declined (a match all but
	// decided), or answered with another kind of decision. Not a failure.
	Refused int `json:"refused"`
	// Failed is how many could not be loaded or evaluated for another reason.
	Failed int `json:"failed"`

	// SameBest counts the decisions where both engines name the same best
	// move, or the same cube action. It is the headline: how often the two
	// would have you play the same thing.
	SameBest int `json:"sameBest"`
	// Checker/Cube split the same count by kind of decision, because the two
	// have nothing to do with each other and a single rate hides which is
	// which.
	CheckerCompared int `json:"checkerCompared"`
	CheckerSameBest int `json:"checkerSameBest"`
	CubeCompared    int `json:"cubeCompared"`
	CubeSameBest    int `json:"cubeSameBest"`

	// CostQuantiles are the distribution of what following the engine would
	// have cost ACCORDING TO THE STORED ANALYSIS, in its units (ADR-0019):
	// zero when they agree. Priced in one direction only, since pricing a
	// disagreement twice invites reading the smaller number.
	CostMean float64 `json:"costMean"`
	CostP50  float64 `json:"costP50"`
	CostP95  float64 `json:"costP95"`
	CostMax  float64 `json:"costMax"`
	// OverThreshold counts the decisions whose cost exceeds
	// BlunderThreshold — the disagreements worth looking at.
	OverThreshold int `json:"overThreshold"`

	// ByPhase splits the disagreement rate by the position's derived phase
	// (ADR-0035), which is what answers "concentrated where". Keyed by the
	// phase's stable token.
	ByPhase map[string]Bucket `json:"byPhase"`

	// Worst lists the most expensive disagreements, worst first.
	Worst []Disagreement `json:"worst,omitempty"`
}

// Bucket is one slice of a comparison.
type Bucket struct {
	Compared int     `json:"compared"`
	SameBest int     `json:"sameBest"`
	CostMean float64 `json:"costMean"`
}

// Disagreement is one decision the two engines answered differently.
type Disagreement struct {
	PositionID int64   `json:"positionId"`
	Kind       string  `json:"kind"` // "checker" or "cube"
	Phase      string  `json:"phase"`
	Stored     string  `json:"stored"`   // the imported engine's answer
	Computed   string  `json:"computed"` // the compared engine's answer
	Engine     string  `json:"engine"`   // who wrote the stored analysis
	Cost       float64 `json:"cost"`     // priced on the stored analysis's scale
}

// BlunderThreshold is the equity above which a disagreement is worth
// a user's attention — the same 0.05 integration_gate_test.go blocks on.
const BlunderThreshold = 0.05

// MaxDisagreements is how many disagreements the report names. Ten:
// enough to see whether they share a shape, few enough to read.
const MaxDisagreements = 10

// One evaluates one position on ev at the level of s and compares its answer
// with the stored one. It never writes.
func One(ev analyst.Evaluator, s analyst.Settings, pos *domain.Position, stored *domain.PositionAnalysis, id int64) Sample {
	if pos == nil || stored == nil {
		return Sample{outcome: failed}
	}
	result, err := ev.Evaluate(*pos, nil, s)
	if err != nil {
		if analyst.IsCanceled(err) {
			return Sample{canceled: true}
		}
		if errors.Is(err, analyst.ErrNotEvaluable) {
			return Sample{outcome: refused}
		}
		slog.Warn("comparison: evaluating a position failed", "position_id", id, "error", err)
		return Sample{outcome: failed}
	}

	dis := Disagreement{
		PositionID: id,
		Phase:      engine.ClassifyGamePhase(pos).String(),
	}

	switch {
	case len(result.Moves) > 0 && stored.CheckerAnalysis != nil && len(stored.CheckerAnalysis.Moves) > 0:
		return compareCheckerAnswer(pos, stored, result.Moves[0].Move, dis.Phase, id)

	case result.Cube != nil && stored.DoublingCubeAnalysis != nil:
		dis.Kind = "cube"
		dis.Engine = stored.DoublingCubeAnalysis.AnalysisEngine
		dis.Computed = result.Cube.BestCubeAction
		dis.Stored = stored.DoublingCubeAnalysis.BestCubeAction
		same := cubeActionKind(dis.Computed) == cubeActionKind(dis.Stored)
		if !same {
			dis.Cost = cubeDisagreementCost(stored.DoublingCubeAnalysis, dis.Computed)
		}
		return Sample{dis: dis, same: same, cube: true}
	}
	// One side answered a kind of decision the other did not: nothing to
	// compare, and not a failure of either.
	return Sample{outcome: refused}
}

// compareCheckerAnswer compares one checker decision: the stored best move
// against the move the engine prefers, by the boards they leave
// (engine.SamePlay), so a difference of dialect is never reported as a
// difference of opinion. The engine writes its hits; the stored engine is read
// in its dialect. A stored move that leaves no single board (an unmarked
// notation that may or may not hit) cannot be compared: refused, not guessed.
func compareCheckerAnswer(pos *domain.Position, stored *domain.PositionAnalysis, ours, phase string, id int64) Sample {
	moves := stored.CheckerAnalysis.Moves
	dis := Disagreement{
		PositionID: id,
		Kind:       "checker",
		Phase:      phase,
		Engine:     moves[0].AnalysisEngine,
		Stored:     moves[0].Move,
		Computed:   ours,
	}
	marks := engine.CandidateMarksHits(moves)
	same, ok := engine.SamePlay(pos, ours, true, dis.Stored, marks[moves[0].AnalysisEngine])
	if !ok {
		return Sample{outcome: refused}
	}
	if !same {
		dis.Cost = checkerDisagreementCost(pos, moves, ours)
	}
	return Sample{dis: dis, same: same}
}

// checkerDisagreementCost prices the engine's preferred move on the STORED
// analysis's scale: the stored best move's equity minus the stored equity of
// the move the engine prefers.
//
// A move the stored analysis does not list cannot be priced and costs 0, a
// known limit; candidacy is integration_gate_test.go's criterion 3.
func checkerDisagreementCost(pos *domain.Position, moves []domain.CheckerMove, want string) float64 {
	if len(moves) == 0 {
		return 0
	}
	// The engine's notation is complete, so PlayedCandidate's lenient reading
	// of a played move finds its one board.
	found := engine.PlayedCandidate(pos, moves, want)
	if found == nil {
		return 0
	}
	best := moves[0].Equity
	return math.Max(0, best-found.Equity)
}

// cubeDisagreementCost prices the engine's cube action on the stored analysis's
// scale, from the three cubeful equities the stored analysis carries.
func cubeDisagreementCost(a *domain.DoublingCubeAnalysis, want string) float64 {
	// Engines word their actions differently: match on the substance.
	equity := func(action string) (float64, bool) {
		switch cubeActionKind(action) {
		case cubeNoDouble:
			return a.CubefulNoDoubleEquity, true
		case cubeDoubleTake:
			return a.CubefulDoubleTakeEquity, true
		case cubeDoublePass:
			return a.CubefulDoublePassEquity, true
		}
		return 0, false
	}
	got, okGot := equity(want)
	best, okBest := equity(a.BestCubeAction)
	if !okGot || !okBest {
		return 0
	}
	return math.Max(0, best-got)
}

// String renders a comparison as the block the CLI prints.
func (c Report) String() string {
	if c.Compared == 0 {
		return "No decision could be compared."
	}
	pct := func(n, d int) string {
		if d == 0 {
			return "—"
		}
		return fmt.Sprintf("%.1f%% (%d/%d)", 100*float64(n)/float64(d), n, d)
	}
	s := fmt.Sprintf("compared: %d decision(s)  (refused %d, failed %d)\n", c.Compared, c.Refused, c.Failed)
	s += fmt.Sprintf("same best answer: %s\n", pct(c.SameBest, c.Compared))
	if c.CheckerCompared > 0 {
		s += fmt.Sprintf("  checker play:   %s\n", pct(c.CheckerSameBest, c.CheckerCompared))
	}
	if c.CubeCompared > 0 {
		s += fmt.Sprintf("  cube decision:  %s\n", pct(c.CubeSameBest, c.CubeCompared))
	}
	s += fmt.Sprintf("cost of following %s, on the imported analysis's own scale:\n", c.Engine)
	s += fmt.Sprintf("  mean %.4f  median %.4f  p95 %.4f  max %.4f\n", c.CostMean, c.CostP50, c.CostP95, c.CostMax)
	s += fmt.Sprintf("  above %.2f: %s\n", BlunderThreshold, pct(c.OverThreshold, c.Compared))
	if len(c.ByPhase) > 0 {
		s += "by phase:\n"
		phases := make([]string, 0, len(c.ByPhase))
		for p := range c.ByPhase {
			phases = append(phases, p)
		}
		sort.Strings(phases)
		for _, p := range phases {
			b := c.ByPhase[p]
			s += fmt.Sprintf("  %-12s %s  mean cost %.4f\n", p, pct(b.SameBest, b.Compared), b.CostMean)
		}
	}
	if len(c.Worst) > 0 {
		s += "worst disagreements:\n"
		for i, d := range c.Worst {
			s += fmt.Sprintf("  %2d. position %d (%s, %s)  %s said %q, %s says %q  cost %.4f\n",
				i+1, d.PositionID, d.Kind, d.Phase, d.Engine, d.Stored, c.Engine, d.Computed, d.Cost)
		}
	}
	return s
}

// cubeActionKind folds an engine's cube-action wording ("No Double",
// "No double", "Double, take"…) onto the three substantive answers. "Too
// good" folds into "no double", as integration_gate_test.go buckets it.
func cubeActionKind(action string) int {
	a := strings.ToLower(strings.TrimSpace(action))
	switch {
	case strings.Contains(a, "too good"), strings.HasPrefix(a, "no double"),
		strings.HasPrefix(a, "no redouble"), strings.HasPrefix(a, "nodouble"):
		return cubeNoDouble
	case strings.Contains(a, "pass"), strings.Contains(a, "drop"):
		return cubeDoublePass
	case strings.Contains(a, "take"), strings.Contains(a, "beaver"):
		return cubeDoubleTake
	}
	return cubeUnknown
}

const (
	cubeUnknown = iota
	cubeNoDouble
	cubeDoubleTake
	cubeDoublePass
)

// Sample is one compared decision, produced by One and
// folded by Aggregate; its fields are this file's affair.
type Sample struct {
	outcome  int
	dis      Disagreement
	same     bool
	cube     bool
	canceled bool
}

// Canceled reports a sample whose search was stopped through its evaluator's
// bound context: it answers nothing and belongs in no count, not even Failed.
func (s Sample) Canceled() bool { return s.canceled }

// Outcome codes for a comparison sample, mirroring the analysis batch's
// split: a legitimately declined position is REFUSED, not failed.
const (
	// compared: both engines answered, and the sample carries the comparison.
	compared = iota
	// refused: nothing to compare — the engine declined the position, or the
	// two answered different kinds of decision.
	refused
	// failed: the position could not be loaded or evaluated.
	failed
)

// Aggregate folds the samples of a comparison run with s, so both storage modes
// count the same way.
func Aggregate(s analyst.Settings, samples []Sample) Report {
	cmp := Report{Engine: s.Engine, Level: s.Level, ByPhase: map[string]Bucket{}}
	var costs []float64
	phaseCost := map[string]float64{}
	for _, res := range samples {
		switch res.outcome {
		case refused:
			cmp.Refused++
			continue
		case failed:
			cmp.Failed++
			continue
		}
		cmp.Compared++
		if res.cube {
			cmp.CubeCompared++
		} else {
			cmp.CheckerCompared++
		}
		if res.same {
			cmp.SameBest++
			if res.cube {
				cmp.CubeSameBest++
			} else {
				cmp.CheckerSameBest++
			}
		}
		costs = append(costs, res.dis.Cost)
		if res.dis.Cost > BlunderThreshold {
			cmp.OverThreshold++
		}
		b := cmp.ByPhase[res.dis.Phase]
		b.Compared++
		if res.same {
			b.SameBest++
		}
		cmp.ByPhase[res.dis.Phase] = b
		phaseCost[res.dis.Phase] += res.dis.Cost
		if !res.same {
			cmp.Worst = append(cmp.Worst, res.dis)
		}
	}

	for phase, b := range cmp.ByPhase {
		if b.Compared > 0 {
			b.CostMean = phaseCost[phase] / float64(b.Compared)
			cmp.ByPhase[phase] = b
		}
	}
	if len(costs) > 0 {
		sort.Float64s(costs)
		var sum float64
		for _, c := range costs {
			sum += c
		}
		cmp.CostMean = sum / float64(len(costs))
		cmp.CostP50 = costs[len(costs)*50/100]
		cmp.CostP95 = costs[min(len(costs)*95/100, len(costs)-1)]
		cmp.CostMax = costs[len(costs)-1]
	}
	sort.Slice(cmp.Worst, func(i, j int) bool {
		if cmp.Worst[i].Cost != cmp.Worst[j].Cost {
			return cmp.Worst[i].Cost > cmp.Worst[j].Cost
		}
		return cmp.Worst[i].PositionID < cmp.Worst[j].PositionID
	})
	if len(cmp.Worst) > MaxDisagreements {
		cmp.Worst = cmp.Worst[:MaxDisagreements]
	}
	return cmp
}
