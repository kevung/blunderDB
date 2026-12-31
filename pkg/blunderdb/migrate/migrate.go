// Package migrate copies a single-user blunderDB database (typically SQLite,
// scope "") into another backend (typically PostgreSQL) under a chosen tenant
// scope. It is backend-agnostic: Run takes two storage.Storage values, reads
// every family from the source and writes it to the destination through the
// same interface, remapping the auto-assigned primary keys (and the foreign
// keys that reference them) as it goes.
//
// Scope: it covers the core user data — positions, their analyses and comments,
// matches (games + moves), tournaments (+ match links) and collections (+
// membership) and lessons (+ steps, re-pointed at the migrated collections and
// positions). App-state families (anki decks/cards, filter library, search and
// command history, session state) are intentionally NOT migrated, and reported
// as such in NotMigrated. The library's error and blunder thresholds
// (ADR-0046) ARE carried: they decide what the counts mean. So are the match
// equity tables, the current one, and the table each analysis was valued
// with (ADR-0068): a gammonNet verdict read under another table is wrong.
package migrate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// Options tunes a migration.
type Options struct {
	// DryRun reads and counts the source without writing to the destination.
	DryRun bool

	// OnConflict controls what happens when the destination scope already
	// holds data. "" (default) aborts with a clear error; "skip" proceeds and
	// lets position Zobrist de-duplication merge silently.
	OnConflict string

	// Progress, when set, is called once per family with the running totals.
	Progress func(Report)
}

// NotMigrated counts what the source holds and the migration deliberately
// leaves behind (see the package doc), so the caller can name the numbers
// rather than claim "done".
type NotMigrated struct {
	AnkiCards int `json:"anki_cards"`
}

// Any reports whether anything at all was left behind.
func (n NotMigrated) Any() bool { return n.AnkiCards > 0 }

// Report tallies what was copied (or, in a dry run, what would be).
type Report struct {
	Positions   int `json:"positions"`
	Analyses    int `json:"analyses"`
	Comments    int `json:"comments"`
	Tournaments int `json:"tournaments"`
	Matches     int `json:"matches"`
	Games       int `json:"games"`
	Moves       int `json:"moves"`
	Collections int `json:"collections"`
	Duels       int `json:"duels"`
	Lessons     int `json:"lessons"`

	// NotMigrated is what the source holds and this tool does not copy.
	NotMigrated NotMigrated `json:"not_migrated"`
}

// Run migrates src into dst under scope. All destination writes happen inside a
// single transaction: on any error nothing is committed, so a failed migration
// leaves dst untouched and the user can simply re-run.
func Run(ctx context.Context, src, dst storage.Storage, scope string, opts Options) (Report, error) {
	var rep Report

	// A tenant is a positive decimal integer (ADR-0005); the PostgreSQL
	// backend panics on anything else rather than collapsing it onto tenant 0,
	// so validate up front and fail cleanly.
	if _, err := storage.ParseTenant(scope); err != nil {
		return rep, fmt.Errorf("migrate: %w", err)
	}

	if !opts.DryRun && opts.OnConflict != "skip" {
		// Ask for the headline counts rather than listing one position: a
		// destination holding matches but no position (a partial run) is not
		// empty.
		counts, err := dst.Metadata().Counts(ctx, scope)
		if err != nil {
			return rep, fmt.Errorf("migrate: probe destination: %w", err)
		}
		if held := nonEmpty(counts); held != "" {
			return rep, fmt.Errorf("migrate: destination scope %q already holds %s; use --on-conflict skip to merge", scope, held)
		}
	}

	if opts.DryRun {
		return dryRun(ctx, src, scope)
	}

	tx, err := dst.BeginTx(ctx)
	if err != nil {
		return rep, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	m := &mover{ctx: ctx, src: src, dst: tx, scope: scope, opts: opts}
	if err := m.run(&rep); err != nil {
		return rep, err
	}

	if err := ctx.Err(); err != nil {
		return rep, err
	}
	if err := tx.Commit(); err != nil {
		return rep, fmt.Errorf("migrate: commit: %w", err)
	}
	committed = true
	rep.NotMigrated = leftBehind(ctx, src)
	return rep, nil
}

// mover holds the migration state: the source/destination handles and the
// per-table oldID→newID remaps.
type mover struct {
	ctx   context.Context
	src   storage.Storage
	dst   storage.Tx
	scope string
	opts  Options

	posID  map[int64]int64
	tourID map[int64]int64
	collID map[int64]int64
	tables *mets.Carrier
}

func (m *mover) progress(rep *Report) {
	if m.opts.Progress != nil {
		m.opts.Progress(*rep)
	}
}

func (m *mover) run(rep *Report) error {
	m.posID = make(map[int64]int64)
	m.tourID = make(map[int64]int64)
	m.collID = make(map[int64]int64)

	// Before any copy: a destination that cannot refresh its statistics says
	// so now, not after the positions phase.
	if err := m.refreshStats(); err != nil {
		return err
	}

	phases := []struct {
		name string
		copy func() error
		rows func() int
	}{
		{"tables", m.copyTables, func() int { return 0 }},
		{"positions", func() error { return m.copyPositions(rep) }, func() int { return rep.Positions }},
		{"tournaments", func() error { return m.copyTournaments(rep) }, func() int { return rep.Tournaments }},
		{"matches", func() error { return m.copyMatches(rep) }, func() int { return rep.Matches }},
		{"analysis columns", m.rescoreAnalyses, func() int { return 0 }},
		{"collections", func() error { return m.copyCollections(rep) }, func() int { return rep.Collections }},
		{"library settings", m.copyLibrarySettings, func() int { return 0 }},
		{"lessons", func() error { return m.copyLessons(rep) }, func() int { return rep.Lessons }},
		{"duels", func() error { return m.copyDuels(rep) }, func() int { return rep.Duels }},
	}
	for _, ph := range phases {
		began := time.Now()
		if err := ph.copy(); err != nil {
			return err
		}
		// One line per phase: a long migration says where it is, and how long
		// each family took.
		slog.Info("migrate: phase copied", "phase", ph.name, "rows", ph.rows(),
			"elapsed", time.Since(began).Round(time.Millisecond))
	}
	return nil
}

// copyLessons carries each Lesson with its Steps in reading order. A Step's
// Collection and Position are re-pointed through the remaps; one the
// migration did not carry becomes a text-only Step, as a deletion would.
func (m *mover) copyLessons(rep *Report) error {
	heads, err := m.src.Lessons().List(m.ctx, "")
	if err != nil {
		return fmt.Errorf("migrate: list lessons: %w", err)
	}
	for _, h := range heads {
		l, err := m.src.Lessons().Get(m.ctx, "", h.ID)
		if err != nil {
			return fmt.Errorf("migrate: read lesson %q: %w", h.Name, err)
		}
		newID, err := m.dst.Lessons().Create(m.ctx, m.scope, l.Name, l.Description)
		if err != nil {
			return fmt.Errorf("migrate: create lesson %q: %w", l.Name, err)
		}
		for _, st := range l.Steps {
			st.CollectionID = m.collID[st.CollectionID]
			st.PositionID = m.posID[st.PositionID]
			if _, err := m.dst.Lessons().AddStep(m.ctx, m.scope, newID, st); err != nil {
				return fmt.Errorf("migrate: add step to lesson %q: %w", l.Name, err)
			}
		}
		rep.Lessons++
	}
	m.progress(rep)
	return nil
}

// copyOrigin carries the origin of a Match played here: it is a fact of the
// Match, which a .mat export and a reopening as a Transcription both read.
func (m *mover) copyOrigin(oldMatchID, newMatchID int64) error {
	o, err := m.src.Duels().Origin(m.ctx, "", oldMatchID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("migrate: origin of match %d: %w", oldMatchID, err)
	}
	o.MatchID = newMatchID
	if err := m.dst.Duels().SetOrigin(m.ctx, m.scope, o); err != nil {
		return fmt.Errorf("migrate: origin of match %d: %w", oldMatchID, err)
	}
	return nil
}

// copyDuels carries the Duels, seed included, so that each one resumes on the
// new backend with the same dice to come. Unlike an export, a migration moves
// the library to another backend of the same operator, not to a reader: the
// seed stays sealed in storage there as it was here. Every Duel arrives in
// suspense: nobody plays it on the new backend until someone opens it, so its
// clocks must not run meanwhile. One open at the source keeps the instant its
// awaited decision started, and opening it there counts nothing of the gap
// and marks that decision's duration unknown.
func (m *mover) copyDuels(rep *Report) error {
	var ids []int64
	for e, err := range m.src.Duels().List(m.ctx, "") {
		if err != nil {
			return fmt.Errorf("migrate: list duels: %w", err)
		}
		ids = append(ids, e.ID)
	}
	for _, id := range ids {
		d, err := m.src.Duels().Get(m.ctx, "", id)
		if err != nil {
			return fmt.Errorf("migrate: read duel %d: %w", id, err)
		}
		d.ID, d.Open = 0, false
		if _, err := m.dst.Duels().Save(m.ctx, m.scope, d); err != nil {
			return fmt.Errorf("migrate: save duel %q: %w", d.Label, err)
		}
		rep.Duels++
	}
	m.progress(rep)
	return nil
}

// copyLibrarySettings carries the library's own settings across (ADR-0046): the
// two thresholds, and the Pile's designation, translated to the destination's
// collection id so the first gesture there finds the Pile instead of creating a
// second one. Two integers and a pointer, not a family, so the Report does not
// count them. Defaults are not written.
func (m *mover) copyLibrarySettings() error {
	settings, err := m.src.LibrarySettings().Load(m.ctx, "")
	if err != nil {
		return fmt.Errorf("read library settings: %w", err)
	}
	if settings != storage.DefaultLibrarySettings() {
		if err := m.dst.LibrarySettings().Save(m.ctx, m.scope, settings); err != nil {
			return fmt.Errorf("write library settings: %w", err)
		}
	}
	// The spaced-repetition defaults (ADR-0123) are what every deck that does
	// not own a setting schedules with: left behind, the decks would change
	// pace on the way.
	anki, err := m.src.Anki().AnkiDefaults(m.ctx, "")
	if err != nil {
		return fmt.Errorf("read anki defaults: %w", err)
	}
	if !reflect.DeepEqual(anki, domain.DefaultAnkiSettings()) {
		if err := m.dst.Anki().SaveAnkiDefaults(m.ctx, m.scope, anki); err != nil {
			return fmt.Errorf("write anki defaults: %w", err)
		}
	}
	pile, err := m.src.LibrarySettings().PileCollection(m.ctx, "")
	if err != nil {
		return fmt.Errorf("read pile collection: %w", err)
	}
	if newID, ok := m.collID[pile]; ok {
		if err := m.dst.LibrarySettings().SetPileCollection(m.ctx, m.scope, newID); err != nil {
			return fmt.Errorf("write pile collection: %w", err)
		}
	}
	main, err := m.src.LibrarySettings().MainPlayer(m.ctx, "")
	if err != nil {
		return fmt.Errorf("read main player: %w", err)
	}
	if main != "" {
		if err := m.dst.LibrarySettings().SetMainPlayer(m.ctx, m.scope, main); err != nil {
			return fmt.Errorf("write main player: %w", err)
		}
	}
	return nil
}

// copyTables copies every match equity table, cited or not, and the current
// one: a migration moves the whole library, not an export of it.
func (m *mover) copyTables() error {
	tables, err := mets.ReadTables(m.ctx, m.src.MatchEquityTables(), "")
	if err != nil {
		return fmt.Errorf("migrate: read match equity tables: %w", err)
	}
	m.tables = mets.NewCarrier("migration", m.dst.MatchEquityTables(), m.scope, tables)
	for _, t := range tables {
		if _, err := m.tables.Target(m.ctx, t.ID); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	cur, err := m.src.MatchEquityTables().Current(m.ctx, "")
	if err != nil || cur == nil {
		return err
	}
	id, err := m.tables.Target(m.ctx, cur.ID)
	if err != nil {
		return err
	}
	return m.dst.MatchEquityTables().SetCurrent(m.ctx, m.scope, id)
}

// copyBatch is how many positions one round of copyPositions carries: one
// pipeline of inserts, one of analyses, a handful of reads around them.
const copyBatch = 1000

// copyPositions copies every position (and its analysis + comments), building
// the position id remap that later families rely on. The source list is drained
// before issuing follow-up reads to avoid grabbing a second connection inside
// the iterator. Positions go by copyBatch: a destination across a network pays
// a round trip per statement, and one per row made a library of 300 000
// positions take hours.
func (m *mover) copyPositions(rep *Report) error {
	var positions []*domain.Position
	for p, err := range m.src.Positions().List(m.ctx, "", storage.ListOpts{}) {
		if err != nil {
			return fmt.Errorf("migrate: list positions: %w", err)
		}
		pc := *p
		positions = append(positions, &pc)
	}

	for start := 0; start < len(positions); start += copyBatch {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		if err := m.copyPositionBatch(rep, positions[start:min(start+copyBatch, len(positions))]); err != nil {
			return err
		}
	}
	if err := m.checkAnalysesRead(rep); err != nil {
		return err
	}
	m.progress(rep)
	return nil
}

// copyPositionBatch copies one batch of positions with their analyses, the
// tables those were valued with, and their comments. A position the
// destination did not hold before is named fresh to the analysis store: the
// migration made it, so nothing else reaches it yet and there is no
// ownership to check.
func (m *mover) copyPositionBatch(rep *Report, batch []*domain.Position) error {
	oldIDs := make([]int64, len(batch))
	copies := make([]*domain.Position, len(batch))
	for i, p := range batch {
		oldIDs[i] = p.ID
		pc := *p
		pc.ID = 0
		copies[i] = &pc
	}
	newIDs, created, err := m.dst.Positions().SaveMany(m.ctx, m.scope, copies)
	if err != nil {
		return fmt.Errorf("migrate: save positions %d-%d: %w", oldIDs[0], oldIDs[len(oldIDs)-1], err)
	}
	var fresh []int64
	for i, oldID := range oldIDs {
		m.posID[oldID] = newIDs[i]
		if created[i] {
			fresh = append(fresh, newIDs[i])
		}
	}
	rep.Positions += len(batch)

	analyses, err := m.src.Analyses().LoadMany(m.ctx, "", oldIDs)
	if err != nil {
		return fmt.Errorf("migrate: load analyses of positions %d-%d: %w", oldIDs[0], oldIDs[len(oldIDs)-1], err)
	}
	if len(analyses) > 0 {
		byNew := make(map[int64]*domain.PositionAnalysis, len(analyses))
		for oldID, a := range analyses {
			byNew[m.posID[oldID]] = a
		}
		if err := m.dst.Analyses().SaveMany(storage.WithFreshPositions(m.ctx, fresh), m.scope, byNew); err != nil {
			return fmt.Errorf("migrate: save analyses of positions %d-%d: %w", oldIDs[0], oldIDs[len(oldIDs)-1], err)
		}
		if err := m.copyAnalysisTables(slices.Sorted(maps.Keys(analyses))); err != nil {
			return err
		}
		rep.Analyses += len(analyses)
	}

	comments, err := m.src.Comments().ByPositions(m.ctx, "", oldIDs)
	if err != nil {
		return fmt.Errorf("migrate: read comments of positions %d-%d: %w", oldIDs[0], oldIDs[len(oldIDs)-1], err)
	}
	for _, oldID := range oldIDs {
		for _, c := range comments[oldID] {
			if _, err := m.dst.Comments().AddFrom(storage.WithCarriedComment(m.ctx, c.Author, c.Signature), m.scope, m.posID[oldID], c.Text, c.Origin); err != nil {
				return fmt.Errorf("migrate: add comment for position %d: %w", oldID, err)
			}
			rep.Comments++
		}
	}
	return nil
}

// checkAnalysesRead fails the migration when fewer analyses came across than
// the source holds: LoadMany leaves out a payload it cannot decode, and a
// migration must not drop one in silence.
func (m *mover) checkAnalysesRead(rep *Report) error {
	held, err := m.src.Analyses().CountPositionsWithAnalysisRow(m.ctx, "")
	if err != nil {
		return fmt.Errorf("migrate: count analysis rows: %w", err)
	}
	if rep.Analyses < held {
		return fmt.Errorf("migrate: %d of the source's %d analyses could not be read", held-rep.Analyses, held)
	}
	return nil
}

// copyAnalysisTables names on the copied analyses of oldIDs the tables the
// source's were valued with; Save leaves a new analysis on the built-in one.
func (m *mover) copyAnalysisTables(oldIDs []int64) error {
	srcMETs, err := m.src.MatchEquityTables().OfAnalyses(m.ctx, "", oldIDs)
	if err != nil {
		return fmt.Errorf("migrate: read tables of analyses: %w", err)
	}
	byTable := map[int64][]int64{}
	for _, oldID := range oldIDs {
		srcMET, ok := srcMETs[oldID]
		if !ok {
			continue
		}
		met, err := m.tables.Target(m.ctx, srcMET)
		if err != nil {
			return err
		}
		if met != 0 {
			byTable[met] = append(byTable[met], m.posID[oldID])
		}
	}
	for _, met := range slices.Sorted(maps.Keys(byTable)) {
		if err := m.dst.MatchEquityTables().TagAnalyses(m.ctx, m.scope, met, byTable[met]); err != nil {
			return err
		}
	}
	return nil
}

func (m *mover) copyTournaments(rep *Report) error {
	var tournaments []*domain.Tournament
	for tr, err := range m.src.Tournaments().List(m.ctx, "", storage.ListOpts{}) {
		if err != nil {
			return fmt.Errorf("migrate: list tournaments: %w", err)
		}
		tc := *tr
		tournaments = append(tournaments, &tc)
	}

	for _, tr := range tournaments {
		newID, err := m.dst.Tournaments().Create(m.ctx, m.scope, tr.Name, tr.Date, tr.Location)
		if err != nil {
			return fmt.Errorf("migrate: create tournament %q: %w", tr.Name, err)
		}
		if tr.Comment != "" {
			if err := m.dst.Tournaments().UpdateComment(m.ctx, m.scope, newID, tr.Comment); err != nil {
				return fmt.Errorf("migrate: set tournament comment: %w", err)
			}
		}
		if tr.Origin != "" {
			if err := m.dst.Tournaments().UpdateOrigin(m.ctx, m.scope, newID, tr.Origin); err != nil {
				return fmt.Errorf("migrate: set tournament origin: %w", err)
			}
		}
		m.tourID[tr.ID] = newID
		rep.Tournaments++
	}
	m.progress(rep)
	return nil
}

// matchChunk is how many matches share one CreateGames and one CreateMoves:
// a server backend pays a round trip per call, not per row.
const matchChunk = 200

// copyMatches copies matches with their games and moves, remapping match→game→
// move foreign keys and each move's position id. A match is saved already
// pointing at its (remapped) tournament; the tournament orders are set once
// per tournament at the end, so no match costs a read of its tournament's
// current order.
func (m *mover) copyMatches(rep *Report) error {
	var matches []*domain.Match
	for mt, err := range m.src.Matches().List(m.ctx, "", storage.MatchListOpts{}) {
		if err != nil {
			return fmt.Errorf("migrate: list matches: %w", err)
		}
		mc := *mt
		matches = append(matches, &mc)
	}

	// Oldest first: a move lowers its position's match_date to its match's
	// date, so in this order each position is dated once. Newest first, every
	// match would rewrite the opening positions again, and each rewrite inside
	// the one migration transaction leaves a row version the next must walk.
	slices.SortStableFunc(matches, func(a, b *domain.Match) int {
		if c := a.MatchDate.Compare(b.MatchDate); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	newMatch := make(map[int64]int64, len(matches))
	if err := m.refreshStats(); err != nil {
		return err
	}
	nextRefresh := matchChunk
	for start := 0; start < len(matches); start += matchChunk {
		if start >= nextRefresh {
			if err := m.refreshStats(); err != nil {
				return err
			}
			nextRefresh *= 2
		}
		chunk := matches[start:min(start+matchChunk, len(matches))]
		for _, mt := range chunk {
			mc := *mt
			mc.ID = 0
			mc.TournamentID = nil
			mc.TournamentSortOrder = 0
			if mt.TournamentID != nil {
				if newTID, ok := m.tourID[*mt.TournamentID]; ok {
					mc.TournamentID = &newTID
				}
			}
			newMatchID, err := m.dst.Matches().Save(m.ctx, m.scope, &mc)
			if err != nil {
				return fmt.Errorf("migrate: save match %d: %w", mt.ID, err)
			}
			newMatch[mt.ID] = newMatchID
			rep.Matches++
			if err := m.copyOrigin(mt.ID, newMatchID); err != nil {
				return err
			}
		}
		if err := m.copyGames(rep, chunk, newMatch); err != nil {
			return err
		}
	}
	if err := m.orderTournaments(matches, newMatch); err != nil {
		return err
	}
	m.progress(rep)
	return nil
}

// rescoreAnalyses recomputes the scalar columns of the copied analyses now
// that their matches are copied. An analysis that does not name the move
// played (an internal engine's) is scored by the match's move, which did not
// exist yet when the positions phase saved it: its best_move_equity_error
// would otherwise stay 0 where the source scores the play.
func (m *mover) rescoreAnalyses() error {
	if _, err := m.dst.Analyses().RepairDenormalisedColumns(m.ctx, m.scope); err != nil {
		return fmt.Errorf("migrate: rescore analyses against the copied moves: %w", err)
	}
	return nil
}

// refreshStats lets the destination re-plan against the rows copied so far,
// when it needs to (storage.StatsRefresher). copyMatches calls it before the
// first chunk and each time the copied matches double: a handful of calls,
// each plan stays within a factor of two of the table it runs on.
func (m *mover) refreshStats() error {
	rs, ok := m.dst.(storage.StatsRefresher)
	if !ok {
		return nil
	}
	if err := rs.RefreshStats(m.ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

// orderTournaments gives each copied tournament its matches in the order the
// source shows them (sort order, then most recent first, as
// Tournaments().Matches lists them, ties in insertion order), numbered from 0
// as AddMatch would.
func (m *mover) orderTournaments(matches []*domain.Match, newMatch map[int64]int64) error {
	byTournament := map[int64][]*domain.Match{}
	for _, mt := range matches {
		if mt.TournamentID == nil {
			continue
		}
		if _, ok := m.tourID[*mt.TournamentID]; ok {
			byTournament[*mt.TournamentID] = append(byTournament[*mt.TournamentID], mt)
		}
	}
	for oldTID, list := range byTournament {
		slices.SortStableFunc(list, func(a, b *domain.Match) int {
			if a.TournamentSortOrder != b.TournamentSortOrder {
				return a.TournamentSortOrder - b.TournamentSortOrder
			}
			if c := b.MatchDate.Compare(a.MatchDate); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
		ids := make([]int64, len(list))
		for i, mt := range list {
			ids[i] = newMatch[mt.ID]
		}
		if err := m.dst.Tournaments().ReorderMatches(m.ctx, m.scope, m.tourID[oldTID], ids); err != nil {
			return fmt.Errorf("migrate: order matches of tournament %d: %w", oldTID, err)
		}
	}
	return nil
}

// copyGames copies the games of a chunk of matches in one CreateGames, then
// all their moves in one CreateMoves.
func (m *mover) copyGames(rep *Report, chunk []*domain.Match, newMatch map[int64]int64) error {
	var games, srcGames []*domain.Game
	for _, mt := range chunk {
		for g, err := range m.src.Matches().Games(m.ctx, "", mt.ID) {
			if err != nil {
				return fmt.Errorf("migrate: list games of match %d: %w", mt.ID, err)
			}
			src := *g
			gc := *g
			gc.ID = 0
			gc.MatchID = newMatch[mt.ID]
			srcGames = append(srcGames, &src)
			games = append(games, &gc)
		}
	}
	if err := m.dst.Matches().CreateGames(m.ctx, m.scope, games); err != nil {
		return fmt.Errorf("migrate: create games of matches %d-%d: %w", chunk[0].ID, chunk[len(chunk)-1].ID, err)
	}
	rep.Games += len(games)

	var moves []*domain.Move
	var err error
	for i, g := range srcGames {
		if moves, err = m.readMoves(moves, g.ID, games[i].ID); err != nil {
			return err
		}
	}
	if err := m.dst.Matches().CreateMoves(m.ctx, m.scope, moves); err != nil {
		return fmt.Errorf("migrate: create moves of matches %d-%d: %w", chunk[0].ID, chunk[len(chunk)-1].ID, err)
	}
	rep.Moves += len(moves)
	return nil
}

// readMoves appends to moves the moves of the source game oldGameID,
// re-pointed at newGameID and at the copied positions.
func (m *mover) readMoves(moves []*domain.Move, oldGameID, newGameID int64) ([]*domain.Move, error) {
	for mv, err := range m.src.Matches().Moves(m.ctx, "", oldGameID) {
		if err != nil {
			return nil, fmt.Errorf("migrate: list moves of game %d: %w", oldGameID, err)
		}
		mc := *mv
		mc.ID = 0
		mc.GameID = newGameID
		if mv.PositionID > 0 {
			newPos, ok := m.posID[mv.PositionID]
			if !ok {
				return nil, fmt.Errorf("migrate: move %d references unknown position %d", mv.ID, mv.PositionID)
			}
			mc.PositionID = newPos
		}
		moves = append(moves, &mc)
	}
	return moves, nil
}

func (m *mover) copyCollections(rep *Report) error {
	type coll struct {
		id   int64
		name string
		desc string
	}
	var colls []coll
	for c, err := range m.src.Collections().List(m.ctx, "") {
		if err != nil {
			return fmt.Errorf("migrate: list collections: %w", err)
		}
		colls = append(colls, coll{c.ID, c.Name, c.Description})
	}

	for _, c := range colls {
		newID, err := m.dst.Collections().Create(m.ctx, m.scope, c.name, c.desc)
		if err != nil {
			return fmt.Errorf("migrate: create collection %q: %w", c.name, err)
		}
		rep.Collections++
		m.collID[c.id] = newID

		// Drain the membership before mapping ids (avoid nested source reads).
		var posIDs []int64
		for p, err := range m.src.Collections().Positions(m.ctx, "", c.id, storage.ListOpts{}) {
			if err != nil {
				return fmt.Errorf("migrate: list collection %d positions: %w", c.id, err)
			}
			if newPos, ok := m.posID[p.ID]; ok {
				posIDs = append(posIDs, newPos)
			}
		}
		if len(posIDs) > 0 {
			if err := m.dst.Collections().AddPositions(m.ctx, m.scope, newID, posIDs); err != nil {
				return fmt.Errorf("migrate: add positions to collection %q: %w", c.name, err)
			}
		}
	}
	m.progress(rep)
	return nil
}

// dryRun counts what a migration would copy without touching the destination.
func dryRun(ctx context.Context, src storage.Storage, scope string) (Report, error) {
	_ = scope
	var rep Report
	var posIDs []int64
	for p, err := range src.Positions().List(ctx, "", storage.ListOpts{}) {
		if err != nil {
			return rep, err
		}
		posIDs = append(posIDs, p.ID)
		rep.Positions++
	}
	for _, id := range posIDs {
		if _, err := src.Analyses().Load(ctx, "", id); err == nil {
			rep.Analyses++
		} else if !isNotFound(err) {
			return rep, err
		}
		for c, err := range src.Comments().ByPosition(ctx, "", id) {
			if err != nil {
				return rep, err
			}
			_ = c
			rep.Comments++
		}
	}
	for _, err := range src.Tournaments().List(ctx, "", storage.ListOpts{}) {
		if err != nil {
			return rep, err
		}
		rep.Tournaments++
	}
	matchIDs := []int64{}
	for mt, err := range src.Matches().List(ctx, "", storage.MatchListOpts{}) {
		if err != nil {
			return rep, err
		}
		matchIDs = append(matchIDs, mt.ID)
		rep.Matches++
	}
	for _, mid := range matchIDs {
		gameIDs := []int64{}
		for g, err := range src.Matches().Games(ctx, "", mid) {
			if err != nil {
				return rep, err
			}
			gameIDs = append(gameIDs, g.ID)
			rep.Games++
		}
		for _, gid := range gameIDs {
			for _, err := range src.Matches().Moves(ctx, "", gid) {
				if err != nil {
					return rep, err
				}
				rep.Moves++
			}
		}
	}
	for _, err := range src.Collections().List(ctx, "") {
		if err != nil {
			return rep, err
		}
		rep.Collections++
	}
	lessons, err := src.Lessons().List(ctx, "")
	if err != nil {
		return rep, err
	}
	rep.Lessons = len(lessons)
	rep.NotMigrated = leftBehind(ctx, src)
	return rep, nil
}

// leftBehind counts, in the source, what this tool does not copy. Errors are
// swallowed on purpose: a count that cannot be read must not fail a migration
// that has otherwise succeeded — the warning is a courtesy, and its absence is
// the worst it can cost.
func leftBehind(ctx context.Context, src storage.Storage) NotMigrated {
	counts, err := src.Metadata().Counts(ctx, "")
	if err != nil {
		return NotMigrated{}
	}
	return NotMigrated{AnkiCards: counts.AnkiCards}
}

// isNotFound reports whether err is the storage "not found" sentinel.
func isNotFound(err error) bool {
	return errors.Is(err, storage.ErrNotFound)
}

// nonEmpty describes what a destination already holds, or "" when it holds
// nothing. The message names the families rather than saying "not empty": the
// user's next question is always which ones.
func nonEmpty(c storage.Counts) string {
	var parts []string
	for _, f := range []struct {
		n     int
		label string
	}{
		{c.Positions, "position"},
		{c.Analyses, "analysis"},
		{c.Matches, "match"},
		{c.AnkiCards, "Anki card"},
	} {
		if f.n > 0 {
			parts = append(parts, plural(f.n, f.label))
		}
	}
	return strings.Join(parts, ", ")
}

// plural renders "1 match" / "3 matches" without a table of irregulars: the
// four labels above are all regular but for "analysis".
func plural(n int, label string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, label)
	}
	if strings.HasSuffix(label, "is") {
		return fmt.Sprintf("%d %ses", n, strings.TrimSuffix(label, "is"))
	}
	return fmt.Sprintf("%d %ss", n, label)
}
