package storage

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// XGCheckerSidesReport is what RepairXGCheckerSides found and, when applied,
// did. Its fields read as XGCubeSidesReport's do, one position per case.
type XGCheckerSidesReport XGCubeSidesReport

// checkerMoveCubeless is the cubeless money equity a move's chances make,
// gammons and backgammons included, from the side they call Player.
func checkerMoveCubeless(m *domain.CheckerMove) (win, eq float64) {
	win = (m.PlayerWinChance - m.OpponentWinChance) / 100
	eq = win + (m.PlayerGammonChance-m.OpponentGammonChance)/100 +
		(m.PlayerBackgammonChance-m.OpponentBackgammonChance)/100
	return win, eq
}

// classifyCheckerLevel reads one move's side from its level: its equity is
// the player on roll's, so its chances should win more often than not, and
// make a positive cubeless equity, exactly when that equity is positive.
// Unclear when the chances disagree with themselves or something is too close
// to zero to carry a sign.
func classifyCheckerLevel(m *domain.CheckerMove) cubeSide {
	win, eq := checkerMoveCubeless(m)
	if math.Abs(m.Equity) < cubeEquityFloor || math.Abs(win) < cubeEquityFloor || math.Abs(eq) < cubeEquityFloor {
		return cubeSideUnclear
	}
	if (win > 0) != (eq > 0) {
		return cubeSideUnclear
	}
	if (eq > 0) == (m.Equity > 0) {
		return cubeSideRight
	}
	return cubeSideSwapped
}

// judgeCheckerBlock reads the side of one source's candidate moves from two
// witnesses that must agree. The level: every move whose sign is clear sits
// on one side. The slope: across the pairs of moves, the better equity goes
// with the better chances (concordant) more often than the opposite. A stored
// equity is cubeful, and owning the cube can turn its sign against sound
// chances, so the level alone could swap sound rows; ranking the candidates
// does not depend on who owns the cube, and the slope settles it. Trading the
// sides negates every cubeless equity, so a swapped block reads exactly as a
// sound one with each witness reversed: a repaired block judges right.
func judgeCheckerBlock(moves []*domain.CheckerMove) (cubeSide, string) {
	right, swapped := 0, 0
	for _, m := range moves {
		switch classifyCheckerLevel(m) {
		case cubeSideRight:
			right++
		case cubeSideSwapped:
			swapped++
		}
	}
	concordant, discordant := 0, 0
	for i := range moves {
		_, ei := checkerMoveCubeless(moves[i])
		for j := i + 1; j < len(moves); j++ {
			_, ej := checkerMoveCubeless(moves[j])
			dq, de := moves[i].Equity-moves[j].Equity, ei-ej
			if math.Abs(dq) < cubeEquityFloor || math.Abs(de) < cubeEquityFloor {
				continue
			}
			if (dq > 0) == (de > 0) {
				concordant++
			} else {
				discordant++
			}
		}
	}
	first := moves[0]
	desc := fmt.Sprintf("%s: player %.2f%% vs opponent %.2f%%, equity %+.3f; level %d sound / %d reversed, ranking %d concordant / %d discordant",
		first.Move, first.PlayerWinChance, first.OpponentWinChance, first.Equity, right, swapped, concordant, discordant)
	switch {
	case swapped > 0 && right == 0 && discordant > concordant:
		return cubeSideSwapped, desc
	case right > 0 && swapped == 0 && discordant <= concordant:
		return cubeSideRight, desc
	case swapped > 0 && right == 0 && concordant+discordant == 0:
		return cubeSideUnclear, desc + ": a single comparable move cannot rank its chances"
	default:
		return cubeSideUnclear, desc + ": the witnesses disagree"
	}
}

func isXGEngine(engine string) bool {
	return engine == "" || strings.HasPrefix(engine, "XG")
}

// isXGCheckerMove is an XG move that carries chances: a paste whose chance
// lines were not read has nothing on either side to trade.
func isXGCheckerMove(m *domain.CheckerMove) bool {
	return isXGEngine(m.AnalysisEngine) && (m.PlayerWinChance != 0 || m.OpponentWinChance != 0 ||
		m.PlayerGammonChance != 0 || m.OpponentGammonChance != 0 ||
		m.PlayerBackgammonChance != 0 || m.OpponentBackgammonChance != 0)
}

// xgCheckerBlocks are the XG candidate moves of a, one block per place they
// are stored: the XG moves of the merged view, and each XG source kept beside
// it. Another engine's moves were never read through the parser, and a move
// without chances has nothing to trade.
func xgCheckerBlocks(a *domain.PositionAnalysis) [][]*domain.CheckerMove {
	var blocks [][]*domain.CheckerMove
	if a.CheckerAnalysis != nil {
		var b []*domain.CheckerMove
		for i := range a.CheckerAnalysis.Moves {
			if isXGCheckerMove(&a.CheckerAnalysis.Moves[i]) {
				b = append(b, &a.CheckerAnalysis.Moves[i])
			}
		}
		if len(b) > 0 {
			blocks = append(blocks, b)
		}
	}
	for i := range a.AllCheckerAnalyses {
		src := &a.AllCheckerAnalyses[i]
		if !isXGEngine(src.AnalysisEngine) {
			continue
		}
		var b []*domain.CheckerMove
		for j := range src.Moves {
			if isXGCheckerMove(&src.Moves[j]) {
				b = append(b, &src.Moves[j])
			}
		}
		if len(b) > 0 {
			blocks = append(blocks, b)
		}
	}
	return blocks
}

// judgeXGCheckerSides is swapped when every XG block of a reads swapped,
// right when every one reads right, unclear otherwise: blocks that disagree
// mix a reversed paste with a sound one, and no row of them is touched.
func judgeXGCheckerSides(a *domain.PositionAnalysis) (cubeSide, string) {
	blocks := xgCheckerBlocks(a)
	right, swapped := 0, 0
	var first string
	for _, b := range blocks {
		s, why := judgeCheckerBlock(b)
		switch s {
		case cubeSideUnclear:
			return cubeSideUnclear, why
		case cubeSideSwapped:
			if swapped == 0 {
				first = why
			}
			swapped++
		default:
			right++
		}
	}
	switch {
	case swapped == 0:
		return cubeSideRight, ""
	case right > 0:
		return cubeSideUnclear, first + fmt.Sprintf(": %d of %d XG sources reversed", swapped, len(blocks))
	default:
		return cubeSideSwapped, first
	}
}

// hasXGCheckerPasteSignature is what the parser wrote for an XG checker
// analysis pasted as text: an engine version only XG's text carries, and XG
// candidate moves.
func hasXGCheckerPasteSignature(a *domain.PositionAnalysis) bool {
	return a != nil && strings.HasPrefix(a.AnalysisEngineVersion, XGPasteVersionPrefix) &&
		len(xgCheckerBlocks(a)) > 0
}

// RepairXGCheckerSides finds the XG checker analyses pasted as text with the
// top player on roll whose candidates' winning, gammon and backgammon chances
// were stored on the wrong side — the parser once swapped Player and Opponent
// there, although XG writes each candidate from the side of the player on
// roll, the convention storage and every reader share. The equities were
// never swapped and are the witness each source is judged against
// (judgeCheckerBlock).
//
// The signature of such a paste: an engine version XG's text writes (a match
// import writes "XG"), XG candidate moves, and the top player on roll in the
// XGID it came with (pastedWithOOnRoll: field 3 at -1, the very test the
// parser swapped on). A paste with the bottom player on roll, gammonNet's
// moves, a match import and anything without that version never enter.
//
// A dry run (apply false) writes nothing. Applied, the swaps go through one
// transaction, each row judged again inside it, so a second pass finds
// nothing to swap: a repaired source judges right. Only the analysis rows
// themselves change; nothing records that the repair ran (ADR-0007).
//
// A position a match's move reaches is reported, never touched: the match
// import may have written or merged that analysis on its own reading.
func RepairXGCheckerSides(ctx context.Context, st Storage, scope string, apply bool) (XGCheckerSidesReport, error) {
	rep := XGCheckerSidesReport{Applied: apply, Candidates: []XGSideCase{}, Ambiguous: []XGSideCase{}, FromMatch: []XGSideCase{}}

	var signed []int64
	for rec, err := range st.Analyses().WithEngine(ctx, scope, "") {
		if err != nil {
			return rep, err
		}
		if hasXGCheckerPasteSignature(rec.Analysis) {
			signed = append(signed, rec.PositionID)
		}
	}

	var candidates []int64
	const batch = 500
	for start := 0; start < len(signed); start += batch {
		ids := signed[start:min(start+batch, len(signed))]
		positions, err := st.Positions().LoadByIDs(ctx, scope, ids)
		if err != nil {
			return rep, err
		}
		analyses, err := st.Analyses().LoadMany(ctx, scope, ids)
		if err != nil {
			return rep, err
		}
		var onRollTop []int64
		for _, p := range positions {
			if a := analyses[p.ID]; a != nil && pastedWithOOnRoll(a, &p) {
				onRollTop = append(onRollTop, p.ID)
			}
		}
		if len(onRollTop) == 0 {
			continue
		}
		moves, err := st.Matches().MovesByPositions(ctx, scope, onRollTop)
		if err != nil {
			return rep, err
		}
		for _, id := range onRollTop {
			side, why := judgeXGCheckerSides(analyses[id])
			if len(moves[id]) > 0 {
				if side != cubeSideRight {
					rep.FromMatch = append(rep.FromMatch, XGSideCase{id, "reached by a match's move; " + orSound(why)})
				}
				continue
			}
			switch side {
			case cubeSideRight:
				rep.Healthy++
			case cubeSideUnclear:
				rep.Ambiguous = append(rep.Ambiguous, XGSideCase{id, why})
			case cubeSideSwapped:
				rep.Candidates = append(rep.Candidates, XGSideCase{id, why})
				candidates = append(candidates, id)
			}
		}
	}

	if !apply || len(candidates) == 0 {
		return rep, nil
	}
	tx, err := st.BeginTx(ctx)
	if err != nil {
		return rep, err
	}
	swapped := 0
	for _, id := range candidates {
		wrote, err := tx.Analyses().Merge(ctx, scope, id, nil, func(a *domain.PositionAnalysis) *domain.PositionAnalysis {
			if !hasXGCheckerPasteSignature(a) {
				return nil
			}
			if side, _ := judgeXGCheckerSides(a); side != cubeSideSwapped {
				return nil
			}
			for _, b := range xgCheckerBlocks(a) {
				for _, m := range b {
					swapCheckerSides(m)
				}
			}
			return a
		})
		if err != nil {
			_ = tx.Rollback()
			return rep, fmt.Errorf("swapping the checker chances of position %d: %w", id, err)
		}
		if wrote {
			swapped++
		}
	}
	if err := tx.Commit(); err != nil {
		return rep, err
	}
	rep.Swapped = swapped
	return rep, nil
}

func swapCheckerSides(m *domain.CheckerMove) {
	m.PlayerWinChance, m.OpponentWinChance = m.OpponentWinChance, m.PlayerWinChance
	m.PlayerGammonChance, m.OpponentGammonChance = m.OpponentGammonChance, m.PlayerGammonChance
	m.PlayerBackgammonChance, m.OpponentBackgammonChance = m.OpponentBackgammonChance, m.PlayerBackgammonChance
}
