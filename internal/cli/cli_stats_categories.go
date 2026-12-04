package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

func (cli *CLI) runStatsCategories(args []string) error {
	fs := flag.NewFlagSet("stats categories", flag.ContinueOnError)
	dbPath := fs.String("db", "", "Path to the database file (required)")
	player := fs.String("player", "", "Only this player's decisions")
	tournament := fs.String("tournament", "", "Filter by tournament IDs, comma-separated")
	from := fs.String("from", "", "Start date filter YYYY-MM-DD")
	to := fs.String("to", "", "End date filter YYYY-MM-DD")
	decisionType := fs.String("decision-type", "all", "Decision type: all, checker, or cube")
	plan := fs.String("plan", "", "Only this plan of play: race, bearin, holding, mutualholding, backgame or crunch")
	groupBy := fs.String("group-by", "fam", "Groups listed: fam (structure x theme), st, phase, pip, cell (structure x pips) or theme")
	showHidden := fs.Bool("hidden", false, "Also list the groups hidden by default (theme precision or errors too low)")
	limit := fs.Int("limit", 20, "Maximum number of groups shown (text only; 0 = all)")
	positions := fs.String("positions", "", "Print the position ids of this group key (e.g. \"fam:h1s0|checker:blots\") instead")
	errorsOnly := fs.Bool("errors", false, "With --positions: the group's errors only, not every decision it is counted over")
	format := fs.String("format", "text", "Output format: text or json")
	fs.Usage = func() {
		fmt.Fprintln(cli.stdout(), "Usage: blunderdb stats categories --db <file> [options]")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Place the filter's decisions by criteria read on the board: the structure")
		fmt.Fprintln(cli.stdout(), "(opening, a checker on the bar, anchors held x suffered, race, bear-off) and")
		fmt.Fprintln(cli.stdout(), "the pip gap, crossed with the theme of each error. A theme shows its measured")
		fmt.Fprintf(cli.stdout(), "precision; a group is hidden below %.0f%% precision or %d errors.\n",
			100*storage.CategoryMinPrecision, storage.StudyPlanMinErrors)
		fmt.Fprintln(cli.stdout(), "Excess compares the group to the library's PR there, scaled to the player's")
		fmt.Fprintln(cli.stdout(), "level, in PR points of the player's total.")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Options:")
		fs.PrintDefaults()
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Examples:")
		fmt.Fprintln(cli.stdout(), "  blunderdb stats categories --db database.db --player \"Alice\"")
		fmt.Fprintln(cli.stdout(), "  blunderdb stats categories --db database.db --player \"Alice\" --group-by cell --format json")
		fmt.Fprintln(cli.stdout(), "  blunderdb stats categories --db database.db --player \"Alice\" --positions \"st:bar_self\" --errors")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" {
		fs.Usage()
		return fmt.Errorf("missing required flag: --db")
	}
	axes := []string{storage.CategoryAxisFamily, storage.CategoryAxisStructure, storage.CategoryAxisPhase,
		storage.CategoryAxisPip, storage.CategoryAxisCell, storage.CategoryAxisTheme}
	if !slices.Contains(axes, *groupBy) {
		return fmt.Errorf("invalid --group-by %q: want one of %s", *groupBy, strings.Join(axes, ", "))
	}
	filter, err := buildStatsFilter(*player, *tournament, *from, *to, *decisionType)
	if err != nil {
		return err
	}
	if err := cli.initDatabase(*dbPath); err != nil {
		return err
	}
	if *positions != "" {
		ids, err := cli.db.CategoryPositionIDs(filter, *plan, *positions, *errorsOnly)
		if err != nil {
			return fmt.Errorf("category positions: %w", err)
		}
		return cli.printIDs(ids, *format)
	}
	textOutput := strings.ToLower(*format) != "json"
	var res *storage.CategoryStats
	err = withInterruptibleContext(func() {
		if textOutput {
			fmt.Fprintln(cli.stdout(), "\nCancelling...")
		}
	}, func(ctx context.Context) error {
		var err error
		// A command prints once: it waits for the library's reference.
		res, err = cli.db.ComputeCategoryStatsCtx(ctx, filter, *plan, true)
		return err
	})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return fmt.Errorf("stats cancelled")
		}
		return fmt.Errorf("categories: %w", err)
	}
	if !textOutput {
		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal categories: %w", err)
		}
		fmt.Fprintln(cli.stdout(), string(data))
		return nil
	}
	cli.printCategories(res, *groupBy, *showHidden, *limit)
	return nil
}

func (cli *CLI) printIDs(ids []int64, format string) error {
	if strings.ToLower(format) == "json" {
		data, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		fmt.Fprintln(cli.stdout(), string(data))
		return nil
	}
	for _, id := range ids {
		fmt.Fprintln(cli.stdout(), id)
	}
	return nil
}

func (cli *CLI) printCategories(res *storage.CategoryStats, axis string, showHidden bool, limit int) {
	out := cli.stdout()
	fmt.Fprintf(out, "Decisions: %d  PR: %.2f  Library PR: %.2f (%d decisions)  Level ratio: %.2f\n",
		res.NumDecisions, res.PR, res.BasePR, res.BaseDecisions, res.Ratio)
	if res.Trend.Matches >= 2 {
		last := res.Matches[len(res.Matches)-1]
		fmt.Fprintf(out, "Rolling PR (%d matches): %.2f  Trend over %d matches: %+.3f PR/week\n",
			storage.CategoryRollingMatches, last.RollingPR, res.Trend.Matches, res.Trend.SlopePerWeek)
	}
	fmt.Fprintln(out)
	fmt.Fprintf(out, "%-4s %-36s %7s %9s %7s %13s %8s  %s\n", "#", "Group", "Errors", "Decisions", "PR", "In play", "Excess", "Precision")
	shown, hidden := 0, 0
	for _, g := range res.Groups {
		if g.Axis != axis {
			continue
		}
		if len(g.Hidden) > 0 && !showHidden {
			hidden++
			continue
		}
		if limit > 0 && shown >= limit {
			continue
		}
		shown++
		excess := "-"
		if g.Excess != nil {
			excess = fmt.Sprintf("%+.3f", *g.Excess)
		}
		prec := "exact"
		if !g.Precision.Exact {
			prec = fmt.Sprintf("%.0f%% (%.0f%% doubtful)", 100*g.Precision.Precision, 100*g.Precision.Doubtful)
		}
		if len(g.Hidden) > 0 {
			prec += " hidden: " + strings.Join(g.Hidden, ", ")
		}
		fmt.Fprintf(out, "%-4d %-36s %7d %9d %7.2f %6.2f ±%5.2f %8s  %s\n", shown, strings.TrimPrefix(g.Key, axis+":"),
			g.Errors, g.Decisions, g.PR, g.Contribution, g.CI, excess, prec)
	}
	if hidden > 0 {
		fmt.Fprintf(out, "\n%d hidden (theme precision under %.0f%% or fewer than %d errors): --hidden lists them.\n",
			hidden, 100*res.MinPrecision, res.MinErrors)
	}
}
