package assist

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// traitsEnv names the folder the traits of every play of the campaign's matches go
// to, a file a match, which vision-proto's doubt/fit.py fits the map on. No part of the repository.
const traitsEnv = "BLUNDERDB_ASSIST_TRAITS"

// doubtsEnv names the folder of the maps fit.py fitted without each match, a file a
// match, that its replay by a trusting transcriber is judged with.
const doubtsEnv = "BLUNDERDB_ASSIST_DOUBTS"

// proposition is one play the decoder proposed, and what became of it.
type proposition struct {
	Match string `json:"match"`
	// Path is "assisted", corrected at each first error, "full", never corrected, or
	// "trusted", corrected where a play that is not sure is wrong.
	Path  string `json:"path"`
	Turn  int    `json:"turn"`
	Event int    `json:"event"`
	Wrong bool   `json:"wrong"`
	// Omitted says, on the "trusted" path, that something was done just before this play
	// that no play tells: it is right, what it follows is not. Without traits, it is the
	// end of a game.
	Omitted bool `json:"omitted,omitempty"`
	// Unsaid counts, on the "trusted" path, what was played after the last play shown:
	// nothing tells it. The record is no play, its State that of the last thing shown.
	Unsaid int   `json:"unsaid,omitempty"`
	State  Doubt `json:"state"`
	// Traits are traitNames', null where one does not apply.
	Traits []*float64 `json:"traits"`
}

func (d *decoder) proposition(j *judged) (out proposition) {
	_, _, other := d.seenAlone(&j.at, j.step, j.next)
	out.Event = j.step.event
	x := d.traitsOf(&j.at, j.step, j.next, other || j.changed)
	out.State, _ = d.doubtOf(&x)
	for _, v := range x {
		if math.IsNaN(v) {
			out.Traits = append(out.Traits, nil)
		} else {
			out.Traits = append(out.Traits, &v)
		}
	}
	return out
}

// find is the element of the match s says, at its event or one beside; -1 when none is.
func (o *oracle) find(s step) int {
	return slices.IndexFunc(o.Sequence, func(it struct {
		Play    *int
		NewGame int
		Side    side
		Event   int
	}) bool {
		if it.Play == nil {
			// The event a game starts before is read off the plays around it.
			return s.kind == newGame && s.side == it.Side && max(it.Event-s.event, s.event-it.Event) <= 2
		}
		c := o.Plays[*it.Play]
		dice := c.Dice
		slices.Sort(dice[:])
		return s.kind != newGame && c.Side == s.side && s.board == boardFrom(c.After) && max(c.Event-s.event, s.event-c.Event) <= 1 &&
			(c.Imposed || rolls[s.roll] == dice)
	})
}

// key orders the elements of the match by event, what happened before one coming first.
func (o *oracle) key(p int) int {
	it := o.Sequence[p]
	if it.Play == nil {
		return 2 * it.Event
	}
	c := o.Plays[*it.Play]
	if c.OnEvent {
		return 2*c.Event + 1
	}
	return 2 * c.Event
}

// trusted replays the transcription by someone who looks at the plays that are not
// sure, and at no other: a wrong one is corrected, as is one that something omitted
// comes before, and the decoder goes on from there;
// a sure one stays, wrong or not, and what follows is decoded on top of it.
func (a *assisted) trusted(t *testing.T, d *decoder, shown func(p proposition)) (corrected int) {
	t.Helper()
	i0, p, noNewGame := 0, 0, false
	last, games, beyond := Uncertain, 0, 0
	defer func() {
		unsaid := 0
		for ; p < len(a.Sequence); p++ {
			if a.Sequence[p].Play != nil {
				unsaid++
			}
		}
		if unsaid > 0 {
			shown(proposition{Event: len(d.dice), Turn: corrected, State: last, Unsaid: unsaid})
		}
		t.Logf("%d corrections, %d stops at a new game, %d past the end of the match, %d plays unsaid at the end, after one that is %s", corrected, games, beyond, unsaid, last)
	}()
	beam := []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}
	for {
		stopped := false
		if err := d.settle(context.Background(), i0, beam, noNewGame, eachStep(func(j *judged) bool {
			s := j.step
			found := a.find(s)
			omitted := found > p
			state := Uncertain // the end of the game before a new one is only supposed
			if s.kind != newGame {
				one := d.proposition(j)
				one.Turn, one.Wrong, one.Omitted = corrected, found < 0, omitted
				state = one.State
				shown(one)
			} else if omitted && found >= 0 {
				// The game ended on something no play tells; its end alone, supposed, is to look at.
				shown(proposition{Event: s.event, Turn: corrected, State: Uncertain, Omitted: true})
			}
			last = state
			if found >= 0 && !(omitted && state != Sure) {
				p = max(p, found+1)
				return true
			}
			if stopped = state != Sure; stopped {
				if s.kind == newGame {
					games++
				}
				return false
			}
			// It stands for what was played then, and hides what was before.
			here := 2 * s.event
			if s.kind == rolled {
				here++
			}
			for p < len(a.Sequence) && a.key(p) < here {
				p++
			}
			if p < len(a.Sequence) && a.key(p) == here {
				p++
			}
			return true
		})); err != nil {
			t.Fatal(err)
		}
		if !stopped || p >= len(a.Sequence) {
			if stopped {
				beyond++
			}
			return corrected
		}
		corrected++
		i0, beam, noNewGame = a.after(p, len(d.dice))
		if p++; i0 >= len(d.dice) {
			return corrected
		}
	}
}

func writePlays(t *testing.T, dir, name string, plays []proposition) {
	t.Helper()
	raw, err := json.Marshal(struct {
		Names []string `json:"names"`
		// Prior is the engine the plays were decoded with, that fit.py names in the map.
		Prior string        `json:"prior"`
		Plays []proposition `json:"plays"`
	}{traitNames[:], priorVersion, plays})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Writes the plays; it judges nothing.
func TestWholeMatches_TrustedWhereSure(t *testing.T) {
	out, maps := os.Getenv(traitsEnv), os.Getenv(doubtsEnv)
	if out == "" || maps == "" {
		t.Skipf("%s or %s is not set", traitsEnv, doubtsEnv)
	}
	was := fitted
	t.Cleanup(func() { fitted = was })
	eachMatch(t, func(t *testing.T, dir string) {
		name := filepath.Base(dir)
		fitted = doubtModel{}
		readJSON(t, filepath.Join(maps, name+".json"), &fitted)
		if fitted.Prior != priorVersion {
			t.Fatalf("a map fitted on the prior of %q, not of %s", fitted.Prior, priorVersion)
		}
		m := readMatch(t, dir)
		var all []proposition
		a := &assisted{match: m}
		corrected := a.trusted(t, m.decoder(true, sideBySide), func(p proposition) {
			p.Match, p.Path = name, "trusted"
			all = append(all, p)
		})
		t.Logf("%s: %d plays, %d corrections", name, len(all), corrected)
		writePlays(t, out, name+".trusted", all)
	})
}

// Writes the traits; it judges nothing.
func TestWholeMatches_TraitsOfEveryPlay(t *testing.T) {
	out := os.Getenv(traitsEnv)
	if out == "" {
		t.Skipf("%s is not set", traitsEnv)
	}
	eachMatch(t, func(t *testing.T, dir string) {
		var all []proposition
		m, name := readMatch(t, dir), filepath.Base(dir)
		d := m.decoder(true, sideBySide)
		add := func(p proposition, path string, turn int, wrong bool) {
			p.Match, p.Path, p.Turn, p.Wrong = name, path, turn, wrong
			all = append(all, p)
		}
		a := &assisted{match: m}
		a.proposed = func(j *judged, wrong bool) {
			add(d.proposition(j), "assisted", len(a.done), wrong)
		}
		a.run(t, d)
		both := []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}
		if err := d.settle(context.Background(), 0, both, false, eachStep(func(j *judged) bool {
			if j.step.kind != newGame {
				add(d.proposition(j), "full", 0, m.find(j.step) < 0)
			}
			return true
		})); err != nil {
			t.Fatal(err)
		}
		writePlays(t, out, name, all)
	})
}
