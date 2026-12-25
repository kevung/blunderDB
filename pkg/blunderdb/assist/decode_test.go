package assist_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist"
	"github.com/kevung/blunderdb/pkg/blunderdb/assist/assisttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// game is n random plays from the opening position, one every EveryMS.
func game(n int) (rolls []assisttest.Roll, plays []assist.Play) {
	rng := rand.New(rand.NewPCG(7, 1))
	pos := domain.InitializePosition()
	pos.DecisionType, pos.PlayerOnRoll = domain.CheckerAction, domain.White
	for i := range n {
		a := 1 + rng.IntN(5)
		pos.Dice = [2]int{a, a + 1 + rng.IntN(6-a)}
		p := assist.Play{Kind: assist.PlaySeen, Event: i, Side: pos.PlayerOnRoll, Dice: pos.Dice, After: pos.Board}
		if legal := domain.LegalMoves(&pos); len(legal) > 0 {
			p.After = legal[rng.IntN(len(legal))].Result.Board
		}
		rolls = append(rolls, assisttest.Roll{MS: int64(i+1) * assisttest.EveryMS, Dice: p.Dice, Before: pos.Board})
		pos.Board = p.After
		for k := range p.After.Points {
			if p.After.Points[k].Checkers == 0 {
				p.After.Points[k].Color = domain.None
			}
		}
		plays = append(plays, p)
		pos.PlayerOnRoll = 1 - pos.PlayerOnRoll
	}
	return rolls, plays
}

func newDecoder(t *testing.T, trace []byte, o assist.Options) *assist.Decoder {
	t.Helper()
	read, err := assist.ParseTrace(trace)
	if err != nil {
		t.Fatal(err)
	}
	if o.Each == nil {
		o.Each = assist.OnCores(cores.Process())
	}
	d, err := assist.NewDecoder(context.Background(), read, o)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func decode(t *testing.T, d *assist.Decoder, a assist.Anchor) (out []assist.Play) {
	t.Helper()
	if err := d.Decode(context.Background(), a, func(p []assist.Play) bool { out = append(out, p...); return true }); err != nil {
		t.Fatal(err)
	}
	return out
}

var atStart = assist.Anchor{Board: domain.InitializePosition().Board, Side: domain.None}

func same(t *testing.T, got, want []assist.Play) {
	t.Helper()
	for i := range min(len(got), len(want)) {
		g, w := got[i], want[i]
		if g.Kind != w.Kind || g.Event != w.Event || g.Side != w.Side || g.Dice != w.Dice || g.After != w.After {
			t.Fatalf("play %d: kind %d event %d side %d %v\n%v\nwant %d %d %d %v\n%v", i,
				g.Kind, g.Event, g.Side, g.Dice, g.After.Points, w.Kind, w.Event, w.Side, w.Dice, w.After.Points)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("%d plays, want %d", len(got), len(want))
	}
}

func TestDecode_WhatTheVideoShows(t *testing.T) {
	rolls, plays := game(12)
	for _, noPrior := range []bool{false, true} {
		d := newDecoder(t, assisttest.Trace(rolls), assist.Options{NoPrior: noPrior})
		got := decode(t, d, atStart)
		// No picture comes after the last play.
		same(t, got[:11], plays[:11])
		for i, p := range got {
			if p.Seen != nil {
				t.Errorf("no prior %v: play %d is said to look like another", noPrior, i)
			}
		}
	}
}

func TestDecode_FromACorrection(t *testing.T) {
	rolls, plays := game(12)
	d := newDecoder(t, assisttest.Trace(rolls), assist.Options{})
	got := decode(t, d, assist.Anchor{Event: 5, Board: rolls[5].Before, Side: plays[5].Side})
	same(t, got[:6], plays[5:11])
}

func TestDecode_ARollTheVideoHides(t *testing.T) {
	rolls, plays := game(12)
	hidden := assist.Span{FromMS: rolls[6].MS - 1000, ToMS: rolls[6].MS + assisttest.RollMS + 1000}
	d := newDecoder(t, assisttest.Trace(append(append([]assisttest.Roll{}, rolls[:6]...), rolls[7:]...), hidden), assist.Options{NoPrior: true})
	got := decode(t, d, atStart)
	want := append([]assist.Play{}, plays...)
	want[6].Kind = assist.PlayMissed
	want[6].Dice = got[6].Dice // a play says little of the roll it was made with
	for i := 7; i < len(want); i++ {
		want[i].Event--
	}
	same(t, got[:11], want[:11])
}

func TestDecode_ANewGame(t *testing.T) {
	rolls, plays := game(8)
	again, next := game(6)
	for i := range again {
		again[i].MS += 9 * assisttest.EveryMS
		next[i].Event += 8
	}
	d := newDecoder(t, assisttest.Trace(append(rolls, again...)), assist.Options{})
	got := decode(t, d, atStart)
	want := append(append([]assist.Play{}, plays...), assist.Play{Kind: assist.PlayNewGame, Event: 8, Side: next[0].Side, After: domain.InitializePosition().Board})
	want = append(want, next...)
	// The beam is chosen on the next picture: the last plays of a game are weighed by
	// the board already set up again.
	same(t, got[:6], want[:6])
	at := slices.IndexFunc(got, func(p assist.Play) bool { return p.Kind == assist.PlayNewGame })
	if at < 0 {
		t.Fatal("no new game")
	}
	same(t, got[at+1:at+6], want[9:14])
}

// The user set the board up and said who opens: the decoder does not start the game
// again to have the other side open, however much the pictures ask for it.
func TestDecode_NoNewGameWhereTheUserStartsOne(t *testing.T) {
	rolls, plays := game(6)
	d := newDecoder(t, assisttest.Trace(rolls), assist.Options{NoPrior: true})
	a := assist.Anchor{Board: rolls[0].Before, Side: 1 - plays[0].Side}
	for _, a.NewGame = range []bool{false, true} {
		got := decode(t, d, a)
		again := slices.ContainsFunc(got, func(p assist.Play) bool { return p.Kind == assist.PlayNewGame && p.Event == 0 })
		if again == a.NewGame {
			t.Errorf("a game started by the user %v: started again %v", a.NewGame, again)
		}
	}
}

func TestDecode_StopsWithItsContext(t *testing.T) {
	rolls, _ := game(12)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rounds := 0
	d := newDecoder(t, assisttest.Trace(rolls), assist.Options{Each: func(ctx context.Context, n int, unit func(int, *gammonnet.Searcher)) error {
		if rounds++; rounds == 3 {
			cancel()
		}
		return assist.OnCores(cores.Process())(ctx, n, unit)
	}})
	err := d.Decode(ctx, atStart, func([]assist.Play) bool { t.Error("a play was settled"); return true })
	if !errors.Is(err, context.Canceled) || rounds != 3 {
		t.Fatalf("%d rounds, then %v", rounds, err)
	}
}

func TestNewDecoder_RefusesAMirror(t *testing.T) {
	rolls, _ := game(3)
	read, err := assist.ParseTrace(assisttest.Trace(rolls))
	if err != nil {
		t.Fatal(err)
	}
	read.View.HomeRight = false
	if _, err := assist.NewDecoder(context.Background(), read, assist.Options{}); !errors.Is(err, assist.ErrNotOriented) {
		t.Fatalf("got %v", err)
	}
}
