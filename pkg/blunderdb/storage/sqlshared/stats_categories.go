package sqlshared

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// CategoryStats places the filter's counted decisions by structure, pip gap
// and theme (storage.BuildCategoryStats) and compares them to the library's.
//
// The structure and the pip gap are read on the board, the theme computed on
// the fly as in RecurringErrors: all are derived, and stored copies would need
// a schema step for every refinement of the rules.
func (s *StatsStore) CategoryStats(ctx context.Context, scope string, req storage.CategoryRequest) (*storage.CategoryStats, error) {
	rows, threshold, err := s.categoryRows(ctx, scope, req.Filter)
	if err != nil {
		return nil, err
	}
	ref, err := s.categoryReference(ctx, scope, threshold)
	if err != nil {
		return nil, err
	}
	return storage.BuildCategoryStats(rows, ref, req.GameType, threshold), nil
}

// CategoryPositionIDs are the positions behind one group of CategoryStats:
// its errors, or the decisions it is counted over.
func (s *StatsStore) CategoryPositionIDs(ctx context.Context, scope string, req storage.CategoryRequest, key string, errorsOnly bool) ([]int64, error) {
	rows, _, err := s.categoryRows(ctx, scope, req.Filter)
	if err != nil {
		return nil, err
	}
	return storage.CategoryPositionIDs(storage.FilterCategoryRows(rows, req.GameType), key, errorsOnly), nil
}

func (s *StatsStore) categoryRows(ctx context.Context, scope string, filter storage.StatsFilter) ([]storage.CategoryRow, int, error) {
	filter, err := s.withPlayerAliases(ctx, scope, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("categoryRows aliases: %w", err)
	}
	epoch, cacheable, err := writeEpoch(ctx, s.DB, scope)
	if err != nil {
		return nil, 0, errf(s.DB, "categories epoch", err)
	}
	key := ""
	if cacheable {
		f, _ := json.Marshal(filter)
		key = epoch + "\x00" + scope + "\x00" + string(f)
		if c, ok := recentCategoryRows.get(key); ok {
			return c.rows, c.threshold, nil
		}
	}
	var rows []storage.CategoryRow
	threshold, err := s.scanCategoryRows(ctx, scope, filter, "", func(r storage.CategoryRow) { rows = append(rows, r) })
	if err == nil && cacheable {
		recentCategoryRows.put(key, categoryRowsEntry{rows: rows, threshold: threshold})
	}
	return rows, threshold, err
}

// recentCategoryRows keeps the rows of the last few filters, so that opening
// the positions behind a count, right after the counts, reads no decision
// again. An entry is keyed by the write epoch it was read under (writeEpoch):
// a write to the analysed rows makes it unreachable. The rows stay in this
// process's memory, never in the library.
var recentCategoryRows = categoryRowsCache{max: 4}

type categoryRowsEntry struct {
	rows      []storage.CategoryRow
	threshold int
}

type categoryRowsCache struct {
	mu      sync.Mutex
	max     int
	keys    []string
	entries map[string]categoryRowsEntry
}

func (c *categoryRowsCache) get(key string) (categoryRowsEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	return e, ok
}

func (c *categoryRowsCache) put(key string, e categoryRowsEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]categoryRowsEntry)
	}
	if _, ok := c.entries[key]; !ok {
		c.keys = append(c.keys, key)
	}
	c.entries[key] = e
	for len(c.keys) > c.max {
		delete(c.entries, c.keys[0])
		c.keys = c.keys[1:]
	}
}

// scanCategoryRows hands every counted decision of the filter to fn, placed
// and, when it is an error, themed. It returns the library's Error threshold.
// part, when not empty, is one more predicate, ANDed to the filter's.
func (s *StatsStore) scanCategoryRows(ctx context.Context, scope string, filter storage.StatsFilter, part string, fn func(storage.CategoryRow)) (int, error) {
	settings, err := librarySettings(ctx, s.DB, scope)
	if err != nil {
		return 0, errf(s.DB, "categories settings", err)
	}
	threshold := settings.ErrorThresholdMP
	whereSQL, args := s.buildStatsWhereClause(scope, filter)
	if part != "" {
		whereSQL += " AND " + part
	}
	// Only an error reads the analysis row, a checker error for its theme, a
	// cube error for the best action: on SQLite that column is stored after
	// the blob (Dialect.AnalysisHolds), and reading it for every decision
	// would cost more than the rest of the query.
	rows, err := s.DB.Query(ctx,
		`SELECT p.id, p.state, COALESCE(p.player_on_roll, 0), COALESCE(p.dice_1, 0), COALESCE(p.dice_2, 0),
			COALESCE(p.game_type, 0), COALESCE(p.game_phase, -1), p.decision_type, COALESCE(`+statsErrExpr+`, 0),
			COALESCE(mv.checker_move, ''), `+ActionLabelOrEmptyFor(s.DB, "mv.cube_action")+`,
			CASE WHEN p.decision_type = 1 AND `+statsErrExpr+` >= ? THEN `+ActionLabelOrEmptyFor(s.DB, "a.best_cube_action")+` ELSE '' END,
			CASE WHEN p.decision_type = 0 AND `+statsErrExpr+` >= ? THEN a.data END,
			m.id, `+s.DB.DateText("m.match_date")+` `+statsBaseJoin(s.DB)+whereSQL,
		append([]any{threshold, threshold}, args...)...)
	if err != nil {
		return 0, errf(s.DB, "categories query", err)
	}
	defer rows.Close()
	// Placing a decision (its board decoded, an error explained) costs more
	// than reading it: a library's millions of decisions are placed by a pool
	// of workers, in batches handed back to fn in the order they were read.
	type batch struct {
		raw []categoryRaw
		out chan []storage.CategoryRow
	}
	jobs := make(chan batch)
	order := make(chan batch, 4*categoryWorkers)
	var wg sync.WaitGroup
	for range categoryWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for b := range jobs {
				placed := make([]storage.CategoryRow, 0, len(b.raw))
				for i := range b.raw {
					if r, ok := b.raw[i].place(threshold); ok {
						placed = append(placed, r)
					}
				}
				b.out <- placed
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for b := range order {
			for _, r := range <-b.out {
				fn(r)
			}
		}
	}()
	dispatch := func(raw []categoryRaw) {
		b := batch{raw: raw, out: make(chan []storage.CategoryRow, 1)}
		order <- b
		jobs <- b
	}
	var scanErr error
	cur := make([]categoryRaw, 0, categoryBatch)
	for rows.Next() {
		var c categoryRaw
		if err := rows.Scan(&c.id, &c.state, &c.onRoll, &c.dice1, &c.dice2, &c.gameType, &c.phase, &c.decisionType, &c.errMP,
			&c.checkerMove, &c.cubeAction, &c.bestCube, &c.data, &c.matchID, &c.day); err != nil {
			scanErr = errf(s.DB, "categories scan", err)
			break
		}
		if cur = append(cur, c); len(cur) == categoryBatch {
			dispatch(cur)
			cur = make([]categoryRaw, 0, categoryBatch)
		}
	}
	if scanErr == nil && len(cur) > 0 {
		dispatch(cur)
	}
	close(jobs)
	close(order)
	wg.Wait()
	<-done
	if scanErr != nil {
		return 0, scanErr
	}
	if err := rows.Err(); err != nil {
		return 0, errf(s.DB, "categories rows", err)
	}
	return threshold, nil
}

var categoryWorkers = max(1, min(runtime.NumCPU()-1, 8))

const categoryBatch = 512

// More than one part runs concurrent queries on s.DB, which a backend binding
// a transaction per request may refuse: to be checked before raising it.
const categoryReferenceParts = 1

// categoryRaw is one decision as read, before it is placed.
type categoryRaw struct {
	id, errMP, matchID                                  int64
	state, data                                         []byte
	onRoll, dice1, dice2, gameType, phase, decisionType int
	checkerMove, cubeAction, bestCube, day              string
}

// place reads the decision's board and, for an error, its theme.
func (c *categoryRaw) place(threshold int) (storage.CategoryRow, bool) {
	pos, ok := positionOfState(string(c.state))
	if !ok {
		return storage.CategoryRow{}, false
	}
	pos.ID = c.id
	pos.PlayerOnRoll = c.onRoll
	pos.Dice = [2]int{c.dice1, c.dice2}
	ph := domain.GamePhase(c.phase)
	if c.phase < 0 {
		ph = engine.ClassifyGamePhase(&pos)
	}
	board := storage.OrientForRoller(pos.Board, c.onRoll)
	r := storage.CategoryRow{
		PositionID: c.id, MatchID: c.matchID, Day: c.day,
		Structure: storage.CategoryStructure(&board, ph),
		PipBand:   storage.CategoryPipBand(storage.RollerPipGap(&board)),
		Phase:     storage.CategoryPhaseToken(ph),
		GameType:  domain.GameType(c.gameType).String(),
		ErrorMP:   c.errMP,
		IsError:   c.errMP >= int64(threshold),
		Kind:      "checker",
	}
	if c.decisionType == 1 {
		r.Kind = "cube"
	}
	if r.IsError {
		r.Theme = storage.RecurringThemeNone
		if c.decisionType == 1 {
			r.Theme = cubeTheme(c.bestCube, c.cubeAction)
		} else if c.data != nil {
			if ana, err := engine.DecodeAnalysisFromStorage(c.data); err == nil {
				if theme := engine.ExplainChecker(&pos, &ana, c.checkerMove).Theme; theme != "" {
					r.Theme = theme
				}
			}
		}
	}
	return r, true
}

// categoryReferenceVersion changes with the rules that place a decision, so
// that a reference computed under older rules is recomputed.
const categoryReferenceVersion = "1"

type cachedCategoryReference struct {
	Token string `json:"token"`
	storage.CategoryReference
}

// categoryReference is the library's aggregates over all its counted
// decisions. Reading millions of decisions takes a while, so the result is
// cached in the library's settings (storage.LibrarySettingCategoryReferenceKey,
// a derived row that no export carries, ADR-0007), valid while its token
// holds: the rules' version, the Error threshold and the write epoch
// (writeEpoch), which every write to the analysed rows changes. Without an
// epoch to vouch for it, the reference is computed and not cached.
func (s *StatsStore) categoryReference(ctx context.Context, scope string, threshold int) (*storage.CategoryReference, error) {
	epoch, cacheable, err := writeEpoch(ctx, s.DB, scope)
	if err != nil {
		return nil, errf(s.DB, "categories reference epoch", err)
	}
	token := fmt.Sprintf("%s:%d:%s", categoryReferenceVersion, threshold, epoch)
	table, scoped := s.DB.LibrarySettingsTable()
	where, wargs := `key = ?`, []any{storage.LibrarySettingCategoryReferenceKey}
	if scoped {
		where = s.DB.ScopeColumn() + ` = ? AND ` + where
		wargs = append([]any{s.DB.ScopeArg(scope)}, wargs...)
	}
	var raw string
	if err := s.DB.QueryRow(ctx, `SELECT COALESCE(value, '') FROM `+table+` WHERE `+where, wargs...).Scan(&raw); err == nil {
		var c cachedCategoryReference
		if cacheable && json.Unmarshal([]byte(raw), &c) == nil && c.Token == token && c.Aggs != nil {
			return &c.CategoryReference, nil
		}
	}
	// The library is read in parts by match, side by side: one reader is the
	// bottleneck once the decisions are placed by a pool. Parts are merged in
	// their order, so the float sums do not depend on which finished first.
	accs := make([]*storage.CategoryAccumulator, categoryReferenceParts)
	errs := make([]error, categoryReferenceParts)
	var wg sync.WaitGroup
	for k := range categoryReferenceParts {
		accs[k] = storage.NewCategoryAccumulator()
		wg.Add(1)
		go func() {
			defer wg.Done()
			part := fmt.Sprintf("m.id %% %d = %d", categoryReferenceParts, k)
			_, errs[k] = s.scanCategoryRows(ctx, scope, storage.StatsFilter{DecisionType: -1}, part, accs[k].Add)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	for _, a := range accs[1:] {
		accs[0].Merge(a)
	}
	ref := storage.CategoryReference{Aggs: accs[0].Aggs()}
	if !cacheable || RefusesWrites(ctx, s.DB) {
		return &ref, nil
	}
	value, err := json.Marshal(cachedCategoryReference{Token: token, CategoryReference: ref})
	if err != nil {
		return nil, fmt.Errorf("categories reference marshal: %w", err)
	}
	cols, conflict := []string{"key", "value"}, []string{"key"}
	args := []any{storage.LibrarySettingCategoryReferenceKey, string(value)}
	if scoped {
		cols = append([]string{s.DB.ScopeColumn()}, cols...)
		conflict = append([]string{s.DB.ScopeColumn()}, conflict...)
		args = append([]any{s.DB.ScopeArg(scope)}, args...)
	}
	// A failed write leaves the reference uncached: it is still right.
	_, _ = s.DB.Exec(ctx, `INSERT INTO `+table+` (`+strings.Join(cols, ", ")+`) VALUES (`+
		strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")+`)
		ON CONFLICT (`+strings.Join(conflict, ", ")+`) DO UPDATE SET value = EXCLUDED.value`, args...)
	return &ref, nil
}
