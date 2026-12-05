package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Total-failure errors, --fail-on-error, --format json
// ---------------------------------------------------------------------------

// writePositionFile writes one JSON-serialized Position per non-empty line,
// mirroring the `import --type position` file format.
func writePositionFile(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(tempDir(t), "positions.txt")
	content := ""
	for _, l := range lines {
		content += l + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

func validPositionLine(t *testing.T) string {
	t.Helper()
	pos := InitializePosition()
	data, err := json.Marshal(pos)
	if err != nil {
		t.Fatalf("marshal position: %v", err)
	}
	return string(data)
}

// TestCLI_ImportPosition_ExitStatus: a position import fails when it imports
// nothing, and a partial failure succeeds unless --fail-on-error is set.
func TestCLI_ImportPosition_ExitStatus(t *testing.T) {
	t.Parallel()
	valid := validPositionLine(t)
	cases := []struct {
		name        string
		lines       []string
		failOnError bool
		wantErr     bool
	}{
		{name: "none imported", lines: []string{"not json", "also not json"}, wantErr: true},
		{name: "empty file", wantErr: true},
		{name: "partial failure", lines: []string{valid, "garbage line"}},
		{name: "partial failure with --fail-on-error", lines: []string{valid, "garbage line"}, failOnError: true, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cli, dbPath := setupCLIWithDB(t)
			args := []string{"import", "--db", dbPath, "--type", "position", "--file", writePositionFile(t, tc.lines...)}
			if tc.failOnError {
				args = append(args, "--fail-on-error")
			}
			if err := cli.Run(args); (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
		})
	}
}

func TestCLI_ImportPosition_JSON(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	path := writePositionFile(t, validPositionLine(t), "garbage line")

	out := captureOut(t, cli, func() {
		err := cli.Run([]string{"import", "--db", dbPath, "--type", "position", "--file", path, "--format", "json"})
		if err != nil {
			t.Fatalf("position import json: %v", err)
		}
	})

	trimmed := bytes.TrimSpace([]byte(out))
	if !json.Valid(trimmed) {
		t.Fatalf("stdout is not a single valid JSON document:\n%s", out)
	}
	var result importPositionResult
	if err := json.Unmarshal(trimmed, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if result.Imported != 1 || result.Failed != 1 {
		t.Errorf("expected imported=1 failed=1, got %+v", result)
	}
}

// TestCLI_ImportBatch_ExitStatus: a batch import fails when no file is
// imported, succeeds when it only meets duplicates (the nominal night of a cron
// job) or a partial failure, unless --fail-on-error is set.
func TestCLI_ImportBatch_ExitStatus(t *testing.T) {
	t.Parallel()
	good, err := os.ReadFile(testdataPath("test.xg"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	bad := []byte("not a real match file")
	cases := []struct {
		name        string
		files       map[string][]byte
		twice       bool
		failOnError bool
		wantErr     bool
	}{
		{name: "no files", wantErr: true},
		{name: "all failed", files: map[string][]byte{"bad.xg": bad}, wantErr: true},
		{name: "duplicates only", files: map[string][]byte{"match.xg": good}, twice: true},
		{name: "partial failure", files: map[string][]byte{"bad.xg": bad, "good.xg": good}},
		{name: "partial failure with --fail-on-error", files: map[string][]byte{"bad.xg": bad, "good.xg": good}, failOnError: true, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cli, dbPath := setupCLIWithDB(t)
			dir := tempDir(t)
			for name, data := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
					t.Fatalf("WriteFile: %v", err)
				}
			}
			args := []string{"import", "--db", dbPath, "--type", "batch", "--dir", dir}
			if tc.failOnError {
				args = append(args, "--fail-on-error")
			}
			if tc.twice {
				if err := cli.Run(args); err != nil {
					t.Fatalf("first import: %v", err)
				}
			}
			if err := cli.Run(args); (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
		})
	}
}

func TestCLI_ImportBatch_JSON(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	dir := tempDir(t)
	good, err := os.ReadFile(testdataPath("test.xg"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "good.xg"), good, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	out := captureOut(t, cli, func() {
		err := cli.Run([]string{"import", "--db", dbPath, "--type", "batch", "--dir", dir, "--format", "json"})
		if err != nil {
			t.Fatalf("batch import json: %v", err)
		}
	})

	trimmed := bytes.TrimSpace([]byte(out))
	if !json.Valid(trimmed) {
		t.Fatalf("stdout is not a single valid JSON document:\n%s", out)
	}
	var result importBatchResult
	if err := json.Unmarshal(trimmed, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if result.Success != 1 || result.Total != 1 || len(result.Files) != 1 {
		t.Errorf("unexpected batch summary: %+v", result)
	}
}

func TestCLI_ImportMatch_JSON(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)

	out := captureOut(t, cli, func() {
		err := cli.Run([]string{"import", "--db", dbPath, "--type", "match", "--file", testdataPath("test.xg"), "--format", "json"})
		if err != nil {
			t.Fatalf("match import json: %v", err)
		}
	})

	trimmed := bytes.TrimSpace([]byte(out))
	if !json.Valid(trimmed) {
		t.Fatalf("stdout is not a single valid JSON document:\n%s", out)
	}
	var result importMatchResult
	if err := json.Unmarshal(trimmed, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if result.Type != "match" || result.MatchID == 0 {
		t.Errorf("unexpected match import result: %+v", result)
	}
}

func TestCLI_Import_UnknownFormat(t *testing.T) {
	t.Parallel()
	cli, dbPath := setupCLIWithDB(t)
	err := cli.Run([]string{"import", "--db", dbPath, "--type", "match", "--file", testdataPath("test.xg"), "--format", "yaml"})
	if err == nil {
		t.Fatal("expected an error for an unknown --format value")
	}
}

func TestCLI_ImportBatch_ResumeSkipsJournaledFiles(t *testing.T) {
	t.Parallel()
	cli, dbPath := setupCLIWithDB(t)
	dir := tempDir(t)
	good, err := os.ReadFile(testdataPath("test.xg"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "good.xg"), good, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := cli.Run([]string{"import", "--db", dbPath, "--type", "batch", "--dir", dir}); err != nil {
		t.Fatalf("first import: %v", err)
	}
	batches, err := cli.db.ListImportBatches(10, 0)
	if err != nil || len(batches) != 1 {
		t.Fatalf("batches = %v, err %v", batches, err)
	}
	id := batches[0].ID
	journal, err := cli.db.ImportJournal(id)
	if err != nil || len(journal) != 1 || journal[0].Outcome != "new" || journal[0].MatchID == 0 {
		t.Fatalf("journal = %+v, err %v", journal, err)
	}

	// Nothing left to do is a success, and writes nothing more.
	if err := cli.Run([]string{"import", "--db", dbPath, "--type", "batch", "--dir", dir, "--resume", fmt.Sprint(id)}); err != nil {
		t.Fatalf("resuming a finished batch: %v", err)
	}
	if journal, _ = cli.db.ImportJournal(id); len(journal) != 1 {
		t.Errorf("a skipped file was journaled again: %+v", journal)
	}
	if err := cli.Run([]string{"import", "--db", dbPath, "--type", "batch", "--dir", dir, "--resume", fmt.Sprint(id + 99)}); err == nil {
		t.Error("resuming an unknown batch must fail")
	}
}

// A match already held under another format is enriched in place; its
// positions are known, so the report must not announce them as new.
func TestImport_ReportCountsOnlyNewPositions(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	for _, f := range []string{"charlot1-charlot2_7p_2025-11-08-2305.xg", "charlot1-charlot2_7p_2025-11-08-2305.sgf"} {
		out := captureOut(t, cli, func() {
			if err := cli.Run([]string{"import", "--db", dbPath, "--type", "match", "--file", testdataPath(f)}); err != nil {
				t.Fatalf("import %s: %v", f, err)
			}
		})
		if strings.HasSuffix(f, ".sgf") && !regexp.MustCompile(`New positions\s+0\n`).MatchString(out) {
			t.Errorf("second import announces known positions as new:\n%s", out)
		}
	}
}
