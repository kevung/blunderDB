// Package former brings an analysis written under an earlier schema to what
// that schema's migration would have made of it. A migration reaches the rows
// of the library it opens; an analysis can also come in from outside them: a
// source database, a trash entry, a peer's change, a JSON stream. Each carries
// the schema version it was written under, and goes through Analysis once.
package former

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
)

// unstamped is the last schema a release wrote trash entries, changes and JSON
// records under without naming it.
const unstamped = "2.66.0"

var (
	// levelsRight is the first schema whose importers name XG's levels as XG
	// does.
	levelsRight = [3]int{2, 68, 0}
	// cubelessRight is the first schema whose cube analyses hold the cubeless
	// equities of the player on roll, the double's priced at its stake.
	cubelessRight = [3]int{2, 69, 0}
)

// Source is where an analysis comes from.
type Source struct {
	// Version is the schema it was written under. One that does not parse is
	// taken as current: nothing is rewritten on a guess.
	Version string
	// Tables are the match equity tables it may be valued with, MET the one it
	// names.
	Tables cubeless.Tables
	MET    int64
	// ageUnknown says Version is a guess the analysis does not prove.
	ageUnknown bool
}

// Stamp reads the version an entry carries: none, and a release that did not
// write it did.
func Stamp(version string) string {
	if version == "" {
		return unstamped
	}
	return version
}

// Analysis gives a, the analysis of pos, the XG level names and the cubeless
// equities the migration of its source would give it, and reports whether a
// changed.
func Analysis(pos *domain.Position, a *domain.PositionAnalysis, src Source) bool {
	if a == nil {
		return false
	}
	changed := false
	if Before(src.Version, levelsRight) {
		changed = engine.NameXGLevels(a, pos.IndividuallyImported)
	}
	return repairCubeless(pos, a, src) || changed
}

// Relayed is Analysis for a change or a record another library sends,
// src.Version being the stamp it carries. Without one the sender is of an
// earlier release, but the values may not be: it hands on, unstamped, what a
// current library gave it. What earlier importers wrote of XG is then rewritten
// only where the analysis proves their hand: its date, or one XG entry no
// current importer writes, a bare level code or a wrong cubeless equity.
// Another engine's entry proves nothing: the sender may have added it beside.
// What stays unproven is Doubtful.
//
// held is what the receiver holds of pos, nil for nothing: what the upgrade
// guesses does not contradict it (echo).
func Relayed(pos *domain.Position, a, held *domain.PositionAnalysis, src Source) bool {
	if a == nil {
		return false
	}
	raw := clone(a)
	changed := relayed(pos, a, src)
	if held == nil || !Upgrades(src.Version) {
		return changed
	}
	echo(pos, a, raw, held)
	return !reflect.DeepEqual(a, raw)
}

// Upgrades reports whether Relayed may change an analysis stamped version.
func Upgrades(version string) bool { return version == "" || Before(version, cubelessRight) }

func relayed(pos *domain.Position, a *domain.PositionAnalysis, src Source) bool {
	if src.Version != "" {
		return Analysis(pos, a, src)
	}
	src.Version = unstamped
	if provenByDate(a.LastModifiedDate) || xgProves(pos, a) {
		return Analysis(pos, a, src)
	}
	src.ageUnknown = true
	return repairCubeless(pos, a, src)
}

// xgProves reports whether an XG entry of a is one only an earlier importer
// writes.
func xgProves(pos *domain.Position, a *domain.PositionAnalysis) bool {
	probe := clone(a)
	// Asked to spare "XG Roller", it renames the bare codes alone.
	if engine.NameXGLevels(probe, true) {
		return true
	}
	for _, d := range cubesOf(probe) {
		one := domain.PositionAnalysis{XGID: a.XGID, AnalysisEngineVersion: a.AnalysisEngineVersion, DoublingCubeAnalysis: d}
		if d.AnalysisEngine == "XG" && cubeless.Repair(&one, cubeless.Row{Position: pos, AgeUnknown: true}) {
			return true
		}
	}
	return false
}

func repairCubeless(pos *domain.Position, a *domain.PositionAnalysis, src Source) bool {
	if !Before(src.Version, cubelessRight) {
		return false
	}
	label, _, _ := engine.AnalysisProvenance(a)
	row := src.Tables.Row(pos, src.MET, label)
	row.AgeUnknown = src.ageUnknown
	return cubeless.Repair(a, row)
}

// Before reports whether the schema version v ("MAJOR.MINOR.PATCH") is older
// than ref; false when v does not parse.
func Before(v string, ref [3]int) bool {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return false
		}
		if n != ref[i] {
			return n < ref[i]
		}
	}
	return false
}
