package assist

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/grebe"
)

// The prior reads the equities Grebe ranks the plays by, whichever side plays, and
// gives each board its own.
func TestGrebeValues_AreThoseOfTheRanking(t *testing.T) {
	e, err := grebe.NewEvaluator()
	if err != nil {
		t.Fatal(err)
	}
	cache := newPlayCache()
	randomGames(6, func(from board, s side, roll int, plays []domain.LegalPlay) {
		boards := cache.plays(&from, s, roll).boards
		values := grebeValues(&from, s, roll, boards)
		if len(values) != len(boards) {
			t.Fatalf("%d values for %d boards", len(values), len(boards))
		}
		if len(plays) == 0 {
			return
		}
		pos := domain.Position{Board: from.domain(), PlayerOnRoll: s.color(), DecisionType: domain.CheckerAction,
			Cube: domain.Cube{Owner: domain.None}, Score: [2]int{priorAway, priorAway}}
		p, err := grebe.FromDomain(&pos)
		if err != nil {
			t.Fatal(err)
		}
		ranked, err := e.CheckerAt(grebe.Instant, &p, rolls[roll][0], rolls[roll][1])
		if err != nil {
			t.Fatal(err)
		}
		want := make(map[grebe.Pips]float32, len(ranked))
		for _, c := range ranked {
			want[c.Board()] = c.CubefulEquity
		}
		for i := range boards {
			if v, ok := want[boards[i].pips(s)]; !ok || v != values[i] {
				t.Fatalf("%v, %v to play %v, board %v: %v, the ranking says %v (%v)", from, s, rolls[roll], boards[i], values[i], v, ok)
			}
		}
		prior := priorOf(grebeValues, &from, s, roll, boards)
		sum, best := 0.0, slices.Max(values)
		for i, lp := range prior {
			sum += math.Exp(lp)
			if values[i] == best && lp != slices.Max(prior) {
				t.Errorf("the best play has not the most of the prior")
			}
		}
		if math.Abs(sum-1) > 1e-9 {
			t.Errorf("the prior sums to %v", sum)
		}
	})
}

// A decoding meets more rolls than memory can hold: the cache keeps the last ones used.
func TestPlayCache_IsBounded(t *testing.T) {
	c := newPlayCache()
	key := func(n int) (k rollKey) {
		k.side = player1
		var raw [4]byte
		binary.LittleEndian.PutUint32(raw[:], uint32(n))
		for i, b := range raw {
			k.board[i] = int8(b)
		}
		return k
	}
	kept := &playsOf{}
	first := key(0)
	c.recent[first] = kept
	most := 0
	for n := 1; n < 5*cachedRolls; n++ {
		c.keep(key(n), &playsOf{})
		if n%(cachedRolls/2) == 0 {
			if got := c.plays(&first.board, first.side, 0); got != kept {
				t.Fatalf("after %d rolls, one used all along was dropped", n)
			}
		}
		most = max(most, len(c.recent)+len(c.old))
	}
	if most > 2*cachedRolls {
		t.Errorf("%d rolls held, at most %d are wanted", most, 2*cachedRolls)
	}
	if c.recent[key(1)] != nil || c.old[key(1)] != nil {
		t.Error("a roll never used again is still held")
	}
}
