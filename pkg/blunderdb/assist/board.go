package assist

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

const (
	// Cells of a board: 1 to 24 are domain's points.
	whiteBar = domain.WhiteBar
	blackBar = domain.BlackBar
	blackOff = 26
	whiteOff = 27
	checkers = 15
)

// board is a position in 28 bytes: domain's points and bars, player 1's checkers
// negative, then the checkers each side has borne off. The decoder holds and
// compares millions of them, which domain.Board is too large for.
type board [28]int8

// side is the sign of a side's checkers on a board, times -1: 1 for player 1.
type side int8

const (
	player1 side = 1
	player2 side = -1
)

func (s side) color() int {
	if s == player1 {
		return domain.Black
	}
	return domain.White
}

var openingBoard = packed(domain.InitializePosition().Board)

func packed(b domain.Board) (out board) {
	for i, pt := range b.Points {
		if pt.Color == domain.Black {
			out[i] = -int8(pt.Checkers)
		} else {
			out[i] = int8(pt.Checkers)
		}
	}
	out[blackOff], out[whiteOff] = int8(b.Bearoff[domain.Black]), int8(b.Bearoff[domain.White])
	return out
}

func (b *board) domain() (out domain.Board) {
	for i := range out.Points {
		switch n := int(b[i]); {
		case n < 0:
			out.Points[i] = domain.Point{Checkers: -n, Color: domain.Black}
		case n > 0:
			out.Points[i] = domain.Point{Checkers: n, Color: domain.White}
		default:
			out.Points[i] = domain.Point{Color: domain.None}
		}
	}
	out.Bearoff[domain.Black], out.Bearoff[domain.White] = int(b[blackOff]), int(b[whiteOff])
	return out
}

// seenBy is the board as s sees it: s's own checkers negative, going down to its
// ace point. It is its own inverse.
func (b *board) seenBy(s side) board {
	if s == player1 {
		return *b
	}
	var out board
	for i := whiteBar; i <= blackBar; i++ {
		out[i] = -b[blackBar-i]
	}
	out[blackOff], out[whiteOff] = b[whiteOff], b[blackOff]
	return out
}

func (b *board) over() bool { return b[blackOff] == checkers || b[whiteOff] == checkers }

// rolls are the 21 rolls, in the order every table of the decoder has them.
var rolls = func() (out [nRolls][2]int) {
	i := 0
	for a := 1; a <= faces; a++ {
		for b := a; b <= faces; b++ {
			out[i] = [2]int{a, b}
			i++
		}
	}
	return out
}()

const nRolls = 21

// generator lists the boards a roll can leave. It plays by domain.LegalMoves'
// rules (a test holds the two together) at a fiftieth of its cost: the decoder
// asks for a million rolls a match. The order is part of the answer, since it
// decides between two boards the pictures cannot tell apart: the smaller die
// first, the rearmost checker first.
type generator struct {
	dice   []int8
	double bool
	found  map[board]int
	leaves []leaf
	passed map[inPlay]struct{}
}

type leaf struct {
	board  board
	played int8
	// largest is the larger of the dice played.
	largest int8
}

type inPlay struct {
	board  board
	played int8
}

func newGenerator() *generator {
	return &generator{found: map[board]int{}, passed: map[inPlay]struct{}{}}
}

// boards are the distinct boards the player whose checkers are negative can
// leave with a roll; the board itself when nothing can be played.
func (g *generator) boards(from *board, roll [2]int) []board {
	clear(g.found)
	g.leaves = g.leaves[:0]
	low, high := int8(min(roll[0], roll[1])), int8(max(roll[0], roll[1]))
	if g.double = low == high; g.double {
		clear(g.passed)
		g.dice = append(g.dice[:0], low, low, low, low)
		g.explore(*from, 0, 0)
	} else {
		g.dice = append(g.dice[:0], low, high)
		g.explore(*from, 0, 0)
		g.dice[0], g.dice[1] = high, low
		g.explore(*from, 0, 0)
	}
	most := int8(0)
	for _, l := range g.leaves {
		most = max(most, l.played)
	}
	mustLarger := false
	if most == 1 && !g.double {
		for _, l := range g.leaves {
			mustLarger = mustLarger || l.played == 1 && l.largest == high
		}
	}
	out := make([]board, 0, len(g.leaves))
	for _, l := range g.leaves {
		if l.played == most && (!mustLarger || l.largest == high) {
			out = append(out, l.board)
		}
	}
	return out
}

func (g *generator) explore(b board, played, largest int8) {
	if g.double && played > 0 {
		k := inPlay{b, played}
		if _, ok := g.passed[k]; ok {
			return
		}
		g.passed[k] = struct{}{}
	}
	moved := false
	if int(played) < len(g.dice) {
		die := int(g.dice[played])
		next := func(from, to int) {
			moved = true
			after := b
			after[from]++
			if to < 1 {
				after[blackOff]++
			} else {
				if after[to] == 1 {
					after[to] = 0
					after[whiteBar]++
				}
				after[to]--
			}
			g.explore(after, played+1, max(largest, g.dice[played]))
		}
		if b[blackBar] < 0 {
			if to := blackBar - die; b[to] <= 1 {
				next(blackBar, to)
			}
		} else {
			rear := 24
			for rear > 0 && b[rear] >= 0 {
				rear--
			}
			for from := rear; from > 0; from-- {
				if b[from] >= 0 {
					continue
				}
				if to := from - die; to >= 1 {
					if b[to] <= 1 {
						next(from, to)
					}
				} else if rear <= 6 && (to == 0 || from == rear) {
					next(from, 0)
				}
			}
		}
	}
	if moved {
		return
	}
	l := leaf{b, played, largest}
	if at, ok := g.found[b]; !ok {
		g.found[b] = len(g.leaves)
		g.leaves = append(g.leaves, l)
	} else if o := &g.leaves[at]; played > o.played || played == o.played && largest > o.largest {
		*o = l
	}
}
