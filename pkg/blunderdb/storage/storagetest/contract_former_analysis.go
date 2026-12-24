package storagetest

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/changeset"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/trash"
)

// formerPos is a double at 7 away, 5 away, one board per n.
func formerPos(n int) domain.Position {
	p := provenancePos(n)
	p.DecisionType, p.PlayerOnRoll, p.Dice = domain.CubeAction, domain.Black, [2]int{0, 0}
	p.Score, p.Cube = [2]int{7, 5}, domain.Cube{Owner: domain.None}
	return p
}

// formerAnalysis is what a release before 2.68.0 stored: a rollout under its
// bare code, XG Roller+ as "XG Roller", the double at the no-double equity, a
// gammonNet verdict without its cubeless equities.
func formerAnalysis() *domain.PositionAnalysis {
	entry := func(name, depth string, nd, double float64) domain.DoublingCubeAnalysis {
		return domain.DoublingCubeAnalysis{AnalysisEngine: name, AnalysisDepth: depth, PlayerWinChances: 66.65, PlayerGammonChances: 41.35,
			PlayerBackgammonChances: 1.87, OpponentWinChances: 33.35, OpponentGammonChances: 8.60, OpponentBackgammonChances: 0.55,
			CubelessNoDoubleEquity: nd, CubelessDoubleEquity: double, CubefulNoDoubleEquity: 0.9, CubefulDoubleTakeEquity: 1.1, CubefulDoublePassEquity: 1}
	}
	xg := entry("XG", "XG Roller", 0.680, 0.680)
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	return &domain.PositionAnalysis{AnalysisType: "DoublingCube", AnalysisEngineVersion: "XG", CreationDate: at, LastModifiedDate: at,
		DoublingCubeAnalysis: &xg,
		AllCubeAnalyses:      []domain.DoublingCubeAnalysis{xg, entry("gammonNet v1.9.0", "2-ply", 0, 0)},
		CheckerAnalysis:      &domain.CheckerAnalysis{Moves: []domain.CheckerMove{{Move: "8/5 6/5", AnalysisEngine: "XG", AnalysisDepth: "100", Equity: 0.1}}}}
}

// checkUpgraded fails unless a is formerAnalysis as the migrations leave it, or
// as it stood when upgraded is false.
func checkUpgraded(t *testing.T, what string, a *domain.PositionAnalysis, upgraded bool) {
	t.Helper()
	level, rollout, double, own := "XG Roller", "100", 0.680, 0.0
	if upgraded {
		level, rollout, double, own = "XG Roller+", "Rollout", 1.462, 1.462
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.0015 }
	d := a.DoublingCubeAnalysis
	if d.AnalysisDepth != level || !near(d.CubelessNoDoubleEquity, 0.680) || !near(d.CubelessDoubleEquity, double) {
		t.Errorf("%s: %s %v %v, want %s 0.680 %v", what, d.AnalysisDepth, d.CubelessNoDoubleEquity, d.CubelessDoubleEquity, level, double)
	}
	for _, d := range a.AllCubeAnalyses {
		if strings.HasPrefix(d.AnalysisEngine, "gammonNet") && !near(d.CubelessDoubleEquity, own) {
			t.Errorf("%s: gammonNet's double %v, want %v", what, d.CubelessDoubleEquity, own)
		}
	}
	if got := a.CheckerAnalysis.Moves[0].AnalysisDepth; got != rollout {
		t.Errorf("%s: play labelled %q, want %q", what, got, rollout)
	}
}

func saveFormer(t *testing.T, ctx context.Context, s storage.Storage, scope string, n int) int64 {
	t.Helper()
	p := formerPos(n)
	id, err := s.Positions().Save(ctx, scope, &p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Analyses().Save(ctx, scope, id, formerAnalysis()); err != nil {
		t.Fatal(err)
	}
	return id
}

func loadFormer(t *testing.T, ctx context.Context, s storage.Storage, scope string, id int64) *domain.PositionAnalysis {
	t.Helper()
	a, err := s.Analyses().Load(ctx, scope, id)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// unstamp removes every schema stamp of a JSON text: what an earlier release
// wrote.
func unstamp(t *testing.T, raw []byte) []byte {
	t.Helper()
	stamp := []byte(`"schemaVersion":"` + domain.DatabaseVersion + `"`)
	if !bytes.Contains(raw, stamp) {
		t.Fatalf("no schema stamp in %.200s", raw)
	}
	raw = bytes.ReplaceAll(raw, append([]byte(`,`), stamp...), nil)
	return bytes.ReplaceAll(raw, append(stamp, ','), nil)
}

// testTrashFormerAnalysis pins what a restore gives back of an analysis deleted
// before the library was upgraded: what the upgrade would have left in the row.
// One deleted since comes back as it was.
func testTrashFormerAnalysis(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ms := s.Matches()
	restore := func(entryID int64, former bool) {
		t.Helper()
		if former {
			e, err := s.Trash().Load(ctx, "", entryID)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Trash().Discard(ctx, "", entryID); err != nil {
				t.Fatal(err)
			}
			if entryID, err = s.Trash().Put(ctx, "", e.Kind, e.Label, unstamp(t, compact(t, e.Payload))); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := trash.Restore(ctx, s, "", entryID); err != nil {
			t.Fatal(err)
		}
	}
	for n, former := range []bool{true, false} {
		id := saveFormer(t, ctx, s, "", 700+n)
		entry, err := trash.Position(ctx, s, "", id)
		if err != nil {
			t.Fatal(err)
		}
		restore(entry, former)
		checkUpgraded(t, "position", loadFormer(t, ctx, s, "", id), former)

		posID := saveFormer(t, ctx, s, "", 710+n)
		matchID, err := ms.Save(ctx, "", &domain.Match{Player1Name: "A", Player2Name: "B", MatchLength: 7})
		if err != nil {
			t.Fatal(err)
		}
		gameID, err := ms.CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ms.CreateMove(ctx, "", &domain.Move{GameID: gameID, MoveNumber: 1, MoveType: "cube", PositionID: posID, Player: 1, CubeAction: "No Double"}); err != nil {
			t.Fatal(err)
		}
		if entry, err = trash.Match(ctx, s, "", matchID); err != nil {
			t.Fatal(err)
		}
		restore(entry, former)
		checkUpgraded(t, "match", loadFormer(t, ctx, s, "", posID), former)
	}
}

// compact drops the spaces a backend may set in a JSON column.
func compact(t *testing.T, raw []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// testJSONFormerAnalysis is testTrashFormerAnalysis for the NDJSON interchange.
func testJSONFormerAnalysis(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	id := saveFormer(t, ctx, s, "", 720)
	var stream bytes.Buffer
	if err := (ingest.JSONExporter{S: s}).Export(ctx, "", &stream, ingest.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, former := range []bool{false, true} {
		if err := s.Positions().Delete(ctx, "", id); err != nil {
			t.Fatal(err)
		}
		text := stream.Bytes()
		if former {
			text = unstamp(t, text)
		}
		if _, err := (ingest.JSONImporter{S: s}).Import(ctx, "", ingest.Source{Reader: bytes.NewReader(text)}, nil); err != nil {
			t.Fatal(err)
		}
		p := formerPos(720)
		var found bool
		var err error
		if id, found, err = s.Positions().Exists(ctx, "", storage.ZobristOf(&p)); err != nil || !found {
			t.Fatalf("position absent: %v", err)
		}
		checkUpgraded(t, "stream", loadFormer(t, ctx, s, "", id), former)
	}
}

// testFormerAnalysisKeepsItsErrors: a play evaluated by an earlier release keeps
// the error its source measured before rounding, though the upgrade renames the
// levels and ranks the plays again, whichever way it comes in and whether or
// not another engine's verdict joins it.
func testFormerAnalysisKeepsItsErrors(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	verdict := func(posID int64) {
		t.Helper()
		a := unevenAnalysis(gammonnet.EngineVersion, "2-ply", "2-ply", 0.12)
		if err := rollouts.SaveValuedAnalysis(ctx, s, "", posID, &a, 0); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what string, matchID, posID int64) {
		t.Helper()
		losses, err := s.Stats().MatchDecisionLosses(ctx, "", matchID)
		if err != nil || len(losses) != 1 || losses[0].ErrorMP == nil || *losses[0].ErrorMP != unevenError {
			t.Errorf("%s: the play costs %+v (%v), want %d mp", what, losses, err, unevenError)
		}
		depth := map[string]string{}
		for _, m := range engine.ReferenceCheckerMoves(loadFormer(t, ctx, s, "", posID)) {
			depth[m.Move] = m.AnalysisDepth
		}
		if depth["8/6 6/4"] != "Rollout" || depth[unevenPlayed] != "XG Roller+" {
			t.Errorf("%s: levels %v", what, depth)
		}
	}
	former := func() (matchID, posID int64) {
		t.Helper()
		matchID, posID = unevenMatch(t, s)
		if err := storage.SaveMergedAnalysis(ctx, s.Analyses(), "", posID, unevenAnalysis("XG", "100", "XG Roller", 0)); err != nil {
			t.Fatal(err)
		}
		return matchID, posID
	}
	drop := func(matchID int64) {
		t.Helper()
		if err := s.Matches().DeleteCascade(ctx, "", matchID); err != nil {
			t.Fatal(err)
		}
	}

	matchID, posID := former()
	entry, err := trash.Match(ctx, s, "", matchID)
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.Trash().Load(ctx, "", entry)
	if err != nil {
		t.Fatal(err)
	}
	if entry, err = s.Trash().Put(ctx, "", e.Kind, e.Label, unstamp(t, compact(t, e.Payload))); err != nil {
		t.Fatal(err)
	}
	restored, err := trash.Restore(ctx, s, "", entry)
	if err != nil {
		t.Fatal(err)
	}
	matchID = restored.ID
	posID = 0
	for mv, err := range s.Matches().MovesByMatch(ctx, "", matchID) {
		if err != nil {
			t.Fatal(err)
		}
		posID = mv.PositionID
	}
	check("restored", matchID, posID)
	verdict(posID)
	check("restored, then a verdict", matchID, posID)
	drop(matchID)

	matchID, posID = former()
	var stream bytes.Buffer
	if err := (ingest.JSONExporter{S: s}).Export(ctx, "", &stream, ingest.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	drop(matchID)
	matchID, posID = unevenMatch(t, s)
	if _, err := (ingest.JSONImporter{S: s}).Import(ctx, "", ingest.Source{Reader: bytes.NewReader(unstamp(t, stream.Bytes()))}, nil); err != nil {
		t.Fatal(err)
	}
	check("streamed", matchID, posID)
	verdict(posID)
	check("streamed, then a verdict", matchID, posID)
	drop(matchID)
}

// CheckChangeSetFormerAnalysis: a peer of an earlier release sends an analysis
// under its former names and equities. It comes in as the upgrade would have
// left it, the same change sent again is the one already held, and what goes on
// from here is not upgraded a second time.
func CheckChangeSetFormerAnalysis(t *testing.T, pair func(t *testing.T) *ChangeSetPair) {
	p := pair(t)
	p.t = t
	id := saveFormer(t, p.ca, p.a, p.sa, 730)
	set, err := changeset.Export(p.ca, p.a, p.sa, storage.Cursor{}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	sent := 0
	for i := range set.Records {
		if r := &set.Records[i]; r.Family == "position" && bytes.Contains(r.Payload, []byte(`"analysis"`)) {
			r.Payload = unstamp(t, r.Payload)
			sent++
		}
	}
	if sent != 1 {
		t.Fatalf("%d analyses sent", sent)
	}
	if _, err := changeset.Import(p.cb, p.b, p.sb, set); err != nil {
		t.Fatal(err)
	}
	onB := p.onB(id)
	checkUpgraded(t, "received", loadFormer(t, p.cb, p.b, p.sb, onB), true)
	if rep, err := changeset.Import(p.cb, p.b, p.sb, set); err != nil || rep.Applied != 0 {
		t.Errorf("sent again: %+v, %v; want nothing applied", rep, err)
	}

	// A right value is handed on as it is, whatever it looks like: under its
	// stamp nothing here is a fault.
	stamped := formerAnalysis()
	if err := p.a.Analyses().Save(p.ca, p.sa, id, stamped); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(time.Millisecond).Format(storage.ChangedAtLayout)
	if set, err = changeset.Export(p.ca, p.a, p.sa, storage.Cursor{}, 1000); err != nil {
		t.Fatal(err)
	}
	for i := range set.Records {
		set.Records[i].ChangedAt = now
	}
	if _, err := changeset.Import(p.cb, p.b, p.sb, set); err != nil {
		t.Fatal(err)
	}
	checkUpgraded(t, "stamped", loadFormer(t, p.cb, p.b, p.sb, onB), false)
	if rep, err := changeset.Import(p.cb, p.b, p.sb, set); err != nil || rep.Applied != 0 {
		t.Errorf("stamped, sent again: %+v, %v; want nothing applied", rep, err)
	}
}
