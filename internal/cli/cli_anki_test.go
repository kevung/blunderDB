package cli

import (
	"archive/zip"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// seedDeck builds a collection of n positions from the XG fixture and a deck
// drawn from it, synced so every position has a card.
func seedDeck(t *testing.T, cli *CLI, n int) (deckID int64, positionIDs []int64) {
	t.Helper()
	colID, ids := seedCollection(t, cli, "Openings", n)
	deckID, err := cli.db.CreateAnkiDeck("Drill", "", AnkiSourceCollection, colID, "")
	if err != nil {
		t.Fatalf("CreateAnkiDeck: %v", err)
	}
	if _, err := cli.db.SyncAnkiDeck(deckID); err != nil {
		t.Fatalf("SyncAnkiDeck: %v", err)
	}
	return deckID, ids
}

func TestCLI_AnkiDecks(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)

	out := captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "decks", "--db", dbPath}); err != nil {
			t.Fatalf("anki decks: %v", err)
		}
	})
	if !strings.Contains(out, "No decks found") {
		t.Errorf("expected empty-DB message, got:\n%s", out)
	}

	deckID, ids := seedDeck(t, cli, 3)

	out = captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "decks", "--db", dbPath}); err != nil {
			t.Fatalf("anki decks: %v", err)
		}
	})
	if !strings.Contains(out, "Drill") || !strings.Contains(out, "collection 1") {
		t.Errorf("text listing missing the deck:\n%s", out)
	}

	out = captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "decks", "--db", dbPath, "--format", "json"}); err != nil {
			t.Fatalf("anki decks --format json: %v", err)
		}
	})
	var decks []AnkiDeck
	if err := json.Unmarshal([]byte(out), &decks); err != nil {
		t.Fatalf("json output does not parse: %v\n%s", err, out)
	}
	if len(decks) != 1 || decks[0].ID != deckID || decks[0].CardCount != len(ids) || decks[0].NewCount != len(ids) {
		t.Errorf("json decks = %+v, want deck %d with %d new cards", decks, deckID, len(ids))
	}

	out = captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "decks", "--db", dbPath, "--format", "csv"}); err != nil {
			t.Fatalf("anki decks --format csv: %v", err)
		}
	})
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || lines[0] != "id,name,source,cards,due,new,request_retention,new_today,learning,review" {
		t.Errorf("csv output = %q, want a header and one row", out)
	}
}

func TestCLI_AnkiStats(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	deckID, ids := seedDeck(t, cli, 4)

	out := captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "stats", "--db", dbPath, "--deck", strconv.FormatInt(deckID, 10)}); err != nil {
			t.Fatalf("anki stats: %v", err)
		}
	})
	if !strings.Contains(out, "Drill") || !strings.Contains(out, "Total cards:") {
		t.Errorf("text stats missing the deck header:\n%s", out)
	}

	out = captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "stats", "--db", dbPath, "--deck", "1", "--format", "json"}); err != nil {
			t.Fatalf("anki stats --format json: %v", err)
		}
	})
	var got struct {
		Deck  AnkiDeck      `json:"deck"`
		Stats AnkiDeckStats `json:"stats"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json output does not parse: %v\n%s", err, out)
	}
	if got.Deck.ID != deckID || got.Stats.TotalCount != len(ids) || got.Stats.NewCount != len(ids) {
		t.Errorf("json stats = %+v, want %d new cards on deck %d", got, len(ids), deckID)
	}

	if err := cli.Run([]string{"anki", "stats", "--db", dbPath, "--deck", "99"}); err == nil {
		t.Error("expected an error for an unknown deck id")
	}
}

func TestCLI_AnkiForecast(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	_, ids := seedDeck(t, cli, 3)

	out := captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "forecast", "--db", dbPath, "--deck", "1", "--days", "7", "--format", "json"}); err != nil {
			t.Fatalf("anki forecast: %v", err)
		}
	})
	var days []AnkiForecastDay
	if err := json.Unmarshal([]byte(out), &days); err != nil {
		t.Fatalf("json output does not parse: %v\n%s", err, out)
	}
	if len(days) != 7 {
		t.Fatalf("forecast spans %d days, want 7", len(days))
	}
	// Fresh cards are due now: they all land on day 0.
	if days[0].Due != len(ids) {
		t.Errorf("day 0 due = %d, want %d", days[0].Due, len(ids))
	}

	out = captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "forecast", "--db", dbPath, "--days", "7"}); err != nil {
			t.Fatalf("anki forecast (all decks): %v", err)
		}
	})
	if !strings.Contains(out, "3 card(s) due over 7 day(s)") {
		t.Errorf("text forecast total missing:\n%s", out)
	}
}

func TestCLI_AnkiSync(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	colID, ids := seedCollection(t, cli, "Openings", 2)

	// Collection deck: created empty, the sync draws its cards.
	deckID, err := cli.db.CreateAnkiDeck("Drill", "", AnkiSourceCollection, colID, "")
	if err != nil {
		t.Fatalf("CreateAnkiDeck: %v", err)
	}
	out := captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "sync", "--db", dbPath, "--deck", strconv.FormatInt(deckID, 10)}); err != nil {
			t.Fatalf("anki sync: %v", err)
		}
	})
	if !strings.Contains(out, "2 card(s), 2 added") {
		t.Errorf("sync report = %q", out)
	}

	// Search deck in the GUI's JSON form: the stored ids are the source.
	positions, _ := cli.db.LoadAllPositions()
	extra := positions[len(positions)-1].ID
	source := `{"command":"s c","position":"{}","ids":[` + strconv.FormatInt(ids[0], 10) + `,` + strconv.FormatInt(extra, 10) + `]}`
	searchDeck, err := cli.db.CreateAnkiDeck("Cube", "", AnkiSourceSearch, 0, source)
	if err != nil {
		t.Fatalf("CreateAnkiDeck(search): %v", err)
	}
	out = captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "sync", "--db", dbPath, "--deck", strconv.FormatInt(searchDeck, 10)}); err != nil {
			t.Fatalf("anki sync (search): %v", err)
		}
	})
	if !strings.Contains(out, "2 card(s), 2 added") {
		t.Errorf("search sync report = %q", out)
	}
	deckPositions, err := cli.db.GetAnkiDeckPositions(searchDeck)
	if err != nil {
		t.Fatalf("GetAnkiDeckPositions: %v", err)
	}
	if len(deckPositions) != 2 {
		t.Errorf("search deck holds %d positions, want the 2 stored ids", len(deckPositions))
	}

	// Syncing again adds nothing.
	out = captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "sync", "--db", dbPath, "--deck", strconv.FormatInt(searchDeck, 10)}); err != nil {
			t.Fatalf("anki sync (again): %v", err)
		}
	})
	if !strings.Contains(out, "2 card(s), 0 added") {
		t.Errorf("second sync report = %q", out)
	}
}

func TestCLI_AnkiUsageErrors(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	cases := [][]string{
		{"anki"},
		{"anki", "bogus", "--db", dbPath},
		{"anki", "decks"},
		{"anki", "stats", "--db", dbPath},
		{"anki", "sync", "--db", dbPath},
		{"anki", "forecast", "--db", dbPath, "--deck", "42"},
		{"anki", "decks", "--db", dbPath, "--format", "xml"},
	}
	for _, args := range cases {
		var err error
		captureOut(t, cli, func() { err = cli.Run(args) })
		if err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
}

func TestCLI_StatsRecurringStudyDeck(t *testing.T) {
	cli, _ := setupCLIWithDB(t)
	_, ids := seedCollection(t, cli, "Openings", 2)

	deckID, err := cli.db.CreateStudyDeck("Worst groups", ids)
	if err != nil {
		t.Fatalf("createStudyDeck: %v", err)
	}
	deckPositions, err := cli.db.GetAnkiDeckPositions(deckID)
	if err != nil {
		t.Fatalf("GetAnkiDeckPositions: %v", err)
	}
	if len(deckPositions) != len(ids) {
		t.Errorf("deck holds %d positions, want the %d given", len(deckPositions), len(ids))
	}
}

func TestCLI_StatsRecurringRejectsBadStudyFlags(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	for _, args := range [][]string{
		{"stats", "recurring", "--db", dbPath, "--group", "-1"},
		{"stats", "recurring", "--db", dbPath, "--quiz", "--quiz-size", "0"},
	} {
		if err := cli.Run(args); err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
}

func TestCLI_StatsPlan(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	out := captureOut(t, cli, func() {
		if err := cli.Run([]string{"stats", "plan", "--db", dbPath, "--format", "json", "--queue"}); err != nil {
			t.Fatalf("stats plan: %v", err)
		}
	})
	var plan struct {
		MinErrors int
		Families  []any
		Tentative []any
	}
	if err := json.Unmarshal([]byte(out[strings.Index(out, "{"):]), &plan); err != nil {
		t.Fatalf("stats plan JSON: %v\n%s", err, out)
	}
	if plan.MinErrors != storage.StudyPlanMinErrors || plan.Families == nil || plan.Tentative == nil {
		t.Errorf("plan = %+v, want empty lists and the ADR's floor", plan)
	}
	for _, args := range [][]string{
		{"stats", "plan", "--db", dbPath, "--family", "-1"},
		{"stats", "plan", "--db", dbPath, "--quiz", "--quiz-size", "0"},
		{"stats", "plan", "--db", dbPath, "--deck", "Empty plan"},
	} {
		var err error
		captureOut(t, cli, func() { err = cli.Run(args) })
		if err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
}

func TestCLI_AnkiExport(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	deckID, _ := seedDeck(t, cli, 3)
	out := filepath.Join(t.TempDir(), "deck.apkg")
	stdout := captureOut(t, cli, func() {
		if err := cli.Run([]string{"anki", "export", "--db", dbPath, "--deck", strconv.FormatInt(deckID, 10), "--out", out, "--format", "apkg"}); err != nil {
			t.Fatalf("anki export: %v", err)
		}
	})
	if !strings.Contains(stdout, "3 card(s)") {
		t.Errorf("stdout = %q", stdout)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["collection.anki2"] || !names["media"] {
		t.Errorf("entries = %v", names)
	}

	for _, args := range [][]string{
		{"anki", "export", "--db", dbPath, "--out", out},
		{"anki", "export", "--db", dbPath, "--deck", "1", "--collection", "1", "--out", out},
		{"anki", "export", "--db", dbPath, "--deck", "1"},
		{"anki", "export", "--db", dbPath, "--deck", "1", "--out", out, "--format", "csv"},
	} {
		captureOut(t, cli, func() {
			if err := cli.Run(args); err == nil {
				t.Errorf("%v: want an error", args)
			}
		})
	}
}

// TestCLI_AnkiSettings sets a library default, overrides it on one deck, then
// hands the deck's setting back (ADR-0123 rule 5).
func TestCLI_AnkiSettings(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	deckID, _ := seedDeck(t, cli, 2)
	run := func(args ...string) {
		t.Helper()
		captureOut(t, cli, func() {
			if err := cli.Run(append([]string{"anki", "settings", "--db", dbPath}, args...)); err != nil {
				t.Fatalf("anki settings %v: %v", args, err)
			}
		})
	}
	newPerDay := func() *int {
		t.Helper()
		d, err := cli.ankiDeck(deckID)
		if err != nil {
			t.Fatal(err)
		}
		return d.NewPerDay
	}
	run("--new-per-day", "30")
	if p := newPerDay(); p == nil || *p != 30 {
		t.Fatalf("library default of 30 reads on the deck as %v", p)
	}
	run("--deck", strconv.FormatInt(deckID, 10), "--new-per-day", "none")
	if p := newPerDay(); p != nil {
		t.Fatalf("the deck's own 'no cap' reads as %d", *p)
	}
	run("--deck", strconv.FormatInt(deckID, 10), "--inherit", "newPerDay")
	if p := newPerDay(); p == nil || *p != 30 {
		t.Fatalf("after --inherit the deck reads %v, want the library's 30", p)
	}
}
