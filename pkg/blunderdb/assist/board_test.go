package assist

import (
	"math/rand/v2"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// randomGames plays n random games and hands each position to visit, before a roll
// is played from it.
func randomGames(n int, visit func(from board, s side, roll int, plays []domain.LegalPlay)) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range n {
		b, s := openingBoard, player1
		for !b.over() {
			roll := rng.IntN(nRolls)
			pos := domain.Position{Board: b.domain(), PlayerOnRoll: s.color(), DecisionType: domain.CheckerAction, Dice: rolls[roll]}
			plays := domain.LegalMoves(&pos)
			visit(b, s, roll, plays)
			if len(plays) > 0 {
				b = packed(plays[rng.IntN(len(plays))].Result.Board)
			}
			s = -s
		}
	}
}

func TestGenerator_BoardsOfTheLegalPlays(t *testing.T) {
	cache := newPlayCache()
	randomGames(20, func(from board, s side, roll int, plays []domain.LegalPlay) {
		want := map[board]bool{}
		for _, p := range plays {
			want[packed(p.Result.Board)] = true
		}
		if len(want) == 0 {
			want[from] = true
		}
		got := cache.plays(&from, s, roll).boards
		for _, b := range got {
			if !want[b] {
				t.Fatalf("%v, %v to play %v: %v is no legal play", from, s, rolls[roll], b)
			}
		}
		if len(got) != len(want) {
			t.Fatalf("%v, %v to play %v: %d boards, %d legal plays", from, s, rolls[roll], len(got), len(want))
		}
	})
}
