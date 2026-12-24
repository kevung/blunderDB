package former

import (
	"math"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
)

func position() *domain.Position {
	return &domain.Position{DecisionType: domain.CubeAction, Score: [2]int{7, 5}, Cube: domain.Cube{Owner: domain.None}}
}

func cube(name, depth string, nd, double float64) *domain.DoublingCubeAnalysis {
	return &domain.DoublingCubeAnalysis{AnalysisEngine: name, AnalysisDepth: depth, PlayerWinChances: 66.65, PlayerGammonChances: 41.35,
		PlayerBackgammonChances: 1.87, OpponentWinChances: 33.35, OpponentGammonChances: 8.60, OpponentBackgammonChances: 0.55,
		CubelessNoDoubleEquity: nd, CubelessDoubleEquity: double}
}

func TestAnalysisFollowsTheSchemaOfItsSource(t *testing.T) {
	for _, tc := range []struct {
		version, level string
		double         float64
	}{
		{"2.66.0", "XG Roller+", 1.462},
		{"2.67.0", "XG Roller+", 1.462},
		{"2.68.0", "XG Roller", 1.462},
		{domain.DatabaseVersion, "XG Roller", 0.680},
		{"?", "XG Roller", 0.680},
	} {
		a := &domain.PositionAnalysis{AnalysisEngineVersion: "XG", DoublingCubeAnalysis: cube("XG", "XG Roller", 0.680, 0.680)}
		Analysis(position(), a, Source{Version: tc.version})
		if d := a.DoublingCubeAnalysis; d.AnalysisDepth != tc.level || math.Abs(d.CubelessDoubleEquity-tc.double) > 0.002 {
			t.Errorf("source %s: %s %v, want %s %v", tc.version, d.AnalysisDepth, d.CubelessDoubleEquity, tc.level, tc.double)
		}
		if Analysis(position(), a, Source{Version: domain.DatabaseVersion}) {
			t.Errorf("source %s: repaired twice", tc.version)
		}
	}
	if Analysis(position(), nil, Source{Version: "2.66.0"}) {
		t.Error("no analysis, and a change")
	}
}

// A table the source names but does not carry leaves the equities unknown.
func TestAnalysisUnderAnUnknownTable(t *testing.T) {
	a := &domain.PositionAnalysis{DoublingCubeAnalysis: cube("gammonNet v1.9.0", "2-ply", 0, 0)}
	if Analysis(position(), a, Source{Version: "2.66.0", Tables: cubeless.Tables{}, MET: 4}) {
		t.Errorf("priced: %+v", a.DoublingCubeAnalysis)
	}
}

// What a peer sends without a stamp is renamed as far as it proves its age.
func TestRelayedRenamesWhatItsAgeProves(t *testing.T) {
	old, late := levelsRightSince.Add(-time.Hour), levelsRightSince.Add(time.Hour)
	play := func(level string) domain.PositionAnalysis {
		return domain.PositionAnalysis{AnalysisEngineVersion: "XG", CheckerAnalysis: &domain.CheckerAnalysis{
			Moves: []domain.CheckerMove{{Move: "8/5 6/5", AnalysisEngine: "XG", AnalysisDepth: level}}}}
	}
	for name, tc := range map[string]struct {
		level, version string
		at             time.Time
		pasted         bool
		cube           *domain.DoublingCubeAnalysis
		want           string
	}{
		"by its date":                     {"XG Roller", "", old, false, nil, "XG Roller+"},
		"brought in alone, maybe pasted":  {"XG Roller", "", old, true, nil, "XG Roller"},
		"nothing proves it":               {"XG Roller", "", late, false, nil, "XG Roller"},
		"by an equity nobody writes now":  {"XG Roller", "", late, false, cube("XG", "3-ply", 0.680, 0.680), "XG Roller+"},
		"by a bare level beside it":       {"XG Roller", "", late, false, cube("XG", "100", 0.680, 1.40), "XG Roller+"},
		"right equities prove nothing":    {"XG Roller", "", late, false, cube("XG", "3-ply", 0.680, 1.40), "XG Roller"},
		"a bare level needs no proof":     {"100", "", late, true, nil, "Rollout"},
		"stamped before the names":        {"XG Roller", "2.67.0", late, false, nil, "XG Roller+"},
		"stamped since":                   {"XG Roller", "2.68.0", old, false, nil, "XG Roller"},
		"a real Roller+ is left as it is": {"XG Roller+", "", old, false, nil, "XG Roller+"},
	} {
		t.Run(name, func(t *testing.T) {
			a := play(tc.level)
			a.LastModifiedDate, a.DoublingCubeAnalysis = tc.at, tc.cube
			pos := position()
			pos.IndividuallyImported = tc.pasted
			if changed := Relayed(pos, &a, tc.version); changed != (tc.want != tc.level) {
				t.Errorf("changed = %v", changed)
			}
			if got := a.CheckerAnalysis.Moves[0].AnalysisDepth; got != tc.want {
				t.Errorf("%q, want %q", got, tc.want)
			}
			if Relayed(pos, &a, tc.version) {
				t.Error("a second pass changed the analysis")
			}
		})
	}
}

// The date that proves an age is before the first binary that named them right.
func TestLevelsRightSinceIsPast(t *testing.T) {
	if !levelsRightSince.Before(time.Now()) || engine.HasXGRollerPlus(&domain.PositionAnalysis{}) {
		t.Error("the date is ahead of the clock")
	}
}
