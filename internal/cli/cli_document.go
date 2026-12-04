package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/document"
)

// runDocument handles the document command: the Relevé of a document — the
// positions a book, an article or a web page shows, in its order — checked or
// imported into a Collection (ADR-0117).
func (cli *CLI) runDocument(args []string) error {
	if len(args) < 1 {
		cli.printDocumentUsage()
		return fmt.Errorf("missing document sub-command")
	}
	sub := strings.ToLower(args[0])
	if sub == "--help" || sub == "-h" || sub == "help" {
		cli.printDocumentUsage()
		return nil
	}
	run, ok := cli.documentHandlers()[sub]
	if !ok {
		cli.printDocumentUsage()
		return fmt.Errorf("unknown document sub-command: %s", args[0])
	}
	return run(args[1:])
}

// documentHandlers returns the sub-command table of `blunderdb document`.
func (cli *CLI) documentHandlers() map[string]func([]string) error {
	return map[string]func([]string) error{
		"add":     cli.runDocumentAdd,
		"analyze": cli.runDocumentAnalyze,
		"check":   cli.runDocumentCheck,
		"import":  cli.runDocumentImport,
		"verify":  cli.runDocumentVerify,
	}
}

// DocumentSubcommands returns the sub-commands of `blunderdb document`,
// sorted — the exported view cmd/cli-doc-gen walks.
func (cli *CLI) DocumentSubcommands() []string {
	h := cli.documentHandlers()
	names := make([]string, 0, len(h))
	for name := range h {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (cli *CLI) printDocumentUsage() {
	fmt.Fprintln(cli.stdout(), "Usage: blunderdb document <sub-command> [options] <file>")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "A relevé lists the positions a document shows, in its order, each with its")
	fmt.Fprintln(cli.stdout(), "page, label and two certainties: its checkers (sure, to-verify, uncertain) and its")
	fmt.Fprintln(cli.stdout(), "context (read, default, to-verify, uncertain). An entry is sure only when both are.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Sub-commands:")
	fmt.Fprintln(cli.stdout(), "  add      Read a diagram the analysis missed, in a zone of a page, into the relevé")
	fmt.Fprintln(cli.stdout(), "  analyze  Read the diagrams of a PDF or of page images into a relevé; nothing is written")
	fmt.Fprintln(cli.stdout(), "  check    Validate a relevé and count its entries; nothing is written")
	fmt.Fprintln(cli.stdout(), "  import   Import the positions of a relevé into a collection named after the document")
	fmt.Fprintln(cli.stdout(), "  verify   Mark entries of a relevé verified, or correct their position; written in the relevé")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Use 'blunderdb document <sub-command> --help' for the options of a sub-command.")
}

// documentFlags parses flags given before or after the file's path, and
// returns that path.
func documentFlags(fs *flag.FlagSet, args []string) (string, error) {
	return documentFileFlags(fs, args, "relevé")
}

func documentFileFlags(fs *flag.FlagSet, args []string, what string) (string, error) {
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() < 1 {
		fs.Usage()
		return "", fmt.Errorf("missing the %s file", what)
	}
	path := fs.Arg(0)
	if err := fs.Parse(fs.Args()[1:]); err != nil {
		return "", err
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return "", fmt.Errorf("expected exactly one %s file", what)
	}
	return path, nil
}

func (cli *CLI) documentFlagSet(sub, summary string, examples ...string) *flag.FlagSet {
	return cli.documentFileFlagSet(sub, "<releve.json>", summary, examples...)
}

func (cli *CLI) documentFileFlagSet(sub, file, summary string, examples ...string) *flag.FlagSet {
	fs := flag.NewFlagSet("document "+sub, flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(cli.stdout(), "Usage: blunderdb document %s [options] %s\n\n%s\n\nOptions:\n", sub, file, summary)
		fs.PrintDefaults()
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Examples:")
		for _, ex := range examples {
			fmt.Fprintln(cli.stdout(), "  "+ex)
		}
	}
	return fs
}

// readReleve reads a relevé file, or the relevé kept beside a document by
// the interface's verification sheet, whose progress it then shows.
func readReleve(path string) (*document.Releve, error) {
	if !document.IsReleveFile(path) {
		r, err := document.LoadSidecar(path)
		if err == nil && r == nil {
			err = fmt.Errorf("no relevé kept beside %s (%s): give the relevé file", path, document.SidecarPath(path))
		}
		return r, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return document.Decode(data)
}

func (cli *CLI) runDocumentAnalyze(args []string) error {
	fs := cli.documentFileFlagSet("analyze", "<file.pdf|file.docx|file.odt|file.epub|page.html|page-images-folder|page.png>",
		"Read the diagrams of a document into a relevé, in the document's order, each with its page,\n"+
			"label, chapter (from the PDF's bookmarks) and state: sure when the diagram's own\n"+
			"cross-checks hold (15 checkers a side, the printed pip counts of both players), to-verify\n"+
			"or uncertain otherwise, with the doubt named. A PDF is read when its diagrams are drawn\n"+
			"with eXtreme Gammon's board font (XG's PDF prints), from its glyphs, or with a Snowie\n"+
			"board font (the Atchoum family), from the shapes of its embedded glyphs. A scanned book is\n"+
			"read by the structure of each diagram, from a scanned PDF (its pages composed from their\n"+
			"images, JPEG, JPEG 2000, JBIG2 or fax) or from its pages as images (a folder\n"+
			"of PNG, JPEG or JPEG 2000 files, one a page, in the order of their names). A written\n"+
			"document (DOCX, ODT, EPUB, or an HTML page and the pictures in its folder) is read picture\n"+
			"by picture in the order of its text, each entry's page being the picture's rank and its\n"+
			"chapter the heading before it; the text around a picture cross-checks it as a PDF's text\n"+
			"layer does. Nothing is fetched from the network; a picture drawn with vectors (EMF, WMF,\n"+
			"SVG) is named, not read, and a Word 97-2003 .doc is refused: save it as PDF or DOCX.\n"+
			"The printed pip counts\n"+
			"are read in the PDF's text layer and in the image; when the two disagree the entry is not\n"+
			"sure. Pages that cannot be read are named on standard error. Nothing is written to a\n"+
			"database: check the relevé, then import it with\n"+
			"'blunderdb document import'.\n\n"+
			"When the reading finds few diagrams or leaves most uncertain, --calibration reads the\n"+
			"document again under what a person showed on one of its pages (JSON: page, field,\n"+
			"bottom and top checkers, home side, a stack and its count, where the pips are printed),\n"+
			"or under the calibration a former relevé keeps; the new relevé keeps it in its header.\n\n"+
			"A scanned book's pages are read several at once: half the processors, as many as the\n"+
			"available memory holds (some 600 MB each), at most 4. The variable\n"+
			"BLUNDERDB_DOCUMENT_WORKERS sets their number (1 reads one page at a time); the relevé is\n"+
			"the same whatever it is.",
		"blunderdb document analyze book.pdf -o releve.json",
		"blunderdb document analyze pages/ -o releve.json --title \"My book\"",
		"blunderdb document analyze notes.docx -o releve.json",
		"blunderdb document analyze book.pdf -o releve.json --title \"My book\" --author \"Its author\"",
		"blunderdb document analyze book.pdf -o releve.json --calibration calibration.json")
	output := fs.String("o", "", "Write the relevé to this file (default: standard output)")
	title := fs.String("title", "", "Title of the document (default: the document's metadata, else the file or folder name)")
	author := fs.String("author", "", "Author of the document (default: the document's metadata)")
	calibration := fs.String("calibration", "", "Read under this calibration: a JSON file, or a relevé that keeps one")
	live := fs.String("live", "", "While reading, keep the relevé of the pages read so far in this file, to verify before the end (document verify); its verdicts are carried into the relevé read")
	path, err := documentFileFlags(fs, args, "document")
	if err != nil {
		return err
	}
	var cal *document.Calibration
	if *calibration != "" {
		if cal, err = document.ReadCalibration(*calibration); err != nil {
			return err
		}
	}
	warn := func(s string) { fmt.Fprintln(os.Stderr, "blunderdb document analyze:", s) }
	// Ctrl-C stops a scanned book's decoding between code-blocks.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	opts := document.AnalyzeOptions{Title: *title, Author: *author, Warn: warn, Context: ctx, Calibration: cal}
	// A script's standard error stays quiet: the progress shows on a terminal only.
	if st, err := os.Stderr.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		opts.Progress = document.ThrottledProgress(func(p document.Progress) {
			if p.Stage == document.StageExamine {
				fmt.Fprintf(os.Stderr, "\rexamining page %d/%d\033[K", p.Page, p.Pages)
			} else {
				fmt.Fprintf(os.Stderr, "\rpage %d/%d, %d diagrams\033[K", p.Page, p.Pages, p.Diagrams)
			}
			if p.Page == p.Pages {
				fmt.Fprintln(os.Stderr)
			}
		}, 250*time.Millisecond)
	}
	if *live != "" {
		opts.Live = func(lr *document.Releve) { keepLiveReleve(*live, lr, warn) }
	}
	r, err := document.AnalyzeFile(path, opts)
	if err != nil {
		return err
	}
	var carried *document.Carried
	if *live != "" {
		// Verdicts that cannot be carried never cost the reading: the
		// Relevé is written without them.
		former, err := readReleveFile(*live)
		if err == nil {
			var c document.Carried
			if c, err = document.CarryVerdicts(r, former); err == nil {
				carried = &c
			}
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			warn(fmt.Sprintf("%s: its verdicts are not carried: %v", *live, err))
		}
	}
	data, err := r.Encode()
	if err != nil {
		return err
	}
	if *output == "" {
		_, err := cli.stdout().Write(data)
		return err
	}
	if err := os.WriteFile(*output, data, 0o644); err != nil {
		return err
	}
	s := document.Summarize(r)
	out := cli.stdout()
	fmt.Fprintf(out, "Document:   %s\n", s.Title)
	fmt.Fprintf(out, "Entries:    %d (sure %d, to verify %d, uncertain %d)\n", s.Entries, s.Sure, s.ToVerify, s.Uncertain)
	printCertainties(out, s)
	fmt.Fprintf(out, "Positions:  %d distinct, %d repeated\n", s.Positions, s.Repeated)
	fmt.Fprintf(out, "Relevé:     %s\n", *output)
	if c := carried; c != nil {
		fmt.Fprintf(out, "Carried:    %d decisions from %s", c.Entries, *live)
		if len(c.Lost) > 0 {
			fmt.Fprintf(out, ", %d on diagrams no longer read (ranks %v)", len(c.Lost), c.Lost)
		}
		fmt.Fprintln(out)
		if c.Reread > 0 {
			fmt.Fprintf(out, "            %d read otherwise at the end, their verdicts withdrawn: verify them again\n", c.Reread)
		}
		if c.DefaultsChanged || c.DirectionChanged {
			fmt.Fprintln(out, "            the defaults or direction confirmed were read otherwise: confirm them again")
		}
	}
	return nil
}

// keepLiveReleve writes the live relevé lr to path, with the verdicts a
// person gave on the one it replaces: the file is verified while the
// reading writes it again.
func keepLiveReleve(path string, lr *document.Releve, warn func(string)) {
	if former, err := readReleveFile(path); err == nil {
		if _, err := document.CarryVerdicts(lr, former); err != nil {
			warn(fmt.Sprintf("%s: not updated, its verdicts are not carried: %v", path, err))
			return
		}
	}
	if err := document.WriteFile(path, lr); err != nil {
		warn(fmt.Sprintf("%s: %v", path, err))
	}
}

func readReleveFile(path string) (*document.Releve, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return document.Decode(data)
}

// printCertainties names what the state of the entries rests on: how their
// context is known, the document's defaults, the entries whose checkers
// alone are certified and the complete ones, so none is taken for sure.
func printCertainties(out io.Writer, s document.Summary) {
	if p := s.Partial; p != nil {
		fmt.Fprintf(out, "Partial:    pages 1-%d of %d read, every entry to verify\n", p.Pages, p.Of)
	}
	fmt.Fprintf(out, "Context:    read %d, default %d, to verify %d\n", s.ContextRead, s.ContextDefault, s.ContextToVerify)
	if d := s.Defaults; d != nil {
		state := "not confirmed: set \"confirmed\": true once the document's diagrams follow them"
		if d.Confirmed {
			state = "confirmed"
		}
		fmt.Fprintf(out, "Defaults:   %s (%s), %s\n", d.Description, d.Context, state)
		if len(d.Printed) > 0 {
			fmt.Fprintf(out, "Printed:    %s, read beside each diagram (learned from the document)\n", strings.Join(d.Printed, ", "))
		}
		if dir := d.Direction; dir != nil {
			state := "not confirmed: check it on a few diagrams, then set \"direction\": {\"confirmed\": true}"
			if dir.Confirmed {
				state = "confirmed"
			}
			fmt.Fprintf(out, "Direction:  %s, %s\n", dir.Description, state)
		}
	}
	if s.CheckersConfirmed > 0 {
		fmt.Fprintf(out, "Checkers:   %d confirmed, their context alone to verify (cube, dice, player on roll, score)\n", s.CheckersConfirmed)
	}
	if s.Complete > 0 {
		fmt.Fprintf(out, "Complete:   %d with 15 + 15 checkers read with no doubt and a certified context (imported with --accept-complete)\n", s.Complete)
	}
	if s.CompleteDirectionUnconfirmed > 0 {
		fmt.Fprintf(out, "Complete:   %d more held back until the direction of play is confirmed\n", s.CompleteDirectionUnconfirmed)
	}
}

func (cli *CLI) runDocumentCheck(args []string) error {
	fs := cli.documentFlagSet("check",
		"Validate a relevé (format, ranks, legal positions; version 1 is still read) and count its\n"+
			"entries by state and by how their context is known, then list the entries to review, each with\n"+
			"the fields to check against its diagram. Nothing is read from or written to a database.",
		"blunderdb document check releve.json",
		"blunderdb document check releve.json --format json")
	format := fs.String("format", "text", "Output format: text or json")
	path, err := documentFlags(fs, args)
	if err != nil {
		return err
	}
	r, err := readReleve(path)
	if err != nil {
		return err
	}
	s := document.Summarize(r)
	review := document.Review(r, document.ImportOptions{})
	if *format == "json" {
		return cli.printJSON(struct {
			document.Summary
			Review []document.ReviewItem `json:"review"`
		}{s, review.Items})
	}
	out := cli.stdout()
	fmt.Fprintf(out, "Document:   %s\n", s.Title)
	fmt.Fprintf(out, "Entries:    %d (sure %d, to verify %d, uncertain %d; verified %d)\n", s.Entries, s.Sure, s.ToVerify, s.Uncertain, s.Verified)
	printCertainties(out, s)
	fmt.Fprintf(out, "Positions:  %d distinct, %d repeated\n", s.Positions, s.Repeated)
	switch {
	case len(s.Unverified) == 0:
		fmt.Fprintln(out, "Unverified: none")
	case s.Complete > 0 && len(s.UnverifiedComplete) == 0:
		fmt.Fprintf(out, "Unverified: rank %s (import refused without --accept-complete or --force)\n", joinRanks(s.Unverified))
	case s.Complete > 0:
		fmt.Fprintf(out, "Unverified: rank %s (import refused without --force; rank %s with --accept-complete)\n", joinRanks(s.Unverified), joinRanks(s.UnverifiedComplete))
	default:
		fmt.Fprintf(out, "Unverified: rank %s (import refused without --force)\n", joinRanks(s.Unverified))
	}
	switch {
	case len(s.Fallback) > 0 && !slices.Equal(s.Fallback, s.FallbackComplete):
		fmt.Fprintf(out, "Fallback:   rank %s imported with --fallback under the context its position carries (rank %s with --fallback --accept-complete), the fields to check named in its reference\n", joinRanks(s.Fallback), joinRanks(s.FallbackComplete))
	case len(s.Fallback) > 0:
		fmt.Fprintf(out, "Fallback:   rank %s imported with --fallback under the context its position carries, the fields to check named in its reference\n", joinRanks(s.Fallback))
	case len(s.FallbackComplete) > 0:
		fmt.Fprintf(out, "Fallback:   rank %s imported with --fallback --accept-complete under the context its position carries, the fields to check named in its reference\n", joinRanks(s.FallbackComplete))
	}
	if len(review.Items) > 0 {
		fmt.Fprintln(out, "Review:")
		for _, it := range review.Items {
			fmt.Fprintf(out, "  rank %d, %s, %s: %s\n", it.Rank, it.Reference, it.State, it.Note)
		}
	}
	return nil
}

func (cli *CLI) runDocumentAdd(args []string) error {
	fs := cli.documentFileFlagSet("add", "<document|releve.json>",
		"Read the diagram printed in a zone of a page, one the analysis missed, with the same reader, and\n"+
			"insert it in the relevé at its place in the document: the ranks after it move down by one. The\n"+
			"zone is x,y,w,h, fractions of the page's width and height from its top left corner. Given a\n"+
			"document, the relevé kept beside it by the interface's verification sheet is the one changed;\n"+
			"given that relevé, its document is read beside it. The entry is to verify as any other; a zone\n"+
			"the reader cannot read is added with no position, to set with 'document verify --position'.\n"+
			"Nothing is written to a database.",
		"blunderdb document add book.pdf --page 40 --zone 0.52,0.10,0.40,0.28",
		"blunderdb document add book.pdf.releve.json --page 40 --zone 0.52,0.10,0.40,0.28")
	page := fs.Int("page", 0, "Page of the diagram, from 1 (required)")
	zone := fs.String("zone", "", "Zone of the diagram on its page: x,y,w,h, fractions of the page (required)")
	path, err := documentFileFlags(fs, args, "document or relevé")
	if err != nil {
		return err
	}
	if *page < 1 || *zone == "" {
		fs.Usage()
		return fmt.Errorf("missing --page or --zone")
	}
	var v [4]float64
	parts := strings.Split(*zone, ",")
	if len(parts) != 4 {
		return fmt.Errorf("--zone: %q is not x,y,w,h", *zone)
	}
	for i, f := range parts {
		if v[i], err = strconv.ParseFloat(strings.TrimSpace(f), 64); err != nil {
			return fmt.Errorf("--zone: %q is not a number", f)
		}
	}
	src := document.SourceFor(path)
	if src == "" {
		return fmt.Errorf("no document beside the relevé %s to read the zone from", path)
	}
	r, err := readReleve(path)
	if err != nil {
		return err
	}
	rank, err := document.AddDiagram(context.Background(), r, src, *page, document.Rect{X: v[0], Y: v[1], W: v[2], H: v[3]})
	if err != nil {
		return err
	}
	dst := document.ReleveFileFor(path)
	if err := document.WriteFile(dst, r); err != nil {
		return err
	}
	e := r.Entries[rank-1]
	fmt.Fprintf(cli.stdout(), "%s: rank %d added on page %d (%s), %d entries\n", dst, rank, e.Page, r.StateOf(e), len(r.Entries))
	return nil
}

func (cli *CLI) runDocumentVerify(args []string) error {
	fs := cli.documentFileFlagSet("verify", "<releve.json|document>",
		"Record that entries of a relevé were compared with their diagrams: they become verified, and an\n"+
			"import accepts them. --position replaces what was read by the correct XGID (one rank only);\n"+
			"--undo withdraws the verdict. Given a document rather than a relevé, the relevé kept beside it\n"+
			"by the interface's verification sheet is the one changed. --sampled records them validated by\n"+
			"sample with their family (imported, never counted as verified); --reject records them as no\n"+
			"position (a false detection, never imported). --replay, with --position, makes the correction a\n"+
			"rule when the field it changes is a doubt over a mark the reader kept (a figure on a stack, a\n"+
			"cube's face): the entries of the same doubt over the same mark are read again under it, that\n"+
			"field only, and stay to verify. --dice, --cube, --turn and --score set those context fields on\n"+
			"every entry named (XGID spelling), which become verified; with --to-verify they correct the\n"+
			"reading only, leave judged entries as they are and the others to verify. --pages names the\n"+
			"entries by the pages of their diagrams instead of --rank. Nothing is written to a database.",
		"blunderdb document verify releve.json --rank 12",
		"blunderdb document verify releve.json --rank 3,4,9",
		"blunderdb document verify book.pdf --rank 12 --position \"XGID=-b----E-C---eE---c-e----B-:0:0:1:52:0:0:0:5:10\"",
		"blunderdb document verify releve.json --rank 12 --undo",
		"blunderdb document verify releve.json --rank 20,21,22 --sampled",
		"blunderdb document verify book.pdf --rank 7 --reject",
		"blunderdb document verify book.pdf --rank 12 --position \"XGID=-b----E-C---eE---c-e----B-:0:0:1:52:0:0:0:5:10\" --replay",
		"blunderdb document verify book.pdf --rank 3,4,9 --dice 63 --cube 1:-1",
		"blunderdb document verify book.pdf --pages 120-148 --score 2:0:0:5 --to-verify")
	ranks := fs.String("rank", "", "Ranks of the entries, separated by commas (required)")
	position := fs.String("position", "", "The correct position of the entry, as an XGID")
	undo := fs.Bool("undo", false, "Withdraw the verdict: the entries are no longer verified, sampled or rejected")
	sampled := fs.Bool("sampled", false, "Record the entries validated by sample")
	reject := fs.Bool("reject", false, "Record the entries rejected: no position, never imported")
	replay := fs.Bool("replay", false, "Replay the correction given by --position on the entries of its family")
	pages := fs.String("pages", "", "Pages of the entries' diagrams, first-last, instead of --rank")
	var patch document.ContextPatch
	fs.StringVar(&patch.Dice, "dice", "", "Set the dice of the entries: two digits, 00 for none")
	fs.StringVar(&patch.Cube, "cube", "", "Set the cube of the entries: its value as a power of two and its owner (1 bottom, -1 top, 0 centred), as 1:-1")
	fs.StringVar(&patch.Turn, "turn", "", "Set the player on roll of the entries: 1 the bottom player, -1 the top one")
	fs.StringVar(&patch.Score, "score", "", "Set the score of the entries: bottom:top:crawford:length, length 0 for money play")
	toVerify := fs.Bool("to-verify", false, "With a context field, correct the reading only: the entries stay to verify")
	path, err := documentFileFlags(fs, args, "relevé or document")
	if err != nil {
		return err
	}
	if !patch.Empty() || *pages != "" {
		return cli.runDocumentContext(fs, path, *ranks, *pages, patch, !*toVerify)
	}
	var list []int
	for _, f := range strings.Split(*ranks, ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		n, err := strconv.Atoi(f)
		if err != nil || n < 1 {
			return fmt.Errorf("--rank: %q is not a rank", f)
		}
		list = append(list, n)
	}
	if len(list) == 0 {
		fs.Usage()
		return fmt.Errorf("missing --rank")
	}
	if *position != "" && len(list) != 1 {
		return fmt.Errorf("--position corrects one rank, not %d", len(list))
	}
	verdict := document.VerdictVerified
	n := 0
	for _, on := range []struct {
		set bool
		v   document.Verdict
	}{{*undo, document.VerdictNone}, {*sampled, document.VerdictSampled}, {*reject, document.VerdictRejected}} {
		if on.set {
			verdict = on.v
			n++
		}
	}
	if n > 1 {
		return fmt.Errorf("--undo, --sampled and --reject exclude one another")
	}
	if *position != "" && verdict != document.VerdictVerified {
		return fmt.Errorf("--position verifies the entry it corrects")
	}
	if *replay && *position == "" {
		return fmt.Errorf("--replay replays the correction given by --position")
	}
	r, err := readReleve(path)
	if err != nil {
		return err
	}
	var rp document.Replay
	if *replay {
		// Proposed before the correction is written: it compares the
		// correction with what was read.
		if rp, err = document.ProposeReplay(r, list[0], *position); err != nil {
			return err
		}
	}
	verdicts := make([]document.EntryVerdict, len(list))
	for i, k := range list {
		verdicts[i] = document.EntryVerdict{Rank: k, Verdict: verdict, Position: *position}
	}
	if err := document.SetVerdicts(r, verdicts); err != nil {
		return err
	}
	if err := document.ApplyReplay(r, rp.Changes); err != nil {
		return err
	}
	dst := document.ReleveFileFor(path)
	if err := document.WriteFile(dst, r); err != nil {
		return err
	}
	if *replay {
		if len(rp.Rules) == 0 {
			fmt.Fprintln(cli.stdout(), "Replay: the correction is not a doubt over a mark the reader kept; nothing replayed")
		} else {
			var ranks []int
			for _, c := range rp.Changes {
				ranks = append(ranks, c.Rank)
			}
			fmt.Fprintf(cli.stdout(), "Replay: %s; %d of the %d other entries of the family changed (%d without position, %d judged left as they are), to verify: %s\n",
				replayRules(rp.Rules), len(rp.Changes), rp.Family, rp.Unread, rp.Judged, joinRanks(ranks))
		}
	}
	s := document.Summarize(r)
	fmt.Fprintf(cli.stdout(), "%s: verified %d of %d entries, sampled %d, rejected %d (sure %d, to verify %d, uncertain %d)\n", dst, s.Verified, s.Entries, s.Sampled, s.Rejected, s.Sure, s.ToVerify, s.Uncertain)
	return nil
}

func (cli *CLI) runDocumentImport(args []string) error {
	fs := cli.documentFlagSet("import",
		"Import the positions of a relevé, in the document's order, into a collection named after\n"+
			"the document (its title, author and edition as description; each position's page and\n"+
			"label as a comment). An entry is sure when its checkers are and its context is certified:\n"+
			"read, or under the document's defaults once \"confirmed\" is set on them. An entry neither\n"+
			"sure nor verified refuses the import unless --force; --accept-complete accepts as a whole\n"+
			"the entries of 15 + 15 checkers read with no doubt whose context is certified; --fallback\n"+
			"imports, rather than refuse, the entries whose checkers are certified and whose context is\n"+
			"to verify, under the context their position carries, each reference naming the fields to\n"+
			"check against the diagram (the document's defaults confirmed). A refused import writes\n"+
			"nothing; --partial imports the accepted entries and leaves the others to verify. A rejected\n"+
			"entry is never imported. Importing the same relevé again adds only what was accepted since.",
		"blunderdb document import --db database.db releve.json",
		"blunderdb document import --db database.db releve.json --accept-complete",
		"blunderdb document import --db database.db releve.json --fallback",
		"blunderdb document import --db database.db releve.json --partial",
		"blunderdb document import --db database.db releve.json --collection \"My book\" --force")
	dbPath := fs.String("db", "", "Path to the database file (required)")
	collection := fs.String("collection", "", "Name of the collection (default: the document's title)")
	acceptComplete := fs.Bool("accept-complete", false, "Import the entries of 15 + 15 checkers read with no doubt whose context is certified")
	fallback := fs.Bool("fallback", false, "Import the entries whose checkers are certified and whose context is to verify, under the context their position carries")
	force := fs.Bool("force", false, "Import entries neither sure nor verified")
	partial := fs.Bool("partial", false, "Import the accepted entries and leave the others to verify, rather than refuse")
	format := fs.String("format", "text", "Output format: text or json")
	path, err := documentFlags(fs, args)
	if err != nil {
		return err
	}
	if *dbPath == "" {
		fs.Usage()
		return fmt.Errorf("missing required flag: --db")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := cli.initDatabase(*dbPath); err != nil {
		return err
	}
	res, err := cli.db.ImportDocumentReleve(string(data), *collection, *acceptComplete, *fallback, *force, *partial)
	if err != nil {
		return err
	}
	if *format == "json" {
		return cli.printJSON(res)
	}
	out := cli.stdout()
	verb := "Updated"
	if res.CreatedCollection {
		verb = "Created"
	}
	fmt.Fprintf(out, "%s collection %q (id %d)\n", verb, res.Collection, res.CollectionID)
	fmt.Fprintf(out, "Entries: %d, distinct positions: %d (%d new in the library), added to the collection: %d, repeated: %d\n",
		res.Entries, res.Positions, res.NewPositions, res.Added, res.Repeated)
	if res.Complete > 0 {
		fmt.Fprintf(out, "Complete: %d entries of 15 + 15 checkers read with no doubt\n", res.Complete)
	}
	if res.Fallback > 0 {
		fmt.Fprintf(out, "Fallback: %d entries under the context their position carries, the fields to check named in their reference\n", res.Fallback)
	}
	if res.Forced > 0 {
		fmt.Fprintf(out, "Forced: %d entries neither sure nor verified\n", res.Forced)
	}
	if res.Left > 0 {
		fmt.Fprintf(out, "Left: %d entries to verify, imported by a later import of the same relevé\n", res.Left)
	}
	if res.Rejected > 0 {
		fmt.Fprintf(out, "Rejected: %d entries, never imported\n", res.Rejected)
	}
	return nil
}

// runDocumentContext sets context fields on entries named by rank or by
// the pages of their diagrams (document verify --dice/--cube/--turn/--score).
func (cli *CLI) runDocumentContext(fs *flag.FlagSet, path, ranks, pages string, patch document.ContextPatch, verified bool) error {
	if patch.Empty() {
		fs.Usage()
		return fmt.Errorf("--pages names the entries a context field is set on: give --dice, --cube, --turn or --score")
	}
	if (ranks == "") == (pages == "") {
		return fmt.Errorf("give --rank or --pages, not both")
	}
	r, err := readReleve(path)
	if err != nil {
		return err
	}
	var list []int
	if pages != "" {
		a, b, ok := strings.Cut(pages, "-")
		first, err1 := strconv.Atoi(strings.TrimSpace(a))
		last, err2 := strconv.Atoi(strings.TrimSpace(b))
		if !ok || err1 != nil || err2 != nil || first < 1 || last < first {
			return fmt.Errorf("--pages: %q is not first-last", pages)
		}
		list = document.RanksOnPages(r, first, last)
	} else {
		for _, f := range strings.Split(ranks, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil || n < 1 {
				return fmt.Errorf("--rank: %q is not a rank", f)
			}
			list = append(list, n)
		}
	}
	changed, err := document.SetContext(r, list, patch, verified)
	if err != nil {
		return err
	}
	dst := document.ReleveFileFor(path)
	if err := document.WriteFile(dst, r); err != nil {
		return err
	}
	state := "verified"
	if !verified {
		state = "to verify"
	}
	fmt.Fprintf(cli.stdout(), "%s: context set on %d of %d entries, %s: %s\n", dst, len(changed), len(list), state, joinRanks(changed))
	return nil
}

func joinRanks(ranks []int) string {
	s := make([]string, len(ranks))
	for i, r := range ranks {
		s[i] = fmt.Sprint(r)
	}
	return strings.Join(s, ", ")
}

// replayRules says what a replay's rules set: "cube 2:1", "figure 6".
func replayRules(rules []document.ReplayRule) string {
	parts := make([]string, len(rules))
	for i, r := range rules {
		if r.Field == "point" {
			parts[i] = "figure " + r.Value
		} else {
			parts[i] = r.Field + " " + r.Value
		}
	}
	return strings.Join(parts, ", ")
}
