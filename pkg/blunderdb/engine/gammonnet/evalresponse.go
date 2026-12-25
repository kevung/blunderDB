package gammonnet

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
)

// evaluateResponse evaluates the take/pass decision stored at pos: the cube
// analysis of the doubler's decision, its cubeful equities and CubeAction left
// on the doubler's side as engine.CubeActionError reads them for a take or a
// pass, its chances and the cubeless equities they make turned to the answerer
// on roll at pos. PreRoll is turned too, its cubeless equity still in units of the cube before the double.
func evaluateResponse(searcher *Searcher, pos domain.Position, met *engine.MET, ply, pruneK int) (EvalResult, error) {
	res, err := EvaluatePositionWithMET(searcher, board.DoublerPosition(pos), met, ply, pruneK, 0)
	if err != nil {
		return res, err
	}
	if c := res.Cube; c != nil {
		c.PlayerWinChances, c.OpponentWinChances = c.OpponentWinChances, c.PlayerWinChances
		c.PlayerGammonChances, c.OpponentGammonChances = c.OpponentGammonChances, c.PlayerGammonChances
		c.PlayerBackgammonChances, c.OpponentBackgammonChances = c.OpponentBackgammonChances, c.PlayerBackgammonChances
		c.CubelessNoDoubleEquity, c.CubelessDoubleEquity = -c.CubelessNoDoubleEquity, -c.CubelessDoubleEquity
	}
	if f := res.PreRoll; f != nil {
		f.PlayerWinChance, f.OpponentWinChance = f.OpponentWinChance, f.PlayerWinChance
		f.PlayerGammonChance, f.OpponentGammonChance = f.OpponentGammonChance, f.PlayerGammonChance
		f.PlayerBackgammonChance, f.OpponentBackgammonChance = f.OpponentBackgammonChance, f.PlayerBackgammonChance
		f.CubelessEquity = -f.CubelessEquity
	}
	return res, nil
}
