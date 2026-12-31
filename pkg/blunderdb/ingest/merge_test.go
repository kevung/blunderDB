package ingest

import (
	"reflect"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// The merge/dedup/sort logic is unexported, so it is tested here. Position-level
// Zobrist dedup is covered in pkg/blunderdb/domain/position_match_test.go and
// pkg/blunderdb/engine/zobrist_test.go.

// --- mergeCheckerMoves -------------------------------------------------------

func TestMergeCheckerMovesSortsByEquityDescending(t *testing.T) {
	incoming := []domain.CheckerMove{
		{Move: "13/7", Equity: -0.100, AnalysisDepth: "2-ply"},
		{Move: "24/18 13/7", Equity: 0.050, AnalysisDepth: "2-ply"},
		{Move: "6/1 6/1", Equity: -0.300, AnalysisDepth: "2-ply"},
	}
	got := mergeCheckerMoves(nil, incoming)

	wantOrder := []string{"24/18 13/7", "13/7", "6/1 6/1"}
	if len(got) != len(wantOrder) {
		t.Fatalf("got %d moves, want %d", len(got), len(wantOrder))
	}
	for i, move := range wantOrder {
		if got[i].Move != move {
			t.Errorf("position %d: move = %q, want %q (full order: %v)", i, got[i].Move, move, moveNames(got))
		}
		if got[i].Index != i {
			t.Errorf("move %q: Index = %d, want %d", got[i].Move, got[i].Index, i)
		}
	}
	if got[0].EquityError != nil {
		t.Errorf("best move should have a nil EquityError, got %v", *got[0].EquityError)
	}
	for i := 1; i < len(got); i++ {
		if got[i].EquityError == nil {
			t.Fatalf("move %q: EquityError is nil, want a computed diff", got[i].Move)
		}
		wantDiff := got[0].Equity - got[i].Equity
		if *got[i].EquityError != wantDiff {
			t.Errorf("move %q: EquityError = %v, want %v", got[i].Move, *got[i].EquityError, wantDiff)
		}
	}
}

func TestMergeCheckerMovesDedupsByMoveString(t *testing.T) {
	existing := []domain.CheckerMove{
		{Move: "13/7", Equity: -0.050, AnalysisDepth: "0-ply", AnalysisEngine: "gnubg"},
	}
	incoming := []domain.CheckerMove{
		// Same move string, deeper analysis: should replace the existing entry.
		{Move: "13/7", Equity: -0.040, AnalysisDepth: "2-ply", AnalysisEngine: "XG"},
		{Move: "24/18", Equity: -0.010, AnalysisDepth: "2-ply", AnalysisEngine: "XG"},
	}
	got := mergeCheckerMoves(existing, incoming)

	if len(got) != 2 {
		t.Fatalf("expected the duplicate move string to collapse to one entry, got %d: %v", len(got), moveNames(got))
	}
	for _, m := range got {
		if m.Move == "13/7" {
			if m.AnalysisDepth != "2-ply" || m.AnalysisEngine != "XG" {
				t.Errorf("13/7 should have been replaced by the deeper incoming analysis, got depth=%q engine=%q", m.AnalysisDepth, m.AnalysisEngine)
			}
		}
	}
}

func TestMergeCheckerMovesKeepsDeeperExistingAnalysisOnConflict(t *testing.T) {
	// mergeCheckerMoves compares AnalysisDepth as a plain string ("2-ply" >=
	// "0-ply" lexically, which happens to agree with ply order here); a
	// shallower incoming analysis for an already-analysed move must not win.
	existing := []domain.CheckerMove{
		{Move: "13/7", Equity: -0.040, AnalysisDepth: "2-ply", AnalysisEngine: "XG"},
	}
	incoming := []domain.CheckerMove{
		{Move: "13/7", Equity: -0.060, AnalysisDepth: "0-ply", AnalysisEngine: "gnubg"},
	}
	got := mergeCheckerMoves(existing, incoming)

	if len(got) != 1 {
		t.Fatalf("expected 1 move, got %d", len(got))
	}
	// The incoming move replaces the existing one only when its depth ranks
	// >= (domain.AnalysisDepthRank): 0-ply < 2-ply, so existing (2-ply/XG)
	// must survive.
	if got[0].AnalysisDepth != "2-ply" || got[0].AnalysisEngine != "XG" {
		t.Errorf("AnalysisDepth/Engine = %q/%q, want %q/%q (existing, deeper analysis, must survive a shallower incoming one)",
			got[0].AnalysisDepth, got[0].AnalysisEngine, "2-ply", "XG")
	}
}

func moveNames(moves []domain.CheckerMove) []string {
	names := make([]string, len(moves))
	for i, m := range moves {
		names[i] = m.Move
	}
	return names
}

// --- engine.UnionPlayed ---------------------------------------------------

func TestMergePlayedMovesUnionsAndNormalizesOrder(t *testing.T) {
	existing := []string{"5/2 5/4"}
	incoming := []string{"5/4 5/2", "24/18"} // "5/4 5/2" normalizes the same as "5/2 5/4"

	got := engine.UnionPlayed(existing, incoming)

	want := []string{"24/18", "5/2 5/4"} // sort.Strings order
	if len(got) != len(want) {
		t.Fatalf("engine.UnionPlayed(%v, %v) = %v, want %v", existing, incoming, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("engine.UnionPlayed()[%d] = %q, want %q (full: %v)", i, got[i], want[i], got)
		}
	}
}

func TestMergePlayedMovesDropsEmptyEntries(t *testing.T) {
	got := engine.UnionPlayed([]string{"", "13/7"}, []string{""})
	if len(got) != 1 || got[0] != "13/7" {
		t.Errorf("engine.UnionPlayed should drop empty strings: got %v", got)
	}
}

func TestMergePlayedMovesNoDuplicatesAcrossExistingAndIncoming(t *testing.T) {
	got := engine.UnionPlayed([]string{"13/7"}, []string{"13/7"})
	if len(got) != 1 {
		t.Errorf("the same move on both sides should collapse to one entry, got %v", got)
	}
}

// --- rankIncoming -------------------------------------------

func TestRankIncoming(t *testing.T) {
	a := &domain.PositionAnalysis{
		CheckerAnalysis: &domain.CheckerAnalysis{
			Moves: []domain.CheckerMove{
				{Move: "worst", Equity: -1.0},
				{Move: "best", Equity: 0.5},
				{Move: "middle", Equity: 0.0},
			},
		},
	}
	rankIncoming(a)

	moves := a.CheckerAnalysis.Moves
	wantOrder := []string{"best", "middle", "worst"}
	for i, name := range wantOrder {
		if moves[i].Move != name {
			t.Errorf("position %d: move = %q, want %q", i, moves[i].Move, name)
		}
		if moves[i].Index != i {
			t.Errorf("move %q: Index = %d, want %d", moves[i].Move, moves[i].Index, i)
		}
	}
	if moves[0].EquityError != nil {
		t.Errorf("best move EquityError should be nil, got %v", *moves[0].EquityError)
	}
	if got, want := *moves[1].EquityError, 0.5; got != want {
		t.Errorf("middle move EquityError = %v, want %v", got, want)
	}
	if got, want := *moves[2].EquityError, 1.5; got != want {
		t.Errorf("worst move EquityError = %v, want %v", got, want)
	}
}

func TestRankIncomingNilOrEmptyIsANoop(t *testing.T) {
	a := &domain.PositionAnalysis{}
	rankIncoming(a) // must not panic on a nil CheckerAnalysis

	a2 := &domain.PositionAnalysis{CheckerAnalysis: &domain.CheckerAnalysis{}}
	rankIncoming(a2) // nor on an empty Moves slice
}

// --- mergeAnalysis (insert path: existing == nil) ---------------------------

func TestMergeAnalysisInsertPathPromotesLegacySingularFields(t *testing.T) {
	incoming := domain.PositionAnalysis{
		PlayedMove:       "13/7",
		PlayedCubeAction: "No Double",
		CheckerAnalysis: &domain.CheckerAnalysis{
			Moves: []domain.CheckerMove{{Move: "13/7", Equity: 0.1}},
		},
	}
	got := mergeAnalysis(nil, incoming)

	if len(got.PlayedMoves) != 1 || got.PlayedMoves[0] != "13/7" {
		t.Errorf("PlayedMoves = %v, want [13/7] (promoted from the legacy PlayedMove field)", got.PlayedMoves)
	}
	if got.PlayedMove != "" {
		t.Errorf("legacy PlayedMove should be cleared once promoted, got %q", got.PlayedMove)
	}
	if len(got.PlayedCubeActions) != 1 || got.PlayedCubeActions[0] != "No Double" {
		t.Errorf("PlayedCubeActions = %v, want [No Double]", got.PlayedCubeActions)
	}
	if got.PlayedCubeAction != "" {
		t.Errorf("legacy PlayedCubeAction should be cleared once promoted, got %q", got.PlayedCubeAction)
	}
	if got.CreationDate.IsZero() {
		t.Error("insert path should stamp a CreationDate when the incoming one is zero")
	}
}

func TestMergeAnalysisInsertPathKeepsExplicitCreationDate(t *testing.T) {
	stamp := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	got := mergeAnalysis(nil, domain.PositionAnalysis{CreationDate: stamp})
	if !got.CreationDate.Equal(stamp) {
		t.Errorf("CreationDate = %v, want %v (should not overwrite an explicit non-zero date)", got.CreationDate, stamp)
	}
}

// --- mergeAnalysis (update path: existing != nil) ---------------------------

func TestMergeAnalysisUpdatePathKeepsOriginalCreationDate(t *testing.T) {
	created := time.Date(2019, 6, 1, 0, 0, 0, 0, time.UTC)
	existing := &domain.PositionAnalysis{CreationDate: created}
	got := mergeAnalysis(existing, domain.PositionAnalysis{CreationDate: time.Now()})

	if !got.CreationDate.Equal(created) {
		t.Errorf("CreationDate = %v, want the original %v (update must not lose it)", got.CreationDate, created)
	}
	if got.LastModifiedDate.IsZero() {
		t.Error("update path should stamp LastModifiedDate")
	}
}

func TestMergeAnalysisUpdatePathMergesCheckerMovesAndReSorts(t *testing.T) {
	existing := &domain.PositionAnalysis{
		CheckerAnalysis: &domain.CheckerAnalysis{
			Moves: []domain.CheckerMove{{Move: "13/7", Equity: -0.100, AnalysisDepth: "0-ply"}},
		},
	}
	incoming := domain.PositionAnalysis{
		CheckerAnalysis: &domain.CheckerAnalysis{
			Moves: []domain.CheckerMove{{Move: "24/18", Equity: 0.200, AnalysisDepth: "2-ply"}},
		},
	}
	got := mergeAnalysis(existing, incoming)

	moves := got.CheckerAnalysis.Moves
	if len(moves) != 2 {
		t.Fatalf("expected both moves to survive the merge, got %d: %v", len(moves), moveNames(moves))
	}
	if moves[0].Move != "24/18" {
		t.Errorf("best move after merge = %q, want %q (highest equity first)", moves[0].Move, "24/18")
	}
}

func TestMergeAnalysisUpdatePathUnionsPlayedMovesAcrossMatches(t *testing.T) {
	existing := &domain.PositionAnalysis{PlayedMoves: []string{"13/7"}}
	incoming := domain.PositionAnalysis{PlayedMoves: []string{"24/18"}}

	got := mergeAnalysis(existing, incoming)

	if len(got.PlayedMoves) != 2 {
		t.Fatalf("PlayedMoves = %v, want both moves from different matches to be kept", got.PlayedMoves)
	}
}

func TestMergeAnalysisUpdatePathKeepsExistingCheckerAnalysisWhenIncomingHasNone(t *testing.T) {
	existing := &domain.PositionAnalysis{
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{{Move: "13/7", Equity: 0.1}}},
	}
	// incoming is a pure cube decision update: no checker analysis of its own.
	incoming := domain.PositionAnalysis{
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "XG"},
	}
	got := mergeAnalysis(existing, incoming)

	if got.CheckerAnalysis == nil || len(got.CheckerAnalysis.Moves) != 1 {
		t.Errorf("existing CheckerAnalysis should survive an incoming update with none: got %+v", got.CheckerAnalysis)
	}
}

func TestMergeAnalysisUpdatePathKeepsBothEnginesCubeAnalysis(t *testing.T) {
	existing := &domain.PositionAnalysis{
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "gnubg", BestCubeAction: "No Double"},
	}
	incoming := domain.PositionAnalysis{
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "XG", BestCubeAction: "Double, Take"},
	}
	got := mergeAnalysis(existing, incoming)

	if len(got.AllCubeAnalyses) != 2 {
		t.Fatalf("AllCubeAnalyses should keep both engines' analyses, got %d: %+v", len(got.AllCubeAnalyses), got.AllCubeAnalyses)
	}
	// XG is sorted first (enginePriority).
	if got.AllCubeAnalyses[0].AnalysisEngine != "XG" {
		t.Errorf("AllCubeAnalyses[0].AnalysisEngine = %q, want XG (sorted first)", got.AllCubeAnalyses[0].AnalysisEngine)
	}
	if got.AllCubeAnalyses[1].AnalysisEngine != "gnubg" {
		t.Errorf("AllCubeAnalyses[1].AnalysisEngine = %q, want gnubg", got.AllCubeAnalyses[1].AnalysisEngine)
	}
	// The incoming analysis (a.DoublingCubeAnalysis) is left as the incoming
	// one, unmodified by the AllCubeAnalyses bookkeeping.
	if got.DoublingCubeAnalysis.AnalysisEngine != "XG" {
		t.Errorf("DoublingCubeAnalysis.AnalysisEngine = %q, want XG (the incoming engine)", got.DoublingCubeAnalysis.AnalysisEngine)
	}
}

func TestMergeAnalysisUpdatePathSameEngineReplacesInPlace(t *testing.T) {
	existing := &domain.PositionAnalysis{
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "XG", BestCubeAction: "No Double"},
	}
	incoming := domain.PositionAnalysis{
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "XG", BestCubeAction: "Double, Take"},
	}
	got := mergeAnalysis(existing, incoming)

	if len(got.AllCubeAnalyses) != 0 {
		t.Errorf("same-engine re-analysis should not fork AllCubeAnalyses, got %+v", got.AllCubeAnalyses)
	}
	if got.DoublingCubeAnalysis.BestCubeAction != "Double, Take" {
		t.Errorf("BestCubeAction = %q, want the incoming (re-)analysis to win", got.DoublingCubeAnalysis.BestCubeAction)
	}
}

func TestMergeAnalysisUpdatePathKeepsExistingCubeAnalysisWhenIncomingHasNone(t *testing.T) {
	existing := &domain.PositionAnalysis{
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "XG"},
	}
	incoming := domain.PositionAnalysis{
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{{Move: "13/7", Equity: 0.1}}},
	}
	got := mergeAnalysis(existing, incoming)

	if got.DoublingCubeAnalysis == nil || got.DoublingCubeAnalysis.AnalysisEngine != "XG" {
		t.Errorf("existing DoublingCubeAnalysis should survive an incoming checker-only update: got %+v", got.DoublingCubeAnalysis)
	}
}

// A newer analysis of an engine already in the set replaces that engine's
// entry, as a save does: the set never keeps the stale one beside the primary.
func TestMergeAnalysisUpdatePathReplacesTheSameEnginesCubeEntry(t *testing.T) {
	oldXG := domain.DoublingCubeAnalysis{AnalysisEngine: "XG", BestCubeAction: "No Double"}
	gnubg := domain.DoublingCubeAnalysis{AnalysisEngine: "gnubg", BestCubeAction: "No Double"}
	existing := &domain.PositionAnalysis{
		DoublingCubeAnalysis: &oldXG,
		AllCubeAnalyses:      []domain.DoublingCubeAnalysis{oldXG, gnubg},
	}
	incoming := domain.PositionAnalysis{
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "XG", BestCubeAction: "Double, Take"},
	}
	got := mergeAnalysis(existing, incoming)

	if got.DoublingCubeAnalysis.BestCubeAction != "Double, Take" || len(got.AllCubeAnalyses) != 2 {
		t.Fatalf("primary %+v, set %+v", got.DoublingCubeAnalysis, got.AllCubeAnalyses)
	}
	for _, ca := range got.AllCubeAnalyses {
		if ca.AnalysisEngine == "XG" && ca.BestCubeAction != "Double, Take" {
			t.Errorf("XG's entry in the set is the stale one: %+v", ca)
		}
	}
}

// TestErrorOfASourceWhateverTheOrder: a match's evaluation gives a play one
// error, to the millipoint, whether it is stored first, joins another engine's,
// or is read again over its stored self. The equities are chosen 64.8 mp apart,
// 64 once each is rounded.
func TestErrorOfASourceWhateverTheOrder(t *testing.T) {
	file := func(engineLabel, depth, shallow string) domain.PositionAnalysis {
		return domain.PositionAnalysis{AnalysisType: "CheckerMove", CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: "8/6 6/4", Equity: 0.5004, AnalysisEngine: engineLabel, AnalysisDepth: depth},
			{Move: "13/11 6/4", Equity: 0.4356, AnalysisEngine: engineLabel, AnalysisDepth: shallow},
			// Above the best, less examined: it ranks below it.
			{Move: "24/20", Equity: 0.5310, AnalysisEngine: engineLabel, AnalysisDepth: shallow},
		}}}
	}
	xg := func() domain.PositionAnalysis { return file("XG", "3-ply", "1-ply") }
	other := func(label string) domain.PositionAnalysis {
		a := file(label, "2-ply", "2-ply")
		a.CheckerAnalysis.Moves[0].Equity = 0.6011
		return a
	}
	comment := domain.PositionAnalysis{AnalysisType: "DoublingCube", DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "XG", AnalysisDepth: "3-ply"}}
	imported := func(existing *domain.PositionAnalysis, a domain.PositionAnalysis) *domain.PositionAnalysis {
		m := mergeAnalysis(existing, a)
		engine.RoundAnalysisForStorage(&m)
		return &m
	}
	reread := func(existing *domain.PositionAnalysis, a domain.PositionAnalysis) *domain.PositionAnalysis {
		m := deepenAnalysis(existing, a)
		engine.RoundAnalysisForStorage(m)
		return m
	}
	for name, got := range map[string]*domain.PositionAnalysis{
		"alone":                           imported(nil, xg()),
		"before gnubg":                    imported(imported(nil, xg()), other("GNUbg")),
		"after gnubg":                     imported(imported(nil, other("GNUbg")), xg()),
		"after a local engine":            imported(imported(nil, other("gammonNet v9")), xg()),
		"read again":                      imported(imported(nil, xg()), xg()),
		"read again shallower":            imported(imported(nil, xg()), file("XG", "2-ply", "1-ply")),
		"with a cube added":               imported(imported(nil, xg()), comment),
		"deepening gnubg":                 reread(imported(nil, other("GNUbg")), xg()),
		"read again as a duplicate":       reread(imported(nil, xg()), xg()),
		"a duplicate adding a cube":       reread(imported(nil, xg()), comment),
		"a duplicate adding another view": reread(imported(nil, xg()), other("GNUbg")),
	} {
		moves := engine.ScoringCheckerMoves(got, nil, "13/11 6/4")
		m := engine.PlayedCandidate(nil, moves, "13/11 6/4")
		if m == nil || m.EquityError == nil || *m.EquityError != 0.065 || moves[0].Move != "8/6 6/4" {
			t.Errorf("%s: scored in %+v, want 0.065 from 8/6 6/4", name, moves)
		}
	}
}

// An import onto a view merged from several engines whose sources were not kept
// leaves its plays as they are (ADR-0124 §5): the incoming evaluation could only
// replace one of the view's or rank among them. Its played move still counts.
func TestImportLeavesAMixedViewAsItIs(t *testing.T) {
	mixed := func() *domain.PositionAnalysis {
		return &domain.PositionAnalysis{AnalysisType: "CheckerMove", AnalysisEngineVersion: "XG",
			CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
				{Move: "8/6 6/4", Equity: 0.5, AnalysisEngine: "XG", AnalysisDepth: "3-ply"},
				{Move: "13/11 6/4", Equity: 0.3, AnalysisEngine: "GNUbg", AnalysisDepth: "2-ply", Index: 1},
			}}}
	}
	incoming := domain.PositionAnalysis{AnalysisType: "CheckerMove", AnalysisEngineVersion: "Grebe x",
		PlayedMoves: []string{"13/11 6/4"},
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: "13/11 6/4", Equity: 0.6, AnalysisEngine: "Grebe x", AnalysisDepth: "4-ply"},
			{Move: "24/22 6/4", Equity: 0.4, AnalysisEngine: "Grebe x", AnalysisDepth: "4-ply", Index: 1},
		}}}
	for name, merge := range map[string]func(*domain.PositionAnalysis) domain.PositionAnalysis{
		"merge":  func(e *domain.PositionAnalysis) domain.PositionAnalysis { return mergeAnalysis(e, incoming) },
		"deepen": func(e *domain.PositionAnalysis) domain.PositionAnalysis { return *deepenAnalysis(e, incoming) },
	} {
		want := mixed()
		got := merge(mixed())
		if !reflect.DeepEqual(got.CheckerAnalysis, want.CheckerAnalysis) || got.AllCheckerAnalyses != nil {
			t.Errorf("%s: plays %+v beside %+v, want %+v alone", name, got.CheckerAnalysis.Moves, got.AllCheckerAnalyses, want.CheckerAnalysis.Moves)
		}
		if got.AnalysisEngineVersion != "XG" {
			t.Errorf("%s: row engine %q, want XG", name, got.AnalysisEngineVersion)
		}
	}
	if got := mergeAnalysis(mixed(), incoming); !reflect.DeepEqual(got.PlayedMoves, []string{"13/11 6/4"}) {
		t.Errorf("played %v, want the incoming play", got.PlayedMoves)
	}
}
