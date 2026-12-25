package former

import (
	"math"
	"os"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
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
	old, late := released(t)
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
		"by its date":                           {"XG Roller", "", old, false, nil, "XG Roller+"},
		"brought in alone, maybe pasted":        {"XG Roller", "", old, true, nil, "XG Roller"},
		"nothing proves it":                     {"XG Roller", "", late, false, nil, "XG Roller"},
		"by an equity nobody writes now":        {"XG Roller", "", late, false, cube("XG", "3-ply", 0.680, 0.680), "XG Roller+"},
		"by a bare level beside it":             {"XG Roller", "", late, false, cube("XG", "100", 0.680, 1.40), "XG Roller+"},
		"right equities prove nothing":          {"XG Roller", "", late, false, cube("XG", "3-ply", 0.680, 1.40), "XG Roller"},
		"a bare level needs no proof":           {"100", "", late, true, nil, "Rollout"},
		"stamped before the names":              {"XG Roller", "2.67.0", late, false, nil, "XG Roller+"},
		"another engine's fault proves nothing": {"XG Roller", "", late, false, cube("GNUbg", "2-ply", 0.680, 0.680), "XG Roller"},
		"no one can tell":                       {"XG Roller", Unknown, old, false, nil, "XG Roller"},
		"stamped since":                         {"XG Roller", "2.68.0", old, false, nil, "XG Roller"},
		"a real Roller+ is left as it is":       {"XG Roller+", "", old, false, nil, "XG Roller+"},
	} {
		t.Run(name, func(t *testing.T) {
			a := play(tc.level)
			a.LastModifiedDate, a.DoublingCubeAnalysis = tc.at, tc.cube
			pos := position()
			pos.IndividuallyImported = tc.pasted
			if changed := Relayed(pos, &a, nil, Source{Version: tc.version}); changed != (tc.want != tc.level || tc.cube != nil && tc.cube.AnalysisEngine == "GNUbg") {
				t.Errorf("changed = %v", changed)
			}
			if got := a.CheckerAnalysis.Moves[0].AnalysisDepth; got != tc.want {
				t.Errorf("%q, want %q", got, tc.want)
			}
			if Relayed(pos, &a, nil, Source{Version: tc.version}) {
				t.Error("a second pass changed the analysis")
			}
		})
	}
}

// released sets the first right release, and gives a date on either side of it.
func released(t *testing.T) (old, late time.Time) {
	t.Helper()
	was := RightSince
	t.Cleanup(func() { RightSince = was })
	RightSince = time.Date(2027, time.January, 10, 12, 0, 0, 0, time.UTC)
	return RightSince.Add(-time.Hour), RightSince.Add(time.Hour)
}

// While no release writes right values, no date is late enough to doubt one
// that comes unstamped: the last release goes on writing wrong ones.
func TestRelayedBeforeAnyRightRelease(t *testing.T) {
	was := RightSince
	t.Cleanup(func() { RightSince = was })
	RightSince = time.Time{}
	a := &domain.PositionAnalysis{AnalysisEngineVersion: "XG", LastModifiedDate: time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC),
		DoublingCubeAnalysis: cube("XG", "XG Roller", 0.680, 1.360)}
	Relayed(position(), a, nil, Source{})
	if d := a.DoublingCubeAnalysis; d.AnalysisDepth != "XG Roller+" || math.Abs(d.CubelessDoubleEquity-1.462) > 0.002 {
		t.Errorf("left %s %v", d.AnalysisDepth, d.CubelessDoubleEquity)
	}
}

// 0.68.0 is the last release that writes wrong values: the next one cannot be
// cut without its date, nor with one to come.
func TestRightSinceFollowsTheReleases(t *testing.T) {
	conf, err := os.ReadFile("../../../../doc/source/conf.py")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^release = '(.*)'$`).FindSubmatch(conf)
	if m == nil {
		t.Fatal("no release in conf.py")
	}
	if rightSince == "" {
		if string(m[1]) != "0.68.0" {
			t.Errorf("release %s without its date: scripts/release.sh writes rightSince", m[1])
		}
		return
	}
	if at, err := time.Parse(time.RFC3339, rightSince); err != nil || at.After(time.Now()) {
		t.Errorf("rightSince %q: %v", rightSince, err)
	}
}

// What a late unstamped analysis leaves unproven keeps its doubt on the way
// out, and gives way to the same evaluation held without one.
func TestDoubtGivesWayToTheSameEvaluation(t *testing.T) {
	_, late := released(t)
	analysis := func(level string, double, win float64) *domain.PositionAnalysis {
		d := cube("XG", level, 0.680, double)
		return &domain.PositionAnalysis{AnalysisEngineVersion: "XG", LastModifiedDate: late, DoublingCubeAnalysis: d,
			AllCubeAnalyses: []domain.DoublingCubeAnalysis{*d},
			CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{{Move: "8/5 6/5", AnalysisEngine: "XG", AnalysisDepth: level, PlayerWinChance: win}}}}
	}
	right := analysis("XG Roller+", 1.462, 60)
	if got := StampOf(position(), right); got != domain.DatabaseVersion {
		t.Errorf("a right analysis leaves %q", got)
	}
	got := analysis("XG Roller", 1.360, 60)
	if Relayed(position(), got, nil, Source{}) || StampOf(position(), got) != Unknown {
		t.Errorf("unproven, it leaves %q: %+v", StampOf(position(), got), got.DoublingCubeAnalysis)
	}
	if !Settle(position(), got, right) || !reflect.DeepEqual(got, right) {
		t.Errorf("settled %+v, want %+v", got.DoublingCubeAnalysis, right.DoublingCubeAnalysis)
	}
	if Settle(position(), right, analysis("XG Roller", 1.360, 60)) {
		t.Error("a right analysis took a doubtful one's values")
	}
	other := analysis("XG Roller", 1.360, 55)
	other.DoublingCubeAnalysis.CubefulNoDoubleEquity, other.AllCubeAnalyses[0].CubefulNoDoubleEquity = 0.3, 0.3
	if Settle(position(), other, right) {
		t.Error("another evaluation was rewritten")
	}
}
