// SPDX-License-Identifier: MIT

package gammonnet

import "github.com/kevung/blunderdb/pkg/blunderdb/engine/board"

// terminalEquity is the money value of a finished position from its own
// Turn's view — in practice the loser's, so negative, but written
// symmetrically.
func terminalEquity(p *board.Position) float64 {
	stake := board.GameValue(p)
	if stake < 0 {
		return 0
	}
	if int(p.Turn) == p.Winner() {
		return float64(stake)
	}
	return -float64(stake)
}

// terminalValue is terminalEquity's match counterpart, 2×MWC−1 from p.Turn's
// view, falling back to terminalEquity when state is nil — gn_search.c's
// terminal_value. An invalid state values as 0, as the C does.
func terminalValue(p *board.Position, state *board.MatchState) float64 {
	if state == nil {
		return terminalEquity(p)
	}
	stake := board.GameValue(p)
	if stake < 0 {
		return 0
	}
	onRollWins := int(p.Turn) == p.Winner()
	mwc, ok := board.METAfter(*state, stake*state.Cube, onRollWins)
	if !ok || mwc < 0 {
		return 0
	}
	return 2*mwc - 1
}
