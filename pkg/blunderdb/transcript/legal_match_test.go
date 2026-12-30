package transcript

import (
	"math/rand"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// playLegalMatch types a whole match of legal Actions through the panel's gestures:
// opening rolls in player order, plays picked or entered by their steps, dances,
// doubles answered both ways in and out of the Crawford game. Nothing it records
// breaks a rule, so a Replay must find no Inconsistency in it.
//
// Typing a match replays the whole document at every gesture, the longest part of
// the tests that need one, so each match is typed once per run and shared: callers
// read its Doc and clone what they change.
func playLegalMatch(t *testing.T, seed int64, length int) *Editor {
	t.Helper()
	legalMatchesMu.Lock()
	defer legalMatchesMu.Unlock()
	key := [2]int64{seed, int64(length)}
	if ed, ok := legalMatches[key]; ok {
		return ed
	}
	ed := typeLegalMatch(t, seed, length)
	legalMatches[key] = ed
	return ed
}

var (
	legalMatchesMu sync.Mutex
	legalMatches   = map[[2]int64]*Editor{}
)

func typeLegalMatch(t *testing.T, seed int64, length int) *Editor {
	t.Helper()
	rng := rand.New(rand.NewSource(seed))
	ed := NewEditor(New(length))
	apply := func(g Gesture) {
		t.Helper()
		if err := ed.Apply(g); err != nil {
			t.Fatalf("seed %d, %s: %v", seed, g.Kind, err)
		}
	}
	roll := func() (int, int) { return rng.Intn(6) + 1, rng.Intn(6) + 1 }
	for turns := 0; turns < 4000; turns++ {
		ann := ed.Replay(len(ed.Doc.Actions))
		if ann.Finished {
			return ed
		}
		next := ann.Next
		if next.GameStart {
			d1, d2 := roll()
			for d1 == d2 {
				d1, d2 = roll()
			}
			apply(die(d1))
			apply(die(d2))
		} else {
			cube := next.Position.Cube
			mayDouble := !next.Crawford && (cube.Owner == domain.None || cube.Owner == next.Side) && cube.Value < 6
			if next.Expects == KindChecker && mayDouble && rng.Intn(8) == 0 {
				apply(Gesture{Kind: GestureDouble})
				if rng.Intn(3) == 0 {
					apply(Gesture{Kind: GesturePass})
					continue
				}
				apply(Gesture{Kind: GestureTake})
			}
			d1, d2 := roll()
			apply(die(d1))
			apply(die(d2))
		}
		cands := Candidates(ed.Doc)
		if len(cands) == 0 {
			apply(Gesture{Kind: GestureDance})
			continue
		}
		pick := rng.Intn(len(cands))
		if rng.Intn(2) == 0 {
			apply(candidate(pick))
		} else {
			steps := make([]domain.CheckerStep, len(cands[pick].Steps))
			for i, s := range cands[pick].Steps {
				steps[i] = domain.CheckerStep{From: s.From, To: s.To}
			}
			apply(Gesture{Kind: GestureEnterPlay, Steps: steps})
		}
		apply(confirm())
	}
	t.Fatalf("seed %d: the match did not end", seed)
	return ed
}

// borneOffMatch is the first one-point legal match won by its last checker borne off.
func borneOffMatch(t *testing.T) Document {
	t.Helper()
	for seed := int64(1); ; seed++ {
		doc := playLegalMatch(t, seed, 1).Doc
		if doc.Actions[len(doc.Actions)-1].Kind == KindChecker {
			return doc.clone()
		}
	}
}

func requireConsistent(t *testing.T, seed int64, what string, ann Annotated) {
	t.Helper()
	for i, info := range ann.Actions {
		for _, f := range info.Inconsistencies {
			a := ann.Document.Actions[i]
			t.Fatalf("seed %d, %s: Action %d (%s side %d dice %v) marked %s: %s",
				seed, what, i, a.Kind, a.Side, a.Dice, f.Kind, f.Detail)
		}
	}
}

// TestLegalMatchHasNoInconsistency: a rule that marks a legal match is a false
// alarm. Each match replays the whole document at every die (quadratic), so three
// short ones run here, the matches the other tests share, and
// FuzzTranscriptGestures explores the rest. Between them: a game won by the last
// checker borne off, games passed, doubles taken and redoubled, a Crawford game,
// dances.
func TestLegalMatchHasNoInconsistency(t *testing.T) {
	if testing.Short() {
		t.Skip("plays whole matches through the gestures")
	}
	for _, m := range []struct {
		seed   int64
		length int
	}{{2, 1}, {7, 3}, {8, 2}} {
		seed, length := m.seed, m.length
		ed := playLegalMatch(t, seed, length)
		requireConsistent(t, seed, "typed", ed.Replay(0))
		requireConsistent(t, seed, "replayed in full", Replay(ed.Doc, 0))

		swapped, err := Apply(ed.Doc, Gesture{Kind: GestureSwapPlayers})
		if err != nil {
			t.Fatal(err)
		}
		requireConsistent(t, seed, "players swapped", Replay(swapped, 0))
	}
}
