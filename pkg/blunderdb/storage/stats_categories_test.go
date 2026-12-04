package storage

import (
	"math"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

func emptyBoard() domain.Board {
	var b domain.Board
	for i := range b.Points {
		b.Points[i] = domain.Point{Color: domain.None}
	}
	return b
}

func TestCategoryStructure_Partition(t *testing.T) {
	b := emptyBoard()
	b.Points[20] = domain.Point{Checkers: 2, Color: domain.Black} // held anchor
	b.Points[21] = domain.Point{Checkers: 3, Color: domain.Black} // second held anchor
	b.Points[22] = domain.Point{Checkers: 4, Color: domain.Black} // third, capped at 2
	b.Points[5] = domain.Point{Checkers: 2, Color: domain.White}  // suffered anchor
	if got := CategoryStructure(&b, domain.PhaseMiddlegame); got != "h2s1" {
		t.Errorf("anchors: %q, want h2s1", got)
	}
	b.Points[0] = domain.Point{Checkers: 1, Color: domain.White}
	if got := CategoryStructure(&b, domain.PhaseMiddlegame); got != StructureBarOpp {
		t.Errorf("opponent on the bar: %q", got)
	}
	b.Points[25] = domain.Point{Checkers: 1, Color: domain.Black}
	if got := CategoryStructure(&b, domain.PhaseMiddlegame); got != StructureBarSelf {
		t.Errorf("both on the bar: %q, want the roller's first", got)
	}
	if got := CategoryStructure(&b, domain.PhaseOpening); got != StructureOpening {
		t.Errorf("opening comes first: %q", got)
	}
}

func TestOrientForRoller_MirrorsWhite(t *testing.T) {
	b := emptyBoard()
	b.Points[1] = domain.Point{Checkers: 2, Color: domain.White}
	b.Points[0] = domain.Point{Checkers: 1, Color: domain.White}
	o := OrientForRoller(b, domain.White)
	if o.Points[24].Color != domain.Black || o.Points[24].Checkers != 2 || o.Points[25].Checkers != 1 {
		t.Errorf("mirror: %+v", o.Points)
	}
	if gap := RollerPipGap(&o); gap != 2*24+25 {
		t.Errorf("gap %d, want %d", gap, 2*24+25)
	}
}

func TestCategoryPipBand_Bounds(t *testing.T) {
	for gap, want := range map[int]string{-20: "ahead20", -19: "ahead6", -6: "ahead6", -5: "even", 5: "even", 6: "behind6", 19: "behind6", 20: "behind20"} {
		if got := CategoryPipBand(gap); got != want {
			t.Errorf("CategoryPipBand(%d) = %q, want %q", gap, got, want)
		}
	}
}

func TestBuildCategoryStats_ExcessAgainstScaledLibrary(t *testing.T) {
	rows := []CategoryRow{
		{PositionID: 1, MatchID: 1, Day: "2025-01-01", Structure: "h0s0", PipBand: "even", Phase: "middlegame", Kind: "checker", ErrorMP: 100, IsError: true, Theme: "blots"},
		{PositionID: 2, MatchID: 1, Day: "2025-01-01", Structure: "h0s0", PipBand: "even", Phase: "middlegame", Kind: "checker"},
		{PositionID: 3, MatchID: 2, Day: "2025-01-08", Structure: StructureRace, PipBand: "ahead6", Phase: "race", Kind: "checker"},
		{PositionID: 4, MatchID: 2, Day: "2025-01-08", Structure: StructureRace, PipBand: "ahead6", Phase: "race", Kind: "checker"},
	}
	ref := &CategoryReference{Aggs: AggregateCategories(append(append([]CategoryRow{}, rows...),
		CategoryRow{Structure: StructureRace, PipBand: "ahead6", Phase: "race", Kind: "checker", ErrorMP: 100, IsError: true, Theme: RecurringThemeNone}))}
	res := BuildCategoryStats(rows, ref, "", 80)
	if res.PR != 12.5 || res.BasePR != 20 || res.Ratio != 0.625 {
		t.Fatalf("PR %v, BasePR %v, Ratio %v", res.PR, res.BasePR, res.Ratio)
	}
	for _, g := range res.Groups {
		if g.Key != "fam:h0s0|checker:blots" {
			continue
		}
		// PR 25 over its structure, the library's 25 scaled to 15.625, over half the decisions.
		if g.PR != 25 || g.Excess == nil || math.Abs(*g.Excess-(25-15.625)/2) > 1e-9 || g.Precision.Exact {
			t.Errorf("family %+v", g)
		}
		return
	}
	t.Fatal("no blots family")
}

func TestCategoryTrend_SlopePerWeek(t *testing.T) {
	ms := []CategoryMatch{{Date: "2025-01-01", RollingPR: 6}, {Date: "2025-01-08", RollingPR: 5}, {Date: "2025-01-15", RollingPR: 4}}
	if tr := categoryTrend(ms); math.Abs(tr.SlopePerWeek+1) > 1e-9 || tr.Matches != 3 {
		t.Errorf("trend %+v, want -1 per week", tr)
	}
}
