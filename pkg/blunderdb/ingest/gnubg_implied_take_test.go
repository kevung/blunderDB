package ingest

import "testing"

// A double whose response the transcript does not carry, followed by the
// game going on, was taken: a drop would have ended the game. Mapping it as a
// pass with the cube left at 1 makes the .mat export write "Drops" and cut the
// rest of the game on re-import.
func TestMapGnuBGText_DoubleFollowedByPlayIsTaken(t *testing.T) {
	const mat = ` 3 point match

 Game 1
 A : 0                          B : 0
  1) 31: 8/5 6/5                 63: 24/18 13/10
  2)  Doubles => 2       @        Takes
  3) 52: 13/8 13/11              41: 24/20 10/9
  4) 64: 24/18 18/14             21: 13/11 6/5
      Wins 2 points
`
	g, err := MapGnuBGText(mat)
	if err != nil {
		t.Fatal(err)
	}
	moves := g.Games[0].Moves
	sawDouble := false
	for _, mv := range moves {
		if mv.Move.MoveType == "cube" {
			sawDouble = true
			if mv.Move.CubeAction != "Double/Take" {
				t.Fatalf("cube action = %q, want Double/Take", mv.Move.CubeAction)
			}
			continue
		}
		if sawDouble && mv.Position.Cube.Value != 1 {
			t.Fatalf("move %d after the take stands on cube 2^%d, want 2^1", mv.Move.MoveNumber, mv.Position.Cube.Value)
		}
	}
	if !sawDouble {
		t.Fatal("no cube decision mapped")
	}
}
