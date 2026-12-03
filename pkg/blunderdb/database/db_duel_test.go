package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/duel"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

func TestDuelFacade_CreateConflictStop(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)

	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "Kévin"}, {Kind: duel.SideExternal, Name: "Alice"}}
	st, err := db.CreateDuel(duel.Settings{MatchLength: 3, Sides: sides})
	if err != nil {
		t.Fatalf("CreateDuel: %v", err)
	}
	if st.State.ID == 0 || st.State.Awaiting == nil {
		t.Fatalf("a new Duel awaits a decision: %+v", st.State)
	}
	if st.Sheet.Document.Header.MatchLength != 3 {
		t.Fatalf("the sheet carries the session: %+v", st.Sheet.Document.Header)
	}

	list, err := db.ListDuels()
	if err != nil || len(list) != 1 || !list[0].Open {
		t.Fatalf("ListDuels = %+v, %v; want the one Duel, open", list, err)
	}

	// A stale revision is answered with the Duel as it stands, not an error.
	stale, err := db.PlayDuel(st.State.ID, st.State.Revision+7, duel.Play{Side: st.State.Awaiting.Side, Kind: duel.PlayResign, Level: 1})
	if err != nil || !stale.Conflict || stale.State.Revision != st.State.Revision {
		t.Fatalf("stale PlayDuel = %+v, %v; want a flagged conflict at revision %d", stale, err, st.State.Revision)
	}

	stopped, err := db.StopDuel(st.State.ID, st.State.Revision, false)
	if err != nil || stopped.State.Ended == nil || !stopped.State.Ended.Discarded {
		t.Fatalf("StopDuel discard = %+v, %v; want nothing written", stopped, err)
	}
	if list, _ := db.ListDuels(); len(list) != 0 {
		t.Fatalf("an ended Duel leaves the list: %+v", list)
	}
}

// Closing the library puts the open Duel in suspense: its clocks stop with it.
func TestDuelFacade_CloseSuspends(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "A"}, {Kind: duel.SideExternal, Name: "B"}}
	if _, err := db.CreateDuel(duel.Settings{MatchLength: 1, Sides: sides}); err != nil {
		t.Fatalf("CreateDuel: %v", err)
	}
	db.forgetDuels()
	list, err := db.ListDuels()
	if err != nil || len(list) != 1 || list[0].Open {
		t.Fatalf("after forgetDuels: %+v, %v; want the Duel in suspense", list, err)
	}
}

// The desktop shows one Duel at the board: creating or opening one puts the
// one it leaves in suspense, though the Arbiter would keep both open.
func TestDuelFacade_OneAtTheBoard(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "A"}, {Kind: duel.SideExternal, Name: "B"}}
	first, err := db.CreateDuel(duel.Settings{MatchLength: 3, Sides: sides})
	if err != nil {
		t.Fatalf("CreateDuel: %v", err)
	}
	second, err := db.CreateDuel(duel.Settings{MatchLength: 5, Sides: sides})
	if err != nil {
		t.Fatalf("CreateDuel: %v", err)
	}
	open := func() map[int64]bool {
		t.Helper()
		list, err := db.ListDuels()
		if err != nil {
			t.Fatalf("ListDuels: %v", err)
		}
		out := map[int64]bool{}
		for _, s := range list {
			out[s.ID] = s.Open
		}
		return out
	}
	if o := open(); o[first.State.ID] || !o[second.State.ID] {
		t.Fatalf("after the second creation: %v; only the second open", o)
	}
	if _, err := db.OpenDuel(first.State.ID); err != nil {
		t.Fatalf("OpenDuel: %v", err)
	}
	if o := open(); !o[first.State.ID] || o[second.State.ID] {
		t.Fatalf("after opening the first: %v; only the first open", o)
	}

	// A Duel another process opened on the same library is not the desktop's
	// to suspend, whether it changes Duel or closes the library.
	foreign, err := duel.New(db.store, duel.Options{}).Create(context.Background(), "", duel.Settings{MatchLength: 1, Sides: sides})
	if err != nil {
		t.Fatalf("Create from another process: %v", err)
	}
	if _, err := db.OpenDuel(second.State.ID); err != nil {
		t.Fatalf("OpenDuel: %v", err)
	}
	if o := open(); o[first.State.ID] || !o[second.State.ID] || !o[foreign.ID] {
		t.Fatalf("after opening the second: %v; the second and the foreign one open", o)
	}
	db.forgetDuels()
	if o := open(); o[second.State.ID] || !o[foreign.ID] {
		t.Fatalf("after forgetDuels: %v; the board's Duel suspended, the foreign one open", o)
	}
}

// The form's « score seul » Start: the opening position at a chosen away score, no roll on it.
func TestDuelFacade_StartAtScore(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	start := domain.InitializePosition()
	start.Dice = [2]int{}
	start.Score = [2]int{2, 5}
	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "A"}, {Kind: duel.SideExternal, Name: "B"}}
	st, err := db.CreateDuel(duel.Settings{MatchLength: 5, Start: &start, Sides: sides})
	if err != nil {
		t.Fatalf("CreateDuel at a score: %v", err)
	}
	if st.State.Score != [2]int{3, 0} || st.State.Awaiting == nil {
		t.Fatalf("score %v, awaiting %+v; want 3-0 and a decision", st.State.Score, st.State.Awaiting)
	}
}

// The origin of a Match played here is read back with its revealed seed, which
// gives the fingerprint published at creation; an imported Match has none.
func TestDuelFacade_MatchOrigin(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)

	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "Kévin"}, {Kind: duel.SideExternal, Name: "Alice"}}
	st, err := db.CreateDuel(duel.Settings{MatchLength: 1, Sides: sides})
	if err != nil {
		t.Fatalf("CreateDuel: %v", err)
	}
	published := st.State.Fingerprint
	for range 3 {
		a := st.State.Awaiting
		p := duel.Play{Side: a.Side, Kind: duel.PlayRoll}
		if a.Kind == duel.DecideAnswer {
			p.Kind = duel.PlayTake
		} else if a.Kind != duel.DecideCube {
			p = duel.Play{Side: a.Side, Kind: duel.PlayMove, Steps: domain.LegalMoves(&a.Position)[0].Steps}
		}
		if st, err = db.PlayDuel(st.State.ID, st.State.Revision, p); err != nil || st.Conflict {
			t.Fatalf("PlayDuel: %+v, %v", st, err)
		}
	}
	if _, err := db.StopDuel(st.State.ID, st.State.Revision, true); !errors.Is(err, storage.ErrInvalid) {
		t.Fatalf("keeping an unfinished match in points: %v, want ErrInvalid", err)
	}
	ended, err := db.ForfeitDuel(st.State.ID, st.State.Revision, 1)
	if err != nil || ended.State.Ended == nil || ended.State.Ended.MatchID == 0 {
		t.Fatalf("forfeiting the match = %+v, %v", ended, err)
	}

	o, err := db.GetMatchOrigin(ended.State.Ended.MatchID)
	if err != nil || o == nil {
		t.Fatalf("GetMatchOrigin = %+v, %v", o, err)
	}
	if fp, _ := duel.Fingerprint(o.DiceSeed); fp != published || o.Fingerprint != published {
		t.Errorf("seed read back gives %q, origin says %q, published %q", fp, o.Fingerprint, published)
	}
	if o.StoppedEarly {
		t.Errorf("a match forfeited is won, not stopped early: %+v", o.MatchOrigin)
	}

	imported, err := db.store.Matches().Save(context.Background(), "", &domain.Match{Player1Name: "A", Player2Name: "B", MatchLength: 3})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if o, err := db.GetMatchOrigin(imported); err != nil || o != nil {
		t.Errorf("a match not played here = %+v, %v; want no origin, no error", o, err)
	}
	if _, err := db.GetMatchOrigin(imported + 100); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("no such match: %v, want ErrNotFound", err)
	}
}

// noTempFile points the temporary directory at an empty one and returns the
// check that nothing was made in it: a Duel without a library lives in memory
// and writes no file, no directory, no database. Not parallel: it sets the
// environment.
func noTempFile(t *testing.T) func() {
	t.Helper()
	dir := t.TempDir()
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, dir)
	}
	return func() {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read the temporary directory: %v", err)
		}
		for _, e := range entries {
			t.Errorf("a Duel without a library made %s in the temporary directory", e.Name())
		}
	}
}

// With no library open, a game against the Bot is played all the same and
// thrown away at its end; recording it is refused by name, never silently.
func TestDuelFacade_WithoutLibrary(t *testing.T) {
	check := noTempFile(t)
	db := NewDatabase()
	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "Kévin"}, {Kind: duel.SideBot, Level: "instant"}}

	if _, err := db.CreateDuel(duel.Settings{MatchLength: 1, Sides: sides}); !errors.Is(err, ErrDuelNeedsLibrary) {
		t.Fatalf("CreateDuel recorded, no library: %v; want ErrDuelNeedsLibrary", err)
	}
	if _, err := db.ListDuels(); err == nil {
		t.Fatalf("a refused Duel makes no scratch library")
	}

	st, err := db.CreateDuel(duel.Settings{MatchLength: 1, Sides: sides, DiscardAtEnd: true})
	if err != nil {
		t.Fatalf("CreateDuel unrecorded, no library: %v", err)
	}
	if st.State.Awaiting == nil {
		t.Fatalf("the Duel awaits a decision: %+v", st.State)
	}
	if list, err := db.ListDuels(); err != nil || len(list) != 1 {
		t.Fatalf("ListDuels = %+v, %v; want the one Duel", list, err)
	}
	// The scratch library now exists: a Duel to record is still refused, not
	// written into a library that goes with the handle.
	if _, err := db.CreateDuel(duel.Settings{MatchLength: 1, Sides: sides}); !errors.Is(err, ErrDuelNeedsLibrary) {
		t.Fatalf("CreateDuel recorded after an unrecorded one: %v; want ErrDuelNeedsLibrary", err)
	}
	ended, err := db.ForfeitDuel(st.State.ID, st.State.Revision, 0)
	if err != nil || ended.State.Ended == nil || ended.State.Ended.MatchID != 0 {
		t.Fatalf("ForfeitDuel = %+v, %v; want it ended, nothing written", ended, err)
	}

	if _, err := db.CreateDuel(duel.Settings{MatchLength: 1, Sides: sides, DiscardAtEnd: true}); err != nil {
		t.Fatalf("a second unrecorded Duel: %v", err)
	}
	check()
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	db.duelMu.Lock()
	scratch, board := db.duelScratch, db.duelBoard
	db.duelMu.Unlock()
	if scratch != nil || board != 0 {
		t.Fatalf("the Duel without a library outlives Close: scratch %v, board %d", scratch != nil, board)
	}
	if _, err := db.ListDuels(); err == nil {
		t.Fatalf("a closed handle lists no Duel")
	}
	check()
}

// Opening a library drops the Duel played without one: it is never carried
// into the library, and the library's own Duels are what is listed.
func TestDuelFacade_WithoutLibraryGoesWhenOneOpens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lib.db")
	check := noTempFile(t)
	db := NewDatabase()
	t.Cleanup(func() { _ = db.Close() })
	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "A"}, {Kind: duel.SideBot, Level: "instant"}}
	if _, err := db.CreateDuel(duel.Settings{MatchLength: 1, Sides: sides, DiscardAtEnd: true}); err != nil {
		t.Fatalf("CreateDuel, no library: %v", err)
	}
	check()
	if err := db.SetupDatabase(path); err != nil {
		t.Fatalf("SetupDatabase: %v", err)
	}
	db.duelMu.Lock()
	scratch, board := db.duelScratch, db.duelBoard
	db.duelMu.Unlock()
	if scratch != nil || board != 0 {
		t.Fatalf("the Duel without a library outlives the opening: scratch %v, board %d", scratch != nil, board)
	}
	if list, err := db.ListDuels(); err != nil || len(list) != 0 {
		t.Fatalf("the library lists %+v, %v; want none", list, err)
	}
}

// A money session stopped without a library keeps nothing: there is nowhere
// to keep it.
func TestDuelFacade_WithoutLibraryStopKeepsNothing(t *testing.T) {
	check := noTempFile(t)
	db := NewDatabase()
	t.Cleanup(func() { _ = db.Close() })
	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "A"}, {Kind: duel.SideExternal, Name: "B"}}
	st, err := db.CreateDuel(duel.Settings{Sides: sides, DiscardAtEnd: true})
	if err != nil {
		t.Fatalf("CreateDuel money, no library: %v", err)
	}
	stopped, err := db.StopDuel(st.State.ID, st.State.Revision, true)
	if err != nil || stopped.State.Ended == nil || stopped.State.Ended.MatchID != 0 {
		t.Fatalf("StopDuel keep = %+v, %v; want nothing written", stopped, err)
	}
	check()
}

// While a library is being opened, no Duel without a library is made: it
// would outlive the switch beside the library coming in.
func TestDuelFacade_NoScratchWhileReplacing(t *testing.T) {
	check := noTempFile(t)
	db := NewDatabase()
	t.Cleanup(func() { _ = db.Close() })
	if err := db.beginReplace(); err != nil {
		t.Fatalf("beginReplace: %v", err)
	}
	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "A"}, {Kind: duel.SideBot, Level: "instant"}}
	_, err := db.CreateDuel(duel.Settings{MatchLength: 1, Sides: sides, DiscardAtEnd: true})
	db.endReplace()
	if !errors.Is(err, errLibrarySwitching) {
		t.Fatalf("CreateDuel during a library switch: %v, want errLibrarySwitching", err)
	}
	db.duelMu.Lock()
	scratch := db.duelScratch
	db.duelMu.Unlock()
	if scratch != nil {
		t.Fatalf("a Duel without a library was made during a library switch")
	}
	check()
}

// A gesture whose Service was dropped while it ran (forgetDuels) does not put
// its Duel at the board: the id names a row of the store it was on, and a
// later takeBoard would suspend the Duel of that id in the library now open.
func TestDuelFacade_DroppedServiceLeavesTheBoard(t *testing.T) {
	check := noTempFile(t)
	db := NewDatabase()
	t.Cleanup(func() { _ = db.Close() })
	sides := [2]duel.SideSpec{{Kind: duel.SideExternal, Name: "A"}, {Kind: duel.SideBot, Level: "instant"}}
	st, err := db.CreateDuel(duel.Settings{MatchLength: 1, Sides: sides, DiscardAtEnd: true})
	if err != nil {
		t.Fatalf("CreateDuel, no library: %v", err)
	}
	db.duelMu.Lock()
	svc := db.duelSvc
	db.duelMu.Unlock()
	db.forgetDuels()
	if err := db.takeBoard(context.Background(), svc, st.State); err != nil {
		t.Fatalf("takeBoard: %v", err)
	}
	db.duelMu.Lock()
	board := db.duelBoard
	db.duelMu.Unlock()
	if board != 0 {
		t.Fatalf("a dropped Service put Duel %d at the board", board)
	}
	check()
}
