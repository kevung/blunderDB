package assist

import (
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

// proposition is one play the decoder proposed, and what became of it.
type proposition struct {
	Match string `json:"match"`
	// Path is "assisted", corrected at each first error, or "full", never corrected.
	Path  string `json:"path"`
	Turn  int    `json:"turn"`
	Event int    `json:"event"`
	Wrong bool   `json:"wrong"`
	// Traits are traitNames', null where one does not apply.
	Traits []*float64 `json:"traits"`
}

func (d *decoder) proposition(at *walk, n, next *node) (out proposition) {
	_, changed := d.seenAlone(n, at.board, next)
	out.Event = n.step.event
	for _, v := range d.traitsOf(at, n.step, next, changed) {
		if math.IsNaN(v) {
			out.Traits = append(out.Traits, nil)
		} else {
			out.Traits = append(out.Traits, &v)
		}
	}
	return out
}

// played says whether the match has the play s says, at its event or one beside.
func (o *oracle) played(s step) bool {
	return slices.ContainsFunc(o.Sequence, func(it struct {
		Play    *int
		NewGame int
		Side    side
		Event   int
	}) bool {
		if it.Play == nil {
			return false
		}
		c := o.Plays[*it.Play]
		dice := c.Dice
		slices.Sort(dice[:])
		return c.Side == s.side && s.board == boardFrom(c.After) && max(c.Event-s.event, s.event-c.Event) <= 1 &&
			(c.Imposed || rolls[s.roll] == dice)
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
		a.proposed = func(at *walk, n, next *node, wrong bool) {
			add(d.proposition(at, n, next), "assisted", len(a.done), wrong)
		}
		a.run(t, d)
		if m.On != nil && !slices.Equal(a.done, interventionsOf(m.On.Interventions)) {
			t.Errorf("%d interventions, Python %d", len(a.done), len(m.On.Interventions))
		}
		both := []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}
		if err := settle(d, 0, both, false, func(at *walk, n, next *node) bool {
			if n.step.kind != newGame {
				add(d.proposition(at, n, next), "full", 0, !m.played(n.step))
			}
			return true
		}); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(struct {
			Names []string      `json:"names"`
			Plays []proposition `json:"plays"`
		}{traitNames[:], all})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, name+".json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	})
}
