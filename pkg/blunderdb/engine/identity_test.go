package engine

import (
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// An engine's earlier entries go whatever their depth, and the new one stands beside
// XG's; the other engines' entries, the played moves, the creation date and the
// rollouts stay.
func TestSupersedeKeepsWhatIsNotOurs(t *testing.T) {
	ours := Identity{GammonNet, GammonNetVersion}
	created := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	xgCube := domain.DoublingCubeAnalysis{AnalysisEngine: "XG", BestCubeAction: "No Double"}
	existing := &domain.PositionAnalysis{
		CreationDate: created,
		XGID:         "XGID=-b----E-C---eE---c-e----B-:0:0:1:52:0:0:3:0:10",
		Player1:      "Alice",
		Player2:      "Bob",
		PlayedMoves:  []string{"13/11 6/4"},
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: "8/6 6/4", Equity: 0.5, AnalysisEngine: GammonNetVersion, AnalysisDepth: "2-ply"},
			{Move: "24/22 13/11", Equity: 0.4, AnalysisEngine: "XG", AnalysisDepth: "XG Roller++"},
		}},
		DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: GammonNetVersion},
		AllCubeAnalyses:      []domain.DoublingCubeAnalysis{{AnalysisEngine: GammonNetVersion}, xgCube},
		Rollouts:             []domain.RolloutAnalysis{{Signature: "s"}},
	}
	verdict := domain.PositionAnalysis{
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
			{Move: "13/11 6/4", Equity: 0.45, AnalysisEngine: GammonNetVersion, AnalysisDepth: "0-ply"},
		}},
	}

	got := ours.Supersede(existing, verdict)

	if m := got.CheckerAnalysis.Moves; len(m) != 1 || m[0].Move != "24/22 13/11" {
		t.Errorf("checker moves = %+v, want XG's: a verdict does not take its place", m)
	}
	if src := got.AllCheckerAnalyses; len(src) != 2 || src[0].AnalysisEngine != "XG" ||
		len(src[1].Moves) != 1 || src[1].Moves[0].Move != "13/11 6/4" || src[1].Moves[0].AnalysisDepth != "0-ply" {
		t.Errorf("checker sources = %+v, want XG's then the 0-ply verdict alone", src)
	}
	if got.DoublingCubeAnalysis == nil || got.DoublingCubeAnalysis.AnalysisEngine != "XG" || got.AllCubeAnalyses != nil {
		t.Errorf("cube = %+v / %+v, want XG's alone", got.DoublingCubeAnalysis, got.AllCubeAnalyses)
	}
	if len(got.PlayedMoves) != 1 || got.PlayedMoves[0] != "13/11 6/4" {
		t.Errorf("PlayedMoves = %v", got.PlayedMoves)
	}
	if got.XGID != existing.XGID || got.Player1 != "Alice" || got.Player2 != "Bob" {
		t.Errorf("XGID/players = %q %q %q, want the imported ones", got.XGID, got.Player1, got.Player2)
	}
	if again := ours.Supersede(existing, domain.PositionAnalysis{XGID: "XGID=other", Player1: "Carol"}); again.XGID != "XGID=other" || again.Player1 != "Carol" || again.Player2 != "Bob" {
		t.Errorf("a verdict's own XGID/players must win: %q %q %q", again.XGID, again.Player1, again.Player2)
	}
	if !got.CreationDate.Equal(created) || len(got.Rollouts) != 1 {
		t.Errorf("CreationDate %v, rollouts %d", got.CreationDate, len(got.Rollouts))
	}
	if len(existing.CheckerAnalysis.Moves) != 2 || existing.CheckerAnalysis.Moves[0].AnalysisEngine != GammonNetVersion {
		t.Errorf("existing was modified: %+v", existing.CheckerAnalysis.Moves)
	}
}

// An entry is stale when the engine wrote it under another version or at another
// depth than the target. A position with no analysis belongs to the gap-fill sweep,
// not this one; one carrying any other engine's entry is never stale, even mixed
// with the engine's moves (ADR-0013).
func TestIsStale(t *testing.T) {
	ours := Identity{"Own", "Own v2"}
	cube := func(engine, depth string) *domain.PositionAnalysis {
		return &domain.PositionAnalysis{DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: engine, AnalysisDepth: depth}}
	}
	mixed := &domain.PositionAnalysis{CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
		{AnalysisEngine: "Own v1", AnalysisDepth: "0-ply"},
		{AnalysisEngine: "XG", AnalysisDepth: "4-ply"},
	}}}
	for _, tc := range []struct {
		name   string
		a      *domain.PositionAnalysis
		target string
		stale  bool
	}{
		{"no analysis", nil, "2-ply", false},
		{"current", cube(ours.Version, "2-ply"), "2-ply", false},
		{"older engine, same depth", cube("Own v1", "2-ply"), "2-ply", true},
		{"same engine, other depth", cube(ours.Version, "0-ply"), "2-ply", true},
		{"same engine, same shallow depth", cube(ours.Version, "0-ply"), "0-ply", false},
		{"foreign engine", cube("XG", "4-ply"), "2-ply", false},
		{"own and XG moves", mixed, "2-ply", false},
	} {
		if got := ours.IsStale(tc.a, tc.target); got != tc.stale {
			t.Errorf("%s: IsStale(target %s) = %v, want %v", tc.name, tc.target, got, tc.stale)
		}
	}
}
