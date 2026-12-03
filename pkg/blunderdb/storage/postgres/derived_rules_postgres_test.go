//go:build postgres

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// TestBackfillDeferredRelabelsEveryTenantUnderForcedRLS: positions of two
// tenants labelled by older rules, owned by a role FORCEd row-level security
// binds, are all relabelled by the deferred pass, which only then records the
// current rules.
func TestBackfillDeferredRelabelsEveryTenantUnderForcedRLS(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	for i, scope := range []string{"1", "2"} {
		for j := range 3 {
			p := domain.InitializePosition()
			p.Board.Points[1+i].Checkers = 1 + j
			if _, err := s.Positions().Save(ctx, scope, &p); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	execUnforced(t, conn, []string{"position"}, []string{
		fmt.Sprintf(`UPDATE position SET game_type = %d`, domain.TypeBlitz),
		`INSERT INTO metadata (key, value) VALUES ('` + sqlshared.GameTypeRulesKey + `', 'heuristique_v1')
		 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`,
	})

	if err := s.BackfillDeferred(ctx); err != nil {
		t.Fatalf("BackfillDeferred: %v", err)
	}

	retired := 0
	for _, scope := range []string{"1", "2"} {
		asTenant(t, conn, scope, func() {
			retired += count(t, conn, `SELECT count(*) FROM position WHERE game_type IN ($1, $2, $3)`,
				int(domain.TypeAcePoint), int(domain.TypeBlitz), int(domain.TypePrimeVsPrime))
		})
	}
	if retired != 0 {
		t.Fatalf("%d position(s) still carry a retired plan", retired)
	}
	var rules string
	if err := conn.QueryRow(ctx, `SELECT value FROM metadata WHERE key = $1`, sqlshared.GameTypeRulesKey).Scan(&rules); err != nil {
		t.Fatal(err)
	}
	if rules != engine.GameTypeRulesVersion {
		t.Fatalf("rules recorded %q, want %q", rules, engine.GameTypeRulesVersion)
	}
}

// TestReclassifyGameTypes_InterruptedPassStillDropsStats: a pass stopped after
// a lot has relabelled every tenant's rows, then run again to its end, finds
// nothing left to change; the statistics computed under the older plans must
// not survive it.
func TestReclassifyGameTypes_InterruptedPassStillDropsStats(t *testing.T) {
	ctx := context.Background()
	s, conn, _ := openAsRLSOwner(t)
	var seed []string
	for i, scope := range []string{"1", "2"} {
		matchID, err := s.Matches().Save(ctx, scope, &domain.Match{Player1Name: "Alice", Player2Name: "Bob", MatchLength: 7})
		if err != nil {
			t.Fatal(err)
		}
		p := domain.InitializePosition()
		p.Board.Points[1+i].Checkers = 2
		if _, err := s.Positions().Save(ctx, scope, &p); err != nil {
			t.Fatal(err)
		}
		seed = append(seed, fmt.Sprintf(
			`INSERT INTO match_stats (tenant_id, match_id, seat, checker_moves) VALUES (%s, %d, 1, 0)`, scope, matchID))
	}
	if err := s.ApplyRLS(ctx); err != nil {
		t.Fatalf("ApplyRLS: %v", err)
	}
	execUnforced(t, conn, []string{"position", "match_stats"}, append(seed,
		fmt.Sprintf(`UPDATE position SET game_type = %d`, domain.TypeBlitz),
		`INSERT INTO metadata (key, value) VALUES ('`+sqlshared.GameTypeRulesKey+`', 'heuristique_v1')
		 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`,
	))

	stop, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, err := s.ReclassifyStaleGameTypes(stop, func(int, int) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted pass ended with %v, want context.Canceled", err)
	}
	if n, err := s.ReclassifyStaleGameTypes(ctx, nil); err != nil || n != 0 {
		t.Fatalf("resumed pass relabelled %d (%v); want nothing left", n, err)
	}
	stats := 0
	for _, scope := range []string{"1", "2"} {
		asTenant(t, conn, scope, func() {
			stats += count(t, conn, `SELECT count(*) FROM match_stats`)
		})
	}
	if stats != 0 {
		t.Fatalf("%d match statistics row(s) still computed under the older plans", stats)
	}
}

// TestMigrate_NewDatabaseRecordsCurrentRules: a new database holds no
// position labelled by older rules, so its first deferred pass has nothing to
// relabel.
func TestMigrate_NewDatabaseRecordsCurrentRules(t *testing.T) {
	_, conn, _ := openAsRLSOwner(t)
	var rules string
	if err := conn.QueryRow(context.Background(), `SELECT value FROM metadata WHERE key = $1`, sqlshared.GameTypeRulesKey).Scan(&rules); err != nil {
		t.Fatal(err)
	}
	if rules != engine.GameTypeRulesVersion {
		t.Fatalf("rules recorded %q, want %q", rules, engine.GameTypeRulesVersion)
	}
}
