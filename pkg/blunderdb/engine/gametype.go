package engine

import "github.com/kevung/blunderdb/pkg/blunderdb/domain"

// Game-type classification: the plan of play a position stands in, for the
// side on roll, derived from the board alone, stored in an indexed column,
// recomputed by `blunderdb repair`, never editable.
//
// Three boundaries are gnubg's own (sourced in
// docs/recherche/P5-classification-type-de-jeu.md): game over, race
// (domain.MatchesNoContact), and "crashed" (at most six checkers outside the
// side's points 1 and 2). Everything else is a CONVENTION — the literature has
// no numeric thresholds and no standard to validate against — so every
// unsourced threshold is a named, versioned constant and the rules are
// published in the documentation.
//
// One label, not several with an ambiguity flag (P5 §D): the rules are ordered
// from most specific to most general so a position matching two gets the more
// informative one (a backgame that is also a holding game is a backgame).
// Where that order is a judgement rather than a deduction, the rule says so.

// GameTypeRulesVersion names the calibration of the unsourced thresholds
// below. It is bumped whenever one of them changes, so a label stored by an
// older version can be told apart from one this version would produce.
const GameTypeRulesVersion = "heuristique_v2"

const (
	// CrunchActiveCheckersMax is gnubg's CLASS_CRASHED threshold, SOURCED:
	// "you have at most 6 checkers not on points 1 or 2" (Joseph Heled,
	// on the bug-gnubg list).
	CrunchActiveCheckersMax = 6
)

// ClassifyGameType returns the plan of play of the side on roll.
func ClassifyGameType(p *domain.Position) domain.GameType {
	if p == nil {
		return domain.TypeUnknown
	}
	// Everything below is written from Black's point of view — Black moves
	// 24→1, its home is 1..6, the opponent's home is 19..24 — and White is
	// classified by mirroring the board. One set of rules, read once.
	b := p.Board
	if p.PlayerOnRoll == domain.White {
		b = mirrorBoard(&p.Board)
	}
	return classifyForBlack(&b)
}

func classifyForBlack(b *domain.Board) domain.GameType {
	// R1 — over. SOURCED (gnubg CLASS_OVER).
	if b.Bearoff[0] >= 15 || b.Bearoff[1] >= 15 {
		return domain.TypeOver
	}

	// R2 — race. SOURCED (gnubg CONTACT/RACE): the rearmost checkers crossed.
	if noContact(b) {
		return domain.TypeRace
	}

	// R3 — bear-in against contact. The mover is bringing checkers home while
	// the opponent still holds an anchor in the mover's home board: the plan
	// is not "bear off", it is "bear in without leaving a shot".
	if backmost(b, domain.Black) <= 6 && hasAnchorIn(b, domain.White, 1, 6) {
		return domain.TypeBearIn
	}

	// R4 — crunch. SOURCED (gnubg CLASS_CRASHED). Tested BEFORE the anchor
	// rules on purpose: a side with six active checkers has no plan left but
	// its timing, whatever anchors it still holds.
	if activeCheckers(b, domain.Black) <= CrunchActiveCheckersMax {
		return domain.TypeCrunch
	}

	// R5 — backgame. SOURCED concept: two or more anchors in the opponent's
	// home board (USBGF, Magriel). The convention P5 records is applied here:
	// a second anchor OUTSIDE the opponent's home board does not make a
	// backgame, it leaves a holding game.
	if anchorsIn(b, domain.Black, 19, 24) >= 2 {
		return domain.TypeBackgame
	}

	// Blitz, prime-vs-prime and ace-point game are not classified: measured
	// against judged positions their rules were wrong two times in five or
	// more (tasks/stats-plans-de-jeu/AUDIT.md), and a wrong name costs a study
	// plan more than no name. Their tokens stay readable in saved filters; the
	// positions they named classify as holding or contact.

	// R9 — holding, and mutual holding. SOURCED concept; the span of what
	// counts as a "high" anchor is P5's proposal (points 18..21 seen from the
	// holder), which is the golden point and its neighbours.
	blackHigh := anchorsIn(b, domain.Black, 18, 21)
	whiteHigh := anchorsIn(b, domain.White, 4, 7)
	if blackHigh >= 1 {
		if whiteHigh >= 1 {
			return domain.TypeMutualHolding
		}
		return domain.TypeHolding
	}

	// R10 — residual. P5 proposes "containment" here, which needs to know that
	// a checker was JUST hit; a position carries no such history (it is
	// identified by its board, and reached from many games), so the rule is
	// not written rather than written on a guess.
	return domain.TypeContact
}

// mirrorBoard turns White's position into Black's. Index i becomes 25−i, which
// maps the White bar (0) onto the Black bar (25), and the colours swap.
func mirrorBoard(b *domain.Board) domain.Board {
	var out domain.Board
	for i := 0; i <= domain.NumPoints+1; i++ {
		pt := b.Points[domain.NumPoints+1-i]
		switch pt.Color {
		case domain.Black:
			out.Points[i] = domain.Point{Checkers: pt.Checkers, Color: domain.White}
		case domain.White:
			out.Points[i] = domain.Point{Checkers: pt.Checkers, Color: domain.Black}
		default:
			out.Points[i] = domain.Point{Checkers: 0, Color: domain.None}
		}
	}
	out.Bearoff = [2]int{b.Bearoff[1], b.Bearoff[0]}
	return out
}

// noContact reports whether the rearmost checkers have crossed. Black's
// rearmost is its highest occupied point, White's is its lowest; once Black's
// is below White's, neither can be blocked or hit again.
func noContact(b *domain.Board) bool {
	return backmost(b, domain.Black) < backmost(b, domain.White)
}

// backmost is the point a side still has to travel from: Black's highest
// occupied point, White's distance expressed on the same axis (so the two are
// directly comparable). A checker on the bar is behind every point.
func backmost(b *domain.Board, color int) int {
	if color == domain.Black {
		if b.Points[domain.BlackBar].Checkers > 0 {
			return domain.NumPoints + 1
		}
		for i := domain.NumPoints; i >= 1; i-- {
			if b.Points[i].Checkers > 0 && b.Points[i].Color == domain.Black {
				return i
			}
		}
		return 0
	}
	if b.Points[domain.WhiteBar].Checkers > 0 {
		return 0
	}
	for i := 1; i <= domain.NumPoints; i++ {
		if b.Points[i].Checkers > 0 && b.Points[i].Color == domain.White {
			return i
		}
	}
	return domain.NumPoints + 1
}

// activeCheckers counts a side's checkers outside its own points 1 and 2 —
// gnubg's measure of how much freedom it has left. Borne-off checkers count as
// outside points 1 and 2, as in gnubg's rule: a side hit while bearing off has
// not crashed, it has checkers safely home.
func activeCheckers(b *domain.Board, color int) int {
	low, high := 3, domain.NumPoints+1 // Black: everything but 1, 2 and off
	if color == domain.White {
		low, high = 0, domain.NumPoints-2
	}
	n := b.Bearoff[color]
	for i := low; i <= high; i++ {
		if b.Points[i].Checkers > 0 && b.Points[i].Color == color {
			n += b.Points[i].Checkers
		}
	}
	return n
}

// anchorsIn counts the points in [from, to] where a side has two or more
// checkers — the definition of an anchor.
func anchorsIn(b *domain.Board, color, from, to int) int {
	n := 0
	for i := from; i <= to; i++ {
		if b.Points[i].Color == color && b.Points[i].Checkers >= 2 {
			n++
		}
	}
	return n
}

func hasAnchorIn(b *domain.Board, color, from, to int) bool {
	return anchorsIn(b, color, from, to) > 0
}
