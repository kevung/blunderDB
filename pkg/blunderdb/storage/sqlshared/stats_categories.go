package sqlshared

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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
	var rows []storage.CategoryRow
	threshold, err := s.scanCategoryRows(ctx, scope, filter, func(r storage.CategoryRow) { rows = append(rows, r) })
	return rows, threshold, err
}

// scanCategoryRows hands every counted decision of the filter to fn, placed
// and, when it is an error, themed. It returns the library's Error threshold.
func (s *StatsStore) scanCategoryRows(ctx context.Context, scope string, filter storage.StatsFilter, fn func(storage.CategoryRow)) (int, error) {
	settings, err := librarySettings(ctx, s.DB, scope)
	if err != nil {
		return 0, errf(s.DB, "categories settings", err)
	}
	threshold := settings.ErrorThresholdMP
	whereSQL, args := s.buildStatsWhereClause(scope, filter)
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
	for rows.Next() {
		var id, errMP, matchID int64
		var state, data []byte
		var onRoll, dice1, dice2, gameType, phase, decisionType int
		var checkerMove, cubeAction, bestCube, day string
		if err := rows.Scan(&id, &state, &onRoll, &dice1, &dice2, &gameType, &phase, &decisionType, &errMP,
			&checkerMove, &cubeAction, &bestCube, &data, &matchID, &day); err != nil {
			return 0, errf(s.DB, "categories scan", err)
		}
		pos, ok := positionOfState(string(state))
		if !ok {
			continue
		}
		pos.ID = id
		pos.PlayerOnRoll = onRoll
		pos.Dice = [2]int{dice1, dice2}
		ph := domain.GamePhase(phase)
		if phase < 0 {
			ph = engine.ClassifyGamePhase(&pos)
		}
		board := storage.OrientForRoller(pos.Board, onRoll)
		r := storage.CategoryRow{
			PositionID: id, MatchID: matchID, Day: day,
			Structure: storage.CategoryStructure(&board, ph),
			PipBand:   storage.CategoryPipBand(storage.RollerPipGap(&board)),
			Phase:     storage.CategoryPhaseToken(ph),
			GameType:  domain.GameType(gameType).String(),
			ErrorMP:   errMP,
			IsError:   errMP >= int64(threshold),
			Kind:      "checker",
		}
		if decisionType == 1 {
			r.Kind = "cube"
		}
		if r.IsError {
			r.Theme = storage.RecurringThemeNone
			if decisionType == 1 {
				r.Theme = cubeTheme(bestCube, cubeAction)
			} else if data != nil {
				if ana, err := engine.DecodeAnalysisFromStorage(data); err == nil {
					if theme := engine.ExplainChecker(&pos, &ana, checkerMove).Theme; theme != "" {
						r.Theme = theme
					}
				}
			}
		}
		fn(r)
	}
	if err := rows.Err(); err != nil {
		return 0, errf(s.DB, "categories rows", err)
	}
	return threshold, nil
}

// categoryReferenceVersion changes with the rules that place a decision, so
// that a reference computed under older rules is recomputed.
const categoryReferenceVersion = "1"

type cachedCategoryReference struct {
	Token string `json:"token"`
	storage.CategoryReference
}

// categoryReference is the library's aggregates over all its counted
// decisions. Reading millions of decisions takes minutes, so the result is
// cached in the library's settings (storage.LibrarySettingCategoryReferenceKey,
// a derived row that no export carries, ADR-0007), valid while its token
// holds: the rules' version, the Error threshold, the cached blunder count,
// which every write to the analysed rows forgets, and the highest move and
// analysis ids. A rewrite in place that leaves the blunder count and the ids
// as they were goes unseen: the reference is a scale, not a figure the player
// reads, and it is recomputed at the next import.
func (s *StatsStore) categoryReference(ctx context.Context, scope string, threshold int) (*storage.CategoryReference, error) {
	token, err := s.categoryReferenceToken(ctx, scope, threshold)
	if err != nil {
		return nil, err
	}
	table, scoped := s.DB.LibrarySettingsTable()
	where, wargs := `key = ?`, []any{storage.LibrarySettingCategoryReferenceKey}
	if scoped {
		where = s.DB.ScopeColumn() + ` = ? AND ` + where
		wargs = append([]any{s.DB.ScopeArg(scope)}, wargs...)
	}
	var raw string
	if err := s.DB.QueryRow(ctx, `SELECT COALESCE(value, '') FROM `+table+` WHERE `+where, wargs...).Scan(&raw); err == nil {
		var c cachedCategoryReference
		if json.Unmarshal([]byte(raw), &c) == nil && c.Token == token && c.Aggs != nil {
			return &c.CategoryReference, nil
		}
	}
	acc := storage.NewCategoryAccumulator()
	if _, err := s.scanCategoryRows(ctx, scope, storage.StatsFilter{DecisionType: -1}, acc.Add); err != nil {
		return nil, err
	}
	ref := storage.CategoryReference{Aggs: acc.Aggs()}
	if RefusesWrites(ctx, s.DB) {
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

func (s *StatsStore) categoryReferenceToken(ctx context.Context, scope string, threshold int) (string, error) {
	blunders, err := cachedOrRecountedBlunders(ctx, s.DB, scope)
	if err != nil {
		return "", errf(s.DB, "categories reference blunders", err)
	}
	var maxMove, maxAnalysis int64
	mt, margs := s.DB.TenantFilter("mv", scope)
	if err := s.DB.QueryRow(ctx, `SELECT COALESCE(MAX(mv.id), 0) FROM move mv WHERE `+mt, margs...).Scan(&maxMove); err != nil {
		return "", errf(s.DB, "categories reference moves", err)
	}
	at, aargs := s.DB.TenantFilter("a", scope)
	if err := s.DB.QueryRow(ctx, `SELECT COALESCE(MAX(a.id), 0) FROM analysis a WHERE `+at, aargs...).Scan(&maxAnalysis); err != nil {
		return "", errf(s.DB, "categories reference analyses", err)
	}
	return fmt.Sprintf("%s:%d:%d:%d:%d", categoryReferenceVersion, threshold, blunders, maxMove, maxAnalysis), nil
}
