package assist

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"testing"
	"time"
)

// intervention is one correction the transcriber makes: at which element of the
// match, what the decoder had wrong, in which game.
type intervention struct {
	at      int
	channel string
	game    int
}

const (
	channelEvent    = "evenement"
	channelGame     = "decoupage"
	channelDice     = "des"
	channelCheckers = "pions"
)

// assisted replays the transcription of a match with the decoder: a transcriber
// who corrects its first error each time, and lets it go on from there.
type assisted struct {
	*match
	done  []intervention
	waits []time.Duration
	// proposed, when set, receives every play the transcriber is shown up to its
	// first error, and whether it is that error. A game wrongly started is no play:
	// the first one after it takes the blame.
	proposed func(at *walk, n, next *node, wrong bool)
}

// settle judges the steps one behind the decoder, which only knows what a step
// is worth once it has the next: judged stops the decoding by returning false.
func settle(d *decoder, i0 int, beam []*hypothesis, noNewGame bool, judged func(at *walk, n, next *node) bool) error {
	at := walkFrom(i0, beam[0].board)
	var held *node
	stopped := false
	each := func(nodes []*node) bool {
		for _, next := range nodes {
			if held != nil {
				if stopped = !judged(&at, held, next); stopped {
					return false
				}
				at.take(held.step)
			}
			held = next
		}
		return true
	}
	err := d.run(context.Background(), i0, beam, noNewGame, each)
	if err == nil && !stopped {
		each([]*node{nil})
	}
	return err
}

// judge compares a settled step with element p of the match; "" when it is right.
func (a *assisted) judge(s step, p int) string {
	if p >= len(a.Sequence) {
		return channelEvent
	}
	it := a.Sequence[p]
	if it.Play == nil {
		if s.kind == newGame && s.side == it.Side {
			return ""
		}
		return channelGame
	}
	c := a.Plays[*it.Play]
	if s.kind == newGame {
		return channelGame
	}
	if s.side != c.Side {
		if c.First {
			return channelGame
		}
		return channelEvent
	}
	dice := c.Dice
	slices.Sort(dice[:])
	diceRight := c.Imposed || rolls[s.roll] == dice
	if diceRight && s.board == boardFrom(c.After) {
		return ""
	}
	if s.event != c.Event || (s.kind == rolled) != c.OnEvent {
		return channelEvent
	}
	if !diceRight {
		if c.OnEvent {
			return channelDice
		}
		return channelEvent
	}
	return channelCheckers
}

func boardFrom(cells []int) (b board) {
	for i, n := range cells {
		b[i] = int8(n)
	}
	return b
}

func (a *assisted) gameOf(p int) int {
	it := a.Sequence[min(p, len(a.Sequence)-1)]
	if it.Play == nil {
		return it.NewGame
	}
	return a.Plays[*it.Play].Game
}

// after is where the decoding goes on from once element p of the match, of n events, is known.
func (a *assisted) after(p, n int) (event int, beam []*hypothesis, noNewGame bool) {
	it := a.Sequence[p]
	if it.Play == nil {
		event = min(max(it.Event, 0), n)
		return event, []*hypothesis{startAt(event, openingBoard, it.Side)}, true
	}
	c := a.Plays[*it.Play]
	if event = c.Event; c.OnEvent {
		event++
	}
	event = min(event, n)
	return event, []*hypothesis{startAt(event, boardFrom(c.After), -c.Side)}, false
}

func (a *assisted) run(t *testing.T, d *decoder) {
	t.Helper()
	i0, p, noNewGame := 0, 0, false
	beam := []*hypothesis{startAt(0, openingBoard, player1), startAt(0, openingBoard, player2)}
	for p < len(a.Sequence) {
		wrong := ""
		start := time.Now()
		err := settle(d, i0, beam, noNewGame, func(at *walk, n, next *node) bool {
			if wrong == "" {
				wrong = a.judge(n.step, p)
			}
			play := n.step.kind != newGame
			if play && a.proposed != nil {
				a.proposed(at, n, next, wrong != "")
			}
			if wrong == "" {
				p++
				return true
			}
			return !play && a.proposed != nil
		})
		if err != nil {
			t.Fatal(err)
		}
		a.waits = append(a.waits, time.Since(start))
		if wrong == "" && p >= len(a.Sequence) {
			return
		}
		missing := channelEvent
		if p < len(a.Sequence) && a.Sequence[p].Play == nil {
			missing = channelGame
		}
		if wrong == "" {
			wrong = missing
		}
		a.done = append(a.done, intervention{p, wrong, a.gameOf(p)})
		if p >= len(a.Sequence) {
			return
		}
		i0, beam, noNewGame = a.after(p, len(d.dice))
		p++
		if i0 < len(d.dice) {
			continue
		}
		for ; p < len(a.Sequence); p++ {
			channel := channelEvent
			if a.Sequence[p].Play == nil {
				channel = channelGame
			}
			a.done = append(a.done, intervention{p, channel, a.gameOf(p)})
		}
	}
}

// interventionsOf reads Python's.
func interventionsOf(python [][3]any) (out []intervention) {
	for _, w := range python {
		out = append(out, intervention{int(w[0].(float64)), w[1].(string), int(w[2].(float64))})
	}
	return out
}

// assistedAside are the only replays that do not ask for Python's interventions: at are
// those Python does without.
var assistedAside = map[string]aside{
	"R1/off": {at: []int{9}, like: roundedAsPython},
}

func TestWholeMatches_AssistedAsWithPython(t *testing.T) {
	var all []time.Duration
	eachMatch(t, func(t *testing.T, dir string) {
		m := readMatch(t, dir)
		for _, prior := range []bool{true, false} {
			name, want := "off", m.Off
			if prior {
				name, want = "on", m.On
			}
			t.Run(name, func(t *testing.T) {
				if prior {
					t.Skip(noPythonPrior)
				}
				a := &assisted{match: m}
				a.run(t, m.decoder(prior, sideBySide))
				all = append(all, a.waits...)
				sort.Slice(a.waits, func(i, j int) bool { return a.waits[i] < a.waits[j] })
				n := len(a.waits)
				t.Logf("%d interventions; re-timings: median %v, 9th decile %v, longest %v", len(a.done),
					a.waits[n/2].Round(time.Millisecond), a.waits[n*9/10].Round(time.Millisecond), a.waits[n-1].Round(time.Millisecond))
				if status, err := os.ReadFile("/proc/self/status"); err == nil {
					t.Logf("most memory so far %s", regexp.MustCompile(`VmHWM:\s*(.*)`).FindSubmatch(status)[1])
				}
				if want == nil {
					t.Skip("Python has no count to compare with")
				}
				t.Logf("Python %d, %d with the cube", len(want.Interventions), len(want.Interventions)+want.Cubes)
				python := interventionsOf(want.Interventions)
				known, excepted := assistedAside[filepath.Base(dir)+"/"+name]
				got := slices.Clone(a.done)
				for _, i := range slices.Backward(known.at) {
					if i < len(got) {
						got = slices.Delete(got, i, i+1)
					}
				}
				if !slices.Equal(got, python) {
					t.Errorf("but for the known %v: %v, Python %v", known.at, a.done, python)
				}
				if !excepted {
					return
				}
				like, dice := known.like(m)
				as := &assisted{match: like}
				d := like.decoder(prior, sideBySide)
				if dice != nil {
					d.dice = dice
				}
				if as.run(t, d); !slices.Equal(as.done, python) {
					t.Errorf("given Python's input: %v, Python %v", as.done, python)
				}
			})
		}
	})
	if len(all) > 0 {
		slices.Sort(all)
		t.Logf("%d re-timings: median %v, 9th decile %v", len(all), all[len(all)/2], all[len(all)*9/10])
	}
}
