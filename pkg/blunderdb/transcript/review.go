package transcript

import (
	"slices"
)

// ReviewReason says why the review by exception stops on an Action: the user
// looks only at these, and the rest is accepted in bulk once they are done.
type ReviewReason string

const (
	// ReviewDoubtful is a Proposition the assistant is not sure of (check or
	// uncertain).
	ReviewDoubtful ReviewReason = "doubtful"
	// ReviewHole is a turn missing before the Action ([DoubleTurn]).
	ReviewHole ReviewReason = "hole"
	// ReviewScore is a game whose declared score does not follow from the games
	// before it ([ScoreMismatch]).
	ReviewScore ReviewReason = "score"
	// ReviewSilence is a Proposition whose roll comes long after the Action before
	// it, in the video, where its side could double: a double and its answer that
	// nobody wrote take that time.
	ReviewSilence ReviewReason = "silence"
)

// A roll follows the previous play within seconds; a double, a take and the
// thought before them last tens of seconds. The gap must be long in itself and
// long against this video's own pace, which a slow player or a commentated
// recording stretches.
const (
	silenceMinMS  = 20_000
	silenceFactor = 3
)

// ReviewItem is one Action of the review by exception, with the reasons it is
// one. It is Done once the user took the Action as his: accepted on its own,
// typed or corrected. A hole or a score that does not follow stays on the Action
// after that, as an Inconsistency the transcript shows, but the review does not
// stop there again. Done items stay in the list so that the review reads as a
// progress, « 3 / 17 », and not as a count that shrinks under the user.
type ReviewItem struct {
	Index   int            `json:"index"`
	Reasons []ReviewReason `json:"reasons,omitempty"`
	Done    bool           `json:"done,omitempty"`
}

// Pending says the item is still to look at.
func (r ReviewItem) Pending() bool { return !r.Done }

// Review lists the review items of an annotated document, in document order.
// It is computed on demand, off the incremental Replay that a decoding runs at
// every batch.
func Review(ann Annotated) []ReviewItem { return reviewOf(ann) }

// reviewOf lists the review items of an annotated document, in document order.
func reviewOf(ann Annotated) []ReviewItem {
	actions := ann.Document.Actions
	silent := silences(ann)
	var out []ReviewItem
	for i := range ann.Actions {
		if i >= len(actions) {
			break
		}
		var reasons []ReviewReason
		a := actions[i]
		if a.Assist != nil && a.Assist.State != AssistSure {
			reasons = append(reasons, ReviewDoubtful)
		}
		for _, inc := range ann.Actions[i].Inconsistencies {
			switch inc.Kind {
			case DoubleTurn:
				reasons = appendOnce(reasons, ReviewHole)
			case ScoreMismatch:
				reasons = appendOnce(reasons, ReviewScore)
			}
		}
		if silent[i] {
			reasons = append(reasons, ReviewSilence)
		}
		taken := a.Verified()
		if len(reasons) > 0 || a.Provenance() == ProvenanceAcceptedOne {
			out = append(out, ReviewItem{Index: i, Reasons: reasons, Done: taken})
		}
	}
	return out
}

func appendOnce(reasons []ReviewReason, r ReviewReason) []ReviewReason {
	if slices.Contains(reasons, r) {
		return reasons
	}
	return append(reasons, r)
}

// silences marks the Propositions whose roll comes after a long silence. Only a
// Proposition is suspected: what the user typed or accepted on its own, he
// watched. The gap runs from the previous Action's last Repère to this one's
// first, within a game, and only where a double could have come between them.
func silences(ann Annotated) map[int]bool {
	type gap struct {
		index int
		ms    int64
	}
	var gaps []gap
	for i := 1; i < len(ann.Actions) && i < len(ann.Document.Actions); i++ {
		cur, prev := ann.Actions[i], ann.Actions[i-1]
		if cur.GameIndex != prev.GameIndex || !rolls(cur.Kind) || !rolls(prev.Kind) {
			continue
		}
		start, end := firstRepere(cur), lastRepere(prev)
		if start == nil || end == nil || *start < *end {
			continue
		}
		gaps = append(gaps, gap{i, *start - *end})
	}
	if len(gaps) == 0 {
		return nil
	}
	sorted := make([]int64, len(gaps))
	for i, g := range gaps {
		sorted[i] = g.ms
	}
	slices.Sort(sorted)
	median := sorted[len(sorted)/2]
	out := map[int]bool{}
	for _, g := range gaps {
		if g.ms < silenceMinMS || g.ms < silenceFactor*median {
			continue
		}
		if ann.Document.Actions[g.index].Assist != nil && ann.Actions[g.index].MayDouble {
			out[g.index] = true
		}
	}
	return out
}

func firstRepere(i ActionInfo) *int64 {
	if i.RollTickMS != nil {
		return i.RollTickMS
	}
	return i.TickMS
}

func lastRepere(i ActionInfo) *int64 {
	if i.TickMS != nil {
		return i.TickMS
	}
	return i.RollTickMS
}

// ReviewPendingBefore says whether a Proposition before slot to is still to
// look at: what a bulk acceptance of the rest must not take for looked at.
func ReviewPendingBefore(ann Annotated, to int) bool {
	for _, r := range reviewOf(ann) {
		if r.Index < to && r.Pending() && ann.Document.Actions[r.Index].Assist != nil {
			return true
		}
	}
	return false
}
