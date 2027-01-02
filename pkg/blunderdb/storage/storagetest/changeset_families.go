// Scenarios of the changeset package for the families beyond the collection:
// each runs on the pair of libraries the contract hands over.
package storagetest

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/changeset"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/trash"
)

func tick() { time.Sleep(5 * time.Millisecond) }

// catchUp moves the pair's cursor past everything a holds now, so a scenario
// sees its own changes only.
func (p *csPair) catchUp() {
	p.t.Helper()
	set, err := changeset.Export(p.ca, p.a, p.sa, storage.Cursor{}, 1_000_000)
	if err != nil {
		p.t.Fatal(err)
	}
	p.cursorFrom = set.Cursor
}

// replay sends everything a holds, from 0, to b.
func (p *csPair) replay() changeset.Report {
	p.t.Helper()
	set, err := changeset.Export(p.ca, p.a, p.sa, storage.Cursor{}, 1_000_000)
	if err != nil {
		p.t.Fatal(err)
	}
	rep, err := changeset.Import(p.cb, p.b, p.sb, set)
	if err != nil {
		p.t.Fatal(err)
	}
	return rep
}

func famUUID(t *testing.T, s storage.Storage, ctx context.Context, scope, family string, id int64) string {
	t.Helper()
	u, err := s.(storage.ObjectUUIDProvider).ObjectUUIDs().ObjectUUID(ctx, scope, family, id)
	if err != nil || u == "" {
		t.Fatalf("uuid of %s %d: %q, %v", family, id, u, err)
	}
	return u
}

func famID(s storage.Storage, ctx context.Context, scope, family, uuid string) (int64, bool) {
	id, err := s.(storage.ObjectUUIDProvider).ObjectUUIDs().ObjectID(ctx, scope, family, uuid)
	return id, err == nil
}

// A note travels with its text, to the position holding the same board; an
// edit, a trash and a delete follow, the later write winning.
func scenarioComment(p *csPair) {
	t := p.t
	p.catchUp()
	qa, qb := provenancePos(41), provenancePos(41)
	pa, err := p.a.Positions().Save(p.ca, p.sa, &qa)
	if err != nil {
		t.Fatal(err)
	}
	pb, err := p.b.Positions().Save(p.cb, p.sb, &qb)
	if err != nil {
		t.Fatal(err)
	}
	cid, _ := p.a.Comments().Add(p.ca, p.sa, pa, "first note")
	u := famUUID(t, p.a, p.ca, p.sa, "comment", cid)
	p.send()
	bid, ok := famID(p.b, p.cb, p.sb, "comment", u)
	if !ok {
		t.Fatal("the note did not arrive under its uuid")
	}
	if e, err := p.b.Comments().Get(p.cb, p.sb, bid); err != nil || e.PositionID != pb || e.Text != "first note" {
		t.Fatalf("note in b = %+v, %v (position %d)", e, err, pb)
	}
	if ea, eb := p.entry(p.a, p.ca, p.sa, u), p.entry(p.b, p.cb, p.sb, u); ea.ChangedAt != eb.ChangedAt {
		t.Errorf("journals disagree: %+v vs %+v", ea, eb)
	}
	if rep := p.replay(); rep.Applied != 0 {
		t.Errorf("a replay applied %+v", rep)
	}

	tick()
	if err := p.a.Comments().Update(p.ca, p.sa, cid, "second note"); err != nil {
		t.Fatal(err)
	}
	p.send()
	if e, _ := p.b.Comments().Get(p.cb, p.sb, bid); e.Text != "second note" {
		t.Errorf("the edit did not travel: %+v", e)
	}
	// b edits after a did: b stays.
	tick()
	_ = p.a.Comments().Update(p.ca, p.sa, cid, "from a")
	tick()
	_ = p.b.Comments().Update(p.cb, p.sb, bid, "from b")
	p.send()
	if e, _ := p.b.Comments().Get(p.cb, p.sb, bid); e.Text != "from b" {
		t.Errorf("the newer local edit was lost: %+v", e)
	}

	tick()
	if _, err := trash.CommentEntry(p.ca, p.a, p.sa, cid); err != nil {
		t.Fatal(err)
	}
	p.send()
	if _, ok := famID(p.b, p.cb, p.sb, "comment", u); ok {
		t.Error("the trashed note is still in b")
	}
	if e := p.entry(p.b, p.cb, p.sb, u); e.Op != storage.ChangeTrash {
		t.Errorf("b's journal says %s, want trash", e.Op)
	}

	c2, _ := p.a.Comments().Add(p.ca, p.sa, pa, "to delete")
	u2 := famUUID(t, p.a, p.ca, p.sa, "comment", c2)
	p.send()
	if _, ok := famID(p.b, p.cb, p.sb, "comment", u2); !ok {
		t.Fatal("second note did not arrive")
	}
	tick()
	_ = p.a.Comments().Delete(p.ca, p.sa, c2)
	p.send()
	if _, ok := famID(p.b, p.cb, p.sb, "comment", u2); ok {
		t.Error("the deleted note is still in b")
	}
}

func (p *csPair) swapped() *csPair {
	return &csPair{t: p.t, a: p.b, ca: p.cb, sa: p.sb, b: p.a, cb: p.ca, sb: p.sa}
}

// A position travels with its uuid. The same board under two uuids ends under
// the older one on both sides whichever way the exchange goes, and what hangs
// on the position (its notes, its place in a collection) stays on it.
func scenarioPosition(p *csPair) {
	t := p.t
	p.catchUp()
	q1, q2, q3 := provenancePos(51), provenancePos(51), provenancePos(52)
	pa, _ := p.a.Positions().Save(p.ca, p.sa, &q1)
	pb, _ := p.b.Positions().Save(p.cb, p.sb, &q2)
	solo, _ := p.a.Positions().Save(p.ca, p.sa, &q3)
	ua, ub := famUUID(t, p.a, p.ca, p.sa, "position", pa), famUUID(t, p.b, p.cb, p.sb, "position", pb)
	if ua == ub {
		t.Fatal("the scenario needs two uuids for one board")
	}
	older := min(ua, ub)
	// What hangs on b's row.
	if _, err := p.b.Comments().Add(p.cb, p.sb, pb, "kept on the row"); err != nil {
		t.Fatal(err)
	}
	col, _ := p.b.Collections().Create(p.cb, p.sb, "Holds the board", "")
	if err := p.b.Collections().AddPositions(p.cb, p.sb, col, []int64{pb}); err != nil {
		t.Fatal(err)
	}

	p.send()
	p.swapped().send()
	for _, side := range []struct {
		s  storage.Storage
		c  context.Context
		sc string
		id int64
	}{{p.a, p.ca, p.sa, pa}, {p.b, p.cb, p.sb, pb}} {
		if got := famUUID(t, side.s, side.c, side.sc, "position", side.id); got != older {
			t.Errorf("a board kept the uuid %s, want the older %s", got, older)
		}
	}
	if es := p.b.Comments(); es != nil {
		n := 0
		for e, err := range p.b.Comments().ByPosition(p.cb, p.sb, pb) {
			if err != nil {
				t.Fatal(err)
			}
			if e.Text == "kept on the row" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("the note left its position: %d", n)
		}
	}
	if ids, _ := p.b.Collections().PositionIDs(p.cb, p.sb, col, storage.ListOpts{}); len(ids) != 1 || ids[0] != pb {
		t.Errorf("the collection lost its member: %v", ids)
	}

	// A board only a holds arrives under its uuid, and a replay changes nothing.
	us := famUUID(t, p.a, p.ca, p.sa, "position", solo)
	if bid, ok := famID(p.b, p.cb, p.sb, "position", us); !ok {
		t.Error("a position did not arrive under its uuid")
	} else if l, err := p.b.Positions().Load(p.cb, p.sb, bid); err != nil || l.Score != [2]int{52, 0} {
		t.Errorf("content = %+v, %v", l, err)
	}
	if rep := p.replay(); rep.Applied != 0 {
		t.Errorf("a replay applied %+v", rep)
	}

	// A delete travels.
	tick()
	if err := p.a.Positions().Delete(p.ca, p.sa, solo); err != nil {
		t.Fatal(err)
	}
	p.send()
	if _, ok := famID(p.b, p.cb, p.sb, "position", us); ok {
		t.Error("the deleted position is still in b")
	}
}

// A collection whose journal entry comes before its members' still gets them:
// positions are applied first.
func scenarioMembersFirst(p *csPair) {
	t := p.t
	p.catchUp()
	var ids []int64
	for n := 61; n < 64; n++ {
		q := provenancePos(n)
		id, _ := p.a.Positions().Save(p.ca, p.sa, &q)
		ids = append(ids, id)
	}
	col, _ := p.a.Collections().Create(p.ca, p.sa, "Members after", "")
	if err := p.a.Collections().AddPositions(p.ca, p.sa, col, []int64{ids[2], ids[0], ids[1]}); err != nil {
		t.Fatal(err)
	}
	// The positions are touched after the collection: their entries sort later.
	tick()
	for _, id := range ids {
		u := famUUID(t, p.a, p.ca, p.sa, "position", id)
		if err := p.a.(storage.ChangeJournalProvider).ChangeJournal().Mark(p.ca, p.sa, "position", u, storage.ChangeUpdate, ""); err != nil {
			t.Fatal(err)
		}
	}
	p.send()
	cu := famUUID(t, p.a, p.ca, p.sa, "collection", col)
	bid, ok := famID(p.b, p.cb, p.sb, "collection", cu)
	if !ok {
		t.Fatal("the collection did not arrive")
	}
	got, _ := p.b.Collections().PositionIDs(p.cb, p.sb, bid, storage.ListOpts{})
	if len(got) != 3 {
		t.Errorf("members that arrived with the collection: %v, want 3", got)
	}
}

// A lesson travels with its steps, which name a collection and a board.
func scenarioLesson(p *csPair) {
	t := p.t
	p.catchUp()
	q := provenancePos(71)
	pa, _ := p.a.Positions().Save(p.ca, p.sa, &q)
	col, _ := p.a.Collections().Create(p.ca, p.sa, "For the lesson", "")
	lid, err := p.a.Lessons().Create(p.ca, p.sa, "Bear-off", "basics")
	if err != nil {
		t.Fatal(err)
	}
	for i, st := range []domain.LessonStep{
		{Title: "Look", Text: "first", PositionID: pa},
		{Title: "Practise", Text: "second", CollectionID: col},
		{Title: "Words", Text: "third"},
	} {
		if _, err := p.a.Lessons().AddStep(p.ca, p.sa, lid, st); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	u := famUUID(t, p.a, p.ca, p.sa, "lesson", lid)
	p.send()
	bid, ok := famID(p.b, p.cb, p.sb, "lesson", u)
	if !ok {
		t.Fatal("the lesson did not arrive under its uuid")
	}
	l, err := p.b.Lessons().Get(p.cb, p.sb, bid)
	if err != nil || l.Name != "Bear-off" || len(l.Steps) != 3 {
		t.Fatalf("lesson in b = %+v, %v", l, err)
	}
	if l.Steps[0].PositionID == 0 || l.Steps[1].CollectionID == 0 || l.Steps[2].Text != "third" {
		t.Errorf("steps = %+v", l.Steps)
	}
	if rep := p.replay(); rep.Applied != 0 {
		t.Errorf("a replay applied %+v", rep)
	}

	tick()
	if err := p.a.Lessons().Update(p.ca, p.sa, lid, "Bear-off 2", "more"); err != nil {
		t.Fatal(err)
	}
	p.send()
	if l, _ := p.b.Lessons().Get(p.cb, p.sb, bid); l.Name != "Bear-off 2" {
		t.Errorf("the rename did not travel: %+v", l)
	}
	tick()
	_ = p.a.Lessons().Delete(p.ca, p.sa, lid)
	p.send()
	if _, ok := famID(p.b, p.cb, p.sb, "lesson", u); ok {
		t.Error("the deleted lesson is still in b")
	}
}

// A match travels whole: header, games, moves, boards; its note and its
// deletion follow. Where the user last looked stays where it was.
func scenarioMatch(p *csPair) {
	t := p.t
	p.catchUp()
	ms := p.a.Matches()
	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob", Event: "Open", MatchLength: 7,
		MatchDate: time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), FilePath: "m.xg", GameCount: 1,
		MatchHash: "cs-hash", CanonicalHash: "cs-canon", Comment: "a good one"}
	mid, err := ms.Save(p.ca, p.sa, &m)
	if err != nil {
		t.Fatal(err)
	}
	gid, _ := ms.CreateGame(p.ca, p.sa, &domain.Game{MatchID: mid, GameNumber: 1, Winner: 1, PointsWon: 2, MoveCount: 2})
	for n := int32(1); n <= 2; n++ {
		q := provenancePos(80 + int(n))
		pid, _ := p.a.Positions().Save(p.ca, p.sa, &q)
		if _, err := ms.CreateMove(p.ca, p.sa, &domain.Move{GameID: gid, MoveNumber: n, MoveType: "checker", PositionID: pid,
			Player: 1, Dice: [2]int32{3, 1}, CheckerMove: "8/5 6/5"}); err != nil {
			t.Fatal(err)
		}
	}
	u := famUUID(t, p.a, p.ca, p.sa, "match", mid)
	p.send()
	bid, ok := famID(p.b, p.cb, p.sb, "match", u)
	if !ok {
		t.Fatal("the match did not arrive under its uuid")
	}
	got, err := p.b.Matches().Get(p.cb, p.sb, bid)
	if err != nil || got.Player1Name != "Alice" || got.Comment != "a good one" || got.MatchHash != "cs-hash" {
		t.Fatalf("match in b = %+v, %v", got, err)
	}
	nGames, nMoves, nBoards := 0, 0, 0
	for g, err := range p.b.Matches().Games(p.cb, p.sb, bid) {
		if err != nil {
			t.Fatal(err)
		}
		nGames++
		_ = g
	}
	for mv, err := range p.b.Matches().MovesByMatch(p.cb, p.sb, bid) {
		if err != nil {
			t.Fatal(err)
		}
		nMoves++
		if mv.PositionID != 0 {
			nBoards++
		}
	}
	if nGames != 1 || nMoves != 2 || nBoards != 2 {
		t.Errorf("games %d, moves %d, boards %d", nGames, nMoves, nBoards)
	}
	if rep := p.replay(); rep.Applied != 0 {
		t.Errorf("a replay applied %+v", rep)
	}

	tick()
	if err := ms.UpdateComment(p.ca, p.sa, mid, "better note"); err != nil {
		t.Fatal(err)
	}
	p.send()
	if got, _ := p.b.Matches().Get(p.cb, p.sb, bid); got.Comment != "better note" {
		t.Errorf("the note did not travel: %q", got.Comment)
	}
	tick()
	if _, err := trash.Match(p.ca, p.a, p.sa, mid); err != nil {
		t.Fatal(err)
	}
	p.send()
	if _, ok := famID(p.b, p.cb, p.sb, "match", u); ok {
		t.Error("the trashed match is still in b")
	}
	if e := p.entry(p.b, p.cb, p.sb, u); e.Op != storage.ChangeTrash {
		t.Errorf("b's journal says %s, want trash", e.Op)
	}
}

func publicIDOf(t *testing.T, s storage.Storage, ctx context.Context, scope string, id int64) string {
	t.Helper()
	v, err := s.(storage.PublicIDProvider).PublicIDs().PublicID(ctx, scope, id)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// A position carries a public_id the engine stores and returns as given: it
// never reads it. It travels with the position, an edit follows, an empty one
// overwrites nothing, and writing it is an edit the journal shows.
func scenarioPublicID(p *csPair) {
	t := p.t
	p.catchUp()
	q := provenancePos(53)
	pa, _ := p.a.Positions().Save(p.ca, p.sa, &q)
	ids := p.a.(storage.PublicIDProvider).PublicIDs()
	if got := publicIDOf(t, p.a, p.ca, p.sa, pa); got != "" {
		t.Fatalf("a fresh position holds public_id %q", got)
	}
	u := famUUID(t, p.a, p.ca, p.sa, "position", pa)
	p.send()
	bid, ok := famID(p.b, p.cb, p.sb, "position", u)
	if !ok {
		t.Fatal("the position did not arrive")
	}
	if got := publicIDOf(t, p.b, p.cb, p.sb, bid); got != "" {
		t.Errorf("a position without public_id arrived with %q", got)
	}

	// Any text, kept byte for byte.
	const opaque = "Pos 7/ é 日本"
	before := p.entry(p.a, p.ca, p.sa, u)
	tick()
	if err := ids.SetPublicID(p.ca, p.sa, pa, opaque); err != nil {
		t.Fatal(err)
	}
	if after := p.entry(p.a, p.ca, p.sa, u); after.ChangedAt <= before.ChangedAt || after.Op != storage.ChangeUpdate {
		t.Errorf("setting public_id left the journal at %+v (was %+v)", after, before)
	}
	p.send()
	if got := publicIDOf(t, p.b, p.cb, p.sb, bid); got != opaque {
		t.Errorf("public_id in b = %q, want %q", got, opaque)
	}
	if rep := p.replay(); rep.Applied != 0 {
		t.Errorf("a replay applied %+v", rep)
	}
	if err := ids.SetPublicID(p.ca, p.sa, 1<<40, "x"); err == nil {
		t.Error("public_id set on a position that does not exist")
	}

	tick()
	if err := ids.SetPublicID(p.ca, p.sa, pa, ""); err != nil {
		t.Fatal(err)
	}
	p.send()
	if got := publicIDOf(t, p.b, p.cb, p.sb, bid); got != opaque {
		t.Errorf("an empty public_id overwrote %q with %q", opaque, got)
	}

	// A position arriving with one (created after it was set).
	q2 := provenancePos(54)
	p2, err := p.a.Positions().Save(p.ca, p.sa, &q2)
	if err != nil {
		t.Fatal(err)
	}
	if p2 == pa {
		t.Fatal("the second board is the first one: the step tests nothing")
	}
	if err := ids.SetPublicID(p.ca, p.sa, p2, "second"); err != nil {
		t.Fatal(err)
	}
	u2 := famUUID(t, p.a, p.ca, p.sa, "position", p2)
	p.send()
	id2, ok := famID(p.b, p.cb, p.sb, "position", u2)
	if !ok {
		t.Fatal("a position created with a public_id did not arrive")
	}
	if got := publicIDOf(t, p.b, p.cb, p.sb, id2); got != "second" {
		t.Errorf("a position created with a public_id arrived with %q", got)
	}
}

// Two writes of one object in one library are ordered: the second is dated
// after the first whatever the clock says, or a peer that received the first
// would keep it for good, the tie or the older date going against the later
// write. A stamp ahead of the clock stands for both: a write in the same
// millisecond, and a clock set back between the two writes.
func scenarioWritesAdvance(p *csPair) {
	t := p.t
	p.catchUp()
	journal := p.a.(storage.ChangeJournalProvider).ChangeJournal()
	ids := p.a.(storage.PublicIDProvider).PublicIDs()
	stamp := func(d time.Duration) string { return time.Now().UTC().Add(d).Format(storage.ChangedAtLayout) }
	later := func(at string, d time.Duration) string {
		parsed, err := time.Parse(storage.ChangedAtLayout, at)
		if err != nil {
			t.Fatal(err)
		}
		return parsed.Add(d).Format(storage.ChangedAtLayout)
	}
	q := provenancePos(55)
	pa, err := p.a.Positions().Save(p.ca, p.sa, &q)
	if err != nil {
		t.Fatal(err)
	}
	u := famUUID(t, p.a, p.ca, p.sa, "position", pa)
	cid, err := p.a.Collections().Create(p.ca, p.sa, "Advancing", "")
	if err != nil {
		t.Fatal(err)
	}
	cu := famUUID(t, p.a, p.ca, p.sa, "collection", cid)

	// Each kind of write, from a stamp no clock has reached.
	writes := []struct {
		name, family, uuid string
		write              func() error
	}{
		{"a field of the row", "position", u, func() error { return ids.SetPublicID(p.ca, p.sa, pa, "one") }},
		{"a mark", "position", u, func() error {
			return p.a.(storage.DrawingProvider).PositionDrawings().SetDrawing(p.ca, p.sa, pa, []domain.DrawingMark{{Kind: domain.DrawingSquare, From: 3, To: 3, Color: "green"}})
		}},
		{"an analysis", "position", u, func() error {
			return p.a.Analyses().Save(p.ca, p.sa, pa, doublingAnalysis())
		}},
		{"a row of a family", "collection", cu, func() error { return p.a.Collections().Update(p.ca, p.sa, cid, "Advanced", "") }},
		{"a journal mark", "collection", cu, func() error {
			return journal.Mark(p.ca, p.sa, "collection", cu, storage.ChangeUpdate, "")
		}},
		{"a delete", "collection", cu, func() error { return p.a.Collections().Delete(p.ca, p.sa, cid) }},
	}
	ahead := stamp(time.Hour)
	for _, w := range writes {
		if err := journal.Mark(p.ca, p.sa, w.family, w.uuid, storage.ChangeUpdate, ahead); err != nil {
			t.Fatal(err)
		}
		if err := w.write(); err != nil {
			t.Fatalf("%s: %v", w.name, err)
		}
		if got := p.entry(p.a, p.ca, p.sa, w.uuid).ChangedAt; got <= ahead {
			t.Errorf("%s dated %s, not after the %s the object held", w.name, got, ahead)
		}
	}
	// One write takes the smallest step: a date any peer still compares.
	if err := journal.Mark(p.ca, p.sa, "position", u, storage.ChangeUpdate, ahead); err != nil {
		t.Fatal(err)
	}
	if err := ids.SetPublicID(p.ca, p.sa, pa, "two"); err != nil {
		t.Fatal(err)
	}
	if got, want := p.entry(p.a, p.ca, p.sa, u).ChangedAt, later(ahead, time.Millisecond); got != want {
		t.Errorf("a write after %s dated %s, want %s", ahead, got, want)
	}

	// The date of a part moves the same way.
	drawings := p.a.(storage.DrawingProvider).PositionDrawings()
	if err := journal.SetPartFact(p.ca, p.sa, storage.PartFact{PositionID: pa, Part: storage.PartDrawing, At: ahead}); err != nil {
		t.Fatal(err)
	}
	if err := drawings.SetDrawing(p.ca, p.sa, pa, []domain.DrawingMark{{Kind: domain.DrawingSquare, From: 4, To: 4, Color: "green"}}); err != nil {
		t.Fatal(err)
	}
	if f, _, err := journal.PartFact(p.ca, p.sa, pa, storage.PartDrawing); err != nil || f.At <= ahead {
		t.Errorf("the date of the drawing after %s: %+v, %v", ahead, f, err)
	}

	// Across the wire: the first write reached the peer, the second, dated by a
	// clock that has not reached the first, must still reach it. The stamp stays
	// within what a peer takes as its own time, so no clamp plays any part.
	q2 := provenancePos(56)
	p2, err := p.a.Positions().Save(p.ca, p.sa, &q2)
	if err != nil {
		t.Fatal(err)
	}
	if err := ids.SetPublicID(p.ca, p.sa, p2, "first"); err != nil {
		t.Fatal(err)
	}
	if err := drawings.SetDrawing(p.ca, p.sa, p2, []domain.DrawingMark{{Kind: domain.DrawingSquare, From: 5, To: 5, Color: "green"}}); err != nil {
		t.Fatal(err)
	}
	u2 := famUUID(t, p.a, p.ca, p.sa, "position", p2)
	p.send()
	b2, ok := famID(p.b, p.cb, p.sb, "position", u2)
	if !ok {
		t.Fatal("the position did not arrive")
	}
	near := stamp(300 * time.Millisecond)
	for _, side := range []struct {
		s     storage.Storage
		c     context.Context
		scope string
		id    int64
	}{{p.a, p.ca, p.sa, p2}, {p.b, p.cb, p.sb, b2}} {
		j := side.s.(storage.ChangeJournalProvider).ChangeJournal()
		if err := j.Mark(side.c, side.scope, "position", u2, storage.ChangeUpdate, near); err != nil {
			t.Fatal(err)
		}
		if err := j.SetPartFact(side.c, side.scope, storage.PartFact{PositionID: side.id, Part: storage.PartDrawing, At: near}); err != nil {
			t.Fatal(err)
		}
	}
	p.catchUp()
	if err := ids.SetPublicID(p.ca, p.sa, p2, "second"); err != nil {
		t.Fatal(err)
	}
	marks := []domain.DrawingMark{{Kind: domain.DrawingSquare, From: 6, To: 6, Color: "green"}}
	if err := drawings.SetDrawing(p.ca, p.sa, p2, marks); err != nil {
		t.Fatal(err)
	}
	rep := p.send()
	if rep.Clamped != 0 {
		t.Errorf("a date within the peer's slack was clamped: %+v", rep)
	}
	if got := publicIDOf(t, p.b, p.cb, p.sb, b2); got != "second" {
		t.Errorf("the later write was lost on the way: public_id in b = %q (%+v)", got, rep)
	}
	got, err := p.b.(storage.DrawingProvider).PositionDrawings().Drawing(p.cb, p.sb, b2)
	if err != nil || !reflect.DeepEqual(got, marks) {
		t.Errorf("the later drawing was lost on the way: %+v, %v", got, err)
	}
	// The peer answers with what it now holds: the same write, a no-op.
	back, err := changeset.Export(p.cb, p.b, p.sb, storage.Cursor{}, 1_000_000)
	if err != nil {
		t.Fatal(err)
	}
	answer := changeset.Set{}
	for _, r := range back.Records {
		if r.UUID == u2 {
			answer.Records = append(answer.Records, r)
		}
	}
	if rep, err := changeset.Import(p.ca, p.a, p.sa, answer); err != nil || rep.Applied != 0 {
		t.Errorf("the peer's answer applied: %+v, %v", rep, err)
	}
	if got := publicIDOf(t, p.a, p.ca, p.sa, p2); got != "second" {
		t.Errorf("public_id in a = %q after the peer answered", got)
	}

	// The libraries go on to other scenarios: nothing stays dated an hour ahead,
	// and the peer holds what this one wrote.
	present := stamp(0)
	for _, w := range []struct{ family, uuid string }{{"position", u}, {"collection", cu}} {
		op := storage.ChangeUpdate
		if w.family == "collection" {
			op = storage.ChangeDelete
		}
		if err := journal.Mark(p.ca, p.sa, w.family, w.uuid, op, present); err != nil {
			t.Fatal(err)
		}
	}
	if err := journal.SetPartFact(p.ca, p.sa, storage.PartFact{PositionID: pa, Part: storage.PartDrawing, At: present}); err != nil {
		t.Fatal(err)
	}
	p.send()
}

// A date taken as now must not fall under the date the object holds: the record
// is the later one by its own date, and would lose to what it follows. Dates are
// rewritten as a clock ahead of this library's would have set them: the first
// keeps its date, within the slack, the second is far past it.
func scenarioClampOverHeld(p *csPair) {
	t := p.t
	p.catchUp()
	stamp := func(d time.Duration) string { return time.Now().UTC().Add(d).Format(storage.ChangedAtLayout) }
	// send carries a's changes after the cursor, dated d ahead, the drawing too.
	send := func(d time.Duration) changeset.Report {
		t.Helper()
		set, err := changeset.Export(p.ca, p.a, p.sa, p.cursorFrom, 1000)
		if err != nil {
			t.Fatal(err)
		}
		p.cursorFrom = set.Cursor
		at := stamp(d)
		for i := range set.Records {
			r := &set.Records[i]
			r.ChangedAt = at
			if r.Family != "position" {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal(r.Payload, &m); err != nil {
				t.Fatal(err)
			}
			if _, ok := m["drawingAt"]; ok {
				m["drawingAt"] = at
			}
			if r.Payload, err = json.Marshal(m); err != nil {
				t.Fatal(err)
			}
		}
		rep, err := changeset.Import(p.cb, p.b, p.sb, set)
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	ids := p.a.(storage.PublicIDProvider).PublicIDs()
	drawings := p.a.(storage.DrawingProvider).PositionDrawings()
	square := func(n int) []domain.DrawingMark {
		return []domain.DrawingMark{{Kind: domain.DrawingSquare, From: n, To: n, Color: "green"}}
	}
	cid, err := p.a.Collections().Create(p.ca, p.sa, "Clamp one", "")
	if err != nil {
		t.Fatal(err)
	}
	q := provenancePos(58)
	pid, err := p.a.Positions().Save(p.ca, p.sa, &q)
	if err != nil {
		t.Fatal(err)
	}
	if err := drawings.SetDrawing(p.ca, p.sa, pid, square(7)); err != nil {
		t.Fatal(err)
	}
	cu, u := famUUID(t, p.a, p.ca, p.sa, "collection", cid), famUUID(t, p.a, p.ca, p.sa, "position", pid)
	const kept, past = 700 * time.Millisecond, time.Hour
	if rep := send(kept); rep.Clamped != 0 {
		t.Fatalf("a date within the slack was clamped: %+v", rep)
	}
	bcid, okc := famID(p.b, p.cb, p.sb, "collection", cu)
	bpid, okp := famID(p.b, p.cb, p.sb, "position", u)
	if !okc || !okp {
		t.Fatal("the objects did not arrive")
	}
	held := p.entry(p.b, p.cb, p.sb, cu).ChangedAt

	if err := p.a.Collections().Update(p.ca, p.sa, cid, "Clamp two", ""); err != nil {
		t.Fatal(err)
	}
	if err := ids.SetPublicID(p.ca, p.sa, pid, "two"); err != nil {
		t.Fatal(err)
	}
	marks := square(8)
	if err := drawings.SetDrawing(p.ca, p.sa, pid, marks); err != nil {
		t.Fatal(err)
	}
	if rep := send(past); rep.Clamped != 2 || rep.Older != 0 {
		t.Errorf("a record far ahead: %+v, want both clamped and none older", rep)
	}
	if c, err := p.b.Collections().Get(p.cb, p.sb, bcid); err != nil || c.Name != "Clamp two" {
		t.Errorf("the later collection was lost: %+v, %v", c, err)
	}
	if got := publicIDOf(t, p.b, p.cb, p.sb, bpid); got != "two" {
		t.Errorf("the later public_id was lost: %q", got)
	}
	if got, err := p.b.(storage.DrawingProvider).PositionDrawings().Drawing(p.cb, p.sb, bpid); err != nil || !reflect.DeepEqual(got, marks) {
		t.Errorf("the later drawing was lost: %+v, %v", got, err)
	}
	if at := p.entry(p.b, p.cb, p.sb, cu).ChangedAt; at <= held || at > stamp(2*time.Second) {
		t.Errorf("the record is held at %s, want just past %s and not its own far date", at, held)
	}

	// Nor when what is held is itself past the slack: a clock set back since.
	journalB := p.b.(storage.ChangeJournalProvider).ChangeJournal()
	heldFar := stamp(past / 2)
	if err := journalB.Mark(p.cb, p.sb, "collection", cu, storage.ChangeUpdate, heldFar); err != nil {
		t.Fatal(err)
	}
	if err := p.a.Collections().Update(p.ca, p.sa, cid, "Clamp far", ""); err != nil {
		t.Fatal(err)
	}
	if rep := send(past); rep.Applied != 1 || rep.Clamped != 1 {
		t.Errorf("a record later than a date held past the slack: %+v", rep)
	}
	if c, err := p.b.Collections().Get(p.cb, p.sb, bcid); err != nil || c.Name != "Clamp far" {
		t.Errorf("the later collection was lost over a date past the slack: %+v, %v", c, err)
	}
	if at := p.entry(p.b, p.cb, p.sb, cu).ChangedAt; at <= heldFar {
		t.Errorf("the record is held at %s, not past %s", at, heldFar)
	}

	// A record older than what is held, even dated ahead of the clock, stays older.
	if err := journalB.Mark(p.cb, p.sb, "collection", cu, storage.ChangeUpdate, stamp(2*past)); err != nil {
		t.Fatal(err)
	}
	if err := p.a.Collections().Update(p.ca, p.sa, cid, "Clamp three", ""); err != nil {
		t.Fatal(err)
	}
	if rep := send(past); rep.Older != 1 || rep.Applied != 0 {
		t.Errorf("a record older than the date held: %+v", rep)
	}
	if c, err := p.b.Collections().Get(p.cb, p.sb, bcid); err != nil || c.Name != "Clamp far" {
		t.Errorf("an older record took over: %+v, %v", c, err)
	}

	// The libraries go on to other scenarios: b ends as a holds, dated as a is.
	p.cursorFrom = storage.Cursor{}
	journalA := p.a.(storage.ChangeJournalProvider).ChangeJournal()
	if err := journalB.Mark(p.cb, p.sb, "collection", cu, storage.ChangeUpdate, p.entry(p.a, p.ca, p.sa, cu).ChangedAt); err != nil {
		t.Fatal(err)
	}
	if err := p.b.Collections().Update(p.cb, p.sb, bcid, "Clamp three", ""); err != nil {
		t.Fatal(err)
	}
	if err := journalB.Mark(p.cb, p.sb, "collection", cu, storage.ChangeUpdate, p.entry(p.a, p.ca, p.sa, cu).ChangedAt); err != nil {
		t.Fatal(err)
	}
	if err := journalB.Mark(p.cb, p.sb, "position", u, storage.ChangeUpdate, p.entry(p.a, p.ca, p.sa, u).ChangedAt); err != nil {
		t.Fatal(err)
	}
	f, _, err := journalA.PartFact(p.ca, p.sa, pid, storage.PartDrawing)
	if err != nil {
		t.Fatal(err)
	}
	if err := journalB.SetPartFact(p.cb, p.sb, storage.PartFact{PositionID: bpid, Part: storage.PartDrawing, At: f.At}); err != nil {
		t.Fatal(err)
	}
}

// A position's drawing and its link to the position it derives from travel
// with it: writing either is an edit the journal shows, the link names its
// origin by board (the ids differ between libraries), an empty drawing and a
// cleared link are carried too, and a variant that arrives before its origin
// is linked once the set is in.
func scenarioDrawingAndDerivation(p *csPair) {
	t := p.t
	p.catchUp()
	// b holds one more position than a, so no id agrees by luck.
	pz := provenancePos(20)
	_, _ = p.b.Positions().Save(p.cb, p.sb, &pz)
	qx, qy := provenancePos(21), provenancePos(22)
	x, _ := p.a.Positions().Save(p.ca, p.sa, &qx)
	y, _ := p.a.Positions().Save(p.ca, p.sa, &qy)
	ux, uy := famUUID(t, p.a, p.ca, p.sa, "position", x), famUUID(t, p.a, p.ca, p.sa, "position", y)
	p.send()
	bx, okx := famID(p.b, p.cb, p.sb, "position", ux)
	by, oky := famID(p.b, p.cb, p.sb, "position", uy)
	if !okx || !oky {
		t.Fatal("the positions did not arrive")
	}
	draw := func(s storage.Storage, c context.Context, sc string, id int64) []domain.DrawingMark {
		m, err := s.(storage.DrawingProvider).PositionDrawings().Drawing(c, sc, id)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	origin := func(s storage.Storage, c context.Context, sc string, id int64) *domain.Derivation {
		d, err := s.(storage.DerivationProvider).PositionDerivations().DerivedFrom(c, sc, id)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}

	marks := []domain.DrawingMark{
		{Kind: domain.DrawingArrow, From: 13, To: 7, Color: "red"},
		{Kind: domain.DrawingSquare, From: 6, To: 6, Color: "blue"},
	}
	before := p.entry(p.a, p.ca, p.sa, ux)
	tick()
	if err := p.a.(storage.DrawingProvider).PositionDrawings().SetDrawing(p.ca, p.sa, x, marks); err != nil {
		t.Fatal(err)
	}
	if after := p.entry(p.a, p.ca, p.sa, ux); after.ChangedAt <= before.ChangedAt || after.Op != storage.ChangeUpdate {
		t.Errorf("drawing a position left the journal at %+v (was %+v)", after, before)
	}
	before = p.entry(p.a, p.ca, p.sa, uy)
	tick()
	if err := p.a.(storage.DerivationProvider).PositionDerivations().SetDerivedFrom(p.ca, p.sa, y, &domain.Derivation{FromID: x, Move: "13/7"}); err != nil {
		t.Fatal(err)
	}
	if after := p.entry(p.a, p.ca, p.sa, uy); after.ChangedAt <= before.ChangedAt || after.Op != storage.ChangeUpdate {
		t.Errorf("linking a variant left the journal at %+v (was %+v)", after, before)
	}
	p.send()
	if got := draw(p.b, p.cb, p.sb, bx); !reflect.DeepEqual(got, marks) {
		t.Errorf("drawing in b = %+v, want %+v", got, marks)
	}
	if d := origin(p.b, p.cb, p.sb, by); d == nil || d.FromID != bx || d.Move != "13/7" {
		t.Errorf("the link in b = %+v, want position %d by 13/7 (b's own id, not a's %d)", d, bx, x)
	}
	if rep := p.replay(); rep.Applied != 0 {
		t.Errorf("a replay applied %+v", rep)
	}

	// The way back: b clears the drawing and the link; a follows.
	tick()
	if err := p.b.(storage.DrawingProvider).PositionDrawings().SetDrawing(p.cb, p.sb, bx, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.b.(storage.DerivationProvider).PositionDerivations().SetDerivedFrom(p.cb, p.sb, by, nil); err != nil {
		t.Fatal(err)
	}
	back := p.swapped()
	back.catchUp()
	back.cursorFrom = storage.Cursor{}
	back.send()
	if got := draw(p.a, p.ca, p.sa, x); len(got) != 0 {
		t.Errorf("a cleared drawing came back as %+v", got)
	}
	if d := origin(p.a, p.ca, p.sa, y); d != nil {
		t.Errorf("a cleared link came back as %+v", d)
	}

	// A variant that arrives before its origin: its record is first in the set.
	qo, qv := provenancePos(23), provenancePos(24)
	o, _ := p.a.Positions().Save(p.ca, p.sa, &qo)
	v, _ := p.a.Positions().Save(p.ca, p.sa, &qv)
	if err := p.a.(storage.DerivationProvider).PositionDerivations().SetDerivedFrom(p.ca, p.sa, v, &domain.Derivation{FromID: o}); err != nil {
		t.Fatal(err)
	}
	tick()
	if err := p.a.(storage.DrawingProvider).PositionDrawings().SetDrawing(p.ca, p.sa, o, marks[:1]); err != nil {
		t.Fatal(err)
	}
	uo, uv := famUUID(t, p.a, p.ca, p.sa, "position", o), famUUID(t, p.a, p.ca, p.sa, "position", v)
	p.cursorFrom = storage.Cursor{}
	rep := p.send()
	bo, _ := famID(p.b, p.cb, p.sb, "position", uo)
	bv, _ := famID(p.b, p.cb, p.sb, "position", uv)
	if d := origin(p.b, p.cb, p.sb, bv); d == nil || d.FromID != bo {
		t.Errorf("a variant sent before its origin is linked to %+v, want position %d", d, bo)
	}
	if len(rep.Missing) != 0 {
		t.Errorf("a link resolved at the end of the set was reported missing: %+v", rep.Missing)
	}
	// Linking it late did not date it newer than the record it came with.
	if ea, eb := p.entry(p.a, p.ca, p.sa, uv), p.entry(p.b, p.cb, p.sb, uv); ea.ChangedAt != eb.ChangedAt {
		t.Errorf("journals disagree on the variant: %+v vs %+v", ea, eb)
	}
	if rep := p.replay(); rep.Applied != 0 {
		t.Errorf("a replay applied %+v", rep)
	}

	// The cascade that takes a drawn position's marks and its links does not
	// turn its delete into an update.
	tick()
	if err := p.a.Positions().Delete(p.ca, p.sa, o); err != nil {
		t.Fatal(err)
	}
	if e := p.entry(p.a, p.ca, p.sa, uo); e.Op != storage.ChangeDelete {
		t.Errorf("deleting a drawn origin left the journal at %+v, want a delete", e)
	}
	if e := p.entry(p.a, p.ca, p.sa, uv); e.Op != storage.ChangeUpdate {
		t.Errorf("the variant of a deleted origin is journaled %+v, want an update (its link went)", e)
	}
	p.send()
	if _, ok := famID(p.b, p.cb, p.sb, "position", uo); ok {
		t.Error("the deleted origin is still in b")
	}
	if d := origin(p.b, p.cb, p.sb, bv); d != nil {
		t.Errorf("the variant keeps a link to a deleted origin in b: %+v", d)
	}
}

// scenarioMatchVideoFromAnOlderPeer: a payload with the stored source and
// neither link nor interval, as a binary older than 2.70.0 writes it, keeps
// the link and the interval the receiving library holds.
func scenarioMatchVideoFromAnOlderPeer(p *csPair) {
	t := p.t
	p.catchUp()
	start, end := int64(1000), int64(9000)
	src, link := "a.mp4", "https://example.com/v"
	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 5,
		MatchDate: time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC), GameCount: 0,
		MatchHash: "cs-video", CanonicalHash: "cs-video-canon",
		VideoSource: &src, VideoURL: &link, VideoStartMS: &start, VideoEndMS: &end}
	mid, err := p.a.Matches().Save(p.ca, p.sa, &m)
	if err != nil {
		t.Fatal(err)
	}
	u := famUUID(t, p.a, p.ca, p.sa, "match", mid)
	p.send()
	bid, ok := famID(p.b, p.cb, p.sb, "match", u)
	if !ok {
		t.Fatal("the match did not arrive under its uuid")
	}

	tick()
	if err := p.a.Matches().UpdateComment(p.ca, p.sa, mid, "from the older peer"); err != nil {
		t.Fatal(err)
	}
	set, err := changeset.Export(p.ca, p.a, p.sa, p.cursorFrom, 1000)
	if err != nil {
		t.Fatal(err)
	}
	p.cursorFrom = set.Cursor
	for i, r := range set.Records {
		if r.Family != "match" || len(r.Payload) == 0 {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal(r.Payload, &payload); err != nil {
			t.Fatal(err)
		}
		delete(payload, "videoStated")
		header := payload["match"].(map[string]any)
		delete(header, "video_url")
		delete(header, "video_start_ms")
		delete(header, "video_end_ms")
		if set.Records[i].Payload, err = json.Marshal(payload); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := changeset.Import(p.cb, p.b, p.sb, set); err != nil {
		t.Fatal(err)
	}
	got, err := p.b.Matches().Get(p.cb, p.sb, bid)
	if err != nil {
		t.Fatal(err)
	}
	if got.Comment != "from the older peer" {
		t.Errorf("the note did not travel: %q", got.Comment)
	}
	if v := got.Video(); v.Source != src || v.URL != link || v.StartMS == nil || *v.StartMS != start || v.EndMS == nil || *v.EndMS != end {
		t.Errorf("video after the older peer's change = %+v, want the link and the interval kept", v)
	}
}

// scenarioMatchVideoClearedByAPeer: a peer that states the whole video
// carries the removal of its link and interval, the source kept, then the
// removal of the whole video.
func scenarioMatchVideoClearedByAPeer(p *csPair) {
	t := p.t
	p.catchUp()
	start, end := int64(1000), int64(9000)
	src, link := "a.mp4", "https://example.com/v"
	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 5,
		MatchDate: time.Date(2025, 1, 4, 0, 0, 0, 0, time.UTC),
		MatchHash: "cs-video-cleared", CanonicalHash: "cs-video-cleared-canon",
		VideoSource: &src, VideoURL: &link, VideoStartMS: &start, VideoEndMS: &end}
	mid, err := p.a.Matches().Save(p.ca, p.sa, &m)
	if err != nil {
		t.Fatal(err)
	}
	u := famUUID(t, p.a, p.ca, p.sa, "match", mid)
	p.send()
	bid, ok := famID(p.b, p.cb, p.sb, "match", u)
	if !ok {
		t.Fatal("the match did not arrive under its uuid")
	}
	video := func() domain.MatchVideo {
		got, err := p.b.Matches().Get(p.cb, p.sb, bid)
		if err != nil {
			t.Fatal(err)
		}
		return got.Video()
	}
	if v := video(); v.URL != link {
		t.Fatalf("video in b = %+v, want the link", v)
	}

	tick()
	if err := p.a.Matches().SetVideo(p.ca, p.sa, mid, domain.MatchVideo{Source: src}); err != nil {
		t.Fatal(err)
	}
	p.send()
	if v := video(); v != (domain.MatchVideo{Source: src}) {
		t.Errorf("video in b after the link and the interval were removed = %+v, want the source alone", v)
	}

	// b's own edit, sent back, must not revive the link it saw removed.
	tick()
	bStart, bEnd := int64(2000), int64(8000)
	if err := p.b.Matches().SetVideo(p.cb, p.sb, bid, domain.MatchVideo{Source: src, StartMS: &bStart, EndMS: &bEnd}); err != nil {
		t.Fatal(err)
	}
	p.back()
	got, err := p.a.Matches().Get(p.ca, p.sa, mid)
	if err != nil {
		t.Fatal(err)
	}
	if v := got.Video(); v.URL != "" || v.StartMS == nil || *v.StartMS != bStart || v.EndMS == nil || *v.EndMS != bEnd {
		t.Errorf("video in a after b changed the interval = %+v, want b's interval and no link", v)
	}

	tick()
	if err := p.a.Matches().SetVideo(p.ca, p.sa, mid, domain.MatchVideo{}); err != nil {
		t.Fatal(err)
	}
	p.send()
	if v := video(); v != (domain.MatchVideo{}) {
		t.Errorf("video in b after it was detached = %+v, want none", v)
	}
}
