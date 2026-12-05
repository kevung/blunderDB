package database

import "testing"

// TestDirectionPreviewCorrection_WritesNothing: the preview shows the repair the correction
// would bring, the correction then brings exactly that, and the preview itself leaves no trace.
func TestDirectionPreviewCorrection_WritesNothing(t *testing.T) {
	d := newTestDB(t)
	tID := bracketDirection(t, d, 8)
	playOneRound(t, d, tID)
	playOneRound(t, d, tID)
	finished, err := d.FinishedMatches(tID, 40)
	if err != nil {
		t.Fatal(err)
	}
	m := finished[len(finished)-1]
	before, err := d.GetDirection(tID)
	if err != nil {
		t.Fatal(err)
	}
	other := loserOf(t, d, tID, m)
	preview, err := d.PreviewCorrection(tID, m.MatchID, other, 0, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(repairProposals(preview)) == 0 {
		t.Fatal("the preview proposes no repair for a quarter-final already followed by a semi")
	}
	if got := eventCount(t, d, tID); got != before.EventCount {
		t.Fatalf("the preview wrote: %d events, was %d", got, before.EventCount)
	}
	if preview.EventCount != before.EventCount+1 {
		t.Errorf("the preview's view counts %d events; want %d", preview.EventCount, before.EventCount+1)
	}
	if _, err := d.PreviewCorrection(tID, "nope", other, 0, 0, ""); err == nil {
		t.Error("a preview of an impossible correction is accepted")
	}
	after, err := d.CorrectResult(tID, m.MatchID, other, 0, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(repairProposals(after)) != len(repairProposals(preview)) {
		t.Errorf("the correction proposes %v; the preview showed %v", repairProposals(after), repairProposals(preview))
	}
}

// TestDirectionWithdrawResult: a result withdrawn sends the match back to running, through one
// more event; it is refused on a match with nothing to withdraw, and once a later match may
// have read the result.
func TestDirectionWithdrawResult(t *testing.T) {
	d := newTestDB(t)
	tID := bracketDirection(t, d, 8)
	playOneRound(t, d, tID)
	m := firstFinished(t, d, tID)
	n := eventCount(t, d, tID)
	v, err := d.WithdrawResult(tID, m)
	if err != nil {
		t.Fatal(err)
	}
	running := false
	for _, r := range v.Running {
		running = running || string(r.ID) == m
	}
	if !running || v.EventCount != n+1 {
		t.Fatalf("after the withdrawal: running=%v, %d events (was %d)", running, v.EventCount, n)
	}
	if _, err := d.WithdrawResult(tID, m); err == nil {
		t.Error("a second withdrawal is accepted")
	}
	if got := eventCount(t, d, tID); got != n+1 {
		t.Errorf("a refused withdrawal wrote: %d events, want %d", got, n+1)
	}

	// Once the semi-finals are played, a quarter-final's result has been read.
	d2 := newTestDB(t)
	t2 := bracketDirection(t, d2, 8)
	playOneRound(t, d2, t2)
	playOneRound(t, d2, t2)
	finished, err := d2.FinishedMatches(t2, 40)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d2.WithdrawResult(t2, finished[len(finished)-1].MatchID); err == nil {
		t.Error("withdrawing a quarter-final followed by its semi-final is accepted")
	}
}

func firstFinished(t *testing.T, d *Database, tID int64) string {
	t.Helper()
	finished, err := d.FinishedMatches(tID, 1)
	if err != nil || len(finished) == 0 {
		t.Fatalf("no finished match: %v", err)
	}
	return finished[0].MatchID
}
