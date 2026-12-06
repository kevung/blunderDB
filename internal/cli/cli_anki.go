package cli

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/kevung/blunderdb/pkg/blunderdb/apkg"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// runAnki handles the anki command: the read-only and maintenance side of the
// spaced-repetition decks. Reviewing a card needs the board, so it stays a GUI
// gesture.
func (cli *CLI) runAnki(args []string) error {
	if len(args) < 1 {
		cli.printAnkiUsage()
		return fmt.Errorf("missing anki sub-command")
	}
	sub := strings.ToLower(args[0])
	if sub == "--help" || sub == "-h" || sub == "help" {
		cli.printAnkiUsage()
		return nil
	}
	run, ok := cli.ankiHandlers()[sub]
	if !ok {
		cli.printAnkiUsage()
		return fmt.Errorf("unknown anki sub-command: %s", args[0])
	}
	return run(args[1:])
}

// ankiHandlers returns the sub-command table of `blunderdb anki`. It is a
// map, like handlers(), so the parity test can walk it.
func (cli *CLI) ankiHandlers() map[string]func([]string) error {
	return map[string]func([]string) error{
		"decks":     cli.runAnkiDecks,
		"stats":     cli.runAnkiStats,
		"forecast":  cli.runAnkiForecast,
		"sync":      cli.runAnkiSync,
		"retention": cli.runAnkiRetention,
		"card":      cli.runAnkiCard,
		"log":       cli.runAnkiLog,
		"export":    cli.runAnkiExport,
		"settings":  cli.runAnkiSettings,
	}
}

// AnkiSubcommands returns the sub-commands of `blunderdb anki`, sorted — the
// exported view cmd/cli-doc-gen walks.
func (cli *CLI) AnkiSubcommands() []string {
	h := cli.ankiHandlers()
	names := make([]string, 0, len(h))
	for name := range h {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (cli *CLI) printAnkiUsage() {
	fmt.Fprintln(cli.stdout(), "Usage: blunderdb anki <sub-command> [options]")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Inspect and maintain spaced-repetition (FSRS) decks. Reviewing cards")
	fmt.Fprintln(cli.stdout(), "is done in the GUI's Anki panel.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Sub-commands:")
	fmt.Fprintln(cli.stdout(), "  decks     List decks with their card, due and new counters")
	fmt.Fprintln(cli.stdout(), "  stats     Review statistics of one deck (new, learning, review, due)")
	fmt.Fprintln(cli.stdout(), "  forecast  Cards coming due per day over the next N days")
	fmt.Fprintln(cli.stdout(), "  sync      Resynchronise a deck with its collection or stored search")
	fmt.Fprintln(cli.stdout(), "  retention Measured retention of one deck against its target")
	fmt.Fprintln(cli.stdout(), "  export    Write a deck or a collection as an Anki package (.apkg)")
	fmt.Fprintln(cli.stdout(), "  settings  Show or change the library defaults, or one deck's own settings")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Examples:")
	fmt.Fprintln(cli.stdout(), "  blunderdb anki decks --db database.db")
	fmt.Fprintln(cli.stdout(), "  blunderdb anki stats --db database.db --deck 2 --format json")
	fmt.Fprintln(cli.stdout(), "  blunderdb anki forecast --db database.db --deck 2 --days 14")
	fmt.Fprintln(cli.stdout(), "  blunderdb anki sync --db database.db --deck 2")
	fmt.Fprintln(cli.stdout(), "  blunderdb anki retention --db database.db --deck 2")
	fmt.Fprintln(cli.stdout(), "  blunderdb anki export --db database.db --deck 2 --out deck.apkg")
	fmt.Fprintln(cli.stdout(), "  blunderdb anki settings --db database.db --new-per-day 30")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Use 'blunderdb anki <sub-command> --help' for the options of a sub-command.")
}

// ankiFlagSet builds the FlagSet shared by every sub-command.
func (cli *CLI) ankiFlagSet(sub, summary string, examples ...string) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet("anki "+sub, flag.ContinueOnError)
	dbPath := fs.String("db", "", "Path to the database file (required)")
	fs.Usage = func() {
		fmt.Fprintf(cli.stdout(), "Usage: blunderdb anki %s [options]\n\n%s\n\nOptions:\n", sub, summary)
		fs.PrintDefaults()
		if len(examples) > 0 {
			fmt.Fprintln(cli.stdout())
			fmt.Fprintln(cli.stdout(), "Examples:")
			for _, ex := range examples {
				fmt.Fprintln(cli.stdout(), "  "+ex)
			}
		}
	}
	return fs, dbPath
}

// ankiDeck finds one deck by id, the way the GUI keeps the deck it displays:
// GetAllAnkiDecks is the only Database call that returns a deck with its
// counters, and a deck list is small.
func (cli *CLI) ankiDeck(id int64) (*AnkiDeck, error) {
	decks, err := cli.db.GetAllAnkiDecks()
	if err != nil {
		return nil, fmt.Errorf("failed to get decks: %w", err)
	}
	for i := range decks {
		if decks[i].ID == id {
			return &decks[i], nil
		}
	}
	return nil, fmt.Errorf("deck with ID %d not found", id)
}

// ── decks ────────────────────────────────────────────────────────────────────

func (cli *CLI) runAnkiDecks(args []string) error {
	fs, dbPath := cli.ankiFlagSet("decks", "List the decks of the database with their counters.",
		"blunderdb anki decks --db database.db",
		"blunderdb anki decks --db database.db --format csv")
	format := fs.String("format", "text", "Output format: text, json or csv")
	if err := cli.collectionOpen(fs, dbPath, args); err != nil {
		return err
	}
	decks, err := cli.db.GetAllAnkiDecks()
	if err != nil {
		return fmt.Errorf("failed to get decks: %w", err)
	}

	switch strings.ToLower(*format) {
	case "json":
		if decks == nil {
			decks = []AnkiDeck{}
		}
		return cli.printJSON(decks)
	case "csv":
		w := csv.NewWriter(cli.stdout())
		defer w.Flush()
		if err := w.Write([]string{"id", "name", "source", "cards", "due", "new", "request_retention", "new_today", "learning", "review"}); err != nil {
			return fmt.Errorf("write csv header: %w", err)
		}
		for _, d := range decks {
			if err := w.Write([]string{
				strconv.FormatInt(d.ID, 10), d.Name, ankiSourceLabel(d),
				strconv.Itoa(d.CardCount), strconv.Itoa(d.DueCount), strconv.Itoa(d.NewCount),
				strconv.FormatFloat(d.RequestRetention, 'f', 2, 64),
				strconv.Itoa(d.NewToday), strconv.Itoa(d.LearningCount), strconv.Itoa(d.ReviewCount),
			}); err != nil {
				return fmt.Errorf("write csv row: %w", err)
			}
		}
		return w.Error()
	case "text":
		if len(decks) == 0 {
			fmt.Fprintln(cli.stdout(), "No decks found in database")
			return nil
		}
		fmt.Fprintf(cli.stdout(), "Found %d deck(s):\n\n", len(decks))
		w := tabwriter.NewWriter(cli.stdout(), 0, 0, 2, ' ', 0)
		// New is today's share of the new cards left (ADR-0123 rule 7).
		fmt.Fprintln(w, "ID\tName\tSource\tCards\tNew\tLearning\tReview")
		fmt.Fprintln(w, "--\t----\t------\t-----\t---\t--------\t------")
		for _, d := range decks {
			fmt.Fprintf(w, "%d\t%s\t%s\t%d\t%d/%d\t%d\t%d\n", d.ID, d.Name, ankiSourceLabel(d), d.CardCount,
				d.NewToday, d.NewAvailable, d.LearningCount, d.ReviewCount)
		}
		return w.Flush()
	default:
		return fmt.Errorf("unknown format: %s (must be 'text', 'json', or 'csv')", *format)
	}
}

// ankiSourceLabel names where a deck draws its cards from.
func ankiSourceLabel(d AnkiDeck) string {
	switch d.SourceType {
	case AnkiSourceCollection:
		return fmt.Sprintf("collection %d", d.SourceID)
	case AnkiSourceSearch:
		return "search"
	case domain.AnkiSourceScores:
		return "score sheets"
	default:
		return d.SourceType
	}
}

// ankiSubjectLabel names what a logged review was about: the position for a
// position card, the score for a score card.
func ankiSubjectLabel(e domain.AnkiReviewLog) string {
	if e.Kind == domain.AnkiKindScore {
		return e.Key + " away"
	}
	return e.Key
}

// ── stats ────────────────────────────────────────────────────────────────────

func (cli *CLI) runAnkiStats(args []string) error {
	fs, dbPath := cli.ankiFlagSet("stats", "Review statistics of one deck.",
		"blunderdb anki stats --db database.db --deck 2",
		"blunderdb anki stats --db database.db --deck 2 --format json")
	deckID := fs.Int64("deck", 0, "Deck ID (required)")
	format := fs.String("format", "text", "Output format: text or json")
	if err := cli.collectionOpen(fs, dbPath, args); err != nil {
		return err
	}
	if *deckID == 0 {
		fs.Usage()
		return fmt.Errorf("missing required flag: --deck")
	}
	deck, err := cli.ankiDeck(*deckID)
	if err != nil {
		return err
	}
	stats, err := cli.db.GetAnkiDeckStats(*deckID)
	if err != nil {
		return fmt.Errorf("failed to get deck stats: %w", err)
	}

	switch strings.ToLower(*format) {
	case "json":
		return cli.printJSON(struct {
			Deck  *AnkiDeck     `json:"deck"`
			Stats AnkiDeckStats `json:"stats"`
		}{deck, stats})
	case "text":
		w := tabwriter.NewWriter(cli.stdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "Deck %d:\t%s\n", deck.ID, deck.Name)
		fmt.Fprintf(w, "  Source:\t%s\n", ankiSourceLabel(*deck))
		fmt.Fprintf(w, "  Request retention:\t%.2f\n", deck.RequestRetention)
		fmt.Fprintf(w, "  Maximum interval:\t%.0f days\n", deck.MaximumInterval)
		fmt.Fprintln(w)
		fmt.Fprintf(w, "  Total cards:\t%d\n", stats.TotalCount)
		fmt.Fprintf(w, "  New:\t%d\n", stats.NewCount)
		fmt.Fprintf(w, "  Learning:\t%d\n", stats.LearningCount)
		fmt.Fprintf(w, "  Review due:\t%d\n", stats.ReviewCount)
		fmt.Fprintf(w, "  Due now:\t%d\n", stats.DueCount)
		return w.Flush()
	default:
		return fmt.Errorf("unknown format: %s (must be 'text' or 'json')", *format)
	}
}

// ── forecast ─────────────────────────────────────────────────────────────────

func (cli *CLI) runAnkiForecast(args []string) error {
	fs, dbPath := cli.ankiFlagSet("forecast", "Cards coming due per calendar day (UTC). Day 0 holds every overdue card.",
		"blunderdb anki forecast --db database.db --deck 2 --days 14",
		"blunderdb anki forecast --db database.db --days 30 --format csv   # every deck")
	deckID := fs.Int64("deck", 0, "Deck ID (0 = every deck)")
	days := fs.Int("days", 30, "Number of days to project (1-365)")
	format := fs.String("format", "text", "Output format: text, json or csv")
	if err := cli.collectionOpen(fs, dbPath, args); err != nil {
		return err
	}
	if *deckID != 0 {
		if _, err := cli.ankiDeck(*deckID); err != nil {
			return err
		}
	}
	forecast, err := cli.db.GetAnkiForecast(*deckID, *days)
	if err != nil {
		return fmt.Errorf("failed to compute forecast: %w", err)
	}

	switch strings.ToLower(*format) {
	case "json":
		if forecast == nil {
			forecast = []AnkiForecastDay{}
		}
		return cli.printJSON(forecast)
	case "csv":
		w := csv.NewWriter(cli.stdout())
		defer w.Flush()
		if err := w.Write([]string{"day", "due"}); err != nil {
			return fmt.Errorf("write csv header: %w", err)
		}
		for _, d := range forecast {
			if err := w.Write([]string{d.Day, strconv.Itoa(d.Due)}); err != nil {
				return fmt.Errorf("write csv row: %w", err)
			}
		}
		return w.Error()
	case "text":
		total := 0
		w := tabwriter.NewWriter(cli.stdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "Day\tDue")
		fmt.Fprintln(w, "---\t---")
		for _, d := range forecast {
			total += d.Due
			fmt.Fprintf(w, "%s\t%d\n", d.Day, d.Due)
		}
		if err := w.Flush(); err != nil {
			return err
		}
		fmt.Fprintf(cli.stdout(), "\n%d card(s) due over %d day(s)\n", total, len(forecast))
		return nil
	default:
		return fmt.Errorf("unknown format: %s (must be 'text', 'json', or 'csv')", *format)
	}
}

// ── sync ─────────────────────────────────────────────────────────────────────

// runAnkiSync adds a card for every position of the deck's source that has
// none yet; existing cards keep their scheduling. A search deck is resynced
// from its stored ids only: re-running the search needs the frontend's
// command processor, which the GUI has and the CLI does not.
func (cli *CLI) runAnkiSync(args []string) error {
	fs, dbPath := cli.ankiFlagSet("sync", "Resynchronise a deck with its source (collection or stored search).",
		"blunderdb anki sync --db database.db --deck 2")
	deckID := fs.Int64("deck", 0, "Deck ID (required)")
	if err := cli.collectionOpen(fs, dbPath, args); err != nil {
		return err
	}
	if *deckID == 0 {
		fs.Usage()
		return fmt.Errorf("missing required flag: --deck")
	}
	deck, err := cli.ankiDeck(*deckID)
	if err != nil {
		return err
	}

	var report *storage.DeckSync
	if ids, ok := ankiSearchStoredIDs(deck.SourceCommand); ok && deck.SourceType == AnkiSourceSearch {
		if err := cli.db.SyncAnkiDeckWithPositions(deck.ID, ids); err != nil {
			return fmt.Errorf("failed to sync deck: %w", err)
		}
		fmt.Fprintln(os.Stderr, "Note: a search deck is resynchronised from the position ids stored with it; the GUI re-runs the search itself.")
	} else if report, err = cli.db.SyncAnkiDeck(deck.ID); err != nil {
		return fmt.Errorf("failed to sync deck: %w", err)
	}
	if report != nil && report.Source != nil && report.Source.Truncated {
		fmt.Fprintf(os.Stderr, "Note: the living collection selects %d positions; the deck was fed the first %d (the declared ceiling).\n",
			report.Source.Total, len(report.Source.PositionIDs))
	}

	after, err := cli.ankiDeck(deck.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(cli.stdout(), "Synced deck %d (%s): %d card(s), %d added\n", after.ID, after.Name, after.CardCount, after.CardCount-deck.CardCount)
	return nil
}

// ankiSearchStoredIDs reads the position ids of a JSON search source. ok is
// false for the legacy comma-separated form, which SyncAnkiDeck parses itself.
func ankiSearchStoredIDs(sourceCommand string) ([]int64, bool) {
	var stored struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.Unmarshal([]byte(sourceCommand), &stored); err != nil {
		return nil, false
	}
	return stored.IDs, true
}

// runAnkiRetention reports a deck's measured retention against its target. It
// never writes (ADR-0026 rule 5); under domain.AnkiRetentionMinSample reviews
// it reports the measure as unavailable rather than print noise.
func (cli *CLI) runAnkiRetention(args []string) error {
	fs, dbPath := cli.ankiFlagSet("retention", "Measured retention of one deck against its target.",
		"blunderdb anki retention --db database.db --deck 2",
		"blunderdb anki retention --db database.db --deck 2 --format json")
	deckID := fs.Int64("deck", 0, "Deck ID (required)")
	format := fs.String("format", "text", "Output format: text or json")
	if err := cli.collectionOpen(fs, dbPath, args); err != nil {
		return err
	}
	if *deckID == 0 {
		fs.Usage()
		return fmt.Errorf("missing required flag: --deck")
	}
	deck, err := cli.ankiDeck(*deckID)
	if err != nil {
		return err
	}
	ret, err := cli.db.GetAnkiDeckRetention(*deckID)
	if err != nil {
		return fmt.Errorf("failed to measure deck retention: %w", err)
	}

	switch strings.ToLower(*format) {
	case "json":
		return cli.printJSON(struct {
			Deck      *AnkiDeck             `json:"deck"`
			Retention *domain.AnkiRetention `json:"retention"`
		}{deck, ret})
	case "text":
		w := tabwriter.NewWriter(cli.stdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "Deck %d:\t%s\n", deck.ID, deck.Name)
		fmt.Fprintf(w, "  Target retention:\t%.0f%%\n", ret.TargetRetention*100)
		if ret.SampleSize < domain.AnkiRetentionMinSample {
			fmt.Fprintf(w, "  Measured retention:\tnot enough reviews (%d of %d needed)\n",
				ret.SampleSize, domain.AnkiRetentionMinSample)
		} else {
			fmt.Fprintf(w, "  Measured retention:\t%.0f%% over %d reviews\n",
				ret.ObservedRetention*100, ret.SampleSize)
		}
		return w.Flush()
	default:
		return fmt.Errorf("unknown format: %s (use text or json)", *format)
	}
}

// runAnkiCard is the `anki card` sub-command: suspend, bury or remove one card.
// One sub-command with an action, since the three share their argument,
// confirmation and output.
func (cli *CLI) runAnkiCard(args []string) error {
	fs, dbPath := cli.ankiFlagSet("card", "Suspend, bury, remove one card, or undo its last review.",
		"blunderdb anki card --db database.db --id 12 --action suspend",
		"blunderdb anki card --db database.db --id 12 --action unsuspend",
		"blunderdb anki card --db database.db --id 12 --action bury",
		"blunderdb anki card --db database.db --id 12 --action remove",
		"blunderdb anki card --db database.db --id 12 --action undo")
	cardID := fs.Int64("id", 0, "Card ID (required)")
	action := fs.String("action", "", "suspend, unsuspend, bury, remove or undo (required)")
	format := fs.String("format", "text", "Output format: text or json")
	if err := cli.collectionOpen(fs, dbPath, args); err != nil {
		return err
	}
	if *cardID == 0 {
		fs.Usage()
		return fmt.Errorf("missing required flag: --id")
	}

	var err error
	switch strings.ToLower(*action) {
	case "suspend":
		err = cli.db.SetAnkiCardSuspended(*cardID, true)
	case "unsuspend":
		err = cli.db.SetAnkiCardSuspended(*cardID, false)
	case "bury":
		err = cli.db.BuryAnkiCard(*cardID)
	case "remove":
		err = cli.db.RemoveAnkiCard(*cardID)
	case "undo":
		return cli.undoAnkiReview(*cardID, *format)
	case "":
		fs.Usage()
		return fmt.Errorf("missing required flag: --action")
	default:
		return fmt.Errorf("unknown action: %s (use suspend, unsuspend, bury, remove or undo)", *action)
	}
	if err != nil {
		return fmt.Errorf("failed to %s card %d: %w", strings.ToLower(*action), *cardID, err)
	}

	switch strings.ToLower(*format) {
	case "json":
		return cli.printJSON(struct {
			CardID int64  `json:"cardId"`
			Action string `json:"action"`
			OK     bool   `json:"ok"`
		}{*cardID, strings.ToLower(*action), true})
	case "text":
		fmt.Fprintf(cli.stdout(), "Card %d: %sd\n", *cardID, strings.ToLower(*action))
		return nil
	default:
		return fmt.Errorf("unknown format: %s (use text or json)", *format)
	}
}

// undoAnkiReview cancels the last review of a card and prints the state the
// card is back in.
func (cli *CLI) undoAnkiReview(cardID int64, format string) error {
	rc, err := cli.db.UndoAnkiReview(cardID)
	if err != nil {
		return fmt.Errorf("failed to undo the last review of card %d: %w", cardID, err)
	}
	c := rc.Card
	switch strings.ToLower(format) {
	case "json":
		return cli.printJSON(c)
	case "text":
		fmt.Fprintf(cli.stdout(), "Card %d: last review undone\n", cardID)
		w := tabwriter.NewWriter(cli.stdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "  Due:\t%s\n", c.Due)
		fmt.Fprintf(w, "  Interval:\t%d days\n", c.ScheduledDays)
		fmt.Fprintf(w, "  Stability:\t%.2f\n", c.Stability)
		fmt.Fprintf(w, "  Difficulty:\t%.2f\n", c.Difficulty)
		fmt.Fprintf(w, "  Reviews:\t%d\n", c.Reps)
		fmt.Fprintf(w, "  Lapses:\t%d\n", c.Lapses)
		return w.Flush()
	default:
		return fmt.Errorf("unknown format: %s (use text or json)", format)
	}
}

// runAnkiLog is the `anki log` sub-command: the recorded review events, most
// recent first — the only place a mistaken grade is visible (ADR-0026).
func (cli *CLI) runAnkiLog(args []string) error {
	fs, dbPath := cli.ankiFlagSet("log", "Recorded review events, most recent first.",
		"blunderdb anki log --db database.db",
		"blunderdb anki log --db database.db --deck 2 --limit 50",
		"blunderdb anki log --db database.db --format json")
	deckID := fs.Int64("deck", 0, "Deck ID (0 = every deck)")
	limit := fs.Int("limit", 20, "Maximum number of events")
	format := fs.String("format", "text", "Output format: text or json")
	if err := cli.collectionOpen(fs, dbPath, args); err != nil {
		return err
	}
	entries, err := cli.db.GetAnkiReviewLog(*deckID, *limit)
	if err != nil {
		return fmt.Errorf("failed to read the review log: %w", err)
	}

	switch strings.ToLower(*format) {
	case "json":
		return cli.printJSON(entries)
	case "text":
		if len(entries) == 0 {
			fmt.Fprintln(cli.stdout(), "No review recorded.")
			return nil
		}
		w := tabwriter.NewWriter(cli.stdout(), 0, 0, 2, ' ', 0)
		// "SUBJECT", not "POSITION": a score card names no position
		// (ADR-0042). The column shows the card's key — the position id for a
		// position card.
		fmt.Fprintln(w, "REVIEWED AT\tDECK\tCARD\tSUBJECT\tGRADE\tINTERVAL")
		for _, e := range entries {
			fmt.Fprintf(w, "%s\t%d\t%d\t%s\t%s\t%dd\n",
				e.ReviewedAt, e.DeckID, e.CardID, ankiSubjectLabel(e), ankiGradeLabel(e.Rating), e.ScheduledDays)
		}
		return w.Flush()
	default:
		return fmt.Errorf("unknown format: %s (use text or json)", *format)
	}
}

// ankiGradeLabel names an FSRS rating the way the review panel does.
func ankiGradeLabel(rating int) string {
	switch rating {
	case 1:
		return "Again"
	case 2:
		return "Hard"
	case 3:
		return "Good"
	case 4:
		return "Easy"
	default:
		return fmt.Sprintf("?%d", rating)
	}
}

// ── export ───────────────────────────────────────────────────────────────────

// runAnkiExport writes a deck or a collection as an Anki package, the file
// Anki imports on a desktop or a phone. It reads the database and writes only
// the package.
func (cli *CLI) runAnkiExport(args []string) error {
	fs, dbPath := cli.ankiFlagSet("export", "Write a study deck or a collection as an Anki package (.apkg).\n"+
		"A living collection's query is evaluated at export. Re-importing a later\n"+
		"export into Anki updates its notes instead of duplicating them.",
		"blunderdb anki export --db database.db --deck 2 --out deck.apkg",
		"blunderdb anki export --db database.db --collection 5 --out cubes.apkg --lang en")
	deckID := fs.Int64("deck", 0, "Deck ID (this or --collection)")
	collectionID := fs.Int64("collection", 0, "Collection ID (this or --deck)")
	out := fs.String("out", "", "Path of the .apkg to write (required)")
	format := fs.String("format", "apkg", "Package format: apkg")
	lang := fs.String("lang", "en", "Language of the cards: "+strings.Join(apkg.Languages(), ", "))
	if err := cli.collectionOpen(fs, dbPath, args); err != nil {
		return err
	}
	if (*deckID == 0) == (*collectionID == 0) {
		fs.Usage()
		return fmt.Errorf("give exactly one of --deck and --collection")
	}
	if *out == "" {
		fs.Usage()
		return fmt.Errorf("missing required flag: --out")
	}
	if *format != "apkg" {
		return fmt.Errorf("unknown --format %q: apkg is the only package format", *format)
	}
	res, err := cli.db.ExportAnkiPackage(*deckID, *collectionID, *lang, *out)
	if err != nil {
		return fmt.Errorf("failed to export: %w", err)
	}
	if res.Truncated {
		fmt.Fprintf(os.Stderr, "Note: the living collection selects %d positions; the package holds the first %d (the declared ceiling).\n", res.Total, res.Notes)
	}
	fmt.Fprintf(cli.stdout(), "Exported %s: %d card(s) to %s\n", res.Name, res.Notes, *out)
	return nil
}
