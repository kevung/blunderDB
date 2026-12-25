package evalmap

import (
	"context"
	"math"
	"os"
	"sync/atomic"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
)

const (
	openingXGID = "XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10"
	// scoreMapCheckerXGID: the opening 3-1 at 3-away/5-away in a 9-point match.
	scoreMapCheckerXGID = "XGID=-b----E-C---eE---c-e----B-:0:0:1:31:6:4:0:9:10"
	// busyMatchXGID: a middle game at 9 points, the cube centred, no dice.
	busyMatchXGID = "XGID=---BBaB-BbA-bC-b--BdAca---:0:0:1:00:0:5:0:9:10"
	// ownedCubeMatchXGID: the same with a 2-cube the player on roll owns.
	ownedCubeMatchXGID = "XGID=---BBaB-BbA-bC-b--BdAca---:1:1:1:00:0:5:0:9:10"
	// againstMatchXGID: the same again, the opponent's cube.
	againstMatchXGID = "XGID=---BBaB-BbA-bC-b--BdAca---:1:-1:1:00:0:5:0:9:10"
	// ownedCubeMoneyXGID: the opening at money, a 2-cube the opponent owns.
	ownedCubeMoneyXGID = "XGID=-b----E-C---eE---c-e----B-:1:-1:1:00:0:0:0:0:10"
	// responseXGID: a double offered, the answerer on roll.
	responseXGID = "XGID=-b----E-CA--cD---abe---bAA:1:0:1:00:2:0:0:4:0"
	// allDanceXGID: the player on roll is on the bar against a closed board.
	allDanceXGID = "XGID=bBBBBBB-C----e-----e--c---:0:0:-1:00:0:0:0:0:10"
	tooGoodXGID  = "XGID=bBBBBBB-C----e-----e--c---:0:0:1:00:0:0:0:0:10"
	// shortBearoffXGID is within the exact table's class: a map of its rolls is
	// cheap at any level, for the tests that are not about the values.
	shortBearoffXGID = "XGID=-BBAA---------------aabb--:0:0:1:00:2:3:0:7:10"
)

func decode(t testing.TB, xgid string) domain.Position {
	t.Helper()
	pos, err := domain.DecodeXGID(xgid)
	if err != nil {
		t.Fatalf("DecodeXGID(%s): %v", xgid, err)
	}
	return pos
}

// withDice is the position of xgid about to be played with d1-d2.
func withDice(t testing.TB, xgid string, d1, d2 int) domain.Position {
	pos := decode(t, xgid)
	pos.Dice = [2]int{d1, d2}
	return pos
}

// at is the default engine's level ply deep.
func at(t testing.TB, ply int) analyst.Settings {
	t.Helper()
	s, err := Request{Ply: ply}.Settings()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func evaluator(t testing.TB, s analyst.Settings) analyst.Evaluator {
	t.Helper()
	ev, err := s.NewEvaluator(analyst.Budget{})
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

func rollMap(t testing.TB, pos domain.Position, ply int) RollMap {
	t.Helper()
	m, err := (*Cache)(nil).RollMap(context.Background(), "", pos, nil, at(t, ply), LocalExec(0, at(t, ply)), nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func scoreMap(t testing.TB, pos domain.Position, length, ply int) ScoreMap {
	t.Helper()
	m, err := (*Cache)(nil).ScoreMap(context.Background(), "", pos, nil, length, at(t, ply), LocalExec(0, at(t, ply)), nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func cubeMatrix(t testing.TB, pos domain.Position, length, ply int) CubeMatrix {
	t.Helper()
	m, err := ComputeCubeMatrix(context.Background(), pos, nil, length, at(t, ply), LocalExec(0, at(t, ply)))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func loadMET(t testing.TB, name string) *engine.MET {
	t.Helper()
	data, err := os.ReadFile("../testdata/met/" + name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := engine.ParseGnubgMET(data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// countingExec runs cells as LocalExec does and counts the phases it ran.
func countingExec(s analyst.Settings, phases *atomic.Int32) CellExec {
	exec := LocalExec(0, s)
	return func(n int, cell func(int, analyst.Evaluator)) error {
		phases.Add(1)
		return exec(n, cell)
	}
}

// refusingExec fails the test if a phase is searched.
func refusingExec(t *testing.T) CellExec {
	return func(int, func(int, analyst.Evaluator)) error {
		t.Helper()
		t.Fatal("a phase the cache holds was searched")
		return nil
	}
}

func same(a, b float64) bool { return math.Float64bits(a) == math.Float64bits(b) }

func samePtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameRow(a, b RollMapRow) bool {
	lost := samePtr(a.MarketLost, b.MarketLost)
	a.MarketLost, b.MarketLost = nil, nil
	return lost && a == b
}

func sameCell(a, b ScoreMapCell) bool {
	opt := samePtr(a.SecondEquity, b.SecondEquity) && samePtr(a.Gap, b.Gap)
	a.SecondEquity, b.SecondEquity, a.Gap, b.Gap = nil, nil, nil, nil
	return opt && a == b
}

func sameRollMap(a, b RollMap) bool {
	if a.Ply != b.Ply || a.Level != b.Level || a.CubeAccess != b.CubeAccess || !same(a.Average, b.Average) || len(a.Rows) != len(b.Rows) {
		return false
	}
	for i := range a.Rows {
		if !sameRow(a.Rows[i], b.Rows[i]) {
			return false
		}
	}
	return true
}

func sameScoreMap(a, b ScoreMap) bool {
	if a.MatchLength != b.MatchLength || a.Ply != b.Ply || a.Decision != b.Decision || len(a.Cells) != len(b.Cells) {
		return false
	}
	for i := range a.Cells {
		if !sameCell(a.Cells[i], b.Cells[i]) {
			return false
		}
	}
	return true
}
