// Package former brings an analysis written under an earlier schema to what
// that schema's migration would have made of it. A migration reaches the rows
// of the library it opens; an analysis can also come in from outside them: a
// source database, a trash entry, a peer's change, a JSON stream. Each carries
// the schema version it was written under, and goes through Analysis once.
package former

import (
	"strconv"
	"strings"
	"time"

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
	// levelsRightSince is when no binary named XG's levels right yet: an
	// analysis last modified before can only hold the former names.
	levelsRightSince = time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)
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

// Relayed is Analysis for a change a peer sends, version being the stamp it
// carries. Without one the peer is of an earlier release, but the values may
// not be: it hands on, unstamped, what a current library gave it. An "XG
// Roller", right or wrong by who wrote it, is then renamed only where the
// analysis itself proves an earlier importer: its date, a bare level code, or
// cubeless equities no current library holds. Its table does not travel: the
// receiver files the analysis under the built-in one, which prices it here.
func Relayed(pos *domain.Position, a *domain.PositionAnalysis, version string) bool {
	if a == nil || version != "" {
		return Analysis(pos, a, Source{Version: version})
	}
	proven := a.LastModifiedDate.Before(levelsRightSince)
	changed := repairCubeless(pos, a, Source{Version: unstamped, ageUnknown: !proven})
	// Asked to spare "XG Roller", it renames the bare codes alone.
	bare := engine.NameXGLevels(a, true)
	if proven || changed || bare {
		return engine.NameXGLevels(a, pos.IndividuallyImported) || changed || bare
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
