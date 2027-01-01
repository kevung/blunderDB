package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// runMatchVideo is `match video`: the match sheet's video fields — the file or
// source, the internet link played when the file is missing, and the match's
// interval in the media — through the same SetMatchVideo as the GUI and the
// daemon's matches.setVideo. A flag left out keeps that part.
func (cli *CLI) runMatchVideo(args []string) error {
	fs := flag.NewFlagSet("match video", flag.ContinueOnError)
	dbPath := fs.String("db", "", "Path to the database file (required)")
	matchID := fs.Int64("id", 0, "Match ID (required)")
	source := fs.String("source", "", "Local video file, or an http(s) URL (\"\" detaches it)")
	link := fs.String("url", "", "Internet link played when the local file is missing (\"\" detaches it)")
	start := fs.String("start", "", "Where the match begins in the video: seconds, m:ss or h:mm:ss (\"\" for the video's start)")
	end := fs.String("end", "", "Where the match ends in the video: seconds, m:ss or h:mm:ss (\"\" for the video's end)")
	detach := fs.Bool("clear", false, "Detach the whole video: source, link and interval")
	fs.Usage = func() {
		fmt.Fprintln(cli.stdout(), "Usage: blunderdb match video --db FILE --id N [--source S] [--url U] [--start T] [--end T] [--clear]")
		fmt.Fprintln(cli.stdout(), "")
		fmt.Fprintln(cli.stdout(), "Shows, then sets, the video of a match. Without a setting flag it prints")
		fmt.Fprintln(cli.stdout(), "the video as JSON. A flag left out keeps that part.")
		fmt.Fprintln(cli.stdout(), "")
		fmt.Fprintln(cli.stdout(), "Options:")
		fs.PrintDefaults()
		fmt.Fprintln(cli.stdout(), "")
		fmt.Fprintln(cli.stdout(), "Examples:")
		fmt.Fprintln(cli.stdout(), "  blunderdb match video --db base.db --id 42 --url https://youtu.be/dQw4w9WgXcQ")
		fmt.Fprintln(cli.stdout(), "  blunderdb match video --db base.db --id 42 --start 2:15 --end 1:04:30")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" || *matchID <= 0 {
		fs.Usage()
		return fmt.Errorf("usage: blunderdb match video --db FILE --id N [options]")
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if err := cli.initDatabase(*dbPath); err != nil {
		return err
	}
	m, err := cli.db.GetMatchByID(*matchID)
	if err != nil {
		return err
	}
	v := m.Video()
	if *detach {
		v = domain.MatchVideo{}
	}
	if given["source"] {
		v.Source = *source
	}
	if given["url"] {
		v.URL = *link
	}
	for _, b := range []struct {
		name string
		text string
		into **int64
	}{{"start", *start, &v.StartMS}, {"end", *end, &v.EndMS}} {
		if !given[b.name] {
			continue
		}
		ms, err := parseVideoInstant(b.text)
		if err != nil {
			return fmt.Errorf("--%s: %w", b.name, err)
		}
		*b.into = ms
	}
	if len(given) > 2 {
		if err := cli.db.SetMatchVideo(*matchID, v); err != nil {
			return err
		}
	}
	return json.NewEncoder(cli.stdout()).Encode(v.Trimmed())
}

// parseVideoInstant reads seconds, m:ss or h:mm:ss as milliseconds; "" is
// none.
func parseVideoInstant(text string) (*int64, error) {
	t := strings.TrimSpace(text)
	if t == "" {
		return nil, nil
	}
	parts := strings.Split(t, ":")
	if len(parts) > 3 {
		return nil, fmt.Errorf("%q: seconds, m:ss or h:mm:ss", text)
	}
	var total int64
	for i, p := range parts {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n < 0 || (i > 0 && n >= 60) {
			return nil, fmt.Errorf("%q: seconds, m:ss or h:mm:ss", text)
		}
		total = total*60 + n
	}
	ms := total * 1000
	return &ms, nil
}
