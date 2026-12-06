package database

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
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

// seedMarks gives a library what rides on its positions besides analyses and
// comments: a provenance flag, a drawing and an Anki review. A match equity
// table travels only under a gammonNet verdict, which an XG match does not
// hold: the contract's MatchEquityTable/TravelsWithExport covers it, through
// the export and the native import a merge chains.
func seedMarks(t *testing.T, d *Database) {
	t.Helper()
	var own, card int64
	if err := d.db.QueryRow(`SELECT MAX(id) FROM position`).Scan(&own); err != nil {
		t.Fatal(err)
	}
	if err := d.SetPositionIndividuallyImported(own, true); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO position_drawing (position_id, rank, kind, from_point, to_point, color) VALUES (?, 0, 'arrow', 13, 8, 'red')`,
	} {
		if _, err := d.db.Exec(q, own); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.db.QueryRow(`SELECT MIN(id) FROM anki_card`).Scan(&card); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ReviewAnkiCard(card, 3); err != nil {
		t.Fatal(err)
	}
}

// seedHeld gives a destination what a merged file will partly bring again:
// the same match, a few of its positions short of their analysis, one
// position of its own with a comment, and a filter.
func seedHeld(t *testing.T, d *Database) {
	t.Helper()
	if _, err := d.ImportXGMatch(filepath.Join("testdata", "test.xg")); err != nil {
		t.Fatalf("ImportXGMatch: %v", err)
	}
	// Positions held without their analysis: the file's completes them.
	if _, err := d.db.Exec(`DELETE FROM analysis WHERE position_id IN (SELECT position_id FROM analysis ORDER BY position_id LIMIT 3)`); err != nil {
		t.Fatal(err)
	}
	mine := InitializePosition()
	mine.Board.Points[7].Checkers = 2
	id, err := d.SavePosition(&mine)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddComment(id, "mine"); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveFilter("Primes", "s p>5"); err != nil {
		t.Fatal(err)
	}
}

// markRows reads what rides on the positions, by the position's state.
func markRows(t *testing.T, d *Database) map[string][]string {
	t.Helper()
	queries := map[string]string{
		"flags":    `SELECT state FROM position WHERE individually_imported = 1`,
		"drawings": `SELECT p.state || '|' || d.rank || d.kind || d.from_point || '-' || d.to_point || d.color FROM position_drawing d JOIN position p ON p.id = d.position_id`,
		"cards":    `SELECT k.name || '|' || c.kind || '|' || COALESCE(p.state, c.key) FROM anki_card c JOIN anki_deck k ON k.id = c.deck_id LEFT JOIN position p ON p.id = c.position_id`,
		"reviews":  `SELECT CAST(COUNT(*) AS TEXT) FROM anki_review_log`,
		"metadata": `SELECT key || '=' || value FROM metadata`,
	}
	out := map[string][]string{}
	for family, q := range queries {
		out[family] = queryStrings(t, d, family, q)
		slices.Sort(out[family])
	}
	return out
}

// The merge of a file by TransferTo, under its default families, into a
// library that already holds part of it writes, family by family, exactly
// the rows the former merge (CommitImportDatabase) wrote: none lost, none
// doubled. It adds what the former merge left — the file's filters and
// drawings — and records nothing of the file in the destination's metadata.
func TestMergeFile_CarriesWhatTheFormerMergeCarried(t *testing.T) {
	src, srcPath := openTemp(t, "source.db")
	seedRichLibrary(t, src)
	seedMarks(t, src)
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}

	former, _ := openTemp(t, "former.db")
	seedHeld(t, former)
	merged, _ := openTemp(t, "merged.db")
	seedHeld(t, merged)
	heldMeta := markRows(t, merged)["metadata"]
	if _, err := former.CommitImportDatabase(srcPath); err != nil {
		t.Fatalf("CommitImportDatabase: %v", err)
	}
	rep, err := merged.MergeFile(context.Background(), srcPath, "", WholeFileMerge())
	if err != nil {
		t.Fatalf("MergeFile: %v", err)
	}

	old, now := libraryRows(t, former), libraryRows(t, merged)
	maps.Copy(old, markRows(t, former))
	maps.Copy(now, markRows(t, merged))
	for family, rows := range old {
		if family == "filters" || family == "metadata" || family == "drawings" {
			continue
		}
		if len(rows) == 0 {
			t.Errorf("%s: the libraries hold none, the test proves nothing of it", family)
		}
		if !slices.Equal(rows, now[family]) {
			t.Errorf("%s: the former merge left\n  %q\nthe merge by transfer\n  %q", family, rows, now[family])
		}
	}
	if want := []string{"Primes|s p>5"}; !slices.Equal(now["filters"], want) {
		t.Errorf("filters %q, want the namesake held kept as it was: %q", now["filters"], want)
	}
	if len(now["drawings"]) != 1 {
		t.Errorf("drawings %q, want the file's one", now["drawings"])
	}
	if !slices.Equal(now["metadata"], heldMeta) {
		t.Errorf("the merge wrote metadata:\n  before %q\n  after  %q", heldMeta, now["metadata"])
	}
	im := rep.Imported
	if im.Matches != 0 || im.SkippedDuplicates != 1 {
		t.Errorf("matches %d new, %d held; want 0 and 1", im.Matches, im.SkippedDuplicates)
	}
	if got := len(im.CreatedPositions) + im.MergedPositions + im.UnchangedPositions; got != rep.Exported.Positions {
		t.Errorf("added %d + merged %d + unchanged %d != %d positions read", len(im.CreatedPositions), im.MergedPositions, im.UnchangedPositions, rep.Exported.Positions)
	}
	if len(im.CreatedPositions) != 1 {
		t.Errorf("%d positions created, want the one the destination lacked", len(im.CreatedPositions))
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
	if _, err := dst.MergeFile(context.Background(), srcPath, "", opts); err != nil {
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
	if _, err := dst.MergeFile(context.Background(), dstPath, "", opts); err == nil {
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
