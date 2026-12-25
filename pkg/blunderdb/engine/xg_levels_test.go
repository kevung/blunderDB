package engine

import (
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

func levelMoves(engine string, depths ...string) []domain.CheckerMove {
	out := make([]domain.CheckerMove, len(depths))
	for i, d := range depths {
		out[i] = domain.CheckerMove{Index: i, Move: string(rune('a' + i)), AnalysisEngine: engine, AnalysisDepth: d, Equity: 0.3 - float64(i)/10}
	}
	return out
}

func TestNameXGLevels(t *testing.T) {
	for _, tc := range []struct {
		name, engine, version, xgid, depth string
		pasted                             bool
		want                               string
	}{
		{"rollout of a file", "XG", "XG", "", "100", false, "Rollout"},
		{"rollout where a paste is possible", "XG", "XG", "", "100", true, "Rollout"},
		{"3-ply red", "XG", "XG", "", "12", true, "3-ply"},
		{"roller+ of a file", "XG", "XG", "", "XG Roller", false, "XG Roller+"},
		{"roller+ of a file, another engine wrote last", "XG", "gammonNet v1.9.0", "", "XG Roller", false, "XG Roller+"},
		{"before the entries named their engine", "", "XG", "", "XG Roller", false, "XG Roller+"},
		{"position the user pasted", "XG", "XG", "", "XG Roller", true, "XG Roller"},
		{"analysis pasted", "XG", "eXtreme Gammon Version: 2.10", "", "XG Roller", false, "XG Roller"},
		{"analysis with its XGID", "XG", "", "-b----E-C---eE---c-e----B-:0:0:1:21:0:0:0:0:10", "XG Roller", false, "XG Roller"},
		{"roller++", "XG", "XG", "", "XG Roller++", false, "XG Roller++"},
		{"book", "XG", "XG", "", "Book", false, "Book"},
		{"gnubg depth", "GNUbg", "XG", "", "100", false, "100"},
		{"entry without engine", "", "GNU Backgammon", "", "100", false, "100"},
		{"another engine", "gammonNet v1.9.0", "XG", "", "XG Roller", false, "XG Roller"},
	} {
		a := domain.PositionAnalysis{
			XGID: tc.xgid, AnalysisEngineVersion: tc.version,
			CheckerAnalysis:      &domain.CheckerAnalysis{Moves: levelMoves(tc.engine, tc.depth, "2-ply")},
			DoublingCubeAnalysis: &domain.DoublingCubeAnalysis{AnalysisEngine: tc.engine, AnalysisDepth: tc.depth},
			AllCubeAnalyses:      []domain.DoublingCubeAnalysis{{AnalysisEngine: tc.engine, AnalysisDepth: tc.depth}},
			AllCheckerAnalyses: []domain.CheckerSourceAnalysis{
				{AnalysisEngine: tc.engine, AnalysisDepth: tc.depth, Moves: levelMoves(tc.engine, tc.depth, "2-ply")},
				{AnalysisEngine: "BGBlitz", AnalysisDepth: "XG Roller", Moves: levelMoves("BGBlitz", "XG Roller")},
			},
		}
		if got := NameXGLevels(&a, tc.pasted); got != (tc.want != tc.depth) {
			t.Errorf("%s: changed = %v", tc.name, got)
		}
		source := ""
		for _, s := range a.AllCheckerAnalyses {
			if s.AnalysisEngine == "BGBlitz" {
				if s.AnalysisDepth != "XG Roller" || s.Moves[0].AnalysisDepth != "XG Roller" {
					t.Errorf("%s: BGBlitz's source renamed: %+v", tc.name, s)
				}
			} else {
				source = s.AnalysisDepth + "/" + s.Moves[0].AnalysisDepth
			}
		}
		got := []string{a.CheckerAnalysis.Moves[0].AnalysisDepth, a.DoublingCubeAnalysis.AnalysisDepth, a.AllCubeAnalyses[0].AnalysisDepth}
		if got[0] != tc.want || got[1] != tc.want || got[2] != tc.want || source != tc.want+"/"+tc.want || a.CheckerAnalysis.Moves[1].AnalysisDepth != "2-ply" {
			t.Errorf("%s: view, cube, cubes = %v, source %s; want %s", tc.name, got, source, tc.want)
		}
	}
}

// A rollout stood under the XG Rollers of its own list: once named, it leads
// as in a list imported today, and it labels its source.
func TestNameXGLevelsRanksTheRolloutFirst(t *testing.T) {
	for _, roller := range []string{"XG Roller", "Book"} {
		t.Run(roller, func(t *testing.T) { rolloutRanksFirst(t, roller) })
	}
}

func rolloutRanksFirst(t *testing.T, roller string) {
	a := domain.PositionAnalysis{AnalysisEngineVersion: "XG",
		CheckerAnalysis: &domain.CheckerAnalysis{Moves: levelMoves("XG", roller, "100")},
		AllCheckerAnalyses: []domain.CheckerSourceAnalysis{
			{AnalysisEngine: "XG", AnalysisDepth: roller, Moves: levelMoves("XG", roller, "100")},
			{AnalysisEngine: "XG", AnalysisDepth: "3-ply", Moves: levelMoves("XG", "3-ply", "3-ply")},
		}}
	NameXGLevels(&a, false)
	for name, moves := range map[string][]domain.CheckerMove{"view": a.CheckerAnalysis.Moves, "source": a.AllCheckerAnalyses[0].Moves} {
		if moves[0].Move != "b" || moves[0].AnalysisDepth != "Rollout" || moves[0].EquityError != nil || moves[1].EquityError == nil {
			t.Errorf("%s = %+v, want the rollout first and errors measured from it", name, moves)
		}
	}
	if got := a.AllCheckerAnalyses[0].AnalysisDepth; got != "Rollout" {
		t.Errorf("source labelled %q", got)
	}
}

// The file read again under XG's own names replaces the misnamed source; a
// source of other figures, or of the opening book, stays beside it.
func TestMergeCheckerSourcesReplacesAMisnamedLevel(t *testing.T) {
	again := levelMoves("XG", "XG Roller", "3-ply")
	if got := MergeCheckerSources(levelMoves("XG", "Book", "3-ply"), nil, again, nil); got != nil {
		t.Errorf("same figures: sources = %+v, want one source, no set", got)
	}
	other := levelMoves("XG", "XG Roller", "3-ply")
	other[0].Equity = 0.31
	if got := MergeCheckerSources(levelMoves("XG", "Book", "3-ply"), nil, other, nil); len(got) != 2 {
		t.Errorf("other figures: sources = %+v, want both", got)
	}
	if got := MergeCheckerSources(levelMoves("XG", "3-ply", "3-ply"), nil, levelMoves("XG", "XG Roller", "XG Roller"), nil); len(got) != 2 {
		t.Errorf("a right name: sources = %+v, want both", got)
	}
}
