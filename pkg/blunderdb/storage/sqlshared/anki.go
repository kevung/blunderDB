package sqlshared

import (
	"errors"
	"fmt"
	"iter"
	"math"
	"strconv"
	"strings"
	"time"

	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/anki"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// AnkiStore implements every storage.AnkiStore method except Forecast, whose
// day-offset bucketing is genuine date-arithmetic divergence (julianday() vs
// native dates): each backend embeds AnkiStore and shadows it.
//
// Every "now" is computed once in Go (anki.TimeLayout, UTC) and bound through
// Execer.TimestampArg, so no timestamp column needs per-backend SQL; BuryCard's
// "start of tomorrow, UTC" is computed in Go for the same reason.
//
// Positions is borrowed, not owned: position scanning stays backend-specific,
// so anki loads positions through storage.PositionStore rather than a JOIN.
type AnkiStore struct {
	DB        Execer
	Positions storage.PositionStore
}

// ankiNow is "now", formatted the way every anki_* timestamp column is bound
// and compared: anki.TimeLayout, UTC, second precision.
func ankiNow() string { return time.Now().UTC().Format(anki.TimeLayout) }

// ankiDeckSelectCols reads a domain.AnkiDeck; the three correlated subqueries
// supply the card counters. now is the due-count cutoff.
func (s *AnkiStore) ankiDeckSelectCols() string {
	return `ad.id, ad.name, COALESCE(ad.description,''),
		ad.source_type, ad.source_id, COALESCE(ad.source_command,''),
		` + ankiSettingsCols(s.DB, "ad.") + `,
		` + s.DB.TimestampText("ad.created_at") + `, ` + s.DB.TimestampText("ad.updated_at") + `,
		(SELECT COUNT(*) FROM anki_card ac WHERE ac.deck_id = ad.id),
		(SELECT COUNT(*) FROM anki_card ac WHERE ac.deck_id = ad.id AND ` + s.mustCardPredicate(domain.AnkiFilterPastDue, "ac.") + `),
		(SELECT COUNT(*) FROM anki_card ac WHERE ac.deck_id = ad.id AND ` + s.mustCardPredicate(domain.AnkiFilterUnseen, "ac.") + `)`
}

// cardPredicate is the SQL condition a deck counter counts its cards with,
// its columns prefixed by alias ("" or "ac."), and the arguments it binds, in
// order. DeckStats, the deck list and the filtered position windows all read
// it, so a counter and the positions listed behind it cannot drift apart.
func (s *AnkiStore) cardPredicate(f domain.AnkiCardFilter, alias, now string) (string, []any, error) {
	c := func(col string) string { return alias + col }
	avail := s.DB.Bool(c("suspended"), false) + ` AND (` + c("buried_until") + ` IS NULL OR ` + c("buried_until") + ` <= ` + s.DB.TimestampArg() + `)`
	dueNow := c("due") + ` <= ` + s.DB.TimestampArg()
	switch f {
	case domain.AnkiFilterAll:
		return `1 = 1`, nil, nil
	case domain.AnkiFilterNew:
		return c("state") + ` = 0 AND ` + avail, []any{now}, nil
	case domain.AnkiFilterLearning:
		return `(` + c("state") + ` = 1 OR ` + c("state") + ` = 3) AND ` + avail, []any{now}, nil
	case domain.AnkiFilterReview:
		return c("state") + ` = 2 AND ` + dueNow + ` AND ` + avail, []any{now, now}, nil
	case domain.AnkiFilterDue:
		return dueNow + ` AND ` + avail, []any{now, now}, nil
	case domain.AnkiFilterUnseen:
		return c("state") + ` = 0`, nil, nil
	case domain.AnkiFilterPastDue:
		return dueNow, []any{now}, nil
	}
	return "", nil, fmt.Errorf("anki card filter %q: %w", f, storage.ErrInvalid)
}

// mustCardPredicate is cardPredicate for a filter known valid, its arguments
// bound by the caller (ListDecks binds the one "now" PastDue takes).
func (s *AnkiStore) mustCardPredicate(f domain.AnkiCardFilter, alias string) string {
	pred, _, err := s.cardPredicate(f, alias, "")
	if err != nil {
		panic(err)
	}
	return pred
}

// scanAnkiDeck reads a deck row and resolves its settings against the
// library defaults def. NULL limits are "no limit" and stay nil; 0 is a limit
// that serves nothing.
func scanAnkiDeck(sc interface{ Scan(...any) error }, def domain.AnkiSettings) (domain.AnkiDeck, error) {
	var d domain.AnkiDeck
	var a ankiSettingsScan
	targets := append([]any{&d.ID, &d.Name, &d.Description, &d.SourceType, &d.SourceID, &d.SourceCommand}, a.targets()...)
	targets = append(targets, &d.CreatedAt, &d.UpdatedAt, &d.CardCount, &d.DueCount, &d.NewCount)
	if err := sc.Scan(targets...); err != nil {
		return domain.AnkiDeck{}, err
	}
	stored := a.settings()
	d.Own = stored.Own
	d.ApplySettings(stored.Resolve(def))
	return d, nil
}

// CreateDeck stores a new spaced-repetition deck and returns its id.
func (s *AnkiStore) CreateDeck(ctx context.Context, scope string, name, description, sourceType string, sourceID int64, sourceCommand string) (int64, error) {
	cols, args := s.DB.TenantColumns(scope)
	cols = append(cols, "name", "description", "source_type", "source_id", "source_command", "maximum_interval")
	// maximum_interval is written explicitly: a NEW deck's default is a
	// product decision (ADR-0026 rule 7), the DDL's 36500 stays for old decks.
	args = append(args, name, description, sourceType, sourceID, sourceCommand, float64(domain.AnkiDefaultMaximumInterval))
	id, err := s.DB.Insert(ctx,
		`INSERT INTO anki_deck (`+strings.Join(cols, ", ")+`) VALUES (`+Placeholders(len(cols))+`)`, args...)
	if err != nil {
		return 0, errf(s.DB, "create anki deck", err)
	}
	return id, nil
}

// ListDecks streams every deck with its card counters, oldest first.
func (s *AnkiStore) ListDecks(ctx context.Context, scope string) iter.Seq2[*domain.AnkiDeck, error] {
	return func(yield func(*domain.AnkiDeck, error) bool) {
		decks, err := s.listDecks(ctx, scope)
		if err != nil {
			yield(nil, errf(s.DB, "list anki decks", err))
			return
		}
		for i := range decks {
			if !yield(&decks[i], nil) {
				return
			}
		}
	}
}

// listDecks reads every deck, then its queue counters. The rows are closed
// before the counters are read: a store pinned to one connection (SQLite
// :memory:) cannot run a query while another holds it.
func (s *AnkiStore) listDecks(ctx context.Context, scope string) ([]domain.AnkiDeck, error) {
	def, err := ankiDefaults(ctx, s.DB, scope)
	if err != nil {
		return nil, err
	}
	tenant, targs := s.DB.TenantFilter("ad", scope)
	rows, err := s.DB.Query(ctx,
		`SELECT `+s.ankiDeckSelectCols()+` FROM anki_deck ad WHERE `+tenant+` ORDER BY ad.id ASC`,
		append([]any{ankiNow()}, targs...)...)
	if err != nil {
		return nil, err
	}
	var decks []domain.AnkiDeck
	for rows.Next() {
		d, err := scanAnkiDeck(rows, def)
		if err != nil {
			rows.Close()
			return nil, err
		}
		decks = append(decks, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range decks {
		st, err := s.DeckStats(ctx, scope, decks[i].ID)
		if err != nil {
			return nil, err
		}
		decks[i].NewAvailable, decks[i].NewToday = st.NewCount, st.NewToday
		decks[i].LearningCount, decks[i].ReviewCount = st.LearningCount, st.ReviewCount
	}
	return decks, nil
}

// UpdateDeck changes a deck's name and description.
func (s *AnkiStore) UpdateDeck(ctx context.Context, scope string, id int64, name, description string) error {
	tenant, targs := s.DB.TenantFilter("", scope)
	if _, err := s.DB.Exec(ctx,
		`UPDATE anki_deck SET name = ?, description = ?, updated_at = `+s.DB.TimestampArg()+`
		 WHERE id = ? AND `+tenant,
		append([]any{name, description, ankiNow(), id}, targs...)...); err != nil {
		return errf(s.DB, fmt.Sprintf("update anki deck %d", id), err)
	}
	return nil
}

// UpdateDeckParams changes a deck's scheduling settings and the names it owns.
func (s *AnkiStore) UpdateDeckParams(ctx context.Context, scope string, id int64, settings domain.AnkiDeckSettings) error {
	if err := settings.Validate(); err != nil {
		return errf(s.DB, fmt.Sprintf("update anki deck %d params", id), fmt.Errorf("%w: %w", storage.ErrInvalid, err))
	}
	tenant, targs := s.DB.TenantFilter("", scope)
	args := append(ankiSettingsArgs(s.DB, settings), ankiNow(), id)
	if _, err := s.DB.Exec(ctx,
		`UPDATE anki_deck SET `+ankiSettingsAssign+`, updated_at = `+s.DB.TimestampArg()+` WHERE id = ? AND `+tenant,
		append(args, targs...)...); err != nil {
		return errf(s.DB, fmt.Sprintf("update anki deck %d params", id), err)
	}
	return nil
}

// DeleteDeck removes a deck; its cards cascade off the anki_card foreign key.
func (s *AnkiStore) DeleteDeck(ctx context.Context, scope string, id int64) error {
	tenant, targs := s.DB.TenantFilter("", scope)
	if _, err := s.DB.Exec(ctx,
		`DELETE FROM anki_deck WHERE id = ? AND `+tenant,
		append([]any{id}, targs...)...); err != nil {
		return errf(s.DB, fmt.Sprintf("delete anki deck %d", id), err)
	}
	return nil
}

// ResetDeck clears the FSRS state of every card in a deck back to new. The
// review log stays, but forgets the states it kept for an undo: undoing a
// review after the reset would silently put back the schedule the reset
// discarded.
func (s *AnkiStore) ResetDeck(ctx context.Context, scope string, deckID int64) error {
	err := s.DB.Transact(ctx, func(tx Execer) error {
		tenant, targs := tx.TenantFilter("", scope)
		if _, err := tx.Exec(ctx,
			`UPDATE anki_card SET due = `+tx.TimestampArg()+`, stability = 0, difficulty = 0,
			 elapsed_days = 0, scheduled_days = 0, reps = 0, lapses = 0, state = 0, last_review = NULL,
			 `+tx.Bool("suspended", false)+`, buried_until = NULL
			 WHERE deck_id = ? AND `+tenant,
			append([]any{ankiNow(), deckID}, targs...)...); err != nil {
			return err
		}
		ltenant, ltargs := tx.TenantFilter("", scope)
		_, err := tx.Exec(ctx,
			`UPDATE anki_review_log SET `+AnkiForgetPrevSQL+` WHERE deck_id = ? AND `+ltenant,
			append([]any{deckID}, ltargs...)...)
		return err
	})
	if err != nil {
		return errf(s.DB, fmt.Sprintf("reset anki deck %d", deckID), err)
	}
	return nil
}

// Sync reconciles a deck's cards with its source: the positions of a
// collection, or the position ids listed in a search deck's source command.
func (s *AnkiStore) Sync(ctx context.Context, scope string, deckID int64) error {
	tenant, targs := s.DB.TenantFilter("", scope)
	var sourceType, sourceCommand string
	var sourceID int64
	err := s.DB.QueryRow(ctx,
		`SELECT source_type, source_id, COALESCE(source_command,'') FROM anki_deck WHERE id = ? AND `+tenant,
		append([]any{deckID}, targs...)...).Scan(&sourceType, &sourceID, &sourceCommand)
	if errors.Is(err, ErrNoRows) {
		return errf(s.DB, fmt.Sprintf("sync anki deck %d", deckID), storage.ErrNotFound)
	}
	if err != nil {
		return errf(s.DB, fmt.Sprintf("sync anki deck %d", deckID), err)
	}

	var positionIDs []int64
	switch sourceType {
	case domain.AnkiSourceCollection:
		cptenant, cpargs := s.DB.TenantFilter("", scope)
		rows, err := s.DB.Query(ctx,
			`SELECT position_id FROM collection_position WHERE collection_id = ? AND `+cptenant+` ORDER BY sort_order ASC`,
			append([]any{sourceID}, cpargs...)...)
		if err != nil {
			return errf(s.DB, fmt.Sprintf("sync anki deck %d", deckID), err)
		}
		for rows.Next() {
			var pid int64
			if err := rows.Scan(&pid); err != nil {
				rows.Close()
				return errf(s.DB, fmt.Sprintf("sync anki deck %d", deckID), err)
			}
			positionIDs = append(positionIDs, pid)
		}
		rerr := rows.Err()
		rows.Close()
		if rerr != nil {
			return errf(s.DB, fmt.Sprintf("sync anki deck %d", deckID), rerr)
		}
	case domain.AnkiSourceSearch:
		positionIDs = domain.SearchSourceIDs(sourceCommand)
	case domain.AnkiSourceScores:
		// The application fills this one, and the user enters nothing
		// (ADR-0042 rule 2). Syncing it again is how a deck follows a change
		// in the reference tables: the keys are re-stated, and every card
		// already there keeps its schedule.
		return s.syncCards(ctx, scope, deckID, domain.AnkiKindScore, domain.UnorderedScoreKeys())
	}
	return s.SyncWithPositions(ctx, scope, deckID, positionIDs)
}

// SyncWithPositions adds a card for every position not yet in the deck and
// touches the deck's updated_at. Existing cards keep their scheduling state.
// It is syncCards for position cards, keyed by the position id as text
// (ADR-0042).
func (s *AnkiStore) SyncWithPositions(ctx context.Context, scope string, deckID int64, positionIDs []int64) error {
	// Une décision de videau est deux questions : si la source en
	// sélectionne une moitié, l'autre complète la décision plutôt que
	// d'ajouter autre chose. Voir anki_cube_pairs.go.
	positionIDs = completeCubePairs(ctx, s.DB, scope, positionIDs)
	keys := make([]string, 0, len(positionIDs))
	for _, pid := range positionIDs {
		keys = append(keys, strconv.FormatInt(pid, 10))
	}
	return s.syncCards(ctx, scope, deckID, domain.AnkiKindPosition, keys)
}

// syncCards adds a card for every (kind, key) not yet in the deck and touches
// the deck's updated_at. Existing cards keep their scheduling state:
// regenerating a deck must never cost the user their history.
//
// A position card also fills position_id, so a deleted position takes its
// card with it; any other kind leaves it NULL. "ON CONFLICT (deck_id, kind,
// key) DO NOTHING" (idx_anki_card_identity) runs identically on both backends.
func (s *AnkiStore) syncCards(ctx context.Context, scope string, deckID int64, kind string, keys []string) error {
	err := s.DB.Transact(ctx, func(tx Execer) error {
		// Before any insert: ON CONFLICT on (deck_id, kind, key), which has
		// no tenant_id, would otherwise answer for another tenant's deck.
		if err := RequireOwned(ctx, tx, scope, "anki_deck", deckID); err != nil {
			return err
		}
		now := ankiNow()
		for _, key := range keys {
			cols, args := tx.TenantColumns(scope)
			cols = append(cols, "deck_id", "kind", "key", "position_id", "due", "state")
			var positionID any
			if kind == domain.AnkiKindPosition {
				pid, err := strconv.ParseInt(key, 10, 64)
				if err != nil {
					return fmt.Errorf("position card key %q: %w", key, err)
				}
				positionID = pid
			}
			args = append(args, deckID, kind, key, positionID, now, 0)
			if _, err := tx.Exec(ctx,
				`INSERT INTO anki_card (`+strings.Join(cols, ", ")+`) VALUES (`+Placeholders(len(cols))+`)
				 ON CONFLICT (deck_id, kind, key) DO NOTHING`, args...); err != nil {
				return err
			}
		}
		tenant, targs := tx.TenantFilter("", scope)
		if _, err := tx.Exec(ctx,
			`UPDATE anki_deck SET updated_at = `+tx.TimestampArg()+` WHERE id = ? AND `+tenant,
			append([]any{now, deckID}, targs...)...); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return errf(s.DB, fmt.Sprintf("sync anki deck %d", deckID), s.DB.Referenced(err))
	}
	return nil
}

// DeckPositions streams the positions linked to a deck's cards, ordered by
// position id, via storage.PositionStore.LoadByIDs (see the type doc).
func (s *AnkiStore) DeckPositions(ctx context.Context, scope string, deckID int64) iter.Seq2[*domain.Position, error] {
	return func(yield func(*domain.Position, error) bool) {
		tenant, targs := s.DB.TenantFilter("", scope)
		rows, err := s.DB.Query(ctx,
			`SELECT position_id FROM anki_card WHERE deck_id = ? AND position_id IS NOT NULL AND `+tenant+`
			 ORDER BY position_id ASC`,
			append([]any{deckID}, targs...)...)
		if err != nil {
			yield(nil, errf(s.DB, "anki deck positions", err))
			return
		}
		var ids []int64
		for rows.Next() {
			var pid int64
			if err := rows.Scan(&pid); err != nil {
				rows.Close()
				yield(nil, errf(s.DB, "anki deck positions", err))
				return
			}
			ids = append(ids, pid)
		}
		rerr := rows.Err()
		rows.Close()
		if rerr != nil {
			yield(nil, errf(s.DB, "anki deck positions", rerr))
			return
		}
		positions, err := s.Positions.LoadByIDs(ctx, scope, ids)
		if err != nil {
			yield(nil, errf(s.DB, "anki deck positions", err))
			return
		}
		for i := range positions {
			if !yield(&positions[i], nil) {
				return
			}
		}
	}
}

// DeckPositionIDs returns the window of the position ids linked to a deck's
// cards, ordered by position id.
func (s *AnkiStore) DeckPositionIDs(ctx context.Context, scope string, deckID int64, opts storage.ListOpts) ([]int64, error) {
	return s.FilteredDeckPositionIDs(ctx, scope, deckID, domain.AnkiFilterAll, opts)
}

// DeckPositionCount returns how many positions a deck's cards link.
func (s *AnkiStore) DeckPositionCount(ctx context.Context, scope string, deckID int64) (int, error) {
	return s.FilteredDeckPositionCount(ctx, scope, deckID, domain.AnkiFilterAll)
}

// IndexOfDeckPosition returns the rank of a position in DeckPositionIDs's
// order: the number of linked positions below it.
func (s *AnkiStore) IndexOfDeckPosition(ctx context.Context, scope string, deckID, positionID int64) (int, bool, error) {
	return s.IndexOfFilteredDeckPosition(ctx, scope, deckID, domain.AnkiFilterAll, positionID)
}

// deckCardsWhere is the WHERE clause of a deck's position cards that filter
// counts, and its arguments.
func (s *AnkiStore) deckCardsWhere(scope string, deckID int64, filter domain.AnkiCardFilter) (string, []any, error) {
	pred, pargs, err := s.cardPredicate(filter, "", ankiNow())
	if err != nil {
		return "", nil, err
	}
	tenant, targs := s.DB.TenantFilter("", scope)
	args := append([]any{deckID}, pargs...)
	return `deck_id = ? AND position_id IS NOT NULL AND ` + pred + ` AND ` + tenant, append(args, targs...), nil
}

// FilteredDeckPositionIDs returns the window of the position ids linked to
// the deck's cards that filter counts, ordered by position id.
func (s *AnkiStore) FilteredDeckPositionIDs(ctx context.Context, scope string, deckID int64, filter domain.AnkiCardFilter, opts storage.ListOpts) ([]int64, error) {
	where, args, err := s.deckCardsWhere(scope, deckID, filter)
	if err != nil {
		return nil, err
	}
	query := `SELECT DISTINCT position_id FROM anki_card WHERE ` + where + ` ORDER BY position_id ASC`
	if opts.Limit > 0 || opts.Offset > 0 {
		limit := int64(math.MaxInt64)
		if opts.Limit > 0 {
			limit = int64(opts.Limit)
		}
		query += ` LIMIT ? OFFSET ?`
		args = append(args, limit, max(opts.Offset, 0))
	}
	rows, err := s.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, errf(s.DB, "anki deck position ids", err)
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			return nil, errf(s.DB, "anki deck position ids", err)
		}
		ids = append(ids, pid)
	}
	if err := rows.Err(); err != nil {
		return nil, errf(s.DB, "anki deck position ids", err)
	}
	return ids, nil
}

// FilteredDeckPositionCount returns how many positions the deck's cards that
// filter counts link.
func (s *AnkiStore) FilteredDeckPositionCount(ctx context.Context, scope string, deckID int64, filter domain.AnkiCardFilter) (int, error) {
	where, args, err := s.deckCardsWhere(scope, deckID, filter)
	if err != nil {
		return 0, err
	}
	var n int
	if err := s.DB.QueryRow(ctx, `SELECT COUNT(DISTINCT position_id) FROM anki_card WHERE `+where, args...).Scan(&n); err != nil {
		return 0, errf(s.DB, "count anki deck positions", err)
	}
	return n, nil
}

// IndexOfFilteredDeckPosition returns the rank of a position in
// FilteredDeckPositionIDs's order: the number of listed positions below it.
func (s *AnkiStore) IndexOfFilteredDeckPosition(ctx context.Context, scope string, deckID int64, filter domain.AnkiCardFilter, positionID int64) (int, bool, error) {
	where, args, err := s.deckCardsWhere(scope, deckID, filter)
	if err != nil {
		return 0, false, err
	}
	var held, rank int
	err = s.DB.QueryRow(ctx,
		`SELECT COUNT(CASE WHEN position_id = ? THEN 1 END), COUNT(DISTINCT CASE WHEN position_id < ? THEN position_id END)
		 FROM anki_card WHERE `+where,
		append([]any{positionID, positionID}, args...)...).Scan(&held, &rank)
	if err != nil {
		return 0, false, errf(s.DB, "index of anki deck position", err)
	}
	return rank, held > 0, nil
}

// DeckStats returns the review counters for a deck.
func (s *AnkiStore) DeckStats(ctx context.Context, scope string, deckID int64) (*domain.AnkiDeckStats, error) {
	now := ankiNow()
	tenant, targs := s.DB.TenantFilter("", scope)
	// Queue counters exclude suspended/buried cards; TotalCount counts the
	// whole deck regardless of availability.
	cols := make([]string, 0, 4)
	var args []any
	for _, f := range []domain.AnkiCardFilter{domain.AnkiFilterNew, domain.AnkiFilterLearning, domain.AnkiFilterReview, domain.AnkiFilterDue} {
		pred, pargs, err := s.cardPredicate(f, "", now)
		if err != nil {
			return nil, err
		}
		cols = append(cols, `COALESCE(SUM(CASE WHEN `+pred+` THEN 1 ELSE 0 END), 0)`)
		args = append(args, pargs...)
	}
	query := `SELECT ` + strings.Join(cols, ", ") + `, COUNT(*) FROM anki_card WHERE deck_id = ? AND ` + tenant
	args = append(args, deckID)
	args = append(args, targs...)
	var st domain.AnkiDeckStats
	err := s.DB.QueryRow(ctx, query, args...).
		Scan(&st.NewCount, &st.LearningCount, &st.ReviewCount, &st.DueCount, &st.TotalCount)
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("anki deck %d stats", deckID), err)
	}
	settings, err := deckSettingsInForce(ctx, s.DB, scope, deckID)
	if errors.Is(err, storage.ErrNotFound) {
		return &st, nil
	}
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("anki deck %d stats", deckID), err)
	}
	quota, err := newQuota(ctx, s.DB, scope, deckID, settings)
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("anki deck %d stats", deckID), err)
	}
	st.NewToday = st.NewCount
	if quota >= 0 {
		st.NewToday = min(st.NewCount, quota)
	}
	return &st, nil
}

// ankiCardCols reads a domain.AnkiCard.
func (s *AnkiStore) ankiCardCols() string {
	return `id, deck_id, kind, key, position_id, ` + s.DB.TimestampText("due") + `, stability, difficulty,
		elapsed_days, scheduled_days, reps, lapses, state, ` + s.DB.TimestampText("last_review") + `,
		suspended, ` + s.DB.TimestampText("buried_until")
}

func scanAnkiCard(sc interface{ Scan(...any) error }) (domain.AnkiCard, error) {
	var c domain.AnkiCard
	// position_id is NULL on every card that is not a position (ADR-0042):
	// scanned through a pointer, and surfaced as 0 in the domain, where Kind
	// is what says whether that 0 means anything.
	var positionID *int64
	var buriedUntil *string
	if err := sc.Scan(&c.ID, &c.DeckID, &c.Kind, &c.Key, &positionID,
		&c.Due, &c.Stability, &c.Difficulty,
		&c.ElapsedDays, &c.ScheduledDays, &c.Reps, &c.Lapses, &c.State,
		&c.LastReview, &c.Suspended, &buriedUntil); err != nil {
		return domain.AnkiCard{}, err
	}
	if positionID != nil {
		c.PositionID = *positionID
	}
	if buriedUntil != nil {
		c.BuriedUntil = *buriedUntil
	}
	return c, nil
}

// reviewCardFor pairs a card with the position it asks about — nothing at all
// when it asks about something else (a score card's whole question is its
// Key, which the review view renders itself).
func (s *AnkiStore) reviewCardFor(ctx context.Context, scope string, card domain.AnkiCard) (*domain.AnkiReviewCard, error) {
	if card.Kind != domain.AnkiKindPosition {
		return &domain.AnkiReviewCard{Card: card}, nil
	}
	pos, err := s.Positions.Load(ctx, scope, card.PositionID)
	if err != nil {
		return nil, err
	}
	return &domain.AnkiReviewCard{Card: card, Position: *pos}, nil
}

// ankiAvailable is the predicate that excludes suspended and still-buried
// cards from the review queue. It binds the current time as its single
// parameter (the buried_until comparison).
func (s *AnkiStore) ankiAvailable() string {
	return s.DB.Bool("suspended", false) + ` AND (buried_until IS NULL OR buried_until <= ` + s.DB.TimestampArg() + `)`
}

// nextDueCard returns the highest-priority card due in a deck, or
// storage.ErrNotFound.
//
// The last ORDER BY term is RANDOM() on purpose (ADR-0026 rule 9): a freshly
// synced deck's cards share one due timestamp, and insertion order would serve
// a game's moves in sequence (blocking) instead of interleaved. RANDOM() is
// the same function as PostgreSQL's random().
//
// A new card is served only while the day's quota lasts (ADR-0123); learning
// and review cards are never held back.
func (s *AnkiStore) nextDueCard(ctx context.Context, scope string, deckID int64) (domain.AnkiCard, error) {
	settings, err := deckSettingsInForce(ctx, s.DB, scope, deckID)
	if err != nil {
		return domain.AnkiCard{}, err
	}
	quota, err := newQuota(ctx, s.DB, scope, deckID, settings)
	if err != nil {
		return domain.AnkiCard{}, err
	}
	noNew := ""
	if quota == 0 {
		noNew = ` AND state <> 0`
	}
	tenant, targs := s.DB.TenantFilter("", scope)
	now := ankiNow()
	query := `SELECT ` + s.ankiCardCols() + ` FROM anki_card
		WHERE deck_id = ? AND due <= ` + s.DB.TimestampArg() + ` AND ` + s.ankiAvailable() + noNew + ` AND ` + tenant + `
		ORDER BY
			CASE WHEN state = 1 OR state = 3 THEN 0
			     WHEN state = 2 THEN 1
			     ELSE 2 END,
			due ASC,
			RANDOM()
		LIMIT 1`
	args := append([]any{deckID, now, now}, targs...)
	c, err := scanAnkiCard(s.DB.QueryRow(ctx, query, args...))
	if errors.Is(err, ErrNoRows) {
		return domain.AnkiCard{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.AnkiCard{}, err
	}
	return c, nil
}

// NextCard returns the next card due for review in a deck, or ErrNotFound.
func (s *AnkiStore) NextCard(ctx context.Context, scope string, deckID int64) (*domain.AnkiReviewCard, error) {
	card, err := s.nextDueCard(ctx, scope, deckID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil, err
		}
		return nil, errf(s.DB, fmt.Sprintf("next anki card of deck %d", deckID), err)
	}
	rc, err := s.reviewCardFor(ctx, scope, card)
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("next anki card of deck %d", deckID), err)
	}
	return rc, nil
}

// randomCard draws one card of the deck at random, optionally skipping
// excludePositionID (0 = no exclusion), or storage.ErrNotFound when none
// qualifies.
func (s *AnkiStore) randomCard(ctx context.Context, scope string, deckID, excludePositionID int64) (domain.AnkiCard, error) {
	tenant, targs := s.DB.TenantFilter("", scope)
	query := `SELECT ` + s.ankiCardCols() + ` FROM anki_card WHERE deck_id = ? AND ` + tenant
	args := append([]any{deckID}, targs...)
	if excludePositionID != 0 {
		// `position_id != ?` is UNKNOWN on a NULL, which would drop every
		// score card; only the one served position is excluded.
		query += ` AND (position_id IS NULL OR position_id != ?)`
		args = append(args, excludePositionID)
	}
	query += ` ORDER BY RANDOM() LIMIT 1`
	c, err := scanAnkiCard(s.DB.QueryRow(ctx, query, args...))
	if errors.Is(err, ErrNoRows) {
		return domain.AnkiCard{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.AnkiCard{}, err
	}
	return c, nil
}

// RandomCard draws one card of a deck at random for a cram session, ignoring
// the FSRS schedule and the card's availability (see storage.AnkiStore).
func (s *AnkiStore) RandomCard(ctx context.Context, scope string, deckID, excludePositionID int64) (*domain.AnkiReviewCard, error) {
	card, err := s.randomCard(ctx, scope, deckID, excludePositionID)
	if errors.Is(err, storage.ErrNotFound) && excludePositionID != 0 {
		// Only the excluded card remains (single-card deck): draw again
		// without the exclusion so cram still serves it.
		card, err = s.randomCard(ctx, scope, deckID, 0)
	}
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil, err
		}
		return nil, errf(s.DB, fmt.Sprintf("random anki card of deck %d", deckID), err)
	}
	rc, err := s.reviewCardFor(ctx, scope, card)
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("random anki card of deck %d", deckID), err)
	}
	return rc, nil
}

// ReviewCard records a review rating against a card, advances its FSRS
// scheduling state, and returns the next card still due in the same deck (nil
// when none remain).
//
// The card update and the review-log append are one transaction, so the log
// never lies about the schedule. The next card is looked up after the commit:
// failing to load it must not undo a grade.
func (s *AnkiStore) ReviewCard(ctx context.Context, scope string, cardID int64, rating int) (*domain.AnkiReviewCard, error) {
	var deckID int64
	err := s.DB.Transact(ctx, func(tx Execer) error {
		tenant, targs := tx.TenantFilter("", scope)
		card, err := scanAnkiCard(tx.QueryRow(ctx,
			`SELECT `+s.ankiCardCols()+` FROM anki_card WHERE id = ? AND `+tenant,
			append([]any{cardID}, targs...)...))
		if errors.Is(err, ErrNoRows) {
			return storage.ErrNotFound
		}
		if err != nil {
			return err
		}
		deckID = card.DeckID

		inForce, err := deckSettingsInForce(ctx, tx, scope, card.DeckID)
		if err != nil {
			return err
		}
		params := anki.Params{RequestRetention: inForce.RequestRetention,
			MaximumInterval: inForce.MaximumInterval, EnableFuzz: inForce.EnableFuzz}

		next, log, err := anki.ScheduleNext(card, params, rating, time.Now())
		if errors.Is(err, anki.ErrInvalidRating) {
			return fmt.Errorf("%w: %w", storage.ErrInvalid, err)
		}
		if err != nil {
			return err
		}

		cols, cargs := tx.TenantColumns(scope)
		cols = append(cols, "card_id", "deck_id", "kind", "key", "position_id", "rating", "state",
			"stability", "difficulty", "elapsed_days", "scheduled_days", "reviewed_at")
		var logPositionID any
		if card.Kind == domain.AnkiKindPosition {
			logPositionID = log.PositionID
		}
		cargs = append(cargs, log.CardID, log.DeckID, card.Kind, card.Key, logPositionID, log.Rating, log.State,
			log.Stability, log.Difficulty, log.ElapsedDays, log.ScheduledDays, log.ReviewedAt)
		logID, err := tx.Insert(ctx,
			`INSERT INTO anki_review_log (`+strings.Join(cols, ", ")+`) VALUES (`+Placeholders(len(cols))+`)`,
			cargs...)
		if err != nil {
			return fmt.Errorf("log: %w", err)
		}
		// The card's state before the grade, copied column to column so an
		// undo restores it exactly, whatever the backend's timestamp type.
		ltenant, ltargs := tx.TenantFilter("", scope)
		if _, err := tx.Exec(ctx,
			`UPDATE anki_review_log SET (`+ankiPrevCols+`) =
			 (SELECT `+ankiSnapshotCols+` FROM anki_card WHERE id = ?)
			 WHERE id = ? AND `+ltenant,
			append([]any{cardID, logID}, ltargs...)...); err != nil {
			return fmt.Errorf("log snapshot: %w", err)
		}
		utenant, utargs := tx.TenantFilter("", scope)
		if _, err := tx.Exec(ctx,
			`UPDATE anki_card SET due = `+tx.TimestampArg()+`, stability = ?, difficulty = ?,
			 elapsed_days = ?, scheduled_days = ?, reps = ?, lapses = ?, state = ?, last_review = `+tx.TimestampArg()+`
			 WHERE id = ? AND `+utenant,
			append([]any{next.Due, next.Stability, next.Difficulty,
				next.ElapsedDays, next.ScheduledDays, next.Reps, next.Lapses, next.State,
				next.LastReview, cardID}, utargs...)...); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("review anki card %d", cardID), err)
	}

	nextCard, err := s.nextDueCard(ctx, scope, deckID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("review anki card %d", cardID), err)
	}
	rc, err := s.reviewCardFor(ctx, scope, nextCard)
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("review anki card %d", cardID), err)
	}
	return rc, nil
}

// ankiSnapshotCols are the anki_card columns a review changes, and
// ankiPrevCols the anki_review_log columns that keep them as they were just
// before it, in the same order.
const (
	ankiSnapshotCols = `due, stability, difficulty, elapsed_days, scheduled_days, reps, lapses, state, last_review`
	ankiPrevCols     = `prev_due, prev_stability, prev_difficulty, prev_elapsed_days, prev_scheduled_days, prev_reps, prev_lapses, prev_state, prev_last_review`
)

// AnkiForgetPrevSQL is the SET clause that makes a logged review no longer
// undoable, for every write that rewrites a card's schedule by another road
// than a review (a reset) or hands a review to another card (a merge): the
// state the log kept is then not one the card can go back to.
const AnkiForgetPrevSQL = `prev_due = NULL, prev_stability = NULL, prev_difficulty = NULL,
	prev_elapsed_days = NULL, prev_scheduled_days = NULL, prev_reps = NULL, prev_lapses = NULL,
	prev_state = NULL, prev_last_review = NULL`

// UndoReview cancels the most recent review of a card: the card takes back
// the state the review log kept from just before it, and that review leaves
// the log, in one transaction. A most recent review without that state (one
// logged before the log kept it, or imported) is not skipped for an older
// one: undoing past it would restore a state the card did not have.
func (s *AnkiStore) UndoReview(ctx context.Context, scope string, cardID int64) (*domain.AnkiReviewCard, error) {
	var card domain.AnkiCard
	err := s.DB.Transact(ctx, func(tx Execer) error {
		tenant, targs := tx.TenantFilter("", scope)
		var exists int
		err := tx.QueryRow(ctx, `SELECT 1 FROM anki_card WHERE id = ? AND `+tenant,
			append([]any{cardID}, targs...)...).Scan(&exists)
		if errors.Is(err, ErrNoRows) {
			return storage.ErrNotFound
		}
		if err != nil {
			return err
		}

		ltenant, ltargs := tx.TenantFilter("", scope)
		var (
			logID int64
			kept  int
		)
		err = tx.QueryRow(ctx,
			`SELECT id, CASE WHEN prev_state IS NULL THEN 0 ELSE 1 END FROM anki_review_log
			 WHERE card_id = ? AND `+ltenant+`
			 ORDER BY reviewed_at DESC, id DESC LIMIT 1`,
			append([]any{cardID}, ltargs...)...).Scan(&logID, &kept)
		if errors.Is(err, ErrNoRows) || (err == nil && kept == 0) {
			return storage.ErrNoReviewToUndo
		}
		if err != nil {
			return err
		}

		utenant, utargs := tx.TenantFilter("", scope)
		if _, err := tx.Exec(ctx,
			`UPDATE anki_card SET (`+ankiSnapshotCols+`) =
			 (SELECT `+ankiPrevCols+` FROM anki_review_log WHERE id = ?)
			 WHERE id = ? AND `+utenant,
			append([]any{logID, cardID}, utargs...)...); err != nil {
			return err
		}
		dtenant, dtargs := tx.TenantFilter("", scope)
		if _, err := tx.Exec(ctx, `DELETE FROM anki_review_log WHERE id = ? AND `+dtenant,
			append([]any{logID}, dtargs...)...); err != nil {
			return fmt.Errorf("log: %w", err)
		}

		rtenant, rtargs := tx.TenantFilter("", scope)
		card, err = scanAnkiCard(tx.QueryRow(ctx,
			`SELECT `+s.ankiCardCols()+` FROM anki_card WHERE id = ? AND `+rtenant,
			append([]any{cardID}, rtargs...)...))
		return err
	})
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("undo review of anki card %d", cardID), err)
	}
	rc, err := s.reviewCardFor(ctx, scope, card)
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("undo review of anki card %d", cardID), err)
	}
	return rc, nil
}

// checkAnkiRowAffected maps a no-op update/delete to storage.ErrNotFound.
func checkAnkiRowAffected(n int64, cardID int64, op string) error {
	if n == 0 {
		return fmt.Errorf("%s anki card %d: %w", op, cardID, storage.ErrNotFound)
	}
	return nil
}

// SetCardSuspended suspends or unsuspends a card.
func (s *AnkiStore) SetCardSuspended(ctx context.Context, scope string, cardID int64, suspended bool) error {
	tenant, targs := s.DB.TenantFilter("", scope)
	n, err := s.DB.Exec(ctx,
		`UPDATE anki_card SET suspended = ? WHERE id = ? AND `+tenant,
		append([]any{s.DB.BoolArg(suspended), cardID}, targs...)...)
	if err != nil {
		return errf(s.DB, fmt.Sprintf("suspend anki card %d", cardID), err)
	}
	if err := checkAnkiRowAffected(n, cardID, "suspend"); err != nil {
		return errf(s.DB, "", err)
	}
	return nil
}

// BuryCard hides a card until the start of the next day (UTC). Computed in Go
// (see the type doc) rather than through either backend's date arithmetic.
func (s *AnkiStore) BuryCard(ctx context.Context, scope string, cardID int64) error {
	tenant, targs := s.DB.TenantFilter("", scope)
	tomorrow := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1).Format(anki.TimeLayout)
	n, err := s.DB.Exec(ctx,
		`UPDATE anki_card SET buried_until = `+s.DB.TimestampArg()+` WHERE id = ? AND `+tenant,
		append([]any{tomorrow, cardID}, targs...)...)
	if err != nil {
		return errf(s.DB, fmt.Sprintf("bury anki card %d", cardID), err)
	}
	if err := checkAnkiRowAffected(n, cardID, "bury"); err != nil {
		return errf(s.DB, "", err)
	}
	return nil
}

// RemoveCard deletes a single card from its deck.
func (s *AnkiStore) RemoveCard(ctx context.Context, scope string, cardID int64) error {
	tenant, targs := s.DB.TenantFilter("", scope)
	n, err := s.DB.Exec(ctx,
		`DELETE FROM anki_card WHERE id = ? AND `+tenant, append([]any{cardID}, targs...)...)
	if err != nil {
		return errf(s.DB, fmt.Sprintf("remove anki card %d", cardID), err)
	}
	if err := checkAnkiRowAffected(n, cardID, "remove"); err != nil {
		return errf(s.DB, "", err)
	}
	return nil
}

// reviewLogCols reads a domain.AnkiReviewLog.
func (s *AnkiStore) reviewLogCols() string {
	return `id, card_id, deck_id, kind, key, position_id, rating, state,
		stability, difficulty, elapsed_days, scheduled_days, ` + s.DB.TimestampText("reviewed_at")
}

func scanReviewLog(sc interface{ Scan(...any) error }) (domain.AnkiReviewLog, error) {
	var l domain.AnkiReviewLog
	var positionID *int64
	if err := sc.Scan(&l.ID, &l.CardID, &l.DeckID, &l.Kind, &l.Key, &positionID, &l.Rating, &l.State,
		&l.Stability, &l.Difficulty, &l.ElapsedDays, &l.ScheduledDays, &l.ReviewedAt); err != nil {
		return domain.AnkiReviewLog{}, err
	}
	if positionID != nil {
		l.PositionID = *positionID
	}
	return l, nil
}

// DeckCards streams a deck's cards with their scheduling state, in id order.
func (s *AnkiStore) DeckCards(ctx context.Context, scope string, deckID int64) iter.Seq2[*domain.AnkiCard, error] {
	return func(yield func(*domain.AnkiCard, error) bool) {
		tenant, targs := s.DB.TenantFilter("", scope)
		rows, err := s.DB.Query(ctx, `SELECT `+s.ankiCardCols()+` FROM anki_card WHERE `+tenant+` AND deck_id = ? ORDER BY id`,
			append(targs, deckID)...)
		if err != nil {
			yield(nil, errf(s.DB, "anki deck cards", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanAnkiCard(rows)
			if err != nil {
				yield(nil, errf(s.DB, "anki deck cards", err))
				return
			}
			if !yield(&c, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, errf(s.DB, "anki deck cards", err))
		}
	}
}

// ReviewLog streams the recorded review events, most recent first. A deckID
// of 0 spans every deck in the tenant; limit <= 0 means no limit.
func (s *AnkiStore) ReviewLog(ctx context.Context, scope string, deckID int64, limit int) iter.Seq2[*domain.AnkiReviewLog, error] {
	return func(yield func(*domain.AnkiReviewLog, error) bool) {
		tenant, targs := s.DB.TenantFilter("", scope)
		query := `SELECT ` + s.reviewLogCols() + ` FROM anki_review_log WHERE ` + tenant
		args := append([]any{}, targs...)
		if deckID != 0 {
			query += ` AND deck_id = ?`
			args = append(args, deckID)
		}
		query += ` ORDER BY reviewed_at DESC, id DESC`
		if limit > 0 {
			query += fmt.Sprintf(` LIMIT %d`, limit)
		}
		rows, err := s.DB.Query(ctx, query, args...)
		if err != nil {
			yield(nil, errf(s.DB, "anki review log", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			l, err := scanReviewLog(rows)
			if err != nil {
				yield(nil, errf(s.DB, "anki review log", err))
				return
			}
			if !yield(&l, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, errf(s.DB, "anki review log", err))
		}
	}
}

// Retention measures a deck's pass rate on review-state cards against its
// target retention. Read-only by contract (ADR-0026 rule 5): writing a new
// target back is the feedback loop FSRS's authors reject.
func (s *AnkiStore) Retention(ctx context.Context, scope string, deckID int64) (*domain.AnkiRetention, error) {
	dtenant, dtargs := s.DB.TenantFilter("", scope)
	var target float64
	err := s.DB.QueryRow(ctx,
		`SELECT request_retention FROM anki_deck WHERE id = ? AND `+dtenant,
		append([]any{deckID}, dtargs...)...).Scan(&target)
	if errors.Is(err, ErrNoRows) {
		return nil, errf(s.DB, fmt.Sprintf("anki deck %d retention", deckID), storage.ErrNotFound)
	}
	if err != nil {
		return nil, errf(s.DB, fmt.Sprintf("anki deck %d retention", deckID), err)
	}

	ltenant, ltargs := s.DB.TenantFilter("", scope)
	var total, passed int
	if err := s.DB.QueryRow(ctx,
		`SELECT COUNT(*), COALESCE(SUM(CASE WHEN rating >= 2 THEN 1 ELSE 0 END), 0)
		 FROM anki_review_log WHERE deck_id = ? AND state = 2 AND `+ltenant,
		append([]any{deckID}, ltargs...)...).Scan(&total, &passed); err != nil {
		return nil, errf(s.DB, fmt.Sprintf("anki deck %d retention", deckID), err)
	}

	res := &domain.AnkiRetention{SampleSize: total, TargetRetention: target}
	if total > 0 {
		res.ObservedRetention = float64(passed) / float64(total)
	}
	return res, nil
}

// ReviewsByGameType counts the POSITIONS reviewed since `since`, grouped by
// the position's derived plan of play. Positions, not reviews: repetitions of
// one card must not look like coverage.
func (s *AnkiStore) ReviewsByGameType(ctx context.Context, scope string, since string) (map[string]int, error) {
	tenant, targs := s.DB.TenantFilter("rl", scope)
	rows, err := s.DB.Query(ctx,
		`SELECT COALESCE(p.game_type, 0), COUNT(DISTINCT rl.position_id)
		 FROM anki_review_log rl
		 INNER JOIN position p ON p.id = rl.position_id`+andSameTenant(s.DB, "p", "rl")+`
		 WHERE `+tenant+` AND rl.reviewed_at >= ?
		 GROUP BY p.game_type`,
		append(targs, since)...)
	if err != nil {
		return nil, errf(s.DB, "count reviews by game type", err)
	}
	defer rows.Close()
	out := make(map[string]int)
	for rows.Next() {
		var gameType, n int
		if err := rows.Scan(&gameType, &n); err != nil {
			return nil, errf(s.DB, "count reviews by game type", err)
		}
		out[domain.GameType(gameType).String()] = n
	}
	return out, rows.Err()
}
