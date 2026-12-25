package database

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/duel"
)

// promptly bounds what must not wait for the Bot, wide enough for a loaded
// machine: the Bot of these tests never answers unless it is interrupted.
const promptly = 20 * time.Second

type sameSeed struct{}

func (sameSeed) Read(p []byte) (int, error) {
	copy(p, bytes.Repeat([]byte{4}, len(p)))
	return len(p), nil
}

// stuckBot is the 0-ply Bot, except that once armed its next answer lasts until
// it is interrupted.
type stuckBot struct {
	duel.Side
	mu      sync.Mutex
	entered chan struct{}
}

func (b *stuckBot) arm() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entered = make(chan struct{})
	return b.entered
}

func (b *stuckBot) Decide(ctx context.Context, d duel.Decision) (duel.Play, bool, error) {
	b.mu.Lock()
	entered := b.entered
	b.entered = nil
	b.mu.Unlock()
	if entered != nil {
		close(entered)
		<-ctx.Done()
		return duel.Play{}, false, ctx.Err()
	}
	return b.Side.Decide(ctx, d)
}

// useBot has db's Duels played by bot, on dice known in advance and a clock
// that stands still.
func useBot(t *testing.T, db *Database, bot *stuckBot) {
	t.Helper()
	db.duelMu.Lock()
	defer db.duelMu.Unlock()
	db.duelOn = db.store
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	db.duelSvc = duel.New(db.store, duel.Options{Rand: sameSeed{}, Now: func() time.Time { return now }, Sides: func(spec duel.SideSpec) (duel.Side, error) {
		side, err := duel.Resolve(spec)
		if err != nil || spec.Kind != duel.SideBot {
			return side, err
		}
		bot.Side = side
		return bot, nil
	}})
}

func beforeTheBot[T any](t *testing.T, what string, f func() (T, error)) T {
	t.Helper()
	type result struct {
		v   T
		err error
	}
	done := make(chan result, 1)
	go func() {
		v, err := f()
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("%s: %v", what, r.err)
		}
		return r.v
	case <-time.After(promptly):
		t.Fatalf("%s waited for the Bot", what)
	}
	panic("unreachable")
}

func firstAnswer(d duel.Decision) duel.Play {
	if d.Kind == duel.DecideCube {
		return duel.Play{Side: d.Side, Kind: duel.PlayRoll}
	}
	if d.Kind == duel.DecideAnswer {
		return duel.Play{Side: d.Side, Kind: duel.PlayTake}
	}
	return duel.Play{Side: d.Side, Kind: duel.PlayMove, Steps: domain.LegalMoves(&d.Position)[0].Steps}
}

// played is what a Duel shows of its course.
func played(t *testing.T, st *DuelState) string {
	t.Helper()
	out, err := json.Marshal(struct {
		Sheet any
		At    domain.Position
	}{st.Sheet.Document.Actions, st.State.Awaiting.Position})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

type stuckDuel struct {
	db     *Database
	path   string
	bot    *stuckBot
	before *DuelState      // the draft the Bot is thinking on
	play   duel.Play       // the player's decision, waiting for the Bot
	answer chan *DuelState // nil when the gesture was refused
	want   string          // the Duel once that decision is played
}

// thinkingDuel stops a Duel where the Bot is thinking.
func thinkingDuel(t *testing.T) *stuckDuel {
	t.Helper()
	d := &stuckDuel{db: NewDatabase(), path: filepath.Join(t.TempDir(), "lib.db"), bot: &stuckBot{}, answer: make(chan *DuelState, 1)}
	t.Cleanup(func() { _ = d.db.Close() })
	if err := d.db.SetupDatabase(d.path); err != nil {
		t.Fatalf("SetupDatabase: %v", err)
	}
	useBot(t, d.db, d.bot)
	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "A"}, {Kind: duel.SideBot, Level: "0-ply"}}
	st, err := d.db.CreateDuel(duel.Settings{MatchLength: 5, Sides: sides})
	if err != nil {
		t.Fatalf("CreateDuel: %v", err)
	}
	// The control: the same dice, the Bot never interrupted.
	control := newTestDB(t)
	useBot(t, control, &stuckBot{})
	ref, err := control.CreateDuel(duel.Settings{MatchLength: 5, Sides: sides})
	if err != nil {
		t.Fatalf("CreateDuel, control: %v", err)
	}
	for range 50 {
		play := firstAnswer(*st.State.Awaiting)
		if ref, err = control.PlayDuel(ref.State.ID, ref.State.Revision, play); err != nil {
			t.Fatalf("PlayDuel, control: %v", err)
		}
		entered := d.bot.arm()
		before := st
		answered := make(chan *DuelState, 1)
		go func() {
			after, _ := d.db.PlayDuel(before.State.ID, before.State.Revision, play)
			answered <- after
		}()
		select {
		case <-entered:
			d.before, d.play, d.want = before, play, played(t, ref)
			go func() { d.answer <- <-answered }()
			return d
		case st = <-answered:
			if st == nil || st.Conflict {
				t.Fatalf("PlayDuel = %+v", st)
			}
		case <-time.After(promptly):
			t.Fatal("PlayDuel never answered")
		}
	}
	t.Fatal("the Bot was never asked")
	return nil
}

func (d *stuckDuel) answered(t *testing.T) *DuelState {
	t.Helper()
	return beforeTheBot(t, "the interrupted gesture", func() (*DuelState, error) { return <-d.answer, nil })
}

// playsOn checks the Duel, resumed from the draft, plays as if never interrupted.
func (d *stuckDuel) playsOn(t *testing.T, st *DuelState) {
	t.Helper()
	if got, want := played(t, st), played(t, d.before); got != want {
		t.Fatalf("the draft changed:\n got %s\nwant %s", got, want)
	}
	after := beforeTheBot(t, "PlayDuel again", func() (*DuelState, error) {
		return d.db.PlayDuel(st.State.ID, st.State.Revision, d.play)
	})
	if got := played(t, after); after.Conflict || got != d.want {
		t.Fatalf("played after the interruption (conflict %v):\n got %s\nwant %s", after.Conflict, got, d.want)
	}
}

func TestDuelFacade_ThinkingBotHoldsNothing(t *testing.T) {
	d := thinkingDuel(t)
	pos := domain.InitializePosition()
	beforeTheBot(t, "a write", func() (int64, error) { return d.db.SavePosition(&pos) })
	beforeTheBot(t, "a read", d.db.ListDuels)
	select {
	case st := <-d.answer:
		t.Fatalf("the Bot answered early: %+v", st)
	default:
	}
	d.db.InterruptDuel()
	st := d.answered(t)
	if st == nil || !st.Conflict || st.State.Revision != d.before.State.Revision {
		t.Fatalf("interrupted PlayDuel = %+v; want the draft as it was, flagged", st)
	}
	d.playsOn(t, st)
}

func TestDuelFacade_SuspendWhileBotThinks(t *testing.T) {
	d := thinkingDuel(t)
	id := d.before.State.ID
	beforeTheBot(t, "SuspendDuel", func() (any, error) { return nil, d.db.SuspendDuel(id) })
	d.answered(t)
	list := beforeTheBot(t, "ListDuels", d.db.ListDuels)
	if len(list) != 1 || list[0].Open {
		t.Fatalf("ListDuels = %+v; want the Duel in suspense", list)
	}
	d.playsOn(t, beforeTheBot(t, "OpenDuel", func() (*DuelState, error) { return d.db.OpenDuel(id) }))
}

func TestDuelFacade_ForfeitWhileBotThinks(t *testing.T) {
	d := thinkingDuel(t)
	st := beforeTheBot(t, "ForfeitDuel", func() (*DuelState, error) {
		return d.db.ForfeitDuel(d.before.State.ID, d.before.State.Revision, 0)
	})
	if st.Conflict || st.State.Ended == nil || st.State.Ended.MatchID == 0 {
		t.Fatalf("ForfeitDuel = %+v; want its Match written", st)
	}
	d.answered(t)
	if list := beforeTheBot(t, "ListDuels", d.db.ListDuels); len(list) != 0 {
		t.Fatalf("a forfeited Duel leaves the list: %+v", list)
	}
}

func TestDuelFacade_CloseWhileBotThinks(t *testing.T) {
	d := thinkingDuel(t)
	beforeTheBot(t, "Close", func() (any, error) { return nil, d.db.Close() })
	d.answered(t)
	if err := d.db.OpenDatabase(d.path); err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	useBot(t, d.db, d.bot)
	d.playsOn(t, beforeTheBot(t, "OpenDuel", func() (*DuelState, error) { return d.db.OpenDuel(d.before.State.ID) }))
}

// Another library comes in while the Bot thinks: nothing of the Duel reaches it.
func TestDuelFacade_SwitchWhileBotThinks(t *testing.T) {
	d := thinkingDuel(t)
	beforeTheBot(t, "SetupDatabase", func() (any, error) {
		return nil, d.db.SetupDatabase(filepath.Join(t.TempDir(), "other.db"))
	})
	d.answered(t)
	if list := beforeTheBot(t, "ListDuels", d.db.ListDuels); len(list) != 0 {
		t.Fatalf("the library coming lists %+v; want none", list)
	}
	if err := d.db.OpenDatabase(d.path); err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	useBot(t, d.db, d.bot)
	d.playsOn(t, beforeTheBot(t, "OpenDuel", func() (*DuelState, error) { return d.db.OpenDuel(d.before.State.ID) }))
}
