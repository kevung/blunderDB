package transcript

import (
	"math/bits"
	"slices"
)

// AssistReasonCubeValue is the Reason of a double and its take written to reach the
// cube value the user stated at the end of a game ([GestureCubeValue]). Nobody saw
// them, so they stay uncertain; and since the assistant never sees a double accepted,
// a batch of it neither replaces nor repeats them.
const AssistReasonCubeValue = "cubeValue"

// forStatedCube says whether a was written for a stated cube value.
func (a Action) forStatedCube() bool {
	return a.Assist != nil && a.Assist.Reason == AssistReasonCubeValue
}

// replaceable says whether a batch of the assistant replaces a: a Proposition wholly
// its own, and not one of the doubles a value stated by the user asked for.
func (a Action) replaceable() bool { return a.WhollyProposed() && !a.forStatedCube() }

// statedCubeWithdrawn is the slots [GestureAssistWithdraw] takes away among the doubles
// and takes written for a stated cube value: none when [at, to) holds another
// Proposition, otherwise those in it with the other half of their pair.
func statedCubeWithdrawn(actions []Action, at, to int) map[int]bool {
	gone := map[int]bool{}
	for i := at; i < to; i++ {
		switch a := actions[i]; {
		case a.Assist == nil:
		case !a.forStatedCube():
			return nil
		case a.Kind == KindDouble:
			gone[i] = true
			if i+1 < len(actions) && actions[i+1].forStatedCube() {
				gone[i+1] = true
			}
		default:
			gone[i] = true
			if i > 0 && actions[i-1].forStatedCube() {
				gone[i-1] = true
			}
		}
	}
	return gone
}

// statedCube is GestureCubeValue. The doubles that reach the value go as late in the
// game as the turns allow, each before the last roll of its doubler that leaves room
// for the ones after it: the positions nearest the end, where the cube weighs most,
// are played at the right value, the earlier ones at a lower one. The last double is
// the passing side's, so that the cube is the doubler's when he offers it; before a
// resignation, the winner's, the cube the resigning side's, or the other way round
// where the rules forbid that.
func statedCube(doc, out Document, g Gesture) (Document, error) {
	if g.Cube < 1 || g.Cube&(g.Cube-1) != 0 {
		return doc, badGesture("cube value %d is not a power of two", g.Cube)
	}
	if g.At < 0 || g.At >= len(out.Actions) {
		return doc, badGesture("no action %d in a document of %d actions", g.At, len(out.Actions))
	}
	out = commitCorrection(out)
	ann := Replay(out, 0)
	game := ann.Games[ann.Actions[g.At].GameIndex]
	end := game.Last
	last := out.Actions[end]
	answered := last.Kind == KindPass && g.At == end-1 && out.Actions[g.At].Kind == KindDouble
	if (last.Kind != KindPass && last.Kind != KindResign) || (g.At != end && !answered) {
		return doc, ErrNoGameEnd
	}

	// The doubles written for a value stated before are replaced, never the user's.
	kept := make([]Action, 0, len(out.Actions))
	for i, a := range out.Actions {
		if i < game.First || i >= end || !a.forStatedCube() {
			kept = append(kept, a)
		}
	}
	end -= len(out.Actions) - len(kept)
	out.Actions = kept
	out.Actions[end].accept(AcceptedOne)
	if last.Kind == KindPass && end > 0 && out.Actions[end-1].Kind == KindDouble {
		out.Actions[end-1].accept(AcceptedOne)
	}

	level := 1
	if last.Kind == KindResign {
		level = max(last.Level, 1)
	}
	ann = Replay(out, 0)
	game = ann.Games[ann.Actions[end].GameIndex]
	have := game.PointsWon / level
	if have < 1 || g.Cube < have {
		return doc, ErrCubeValue
	}
	k := bits.Len(uint(g.Cube/have)) - 1
	doublers := []int{last.Side}
	if last.Kind == KindResign {
		doublers = []int{opponent(last.Side), last.Side}
	}
	placed := false
	for _, lastDoubler := range doublers {
		if k == 0 {
			placed = true
			break
		}
		if actions, ok := doublesBefore(out, game.First, end, k, lastDoubler, g.Cube*level); ok {
			out.Actions = actions
			placed = true
			break
		}
	}
	if !placed {
		return doc, ErrCubeValue
	}
	end += 2 * k
	out.Touched, out.HasTouched = end, true
	out.Cursor, out.Entry, out.pendingBoard = end, nil, nil
	loadEntry(&out)
	out.HoldCursor = true
	return out, nil
}

// doublesBefore is doc's Actions with k doubles and takes written in the game whose
// first Action is first and whose end is end, the last double by lastDoubler, the
// sides alternating before it; ok is false when the turns do not leave room for them,
// when the Replay finds more of the game the rules forbid than before, or when the
// game does not end with points.
func doublesBefore(doc Document, first, end, k, lastDoubler, points int) (actions []Action, ok bool) {
	slots := make([]int, k)
	limit := end
	for j := k - 1; j >= 0; j-- {
		side := lastDoubler
		if (k-1-j)%2 == 1 {
			side = opponent(lastDoubler)
		}
		r := limit - 1
		for r > first && !(rolls(doc.Actions[r].Kind) && doc.Actions[r].Side == side) {
			r--
		}
		if r <= first {
			return nil, false
		}
		slots[j], limit = r, r
	}
	actions = slices.Clone(doc.Actions)
	for j := k - 1; j >= 0; j-- {
		r := slots[j]
		side := actions[r].Side
		var at *int64
		if ms, ok := repereOf(actions[r]); ok {
			at = &ms
		}
		actions = slices.Insert(actions, r,
			Action{Side: side, Kind: KindDouble, RollTickMS: at, Assist: &Assist{State: AssistUncertain, Reason: AssistReasonCubeValue}},
			Action{Side: opponent(side), Kind: KindTake, RollTickMS: at, Assist: &Assist{State: AssistUncertain, Reason: AssistReasonCubeValue}})
	}
	try := doc
	try.Actions = actions
	ann := Replay(try, 0)
	endAt := end + 2*k
	// Nothing of the game may break that did not before: a double the rules forbid, a
	// take of no double, a play the new cube makes no sense of.
	if inconsistencies(ann.Actions[first:endAt+1]) > inconsistencies(Replay(doc, 0).Actions[first:end+1]) {
		return nil, false
	}
	if game := ann.Games[ann.Actions[endAt].GameIndex]; !game.Finished || game.PointsWon != points {
		return nil, false
	}
	return actions, true
}

// inconsistencies counts those of infos.
func inconsistencies(infos []ActionInfo) int {
	n := 0
	for _, info := range infos {
		n += len(info.Inconsistencies)
	}
	return n
}
