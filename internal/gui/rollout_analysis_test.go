package gui

import (
	"slices"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// A rollout asked for from the analyses is counted beforehand, run, opened and
// run again as they are, and lands among the rollouts of its position.
func TestAnalysisThatRollsOut(t *testing.T) {
	path := t.TempDir() + "/lib.db"
	db := database.NewDatabase()
	if err := db.SetupDatabase(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var ids []int64
	for _, x := range []string{"XGID=-AA-------------------aa--:0:0:1:21:0:0:0:0:10", "XGID=-AAA------------------aa--:0:0:1:21:0:0:0:0:10"} {
		pos, err := domain.DecodeXGID(x)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := db.SaveIndividualPosition(&pos)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, saved.ID)
	}
	a := NewApp(db)
	a.interrupted.dir = t.TempDir()
	req := AnalysisRequest{Scope: batch.Scope{Positions: ids[:1], Cover: batch.Other}, Rollout: "fast"}
	run := func(req AnalysisRequest, want []int64) int64 {
		t.Helper()
		announced, err := a.AnalysisScopeIDs(req)
		if err != nil || !slices.Equal(announced, want) {
			t.Fatalf("announced %v, %v; want %v", announced, err, want)
		}
		id, err := a.StartAnalysis(req)
		if err != nil {
			t.Fatal(err)
		}
		info, detail := ended(t, a, id)
		if info.State != jobs.Done || info.Kind != jobs.RolloutBatch || detail.Rollout != "fast" || detail.Engine != "Grebe" || detail.Evaluated != len(want) {
			t.Fatalf("%+v %+v", info, detail)
		}
		done, err := a.AnalysisIDs(id, string(batch.PartEvaluated))
		if err != nil || !slices.Equal(done, want) {
			t.Fatalf("opens %v, %v; want %v", done, err, want)
		}
		return id
	}
	run(req, ids[:1])
	req.Scope = batch.Scope{}
	all := run(req, ids[1:])
	for _, id := range ids {
		if got, err := db.LoadRollouts(id); err != nil || len(got) != 1 {
			t.Errorf("position %d: %d rollouts, %v", id, len(got), err)
		}
	}
	again, err := a.RestartAnalysis(all)
	if err != nil {
		t.Fatal(err)
	}
	unlisted(t, a, again)
	if _, detail := ended(t, a, all); !detail.CaughtUp || detail.Rollout != "fast" {
		t.Errorf("run again with nothing left: %+v", detail)
	}
	req.Rollout = "endless"
	if _, err := a.StartAnalysis(req); err == nil {
		t.Error("an unknown rollout is taken")
	}
}

// Cut short by a closing, a rollout is offered again as the rollout it was.
func TestInterruptedRolloutResumes(t *testing.T) {
	a, some := analysedApp(t)
	a.interrupted.dir = t.TempDir()
	started := make(chan struct{})
	spec, err := AnalysisRequest{Scope: batch.Scope{Positions: some}, Rollout: "standard"}.spec()
	if err != nil {
		t.Fatal(err)
	}
	spec.work = analyzeSome(started, spec.scope)
	if _, err := a.launch(spec); err != nil {
		t.Fatal(err)
	}
	<-started
	a.stopGroupJobs(0, 10*time.Second)
	list := interruptedOf(t, a)
	if len(list) != 1 || list[0].Detail.Rollout != "standard" {
		t.Fatalf("%+v", list)
	}
	e, _ := a.interrupted.take(list[0].ID)
	if back, err := e.spec(); err != nil || back.rollout != "standard" || back.kind != jobs.RolloutBatch || e.Format != rolloutFormat {
		t.Errorf("%+v, %v", back, err)
	}
}
