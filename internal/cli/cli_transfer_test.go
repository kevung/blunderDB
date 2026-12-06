package cli

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// seedTransferLibrary writes a library at path from an XG fixture.
func seedTransferLibrary(t *testing.T, path, fixture string) {
	t.Helper()
	ctx := context.Background()
	s, err := sqlite.Open(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := (ingest.XGImporter{S: s}).Import(ctx, "", ingest.Source{Format: ingest.FormatXG, Path: filepath.Join("testdata", fixture)}, nil); err != nil {
		t.Fatal(err)
	}
}

// libraryRows counts a library's positions and matches.
func libraryRows(t *testing.T, path string) [2]int {
	t.Helper()
	ctx := context.Background()
	s, err := sqlite.Open(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n [2]int
	for _, err := range s.Positions().List(ctx, "", storage.ListOpts{}) {
		if err != nil {
			t.Fatal(err)
		}
		n[0]++
	}
	for _, err := range s.Matches().List(ctx, "", storage.MatchListOpts{}) {
		if err != nil {
			t.Fatal(err)
		}
		n[1]++
	}
	return n
}

func runTransfer(t *testing.T, args ...string) ingest.TransferReport {
	t.Helper()
	cli := &CLI{db: NewDatabase()}
	defer cli.db.Close()
	var runErr error
	out := captureOut(t, cli, func() {
		runErr = cli.runTransfer(append(args, "--format", "json"))
	})
	if runErr != nil {
		t.Fatalf("transfer %v: %v", args, runErr)
	}
	var rep ingest.TransferReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("output %q: %v", out, err)
	}
	return rep
}

// transfer A → B then B → A leaves both libraries holding the union once; a
// second round adds nothing.
func TestCLI_TransferBothWays(t *testing.T) {
	dir := tempDir(t)
	a, b := filepath.Join(dir, "a.db"), filepath.Join(dir, "b.db")
	seedTransferLibrary(t, a, "match_with_comment.xg")
	seedTransferLibrary(t, b, "test.xg")
	before := libraryRows(t, a)

	rep := runTransfer(t, "--from", a, "--to", b)
	if rep.Exported.Positions != before[0] || rep.Exported.Matches != 1 {
		t.Errorf("A → B read %+v, want A's %d positions and its match", rep.Exported, before[0])
	}
	runTransfer(t, "--from", b, "--to", a)
	union := libraryRows(t, a)
	if got := libraryRows(t, b); got != union || union[1] != 2 {
		t.Fatalf("after A → B → A: A %v, B %v, want the same union with 2 matches", union, got)
	}
	again := runTransfer(t, "--from", a, "--to", b)
	if again.Imported.Matches != 0 || again.Imported.SkippedDuplicates != 2 {
		t.Errorf("a second round added matches: %+v", again.Imported)
	}
	if got := libraryRows(t, b); got != union {
		t.Errorf("a second round changed B: %v, was %v", got, union)
	}
}

// The source must exist and differ from the destination.
func TestCLI_TransferRefusals(t *testing.T) {
	dir := tempDir(t)
	a := filepath.Join(dir, "a.db")
	seedTransferLibrary(t, a, "match_with_comment.xg")
	for name, args := range map[string][]string{
		"missing source": {"--from", filepath.Join(dir, "none.db"), "--to", a},
		"same library":   {"--from", a, "--to", filepath.Join(dir, ".", "a.db")},
		"no destination": {"--from", a},
	} {
		cli := &CLI{db: NewDatabase()}
		var err error
		captureOut(t, cli, func() { err = cli.runTransfer(args) })
		cli.db.Close()
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func fileSum(t *testing.T, path string) [32]byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(b)
}

// A source at another schema is refused before it is opened for writing,
// and its bytes are left as they were: migrating an older one would be a
// write, and a newer one holds what this build would drop.
func TestCLI_TransferRefusesAnotherSchema(t *testing.T) {
	for version, want := range map[string]string{"2.15.0": "older", "9.0.0": "newer"} {
		dir := tempDir(t)
		src, dst := filepath.Join(dir, "club.db"), filepath.Join(dir, "mine.db")
		seedTransferLibrary(t, src, "match_with_comment.xg")
		raw, err := sql.Open("sqlite", sqlite.DSN(src))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := raw.Exec(`UPDATE metadata SET value = ? WHERE key = 'database_version'`, version); err != nil {
			t.Fatal(err)
		}
		raw.Close()
		before := fileSum(t, src)
		cli := &CLI{db: NewDatabase()}
		var runErr error
		captureOut(t, cli, func() { runErr = cli.runTransfer([]string{"--from", src, "--to", dst}) })
		cli.db.Close()
		if runErr == nil || !strings.Contains(runErr.Error(), want) {
			t.Errorf("source at %s: %v, want refused as %s", version, runErr, want)
		}
		if fileSum(t, src) != before {
			t.Errorf("source at %s: its bytes changed", version)
		}
	}
}

// The documented example copies the named collection and its positions,
// nothing else; an id the source lacks fails the command.
func TestCLI_TransferNamedCollection(t *testing.T) {
	dir := tempDir(t)
	src, dst := filepath.Join(dir, "club.db"), filepath.Join(dir, "mine.db")
	seedTransferLibrary(t, src, "match_with_comment.xg")
	ctx := context.Background()
	s, err := sqlite.Open(ctx, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for p, err := range s.Positions().List(ctx, "", storage.ListOpts{Limit: 3}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	col, err := s.Collections().Create(ctx, "", "picked", "")
	if err == nil {
		err = s.Collections().AddPositions(ctx, "", col, ids)
	}
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	family := []string{"--matches=false", "--tournaments=false", "--lessons=false", "--decks=false"}
	rep := runTransfer(t, append([]string{"--from", src, "--to", dst, "--collection-ids=" + strconv.FormatInt(col, 10)}, family...)...)
	if rep.Exported.Positions != len(ids) || rep.Exported.Collections != 1 {
		t.Errorf("read %+v, want the collection and its %d positions", rep.Exported, len(ids))
	}
	if got := libraryRows(t, dst); got != [2]int{len(ids), 0} {
		t.Errorf("destination holds %v, want %d positions and no match", got, len(ids))
	}

	cli := &CLI{db: NewDatabase()}
	var runErr error
	captureOut(t, cli, func() {
		runErr = cli.runTransfer([]string{"--from", src, "--to", dst, "--match-ids=999"})
	})
	cli.db.Close()
	if runErr == nil || !strings.Contains(runErr.Error(), "match 999") {
		t.Errorf("--match-ids=999: %v, want refused", runErr)
	}
}

// --provenance=false copies the analyses without their players and played
// moves, and no match; the source keeps them.
func TestCLI_TransferWithoutProvenance(t *testing.T) {
	dir := tempDir(t)
	src, dst := filepath.Join(dir, "club.db"), filepath.Join(dir, "student.db")
	seedTransferLibrary(t, src, "test.xg")
	ctx := context.Background()
	s, err := sqlite.Open(ctx, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for p, err := range s.Positions().List(ctx, "", storage.ListOpts{}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	loaded, err := s.Analyses().LoadMany(ctx, "", ids)
	if err == nil {
		for _, a := range loaded {
			a.Player1, a.Player2 = "Alice", "Bob"
		}
		err = s.Analyses().SaveMany(ctx, "", loaded)
	}
	s.Close()
	if err != nil {
		t.Fatal(err)
	}

	rep := runTransfer(t, "--from", src, "--to", dst, "--provenance=false")
	if rep.Exported.Matches != 0 || rep.Exported.Analyses == 0 {
		t.Errorf("read %+v, want analyses and no match", rep.Exported)
	}
	d, err := sqlite.Open(ctx, dst, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var got []int64
	for p, err := range d.Positions().List(ctx, "", storage.ListOpts{}) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, p.ID)
	}
	arrived, err := d.Analyses().LoadMany(ctx, "", got)
	if err != nil {
		t.Fatal(err)
	}
	for id, a := range arrived {
		if a.Player1 != "" || a.Player2 != "" || len(a.PlayedMoves) > 0 || len(a.PlayedCubeActions) > 0 {
			t.Fatalf("position %d arrived with players %q/%q, played %v %v", id, a.Player1, a.Player2, a.PlayedMoves, a.PlayedCubeActions)
		}
	}
	if len(arrived) == 0 || libraryRows(t, dst)[1] != 0 {
		t.Errorf("destination holds %d analyses and %v rows, want analyses and no match", len(arrived), libraryRows(t, dst))
	}
}

// A match is the provenance: exporting matches without it is refused, never
// answered by an export that carries the names anyway.
func TestCLI_ExportMatchesRefusesWithoutProvenance(t *testing.T) {
	dir := tempDir(t)
	src := filepath.Join(dir, "club.db")
	seedTransferLibrary(t, src, "test.xg")
	for _, kind := range []string{"matches", "mat"} {
		out := filepath.Join(dir, "out-"+kind)
		cli := &CLI{db: NewDatabase()}
		err := cli.Run([]string{"export", "--db", src, "--type", kind, "--file", out, "--provenance=false"})
		cli.db.Close()
		if err == nil || !strings.Contains(err.Error(), "a match is the provenance") {
			t.Errorf("export --type %s --provenance=false: %v; want the refusal", kind, err)
		}
		if _, statErr := os.Stat(out); statErr == nil {
			t.Errorf("export --type %s --provenance=false wrote %s", kind, out)
		}
	}
}

// Without provenance the comments, free text that may name the match, leave
// only when --comments is written.
func TestSelection_CommentsWithoutProvenance(t *testing.T) {
	for args, want := range map[string]bool{
		"":                              true,
		"--provenance=false":            false,
		"--provenance=false --comments": true,
		"--comments=false":              false,
	} {
		fs := flag.NewFlagSet("export", flag.ContinueOnError)
		sel := selectionFlags(fs, "the test")
		if err := fs.Parse(strings.Fields(args)); err != nil {
			t.Fatal(err)
		}
		opts, err := sel.options()
		if err != nil || opts.IncludeComments != want {
			t.Errorf("%q: includeComments %v (%v); want %v", args, opts.IncludeComments, err, want)
		}
	}
}

// A list scope (--position-ids, --search) copies those positions only, with no
// match nobody named; the rest of the source stays behind.
func TestCLI_TransferListScope(t *testing.T) {
	dir := tempDir(t)
	src := filepath.Join(dir, "src.db")
	seedTransferLibrary(t, src, "match_with_comment.xg")
	all := libraryRows(t, src)[0]
	if all < 3 {
		t.Fatalf("fixture holds %d positions, need at least 3", all)
	}

	byIDs := filepath.Join(dir, "ids.db")
	rep := runTransfer(t, "--from", src, "--to", byIDs, "--position-ids", "1,2")
	if rep.Exported.Positions != 2 {
		t.Errorf("--position-ids=1,2 read %d positions, want 2", rep.Exported.Positions)
	}
	if got := libraryRows(t, byIDs)[0]; got != 2 {
		t.Errorf("destination holds %d positions, want 2", got)
	}

	bySearch := filepath.Join(dir, "search.db")
	rep = runTransfer(t, "--from", src, "--to", bySearch, "--search", "nc")
	if rep.Exported.Positions == 0 || rep.Exported.Positions >= all {
		t.Errorf("--search nc read %d of %d positions, want a strict part", rep.Exported.Positions, all)
	}

	for name, args := range map[string][]string{
		"both scopes":       {"--position-ids", "1", "--search", "cube"},
		"stale id":          {"--position-ids", "999999"},
		"unknown token":     {"--search", "zzqqxx"},
		"search finds none": {"--search", "p>99999"},
	} {
		cli := &CLI{db: NewDatabase()}
		var err error
		captureOut(t, cli, func() {
			err = cli.runTransfer(append([]string{"--from", src, "--to", filepath.Join(dir, "x.db")}, args...))
		})
		cli.db.Close()
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// export --type database takes the same list scope as transfer, and refuses an
// id the library does not hold.
func TestCLI_ExportListScope(t *testing.T) {
	dir := tempDir(t)
	src := filepath.Join(dir, "src.db")
	seedTransferLibrary(t, src, "match_with_comment.xg")
	all := libraryRows(t, src)[0]
	export := func(out string, args ...string) error {
		cli := &CLI{db: NewDatabase()}
		defer cli.db.Close()
		var err error
		captureOut(t, cli, func() {
			err = cli.runExport(append([]string{"--db", src, "--type", "database", "--file", out}, args...))
		})
		return err
	}
	byIDs := filepath.Join(dir, "ids.db")
	if err := export(byIDs, "--position-ids", "1,2"); err != nil {
		t.Fatal(err)
	}
	if got := libraryRows(t, byIDs); got[0] != 2 || got[1] != 0 {
		t.Errorf("--position-ids=1,2 exported %v, want 2 positions and no match", got)
	}
	bySearch := filepath.Join(dir, "search.db")
	if err := export(bySearch, "--search", "nc"); err != nil {
		t.Fatal(err)
	}
	if got := libraryRows(t, bySearch)[0]; got == 0 || got >= all {
		t.Errorf("--search nc exported %d of %d positions, want a strict part", got, all)
	}
	for name, args := range map[string][]string{
		"stale id":    {"--position-ids", "999999"},
		"both scopes": {"--position-ids", "1", "--search", "nc"},
	} {
		if err := export(filepath.Join(dir, "x.db"), args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The desktop's family chooser and the transfer command leave a family
// behind the same way: --<key>=false reads as WithoutFamilies of that key.
// The other way round, every switch of the command is a family, but those
// listed here: provenance is a filter on what every family carries, not a
// family of rows.
func TestTransferFamilies_AreTheTransferFlags(t *testing.T) {
	notFamilies := map[string]bool{"provenance": true}
	families := map[string]bool{}
	for _, f := range database.TransferFamilies() {
		families[f.Key] = true
		fs := flag.NewFlagSet("transfer", flag.ContinueOnError)
		sel := selectionFlags(fs, "the transfer")
		if err := fs.Parse([]string{"--" + f.Key + "=false"}); err != nil {
			t.Fatalf("family %q: %v", f.Key, err)
		}
		got, err := sel.options()
		if err != nil {
			t.Fatal(err)
		}
		want, err := database.WithoutFamilies(database.WholeLibraryTransfer(), []string{f.Key})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("--%s=false reads\n %+v\nthe chooser\n %+v", f.Key, got, want)
		}
	}
	fs := flag.NewFlagSet("transfer", flag.ContinueOnError)
	selectionFlags(fs, "the transfer")
	fs.VisitAll(func(fl *flag.Flag) {
		if b, ok := fl.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() && !families[fl.Name] && !notFamilies[fl.Name] {
			t.Errorf("switch --%s is no transfer family", fl.Name)
		}
	})
}

// transfer carries the saved filters only with --filters; one whose command
// names rows by their id stays in the source, counted.
func TestCLI_TransferFilters(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.db")
	seedTransferLibrary(t, src, "test.xg")
	ctx := context.Background()
	s, err := sqlite.Open(ctx, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, command := range map[string]string{"Primes": "s p>4", "Liked": "like3"} {
		if _, err := s.Filters().Save(ctx, "", name, command); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	filtersOf := func(path string) []string {
		d, err := sqlite.Open(ctx, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		var names []string
		for f, err := range d.Filters().List(ctx, "") {
			if err != nil {
				t.Fatal(err)
			}
			names = append(names, f.Name)
		}
		return names
	}

	without := filepath.Join(dir, "without.db")
	if rep := runTransfer(t, "--from", src, "--to", without); rep.Imported.Filters != 0 || len(filtersOf(without)) != 0 {
		t.Errorf("filters carried without --filters: %d, %v", rep.Imported.Filters, filtersOf(without))
	}
	with := filepath.Join(dir, "with.db")
	rep := runTransfer(t, "--from", src, "--to", with, "--filters")
	if rep.Imported.Filters != 1 || rep.Imported.FiltersLeftInFile != 1 {
		t.Errorf("filters %d added, %d left; want 1 and 1", rep.Imported.Filters, rep.Imported.FiltersLeftInFile)
	}
	if got := filtersOf(with); len(got) != 1 || got[0] != "Primes" {
		t.Errorf("filters %v, want [Primes]", got)
	}
}
