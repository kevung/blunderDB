package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// TestCLI_CommandsJSON: with --format json, stdout is a single valid JSON
// document carrying the command's result; the text path is covered elsewhere.
func TestCLI_CommandsJSON(t *testing.T) {
	cases := []struct {
		name string
		seed bool
		args func(dbPath, dir string, matchID int64) []string
		ok   func(r map[string]any) bool
	}{
		{name: "vacuum",
			args: func(db, _ string, _ int64) []string { return []string{"vacuum", "--db", db} },
			ok: func(r map[string]any) bool {
				b, _ := r["size_before"].(float64)
				a, _ := r["size_after"].(float64)
				return b > 0 && a > 0
			}},
		{name: "verify",
			args: func(db, _ string, _ int64) []string { return []string{"verify", "--db", db} },
			ok:   func(r map[string]any) bool { return r["stats"] != nil }},
		{name: "create",
			args: func(_, dir string, _ int64) []string {
				return []string{"create", "--db", dir + "/created.db", "--user", "Alice"}
			},
			ok: func(r map[string]any) bool { return r["user"] == "Alice" }},
		{name: "edit",
			args: func(db, _ string, _ int64) []string { return []string{"edit", "--db", db, "--user", "Bob"} },
			ok:   func(r map[string]any) bool { c, _ := r["changes"].([]any); return len(c) == 1 }},
		{name: "delete", seed: true,
			args: func(db, _ string, id int64) []string {
				return []string{"delete", "--db", db, "--type", "match", "--id", fmt.Sprint(id), "--confirm"}
			},
			ok: func(r map[string]any) bool { return r["deleted"] == true }},
		{name: "export positions", seed: true,
			args: func(db, dir string, _ int64) []string {
				return []string{"export", "--db", db, "--type", "positions", "--file", dir + "/positions.txt"}
			},
			ok: func(r map[string]any) bool { n, _ := r["positions"].(float64); return n > 0 }},
		{name: "analyze nothing to do",
			args: func(db, _ string, _ int64) []string { return []string{"analyze", "--db", db} },
			ok:   func(r map[string]any) bool { n, ok := r["total"].(float64); return ok && n == 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Created before the database so that its cleanup runs after the
			// database is closed.
			dir := tempDir(t)
			cli, dbPath := setupCLIWithDB(t)
			var matchID int64
			if tc.seed {
				if err := cli.Run([]string{"import", "--db", dbPath, "--type", "match", "--file", testdataPath("test.xg")}); err != nil {
					t.Fatalf("import: %v", err)
				}
				matches, _ := cli.db.GetAllMatches()
				if len(matches) == 0 {
					t.Fatal("no matches after import")
				}
				matchID = matches[0].ID
			}
			args := append(tc.args(dbPath, dir, matchID), "--format", "json")
			out := captureOut(t, cli, func() {
				if err := cli.Run(args); err != nil {
					t.Fatalf("%v: %v", args, err)
				}
			})
			trimmed := bytes.TrimSpace([]byte(out))
			var result map[string]any
			if !json.Valid(trimmed) || json.Unmarshal(trimmed, &result) != nil {
				t.Fatalf("stdout is not a single JSON object:\n%s", out)
			}
			if !tc.ok(result) {
				t.Errorf("unexpected %s json: %s", tc.name, trimmed)
			}
		})
	}
}

// B.8 (#176): parseSearchFlags is now unit-testable on its own, without a
// database — it used to be inseparable from runSearch's 400+ lines.

func TestParseSearchFlags_MissingDB(t *testing.T) {
	t.Parallel()
	_, _, err := (&CLI{}).parseSearchFlags([]string{"--decision", "cube"})
	if err == nil {
		t.Fatal("expected an error for a missing --db")
	}
}

func TestParseSearchFlags_BuildsParams(t *testing.T) {
	t.Parallel()
	params, dbPath, err := (&CLI{}).parseSearchFlags([]string{
		"--db", "database.db", "--format", "JSON", "--limit", "5",
		"--decision", "cube", "--cube", "2",
	})
	if err != nil {
		t.Fatalf("parseSearchFlags: %v", err)
	}
	if dbPath != "database.db" {
		t.Errorf("expected dbPath=database.db, got %q", dbPath)
	}
	if params.format != "json" {
		t.Errorf("expected format to be lowercased to json, got %q", params.format)
	}
	if params.limit != 5 {
		t.Errorf("expected limit=5, got %d", params.limit)
	}
	if !params.filters.IncludeCube || params.filters.Filter.Cube.Value != 2 {
		t.Errorf("expected cube filter to be set, got %+v", params.filters.Filter.Cube)
	}
	if params.filters.Filter.DecisionType != CubeAction {
		t.Errorf("expected decision type cube, got %v", params.filters.Filter.DecisionType)
	}
}

func TestParseSearchFlags_InvalidDice(t *testing.T) {
	t.Parallel()
	_, _, err := (&CLI{}).parseSearchFlags([]string{"--db", "database.db", "--dice", "7"})
	if err == nil {
		t.Fatal("expected an error for an out-of-range die")
	}
}

func TestParseSearchFlags_MutuallyExclusiveComments(t *testing.T) {
	t.Parallel()
	_, _, err := (&CLI{}).parseSearchFlags([]string{"--db", "database.db", "--has-comment", "--no-comment"})
	if err == nil {
		t.Fatal("expected an error for --has-comment and --no-comment together")
	}
}

func TestSearch_MachineFormatsOwnStdout(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	if err := cli.Run([]string{"import", "--db", dbPath, "--type", "match", "--file", testdataPath("test.xg")}); err != nil {
		t.Fatalf("import: %v", err)
	}
	out := captureOut(t, cli, func() {
		if err := cli.Run([]string{"search", "--db", dbPath, "--format", "json", "--limit", "3"}); err != nil {
			t.Errorf("search json: %v", err)
		}
	})
	if !json.Valid(bytes.TrimSpace([]byte(out))) {
		t.Errorf("stdout is not only JSON:\n%s", out)
	}
	if !strings.Contains(out, `"xgid": "XGID=`) {
		t.Errorf("json rows carry no prefixed XGID:\n%s", out)
	}
	out = captureOut(t, cli, func() {
		if err := cli.Run([]string{"search", "--db", dbPath, "--format", "xgid", "--limit", "3"}); err != nil {
			t.Errorf("search xgid: %v", err)
		}
	})
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "XGID=") {
		t.Errorf("want 3 XGID lines, got %q", out)
	}
}

// The list rows name the study decks holding each position beside its
// collections, in the table and in JSON alike.
func TestRenderResults_Decks(t *testing.T) {
	t.Parallel()
	positions := []Position{{ID: 7}, {ID: 8}}
	fields := map[int64]storage.PositionListFields{
		7: {PositionID: 7, Collections: []storage.CollectionRef{}, Decks: []storage.DeckRef{{ID: 1, Name: "Pile A"}, {ID: 2, Name: "Pile B"}}},
		8: {PositionID: 8, Collections: []storage.CollectionRef{}, Decks: []storage.DeckRef{}},
	}
	var table bytes.Buffer
	if err := renderResults(&table, positions, nil, fields, "table"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(table.String(), "Decks") || !strings.Contains(table.String(), "Pile A, Pile B") {
		t.Errorf("table lacks the decks column:\n%s", table.String())
	}
	var out bytes.Buffer
	if err := renderResults(&out, positions, nil, fields, "json"); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Decks []string `json:"decks"`
	}
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 2 {
		t.Fatalf("json = %s, %v", out.String(), err)
	}
	if len(rows[0].Decks) != 2 || rows[0].Decks[1] != "Pile B" || rows[1].Decks == nil || len(rows[1].Decks) != 0 {
		t.Errorf("json decks = %+v, want [Pile A Pile B] then []", rows)
	}
}
