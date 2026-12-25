// SPDX-License-Identifier: MIT

package gammonnet

import (
	"math/rand"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// randomBoard builds a structurally valid domain position: fifteen checkers a
// side, no point holding both colours. Many are unreachable by legal play, and
// that is deliberate — the two generators implement the same rules and must
// agree on any valid board, and unreachable boards reach the bar, bear-off and
// dance branches far more often than a corpus of real positions does.
func randomBoard(rng *rand.Rand, onRoll int) domain.Position {
	var p domain.Position
	p.PlayerOnRoll = onRoll
	p.Score = [2]int{-1, -1}

	owner := make([]int, domain.NumPoints+2) // 0 = free
	for _, colour := range []int{domain.White, domain.Black} {
		left := 15
		// Some checkers off, some on the bar, the rest on the board.
		off := rng.Intn(4)
		if rng.Intn(3) == 0 {
			off = rng.Intn(15)
		}
		left -= off
		p.Board.Bearoff[colour] = off

		bar := 0
		if rng.Intn(4) == 0 && left > 0 {
			bar = 1 + rng.Intn(min(3, left))
			left -= bar
		}
		barIdx := domain.WhiteBar
		if colour == domain.Black {
			barIdx = domain.BlackBar
		}
		p.Board.Points[barIdx] = domain.Point{Checkers: bar, Color: colour}

		for left > 0 {
			idx := 1 + rng.Intn(domain.NumPoints)
			if owner[idx] != 0 && owner[idx] != colour+1 {
				continue
			}
			n := 1 + rng.Intn(min(5, left))
			owner[idx] = colour + 1
			p.Board.Points[idx].Color = colour
			p.Board.Points[idx].Checkers += n
			left -= n
		}
	}
	return p
}
