package database

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

var updateTwoEngines = flag.Bool("update-two-engines", false, "rewrite testdata/two_engine_analysis.json")

// What the store gives back for a play saved from Eval with gammonNet, then
// with Grebe, both preferring the same move: the shape
// frontend/src/__tests__/EngineComparison.test.js mounts. The merged list
// attributes the shared moves to the last engine and keeps the other's only
// where it evaluated them alone.
func TestTwoEngineAnalysisFixture(t *testing.T) {
	d := newBatchTestDB(t)
	pos := domain.InitializePosition()
	pos.Dice, pos.Score = [2]int{4, 1}, [2]int{-1, -1}
	id, err := d.SavePosition(&pos)
	if err != nil {
		t.Fatal(err)
	}
	verdict := func(engine, depth string, names []string, equities []float64) PositionAnalysis {
		v := PositionAnalysis{AnalysisType: "CheckerMove", CheckerAnalysis: &CheckerAnalysis{}}
		for i, name := range names {
			m := CheckerMove{Index: i, Move: name, Equity: equities[i], AnalysisEngine: engine, AnalysisDepth: depth}
			if i > 0 {
				e := equities[0] - equities[i]
				m.EquityError = &e
			}
			v.CheckerAnalysis.Moves = append(v.CheckerAnalysis.Moves, m)
		}
		return v
	}
	for _, v := range []PositionAnalysis{
		verdict(gammonnet.EngineVersion, "2-ply", []string{"24/23 13/9", "13/9 6/5", "13/8"}, []float64{0.004, -0.01, -0.03}),
		verdict(analyst.GrebeIdentity.Version, "2-ply", []string{"24/23 13/9", "13/9 6/5"}, []float64{0.006, -0.002}),
	} {
		if got, err := d.SaveDisplayedEvaluation(id, v, 0); err != nil || got != EvaluationWritten {
			t.Fatalf("SaveDisplayedEvaluation = %q, %v", got, err)
		}
	}
	a, err := d.LoadAnalysis(id)
	if err != nil {
		t.Fatal(err)
	}
	a.CreationDate, a.LastModifiedDate = time.Time{}, time.Time{}
	got, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	// By name: a new version of either engine is no change of shape.
	labels := strings.NewReplacer(gammonnet.EngineVersion, gammonnet.Identity.Name, analyst.GrebeIdentity.Version, analyst.GrebeIdentity.Name)
	got = []byte(labels.Replace(string(got)) + "\n")
	path := filepath.Join("testdata", "two_engine_analysis.json")
	if *updateTwoEngines {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("%s no longer matches what the store gives back (rewrite with -update-two-engines):\n%s", path, got)
	}
}
