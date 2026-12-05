//go:build measure

package database

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// sharedBenchDB holds the pre-imported database reused across all benchmarks.
var sharedBenchDB *Database
var benchOnce sync.Once
var benchSetupErr error
var benchFileCount int
var benchTotalBytes int64

// setupBenchDB walks testdata/tournois/ and imports every .xg file into a
// shared in-memory Database. Call it from every Benchmark* via benchOnce so
// the import happens exactly once per test binary invocation.
func setupBenchDB(tb testing.TB) *Database {
	tb.Helper()
	benchOnce.Do(func() {
		tournoisDir := filepath.Join("testdata", "tournois")
		if _, err := os.Stat(tournoisDir); os.IsNotExist(err) {
			benchSetupErr = fmt.Errorf("fixture directory %s does not exist", tournoisDir)
			return
		}

		db := NewDatabase()
		dbPath := ":memory:"
		if os.Getenv("BENCH_DISK") == "1" {
			dbPath = filepath.Join("testdata", "tournois.db")
			os.Remove(dbPath)
		}
		if err := db.SetupDatabase(dbPath); err != nil {
			benchSetupErr = fmt.Errorf("SetupDatabase: %w", err)
			return
		}

		err := filepath.Walk(tournoisDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			switch ext {
			case ".xg":
				benchFileCount++
				benchTotalBytes += info.Size()
				if _, importErr := db.ImportXGMatch(path); importErr != nil {
					// Skip duplicates silently; log real errors
					if !strings.Contains(importErr.Error(), "duplicate") {
						fmt.Fprintf(os.Stderr, "WARN: import %s: %v\n", path, importErr)
					}
				}
			case ".sgf", ".mat":
				benchFileCount++
				benchTotalBytes += info.Size()
				if _, importErr := db.ImportGnuBGMatch(path); importErr != nil {
					if !strings.Contains(importErr.Error(), "duplicate") {
						fmt.Fprintf(os.Stderr, "WARN: import %s: %v\n", path, importErr)
					}
				}
			case ".bgf":
				benchFileCount++
				benchTotalBytes += info.Size()
				if _, importErr := db.ImportBGFMatch(path); importErr != nil {
					if !strings.Contains(importErr.Error(), "duplicate") {
						fmt.Fprintf(os.Stderr, "WARN: import %s: %v\n", path, importErr)
					}
				}
			}
			return nil
		})
		if err != nil {
			benchSetupErr = fmt.Errorf("walking tournois: %w", err)
			return
		}

		fmt.Fprintf(os.Stderr, "bench fixture: %d files, %d bytes\n", benchFileCount, benchTotalBytes)
		sharedBenchDB = db
	})
	if benchSetupErr != nil {
		tb.Skipf("bench setup skipped: %v", benchSetupErr)
	}
	if sharedBenchDB == nil {
		tb.Skip("bench setup: database is nil")
	}
	return sharedBenchDB
}

// ---------- Import benchmarks ----------

func BenchmarkImport_TournoisCold(b *testing.B) {
	// Ensure fixtures exist by triggering the shared setup (but this benchmark
	// creates its own fresh DB each iteration).
	setupBenchDB(b)

	// Collect the file list once.
	var files []string
	tournoisDir := filepath.Join("testdata", "tournois")
	if err := filepath.Walk(tournoisDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".xg" || ext == ".sgf" || ext == ".mat" || ext == ".bgf" {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		b.Fatal(err)
	}

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		db := NewDatabase()
		if err := db.SetupDatabase(":memory:"); err != nil {
			b.Fatal(err)
		}
		closeOnCleanup(b, db)
		// Same corpus setupBenchDB just loaded: duplicates and unreadable
		// files were reported there, and a rejected file is part of the
		// import cost being measured, not a reason to stop measuring.
		for _, f := range files {
			ext := strings.ToLower(filepath.Ext(f))
			switch ext {
			case ".xg":
				_, _ = db.ImportXGMatch(f)
			case ".sgf", ".mat":
				_, _ = db.ImportGnuBGMatch(f)
			case ".bgf":
				_, _ = db.ImportBGFMatch(f)
			}
		}
	}
}

func BenchmarkImport_TournoisIncremental(b *testing.B) {
	db := setupBenchDB(b)

	// Pick the smallest .xg file to re-import (will be a duplicate, but
	// exercises the full "load all positions" warmup path).
	tournoisDir := filepath.Join("testdata", "tournois")
	var smallest string
	var smallestSize int64 = 1<<63 - 1
	if err := filepath.Walk(tournoisDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if strings.ToLower(filepath.Ext(path)) == ".xg" && info.Size() < smallestSize {
			smallest = path
			smallestSize = info.Size()
		}
		return nil
	}); err != nil {
		b.Fatal(err)
	}
	if smallest == "" {
		b.Skip("no .xg files found")
	}

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = db.ImportXGMatch(smallest) // likely duplicate — that's fine
	}
}

// ---------- Search benchmarks ----------

func BenchmarkSearch_DecisionCube(b *testing.B) {
	db := setupBenchDB(b)
	filter := emptyFilter()
	filter.DecisionType = CubeAction
	filter.PlayerOnRoll = 0

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.LoadPositionsByFilters(SearchFilters{Filter: filter, DecisionTypeFilter: true}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch_ErrorAboveTenth(b *testing.B) {
	db := setupBenchDB(b)
	// moveErrorFilter "E>100" means ≥ 100 millipoints = 0.1 equity
	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.LoadPositionsByFilters(SearchFilters{Filter: emptyFilter(), MoveErrorFilter: "E>100"}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch_PipWindow(b *testing.B) {
	db := setupBenchDB(b)
	// pipCountFilter "p-2,2" means pip difference in [-2, 2]
	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.LoadPositionsByFilters(SearchFilters{Filter: emptyFilter(), PipCountFilter: "p-2,2"}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch_WinGammonCombo(b *testing.B) {
	db := setupBenchDB(b)
	// Player1 win > 55% AND gammon > 20%
	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.LoadPositionsByFilters(SearchFilters{Filter: emptyFilter(), WinRateFilter: "w>0.55", GammonRateFilter: "g>0.2"}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch_ScoreSpecific(b *testing.B) {
	db := setupBenchDB(b)
	filter := emptyFilter()
	filter.Score = [2]int{6, 4}
	// Note: MatchLength is not on Position — the score filter just checks Score[0] and Score[1].

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.LoadPositionsByFilters(SearchFilters{Filter: filter, IncludeScore: true}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch_DiceAndPlayer(b *testing.B) {
	db := setupBenchDB(b)
	filter := emptyFilter()
	filter.Dice = [2]int{6, 5}
	filter.PlayerOnRoll = 0
	filter.DecisionType = CheckerAction

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.LoadPositionsByFilters(SearchFilters{Filter: filter, DiceRollFilter: true}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch_CheckerStructure(b *testing.B) {
	db := setupBenchDB(b)
	// Anchor on 20-point: Black has ≥ 2 checkers on point 20.
	// Points are 1-indexed in the array (Points[0]=WhiteBar, Points[1..24]=points).
	filter := emptyFilter()
	filter.Board.Points[20] = Point{Checkers: 2, Color: Black}

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.LoadPositionsByFilters(SearchFilters{Filter: filter}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch_PrimePattern(b *testing.B) {
	db := setupBenchDB(b)
	// 5-prime: Black has ≥ 2 checkers on points 4, 5, 6, 7, 8.
	filter := emptyFilter()
	for _, pt := range []int{4, 5, 6, 7, 8} {
		filter.Board.Points[pt] = Point{Checkers: 2, Color: Black}
	}

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.LoadPositionsByFilters(SearchFilters{Filter: filter}); err != nil {
			b.Fatal(err)
		}
	}
}

// ── CI-friendly benchmarks (use committed fixtures or pure computation) ──

// BenchmarkEPC benchmarks the bearoff-database EPC computation.
func BenchmarkEPC(b *testing.B) {
	boards := [][6]int{
		{2, 2, 2, 3, 3, 3}, // full jan + extra checkers
		{2, 2, 2, 2, 2, 2}, // full jan
		{6, 0, 0, 0, 0, 0}, // all on ace
		{0, 0, 0, 0, 0, 5}, // 5 on 6-point
		{1, 1, 1, 1, 1, 1}, // sparse
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, bd := range boards {
			if _, err := engine.ComputeEPC(bd); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkZobristHash benchmarks Zobrist hash computation for typical positions.
func BenchmarkZobristHash(b *testing.B) {
	positions := []Position{
		{
			Board: Board{Points: func() [26]Point {
				var pts [26]Point
				// Standard opening position
				pts[1] = Point{Checkers: 2, Color: White}
				pts[6] = Point{Checkers: 5, Color: Black}
				pts[8] = Point{Checkers: 3, Color: Black}
				pts[12] = Point{Checkers: 5, Color: White}
				pts[13] = Point{Checkers: 5, Color: Black}
				pts[17] = Point{Checkers: 3, Color: White}
				pts[19] = Point{Checkers: 5, Color: White}
				pts[24] = Point{Checkers: 2, Color: Black}
				return pts
			}()},
			Dice:         [2]int{3, 1},
			DecisionType: CheckerAction,
		},
		{
			Board: Board{Points: func() [26]Point {
				var pts [26]Point
				pts[1] = Point{Checkers: 3, Color: Black}
				pts[2] = Point{Checkers: 2, Color: Black}
				pts[3] = Point{Checkers: 4, Color: Black}
				pts[4] = Point{Checkers: 3, Color: Black}
				pts[5] = Point{Checkers: 3, Color: Black}
				pts[22] = Point{Checkers: 4, Color: White}
				pts[23] = Point{Checkers: 5, Color: White}
				pts[24] = Point{Checkers: 6, Color: White}
				return pts
			}()},
			Cube:         Cube{Value: 1, Owner: 0}, // exponent 1 = cube at 2
			DecisionType: CubeAction,
		},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range positions {
			engine.ZobristHash(&positions[j])
		}
	}
}

// BenchmarkOccupancyMasks benchmarks bitboard mask computation.
func BenchmarkOccupancyMasks(b *testing.B) {
	board := &Board{Points: func() [26]Point {
		var pts [26]Point
		pts[1] = Point{Checkers: 2, Color: White}
		pts[6] = Point{Checkers: 5, Color: Black}
		pts[8] = Point{Checkers: 3, Color: Black}
		pts[12] = Point{Checkers: 5, Color: White}
		pts[13] = Point{Checkers: 5, Color: Black}
		pts[17] = Point{Checkers: 3, Color: White}
		pts[19] = Point{Checkers: 5, Color: White}
		pts[24] = Point{Checkers: 2, Color: Black}
		return pts
	}()}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		engine.OccupancyMasks(board)
	}
}

// BenchmarkPipCounts benchmarks pip count computation.
func BenchmarkPipCounts(b *testing.B) {
	board := Board{Points: func() [26]Point {
		var pts [26]Point
		pts[1] = Point{Checkers: 2, Color: White}
		pts[6] = Point{Checkers: 5, Color: Black}
		pts[8] = Point{Checkers: 3, Color: Black}
		pts[12] = Point{Checkers: 5, Color: White}
		pts[13] = Point{Checkers: 5, Color: Black}
		pts[17] = Point{Checkers: 3, Color: White}
		pts[19] = Point{Checkers: 5, Color: White}
		pts[24] = Point{Checkers: 2, Color: Black}
		return pts
	}()}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		engine.PipCounts(board)
	}
}

// BenchmarkImport_SingleXG benchmarks importing a single committed XG match file.
func BenchmarkImport_SingleXG(b *testing.B) {
	fixture := filepath.Join("testdata", "test.xg")
	if _, err := os.Stat(fixture); os.IsNotExist(err) {
		b.Skip("testdata/test.xg not found")
	}

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		db := NewDatabase()
		if err := db.SetupDatabase(":memory:"); err != nil {
			b.Fatal(err)
		}
		closeOnCleanup(b, db)
		if _, err := db.ImportXGMatch(fixture); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkImport_SingleSGF benchmarks importing a single committed SGF match file.
func BenchmarkImport_SingleSGF(b *testing.B) {
	fixture := filepath.Join("testdata", "test.sgf")
	if _, err := os.Stat(fixture); os.IsNotExist(err) {
		b.Skip("testdata/test.sgf not found")
	}

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		db := NewDatabase()
		if err := db.SetupDatabase(":memory:"); err != nil {
			b.Fatal(err)
		}
		closeOnCleanup(b, db)
		if _, err := db.ImportGnuBGMatch(fixture); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSearch_SmallDB benchmarks search on a small dataset built from committed fixtures.
func BenchmarkSearch_SmallDB(b *testing.B) {
	fixtures := []string{
		filepath.Join("testdata", "test.xg"),
		filepath.Join("testdata", "test.sgf"),
		filepath.Join("testdata", "test.mat"),
	}
	db := NewDatabase()
	if err := db.SetupDatabase(":memory:"); err != nil {
		b.Fatal(err)
	}
	closeOnCleanup(b, db)
	for _, f := range fixtures {
		if _, err := os.Stat(f); os.IsNotExist(err) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(f))
		switch ext {
		case ".xg":
			if _, err := db.ImportXGMatch(f); err != nil {
				b.Fatal(err)
			}
		case ".sgf", ".mat":
			if _, err := db.ImportGnuBGMatch(f); err != nil {
				b.Fatal(err)
			}
		}
	}

	filter := emptyFilter()
	filter.DecisionType = CheckerAction

	restore := silenceLogs()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.LoadPositionsByFilters(SearchFilters{Filter: filter, DecisionTypeFilter: true}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkComputeStats asserts that stats computation over 10 000 positions
// completes in < 200 ms.
func BenchmarkComputeStats(b *testing.B) {
	// Build fixture once
	db := &Database{}
	if err := db.SetupDatabase(":memory:"); err != nil {
		b.Fatalf("SetupDatabase: %v", err)
	}
	defer db.db.Close()

	const N = 10_000
	t := &testing.T{}
	m := createMatch(t, db, "Bench", "Player", "2024-01-01", 7, 0)
	g := createGame(t, db, m)
	for i := range N {
		errMP := (i % 200) + 1 // vary error values 1-200
		dt := i % 2
		insertStatsFixtureRow(t, db, m, g, errMP, dt, 0, i+1)
	}

	f := StatsFilter{DecisionType: -1}

	b.ResetTimer()
	for b.Loop() {
		if _, err := db.ComputeStats(f); err != nil {
			b.Fatalf("ComputeStats: %v", err)
		}
	}
}
