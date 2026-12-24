package storage

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// XGPasteVersionPrefix opens the engine version the XG text parser writes; a
// match import writes "XG" instead, so the prefix tells a paste from an import.
const XGPasteVersionPrefix = engine.XGPasteVersionPrefix

// XGSideCase is one position an XG side repair (cube or checker moves)
// looked at closely: why it would be swapped, why it is left alone.
type XGSideCase struct {
	PositionID int64  `json:"positionId"`
	Reason     string `json:"reason"`
}

// XGCubeSidesReport is what RepairXGCubeSides found and, when applied, did.
//
// Candidates are the positions whose cube chances read from the wrong side;
// Swapped counts those actually rewritten (zero in a dry run). Ambiguous and
// FromMatch are never touched: the first because the chances do not say
// which side they belong to, the second because a match import wrote, or may
// have rewritten, the analysis on its own convention. Healthy counts the
// positions that carry the paste's signature and already read right.
type XGCubeSidesReport struct {
	Applied    bool         `json:"applied"`
	Candidates []XGSideCase `json:"candidates"`
	Ambiguous  []XGSideCase `json:"ambiguous"`
	FromMatch  []XGSideCase `json:"fromMatch"`
	Healthy    int          `json:"healthy"`
	Swapped    int          `json:"swapped"`
}

// cubeSide is how one cube entry's chances sit against its own cubeless
// no-double equity, which is always the player on roll's.
type cubeSide int

const (
	cubeSideRight cubeSide = iota
	cubeSideSwapped
	cubeSideUnclear
)

// cubeEquityFloor is XG's display resolution: an equity or a difference below
// it carries no sign.
const cubeEquityFloor = 0.0005

// classifyCubeSide reads the side of d's chances from two witnesses that
// must agree: who wins more often, and the cubeless money equity those
// chances make with their gammons and backgammons. A position can be won
// less than half the time and still be worth more than zero through its
// gammons, so one witness alone would swap sound rows; both opposing the
// no-double equity is a swap, both agreeing is sound, a split is unclear.
func classifyCubeSide(d *domain.DoublingCubeAnalysis) (cubeSide, string) {
	nd := d.CubelessNoDoubleEquity
	win := (d.PlayerWinChances - d.OpponentWinChances) / 100
	eq := win + (d.PlayerGammonChances-d.OpponentGammonChances)/100 +
		(d.PlayerBackgammonChances-d.OpponentBackgammonChances)/100
	desc := fmt.Sprintf("player %.2f%% vs opponent %.2f%%, cubeless no double %+.3f",
		d.PlayerWinChances, d.OpponentWinChances, nd)
	if math.Abs(nd) < cubeEquityFloor || math.Abs(win) < cubeEquityFloor || math.Abs(eq) < cubeEquityFloor {
		return cubeSideUnclear, desc + ": too close to even to tell the sides"
	}
	winAgrees := (win > 0) == (nd > 0)
	eqAgrees := (eq > 0) == (nd > 0)
	switch {
	case winAgrees && eqAgrees:
		return cubeSideRight, desc
	case !winAgrees && !eqAgrees:
		return cubeSideSwapped, desc
	default:
		return cubeSideUnclear, desc + ": win chances and gammons point opposite ways"
	}
}

func swapCubeSides(d *domain.DoublingCubeAnalysis) {
	d.PlayerWinChances, d.OpponentWinChances = d.OpponentWinChances, d.PlayerWinChances
	d.PlayerGammonChances, d.OpponentGammonChances = d.OpponentGammonChances, d.PlayerGammonChances
	d.PlayerBackgammonChances, d.OpponentBackgammonChances = d.OpponentBackgammonChances, d.PlayerBackgammonChances
}

// xgCubeEntries are the cube entries of an XG paste: those that name XG or
// no engine. Another engine's entries were never read through the parser.
func xgCubeEntries(a *domain.PositionAnalysis) []*domain.DoublingCubeAnalysis {
	var out []*domain.DoublingCubeAnalysis
	keep := func(d *domain.DoublingCubeAnalysis) {
		if d.AnalysisEngine == "" || strings.HasPrefix(d.AnalysisEngine, "XG") {
			out = append(out, d)
		}
	}
	if a.DoublingCubeAnalysis != nil {
		keep(a.DoublingCubeAnalysis)
	}
	for i := range a.AllCubeAnalyses {
		keep(&a.AllCubeAnalyses[i])
	}
	return out
}

// judgeXGCubeSides classifies every XG cube entry of a: unclear when one entry
// is, swapped when one is and none is unclear, right otherwise; with the
// reason to show.
func judgeXGCubeSides(a *domain.PositionAnalysis) (side cubeSide, reason string) {
	entries := xgCubeEntries(a)
	swapped := 0
	var first string
	for _, d := range entries {
		s, why := classifyCubeSide(d)
		if s == cubeSideUnclear {
			return cubeSideUnclear, why
		}
		if s == cubeSideSwapped {
			if swapped == 0 {
				first = why
			}
			swapped++
		}
	}
	if swapped == 0 {
		return cubeSideRight, ""
	}
	if swapped < len(entries) {
		first += fmt.Sprintf(" (%d of %d entries)", swapped, len(entries))
	}
	return cubeSideSwapped, first
}

// hasXGPasteSignature is what the parser wrote before it kept the player on
// roll as Player: an XG cube analysis pasted as text.
func hasXGPasteSignature(a *domain.PositionAnalysis) bool {
	return a != nil && strings.HasPrefix(a.AnalysisEngineVersion, XGPasteVersionPrefix) &&
		len(xgCubeEntries(a)) > 0
}

// RepairXGCubeSides finds the XG cube analyses pasted as text with O on roll
// whose winning, gammon and backgammon chances were stored on the wrong side
// — the parser once swapped Player and Opponent there, although XG writes a
// cube decision from the side of the player on roll, the convention storage
// and every reader share. The equities were never swapped and are the
// witness each entry is judged against (classifyCubeSide). The signature of
// such a paste: an engine version XG's text writes, a cube entry of XG, O on
// roll in the XGID it came with (pastedWithOOnRoll).
//
// A dry run (apply false) writes nothing. Applied, the swaps go through one
// transaction, each row judged again inside it, so a second pass finds
// nothing to swap: a repaired entry reads sound. Only the analysis rows
// themselves change; nothing records that the repair ran (ADR-0007).
//
// A position a match's move reaches is reported, never touched: the match
// import may have written or merged that analysis on its own reading.
func RepairXGCubeSides(ctx context.Context, st Storage, scope string, apply bool) (XGCubeSidesReport, error) {
	rep := XGCubeSidesReport{Applied: apply, Candidates: []XGSideCase{}, Ambiguous: []XGSideCase{}, FromMatch: []XGSideCase{}}

	var signed []int64
	for rec, err := range st.Analyses().WithEngine(ctx, scope, "") {
		if err != nil {
			return rep, err
		}
		if hasXGPasteSignature(rec.Analysis) {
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
		var onRollO []int64
		for _, p := range positions {
			if a := analyses[p.ID]; a != nil && pastedWithOOnRoll(a, &p) {
				onRollO = append(onRollO, p.ID)
			}
		}
		if len(onRollO) == 0 {
			continue
		}
		moves, err := st.Matches().MovesByPositions(ctx, scope, onRollO)
		if err != nil {
			return rep, err
		}
		for _, id := range onRollO {
			a := analyses[id]
			side, why := judgeXGCubeSides(a)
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
			if !hasXGPasteSignature(a) {
				return nil
			}
			if side, _ := judgeXGCubeSides(a); side != cubeSideSwapped {
				return nil
			}
			for _, d := range xgCubeEntries(a) {
				if s, _ := classifyCubeSide(d); s == cubeSideSwapped {
					swapCubeSides(d)
				}
			}
			return a
		})
		if err != nil {
			_ = tx.Rollback()
			return rep, fmt.Errorf("swapping the cube chances of position %d: %w", id, err)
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

// pastedWithOOnRoll tells whether O was on roll in the text XG wrote. Storage
// keeps a position from the side of its player on roll (player_on_roll = 0),
// so the stored row no longer says it; the XGID the paste came with does. A
// row without one is read as stored, which a database older than that
// normalisation still says.
func pastedWithOOnRoll(a *domain.PositionAnalysis, p *domain.Position) bool {
	if a.XGID != "" {
		x, err := domain.DecodeXGID(a.XGID)
		return err == nil && x.PlayerOnRoll == domain.White
	}
	return p.PlayerOnRoll == domain.White
}

func orSound(why string) string {
	if why == "" {
		return "chances read sound"
	}
	return why
}
