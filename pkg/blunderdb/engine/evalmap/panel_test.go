package evalmap

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

// levels are the depths the panel oracles run at: the deepest, the slow part,
// for one case of each kind.
func levels(deep bool) []int {
	if testing.Short() || !deep {
		return []int{0, 1}
	}
	return []int{0, 1, 2}
}

// panel is what the panel gives for pos at the level ply deep, on an evaluator
// that has seen nothing else.
func panel(t *testing.T, pos domain.Position, ply int) (analyst.Verdict, error) {
	t.Helper()
	s := at(t, ply)
	return evaluator(t, s).Evaluate(pos, nil, s)
}

// scored is pos where Black and White have these points to go, the score written
// by hand rather than by the map.
func scored(pos domain.Position, black, white int, crawford bool) domain.Position {
	raw := func(away int) int {
		if away == 1 && !crawford {
			return 0
		}
		return away
	}
	pos.Score[domain.Black], pos.Score[domain.White] = raw(black), raw(white)
	return pos
}

// Every cell of a score map is, to the bit, what the panel gives for the
// position at that score and level: the best play, the runner-up, the Crawford
// game at 1-away; the cube before the roll and after it is offered.
func TestScoreMap_EveryCellIsThePanels(t *testing.T) {
	white := withDice(t, busyMatchXGID, 4, 2)
	white.PlayerOnRoll = domain.White
	for name, pos := range map[string]domain.Position{
		"checker, cube centred":  withDice(t, scoreMapCheckerXGID, 3, 1),
		"checker, White on roll": white,
		"checker, cube owned":    withDice(t, ownedCubeMatchXGID, 6, 2),
		"checker, cube against":  withDice(t, againstMatchXGID, 6, 2),
		"cube, centred":          decode(t, busyMatchXGID),
		"cube, owned":            decode(t, ownedCubeMatchXGID),
		"cube, against":          decode(t, againstMatchXGID),
		"cube, offered":          decode(t, responseXGID),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			length := 4
			for _, ply := range levels(name == "checker, White on roll" || name == "cube, owned") {
				if ply == 2 {
					length = 3
				}
				m := scoreMap(t, pos, length, ply)
				answered := 0
				for i, c := range m.Cells {
					onRoll, opponent := i/length+1, i%length+1
					if c.AwayOnRoll != onRoll || c.AwayOpponent != opponent || c.Ply != ply {
						t.Fatalf("cell %d is %d/%d at %d ply", i, c.AwayOnRoll, c.AwayOpponent, c.Ply)
					}
					oneAway := (onRoll == 1) != (opponent == 1)
					if c.Crawford != (oneAway && m.Decision == "checker") {
						t.Fatalf("%d/%d: Crawford %v on a %s map", onRoll, opponent, c.Crawford, m.Decision)
					}
					if c.Refused {
						if c.ReasonCode == "" {
							t.Fatalf("%d/%d refused: %s", onRoll, opponent, c.Reason)
						}
						continue
					}
					if c.Verdict == VerdictDMP {
						if onRoll != 1 || opponent != 1 {
							t.Fatalf("%d/%d is no double match point", onRoll, opponent)
						}
						continue
					}
					answered++
					black, theirs := onRoll, opponent
					if pos.PlayerOnRoll == domain.White {
						black, theirs = opponent, onRoll
					}
					v, err := panel(t, scored(pos, black, theirs, c.Crawford), ply)
					if err != nil {
						t.Fatalf("%d/%d: %v", onRoll, opponent, err)
					}
					if m.Decision == "cube" {
						if c.Verdict != string(v.CubeVerdict) || !same(c.NoDouble, v.Cube.CubefulNoDoubleEquity) ||
							!same(c.DoubleTake, v.Cube.CubefulDoubleTakeEquity) || !same(c.DoublePass, v.Cube.CubefulDoublePassEquity) {
							t.Errorf("%d/%d at %d ply: map %+v, panel %s %+v", onRoll, opponent, ply, c.CubeMatrixCell, v.CubeVerdict, v.Cube)
						}
						continue
					}
					if c.Move != v.Moves[0].Move || !same(c.Equity, v.Moves[0].Equity) ||
						c.SecondMove != v.Moves[1].Move || !same(*c.SecondEquity, v.Moves[1].Equity) || !same(*c.Gap, c.Equity-*c.SecondEquity) {
						t.Errorf("%d/%d at %d ply: map %+v, panel %+v", onRoll, opponent, ply, c, v.Moves[:2])
					}
				}
				if answered < length {
					t.Fatalf("%d cells answered at %d ply: the map is not put to the test", answered, ply)
				}
			}
		})
	}
}

// The cube matrix is the score map without dice, but that it refuses no score
// the cube could not have been turned at.
func TestCubeMatrix_IsTheScoreMapWithoutDice(t *testing.T) {
	for _, xgid := range []string{busyMatchXGID, ownedCubeMatchXGID, responseXGID} {
		pos := decode(t, xgid)
		m, cm := scoreMap(t, pos, 5, 1), cubeMatrix(t, pos, 5, 1)
		verdicts := map[string]bool{}
		for i, c := range cm.Cells {
			if c.Refused {
				t.Errorf("%s %d/%d refused: %s", xgid, c.AwayOnRoll, c.AwayOpponent, c.Reason)
			}
			verdicts[c.Verdict] = true
			if want := m.Cells[i].CubeMatrixCell; !want.Refused && c != want {
				t.Errorf("%s cell %d: matrix %+v, map %+v", xgid, i, c, want)
			}
		}
		if len(verdicts) < 3 {
			t.Errorf("%s: verdicts %v, want the score to matter", xgid, verdicts)
		}
	}
}

// Every row of a roll map is, to the bit, what the panel gives for that roll.
func TestRollMap_EveryRowIsThePanels(t *testing.T) {
	crawford := scored(decode(t, busyMatchXGID), 3, 1, true)
	jacoby := decode(t, openingXGID)
	jacoby.HasJacoby = 1
	for name, pos := range map[string]domain.Position{
		"money, cube centred": decode(t, openingXGID),
		"money, Jacoby":       jacoby,
		"money, cube against": decode(t, ownedCubeMoneyXGID),
		"match, cube centred": decode(t, busyMatchXGID),
		"match, cube owned":   decode(t, ownedCubeMatchXGID),
		"match, cube against": decode(t, againstMatchXGID),
		"Crawford":            crawford,
		"exact bear-off":      decode(t, shortBearoffXGID),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, ply := range levels(name == "match, cube centred" || name == "exact bear-off") {
				m := rollMap(t, pos, ply)
				access := pos.Cube.Owner != 1-pos.PlayerOnRoll && name != "Crawford"
				total, mean := 0, 0.0
				for i, r := range m.Rows {
					if (r.Die1 == r.Die2) != (r.Weight == 1) || r.Ply != ply {
						t.Fatalf("row %d: %+v", i, r)
					}
					total += r.Weight
					mean += float64(r.Weight) * r.Equity / 36
					rolled := pos
					rolled.Dice = [2]int{r.Die1, r.Die2}
					v, err := panel(t, rolled, ply)
					if err != nil {
						t.Fatal(err)
					}
					if r.Dance != (len(v.Moves) == 0) || (!r.Dance && (r.Move != v.Moves[0].Move || !same(r.Equity, v.Moves[0].Equity))) {
						t.Errorf("%d-%d at %d ply: map %+v, panel %+v", r.Die1, r.Die2, ply, r, v.Moves)
					}
					if (r.MarketLost != nil) != access {
						t.Errorf("%d-%d: market %v, cube access %v", r.Die1, r.Die2, r.MarketLost, access)
					}
				}
				if total != 36 || m.CubeAccess != access || m.Average-mean > 1e-12 || mean-m.Average > 1e-12 {
					t.Errorf("weights %d, access %v, average %v; want 36, %v, %v", total, m.CubeAccess, m.Average, access, mean)
				}
			}
		})
	}
}

// A dance is a row with the value of the position handed over.
func TestRollMap_Dances(t *testing.T) {
	for _, r := range rollMap(t, decode(t, allDanceXGID), 0).Rows {
		if !r.Dance || r.Move != "" || r.Equity >= 0 {
			t.Errorf("row %d-%d: want a dance that loses, got %+v", r.Die1, r.Die2, r)
		}
	}
}

// No opening roll loses the market; nearly every roll does when the position is
// already too good.
func TestRollMap_MarketLost(t *testing.T) {
	lost := func(xgid string) (n int) {
		for _, r := range rollMap(t, decode(t, xgid), 0).Rows {
			if *r.MarketLost {
				n += r.Weight
			}
		}
		return n
	}
	if n := lost(openingXGID); n != 0 {
		t.Errorf("the opening loses the market on %d/36", n)
	}
	if n := lost(tooGoodXGID); n < 30 {
		t.Errorf("a position too good to double loses the market on %d/36 only", n)
	}
}

// recording notes the settings of every question its evaluator is asked.
type recording struct {
	analyst.Evaluator
	mu    *sync.Mutex
	asked *[]analyst.Settings
}

func (r recording) Evaluate(pos domain.Position, met *engine.MET, s analyst.Settings) (analyst.Verdict, error) {
	r.note(s)
	return r.Evaluator.Evaluate(pos, met, s)
}

func (r recording) ValueRoll(pos domain.Position, met *engine.MET, s analyst.Settings) (analyst.Roll, error) {
	r.note(s)
	return r.Evaluator.(analyst.RollValuer).ValueRoll(pos, met, s)
}

func (r recording) note(s analyst.Settings) {
	r.mu.Lock()
	defer r.mu.Unlock()
	*r.asked = append(*r.asked, s)
}

// A map over the scores of a match never lets the engine fill its exact table,
// one a score and tens of megabytes each; a map of rolls, at one score, does.
func TestOnlyTheRollMapReadsTheExactTable(t *testing.T) {
	var mu sync.Mutex
	var asked []analyst.Settings
	exec := func(n int, cell func(int, analyst.Evaluator)) error {
		return LocalExec(0, at(t, 2))(n, func(i int, ev analyst.Evaluator) { cell(i, recording{ev, &mu, &asked}) })
	}
	check := func(name string, searched bool, err error) {
		t.Helper()
		if err != nil || len(asked) == 0 {
			t.Fatalf("%s: %d questions, %v", name, len(asked), err)
		}
		for _, s := range asked {
			if s.Searched != searched {
				t.Errorf("%s asks %+v, want Searched %v", name, s, searched)
				break
			}
		}
		asked = nil
	}
	ctx, pos, none := context.Background(), decode(t, shortBearoffXGID), (*Cache)(nil)
	_, err := none.ScoreMap(ctx, "", pos, nil, 5, at(t, 2), exec, nil)
	check("the score map of a cube", true, err)
	_, err = none.ScoreMap(ctx, "", withDice(t, shortBearoffXGID, 2, 1), nil, 5, at(t, 2), exec, nil)
	check("the score map of a roll", true, err)
	_, err = ComputeCubeMatrix(ctx, pos, nil, 5, at(t, 2), exec)
	check("the cube matrix", true, err)
	_, err = none.RollMap(ctx, "", pos, nil, at(t, 2), exec, nil)
	check("the roll map", false, err)
}

// The scores are valued with the engine's own table, and the map says so when
// the library's is another; a money roll map has none to speak of.
func TestMapsSayTheirTable(t *testing.T) {
	ctx, met := context.Background(), loadMET(t, "Rockwell-Kazaross.xml")
	s := at(t, 0)
	for _, c := range []struct {
		met  *engine.MET
		want bool
	}{{nil, false}, {met, true}} {
		m, err := (*Cache)(nil).ScoreMap(ctx, "", decode(t, openingXGID), c.met, 3, s, LocalExec(0, s), nil)
		if err != nil || m.BuiltInMET != c.want {
			t.Errorf("score map: %v, %v; want %v", m.BuiltInMET, err, c.want)
		}
		cm, err := ComputeCubeMatrix(ctx, decode(t, openingXGID), c.met, 3, s, LocalExec(0, s))
		if err != nil || cm.BuiltInMET != c.want {
			t.Errorf("cube matrix: %v, %v; want %v", cm.BuiltInMET, err, c.want)
		}
		for xgid, want := range map[string]bool{openingXGID: false, busyMatchXGID: c.want} {
			r, err := (*Cache)(nil).RollMap(ctx, "", decode(t, xgid), c.met, s, LocalExec(0, s), nil)
			if err != nil || r.BuiltInMET != want {
				t.Errorf("roll map of %s: %v, %v; want %v", xgid, r.BuiltInMET, err, want)
			}
		}
	}
}

// The position's cube is kept; where it cannot stand, the cell says so.
func TestScoreMap_UnreachableCubeIsRefused(t *testing.T) {
	pos := withDice(t, scoreMapCheckerXGID, 3, 1)
	pos.Cube.Value, pos.Cube.Owner = 2, pos.PlayerOnRoll // a 4-cube
	for _, c := range scoreMap(t, pos, 5, 0).Cells {
		// The opponent doubled from 2: pointless once 2 points win them the match.
		// The Crawford game resets the cube, so no cube above 1 stands there.
		wantCode := ""
		switch {
		case c.Crawford:
			wantCode = "crawford_cube"
		case c.AwayOpponent <= 2:
			wantCode = "dead_double"
		}
		if c.Refused != (wantCode != "") || c.ReasonCode != wantCode || (wantCode != "" && c.ReasonCube != 4) ||
			(wantCode == "dead_double" && c.ReasonAway != c.AwayOpponent) {
			t.Errorf("%d/%d: %+v, want code %q", c.AwayOnRoll, c.AwayOpponent, c, wantCode)
		}
	}
}

func TestMaps_Refusals(t *testing.T) {
	ctx, s, none := context.Background(), at(t, 0), (*Cache)(nil)
	if _, err := none.ScoreMap(ctx, "", decode(t, openingXGID), nil, 0, s, LocalExec(0, s), nil); err == nil {
		t.Error("a score map of a 0-point match")
	}
	if _, err := ComputeCubeMatrix(ctx, decode(t, openingXGID), nil, 0, s, LocalExec(0, s)); err == nil {
		t.Error("a cube matrix of a 0-point match")
	}
	if _, err := none.ScoreMap(ctx, "", withDice(t, allDanceXGID, 6, 6), nil, 5, s, LocalExec(0, s), nil); !errors.Is(err, analyst.ErrNotEvaluable) {
		t.Errorf("a score map of a dance: %v", err)
	}
	if _, err := none.RollMap(ctx, "", decode(t, responseXGID), nil, s, LocalExec(0, s), nil); !errors.Is(err, analyst.ErrNotEvaluable) {
		t.Errorf("a roll map of a take/pass decision: %v", err)
	}
	one := 1
	for _, r := range []Request{{Ply: 3}, {Ply: -1}, {Engine: "gammonNet"}, {PruneK: &one}} {
		if s, err := r.Settings(); err == nil {
			t.Errorf("%+v was read as %+v", r, s)
		}
	}
}

// A stopped search is told from a refusal, even one that quotes its text.
func TestRefusedCell(t *testing.T) {
	for err, stopped := range map[error]bool{
		fmt.Errorf("rank: %w", context.Canceled):                        true,
		board.ErrNotEvaluable:                                           false,
		fmt.Errorf("%w: %s", board.ErrNotEvaluable, "context canceled"): false,
	} {
		if refusedCell(1, 1, 0, err).stopped != stopped {
			t.Errorf("%v: stopped %v", err, !stopped)
		}
	}
}

// A cell the panel would read off an exact table says it was searched instead;
// one whose cube the tables do not hold, or a longer race, is the panel's own.
func TestScoreMap_MarksTheCellsAnExactTableWouldAnswer(t *testing.T) {
	short := decode(t, "XGID=-BBAA---------------aabb--:0:0:1:00:0:0:0:5:10")
	long := decode(t, "XGID=-CCCCB-------------bbbccc-:0:0:1:00:0:0:0:5:10")
	for name, tc := range map[string]struct {
		pos  domain.Position
		ply  int
		want bool
	}{
		"cube":               {short, 1, true},
		"plays":              {withDice(t, "XGID=-BBAA---------------aabb--:0:0:1:00:0:0:0:5:10", 2, 1), 1, true},
		"no search at 0 ply": {short, 0, false},
		"longer race":        {long, 1, false},
	} {
		for _, c := range scoreMap(t, tc.pos, 3, tc.ply).Cells {
			if c.Refused || c.Verdict == VerdictDMP {
				continue
			}
			if c.Searched != tc.want {
				t.Errorf("%s: %d/%d searched %v", name, c.AwayOnRoll, c.AwayOpponent, c.Searched)
			}
		}
	}
}
