package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
)

// runExport handles the export command
func (cli *CLI) runExport(args []string) error {
	exportCmd := flag.NewFlagSet("export", flag.ContinueOnError)

	// Define flags
	dbPath := exportCmd.String("db", "", "Path to the database file (required)")
	exportType := exportCmd.String("type", "", "Export type: database, positions, matches, mat (required)")
	outputFile := exportCmd.String("file", "", "Path to the output file (required)")
	outputDir := exportCmd.String("dir", "", "Output directory for .mat batch export (type=mat, multiple matches)")
	sel := selectionFlags(exportCmd, "database export")
	sel.ankiHistory = exportCmd.Bool("anki-history", true, "Carry the review history of the exported Anki decks (default: true)")
	watermark := exportCmd.String("watermark", "", "Mark the exported file with where it comes from, e.g. \"Cours de Jean Dupont - 12 mars 2026\"")
	watermarkNote := exportCmd.String("watermark-note", "", "Free text attached to the watermark (terms of use, contact)")
	password := exportCmd.String("password", "", "Protect the exported file with a password (produces a .dbx container)")
	incremental := exportCmd.Bool("incremental", false, "Database export: only what entered the library since the last incremental export to the same folder (or --sync-cursor); --file may then be a folder, where a dated file name is chosen, and a file that already exists is refused: it may hold a delta not merged yet")
	syncCursor := exportCmd.String("sync-cursor", "", "With --incremental: name of the cursor to read and advance (default: the destination folder)")
	format := exportCmd.String("format", "text", "Output format: text or json")
	planCounts := exportCmd.Bool("plan", false, "Print what a database or matches export would write, family by family, without writing a file")
	planIDs := exportCmd.String("plan-ids", "", "Print one page of the source ids behind a --plan count, for a family: positions, comments, matches, tournaments, directions, rencontres, collections, lessons, ankiDecks, transcriptions, filters")
	planOffset := exportCmd.Int("offset", 0, "With --plan-ids: index of the first id of the page")
	planLimit := exportCmd.Int("limit", 0, "With --plan-ids: ids per page (at most 1000, the default)")

	exportCmd.Usage = func() {
		fmt.Fprintln(cli.stdout(), "Usage: blunderdb export [options]")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Export data from the database.")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Options:")
		exportCmd.PrintDefaults()
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Export Types:")
		fmt.Fprintln(cli.stdout(), "  database   Export the whole library, as the server's export does: positions, matches,")
		fmt.Fprintln(cli.stdout(), "             tournaments, collections, lessons, Anki decks, transcriptions, aliases, filters.")
		fmt.Fprintln(cli.stdout(), "             Each family can be left out (--matches=false) or narrowed (--match-ids=1,2).")
		fmt.Fprintln(cli.stdout(), "  positions  Export positions to text file (JSON format)")
		fmt.Fprintln(cli.stdout(), "  matches    Export only matches to a new database")
		fmt.Fprintln(cli.stdout(), "  mat        Export match(es) as Jellyfish/gnubg .mat transcript(s)")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Examples:")
		fmt.Fprintln(cli.stdout(), "  # Export entire database with all matches")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export database without matches")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --matches=false")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export without analysis or played moves")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --analysis=false")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export with analysis but without played moves")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --played-moves=false")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export with specific collections only")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --collection-ids=1,2,3")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export without collections or Anki decks")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --collections=false --decks=false")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export with specific lessons, or without any")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --lesson-ids=2")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --lessons=false")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export with specific tournaments")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --tournament-ids=1,2")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export some positions, or those a search finds, with their analyses")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --position-ids=4,9,12")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file export.db --search \"nc\"")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Mark the exported file with its origin, and protect it with a password")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --file cours.db \\")
		fmt.Fprintln(cli.stdout(), "      --watermark \"Cours de Jean Dupont - 12 mars 2026\" --password secret")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Send another machine what entered the library since the last sync to this folder")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --incremental --file ~/Sync/blunderdb/")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Count what an export would carry, without writing it")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type database --tournament-ids=1 --plan")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export positions to text file")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type positions --file positions.txt")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export only matches to a new database")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type matches --file matches.db")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export one match as a .mat transcript")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type mat --match-ids 5 --file game.mat")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "  # Export several (or all) matches as .mat files into a directory")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type mat --match-ids 5,9,12 --dir out/")
		fmt.Fprintln(cli.stdout(), "  blunderdb export --db database.db --type mat --dir out/")
	}

	if err := exportCmd.Parse(args); err != nil {
		return err
	}

	// Validate required flags
	if *dbPath == "" {
		exportCmd.Usage()
		return fmt.Errorf("missing required flag: --db")
	}

	if *exportType == "" {
		exportCmd.Usage()
		return fmt.Errorf("missing required flag: --type")
	}

	formatLower := strings.ToLower(*format)
	if formatLower != "text" && formatLower != "json" {
		return fmt.Errorf("unknown format: %s (must be 'text' or 'json')", *format)
	}
	text := formatLower != "json"

	plan := exportPlanRequest{counts: *planCounts || *planIDs != "", family: *planIDs, offset: *planOffset, limit: *planLimit}
	if plan.counts && !planType(*exportType) {
		return fmt.Errorf("--plan and --plan-ids count a database export: use them with --type database or matches, not %q", *exportType)
	}

	// The .mat export accepts either --file (single match) or --dir (batch);
	// every other type writes one output file and requires --file.
	if strings.ToLower(*exportType) == "mat" {
		if *outputFile == "" && *outputDir == "" {
			exportCmd.Usage()
			return fmt.Errorf("type mat requires --file (single match) or --dir (multiple matches)")
		}
	} else if *outputFile == "" && !plan.counts {
		exportCmd.Usage()
		return fmt.Errorf("missing required flag: --file")
	}

	opts, err := sel.options()
	if err != nil {
		return err
	}
	matchIDs := opts.MatchIDs
	if t := strings.ToLower(*exportType); (len(opts.PositionIDs) > 0 || opts.Search != "") && t != "database" {
		return fmt.Errorf("--position-ids and --search scope a database export: use --type database, not %q", t)
	}
	if (len(opts.PositionIDs) > 0 || opts.Search != "") && *incremental {
		return fmt.Errorf("--incremental sends what entered the library: it does not combine with --position-ids or --search")
	}
	if t := strings.ToLower(*exportType); opts.OmitProvenance && (t == "matches" || t == "mat") {
		return fmt.Errorf("--provenance=false cannot export --type %s: a match is the provenance; export --type database to send positions without it", t)
	}

	// Initialize database
	if err := cli.initDatabase(*dbPath); err != nil {
		return err
	}

	// Perform export based on type
	marking := exportMarking{watermark: *watermark, note: *watermarkNote, password: *password}

	switch strings.ToLower(*exportType) {
	case "database":
		opts.ExportPath = *outputFile
		if !sel.given("filters") {
			// A database export is a backup or a hand-over: the filter library goes
			// with it, but for a list scope, a pick that takes it only when asked.
			opts.IncludeFilterLibrary = len(opts.PositionIDs) == 0 && opts.Search == ""
		}
		opts.Incremental = *incremental
		opts.SyncCursor = *syncCursor
		if plan.counts {
			return cli.printExportPlan(opts, plan, text)
		}
		return cli.exportDatabaseWithOptions(opts, marking, text)
	case "positions":
		return cli.exportPositions(*outputFile, text)
	case "matches":
		return cli.exportMatchesOnly(*outputFile, matchIDs, opts.IncludeTranscriptions, opts.IncludeAliases, marking, text, plan)
	case "mat":
		return cli.exportMatchesMAT(matchIDs, *outputFile, *outputDir, text)
	default:
		return fmt.Errorf("unknown export type: %s (must be 'database', 'positions', 'matches', or 'mat')", *exportType)
	}
}

// exportMatchesMAT writes one or more matches as Jellyfish/gnubg .mat
// transcripts. A .mat file holds exactly one match, so --file exports a single
// match to that path, while --dir writes one auto-named file per match (all
// matches when matchIDs is empty). Auto-names come from the same helper the GUI
// dialog uses; on a name collision within the batch the match id is appended.
func (cli *CLI) exportMatchesMAT(matchIDs []int64, outputFile, outputDir string, text bool) error {
	ids := matchIDs
	if len(ids) == 0 {
		matches, err := cli.db.GetAllMatches()
		if err != nil {
			return fmt.Errorf("failed to load matches: %w", err)
		}
		for _, m := range matches {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return fmt.Errorf("no matches found in database")
	}

	// Single match to an explicit file.
	if outputFile != "" {
		if len(ids) != 1 {
			return fmt.Errorf("--file exports exactly one match; use --dir for %d matches", len(ids))
		}
		path := ensureMatExt(outputFile)
		if err := cli.db.ExportMatchMAT(ids[0], path); err != nil {
			return fmt.Errorf("failed to export match %d: %w", ids[0], err)
		}
		if !text {
			return cli.printJSON(struct {
				Files []string `json:"files"`
			}{Files: []string{path}})
		}
		fmt.Fprintf(cli.stdout(), "Successfully exported match %d to %s\n", ids[0], path)
		return nil
	}

	// Batch into a directory, one auto-named .mat per match.
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}
	used := make(map[string]bool)
	var files []string
	for _, id := range ids {
		name, err := cli.db.SuggestMatFilename(id)
		if err != nil {
			return fmt.Errorf("failed to build filename for match %d: %w", id, err)
		}
		path := filepath.Join(outputDir, name)
		if used[name] || fileExists(path) {
			name = matSuffixID(name, id)
			path = filepath.Join(outputDir, name)
		}
		used[name] = true
		if err := cli.db.ExportMatchMAT(id, path); err != nil {
			return fmt.Errorf("failed to export match %d: %w", id, err)
		}
		files = append(files, path)
		if text {
			fmt.Fprintf(cli.stdout(), "Exported match %d -> %s\n", id, path)
		}
	}
	if !text {
		return cli.printJSON(struct {
			Files []string `json:"files"`
		}{Files: files})
	}
	fmt.Fprintf(cli.stdout(), "Successfully exported %d match(es) to %s\n", len(ids), outputDir)
	return nil
}

// ensureMatExt appends .mat unless the path already ends in it.
func ensureMatExt(path string) string {
	if !strings.HasSuffix(strings.ToLower(path), ".mat") {
		return path + ".mat"
	}
	return path
}

// matSuffixID inserts "_m<id>" before the .mat extension to disambiguate a
// filename collision in a batch export.
func matSuffixID(name string, id int64) string {
	ext := filepath.Ext(name)
	return fmt.Sprintf("%s_m%d%s", strings.TrimSuffix(name, ext), id, ext)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// exportMarking bundles the two optional mechanisms an export can carry: a signed statement
// of where the file comes from, and a password around it. Both are the producer's choice and
// neither makes the recipient's side write anything.
type exportMarking struct {
	watermark string
	note      string
	password  string
}

// exportDatabaseWithOptions writes opts' export, stamped with this database's version and
// the producer's marking.
func (cli *CLI) exportDatabaseWithOptions(opts ExportOptions, marking exportMarking, text bool) error {
	outputFile := opts.ExportPath
	if text {
		fmt.Fprintf(cli.stdout(), "Exporting database to: %s\n", outputFile)
	}

	opts.Metadata = make(map[string]string)
	if version, err := cli.db.GetDatabaseVersion(); err == nil {
		opts.Metadata["database_version"] = version
	}
	opts.Watermark, opts.WatermarkNote, opts.Password = marking.watermark, marking.note, marking.password

	var report ingest.ExportReport
	// Ctrl-C cancels a large export in flight instead of waiting it out.
	err := withInterruptibleContext(func() {
		if text {
			fmt.Fprintln(cli.stdout(), "\nCancelling...")
		}
	}, func(ctx context.Context) error {
		var err error
		ctx, end := withTerminalProgress(ctx, "export")
		defer end()
		report, err = cli.db.ExportDatabaseCtx(ctx, opts)
		return err
	})
	if err != nil && errors.Is(err, context.Canceled) {
		return fmt.Errorf("export cancelled")
	}
	if err != nil {
		return fmt.Errorf("failed to export database: %w", err)
	}
	// A password wraps the file into a .dbx next to the path asked for.
	if report.Path != "" {
		outputFile = report.Path
	}

	// Get file size
	var size int64
	if info, err := os.Stat(outputFile); err == nil {
		size = info.Size()
	}

	if !text {
		return cli.printJSON(struct {
			File   string              `json:"file"`
			Bytes  int64               `json:"bytes"`
			Report ingest.ExportReport `json:"report"`
		}{File: outputFile, Bytes: size, Report: report})
	}
	if size > 0 {
		fmt.Fprintf(cli.stdout(), "Successfully exported database (%d bytes)\n", size)
	} else {
		fmt.Fprintln(cli.stdout(), "Successfully exported database")
	}
	cli.printExportReport(report)

	return nil
}

// exportPlanRequest is what --plan and --plan-ids ask: the counts, or one page of a family's ids.
type exportPlanRequest struct {
	counts        bool
	family        string
	offset, limit int
}

// planType reports whether an export type writes a database, the only kind --plan counts.
func planType(exportType string) bool {
	t := strings.ToLower(exportType)
	return t == "database" || t == "matches"
}

// printExportPlan prints what opts' export would write, family by family, without writing it.
func (cli *CLI) printExportPlan(opts ExportOptions, req exportPlanRequest, text bool) error {
	if req.family != "" {
		page, err := cli.db.PlanExportIDs(opts, req.family, req.offset, req.limit)
		if err != nil {
			return fmt.Errorf("failed to plan the export: %w", err)
		}
		if !text {
			return cli.printJSON(page)
		}
		fmt.Fprintf(cli.stdout(), "%s %d-%d of %d:", page.Family, page.Offset+1, page.Offset+len(page.IDs), page.Total)
		for _, id := range page.IDs {
			fmt.Fprintf(cli.stdout(), " %d", id)
		}
		fmt.Fprintln(cli.stdout())
		return nil
	}
	plan, err := cli.db.PlanExport(opts)
	if err != nil {
		return fmt.Errorf("failed to plan the export: %w", err)
	}
	if !text {
		return cli.printJSON(plan)
	}
	fmt.Fprintln(cli.stdout(), "The export would write:")
	for _, f := range []struct {
		name string
		n    int
	}{
		{"positions", plan.Positions}, {"comments", plan.Comments},
		{"matches", plan.Matches}, {"tournaments", plan.Tournaments},
		{"directions", plan.Directions}, {"slots", plan.Slots}, {"rencontres", plan.Rencontres},
		{"collections", plan.Collections}, {"lessons", plan.Lessons},
		{"Anki decks", plan.AnkiDecks}, {"transcriptions", plan.Transcriptions},
		{"aliases", plan.Aliases}, {"filters", plan.Filters},
	} {
		fmt.Fprintf(cli.stdout(), "  %-15s %d\n", f.name, f.n)
	}
	for _, c := range plan.FrozenCollections {
		fmt.Fprintf(cli.stdout(), "Living collection %d (%s) leaves frozen: its query names rows the file will not hold\n", c.ID, c.Name)
	}
	for _, d := range plan.DegradedAnkiDecks {
		fmt.Fprintf(cli.stdout(), "Search deck %d (%s) leaves with part of its source dropped: it names rows the file will not hold\n", d.ID, d.Name)
	}
	return nil
}

// printExportReport prints the counts of a finished export.
func (cli *CLI) printExportReport(r ingest.ExportReport) {
	fmt.Fprintf(cli.stdout(), "  positions %d, analyses %d, comments %d, matches %d, tournaments %d, collections %d,\n",
		r.Positions, r.Analyses, r.Comments, r.Matches, r.Tournaments, r.Collections)
	fmt.Fprintf(cli.stdout(), "  lessons %d, Anki decks %d, transcriptions %d, aliases %d, filters %d\n",
		r.Lessons, r.AnkiDecks, r.Transcriptions, r.Aliases, r.Filters)
	if r.Directions > 0 || r.Rencontres > 0 {
		fmt.Fprintf(cli.stdout(), "  directions %d, slots %d, rencontres %d\n", r.Directions, r.Slots, r.Rencontres)
	}
	if r.SignedComments > 0 {
		fmt.Fprintf(cli.stdout(), "  %d comment(s) of yours signed with your issuer identity\n", r.SignedComments)
	}
	if r.UnsignedOwnComments > 0 {
		fmt.Fprintf(cli.stdout(), "  %d comment(s) of yours left unsigned: only a watermarked export (--watermark) signs them\n", r.UnsignedOwnComments)
	}
	if r.DegradedAnkiDecks > 0 {
		fmt.Fprintf(cli.stdout(), "  %d search deck(s) left with part of their source dropped (see the log)\n", r.DegradedAnkiDecks)
	}
	if r.Skipped > 0 {
		fmt.Fprintf(cli.stdout(), "  %d row(s) skipped (see the log)\n", r.Skipped)
	}
	if r.SyncHeld {
		fmt.Fprintln(cli.stdout(), "  the sync cursor did not advance: the next incremental export sends these rows again")
	}
}

// exportMatchesOnly exports matches — those of matchIDs, every match when it is empty — to a
// new database, each with the positions its moves were played in and, under transcriptions,
// the draft it was typed from; under aliases, the player and event aliases they write go too.
func (cli *CLI) exportMatchesOnly(outputFile string, matchIDs []int64, transcriptions, aliases bool, marking exportMarking, text bool, plan exportPlanRequest) error {
	if text && !plan.counts {
		fmt.Fprintf(cli.stdout(), "Exporting matches to: %s\n", outputFile)
	}

	ids := matchIDs
	if len(ids) == 0 {
		matches, err := cli.db.GetAllMatches()
		if err != nil {
			return fmt.Errorf("failed to load matches: %w", err)
		}
		for _, m := range matches {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return fmt.Errorf("no matches found in database")
	}

	if text && !plan.counts {
		fmt.Fprintf(cli.stdout(), "Found %d match(es) to export\n", len(ids))
	}

	// Export with empty positions but with matches
	metadata := make(map[string]string)
	version, err := cli.db.GetDatabaseVersion()
	if err == nil {
		metadata["database_version"] = version
	}

	// The matches carry their own positions (ExportDatabase sets MatchPositions); the
	// exporter reads them from the database. Ctrl-C cancels it in flight.
	opts := ExportOptions{
		ExportPath:            outputFile,
		MatchIDs:              ids,
		Metadata:              metadata,
		IncludeAnalysis:       true,
		IncludeComments:       true,
		IncludePlayedMoves:    true,
		IncludeMatches:        true,
		IncludeTranscriptions: transcriptions,
		IncludeAliases:        aliases,
		Watermark:             marking.watermark,
		WatermarkNote:         marking.note,
		Password:              marking.password,
	}
	if plan.counts {
		return cli.printExportPlan(opts, plan, text)
	}
	var report ingest.ExportReport
	err = withInterruptibleContext(func() {
		if text {
			fmt.Fprintln(cli.stdout(), "\nCancelling...")
		}
	}, func(ctx context.Context) error {
		var err error
		ctx, end := withTerminalProgress(ctx, "export")
		defer end()
		report, err = cli.db.ExportDatabaseCtx(ctx, opts)
		return err
	})
	if err != nil && errors.Is(err, context.Canceled) {
		return fmt.Errorf("export cancelled")
	}
	if err != nil {
		return fmt.Errorf("failed to export matches: %w", err)
	}
	if report.Path != "" {
		outputFile = report.Path
	}

	// Get file size
	var size int64
	if info, err := os.Stat(outputFile); err == nil {
		size = info.Size()
	}

	if !text {
		return cli.printJSON(struct {
			File    string              `json:"file"`
			Bytes   int64               `json:"bytes"`
			Matches int                 `json:"matches"`
			Report  ingest.ExportReport `json:"report"`
		}{File: outputFile, Bytes: size, Matches: report.Matches, Report: report})
	}
	if size > 0 {
		fmt.Fprintf(cli.stdout(), "Successfully exported matches (%d bytes)\n", size)
	} else {
		fmt.Fprintln(cli.stdout(), "Successfully exported matches")
	}
	cli.printExportReport(report)

	return nil
}

// exportPositions exports positions to a text file
func (cli *CLI) exportPositions(outputFile string, text bool) error {
	if text {
		fmt.Fprintf(cli.stdout(), "Exporting positions to: %s\n", outputFile)
	}

	// Get all positions
	positions, err := cli.db.LoadAllPositions()
	if err != nil {
		return fmt.Errorf("failed to get positions: %w", err)
	}

	// Create output file
	file, err := os.Create(outputFile)
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	defer file.Close()

	// Write positions as JSON, one per line
	for _, pos := range positions {
		posJSON, err := json.Marshal(pos)
		if err != nil {
			continue
		}
		fmt.Fprintf(file, "%s\n", string(posJSON))
	}

	if !text {
		return cli.printJSON(struct {
			File      string `json:"file"`
			Positions int    `json:"positions"`
		}{File: outputFile, Positions: len(positions)})
	}
	fmt.Fprintf(cli.stdout(), "Successfully exported %d positions\n", len(positions))
	return nil
}

// exportSelection holds the flags that say what an export, or a transfer, takes from a
// library: one switch per family and one list of ids per family that can be narrowed.
// ankiHistory is the export's alone: the native import keeps the recipient's schedule,
// so a transfer never carries one; nil reads as false.
type exportSelection struct {
	analysis, comments, playedMoves, matches, transcriptions, aliases *bool
	collections, tournaments, decks, lessons, ankiHistory, provenance *bool
	filters                                                           *bool
	collectionIDs, matchIDs, deckIDs, lessonIDs, tournamentIDs        *string
	positionIDs, search                                               *string
	// given reports whether a flag was written on the command line.
	given func(name string) bool
}

// selectionFlags declares the selection flags on fs; what names the command's action in
// the help ("database export", "transfer").
func selectionFlags(fs *flag.FlagSet, what string) exportSelection {
	def := database.WholeLibraryTransfer()
	return exportSelection{
		given: func(name string) bool {
			given := false
			fs.Visit(func(f *flag.Flag) { given = given || f.Name == name })
			return given
		},
		analysis:       fs.Bool("analysis", def.IncludeAnalysis, "Include analysis in "+what+" (default: true)"),
		comments:       fs.Bool("comments", def.IncludeComments, "Include comments in "+what+" (default: true)"),
		playedMoves:    fs.Bool("played-moves", def.IncludePlayedMoves, "Include played moves in analysis (default: true)"),
		matches:        fs.Bool("matches", def.IncludeMatches, "Include matches in "+what+" (default: true)"),
		transcriptions: fs.Bool("transcriptions", def.IncludeTranscriptions, "Include the transcription drafts of the selected matches in "+what+" (default: true)"),
		aliases:        fs.Bool("aliases", def.IncludeAliases, "Include the player and event aliases the selected matches write in "+what+" (default: true)"),
		collections:    fs.Bool("collections", def.IncludeCollections, "Include collections in "+what+" (default: true)"),
		tournaments:    fs.Bool("tournaments", def.IncludeTournaments, "Include tournaments in "+what+" (default: true)"),
		decks:          fs.Bool("decks", def.IncludeAnkiDecks, "Include Anki decks in "+what+" (default: true)"),
		lessons:        fs.Bool("lessons", def.IncludeLessons, "Include lessons, with the collections and positions their steps show, in "+what+" (default: true)"),
		filters:        fs.Bool("filters", def.IncludeFilterLibrary, "Include the saved filters in "+what+" (a database export takes them unless a list scope is given; a transfer only with --filters)"),
		provenance:     fs.Bool("provenance", true, "Include what names the match a position was played in: the analyses' players, played moves and cube actions; false also leaves out matches, tournaments, transcriptions and aliases, sends a stored query only as the parser rewrites it (a living collection whose query reads the match, a free text, the played move, a ranking on a stored position (like<n>), an unsent comment or a tag no sent comment bears leaves frozen, such a saved filter stays), sends the comments only with --comments, and leaves the names and descriptions of collections as they are (default: true)"),
		collectionIDs:  fs.String("collection-ids", "", "Comma-separated list of collection IDs to take (empty = all)"),
		matchIDs:       fs.String("match-ids", "", "Comma-separated list of match IDs to take (empty = all)"),
		deckIDs:        fs.String("deck-ids", "", "Comma-separated list of Anki deck IDs to take (empty = all)"),
		lessonIDs:      fs.String("lesson-ids", "", "Comma-separated list of lesson IDs to take (empty = all)"),
		tournamentIDs:  fs.String("tournament-ids", "", "Comma-separated list of tournament IDs to take (empty = all)"),
		positionIDs:    fs.String("position-ids", "", "Comma-separated list of position IDs: take these positions only (a list scope). A family (matches included) then goes only if its own ids are named"),
		search:         fs.String("search", "", "Search query (see search --query-help): take the positions it finds only, as --position-ids does. Not with --position-ids"),
	}
}

// options reads the parsed flags as whole-library export options. A list of ids names
// some of a family: it brings that family in.
func (s exportSelection) options() (ExportOptions, error) {
	var ids [5][]int64
	for i, f := range []struct{ name, raw string }{
		{"collection-ids", *s.collectionIDs},
		{"lesson-ids", *s.lessonIDs},
		{"deck-ids", *s.deckIDs},
		{"match-ids", *s.matchIDs},
		{"tournament-ids", *s.tournamentIDs},
	} {
		if f.raw == "" {
			continue
		}
		parsed, err := parseIDList(f.raw)
		if err != nil {
			return ExportOptions{}, fmt.Errorf("invalid %s: %w", f.name, err)
		}
		ids[i] = parsed
	}
	collectionIDs, lessonIDs, deckIDs, matchIDs, tournamentIDs := ids[0], ids[1], ids[2], ids[3], ids[4]
	var positionIDs []int64
	if *s.positionIDs != "" {
		parsed, err := parseIDList(*s.positionIDs)
		if err != nil {
			return ExportOptions{}, fmt.Errorf("invalid position-ids: %w", err)
		}
		positionIDs = parsed
	}
	if len(positionIDs) > 0 && *s.search != "" {
		return ExportOptions{}, fmt.Errorf("--position-ids and --search name the same scope: give one")
	}
	return ExportOptions{
		PositionIDs:     positionIDs,
		Search:          *s.search,
		WholeLibrary:    true,
		IncludeAnalysis: *s.analysis,
		// A comment is free text that may name the match: without provenance it
		// leaves only when --comments is written.
		IncludeComments:       *s.comments && (*s.provenance || s.given("comments")),
		IncludePlayedMoves:    *s.playedMoves,
		IncludeMatches:        *s.matches || len(matchIDs) > 0,
		IncludeTranscriptions: *s.transcriptions,
		IncludeAliases:        *s.aliases,
		IncludeCollections:    *s.collections || len(collectionIDs) > 0,
		IncludeTournaments:    *s.tournaments || len(tournamentIDs) > 0,
		IncludeAnkiDecks:      *s.decks || len(deckIDs) > 0,
		IncludeAnkiHistory:    s.ankiHistory != nil && *s.ankiHistory,
		IncludeFilterLibrary:  *s.filters,
		IncludeLessons:        *s.lessons || len(lessonIDs) > 0,
		OmitProvenance:        !*s.provenance,
		LessonIDs:             lessonIDs,
		CollectionIDs:         collectionIDs,
		MatchIDs:              matchIDs,
		TournamentIDs:         tournamentIDs,
		DeckIDs:               deckIDs,
	}, nil
}
