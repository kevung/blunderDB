package database

// Pagination of the SQL search and the bitboard pre-filter of a checker
// structure.

import (
	"slices"
	"sort"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// ---------- shared test DB seeded from testdata/test.xg ----------

func setupSearchTestDB(t *testing.T) *Database {
	t.Helper()
	return newTestDBWithXG(t)
}

// sortedIDs returns a sorted slice of position IDs from the result.
func sortedIDs(positions []Position) []int64 {
	ids := make([]int64, len(positions))
	for i, p := range positions {
		ids[i] = p.ID
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// ---------- pagination test ----------

// TestSearch_PaginationStable verifies that paginating with LIMIT/OFFSET produces
// a stable, non-overlapping result whose union equals the full result.
// The implementation uses ORDER BY p.id, so results are deterministic.
func TestSearch_PaginationStable(t *testing.T) {
	t.Parallel()
	db := setupSearchTestDB(t)

	// Import a second file to have more positions.
	if _, err := db.ImportXGMatch("testdata/charlot1-charlot2_7p_2025-11-08-2305.xg"); err != nil {
		t.Logf("optional second import failed (ignored): %v", err)
	}

	// Count total positions in DB.
	var total int
	db.mu.Lock()
	if err := db.db.QueryRow(`SELECT COUNT(*) FROM position`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	db.mu.Unlock()

	if total < 10 {
		t.Skipf("not enough positions (%d < 10) for pagination test", total)
	}

	// Full result (unbounded ListOpts).
	full, _, err := db.LoadPositionsByFiltersCore(SearchFilters{Filter: Position{}}, storage.ListOpts{})
	if err != nil {
		t.Fatalf("full query: %v", err)
	}

	// Two pages of ListOpts.Limit/Offset, pushed into the SQL scan itself.
	n := 10
	if len(full) < n {
		n = len(full)
	}
	first10IDs := make([]int64, n)
	for i := 0; i < n; i++ {
		first10IDs[i] = full[i].ID
	}

	half := n / 2
	page1, _, err := db.LoadPositionsByFiltersCore(SearchFilters{Filter: Position{}}, storage.ListOpts{Limit: half})
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	page2, _, err := db.LoadPositionsByFiltersCore(SearchFilters{Filter: Position{}}, storage.ListOpts{Limit: n - half, Offset: half})
	if err != nil {
		t.Fatalf("page2: %v", err)
	}

	// Union of page1+page2 must equal the first n of full.
	combined := append(page1, page2...)
	if len(combined) != n {
		t.Errorf("page1(%d) + page2(%d) = %d, want %d", len(page1), len(page2), len(combined), n)
	}
	combinedIDs := sortedIDs(combined)
	sortedFirst10 := make([]int64, len(first10IDs))
	copy(sortedFirst10, first10IDs)
	sort.Slice(sortedFirst10, func(i, j int) bool { return sortedFirst10[i] < sortedFirst10[j] })
	for i := range combinedIDs {
		if combinedIDs[i] != sortedFirst10[i] {
			t.Errorf("pagination ID mismatch at %d: got %d want %d", i, combinedIDs[i], sortedFirst10[i])
		}
	}
	t.Logf("pagination OK: page1=%d page2=%d total=%d", len(page1), len(page2), len(full))
}

// ---------- bitboard prime pattern test ----------

// TestSearch_PrimePattern_BitboardOnly seeds a known prime position and verifies
// that the bitboard SQL pre-filter matches it (tight=false path: SQL is sufficient).
func TestSearch_PrimePattern_BitboardOnly(t *testing.T) {
	t.Parallel()
	db := setupSearchTestDB(t)

	// Build a filter board requesting Black ≥1 checker on each of points 8-12
	// (a 5-prime in Black's outer board), each with exactly 1 checker (tight=false).
	filterPos := Position{}
	for _, pt := range []int{8, 9, 10, 11, 12} {
		filterPos.Board.Points[pt] = Point{Color: Black, Checkers: 1}
	}
	prime := InitializePosition()
	for _, pt := range []int{8, 9, 10, 11, 12} {
		prime.Board.Points[pt] = Point{Color: Black, Checkers: 2}
	}
	primeID, err := db.SavePosition(&prime)
	if err != nil {
		t.Fatalf("SavePosition: %v", err)
	}

	// Verify CheckerStructureMasks returns tight=false for this template.
	_, _, _, _, tight := engine.CheckerStructureMasks(filterPos)
	if tight {
		t.Fatalf("expected tight=false for 1-checker-per-point prime template; got tight=true")
	}

	// new SQL-path result
	got, err := db.LoadPositionsByFilters(SearchFilters{Filter: filterPos})
	if err != nil {
		t.Fatalf("new impl: %v", err)
	}

	// The same filter applied in Go, position by position, over the whole library.
	all, err := db.LoadPositionsByFilters(SearchFilters{Filter: Position{}})
	if err != nil {
		t.Fatalf("all positions: %v", err)
	}
	var want []Position
	for i := range all {
		if all[i].MatchesCheckerPosition(filterPos) {
			want = append(want, all[i])
		}
	}

	if !slices.ContainsFunc(got, func(p Position) bool { return p.ID == primeID }) {
		t.Errorf("the seeded prime %d is not found", primeID)
	}
	gotIDs := sortedIDs(got)
	wantIDs := sortedIDs(want)
	if len(gotIDs) != len(wantIDs) {
		t.Errorf("prime pattern count mismatch: SQL=%d Go=%d", len(gotIDs), len(wantIDs))
		return
	}
	for i := range gotIDs {
		if gotIDs[i] != wantIDs[i] {
			t.Errorf("prime pattern ID mismatch at %d: SQL=%d Go=%d", i, gotIDs[i], wantIDs[i])
		}
	}
	t.Logf("prime pattern: %d matches, tight=%v", len(gotIDs), tight)
}
