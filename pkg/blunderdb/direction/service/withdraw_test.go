package service_test

import (
	"context"
	"errors"
	"testing"

	tournoi "github.com/kevung/nicomaque"

	"github.com/kevung/blunderdb/pkg/blunderdb/direction"
	"github.com/kevung/blunderdb/pkg/blunderdb/direction/service"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// semifinalsPlayed: a knock-out of four whose two semi-finals are played and whose final is
// running. It returns the first semi-final and the final.
func semifinalsPlayed(t *testing.T) (context.Context, storage.Storage, *service.Service, int64, *tournoi.Match, *tournoi.Match) {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := service.New(st, "", nil)
	tid, err := st.Tournaments().Create(ctx, "", "Open", "2026-09-12", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateDirection(ctx, tid, `{"name":"Open","tables":{"count":4},"phases":[{"kind":"bracket","length":5}]}`, 7); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnterParticipants(ctx, tid, `[{"id":"aa","name":"A"},{"id":"bb","name":"B"},{"id":"cc","name":"C"},{"id":"dd","name":"D"}]`); err != nil {
		t.Fatal(err)
	}
	launch := func() *service.DirectionView {
		var v *service.DirectionView
		for range 4 {
			if v, err = svc.ConfirmAllProposals(ctx, tid); err != nil {
				t.Fatal(err)
			}
			if len(v.Running) > 0 {
				return v
			}
		}
		t.Fatalf("nothing launched: %+v", v.Proposals)
		return nil
	}
	v := launch()
	if len(v.Running) != 2 {
		t.Fatalf("%d semi-finals running", len(v.Running))
	}
	semi := v.Running[0]
	for _, m := range v.Running {
		if _, err := svc.EnterResult(ctx, tid, string(m.ID), string(m.A), 5, 0, ""); err != nil {
			t.Fatal(err)
		}
	}
	v = launch()
	if len(v.Running) != 1 {
		t.Fatalf("%d finals running", len(v.Running))
	}
	return ctx, st, svc, tid, semi, v.Running[0]
}

// proposesCancelling says whether the first proposal is the cancellation of the match id.
func proposesCancelling(v *service.DirectionView, id tournoi.MatchID) bool {
	return len(v.Proposals) > 0 && v.Proposals[0].Kind == tournoi.ActCancelMatch && v.Proposals[0].Match == id
}

// TestPreviewWritesNothing: a preview of a correction, or of a withdrawal, shows the repair the
// decision would call for — the final played from the semi-final is to be cancelled — and leaves
// the log and the version as they were.
func TestPreviewWritesNothing(t *testing.T) {
	ctx, st, svc, tid, semi, final := semifinalsPlayed(t)
	before, _ := st.Directions().LoadEvents(ctx, "", tid)
	version, err := svc.DirectionVersion(ctx, tid)
	if err != nil {
		t.Fatal(err)
	}
	vctx := service.ExpectVersion(ctx, version)
	v, err := svc.PreviewCorrection(vctx, tid, string(semi.ID), string(semi.B), 0, 5, "")
	if err != nil {
		t.Fatal(err)
	}
	if !proposesCancelling(v, final.ID) {
		t.Errorf("preview of the correction does not propose cancelling the final: %+v", v.Proposals)
	}
	if got := service.ResultVersion(vctx); got != "" {
		t.Errorf("preview hands back version %q, want none", got)
	}
	// The semi-final's winner plays the final: the preview says the withdrawal is refused.
	if _, err := svc.PreviewWithdrawal(ctx, tid, string(semi.ID)); direction.ReasonOf(err) != direction.ReasonPlayerBusy {
		t.Errorf("preview of the withdrawal while the final runs: %v, want player_busy", err)
	}
	after, _ := st.Directions().LoadEvents(ctx, "", tid)
	now, _ := svc.DirectionVersion(ctx, tid)
	if len(after) != len(before) || now != version {
		t.Errorf("a preview wrote: %d → %d events, version %q → %q", len(before), len(after), version, now)
	}
	if _, err := svc.PreviewWithdrawal(ctx, tid, string(final.ID)); !errors.Is(err, direction.ErrRefused) {
		t.Errorf("preview of withdrawing a running match: %v, want a refusal", err)
	}
}

// TestWithdrawResult: the withdrawal is one more event, the match runs again, and the final
// played from its result is flagged and proposed for cancellation. A second withdrawal, or one
// decided on an old version, is refused.
func TestWithdrawResult(t *testing.T) {
	ctx, st, svc, tid, semi, final := semifinalsPlayed(t)
	if _, err := svc.EnterResult(ctx, tid, string(final.ID), string(final.A), 5, 0, ""); err != nil {
		t.Fatal(err)
	}
	p, err := svc.PreviewWithdrawal(ctx, tid, string(semi.ID))
	if err != nil || !proposesCancelling(p, final.ID) {
		t.Fatalf("preview of the withdrawal: %v, proposals %+v", err, p)
	}
	version, err := svc.DirectionVersion(ctx, tid)
	if err != nil {
		t.Fatal(err)
	}
	v, err := svc.WithdrawResult(service.ExpectVersion(ctx, version), tid, string(semi.ID))
	if err != nil {
		t.Fatal(err)
	}
	events, _ := st.Directions().LoadEvents(ctx, "", tid)
	if last := events[len(events)-1]; last.Kind != string(tournoi.EvResultWithdrawn) {
		t.Errorf("last event %q, want result_withdrawn", last.Kind)
	}
	running := map[tournoi.MatchID]bool{}
	for _, m := range v.Running {
		running[m.ID] = true
	}
	if !running[semi.ID] || running[final.ID] {
		t.Errorf("running after withdrawal: %v", running)
	}
	if !proposesCancelling(v, final.ID) {
		t.Errorf("the final is not proposed for cancellation: %+v", v.Proposals)
	}
	warned := false
	for _, w := range v.Warnings {
		warned = warned || (w.Code == tournoi.WarnBracketSourceUnplayed && w.Match == final.ID)
	}
	if !warned {
		t.Errorf("no warning on the final: %+v", v.Warnings)
	}
	if _, err := svc.WithdrawResult(service.ExpectVersion(ctx, version), tid, string(semi.ID)); !errors.Is(err, service.ErrStale) {
		t.Errorf("withdrawal on an old version: %v, want ErrStale", err)
	}
	if _, err := svc.WithdrawResult(ctx, tid, string(semi.ID)); !errors.Is(err, direction.ErrRefused) {
		t.Errorf("second withdrawal: %v, want a refusal", err)
	}
	if d, err := svc.LastDecision(ctx, tid); err != nil || (d != nil && d.MatchID == string(semi.ID)) {
		t.Errorf("last decision points at the withdrawn result: %+v, %v", d, err)
	}
}

// TestWithdrawResultRefusals: a result whose winner already plays on, or one of a closed
// tournament, is not taken back; each refusal states a reason a client can act on.
func TestWithdrawResultRefusals(t *testing.T) {
	ctx, _, svc, tid, semi, final := semifinalsPlayed(t)
	if _, err := svc.WithdrawResult(ctx, tid, string(semi.ID)); direction.ReasonOf(err) != direction.ReasonPlayerBusy {
		t.Errorf("withdrawal while the final runs: %v, want player_busy", err)
	}
	if _, err := svc.EnterResult(ctx, tid, string(final.ID), string(final.A), 5, 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CloseDirection(ctx, tid); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.WithdrawResult(ctx, tid, string(final.ID)); direction.ReasonOf(err) != direction.ReasonTournamentClosed {
		t.Errorf("withdrawal in a closed tournament: %v, want tournament_closed", err)
	}
}
