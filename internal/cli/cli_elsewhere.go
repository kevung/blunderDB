package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// runElsewhere is `blunderdb elsewhere`: one board looked up by its Zobrist
// hash in other database files, judged with the thresholds and match equity
// table of --db (ADR-0103), or one match, tournament, collection, lesson or deck of
// --db looked up by the key a copy merges it on (storage.ElsewhereObject).
// The daemon serves the same reads, across tenants, as
// /v1/across.positionElsewhere and /v1/across.objectElsewhere.
func (cli *CLI) runElsewhere(args []string) error {
	fs := flag.NewFlagSet("elsewhere", flag.ContinueOnError)
	dbPath := fs.String("db", "", "Database the board is judged from: its thresholds and match equity table (required)")
	var others moveList
	fs.Var(&others, "other", "Another database file to look in (repeatable, at least one)")
	position := fs.Int64("position", 0, "The board, as a position id of --db")
	xgid := fs.String("xgid", "", "The board, as an XGID, OGID or ArkID")
	zobrist := fs.String("zobrist", "", "The board, as its Zobrist hash (decimal); neighbours are then ranked only where it is held")
	match := fs.Int64("match", 0, "Instead of a board: a match id of --db, found elsewhere by its fingerprint")
	tournament := fs.Int64("tournament", 0, "Instead of a board: a tournament id of --db, found elsewhere by its name")
	collection := fs.Int64("collection", 0, "Instead of a board: a collection id of --db, found elsewhere by its name")
	lesson := fs.Int64("lesson", 0, "Instead of a board: a lesson id of --db, found elsewhere by its name")
	deck := fs.Int64("deck", 0, "Instead of a board: an Anki deck id of --db, found elsewhere by its name")
	neighbours := fs.Int("neighbours", storage.ElsewhereDefaultNeighbours, fmt.Sprintf("Nearest boards listed per database (0: none, at most %d)", storage.ElsewhereMaxNeighbours))
	maxDistance := fs.Int("max-distance", 0, "Leave out neighbours more than this many plays away (0: two, the most served; beyond, refused)")
	format := fs.String("format", "text", "Output format: text or json")
	fs.Usage = func() {
		fmt.Fprintln(cli.stdout(), "Usage: blunderdb elsewhere --db <file> --other <file> [--other <file>...] (--position <id> | --xgid <XGID> | --zobrist <hash> | --match <id> | --tournament <id> | --collection <id> | --lesson <id> | --deck <id>) [options]")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "What other databases know of one board: their analysis, their comments, the")
		fmt.Fprintln(cli.stdout(), "matches where it was played and how, and their boards nearest to it. A play's")
		fmt.Fprintln(cli.stdout(), "cost is judged with the error and blunder thresholds of --db; an analysis")
		fmt.Fprintln(cli.stdout(), "valued with another match equity table than the one of --db is flagged, and")
		fmt.Fprintln(cli.stdout(), "its match-play costs are shown but not judged. The other files are opened")
		fmt.Fprintln(cli.stdout(), "read-only: nothing is written to any of them, and a file in a read-only folder")
		fmt.Fprintln(cli.stdout(), "is read as it stands. A file that cannot be read is reported and skipped; the")
		fmt.Fprintln(cli.stdout(), "others answer, and the command fails only when none could be read.")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "With --match, --tournament, --collection, --lesson or --deck, it says instead")
		fmt.Fprintln(cli.stdout(), "whether each other database holds that object of --db, under the key a copy")
		fmt.Fprintln(cli.stdout(), "merges it on: a match by its fingerprint (the same match imported from")
		fmt.Fprintln(cli.stdout(), "another format included), a tournament, a collection, a lesson or an Anki")
		fmt.Fprintln(cli.stdout(), "deck by its name; and what the one it holds contains (games, matches,")
		fmt.Fprintln(cli.stdout(), "positions, steps, cards).")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Options:")
		fs.PrintDefaults()
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Examples:")
		fmt.Fprintln(cli.stdout(), "  blunderdb elsewhere --db mine.db --other club.db --position 412")
		fmt.Fprintln(cli.stdout(), "  blunderdb elsewhere --db mine.db --other a.db --other b.db --xgid \"XGID=-b----E-C---eE---c-e----B-:0:0:1:52:0:0:0:0:10\"")
		fmt.Fprintln(cli.stdout(), "  blunderdb elsewhere --db mine.db --other club.db --zobrist 1234567890 --format json")
		fmt.Fprintln(cli.stdout(), "  blunderdb elsewhere --db mine.db --other club.db --tournament 3")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" {
		fs.Usage()
		return fmt.Errorf("missing required flag: --db")
	}
	if len(others) == 0 {
		return fmt.Errorf("missing required flag: --other")
	}
	given := 0
	objects := []struct {
		kind string
		id   int64
	}{{storage.ObjectMatch, *match}, {storage.ObjectTournament, *tournament}, {storage.ObjectCollection, *collection}, {storage.ObjectLesson, *lesson}, {storage.ObjectDeck, *deck}}
	var object struct {
		kind string
		id   int64
	}
	for _, set := range []bool{*position != 0, *xgid != "", *zobrist != ""} {
		if set {
			given++
		}
	}
	for _, o := range objects {
		if o.id != 0 {
			given++
			object = o
		}
	}
	if given != 1 {
		return fmt.Errorf("name the board with exactly one of --position, --xgid or --zobrist, or the object with one of --match, --tournament, --collection, --lesson or --deck")
	}
	if *neighbours < 0 || *neighbours > storage.ElsewhereMaxNeighbours {
		return fmt.Errorf("--neighbours must be between 0 and %d", storage.ElsewhereMaxNeighbours)
	}
	if f := strings.ToLower(*format); f != "text" && f != "json" {
		return fmt.Errorf("unknown format: %s (must be 'text' or 'json')", *format)
	}

	if err := cli.initDatabase(*dbPath); err != nil {
		return err
	}
	here, _ := database.CurrentStore(cli.db)
	if here == nil {
		return fmt.Errorf("no database open")
	}
	ctx := context.Background()
	if object.id != 0 {
		return cli.elsewhereObject(ctx, here, object.kind, object.id, others, strings.ToLower(*format) == "json")
	}
	q := storage.ElsewhereQuery{Neighbours: *neighbours, MaxDistance: *maxDistance}
	if *neighbours == 0 {
		q.Neighbours = -1
	}
	switch {
	case *position != 0:
		p, err := here.Positions().Load(ctx, "", *position)
		if err != nil {
			return fmt.Errorf("position %d: %w", *position, err)
		}
		q.Target = p
	case *xgid != "":
		p, err := domain.DecodePositionID(*xgid)
		if err != nil {
			return fmt.Errorf("--xgid: %w", err)
		}
		q.Target = &p
	default:
		z, err := strconv.ParseUint(*zobrist, 10, 64)
		if err != nil {
			return fmt.Errorf("--zobrist: %w", err)
		}
		q.Zobrist = z
	}
	judge, err := storage.JudgeOf(ctx, here, "")
	if err != nil {
		return err
	}

	// A file that cannot be read is reported and skipped: the others answer.
	unread := map[string]error{}
	sources := make([]storage.Source, 0, len(others))
	for _, path := range others {
		st, err := openReadOnly(ctx, path)
		if err != nil {
			unread[path] = err
			continue
		}
		defer st.Close()
		sources = append(sources, storage.Source{Name: path, Storage: st})
	}
	if len(sources) == 0 {
		msgs := make([]string, 0, len(others))
		for _, path := range others {
			msgs = append(msgs, unread[path].Error())
		}
		return errors.New(strings.Join(msgs, "\n"))
	}
	found, err := storage.Elsewhere(ctx, sources, q, judge)
	if err != nil {
		return err
	}
	byFile := map[string]storage.ElsewhereReport{}
	for _, r := range found {
		byFile[r.Tenant] = r.Item
	}
	if q.Target != nil {
		q.Zobrist = storage.ZobristOf(q.Target)
	}
	if strings.ToLower(*format) == "json" {
		type fileReport struct {
			File  string `json:"file"`
			Error string `json:"error,omitempty"`
			storage.ElsewhereReport
		}
		out := struct {
			Zobrist uint64        `json:"zobrist"`
			Judge   storage.Judge `json:"judge"`
			Results []fileReport  `json:"results"`
		}{Zobrist: q.Zobrist, Judge: judge, Results: make([]fileReport, 0, len(others))}
		for _, path := range others {
			if err, bad := unread[path]; bad {
				out.Results = append(out.Results, fileReport{File: path, Error: err.Error(), ElsewhereReport: storage.ElsewhereReport{Comments: []*domain.CommentEntry{}, Plays: []storage.ElsewherePlay{}, Neighbours: []storage.ElsewhereNeighbour{}}})
				continue
			}
			out.Results = append(out.Results, fileReport{File: path, ElsewhereReport: byFile[path]})
		}
		return cli.printJSON(out)
	}
	cli.printElsewhere(q.Zobrist, judge, others, byFile, unread)
	return nil
}

// elsewhereObject prints whether each file of others holds object id of kind
// of here, under the key a copy merges it on.
func (cli *CLI) elsewhereObject(ctx context.Context, here storage.Storage, kind string, id int64, others []string, asJSON bool) error {
	q, err := storage.ObjectKey(ctx, here, "", kind, id)
	if err != nil {
		return fmt.Errorf("%s %d: %w", kind, id, err)
	}
	unread := map[string]error{}
	sources := make([]storage.Source, 0, len(others))
	for _, path := range others {
		st, err := openReadOnly(ctx, path)
		if err != nil {
			unread[path] = err
			continue
		}
		defer st.Close()
		sources = append(sources, storage.Source{Name: path, Storage: st})
	}
	if len(sources) == 0 {
		msgs := make([]string, 0, len(others))
		for _, path := range others {
			msgs = append(msgs, unread[path].Error())
		}
		return errors.New(strings.Join(msgs, "\n"))
	}
	found, err := storage.ElsewhereObject(ctx, sources, q)
	if err != nil {
		return err
	}
	byFile := map[string]storage.ObjectPresence{}
	for _, r := range found {
		byFile[r.Tenant] = r.Item
	}
	type fileReport struct {
		File  string `json:"file"`
		Error string `json:"error,omitempty"`
		storage.ObjectPresence
	}
	results := make([]fileReport, 0, len(others))
	for _, path := range others {
		if err, bad := unread[path]; bad {
			results = append(results, fileReport{File: path, Error: err.Error()})
			continue
		}
		results = append(results, fileReport{File: path, ObjectPresence: byFile[path]})
	}
	if asJSON {
		return cli.printJSON(struct {
			Query   storage.ObjectQuery `json:"query"`
			Results []fileReport        `json:"results"`
		}{q, results})
	}
	label := q.Name
	if kind == storage.ObjectMatch {
		label = fmt.Sprintf("%d", id)
	}
	fmt.Fprintf(cli.stdout(), "%s %s\n", kind, label)
	w := tabwriter.NewWriter(cli.stdout(), 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "FILE\tHELD\tID\tCONTAINS")
	for _, r := range results {
		switch {
		case r.Error != "":
			fmt.Fprintf(w, "%s\tunreadable: %s\t\t\n", r.File, r.Error)
		case r.ID == 0:
			fmt.Fprintf(w, "%s\tno\t\t\n", r.File)
		default:
			fmt.Fprintf(w, "%s\tyes\t%d\t%d\n", r.File, r.ID, r.Count)
		}
	}
	return w.Flush()
}

// openReadOnly opens another database file without writing to it: it must
// exist and be at the current schema, since a migration is a write.
func openReadOnly(ctx context.Context, path string) (*sqlite.Storage, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	st, err := sqlite.OpenReadOnly(ctx, path)
	if err != nil {
		return nil, err
	}
	v, err := st.Version(ctx)
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := schemaReadable(path, v); err != nil {
		st.Close()
		return nil, err
	}
	return st, nil
}

// schemaReadable refuses a file at another schema than this blunderDB's, and
// says which side has to move.
func schemaReadable(path, version string) error {
	cmp, err := database.CompareVersions(version, domain.DatabaseVersion)
	switch {
	case err != nil:
		return fmt.Errorf("%s: unreadable database version %q: %w", path, version, err)
	case cmp < 0:
		return fmt.Errorf("%s: database version %s is older than %s: open it once with blunderDB to upgrade it", path, version, domain.DatabaseVersion)
	case cmp > 0:
		return fmt.Errorf("%s: database version %s is newer than %s: update blunderDB to read it", path, version, domain.DatabaseVersion)
	}
	return nil
}

func (cli *CLI) printElsewhere(zobrist uint64, judge storage.Judge, files []string, reports map[string]storage.ElsewhereReport, unread map[string]error) {
	fmt.Fprintf(cli.stdout(), "Board %d, judged at error >= %d mp, blunder >= %d mp\n",
		zobrist, judge.Settings.ErrorThresholdMP, judge.Settings.BlunderThresholdMP)
	for _, file := range files {
		fmt.Fprintln(cli.stdout())
		fmt.Fprintf(cli.stdout(), "== %s\n", file)
		if err, bad := unread[file]; bad {
			fmt.Fprintf(cli.stdout(), "Not read: %v\n", err)
			continue
		}
		rep := reports[file]
		if rep.PositionID == 0 {
			fmt.Fprintln(cli.stdout(), "Not held.")
		} else {
			fmt.Fprintf(cli.stdout(), "Position %d", rep.PositionID)
			switch {
			case rep.Analysis == nil:
				fmt.Fprint(cli.stdout(), ", no analysis")
			case rep.OtherMET:
				name := rep.METName
				if name == "" {
					name = "built-in"
				}
				fmt.Fprintf(cli.stdout(), ", analysed with another match equity table (%s)", name)
			default:
				fmt.Fprint(cli.stdout(), ", analysed")
			}
			fmt.Fprintln(cli.stdout())
			for _, c := range rep.Comments {
				author := c.Author
				if author == "" {
					author = "-"
				}
				fmt.Fprintf(cli.stdout(), "  comment (%s): %s\n", author, strings.ReplaceAll(c.Text, "\n", " "))
			}
			if len(rep.Plays) > 0 {
				w := tabwriter.NewWriter(cli.stdout(), 0, 0, 2, ' ', 0)
				fmt.Fprintln(w, "  Match\tPlayers\tLength\tDate\tPlayed\tError (mp)\tVerdict")
				for _, p := range rep.Plays {
					cost := "-"
					if p.ErrorMP != nil {
						cost = strconv.Itoa(int(*p.ErrorMP))
					}
					fmt.Fprintf(w, "  %d\t%s - %s\t%d\t%s\t%s\t%s\t%s\n", p.MatchID, p.Player1, p.Player2, p.MatchLength, p.MatchDate, p.Played, cost, p.Verdict)
				}
				w.Flush()
			}
			if rep.PlaysTruncated {
				fmt.Fprintf(cli.stdout(), "  %d of %d matches shown, the latest imported\n", len(uniqueMatches(rep.Plays)), rep.MatchesTotal)
			}
		}
		if len(rep.Neighbours) > 0 {
			fmt.Fprintln(cli.stdout(), "  Nearest boards:")
			for _, n := range rep.Neighbours {
				fmt.Fprintf(cli.stdout(), "    position %d at %d play(s) (%s)\n", n.Position.ID, n.Distance, domain.EncodeXGID(&n.Position))
			}
		}
	}
}

func uniqueMatches(plays []storage.ElsewherePlay) map[int64]bool {
	out := map[int64]bool{}
	for _, p := range plays {
		out[p.MatchID] = true
	}
	return out
}
