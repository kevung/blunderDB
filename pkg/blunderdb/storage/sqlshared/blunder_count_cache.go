package sqlshared

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// The blunder count reads every analysis, so it is cached in the library's
// settings table (LibrarySettingsTable: metadata on a single-library SQLite
// file, the tenant-scoped library_settings on PostgreSQL, under RLS and purged
// with the tenant) as the row storage.LibrarySettingBlunderCountKey, value
// "<threshold>:<count>:<epoch>", valid only at the threshold it names.
//
// Triggers on BlunderCountTriggerTables delete the row on every write that
// could change the count, whatever path the write takes. A present row is
// therefore never stale — provided the triggers exist, which the reader checks
// before believing it.
//
// The same row dates the library's analysed rows for the caches derived from
// them (writeEpoch): its epoch is drawn afresh each time the row is written,
// so an epoch read twice names the same rows.

// BlunderCountTriggerTables are the tables whose writes can change the blunder
// count, or what the caches dated by writeEpoch read; the schema puts one
// trigger per write kind on each. match is there for the stats, whose filters
// and rows read some of its columns: only an update of
// BlunderCountMatchColumns that changes one of them fires, so that a visit
// recorded on the match (last_visited_position) recounts nothing.
var BlunderCountTriggerTables = []string{"position", "analysis", "move", "action_label", "match"}

// BlunderCountMatchColumns are the match columns a stats filter or row reads.
var BlunderCountMatchColumns = []string{"tournament_id", "player1_name", "player2_name", "match_date", "match_length"}

// cachedOrRecountedBlunders answers from the cache when it holds for the
// library's threshold, and otherwise counts and caches.
//
// The count and its caching share one transaction, so that no write can land
// between them unseen. On SQLite a write committed after the count began makes
// the upsert fail (the transaction's snapshot is stale). On PostgreSQL every
// trigger holds a shared advisory lock on the tenant until its transaction
// ends (blunder_count_share_lock): taking it exclusively here means no write
// is in flight, and every later write waits for this commit and then deletes
// the row. When the lock is taken, the count is returned uncached.
func cachedOrRecountedBlunders(ctx context.Context, db Execer, scope string) (int, error) {
	settings, err := librarySettings(ctx, db, scope)
	if err != nil {
		return 0, err
	}
	threshold := settings.BlunderThresholdMP
	if n, ok := cachedBlunderCount(ctx, db, scope, threshold); ok {
		return n, nil
	}
	if RefusesWrites(ctx, db) || !blunderCountTriggersInPlace(ctx, db) {
		return recountBlunders(ctx, db, scope, threshold)
	}

	n, counted := 0, false
	err = db.Transact(ctx, func(tx Execer) error {
		lockedOut := false
		if tx.Name() == "postgres" {
			var got bool
			if err := tx.QueryRow(ctx, `SELECT blunder_count_try_lock(?)`, tx.ScopeArg(scope)).Scan(&got); err != nil {
				return err
			}
			lockedOut = !got
		}
		c, err := recountBlunders(ctx, tx, scope, threshold)
		if err != nil {
			return err
		}
		n, counted = c, true
		if lockedOut {
			return nil
		}
		query, args := blunderCountUpsert(tx, scope, strconv.Itoa(threshold)+":"+strconv.Itoa(c)+":"+newEpoch())
		_, err = tx.Exec(ctx, query, args...)
		return err
	})
	if counted {
		return n, nil
	}
	return 0, err
}

// blunderCountWhere selects the scope's cache row in its table.
func blunderCountWhere(db Dialect, scope string) (table, where string, args []any) {
	table, scoped := db.LibrarySettingsTable()
	if scoped {
		return table, db.ScopeColumn() + ` = ? AND key = ?`, []any{db.ScopeArg(scope), storage.LibrarySettingBlunderCountKey}
	}
	return table, `key = ?`, []any{storage.LibrarySettingBlunderCountKey}
}

// blunderCountUpsert writes the scope's cache row.
func blunderCountUpsert(db Dialect, scope, value string) (string, []any) {
	table, scoped := db.LibrarySettingsTable()
	cols, conflict := []string{"key", "value"}, []string{"key"}
	args := []any{storage.LibrarySettingBlunderCountKey, value}
	if scoped {
		cols = append([]string{db.ScopeColumn()}, cols...)
		conflict = append([]string{db.ScopeColumn()}, conflict...)
		args = append([]any{db.ScopeArg(scope)}, args...)
	}
	return `INSERT INTO ` + table + ` (` + strings.Join(cols, ", ") + `) VALUES (` +
		strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",") + `)
		ON CONFLICT (` + strings.Join(conflict, ", ") + `) DO UPDATE SET value = EXCLUDED.value`, args
}

// cachedBlunderCount reads the cached count, valid only at the threshold it
// was counted at and only while the triggers that invalidate it exist: a
// database whose triggers were lost (a table rebuilt by hand, an older
// binary's schema) gets no answer from the cache rather than a stale one.
func cachedBlunderCount(ctx context.Context, db Execer, scope string, threshold int) (int, bool) {
	table, where, args := blunderCountWhere(db, scope)
	var v string
	if err := db.QueryRow(ctx, `SELECT COALESCE(value,'') FROM `+table+` WHERE `+where, args...).Scan(&v); err != nil {
		return 0, false
	}
	n, _, ok := parseBlunderCount(v, threshold)
	if !ok || !blunderCountTriggersInPlace(ctx, db) {
		return 0, false
	}
	return n, true
}

// parseBlunderCount reads a cache row's value at threshold. A row an older
// binary wrote carries no epoch: its count holds, its epoch is "".
func parseBlunderCount(v string, threshold int) (count int, epoch string, ok bool) {
	parts := strings.SplitN(v, ":", 3)
	if len(parts) < 2 || parts[0] != strconv.Itoa(threshold) {
		return 0, "", false
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n < 0 {
		return 0, "", false
	}
	if len(parts) == 3 {
		epoch = parts[2]
	}
	return n, epoch, true
}

func newEpoch() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// writeEpoch names the state of the library's analysed rows: it changes with
// every write to BlunderCountTriggerTables, whatever path the write takes,
// and is drawn at random, so it also tells two libraries apart. A cache
// derived from those rows holds while the epoch it was computed under is
// current. ok is false when no epoch can be vouched for (a read-only
// connection without a row, triggers missing, a write in flight on
// PostgreSQL): the caller then computes without caching. Read the epoch
// before the rows it dates: a write landing in between deletes the row, and
// the next epoch differs.
func writeEpoch(ctx context.Context, db Execer, scope string) (epoch string, ok bool, err error) {
	settings, err := librarySettings(ctx, db, scope)
	if err != nil {
		return "", false, err
	}
	table, where, args := blunderCountWhere(db, scope)
	readOnly := RefusesWrites(ctx, db)
	read := func() (string, bool, error) {
		// A reader that cannot write the row would recount every analysis
		// for nothing: it only reads the row a writer left.
		if !readOnly {
			if _, err := cachedOrRecountedBlunders(ctx, db, scope); err != nil {
				return "", false, err
			}
		}
		var v string
		if err := db.QueryRow(ctx, `SELECT COALESCE(value,'') FROM `+table+` WHERE `+where, args...).Scan(&v); err != nil {
			return "", false, nil
		}
		_, epoch, ok := parseBlunderCount(v, settings.BlunderThresholdMP)
		return epoch, ok, nil
	}
	epoch, ok, err = read()
	if err != nil || (ok && epoch == "" && !readOnly) {
		// A row without an epoch is forgotten, so that it is counted
		// again and written with one; forgetting a cache row is always safe.
		if err == nil {
			if _, err = db.Exec(ctx, `DELETE FROM `+table+` WHERE `+where, args...); err == nil {
				epoch, ok, err = read()
			}
		}
	}
	if err != nil || !ok || epoch == "" || !blunderCountTriggersInPlace(ctx, db) {
		return "", false, err
	}
	return epoch, true, nil
}

// blunderCountTriggersInPlace reports whether every invalidating trigger
// exists on the tables the queries name: three per table (insert, update,
// delete), plus on PostgreSQL the one that refuses TRUNCATE, all on the
// tables of the current schema.
func blunderCountTriggersInPlace(ctx context.Context, db Execer) bool {
	query := `SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND name LIKE 'blunder_count_forget_%'`
	want := 3 * len(BlunderCountTriggerTables)
	if db.Name() == "postgres" {
		query = `SELECT COUNT(*) FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
			WHERE NOT t.tgisinternal AND t.tgname LIKE 'blunder_count_forget_%'
			  AND c.relnamespace = current_schema()::regnamespace`
		want = 4 * len(BlunderCountTriggerTables)
	}
	var n int
	if err := db.QueryRow(ctx, query).Scan(&n); err != nil {
		return false
	}
	return n == want
}
