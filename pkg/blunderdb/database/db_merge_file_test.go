package database

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// seedRichLibrary fills a library with one row of every family a merge
// carries: a match with its positions and analyses inside a tournament,
// comments, a collection, a lesson, an Anki deck and a saved filter.
func seedRichLibrary(t *testing.T, d *Database) {
	t.Helper()
	matchID, err := d.ImportXGMatch(filepath.Join("testdata", "test.xg"))
	if err != nil {
		t.Fatalf("ImportXGMatch: %v", err)
	}
	tid, err := d.CreateTournament("Open", "2026-01-01", "Paris")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddMatchToTournament(tid, matchID); err != nil {
		t.Fatal(err)
	}
	ids := getPositionIDs(t, d, 4)
	extra := InitializePosition()
	extra.Board.Points[5].Checkers = 3
	own, err := d.SavePosition(&extra)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{ids[0], own} {
		if err := d.AddComment(id, fmt.Sprintf("note %d", id)); err != nil {
			t.Fatal(err)
		}
	}
	cid, err := d.CreateCollection("Openings", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddPositionsToCollection(cid, []int64{ids[1], own}); err != nil {
		t.Fatal(err)
	}
	lid, err := d.CreateLesson("Bearing off", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddLessonStep(lid, "Step", "text", cid, 0); err != nil {
		t.Fatal(err)
	}
	deck, err := d.CreateAnkiDeck("Deck", "", "collection", cid, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.SyncAnkiDeck(deck); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveFilter("Primes", "s p>4"); err != nil {
		t.Fatal(err)
	}
}

// libraryRows reads, family by family, what a library holds, each row by what
// identifies it across libraries rather than by its id.
func libraryRows(t *testing.T, d *Database) map[string][]string {
	t.Helper()
	queries := map[string]string{
		"positions":   `SELECT state FROM position`,
		"analyses":    `SELECT p.state FROM analysis a JOIN position p ON p.id = a.position_id`,
		"comments":    `SELECT p.state || '|' || c.text FROM comment c JOIN position p ON p.id = c.position_id`,
		"matches":     `SELECT canonical_hash FROM match`,
		"moves":       `SELECT m.canonical_hash || '|' || COUNT(*) FROM move JOIN game g ON g.id = move.game_id JOIN match m ON m.id = g.match_id GROUP BY m.id`,
		"tournaments": `SELECT t.name || '|' || COALESCE(m.canonical_hash, '') FROM tournament t LEFT JOIN match m ON m.tournament_id = t.id`,
		"collections": `SELECT c.name || '|' || p.state FROM collection c JOIN collection_position cp ON cp.collection_id = c.id JOIN position p ON p.id = cp.position_id`,
		"lessons":     `SELECT l.name || '|' || s.title || '|' || c.name FROM lesson l JOIN lesson_step s ON s.lesson_id = l.id LEFT JOIN collection c ON c.id = s.collection_id`,
		"decks":       `SELECT name FROM anki_deck`,
		"filters":     `SELECT name || '|' || command FROM filter_library`,
	}
	out := map[string][]string{}
	for family, q := range queries {
		out[family] = queryStrings(t, d, family, q)
		slices.Sort(out[family])
	}
	return out
}

func queryStrings(t *testing.T, d *Database, family, q string) []string {
	t.Helper()
	rows, err := d.db.Query(q)
	if err != nil {
		t.Fatalf("%s: %v", family, err)
	}
	defer rows.Close()
	var vs []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		vs = append(vs, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: %v", family, err)
	}
	return vs
}

// The merge of a file by TransferTo, under its default families, loses no row
// the former merge (CommitImportDatabase) wrote, family by family.
func TestMergeFile_CarriesWhatTheFormerMergeCarried(t *testing.T) {
	src, srcPath := openTemp(t, "source.db")
	seedRichLibrary(t, src)
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}

	former, _ := openTemp(t, "former.db")
	if _, err := former.CommitImportDatabase(srcPath); err != nil {
		t.Fatalf("CommitImportDatabase: %v", err)
	}
	merged, _ := openTemp(t, "merged.db")
	if _, err := merged.MergeFile(context.Background(), srcPath, WholeFileMerge()); err != nil {
		t.Fatalf("MergeFile: %v", err)
	}

	old, now := libraryRows(t, former), libraryRows(t, merged)
	for family, rows := range old {
		if len(rows) == 0 && family != "filters" {
			t.Errorf("%s: the seed holds none, the test proves nothing of it", family)
		}
		for _, r := range rows {
			if !slices.Contains(now[family], r) {
				t.Errorf("%s: the former merge wrote %q, the merge by transfer did not", family, r)
			}
		}
	}
	if len(now["filters"]) == 0 {
		t.Error("filters: the merge's default families leave the saved filter behind")
	}
}

// A family left behind stays in the file, and the file itself is never
// written: its rows are read from a snapshot.
func TestMergeFile_LeavesFamiliesBehindAndTheFileUntouched(t *testing.T) {
	src, srcPath := openTemp(t, "source.db")
	seedRichLibrary(t, src)
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	before := fileDigest(t, srcPath)

	dst, dstPath := openTemp(t, "dst.db")
	opts, err := WithoutFamilies(WholeFileMerge(), []string{"filters", "lessons", "decks"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dst.MergeFile(context.Background(), srcPath, opts); err != nil {
		t.Fatalf("MergeFile: %v", err)
	}
	got := libraryRows(t, dst)
	for _, family := range []string{"filters", "lessons", "decks"} {
		if len(got[family]) != 0 {
			t.Errorf("%s left behind, yet merged: %v", family, got[family])
		}
	}
	if len(got["matches"]) == 0 || len(got["collections"]) == 0 {
		t.Errorf("families kept did not arrive: %v", got)
	}
	if fileDigest(t, srcPath) != before {
		t.Error("the merged file was written")
	}
	if _, err := dst.MergeFile(context.Background(), dstPath, opts); err == nil {
		t.Error("merging the open library into itself was accepted")
	}
}

func fileDigest(t *testing.T, path string) [32]byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(b)
}
