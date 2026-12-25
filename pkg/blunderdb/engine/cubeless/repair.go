package cubeless

import (
	"math"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

const (
	// The labels blunderDB's engines sign their analyses with open thus; the
	// packages that define them carry the networks.
	gammonNetLabel = "gammonNet"
	grebeLabel     = "Grebe "
	hedgeHogLabel  = "HedgeHog"

	// provenWithin is how close a stored equity is to the one its chances make
	// when the score, the cube, the side and the table are the ones it was
	// computed with: the rounding of storage on both, and no more.
	provenWithin = 0.004
	// xgProvenWithin is the same for XG, which now and then keeps chances and
	// equity from two evaluations of the decision.
	xgProvenWithin = 0.02
	// pasteWithin is how far XG's own equity of a double may stand from the one
	// the no-double chances make: XG evaluates the double by itself.
	pasteWithin = 0.05
	// twiceWithin is the rounding of twice a stored equity.
	twiceWithin = 0.0011
)

// Row is what the library knows of the analysis to repair beside its blob.
type Row struct {
	Position *domain.Position
	// Table is the match equity table gammonNet valued the row with, nil the
	// built-in one; TableUnknown says the row does not tell it.
	Table        *engine.MET
	TableUnknown bool
	// AgeUnknown says a binary that wrote these equities right may have written
	// the row. One XG double in a few hundred is by chance twice the no-double
	// equity at a score: it is then left, as the trace of the fault it may not be.
	AgeUnknown bool
}

// Tables are the match equity tables of a library, by id: nil the one whose
// values do not read.
type Tables map[int64]*engine.MET

// Add parses source, the text of the table id.
func (t Tables) Add(id int64, source string) { t[id], _ = engine.ParseGnubgMET([]byte(source)) }

// Row is the row of pos, whose analysis is labelled rowEngine and names the
// table met (0: none, the built-in one). The name is gammonNet's while it is
// the row's engine; under another one an empty name may be a table dropped with
// the label (sqlshared.UpsertDropsMET), which only a library without a table
// settles.
func (t Tables) Row(pos *domain.Position, met int64, rowEngine string) Row {
	if met != 0 {
		return Row{Position: pos, Table: t[met], TableUnknown: t[met] == nil}
	}
	return Row{Position: pos, TableUnknown: len(t) > 0 && !strings.HasPrefix(rowEngine, gammonNetLabel)}
}

// Repair gives the cube analyses of a, stored before their cubeless equities
// were written right, the ones their chances make, and reports whether a
// changed. It touches an entry only where the entry itself proves what went
// wrong, so a second pass changes nothing:
//
//   - gammonNet, Grebe and an OGXM file's HedgeHog left both equities at zero;
//   - an XG file's answer to a double kept them on the doubler's side;
//   - an XG or gnubg file's equity of a double was the no-double one, or twice it.
//
// An equity already right is left as it is: a double priced to the rounding, as
// twice the no-double equity is at money, says nothing went wrong. So is an
// imported entry whose no-double equity is not the one its chances make: its score, its cube or its table is not the one supposed. So is
// an analysis pasted from XG, which states both equities itself; a position the
// user brought in may hold one under a file's name, and is only touched where
// XG cannot have written what it holds. BGBlitz values a match with a table of
// its own, which only the file tells.
func Repair(a *domain.PositionAnalysis, r Row) bool {
	if a == nil || r.Position == nil {
		return false
	}
	pasted := a.XGID != "" || strings.HasPrefix(a.AnalysisEngineVersion, engine.XGPasteVersionPrefix)
	changed := false
	each := func(d *domain.DoublingCubeAnalysis) {
		nd, double, ok := repaired(d, r, pasted)
		if !ok {
			return
		}
		nd, double = engine.RoundToMillipoint(nd), engine.RoundToMillipoint(double)
		if nd != d.CubelessNoDoubleEquity || double != d.CubelessDoubleEquity {
			d.CubelessNoDoubleEquity, d.CubelessDoubleEquity = nd, double
			changed = true
		}
	}
	if a.DoublingCubeAnalysis != nil {
		each(a.DoublingCubeAnalysis)
	}
	for i := range a.AllCubeAnalyses {
		each(&a.AllCubeAnalyses[i])
	}
	return changed
}

func repaired(d *domain.DoublingCubeAnalysis, r Row, pasted bool) (nd, double float64, ok bool) {
	nd, double = d.CubelessNoDoubleEquity, d.CubelessDoubleEquity
	money := r.Position.IsMoney()
	switch {
	case strings.HasPrefix(d.AnalysisEngine, grebeLabel), d.AnalysisEngine == hedgeHogLabel:
		if nd != 0 || double != 0 {
			return 0, 0, false
		}
		return Of(d, r.Position, nil)
	case strings.HasPrefix(d.AnalysisEngine, gammonNetLabel):
		if nd != 0 || double != 0 || r.TableUnknown && !money {
			return 0, 0, false
		}
		return Of(d, r.Position, r.Table)
	case d.AnalysisEngine == "BGBlitz":
		if !money || double != nd {
			return 0, 0, false
		}
		// A text export carries no chances.
		if n, b, ok := Of(d, r.Position, nil); ok && math.Abs(n-nd) <= provenWithin {
			return nd, b, true
		}
		return nd, 2 * nd, true
	case d.AnalysisEngine == "XG" && !pasted, d.AnalysisEngine == "GNUbg":
		return repairedImport(d, r)
	}
	return 0, 0, false
}

// Double is the cubeless equity of the double the chances of d, the cube
// analysis of pos, make: the one Repair writes. ok is false where they make none.
func Double(d *domain.DoublingCubeAnalysis, pos *domain.Position) (double float64, ok bool) {
	if xg := d.AnalysisEngine == "XG"; xg || d.AnalysisEngine == "GNUbg" {
		_, double, _, ok = priced(d, pos, xg)
	} else {
		_, double, ok = Of(d, pos, nil)
	}
	return engine.RoundToMillipoint(double), ok
}

func repairedImport(d *domain.DoublingCubeAnalysis, r Row) (nd, double float64, ok bool) {
	pos := r.Position
	stored := d.CubelessNoDoubleEquity
	xg := d.AnalysisEngine == "XG"
	computed, double, turned, ok := priced(d, pos, xg)
	if !ok {
		return 0, 0, false
	}
	former := d.CubelessDoubleEquity
	nd = stored
	if turned {
		nd, former = -stored, -former
	}
	within := provenWithin
	if xg {
		within = xgProvenWithin
	}
	if math.Abs(nd-computed) > within {
		return 0, 0, false
	}
	copied := former == nd || xg && !r.AgeUnknown && math.Abs(former-2*nd) <= twiceWithin
	// What the double is worth from the stored equity: a source rounds its own
	// chances finer than the ones it leaves.
	right := nd + double - computed
	if pos.IsMoney() {
		right = 2 * nd
	}
	same := twiceWithin
	if r.AgeUnknown {
		same = provenWithin
	}
	if !copied || math.Abs(former-right) <= same || xg && pos.IndividuallyImported && math.Abs(former-double) <= pasteWithin {
		return nd, former, turned
	}
	return nd, double, true
}

// priced is Of at the cube d's no-double equity was stated with. A checker play
// under a cube the opponent holds follows a double taken: its cube analysis is
// that of the double, one cube lower, and prices there even where both cubes
// make the same no-double equity. turned says the equity is the other side's: only an XG file's answer
// to a double can be.
func priced(d *domain.DoublingCubeAnalysis, pos *domain.Position, xg bool) (nd, double float64, turned, ok bool) {
	stored := d.CubelessNoDoubleEquity
	nd, double, ok = Of(d, pos, nil)
	if !ok {
		return 0, 0, false, false
	}
	if domain.IsResponsePosition(pos) {
		// Near zero both signs are within what the chances tell: only a double
		// copied from the no-double equity then says an earlier importer wrote it.
		turned = xg && math.Abs(stored+nd) < math.Abs(stored-nd) &&
			(math.Abs(stored-nd) > xgProvenWithin || d.CubelessDoubleEquity == stored && math.Abs(double-nd) > provenWithin)
		return nd, double, turned, true
	}
	if pos.DecisionType == domain.CheckerAction && pos.Cube.Value > 0 && pos.Cube.Owner == 1-pos.PlayerOnRoll {
		before := *pos
		before.Cube.Value--
		if n, b, ok := Of(d, &before, nil); ok && math.Abs(stored-n) < math.Abs(stored-nd)+provenWithin {
			nd, double = n, b
		}
	}
	return nd, double, false, true
}
