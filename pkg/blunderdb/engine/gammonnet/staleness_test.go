package gammonnet

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// TestIsStaleAnalysis: an entry is stale when gammonNet wrote it under
// another EngineVersion or at another depth than the target. A position with
// no analysis belongs to the gap-fill sweep, not this one; a position carrying
// any non-gammonNet entry is never stale, even mixed with gammonNet moves —
// "allOurs" requires EVERY entry to be gammonNet's own (ADR-0013).
func TestIsStaleAnalysis(t *testing.T) {
	cube := func(engine, depth string) *domain.PositionAnalysis {
		return &domain.PositionAnalysis{DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: engine, AnalysisDepth: depth}}
	}
	mixed := &domain.PositionAnalysis{CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
		{AnalysisEngine: "gammonNet v1.0.1", AnalysisDepth: "0-ply"},
		{AnalysisEngine: "XG", AnalysisDepth: "4-ply"},
	}}}
	for _, tc := range []struct {
		name   string
		a      *domain.PositionAnalysis
		target string
		stale  bool
	}{
		{"no analysis", nil, "2-ply", false},
		{"current", cube(EngineVersion, "2-ply"), "2-ply", false},
		{"older engine, same depth", cube("gammonNet v1.0.1", "2-ply"), "2-ply", true},
		{"same engine, other depth", cube(EngineVersion, "0-ply"), "2-ply", true},
		{"same engine, same shallow depth", cube(EngineVersion, "0-ply"), "0-ply", false},
		{"foreign engine", cube("XG", "4-ply"), "2-ply", false},
		{"gammonNet and XG moves", mixed, "2-ply", false},
	} {
		if got := IsStaleAnalysis(tc.a, tc.target); got != tc.stale {
			t.Errorf("%s: IsStaleAnalysis(target %s) = %v, want %v", tc.name, tc.target, got, tc.stale)
		}
	}
}

// TestIsStaleAnalysisV181IsStaleUnderV190 pins the adoption of gammonNet
// v1.9.0 and its default network strehl-prob5-768-768-256-256-256: every
// analysis labelled v1.8.1 (the four-layer network) is stale at every depth —
// two networks' equities do not compare — while a v1.9.0 entry at the target
// depth is current. Stale rows are re-analysed, never deleted.
func TestIsStaleAnalysisV181IsStaleUnderV190(t *testing.T) {
	if EngineVersion != "gammonNet v1.9.0" {
		t.Fatalf("EngineVersion = %q, want gammonNet v1.9.0", EngineVersion)
	}
	for _, depth := range []string{"0-ply", "1-ply", "2-ply", "3-ply", "4-ply"} {
		for _, prev := range []string{"gammonNet v1.7.0", "gammonNet v1.8.1"} {
			old := &domain.PositionAnalysis{
				DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: prev, AnalysisDepth: depth},
				CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
					{AnalysisEngine: prev, AnalysisDepth: depth},
				}},
			}
			if !IsStaleAnalysis(old, depth) {
				t.Errorf("a %s analysis at %s was not reported stale", prev, depth)
			}
		}
		current := &domain.PositionAnalysis{
			DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: "gammonNet v1.9.0", AnalysisDepth: depth},
			CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
				{AnalysisEngine: "gammonNet v1.9.0", AnalysisDepth: depth},
			}},
		}
		if IsStaleAnalysis(current, depth) {
			t.Errorf("a gammonNet v1.9.0 analysis at %s was reported stale", depth)
		}
	}
}
