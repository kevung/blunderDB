package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// libraryLabelledByOlderRules is a library whose every position carries a
// plan the current rules no longer compute, recorded as written by the
// previous rules, then reopened.
func libraryLabelledByOlderRules(t *testing.T, name string) *Database {
	t.Helper()
	path := filepath.Join(tempDir(t), name)
	d := NewDatabase()
	if err := d.SetupDatabase(path); err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, d)
	if _, err := d.ImportXGMatch(fillFixtures[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`UPDATE position SET game_type = ?`, int(domain.TypeBlitz)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`UPDATE metadata SET value = 'heuristique_v1' WHERE key = ?`, sqlshared.GameTypeRulesKey); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.OpenDatabase(path); err != nil {
		t.Fatal(err)
	}
	return d
}

func assertCurrentGameTypes(t *testing.T, d *Database) {
	t.Helper()
	var retired int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM position WHERE game_type IN (?, ?, ?)`,
		int(domain.TypeAcePoint), int(domain.TypeBlitz), int(domain.TypePrimeVsPrime)).Scan(&retired); err != nil {
		t.Fatal(err)
	}
	if retired != 0 {
		t.Fatalf("%d position(s) still carry a retired plan", retired)
	}
	var rules string
	if err := d.db.QueryRow(`SELECT value FROM metadata WHERE key = ?`, sqlshared.GameTypeRulesKey).Scan(&rules); err != nil {
		t.Fatal(err)
	}
	if rules != engine.GameTypeRulesVersion {
		t.Fatalf("rules recorded %q, want %q", rules, engine.GameTypeRulesVersion)
	}
}

func TestOpen_DesktopRelabelsOlderPlansInBackground(t *testing.T) {
	d := libraryLabelledByOlderRules(t, "older-rules.db")
	r := recordFill(d)
	if !d.FillMatchStatsInBackground() {
		t.Fatal("no background pass started on a library labelled by older rules")
	}
	if err := waitEnd(t, r); err != nil {
		t.Fatalf("background pass ended with %v", err)
	}
	assertCurrentGameTypes(t, d)
	if n := missingStats(t, d); n != 0 {
		t.Fatalf("%d match(es) left without statistics after the relabelling", n)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.progress) == 0 {
		t.Fatal("no progress reported")
	}
}

func TestOpen_CLIRelabelsOlderPlans(t *testing.T) {
	d := libraryLabelledByOlderRules(t, "older-rules-cli.db")
	n, err := RelabelStaleGameTypes(d)
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no position relabelled")
	}
	assertCurrentGameTypes(t, d)
	if n, err := RelabelStaleGameTypes(d); err != nil || n != 0 {
		t.Fatalf("second pass relabelled %d (%v); want nothing", n, err)
	}
}

func TestSetup_NewLibraryHasCurrentRules(t *testing.T) {
	d := NewDatabase()
	if err := d.SetupDatabase(filepath.Join(tempDir(t), "new.db")); err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, d)
	recordFill(d)
	if d.FillMatchStatsInBackground() {
		t.Fatal("a new library starts a background pass")
	}
}

// TestRepair_RecordsCurrentRules: repair relabels the whole library, so it
// records the rules even when no row had to change.
func TestRepair_RecordsCurrentRules(t *testing.T) {
	d := NewDatabase()
	if err := d.SetupDatabase(filepath.Join(tempDir(t), "repair.db")); err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, d)
	if _, err := d.db.Exec(`UPDATE metadata SET value = 'heuristique_v1' WHERE key = ?`, sqlshared.GameTypeRulesKey); err != nil {
		t.Fatal(err)
	}
	if _, err := d.RepairGamePhases(); err != nil {
		t.Fatal(err)
	}
	assertCurrentGameTypes(t, d)
}

func countMatchStats(t *testing.T, d *Database) int {
	t.Helper()
	var n int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM match_stats`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRelabel_InterruptedPassStillDropsStats: a pass stopped after a lot has
// relabelled rows, then run again to its end, finds nothing left to change;
// the statistics computed under the older plans must not survive it.
func TestRelabel_InterruptedPassStillDropsStats(t *testing.T) {
	d := libraryLabelledByOlderRules(t, "interrupted.db")
	if _, err := d.db.Exec(`INSERT OR IGNORE INTO match_stats (match_id, seat) SELECT id, 1 FROM match`); err != nil {
		t.Fatal(err)
	}
	if countMatchStats(t, d) == 0 {
		t.Fatal("fixture holds no match statistics")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := d.relabelGameTypeLots(ctx, nil, func(int, int) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted pass ended with %v, want context.Canceled", err)
	}
	if n, err := RelabelStaleGameTypes(d); err != nil || n != 0 {
		t.Fatalf("resumed pass relabelled %d (%v); want nothing left", n, err)
	}
	assertCurrentGameTypes(t, d)
	if n := countMatchStats(t, d); n != 0 {
		t.Fatalf("%d match statistics row(s) still computed under the older plans", n)
	}
}
