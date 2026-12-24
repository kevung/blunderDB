package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
)

// analyze runs the engine named, whatever it is, over the library and over one
// match, and says in its JSON which one it was.
func TestAnalyzeChoosesItsEngine(t *testing.T) {
	analysttest.Register(t, &analysttest.Fake{})
	path := t.TempDir() + "/engines.db"
	db := NewDatabase()
	if err := db.SetupDatabase(path); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ImportXGMatch("testdata/test.xg"); err != nil {
		t.Fatal(err)
	}
	matches, err := db.GetAllMatches()
	if err != nil || len(matches) != 1 {
		t.Fatalf("%v, %v", matches, err)
	}
	reached, err := db.GetMatchMovePositions(matches[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	inMatch := reached[0].Position.ID
	alone := domain.InitializePosition()
	alone.Dice = [2]int{6, 6}
	outside, err := db.SavePosition(&alone)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteAnalysis(inMatch); err != nil {
		t.Fatal(err)
	}
	smart := analyst.Settings{Engine: analysttest.Name, Level: "Smart"}
	if sum, err := database.AnalyzeMatch(context.Background(), db, matches[0].ID, smart, 1, nil, nil); err != nil || sum.Evaluated != 1 {
		t.Fatalf("one match: %+v, %v", sum, err)
	}
	db.Close()

	run := func(args ...string) string {
		t.Helper()
		c := &CLI{db: NewDatabase()}
		defer c.db.Close()
		out := captureOut(t, c, func() {
			if err := c.Run(append([]string{"analyze", "--db", path, "--jobs", "1"}, args...)); err != nil {
				t.Errorf("%v: %v", args, err)
			}
		})
		return out
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(run("--engine", "fake", "--level", "quick", "--format", "json")), &got); err != nil {
		t.Fatal(err)
	}
	if got["engine"] != "Fake" || got["level"] != "Quick" || got["evaluated"] != 1.0 || got["ply"] != nil {
		t.Errorf("the library: %v", got)
	}
	if out := run("--engine", "Grebe", "--stale"); !strings.Contains(out, "no Grebe analysis is stale") {
		t.Errorf("Grebe's stale sweep: %s", out)
	}
	if out := run("--engine", "Fake", "--stale"); !strings.Contains(out, "evaluated: 1") {
		t.Errorf("the stale sweep: %s", out)
	}
	db = NewDatabase()
	if err := db.OpenDatabase(path); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, id := range []int64{inMatch, outside} {
		if a, err := db.LoadAnalysis(id); err != nil || a.AnalysisEngineVersion != "Fake 1" {
			t.Errorf("position %d: %+v, %v", id, a, err)
		}
	}
}

// What the chosen engine lacks is an error that names it, before the database
// is opened.
func TestAnalyzeRefusesWhatTheEngineLacks(t *testing.T) {
	for args, want := range map[string]string{
		"--engine Grebe --ply 3":                   "no number of plies",
		"--engine Grebe --level 4-ply":             "its levels: 1-ply (Quick), 2-ply (Smart)",
		"--engine Grebe --prune-k 12":              "no pruning width",
		"--engine Grebe --compare":                 "gammonNet only",
		"--engine Grebe --rollout fast":            "gammonNet only",
		"--engine nobody":                          "unknown analysis engine",
		"--engine gammonNet --level Quick":         "no level",
		"--engine gammonNet --level 1-ply --ply 2": "not both",
	} {
		err := (&CLI{db: NewDatabase()}).Run(append([]string{"analyze", "--db", "absent.db"}, strings.Fields(args)...))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", args, err, want)
		}
	}
}
