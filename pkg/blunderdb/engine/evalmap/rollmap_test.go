package evalmap

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

func TestPositionAfterPlay_HandsTheTurnOver(t *testing.T) {
	pos := decode(t, openingXGID)
	after, err := PositionAfterPlay(pos, 3, 1, "8/5 6/5")
	if err != nil {
		t.Fatal(err)
	}
	if after.PlayerOnRoll == pos.PlayerOnRoll || after.Dice != [2]int{0, 0} {
		t.Fatalf("turn or dice not handed over: %+v", after)
	}
	if _, err := PositionAfterPlay(pos, 3, 1, "24/18"); err == nil {
		t.Fatal("an illegal play was accepted")
	}
	if _, err := PositionAfterPlay(pos, 3, 1, ""); err == nil {
		t.Fatal("a missing play was accepted")
	}
	// The replies map runs on the result, the opponent on roll.
	rollMap(t, after, 0)
}

// blots41 is the opening about to play 4-1, White's blots on these points.
func blots41(blots ...int) domain.Position {
	p := domain.InitializePosition()
	p.Dice = [2]int{4, 1}
	p.Board.Points[1] = domain.Point{Color: domain.None}
	for _, b := range blots {
		p.Board.Points[b] = domain.Point{Checkers: 1, Color: domain.White}
	}
	return p
}

// Two plays of one shape may leave different boards: with 4-1 and a white
// blot on 2, "6/5 5/1" and "6/2* 2/1" both move a checker from 6 to 1, the
// second hitting. The replies must be computed on the board the play leaves.
func TestPositionAfterPlay_TheHitIsPlayed(t *testing.T) {
	pos := blots41(2)
	quiet, err := PositionAfterPlay(pos, 4, 1, "6/5 5/1")
	if err != nil {
		t.Fatal(err)
	}
	hit, err := PositionAfterPlay(pos, 4, 1, "6/2* 2/1")
	if err != nil {
		t.Fatal(err)
	}
	if quiet.Board.Points[2].Checkers != 1 || quiet.Board.Points[2].Color != domain.White {
		t.Errorf("6/5 5/1 removed the blot on 2: %+v", quiet.Board.Points[2])
	}
	if hit.Board.Points[2].Checkers != 0 && hit.Board.Points[2].Color == domain.White {
		t.Errorf("6/2* 2/1 left the blot on 2: %+v", hit.Board.Points[2])
	}
	if domain.SameBoard(quiet.Board, hit.Board) {
		t.Fatal("a hit and a quiet play left the same board")
	}
}

// The notation is read as blunderDB writes it, every hit starred: a hit left
// unstarred, or a star on a point holding no blot, names no play and is
// refused rather than mapped to the nearest play of the same shape.
func TestPositionAfterPlay_RefusesAMisreadHit(t *testing.T) {
	pos := blots41(2)
	for _, move := range []string{"6/2 2/1", "6/5* 5/1"} {
		if _, err := PositionAfterPlay(pos, 4, 1, move); err == nil {
			t.Errorf("%q was accepted", move)
		}
	}
}

// An equity of exactly 0 is an answer, not an absence: the panel and the CLI's
// JSON would otherwise show an even position as one never valued.
func TestMaps_ZeroEquityIsSerialised(t *testing.T) {
	for _, v := range []any{ScoreMapCell{}, RollMapRow{}} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"equity":0`) {
			t.Errorf("%T: %s has no equity", v, b)
		}
	}
}
