//go:build postgres

package postgres_test

import (
	"context"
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
