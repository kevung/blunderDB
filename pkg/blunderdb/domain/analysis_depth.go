package domain

import (
	"strconv"
	"strings"
)

// AnalysisDepthRank orders the free-text depth labels the importers write
// into CheckerMove.AnalysisDepth and CubeDecision.AnalysisDepth, so that
// "the deeper analysis wins" on a merge is decided numerically. The labels
// come from three sources with one shape each: "N-ply" (XG, gnuBG, BGF and
// gammonNet), "Book" / "XG Roller" / "XG Roller+" / "XG Roller++" / "Rollout"
// (XG's codes 998–1002 and 100, see ingest.translateAnalysisDepth), and a bare integer for a gnuBG depth
// the parser did not recognise. Comparing the strings themselves would put
// "2-ply" above "10-ply".
//
// Grebe's levels are names, "Quick" and "Smart": they rank as the depth their
// checker plays are searched at in contact, 1 and 2 plies, so that a bare
// 0-ply of another engine does not hide them in a merged view. "Instant" is its
// 0-ply, which is shown and never stored.
//
// The rank is monotonic in strength: plies first, then XG's book and
// rollouts (which XG itself numbers above every ply), then an explicit
// rollout label. An empty or unknown label ranks lowest, so a labelled
// analysis always wins over an unlabelled one and two unknown labels tie —
// and on a tie the caller keeps its own preference (the incoming move).
//
// The ranks from the book up are stored (analysis.analysis_depth) and
// compared in SQL (the `ad:` search filter): changing one takes a migration.
func AnalysisDepthRank(label string) int {
	s := strings.TrimSpace(label)
	if s == "" {
		return -1
	}
	if n, ok := strings.CutSuffix(s, "-ply"); ok {
		if v, err := strconv.Atoi(n); err == nil && v >= 0 {
			return v
		}
		return -1
	}
	if n, named := namedDepth(s); named {
		return n
	}
	switch strings.ToLower(s) {
	case "book":
		return DepthRankBook
	case "xg roller":
		return DepthRankXGRoller
	case "xg roller+":
		return 101
	case "xg roller++":
		return 102
	}
	if strings.Contains(strings.ToLower(s), "rollout") {
		return 200
	}
	if v, err := strconv.Atoi(s); err == nil && v >= 0 {
		return v
	}
	return -1
}

// The ranks the `ad:book` and `ad:rollout` filters compare with: the opening
// book, and the shallowest evaluation XG plays out.
const (
	DepthRankBook     = 99
	DepthRankXGRoller = 100
)

// AnalysisDepthText is how a stored depth label is shown, beside its engine's
// name: a level that is a name as the plies it ranks at, "2-ply" for "Smart",
// any other label as it is. What is stored stays the label. The frontend's
// double is utils/depthLabel.js.
func AnalysisDepthText(label string) string {
	if n, named := namedDepth(label); named {
		return strconv.Itoa(n) + "-ply"
	}
	return label
}

func namedDepth(label string) (plies int, named bool) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "instant":
		return 0, true
	case "quick":
		return 1, true
	case "smart":
		return 2, true
	}
	return 0, false
}
