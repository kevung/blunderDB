package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
)

// A position whose analysis mixes engines is left as it is: the count announced
// and the progress are both over the positions the batch evaluates, the mixed
// one is reported apart, and a scope holding nothing else says so.
func TestAnalyzeAnnouncesWhatItEvaluates(t *testing.T) {
	analysttest.Register(t, &analysttest.Fake{})
	path := t.TempDir() + "/mixed.db"
	db := NewDatabase()
	if err := db.SetupDatabase(path); err != nil {
		t.Fatal(err)
	}
	analysed := func(dice [2]int, second string) {
		t.Helper()
		p := domain.InitializePosition()
		p.Dice = dice
		id, err := db.SavePosition(&p)
		if err != nil {
			t.Fatal(err)
		}
		a := domain.PositionAnalysis{AnalysisType: "CheckerMove", AnalysisEngineVersion: "XG",
			CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
				{Move: "24/18 13/7", Equity: 0.2, AnalysisEngine: "XG", AnalysisDepth: "3-ply"},
				{Move: "13/7 13/7", Equity: 0.1, AnalysisEngine: second, AnalysisDepth: "2-ply", Index: 1},
			}}}
		if err := db.SaveAnalysis(id, a); err != nil {
			t.Fatal(err)
		}
	}
	analysed([2]int{6, 6}, "GNUbg")
	analysed([2]int{5, 5}, "XG")
	analysed([2]int{4, 4}, "XG")
	db.Close()

	run := func(args ...string) string {
		t.Helper()
		c := &CLI{db: NewDatabase()}
		defer c.db.Close()
		return captureOut(t, c, func() {
			if err := c.Run(append([]string{"analyze", "--db", path, "--jobs", "1", "--engine", "Fake", "--others"}, args...)); err != nil {
				t.Errorf("%v: %v", args, err)
			}
		})
	}
	out := run()
	if !strings.Contains(out, "Analyzing 2 position(s)") || !strings.Contains(out, "2/2 (100%)") || strings.Contains(out, "/3") {
		t.Errorf("announced and processed differ:\n%s", out)
	}
	if !strings.Contains(out, "1 position(s) left as they are") {
		t.Errorf("the mixed position is not reported:\n%s", out)
	}

	out = run()
	if !strings.Contains(out, "Nothing to do") || !strings.Contains(out, "1 position(s) left as they are") {
		t.Errorf("only the mixed position is left:\n%s", out)
	}
	var got struct {
		Total        int
		Analyzed     int
		RefusedMixed int `json:"refused_mixed"`
	}
	if err := json.Unmarshal([]byte(run("--format", "json")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 0 || got.Analyzed != 0 || got.RefusedMixed != 1 {
		t.Errorf("JSON of a scope with only the mixed position: %+v", got)
	}
}
