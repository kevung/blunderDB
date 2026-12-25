package cli

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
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
	if sum, err := database.Analyze(context.Background(), db, database.AnalysisRun{Scope: batch.Scope{Matches: []int64{matches[0].ID}}, Settings: smart, Jobs: 1}); err != nil || sum.Evaluated != 1 {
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
	// The scope of the flags: the match's positions the imported analyses
	// already cover, beside them, and the errors played there.
	match := strconv.FormatInt(matches[0].ID, 10)
	if out := run("--engine", "Fake", "--match", match); !strings.Contains(out, "every position of match "+match+" already has an analysis") {
		t.Errorf("the gaps of the match: %s", out)
	}
	var beside struct {
		Evaluated int
		MatchID   int64 `json:"match_id"`
		Errors    int
		Listed    []int64 `json:"error_position_ids"`
	}
	if err := json.Unmarshal([]byte(run("--engine", "Fake", "--match", match, "--others", "--format", "json")), &beside); err != nil {
		t.Fatal(err)
	}
	if beside.Evaluated == 0 || beside.MatchID != matches[0].ID || beside.Errors == 0 || beside.Errors != len(beside.Listed) {
		t.Errorf("beside the imported analyses: %+v", beside)
	}
	if out := run("--engine", "Fake", "--query", "ma"+match, "--others"); !strings.Contains(out, "Nothing to do") {
		t.Errorf("a second time, as a search: %s", out)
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
		"--engine Grebe --ply 3":         "its levels: 1-ply (Quick), 2-ply (Smart)",
		"--engine Grebe --level 4-ply":   "its levels: 1-ply (Quick), 2-ply (Smart)",
		"--engine Grebe --prune-k 12":    "no pruning width",
		"--engine gammonNet --compare":   "Grebe makes the new ones",
		"--compare --prune-k 12":         "no pruning width",
		"--engine Grebe --rollout ply=3": "ply 3 outside 0..2",
		"--level 1-ply --rollout fast":   "no --level",
		"--engine nobody":                "unknown analysis engine",
		"--ply 0":                        "its levels: 1-ply (Quick), 2-ply (Smart)",
		"--engine gammonNet":             "Grebe makes the new ones",
		"--compare --level 3-ply":        "no level",
		"--level 1-ply --ply 2":          "not both",
		"--match 1 --tournament 1":       "one of them",
		"--match 0":                      "0 is no id",
		"--match ,":                      "names no id",
		"--position x":                   "--position",
		"--stale --others":               "pick one",
		"--compare --match 1":            "whole library",
		"--rollout fast --position 1":    "does not combine",
	} {
		err := (&CLI{db: NewDatabase()}).Run(append([]string{"analyze", "--db", "absent.db"}, strings.Fields(args)...))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", args, err, want)
		}
	}
}

// Without --engine, the default one sweeps at its batch level, beavers included,
// and what it refuses it counts by reason; what only gammonNet does still runs on
// it.
func TestAnalyzeWithoutAnEngine(t *testing.T) {
	path := t.TempDir() + "/default.db"
	db := NewDatabase()
	if err := db.SetupDatabase(path); err != nil {
		t.Fatal(err)
	}
	beavered, err := domain.DecodeXGID("-a----E-C----E---bbbbbbbB-:0:0:1:00:0:0:0:0:10")
	if err != nil {
		t.Fatal(err)
	}
	beavered.HasBeaver = 1
	if _, err := db.SavePosition(&beavered); err != nil {
		t.Fatal(err)
	}
	decided := beavered
	decided.Score = [2]int{1, 60}
	if _, err := db.SavePosition(&decided); err != nil {
		t.Fatal(err)
	}
	db.Close()
	run := func(args ...string) string {
		t.Helper()
		c := &CLI{db: NewDatabase()}
		defer c.db.Close()
		return captureOut(t, c, func() {
			if err := c.Run(append([]string{"analyze", "--db", path, "--jobs", "1"}, args...)); err != nil {
				t.Errorf("%v: %v", args, err)
			}
		})
	}
	if out := run("--compare"); !strings.Contains(out, "Nothing to compare") {
		t.Errorf("--compare: %s", out)
	}
	if out := run("--rollout", "games=36,truncation=1", "--query", "s E>5000"); strings.Contains(out, "Grebe") {
		t.Errorf("--rollout: %s", out)
	}
	if out := run(); !strings.Contains(out, "with Grebe (2-ply (Smart)") || !strings.Contains(out, "evaluated: 1, refused: 1") || !strings.Contains(out, "refused 1 position(s) at a score where the match is all but decided") {
		t.Errorf("by default: %s", out)
	}
	if out := run("--format", "json"); !strings.Contains(out, `"refused_range": 1`) {
		t.Errorf("json: %s", out)
	}
	if out := run("--level", "1-ply", "--stale"); !strings.Contains(out, "with Grebe (1-ply (Quick)") || !strings.Contains(out, "evaluated: 1") {
		t.Errorf("at another level: %s", out)
	}
	if out := run("--level", "1-ply", "--stale"); !strings.Contains(out, "Nothing to do") {
		t.Errorf("a second stale pass: %s", out)
	}
}

// Under another table than the built-in one, the sweep says which positions it
// valued without it, what follows and what to do, in text and in JSON.
func TestAnalyzeSaysTheBuiltInTable(t *testing.T) {
	path := t.TempDir() + "/table.db"
	db := NewDatabase()
	if err := db.SetupDatabase(path); err != nil {
		t.Fatal(err)
	}
	table, err := db.ImportMET("pkg/blunderdb/engine/testdata/met/Rockwell-Kazaross.xml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := domain.DecodeXGID("-a----E-C----E---bbbbbbbB-:0:0:1:00:2:4:0:7:10")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SavePosition(&p); err != nil {
		t.Fatal(err)
	}
	db.Close()
	// Chosen by an earlier version: no command makes another table current now.
	st, err := sqlite.Open(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.MatchEquityTables().SetCurrent(context.Background(), "", table.ID); err != nil {
		t.Fatal(err)
	}
	st.Close()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "1 position(s) valued with Kazaross-XG2, not with the current match equity table"},
		{[]string{"--stale", "--level", "1-ply", "--format", "json"}, `"built_in_met": 1`},
	} {
		c := &CLI{db: NewDatabase()}
		out := captureOut(t, c, func() {
			if err := c.Run(append([]string{"analyze", "--db", path, "--jobs", "1"}, tc.args...)); err != nil {
				t.Error(err)
			}
		})
		c.db.Close()
		if !strings.Contains(out, tc.want) || !strings.Contains(out, "met --use 0") {
			t.Errorf("%v: %s", tc.args, out)
		}
	}
}

// A reach given empty, or naming nothing in the library, never reads as the
// whole library nor as one analysed already.
func TestAnalyzeRefusesAnEmptyReach(t *testing.T) {
	analysttest.Register(t, &analysttest.Fake{})
	path := t.TempDir() + "/empty.db"
	db := NewDatabase()
	if err := db.SetupDatabase(path); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ImportGnuBGMatch("testdata/gnubg_roll_then_resign_1p.mat"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for _, tc := range [][3]string{
		{"--match", "", "names no id"}, {"--tournament", ",", "names no id"}, {"--position", "", "names no id"},
		{"--query", "", "is empty"}, {"--match", "999", "match 999"},
		{"--match", "1,998,999", "matches 998, 999"}, {"--tournament", "998,999", "tournaments 998, 999"}, {"--position", "1,999", "position 999"},
	} {
		c := &CLI{db: NewDatabase()}
		var err error
		out := captureOut(t, c, func() {
			err = c.Run([]string{"analyze", "--db", path, "--engine", analysttest.Name, tc[0], tc[1]})
		})
		c.db.Close()
		if err == nil || !strings.Contains(err.Error(), tc[2]) {
			t.Errorf("%s %q: %v, %s; want %q", tc[0], tc[1], err, out, tc[2])
		}
	}
}
