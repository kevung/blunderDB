package storagetest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/changeset"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/former"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/rollouts"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/trash"
)

// formerPos is a double at 7 away, 5 away; n, from 700 to 741 and of last digit
// 0 or 1, names its board.
func formerPos(n int) domain.Position {
	p := domain.InitializePosition()
	from := &p.Board.Points[6]
	to := &p.Board.Points[[]int{2, 3, 4, 5, 7, 9, 10, 11, 14, 15}[n/10%10*2+n%10]]
	from.Checkers--
	to.Checkers, to.Color = 1, from.Color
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
	found := false
	for _, version := range []string{domain.DatabaseVersion, former.Unknown} {
		stamp := []byte(`"schemaVersion":"` + version + `"`)
		found = found || bytes.Contains(raw, stamp)
		raw = bytes.ReplaceAll(raw, append([]byte(`,`), stamp...), nil)
		raw = bytes.ReplaceAll(raw, append(stamp, ','), nil)
	}
	if !found {
		t.Fatalf("no schema stamp in %.200s", raw)
	}
	return raw
}

// testTrashFormerAnalysis pins what a restore gives back of an analysis deleted
// before the library was upgraded: what the upgrade would have left in the row.
// One deleted since comes back as it was.
func testTrashFormerAnalysis(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ms := s.Matches()
	restore := func(entryID int64, earlier bool) {
		t.Helper()
		if earlier {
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
	for n, earlier := range []bool{true, false} {
		id := saveFormer(t, ctx, s, "", 700+n)
		entry, err := trash.Position(ctx, s, "", id)
		if err != nil {
			t.Fatal(err)
		}
		restore(entry, earlier)
		checkUpgraded(t, "position", loadFormer(t, ctx, s, "", id), earlier)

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
		restore(entry, earlier)
		checkUpgraded(t, "match", loadFormer(t, ctx, s, "", posID), earlier)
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
	for _, earlier := range []bool{false, true} {
		if err := s.Positions().Delete(ctx, "", id); err != nil {
			t.Fatal(err)
		}
		text := stream.Bytes()
		if earlier {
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
		checkUpgraded(t, "stream", loadFormer(t, ctx, s, "", id), earlier)
	}

	// Once a release writes right values, an old binary may hand one on without
	// a stamp: XG Roller read from its file, and a double worth twice.
	late := afterRightRelease(t)
	p := formerPos(721)
	bundle, err := json.Marshal(map[string]any{"position": &p, "analysis": lateAnalysis(late, "XG Roller", 1.360)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (ingest.JSONImporter{S: s}).Import(ctx, "", ingest.Source{Reader: bytes.NewReader(bundle)}, nil); err != nil {
		t.Fatal(err)
	}
	if id, _, err = s.Positions().Exists(ctx, "", storage.ZobristOf(&p)); err != nil {
		t.Fatal(err)
	}
	checkCube(t, "relayed stream", loadFormer(t, ctx, s, "", id), "XG Roller", 1.360)
	stream.Reset()
	if err := (ingest.JSONExporter{S: s}).Export(ctx, "", &stream, ingest.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(stream.Bytes(), []byte(`"schemaVersion":"`+former.Unknown+`"`)) {
		t.Error("what no one can tell is streamed on as right")
	}
}

// afterRightRelease sets the first right release in the past, and gives a date
// after it.
func afterRightRelease(t *testing.T) time.Time {
	t.Helper()
	was := former.RightSince
	t.Cleanup(func() { former.RightSince = was })
	former.RightSince = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	return former.RightSince.AddDate(0, 1, 0)
}

// lateAnalysis is an XG analysis at written at, whose level and double are
// either right or what an earlier release still writes: nothing in it tells.
func lateAnalysis(at time.Time, level string, double float64) *domain.PositionAnalysis {
	a := formerAnalysis()
	a.CreationDate, a.LastModifiedDate, a.AllCubeAnalyses = at, at, nil
	a.DoublingCubeAnalysis.AnalysisDepth, a.DoublingCubeAnalysis.CubelessDoubleEquity = level, double
	a.CheckerAnalysis.Moves[0].AnalysisDepth = level
	return a
}

func checkCube(t *testing.T, what string, a *domain.PositionAnalysis, level string, double float64) {
	t.Helper()
	d, play := a.DoublingCubeAnalysis, a.CheckerAnalysis.Moves[0].AnalysisDepth
	if d.AnalysisDepth != level || play != level || math.Abs(d.CubelessDoubleEquity-double) > 0.0015 {
		t.Errorf("%s: %s, play %s, double %v; want %s %v", what, d.AnalysisDepth, play, d.CubelessDoubleEquity, level, double)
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
	stored := func() int64 {
		t.Helper()
		matchID, posID := unevenMatch(t, s)
		if err := storage.SaveMergedAnalysis(ctx, s.Analyses(), "", posID, unevenAnalysis("XG", "100", "XG Roller", 0)); err != nil {
			t.Fatal(err)
		}
		return matchID
	}
	drop := func(matchID int64) {
		t.Helper()
		if err := s.Matches().DeleteCascade(ctx, "", matchID); err != nil {
			t.Fatal(err)
		}
	}

	matchID := stored()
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
	var posID int64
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

	matchID = stored()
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

	// What a current library holds is handed on as it is, whatever it looks like.
	other := saveFormer(t, p.ca, p.a, p.sa, 731)
	if set, err = changeset.Export(p.ca, p.a, p.sa, set.Cursor, 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := changeset.Import(p.cb, p.b, p.sb, set); err != nil {
		t.Fatal(err)
	}
	checkUpgraded(t, "stamped", loadFormer(t, p.cb, p.b, p.sb, p.onB(other)), false)
	if rep, err := changeset.Import(p.cb, p.b, p.sb, set); err != nil || rep.Applied != 0 {
		t.Errorf("stamped, sent again: %+v, %v; want nothing applied", rep, err)
	}
	scenarioRightValuesStay(p)
	scenarioTwoLevelsStay(p)
	scenarioOldPeerThroughANewOne(p)
}

// rightFromFile is what a current import reads of an XG file: an XG Roller, a
// double XG priced by itself, a play costing what its unrounded equities make.
func rightFromFile(at time.Time) *domain.PositionAnalysis {
	a := lateAnalysis(at, "XG Roller", 1.431)
	loss := 0.065
	a.CheckerAnalysis.Moves = []domain.CheckerMove{
		{Move: "8/5 6/5", AnalysisEngine: "XG", AnalysisDepth: "XG Roller", Equity: 0.500, PlayerWinChance: 60},
		{Move: "24/20", AnalysisEngine: "XG", AnalysisDepth: "XG Roller", Equity: 0.436, EquityError: &loss, PlayerWinChance: 58, Index: 1},
	}
	return a
}

// fromOldFile is the same file read by an earlier release.
func fromOldFile(at time.Time) *domain.PositionAnalysis {
	a := rightFromFile(at)
	loss := 0.064
	a.DoublingCubeAnalysis.AnalysisDepth, a.DoublingCubeAnalysis.CubelessDoubleEquity = "Book", 0.680
	for i := range a.CheckerAnalysis.Moves {
		a.CheckerAnalysis.Moves[i].AnalysisDepth = "Book"
	}
	a.CheckerAnalysis.Moves[1].EquityError = &loss
	return a
}

// scenarioRightValuesStay: b holds an evaluation read right from its file. The
// same one, as an earlier release wrote it, reaches b straight and through a,
// before the first right release and after: b loses nothing, a and b end alike,
// and a second pass applies nothing.
func scenarioRightValuesStay(p *csPair) {
	t := p.t
	t.Helper()
	was := former.RightSince
	defer func() { former.RightSince = was }()
	written := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	for i, tc := range []struct {
		name  string
		since time.Time
		sent  *domain.PositionAnalysis
	}{
		{"before any right release", time.Time{}, fromOldFile(written)},
		{"written after it", written.AddDate(0, -1, 0), fromOldFile(written)},
		{"written before it", written.AddDate(0, 1, 0), fromOldFile(written)},
		{"sent back as it is", time.Time{}, rightFromFile(written)},
	} {
		former.RightSince = tc.since
		n := []int{700, 701, 710, 711}[i]
		pos := formerPos(n)
		onB, err := p.b.Positions().Save(p.cb, p.sb, &pos)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.b.Analyses().Save(p.cb, p.sb, onB, rightFromFile(written)); err != nil {
			t.Fatal(err)
		}
		uuid, err := p.b.(storage.ObjectUUIDProvider).ObjectUUIDs().ObjectUUID(p.cb, p.sb, "position", onB)
		if err != nil {
			t.Fatal(err)
		}
		record := func() changeset.Set {
			tick()
			pos := formerPos(n)
			payload, err := json.Marshal(map[string]any{"position": &pos, "analysis": tc.sent})
			if err != nil {
				t.Fatal(err)
			}
			return changeset.Set{Records: []changeset.Record{{Payload: payload, Change: storage.Change{Family: "position", UUID: uuid,
				Op: storage.ChangeUpdate, ChangedAt: time.Now().UTC().Format(storage.ChangedAtLayout)}}}}
		}
		right := func(what string, s storage.Storage, ctx context.Context, scope string) {
			t.Helper()
			pos := formerPos(n)
			id, found, err := s.Positions().Exists(ctx, scope, storage.ZobristOf(&pos))
			if err != nil || !found {
				t.Fatalf("%s, %s: not there: %v", tc.name, what, err)
			}
			a := loadFormer(t, ctx, s, scope, id)
			checkCube(t, tc.name+", "+what, a, "XG Roller", 1.431)
			if m := a.CheckerAnalysis.Moves[1]; m.AnalysisDepth != "XG Roller" || m.EquityError == nil || math.Abs(*m.EquityError-0.065) > 1e-9 {
				t.Errorf("%s, %s: second play %+v", tc.name, what, m)
			}
		}
		apply := func(s storage.Storage, ctx context.Context, scope string, set changeset.Set) changeset.Report {
			t.Helper()
			rep, err := changeset.Import(ctx, s, scope, set)
			if err != nil {
				t.Fatal(err)
			}
			return rep
		}
		export := func(s storage.Storage, ctx context.Context, scope string) changeset.Set {
			t.Helper()
			set, err := changeset.Export(ctx, s, scope, storage.Cursor{}, 1000)
			if err != nil {
				t.Fatal(err)
			}
			return set
		}
		set := record()
		apply(p.b, p.cb, p.sb, set)
		right("straight", p.b, p.cb, p.sb)
		if rep := apply(p.b, p.cb, p.sb, set); rep.Applied != 0 {
			t.Errorf("%s: sent again, %d applied", tc.name, rep.Applied)
		}
		if tc.name == "sent back as it is" {
			// Nothing tells a third library that this one was read right.
			continue
		}

		apply(p.a, p.ca, p.sa, record())
		apply(p.b, p.cb, p.sb, export(p.a, p.ca, p.sa))
		right("through a new one", p.b, p.cb, p.sb)
		apply(p.a, p.ca, p.sa, export(p.b, p.cb, p.sb))
		right("back on it", p.a, p.ca, p.sa)
		if toB, toA := apply(p.b, p.cb, p.sb, export(p.a, p.ca, p.sa)), apply(p.a, p.ca, p.sa, export(p.b, p.cb, p.sb)); toB.Applied+toA.Applied != 0 {
			t.Errorf("%s: a second pass applied %d and %d", tc.name, toB.Applied, toA.Applied)
		}
	}
}

// scenarioTwoLevelsStay: XG evaluated a position at two levels, which agree on a
// trivial play and on the cube. Two libraries up to date send it back and forth,
// a flag raised on either side between: every source and cube stays on both.
func scenarioTwoLevelsStay(p *csPair) {
	t := p.t
	t.Helper()
	at := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	a := lateAnalysis(at, "XG Roller+", 1.431)
	loss, more := 0.085, 0.106
	source := func(level string, equity float64, loss *float64) domain.CheckerSourceAnalysis {
		return domain.CheckerSourceAnalysis{AnalysisEngine: "XG", AnalysisDepth: level, Moves: []domain.CheckerMove{
			{Move: "8/5 6/5", AnalysisEngine: "XG", AnalysisDepth: level, Equity: 1, PlayerWinChance: 100},
			{Move: "24/20", AnalysisEngine: "XG", AnalysisDepth: level, Equity: equity, EquityError: loss, PlayerWinChance: 95, Index: 1}}}
	}
	a.AllCheckerAnalyses = []domain.CheckerSourceAnalysis{source("XG Roller+", 0.915, &loss), source("XG Roller", 0.894, &more)}
	a.CheckerAnalysis.Moves = source("XG Roller+", 0.915, &loss).Moves
	other := *a.DoublingCubeAnalysis
	other.AnalysisDepth = "XG Roller"
	a.AllCubeAnalyses = []domain.DoublingCubeAnalysis{*a.DoublingCubeAnalysis, other}
	pos := formerPos(720)
	id, err := p.a.Positions().Save(p.ca, p.sa, &pos)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.a.Analyses().Save(p.ca, p.sa, id, a); err != nil {
		t.Fatal(err)
	}
	want := evaluations(loadFormer(t, p.ca, p.a, p.sa, id))
	check := func(what string) {
		t.Helper()
		onB := p.onB(id)
		for side, got := range map[string]string{"a": evaluations(loadFormer(t, p.ca, p.a, p.sa, id)), "b": evaluations(loadFormer(t, p.cb, p.b, p.sb, onB))} {
			if got != want {
				t.Errorf("%s, on %s:\n%swant\n%s", what, side, got, want)
			}
		}
	}
	handOn := func(from, to storage.Storage, cf, ct context.Context, sf, st string) {
		t.Helper()
		set, err := changeset.Export(cf, from, sf, storage.Cursor{}, 1000)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := changeset.Import(ct, to, st, set); err != nil {
			t.Fatal(err)
		}
	}
	round := func() {
		t.Helper()
		handOn(p.a, p.b, p.ca, p.cb, p.sa, p.sb)
		handOn(p.b, p.a, p.cb, p.ca, p.sb, p.sa)
	}
	round()
	check("sent")
	for _, raise := range []func() error{
		func() error { pos := formerPos(720); _, err := p.b.Positions().RaiseFlag(p.cb, p.sb, &pos); return err },
		func() error { return p.a.Positions().SetIndividuallyImported(p.ca, p.sa, id, true) },
	} {
		tick()
		if err := raise(); err != nil {
			t.Fatal(err)
		}
		round()
		check("sent again with an edit")
	}
}

// evaluations lists the figures of every source and cube of a.
func evaluations(a *domain.PositionAnalysis) string {
	var out strings.Builder
	for _, s := range a.AllCheckerAnalyses {
		fmt.Fprintf(&out, "%s:", s.AnalysisDepth)
		for _, m := range s.Moves {
			fmt.Fprintf(&out, " %s %s %.3f", m.AnalysisDepth, m.Move, m.Equity)
		}
		out.WriteByte('\n')
	}
	for _, d := range a.AllCubeAnalyses {
		fmt.Fprintf(&out, "cube %s %.3f %.3f\n", d.AnalysisDepth, d.CubefulNoDoubleEquity, d.CubelessDoubleEquity)
	}
	return out.String()
}

// scenarioOldPeerThroughANewOne: a peer still at an earlier release writes wrong
// values after the first right one is out, and sends them to a, which cannot
// tell and hands them on to b, migrated, which holds the same evaluation right.
// b keeps its values, and a takes them.
func scenarioOldPeerThroughANewOne(p *csPair) {
	t := p.t
	t.Helper()
	late := afterRightRelease(t)
	pos := formerPos(740)
	onB, err := p.b.Positions().Save(p.cb, p.sb, &pos)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.b.Analyses().Save(p.cb, p.sb, onB, lateAnalysis(late, "XG Roller+", 1.462)); err != nil {
		t.Fatal(err)
	}
	tick()
	pos = formerPos(740)
	payload, err := json.Marshal(map[string]any{"position": &pos, "analysis": lateAnalysis(late, "XG Roller", 1.360)})
	if err != nil {
		t.Fatal(err)
	}
	record := changeset.Record{Payload: payload, Change: storage.Change{Family: "position", UUID: "ffffffff-ffff-7fff-bfff-ffffffffff40", Op: storage.ChangeCreate,
		ChangedAt: time.Now().UTC().Format(storage.ChangedAtLayout)}}
	if _, err := changeset.Import(p.ca, p.a, p.sa, changeset.Set{Records: []changeset.Record{record}}); err != nil {
		t.Fatal(err)
	}
	onA, found, err := p.a.Positions().Exists(p.ca, p.sa, storage.ZobristOf(&pos))
	if err != nil || !found {
		t.Fatalf("not received: %v", err)
	}
	checkCube(t, "from the old peer", loadFormer(t, p.ca, p.a, p.sa, onA), "XG Roller", 1.360)

	handOn := func(from, to storage.Storage, cf, ct context.Context, sf, st string) {
		t.Helper()
		set, err := changeset.Export(cf, from, sf, storage.Cursor{}, 1000)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := changeset.Import(ct, to, st, set); err != nil {
			t.Fatal(err)
		}
	}
	set, err := changeset.Export(p.ca, p.a, p.sa, storage.Cursor{}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range set.Records {
		if r.UUID == record.UUID && !bytes.Contains(r.Payload, []byte(`"schemaVersion":"`+former.Unknown+`"`)) {
			t.Errorf("handed on as right: %s", r.Payload)
		}
	}
	handOn(p.a, p.b, p.ca, p.cb, p.sa, p.sb)
	checkCube(t, "through the new one", loadFormer(t, p.cb, p.b, p.sb, onB), "XG Roller+", 1.462)

	// The two now hold one change under two contents: the right one stays.
	handOn(p.b, p.a, p.cb, p.ca, p.sb, p.sa)
	checkCube(t, "the tie, on the new one", loadFormer(t, p.ca, p.a, p.sa, onA), "XG Roller+", 1.462)

	// The old peer writes it again, later than anything held.
	if record.UUID, err = p.b.(storage.ObjectUUIDProvider).ObjectUUIDs().ObjectUUID(p.cb, p.sb, "position", onB); err != nil {
		t.Fatal(err)
	}
	tick()
	record.Op, record.ChangedAt = storage.ChangeUpdate, time.Now().UTC().Format(storage.ChangedAtLayout)
	if _, err := changeset.Import(p.cb, p.b, p.sb, changeset.Set{Records: []changeset.Record{record}}); err != nil {
		t.Fatal(err)
	}
	checkCube(t, "straight from the old one", loadFormer(t, p.cb, p.b, p.sb, onB), "XG Roller+", 1.462)

	handOn(p.b, p.a, p.cb, p.ca, p.sb, p.sa)
	checkCube(t, "back to the new one", loadFormer(t, p.ca, p.a, p.sa, onA), "XG Roller+", 1.462)
}
