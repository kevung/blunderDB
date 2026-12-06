//go:build postgres

package postgres_test

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	pg "github.com/kevung/blunderdb/pkg/blunderdb/storage/postgres"
)

// TestMigrate_080_FromAnRLSLibrary replays 080 the way an upgrade does: on a
// two-tenant library whose RLS is FORCEd, by its owner (neither superuser nor
// BYPASSRLS). A backfill that forgets to lift FORCE sees no deck and loses
// every override in silence; one that leaves the journal trigger on dates
// every deck at the instant of the migration.
func TestMigrate_080_FromAnRLSLibrary(t *testing.T) {
	ctx := context.Background()
	s, conn, ownerDSN := openAsRLSOwner(t)
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	rls, err := pg.Open(ctx, ownerDSN, &storage.Options{EnableRLS: true})
	if err != nil {
		t.Fatalf("Open with RLS: %v", err)
	}
	t.Cleanup(func() { _ = rls.Close() })
	for _, scope := range []string{"1", "2"} {
		if _, err := rls.Anki().CreateDeck(tctx(ctx, scope), scope, "tuned", "", domain.AnkiSourceSearch, 0, ""); err != nil {
			t.Fatalf("tenant %s: %v", scope, err)
		}
	}
	// The decks as a 2.62.0 library holds them: tuned, no override named.
	execUnforced(t, conn, []string{"anki_deck"}, []string{
		`UPDATE anki_deck SET request_retention = 0.85, session_limit = 20, own_settings = ''`,
		`DELETE FROM schema_migrations WHERE version = '080_anki_daily_pace'`,
	})

	journal := func(scope string) []storage.Change {
		t.Helper()
		cs, err := rls.ChangeJournal().Changes(tctx(ctx, scope), scope, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		return cs
	}
	before := map[string][]storage.Change{"1": journal("1"), "2": journal("2")}

	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("Migrate 080 under RLS: %v", err)
	}
	assertForced(t, conn, "anki_deck", "change_log")

	for _, scope := range []string{"1", "2"} {
		var own string
		asTenant(t, conn, scope, func() {
			if err := conn.QueryRow(ctx, `SELECT own_settings FROM anki_deck WHERE name = 'tuned'`).Scan(&own); err != nil {
				t.Fatalf("tenant %s: %v", scope, err)
			}
		})
		if own != "sessionLimit,requestRetention," {
			t.Errorf("tenant %s deck owns %q, want its session limit and retention", scope, own)
		}
		after := journal(scope)
		if len(after) != len(before[scope]) {
			t.Errorf("tenant %s journal grew under the migration: %+v, was %+v", scope, after, before[scope])
			continue
		}
		for i := range after {
			if after[i].Seq != before[scope][i].Seq || after[i].Op != before[scope][i].Op {
				t.Errorf("tenant %s: the migration dated %+v, was %+v", scope, after[i], before[scope][i])
			}
		}
	}

	var enabled string
	if err := conn.QueryRow(ctx, `SELECT tgenabled::text FROM pg_trigger
		WHERE tgrelid = 'anki_deck'::regclass AND tgname = 'change_log_anki_deck_update'`).Scan(&enabled); err != nil {
		t.Fatal(err)
	}
	if enabled != "O" {
		t.Errorf("deck journal trigger left in state %q, want enabled", enabled)
	}
}
