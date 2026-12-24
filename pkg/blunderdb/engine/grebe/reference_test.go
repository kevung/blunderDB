// SPDX-License-Identifier: MIT

package grebe

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// The references are Grebe's own records at the pinned commit, copied by
// _convert, and its answers on random positions (_convert/record.mjs).
//
// The tolerances leave room for one rounding of the port's own, the network's
// bias summed first instead of last. A larger gap is a defect, at the scores met
// here: the normalised scale divides by the cube's share of the match, so that
// 24-away 2-away turns 2e-7 of match-winning chance into 2e-4 of equity.
const (
	probTolerance   = 1e-5
	equityTolerance = 2e-5
)

// allReferences replays every record instead of a sample, about three minutes on
// one core: BLUNDERDB_GREBE_ALL=1.
var allReferences = os.Getenv("BLUNDERDB_GREBE_ALL") != ""

// sampled keeps one record in `every` of an ordinary run, one in four of those
// under -short.
func sampled(i, every int) bool {
	if testing.Short() {
		every *= 4
	}
	return allReferences || i%every == 0
}

func readPacked(t testing.TB, name string) []byte {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readLines[T any](t testing.TB, name string) (out []T) {
	t.Helper()
	for line := range bytes.Lines(readPacked(t, name)) {
		var v T
		if err := json.Unmarshal(line, &v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func newTestEvaluator(t testing.TB) *Evaluator {
	t.Helper()
	e, err := NewEvaluator()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// newTableLessEvaluator is the engine the golden files were written with: the
// one-sided table was not attached.
func newTableLessEvaluator(t testing.TB) *Evaluator {
	e := newTestEvaluator(t)
	e.shared = &shared{net: e.net, two: e.two}
	return e
}

// gap follows the largest deviation of a run and where it is.
type gap struct {
	max float64
	at  string
}

func (g *gap) see(got, want float32, at string) {
	if d := math.Abs(float64(got) - float64(want)); d > g.max || math.IsNaN(d) {
		g.max, g.at = d, at
	}
}

func (g *gap) check(t *testing.T, name string, tolerance float64) {
	t.Helper()
	t.Logf("%s: largest gap %.2e (%s)", name, g.max, g.at)
	if !(g.max <= tolerance) {
		t.Errorf("%s: gap %.2e at %s, tolerance %.0e", name, g.max, g.at, tolerance)
	}
}

// row is a line of Grebe's parity set.
type row struct {
	ID     int
	Points [24]int8
	Bar    [2]int8
	Turn   int
	Probs  Probs
}

func (r *row) position() Position {
	var p Position
	for pt := 1; pt <= 24; pt++ {
		n := r.Points[pt-1]
		if r.Turn == 1 {
			n = -r.Points[24-pt]
		}
		if n != 0 {
			p.board.add(pt, n)
		}
	}
	if n := r.Bar[r.Turn]; n > 0 {
		p.board.add(rootBar, n)
	}
	if n := r.Bar[1-r.Turn]; n > 0 {
		p.board.add(foeBar, -n)
	}
	p.stakes = stakes{cube: 1, owner: nobody}
	return p
}

func rowsByID(t testing.TB) map[int]*row {
	byID := map[int]*row{}
	for _, r := range readLines[row](t, "rows.jsonl.gz") {
		byID[r.ID] = &r
	}
	return byID
}

// The bear-offs come from the table before its rounding to 16 bits, hence their
// wider tolerance; the network's vectors from PureTD's Python model, with the
// outcome rules applied.
func TestLeavesMatchTheReference(t *testing.T) {
	for _, set := range []struct {
		file      string
		tolerance float64
	}{{"rows.jsonl.gz", 1e-6}, {"bearoff.jsonl.gz", 4e-5}} {
		e, g := newTestEvaluator(t), gap{}
		for _, r := range readLines[row](t, set.file) {
			p := r.position()
			out := make([]Probs, 1)
			b := []board{p.board}
			if set.file == "rows.jsonl.gz" {
				// Not through the table, which these vectors ignore.
				encode(&b[0], root, &e.x[0])
				if err := e.eval.Evaluate(e.x[0][:], (*[5]float32)(&out[0])); err != nil {
					t.Fatal(err)
				}
				applyOutcomeRules(&b[0], root, &out[0])
			} else if err := e.evaluate(b, root, out); err != nil {
				t.Fatal(err)
			}
			for k := range r.Probs {
				g.see(out[0][k], r.Probs[k], set.file)
			}
		}
		g.check(t, set.file, set.tolerance)
	}
}

type goldenPlay struct {
	Moves     [][2]int8
	Successor string
	Probs     Probs
	Cubeless  float32
	Cubeful   float32
	EvalPly   int
}

// placed is the reference's 26-character board, the mover in capitals.
func (b *board) placed() string {
	out := bytes.Repeat([]byte{'-'}, 26)
	for i, n := range b.pips {
		if n > 0 {
			out[i] = 'A' + byte(n) - 1
		} else if n < 0 {
			out[i] = 'a' + byte(-n) - 1
		}
	}
	return string(out)
}

// TestCheckerMatchesTheGoldenFile replays the reference's record of whole
// rankings, at 1 ply and at reduced 2 ply: the same number of leaves, which
// only the same tree gives, and the same play first. It was written at
// HedgeHog's default cube efficiency.
func TestCheckerMatchesTheGoldenFile(t *testing.T) {
	type golden struct {
		Row, Ply, LeafCalls int
		Plays               []goldenPlay
	}
	rows := rowsByID(t)
	e := newTableLessEvaluator(t)
	var probs, equity gap
	deeper := 0
	for _, g := range readLines[golden](t, "checker.jsonl.gz") {
		if g.Ply == 2 {
			if deeper++; !sampled(deeper, 10) {
				continue
			}
		}
		p := rows[g.Row].position()
		at := "row " + p.board.placed()
		e.asked = 0
		got, err := e.checker(&p, g.Row%6+1, g.Row/6%6+1, g.Ply, 0.68, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(g.Plays) || e.asked != g.LeafCalls {
			t.Errorf("%s: %d plays and %d leaves, want %d and %d", at, len(got), e.asked, len(g.Plays), g.LeafCalls)
			continue
		}
		if len(got) == 0 {
			continue
		}
		if b := got[0].board.placed(); b != g.Plays[0].Successor {
			t.Errorf("%s: best play leads to %s", at, b)
		}
		for i := range got {
			c := &got[i]
			k := slices.IndexFunc(g.Plays, func(w goldenPlay) bool { return w.Successor == c.board.placed() })
			if k < 0 {
				t.Fatalf("%s: play to %s is not the reference's", at, c.board.placed())
			}
			w := &g.Plays[k]
			if c.Ply != w.EvalPly || len(c.Moves) != len(w.Moves) {
				t.Errorf("%s: play to %s searched at %d ply in %d hops, want %d in %d", at, w.Successor, c.Ply, len(c.Moves), w.EvalPly, len(w.Moves))
				continue
			}
			for m := range c.Moves {
				if c.Moves[m] != (Move{w.Moves[m][0], w.Moves[m][1]}) {
					t.Errorf("%s: play to %s made by %v, want %v", at, w.Successor, c.Moves, w.Moves)
					break
				}
			}
			for j := range w.Probs {
				probs.see(c.Probs[j], w.Probs[j], at)
			}
			equity.see(c.CubelessEquity, w.Cubeless, at)
			equity.see(c.CubefulEquity, w.Cubeful, at)
		}
	}
	probs.check(t, "probabilities", probTolerance)
	equity.check(t, "equities", equityTolerance)
}

// TestCubeMatchesTheGoldenFile replays the reference's record of the full
// recursion, at 0, 1 and reduced 2 ply under five stakes.
func TestCubeMatchesTheGoldenFile(t *testing.T) {
	type golden struct {
		Row, Ply, LeafCalls              int
		Context                          string
		Probs                            Probs
		NoDouble, DoubleTake, DoublePass float32
		Verdict                          Verdict
	}
	contexts := map[string]stakes{
		"money-jacoby":  {cube: 1, owner: nobody, jacoby: true},
		"money-owned-2": {cube: 2, owner: root},
		"5a7a":          {cube: 1, owner: nobody, match: true, score: matchScore{my: 5, opp: 7}},
		"2a4a":          {cube: 1, owner: nobody, match: true, score: matchScore{my: 2, opp: 4}},
		"5a7a-owned-2":  {cube: 2, owner: root, match: true, score: matchScore{my: 5, opp: 7}},
	}
	rows := rowsByID(t)
	e := newTableLessEvaluator(t)
	var probs, equity gap
	deeper := 0
	for _, g := range readLines[golden](t, "cube.jsonl.gz") {
		if g.Ply == 2 {
			if deeper++; !sampled(deeper, 5) {
				continue
			}
		}
		p := rows[g.Row].position()
		p.stakes = contexts[g.Context]
		at := g.Context + " " + p.board.placed()
		e.asked = 0
		d, ok, err := e.cube(&p, g.Ply, 0.76, false)
		if err != nil || !ok {
			t.Fatalf("%s: %v %v", at, ok, err)
		}
		if e.asked != g.LeafCalls {
			t.Errorf("%s at %d ply: %d leaves, want %d", at, g.Ply, e.asked, g.LeafCalls)
		}
		if d.Verdict != g.Verdict {
			t.Errorf("%s at %d ply: %s, want %s", at, g.Ply, d.Verdict, g.Verdict)
		}
		for j := range g.Probs {
			probs.see(d.Probs[j], g.Probs[j], at)
		}
		equity.see(d.NoDouble, g.NoDouble, at)
		equity.see(d.DoubleTake, g.DoubleTake, at)
		equity.see(d.DoublePass, g.DoublePass, at)
	}
	probs.check(t, "probabilities", probTolerance)
	equity.check(t, "equities", equityTolerance)
}

type wireProbs struct{ Win, WinGammon, WinBackgammon, LoseGammon, LoseBackgammon float32 }

type wireAnswer struct {
	XGID   string
	Tier   string
	Answer struct {
		Kind       string
		Ply        int
		Candidates []struct {
			Move                          [][2]int8
			Probabilities                 wireProbs
			CubelessEquity, CubefulEquity float32
		}
		DoubleAvailable bool
		Probabilities   wireProbs
		Equities        struct{ NoDouble, DoubleTake, DoublePass float32 }
		Verdict         Verdict
	}
}

// publishedAnswers are Grebe's golden answers, each position at both tiers.
func publishedAnswers(t testing.TB) (out []wireAnswer) {
	t.Helper()
	if err := json.Unmarshal(readPacked(t, "answers.json.gz"), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestAnswersMatchTheReference compares whole answers at both tiers, from the
// XGID to the verdict: Grebe's published golden answers, then the recorded ones.
// The evaluator forks, which no result may show.
func TestAnswersMatchTheReference(t *testing.T) {
	published := publishedAnswers(t)
	of := func(tier string) (out []wireAnswer) {
		for _, a := range published {
			if a.Tier == tier {
				out = append(out, a)
			}
		}
		return out
	}
	for name, answers := range map[string][]wireAnswer{
		"published":       of("quick"),
		"recorded":        readLines[wireAnswer](t, "recorded.jsonl.gz"),
		"published smart": of("smart"),
		"recorded smart":  readLines[wireAnswer](t, "recorded-smart.jsonl.gz"),
	} {
		t.Run(name, func(t *testing.T) {
			e := newTestEvaluator(t)
			e.SetCores(gammonnet.ProcessCores(), false)
			var probs, equity gap
			for i := range answers {
				if sampled(i, 4) {
					compareAnswer(t, e, &answers[i], &probs, &equity)
				}
			}
			probs.check(t, "probabilities", probTolerance)
			equity.check(t, "equities", equityTolerance)
		})
	}
}

func compareAnswer(t *testing.T, e *Evaluator, w *wireAnswer, probs, equity *gap) {
	t.Helper()
	dp, err := domain.DecodeXGID(w.XGID)
	if err != nil {
		t.Fatal(err)
	}
	p, err := FromDomain(&dp)
	if err != nil {
		t.Fatalf("%s: %v", w.XGID, err)
	}
	// A gammon is worth nothing to a side the cube already takes to the match.
	// Plays that differ by it alone then tie, and rounding picks one: that
	// side's gammons do not compare.
	st := &p.stakes
	counts := [2]bool{!st.match || st.cube < st.score.my, !st.match || st.cube < st.score.opp}
	see := func(got Probs, want wireProbs) {
		for k, v := range []float32{want.Win, want.WinGammon, want.WinBackgammon, want.LoseGammon, want.LoseBackgammon} {
			if (k == winGammon || k == winBackgammon) && !counts[root] ||
				(k == loseGammon || k == loseBackgammon) && !counts[foe] {
				continue
			}
			probs.see(got[k], v, w.XGID)
		}
	}
	a := &w.Answer
	if a.Kind == "cube" {
		d, ok, err := e.Cube(&p)
		if err != nil {
			t.Fatal(err)
		}
		if ok != a.DoubleAvailable {
			t.Errorf("%s: double available %v, want %v", w.XGID, ok, a.DoubleAvailable)
		}
		if !ok || !a.DoubleAvailable {
			return
		}
		if d.Verdict != a.Verdict {
			t.Errorf("%s: %s (%.5f %.5f), want %s (%.5f %.5f)", w.XGID, d.Verdict, d.NoDouble, d.DoubleTake, a.Verdict, a.Equities.NoDouble, a.Equities.DoubleTake)
		}
		see(d.Probs, a.Probabilities)
		equity.see(d.NoDouble, a.Equities.NoDouble, w.XGID)
		equity.see(d.DoubleTake, a.Equities.DoubleTake, w.XGID)
		equity.see(d.DoublePass, a.Equities.DoublePass, w.XGID)
		return
	}

	tier := Quick
	if w.Tier == "smart" {
		tier = Smart
	}
	got, err := e.CheckerAt(tier, &p, dp.Dice[0], dp.Dice[1])
	if err != nil {
		t.Fatal(err)
	}
	if want := len(a.Candidates); min(len(got), rootFilter) != want {
		t.Errorf("%s: %d candidates, want %d", w.XGID, len(got), want)
		return
	}
	for i, wc := range a.Candidates {
		hops := make([]Move, len(wc.Move))
		for k, m := range wc.Move {
			hops[k] = Move{m[0], m[1]}
		}
		pips, ok := p.board.after(hops)
		k := slices.IndexFunc(got, func(c Candidate) bool { return c.board.pips == pips })
		if !ok || k < 0 || k >= rootFilter {
			t.Errorf("%s: the reference's play %v is not a candidate", w.XGID, hops)
			continue
		}
		if i == 0 && k != 0 {
			t.Errorf("%s: best play %v (%.5f), want %v (%.5f)", w.XGID, got[0].Moves, got[0].CubefulEquity, hops, wc.CubefulEquity)
		}
		if got[k].Ply != a.Ply {
			t.Errorf("%s: %d ply, want %d", w.XGID, got[k].Ply, a.Ply)
		}
		see(got[k].Probs, wc.Probabilities)
		// The reference's is the money equity at a score too.
		if counts[root] && counts[foe] {
			equity.see(got[k].Probs.cubeless(), wc.CubelessEquity, w.XGID)
		}
		equity.see(got[k].CubefulEquity, wc.CubefulEquity, w.XGID)
	}
}
