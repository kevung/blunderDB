package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
)

func TestRolloutCommandRollsNamedPlays(t *testing.T) {
	cli := &CLI{}
	var runErr error
	out := captureOut(t, cli, func() {
		runErr = cli.runRollout([]string{"--games", "36", "--truncation", "1", "--jsd", "0", "--format", "json",
			"--move", "8/5 6/5", "--move", "13/10 10/9",
			"XGID=-b----E-C---eE---c-e----B-:0:0:1:31:0:0:0:0:10"})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	var res rollout.Result
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if res.Kind != rollout.KindMoves || len(res.Candidates) != 2 || res.Games != 36 {
		t.Fatalf("kind %s, %d candidates, %d games", res.Kind, len(res.Candidates), res.Games)
	}
	if res.Candidates[0].Move != "8/5 6/5" {
		t.Fatalf("best %q, want 8/5 6/5", res.Candidates[0].Move)
	}
}

func TestRolloutCommandPlayedByGrebe(t *testing.T) {
	cli := &CLI{}
	id := "XGID=-b----E-C---eE---c-e----B-:0:0:1:31:0:0:0:0:10"
	for _, named := range [][]string{nil, {"--engine", "grebe"}} {
		var runErr error
		out := captureOut(t, cli, func() {
			runErr = cli.runRollout(append(named, "--games", "36", "--truncation", "1", "--candidates", "2", id))
		})
		if runErr != nil || !strings.Contains(out, "blunderDB rollout v1 / Grebe") {
			t.Errorf("%v: %v\n%s", named, runErr, out)
		}
	}
	for _, args := range [][]string{{"--engine", "gnubg", id}, {"--engine", "gammonNet", id}, {"--engine", "Grebe", "--ply", "3", id}} {
		if err := (&CLI{}).runRollout(args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestRolloutCommandRefusesAnIllegalPlay(t *testing.T) {
	err := (&CLI{}).runRollout([]string{"--games", "36", "--move", "24/1",
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:31:0:0:0:0:10"})
	if err == nil || !strings.Contains(err.Error(), "not a legal play") {
		t.Fatalf("err %v, want a refusal naming the play", err)
	}
}

// --store writes the rollout on the position of --db; analyze --rollout then
// finds nothing left to do with the same settings.
func TestRolloutCommandStoresAndAnalyzeResumes(t *testing.T) {
	seed, dbPath := setupCLIWithDB(t)
	p := domain.InitializePosition()
	id, err := seed.db.SavePosition(&p)
	if err != nil {
		t.Fatal(err)
	}
	seed.db.Close() // one writer at a time: the commands below open it
	tiny := []string{"--games", "36", "--min-games", "36", "--truncation", "2", "--candidates", "2"}

	if err := (&CLI{}).runRollout([]string{"--store"}); err == nil {
		t.Error("--store without --db/--id accepted")
	}
	c := &CLI{db: NewDatabase()}
	var runErr error
	out := captureOut(t, c, func() {
		runErr = c.runRollout(append(tiny, "--db", dbPath, "--id", strconv.FormatInt(id, 10), "--store"))
	})
	if runErr != nil || !strings.Contains(out, "Stored on position") {
		t.Fatalf("rollout --store: %v\n%s", runErr, out)
	}
	c.db.Close()
	l := &CLI{db: NewDatabase()}
	out = captureOut(t, l, func() {
		runErr = l.runRollout([]string{"--db", dbPath, "--id", strconv.FormatInt(id, 10), "--list"})
	})
	l.db.Close()
	if runErr != nil || !strings.Contains(out, "Rollout 36 games") {
		t.Fatalf("rollout --list: %v\n%s", runErr, out)
	}

	a := &CLI{db: NewDatabase()}
	defer a.db.Close()
	out = captureOut(t, a, func() {
		runErr = a.runAnalyze([]string{"--db", dbPath, "--rollout", "fast,games=36,min-games=36,truncation=2,candidates=2", "--query", "s"})
	})
	if runErr != nil || !strings.Contains(out, "Nothing to do") {
		t.Fatalf("analyze --rollout over a rolled-out position: %v\n%s", runErr, out)
	}
	if err := (&CLI{db: NewDatabase()}).runAnalyze([]string{"--db", dbPath, "--rollout", "fast", "--stale"}); err == nil {
		t.Error("--rollout with --stale accepted")
	}
}

// A rollout whose write failed is printed, then fails the command: it is not
// reported as interrupted, and the status is non-zero.
func TestReportRollout_StoreFailureFailsTheCommand(t *testing.T) {
	res := &rollout.Result{Games: 36, Stop: rollout.StopMaxGames}
	boom := errors.New("disk full")

	cl1 := &CLI{}
	out := captureOut(t, cl1, func() {
		err := cl1.reportRollout(res, boom, true, 7, "text")
		if !errors.Is(err, boom) {
			t.Errorf("err %v, want the storage error", err)
		}
	})
	if strings.Contains(out, "Interrupted") || strings.Contains(out, "Stored on") {
		t.Errorf("a failed write was reported as: %q", out)
	}

	cl2 := &CLI{}
	out = captureOut(t, cl2, func() {
		if err := cl2.reportRollout(res, context.Canceled, true, 7, "text"); err != nil {
			t.Errorf("interrupted: %v", err)
		}
	})
	if !strings.Contains(out, "Interrupted: not stored.") {
		t.Errorf("interrupted output: %q", out)
	}
}
