package sqlshared

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/anki"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// ankiSettingsCols reads a deck's stored settings, in ankiSettingsScan order.
func ankiSettingsCols(db Execer, alias string) string {
	c := func(col string) string { return alias + col }
	return c("request_retention") + `, ` + c("maximum_interval") + `, ` + db.BoolAsInt(c("enable_fuzz")) + `, ` +
		c("session_limit") + `, ` + c("new_per_day") + `, ` + c("day_start_hour") + `, COALESCE(` + c("own_settings") + `,'')`
}

// ankiSettingsScan holds the scan targets of ankiSettingsCols.
type ankiSettingsScan struct {
	retention, interval float64
	fuzz                int
	limit, perDay       *int64
	dayStart            int
	own                 string
}

func (a *ankiSettingsScan) targets() []any {
	return []any{&a.retention, &a.interval, &a.fuzz, &a.limit, &a.perDay, &a.dayStart, &a.own}
}

func intPtr(p *int64) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

// settings returns the deck's stored settings and the names it owns.
func (a *ankiSettingsScan) settings() domain.AnkiDeckSettings {
	return domain.AnkiDeckSettings{
		AnkiSettings: domain.AnkiSettings{
			NewPerDay: intPtr(a.perDay), SessionLimit: intPtr(a.limit), DayStartHour: a.dayStart,
			RequestRetention: a.retention, MaximumInterval: a.interval, EnableFuzz: a.fuzz != 0,
		},
		Own: domain.ParseAnkiOwn(a.own),
	}
}

// ankiSettingsArgs are the values of ankiSettingsAssign, in order.
func ankiSettingsArgs(db Execer, s domain.AnkiDeckSettings) []any {
	opt := func(p *int) any {
		if p == nil {
			return nil
		}
		return *p
	}
	return []any{s.RequestRetention, s.MaximumInterval, db.BoolArg(s.EnableFuzz), opt(s.SessionLimit),
		opt(s.NewPerDay), s.DayStartHour, domain.FormatAnkiOwn(s.Own)}
}

// ankiSettingsColumns names the columns ankiSettingsArgs fills.
var ankiSettingsColumns = []string{"request_retention", "maximum_interval", "enable_fuzz", "session_limit",
	"new_per_day", "day_start_hour", "own_settings"}

// ankiSettingsAssign is the SET list of an UPDATE writing ankiSettingsArgs.
var ankiSettingsAssign = strings.Join(ankiSettingsColumns, " = ?, ") + " = ?"

// AnkiDefaults — see storage.AnkiStore.
func (s *AnkiStore) AnkiDefaults(ctx context.Context, scope string) (domain.AnkiSettings, error) {
	return ankiDefaults(ctx, s.DB, scope)
}

func ankiDefaults(ctx context.Context, db Execer, scope string) (domain.AnkiSettings, error) {
	table, scoped := db.LibrarySettingsTable()
	query := `SELECT key, COALESCE(value,'') FROM ` + table + ` WHERE `
	args := []any{}
	if scoped {
		query += db.ScopeColumn() + ` = ? AND `
		args = append(args, db.ScopeArg(scope))
	}
	query += `key IN (` + Placeholders(len(storage.AnkiDefaultKeys)) + `)`
	for _, k := range storage.AnkiDefaultKeys {
		args = append(args, k)
	}
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return domain.AnkiSettings{}, errf(db, "load anki defaults", err)
	}
	defer rows.Close()
	kv := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return domain.AnkiSettings{}, errf(db, "load anki defaults", err)
		}
		kv[k] = v
	}
	if err := rows.Err(); err != nil {
		return domain.AnkiSettings{}, errf(db, "load anki defaults", err)
	}
	return storage.ParseAnkiDefaults(kv), nil
}

// SaveAnkiDefaults — see storage.AnkiStore. The rows are written in one
// transaction, so a library never schedules with half of a change.
func (s *AnkiStore) SaveAnkiDefaults(ctx context.Context, scope string, settings domain.AnkiSettings) error {
	if err := settings.Validate(); err != nil {
		return errf(s.DB, "save anki defaults", fmt.Errorf("%w: %w", storage.ErrInvalid, err))
	}
	table, scoped := s.DB.LibrarySettingsTable()
	cols, conflict := []string{"key", "value"}, []string{"key"}
	prefix := []any{}
	if scoped {
		cols = append([]string{s.DB.ScopeColumn()}, cols...)
		conflict = append([]string{s.DB.ScopeColumn()}, conflict...)
		prefix = append(prefix, s.DB.ScopeArg(scope))
	}
	upsert := `INSERT INTO ` + table + ` (` + strings.Join(cols, ", ") + `) VALUES (` + Placeholders(len(cols)) + `)
		ON CONFLICT (` + strings.Join(conflict, ", ") + `) DO UPDATE SET value = EXCLUDED.value`
	err := s.DB.Transact(ctx, func(tx Execer) error {
		for k, v := range storage.AnkiDefaultsRows(settings) {
			if _, err := tx.Exec(ctx, upsert, append(append([]any{}, prefix...), k, v)...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return errf(s.DB, "save anki defaults", err)
	}
	return nil
}

// deckSettingsInForce reads a deck's settings and resolves them against the
// library defaults.
func deckSettingsInForce(ctx context.Context, db Execer, scope string, deckID int64) (domain.AnkiSettings, error) {
	tenant, targs := db.TenantFilter("", scope)
	var a ankiSettingsScan
	err := db.QueryRow(ctx, `SELECT `+ankiSettingsCols(db, "")+` FROM anki_deck WHERE id = ? AND `+tenant,
		append([]any{deckID}, targs...)...).Scan(a.targets()...)
	if errors.Is(err, ErrNoRows) {
		return domain.AnkiSettings{}, fmt.Errorf("deck: %w", storage.ErrNotFound)
	}
	if err != nil {
		return domain.AnkiSettings{}, err
	}
	def, err := ankiDefaults(ctx, db, scope)
	if err != nil {
		return domain.AnkiSettings{}, err
	}
	return a.settings().Resolve(def), nil
}

// ankiDayStartText is the start of the review day at now, in the timestamp
// text the review log stores (UTC).
func ankiDayStartText(now time.Time, hour int) string {
	return domain.AnkiDayStart(now.Local(), hour).UTC().Format(anki.TimeLayout)
}

// newQuota is how many new cards the deck may still introduce today, or -1
// for no cap. A card is introduced by its first grade, logged with the state
// it had before (0, New): undoing that grade deletes the row and gives the
// card back to the quota.
func newQuota(ctx context.Context, db Execer, scope string, deckID int64, s domain.AnkiSettings) (int, error) {
	if s.NewPerDay == nil {
		return -1, nil
	}
	tenant, targs := db.TenantFilter("", scope)
	var n int
	if err := db.QueryRow(ctx,
		`SELECT COUNT(*) FROM anki_review_log WHERE deck_id = ? AND state = 0 AND reviewed_at >= `+db.TimestampArg()+` AND `+tenant,
		append([]any{deckID, ankiDayStartText(time.Now(), s.DayStartHour)}, targs...)...).Scan(&n); err != nil {
		return 0, err
	}
	return domain.AnkiNewQuota(s.NewPerDay, n), nil
}
