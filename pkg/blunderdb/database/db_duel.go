package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/duel"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// Duels (ADR-0072, ADR-0073): a façade over duel.Service, the Arbiter the CLI
// and the daemon drive too. The desktop is one scope, "", and plays one Duel
// at a time; the Service remembers which one is open for as long as this
// library stays open.

// DuelState is what every Duel binding hands back: the Duel as the Arbiter
// sees it, and its match sheet for the Transcription's view.
type DuelState struct {
	State *duel.State          `json:"state"`
	Sheet transcript.Annotated `json:"sheet"`
	// Conflict: the draft moved under the gesture, which was NOT played; State
	// is the Duel as it now stands.
	Conflict bool `json:"conflict"`
}

// DuelOffer is what the creation form proposes.
type DuelOffer struct {
	Cadences  []duel.Cadence `json:"cadences"`
	BotLevels []string       `json:"botLevels"`
}

// ErrDuelNeedsLibrary refuses to record a Duel while no library is open:
// there is nowhere to write its Match.
var ErrDuelNeedsLibrary = errors.New("no database is open: a Duel is recorded only in an open database")

var errNoLibrary = errors.New("no database is currently open")

var errDuelLibraryLeft = errors.New("the database was closed or replaced while the Bot was thinking: nothing was played")

var errLibrarySwitching = errors.New("a database is being opened: play once it is")

// duelService returns the Arbiter over store, made on first use. Caller holds
// d.mu and duelMu; lock ORDER mu -> duelMu, and forgetDuels takes duelMu
// alone before mu.
//
// A Service made between forgetDuels and the replacement of the library is
// on the replaced store: it is recognised by its store and dropped, its open
// Duel naming a row of that library.
func (d *Database) duelService(store duel.Store) *duel.Service {
	if d.duelSvc != nil && d.duelOn != store {
		d.duelSvc = nil
	}
	if d.duelSvc == nil {
		d.duelSvc = duel.New(store, duel.Options{})
		d.duelOn = store
	}
	return d.duelSvc
}

// duelScratchStore returns the store a Duel is played in while no library is
// open — a game against the Bot needs none, only its draft does, and that
// draft lives in memory: no file, no database is made for it. It is made when
// create is set, nil otherwise. Caller holds duelMu.
func (d *Database) duelScratchStore(create bool) duel.Store {
	if d.duelScratch == nil && create {
		d.duelScratch = duel.NewMemory()
	}
	if d.duelScratch == nil {
		return nil
	}
	return d.duelScratch
}

// withDuels runs fn under the READ lock: the Service has its own lock and the
// store its own transactions. The read lock keeps the library from being closed
// or replaced, and excludes the legacy wrapper's writers, while the store is
// used; a gesture made under fn's ctx lets go of it while the Bot thinks, which
// may last seconds, and is refused if the library changed meanwhile.
//
// With no library open, fn runs on the in-memory scratch store, made only by
// a gesture that creates a Duel (create); scratch tells fn so, since nothing
// played there is ever written.
func (d *Database) withDuels(create bool, fn func(ctx context.Context, svc *duel.Service, scratch bool) error) error {
	d.mu.RLock()
	defer d.mu.RUnlock()
	// Between forgetDuels and the library coming in, d.db is still nil: a
	// scratch store made then would outlive the switch beside it.
	if create && d.db == nil {
		d.cancelMu.Lock()
		switching := d.replacing
		d.cancelMu.Unlock()
		if switching {
			return errLibrarySwitching
		}
	}
	d.duelMu.Lock()
	var store duel.Store = d.store
	scratch := false
	if d.db == nil || d.store == nil {
		s := d.duelScratchStore(create)
		if s == nil {
			d.duelMu.Unlock()
			return errNoLibrary
		}
		store, scratch = s, true
	}
	svc := d.duelService(store)
	d.duelMu.Unlock()
	gen := d.generation
	ctx := duel.WithOutside(context.Background(), func(compute func() error) error {
		if err := d.outsideLibrary(compute); err != nil {
			return err
		}
		if d.generation != gen {
			return errDuelLibraryLeft
		}
		return nil
	})
	return fn(ctx, svc, scratch)
}

// outsideLibrary runs compute without the read lock its caller holds.
func (d *Database) outsideLibrary(compute func() error) error {
	d.mu.RUnlock()
	defer d.mu.RLock()
	return compute()
}

// duelState runs a gesture that hands back a Duel. A gesture refused because
// the draft moved is answered with the Duel as it stands, flagged.
func (d *Database) duelState(id int64, create bool, fn func(context.Context, *duel.Service, bool) (*duel.State, error)) (*DuelState, error) {
	var st *duel.State
	err := d.withDuels(create, func(ctx context.Context, svc *duel.Service, scratch bool) (err error) {
		st, err = fn(ctx, svc, scratch)
		if errors.Is(err, storage.ErrConflict) {
			if fresh, ferr := svc.Get(ctx, "", id); ferr == nil {
				st = fresh
				return errConflictAnswered
			}
		}
		return err
	})
	if errors.Is(err, errConflictAnswered) {
		return &DuelState{State: st, Sheet: st.Sheet, Conflict: true}, nil
	}
	if err != nil {
		return nil, err
	}
	return &DuelState{State: st, Sheet: st.Sheet}, nil
}

var errConflictAnswered = errors.New("duel moved: answered with its fresh state")

// DuelOffer returns the named Cadences and the Bot's levels.
func (d *Database) DuelOffer() DuelOffer {
	return DuelOffer{Cadences: duel.NamedCadences(), BotLevels: append([]string(nil), duel.BotLevels...)}
}

// ListDuels returns the Duels in suspense, most recently played first.
func (d *Database) ListDuels() ([]duel.Summary, error) {
	var out []duel.Summary
	err := d.withDuels(false, func(ctx context.Context, svc *duel.Service, _ bool) (err error) {
		out, err = svc.List(ctx, "")
		return err
	})
	return out, err
}

// CreateDuel creates a Duel and opens it, the one at the board before going
// into suspense. A Start or a Cadence the rules refuse is an error naming why.
// With no library open, the Duel is played and thrown away at its end: one
// asked to be recorded is refused with ErrDuelNeedsLibrary.
func (d *Database) CreateDuel(set duel.Settings) (*DuelState, error) {
	st, err := d.duelState(0, set.DiscardAtEnd, func(ctx context.Context, svc *duel.Service, scratch bool) (*duel.State, error) {
		if scratch && !set.DiscardAtEnd {
			return nil, ErrDuelNeedsLibrary
		}
		st, err := svc.Create(ctx, "", set)
		if err == nil {
			err = d.takeBoard(ctx, svc, st)
		}
		return st, err
	})
	if errors.Is(err, errNoLibrary) {
		return nil, ErrDuelNeedsLibrary
	}
	return st, err
}

// OpenDuel resumes a Duel in suspense where it stopped, its clocks running
// again, and puts the one at the board in suspense.
func (d *Database) OpenDuel(id int64) (*DuelState, error) {
	return d.duelState(id, false, func(ctx context.Context, svc *duel.Service, _ bool) (*duel.State, error) {
		st, err := svc.Open(ctx, "", id)
		if err == nil {
			err = d.takeBoard(ctx, svc, st)
		}
		return st, err
	})
}

// InterruptDuel gives up the answer the Bot is computing, if any: the gesture
// that waits for it is answered with the draft as it stood. The webview calls
// it before a change of library, which its gestures hold off (HoldLibrary).
func (d *Database) InterruptDuel() {
	d.duelMu.Lock()
	svc := d.duelSvc
	d.duelMu.Unlock()
	if svc != nil {
		svc.Interrupt()
	}
}

// takeBoard puts st at the board and the Duel it replaces in suspense. The
// Arbiter lets several Duels be open at once; the desktop shows one, and the
// clocks of the one it left stand still. A Duel ended meanwhile has nothing
// to suspend, and an ended st leaves the board empty. A svc dropped meanwhile
// (forgetDuels) leaves the board alone: st names a row of the store it was on,
// not of the library now open.
func (d *Database) takeBoard(ctx context.Context, svc *duel.Service, st *duel.State) error {
	next := st.ID
	if st.Ended != nil {
		next = 0
	}
	d.duelMu.Lock()
	if d.duelSvc != svc {
		d.duelMu.Unlock()
		return nil
	}
	prev := d.duelBoard
	d.duelBoard = next
	d.duelMu.Unlock()
	if prev == 0 || prev == st.ID {
		return nil
	}
	if err := svc.Suspend(ctx, "", prev, 0); err != nil && !errors.Is(err, storage.ErrNotFound) {
		return err
	}
	return nil
}

// SuspendDuel puts the Duel in suspense, its clocks stopped.
func (d *Database) SuspendDuel(id int64) error {
	return d.withDuels(false, func(ctx context.Context, svc *duel.Service, _ bool) error {
		d.duelMu.Lock()
		if d.duelBoard == id {
			d.duelBoard = 0
		}
		d.duelMu.Unlock()
		return svc.Suspend(ctx, "", id, 0)
	})
}

// PlayDuel plays the player's decision on the open Duel, at the revision the
// panel last drew; the Bot answers in the same call.
func (d *Database) PlayDuel(id, revision int64, p duel.Play) (*DuelState, error) {
	return d.duelState(id, false, func(ctx context.Context, svc *duel.Service, _ bool) (*duel.State, error) {
		return svc.Play(ctx, "", id, revision, p)
	})
}

// FlagDuel has the Arbiter look at the awaited Side's clock.
func (d *Database) FlagDuel(id int64) (*DuelState, error) {
	return d.duelState(id, false, func(ctx context.Context, svc *duel.Service, _ bool) (*duel.State, error) {
		return svc.Flag(ctx, "", id)
	})
}

// StopDuel ends the Duel before its end: thrown away, nothing of it is
// written; kept, a money session's Match is written as it stands, and a match
// in points is refused (duel.Service.Stop). Without a library nothing is kept:
// the in-memory draft goes with the Duel.
func (d *Database) StopDuel(id, revision int64, keep bool) (*DuelState, error) {
	return d.duelState(id, false, func(ctx context.Context, svc *duel.Service, scratch bool) (*duel.State, error) {
		return svc.Stop(ctx, "", id, revision, keep && !scratch)
	})
}

// ForfeitDuel has side (0 player 1, 1 player 2) give the match up: the Duel
// ends, its Match written won by the other side.
func (d *Database) ForfeitDuel(id, revision int64, side int) (*DuelState, error) {
	return d.duelState(id, false, func(ctx context.Context, svc *duel.Service, _ bool) (*duel.State, error) {
		return svc.Forfeit(ctx, "", id, revision, side)
	})
}

// ContributeDuel records side's (0 player 1, 1 player 2) contribution to a
// Duel created with a combined seed; the last one in starts the dice.
func (d *Database) ContributeDuel(id, revision int64, side int, contribution string) (*DuelState, error) {
	return d.duelState(id, false, func(ctx context.Context, svc *duel.Service, _ bool) (*duel.State, error) {
		return svc.Contribute(ctx, "", id, revision, side, contribution)
	})
}

// GetMatchOrigin returns the origin of a Match played here — Start, revealed
// seed and its fingerprint, stop before the end, Cadence and overrun, Bot —
// nil when the Match was not played here, ErrNotFound when there is none.
func (d *Database) GetMatchOrigin(matchID int64) (*duel.Origin, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.db == nil || d.store == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	return duel.ReadOrigin(context.Background(), d.store, "", matchID)
}

// forgetDuels puts the Duel at the board in suspense and drops the Service
// when the handle is replaced or closed, BEFORE d.mu is taken for writing: its
// clocks stop with the library, and a Duel id of the previous library must
// not answer for the next one. Other open Duels of the library belong to
// whoever opened them and keep running. A Duel played without a library is
// thrown away with its in-memory store: it was never to be kept.
func (d *Database) forgetDuels() {
	d.duelMu.Lock()
	svc := d.duelSvc
	board := d.duelBoard
	d.duelSvc = nil
	d.duelOn = nil
	d.duelBoard = 0
	d.duelScratch = nil
	d.duelMu.Unlock()
	if svc == nil {
		return
	}
	svc.Interrupt()
	if board == 0 {
		return
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.db == nil || d.store == nil {
		return
	}
	_ = svc.Suspend(context.Background(), "", board, 0)
}
