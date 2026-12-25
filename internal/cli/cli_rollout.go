package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
)

// moveList collects a repeatable --move flag.
type moveList []string

func (m *moveList) String() string { return strings.Join(*m, "; ") }
func (m *moveList) Set(v string) error {
	*m = append(*m, v)
	return nil
}

// runRollout handles the rollout command: one position given as an XGID or
// OGID, rolled out by pkg/blunderdb/engine/rollout. Pure computation, no
// database: nothing is stored.
func (cli *CLI) runRollout(args []string) error {
	cmd := flag.NewFlagSet("rollout", flag.ContinueOnError)

	format := cmd.String("format", "text", "Output format: text, json")
	preset := cmd.String("preset", "fast", "Starting settings, both at 0 ply: fast (216 games, truncated at 7) or standard (1296 games, truncated at 11); the flags below override it, --ply plays deeper")
	engineName := cmd.String("engine", "", "Engine that plays the games: gammonNet (default) or Grebe")
	games := cmd.Int("games", 0, "Most games per candidate (0 = the preset's)")
	minGames := cmd.Int("min-games", -1, "Games before the JSD rule may stop a candidate (-1 = the preset's)")
	truncation := cmd.Int("truncation", -1, "Half-moves per game before the engine values it; 0 plays to the end (-1 = the preset's)")
	jsd := cmd.Float64("jsd", -1, "Stop a candidate when its gap to the best reaches this many standard deviations; 0 never stops early (-1 = the preset's)")
	ply := cmd.Int("ply", -1, "Depth of the plays, cube actions and leaves inside the games, 0 to 4 with gammonNet, 0 to 2 with Grebe, whose cube actions and leaves take at least 1 (-1 = the preset's)")
	candidates := cmd.Int("candidates", 0, "Plays rolled out when no --move is given, best first at max(--ply, 2) (0 = the preset's)")
	seed := cmd.Uint64("seed", rollout.DefaultSeed, "Dice seed: the same seed gives the same numbers")
	jobs := cmd.Int("jobs", 0, "Games played at once (0 = one per core); never changes the numbers")
	var moves moveList
	cmd.Var(&moves, "move", "A play to roll out, in blunderDB notation (repeatable)")
	dbPath := cmd.String("db", "", "Database to read the position from (with --id)")
	positionID := cmd.Int64("id", 0, "Position of --db to roll out, in place of an XGID, OGID or ArkID")
	store := cmd.Bool("store", false, "Write the finished rollout on the position of --db, beside its analysis (never replacing it)")
	listStored := cmd.Bool("list", false, "Print the rollouts stored on the position of --db instead of rolling it out")

	cmd.Usage = func() {
		fmt.Fprintln(cli.stdout(), "Usage: blunderdb rollout [options] <XGID|OGID|ArkID>")
		fmt.Fprintln(cli.stdout(), "       blunderdb rollout --db <file> --id <position> [--store] [options]")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Roll a position out with gammonNet or Grebe: its plays when it has dice,")
		fmt.Fprintln(cli.stdout(), "its cube decision otherwise. Each candidate plays the same dice; the luck")
		fmt.Fprintln(cli.stdout(), "of every roll is taken out of each game (variance reduction); the first two")
		fmt.Fprintln(cli.stdout(), "rolls are stratified; a game stops where the two-sided bearoff table")
		fmt.Fprintln(cli.stdout(), "covers it. The cube is played inside the games (cubeful): trust the")
		fmt.Fprintln(cli.stdout(), "ranking more than the absolute equity.")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Equities are money points per unit of the position's cube, or normalised")
		fmt.Fprintln(cli.stdout(), "equity at a match score. Ctrl-C prints what the games finished so far")
		fmt.Fprintln(cli.stdout(), "concluded. With --store, a finished rollout is written on the position as a")
		fmt.Fprintln(cli.stdout(), "second analysis with its own settings, beside the imported or evaluated one;")
		fmt.Fprintln(cli.stdout(), "an interrupted rollout is never stored. Of two rollouts with the same")
		fmt.Fprintln(cli.stdout(), "settings, the one with more games is kept (a tie keeps the newer).")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Options:")
		cmd.PrintDefaults()
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Examples:")
		fmt.Fprintln(cli.stdout(), "  blunderdb rollout 'XGID=-b----E-C---eE---c-e----B-:0:0:1:31:0:0:0:0:10'")
		fmt.Fprintln(cli.stdout(), "  blunderdb rollout --move '8/5 6/5' --move '24/23 13/10' '<XGID>'")
		fmt.Fprintln(cli.stdout(), "  blunderdb rollout --preset standard --format json '<XGID>'")
		fmt.Fprintln(cli.stdout(), "  blunderdb rollout --engine Grebe --preset standard '<XGID>'")
		fmt.Fprintln(cli.stdout(), "  blunderdb rollout --games 648 --truncation 0 --ply 1 '<XGID>'")
		fmt.Fprintln(cli.stdout(), "  blunderdb rollout --db library.db --id 42 --preset standard --store")
		fmt.Fprintln(cli.stdout(), "  blunderdb rollout --db library.db --id 42 --list")
	}

	if err := cmd.Parse(args); err != nil {
		return err
	}
	fromDB := *positionID != 0
	switch {
	case fromDB && *dbPath == "":
		return fmt.Errorf("--id names a position of --db: give the database")
	case fromDB && cmd.NArg() != 0:
		return fmt.Errorf("--id and an XGID/OGID argument both name the position: give one")
	case (*store || *listStored) && !fromDB:
		return fmt.Errorf("--store and --list need a position of the database: give --db and --id")
	case *store && *listStored:
		return fmt.Errorf("--list reads what is stored and rolls nothing out: drop --store")
	case !fromDB && cmd.NArg() != 1:
		cmd.Usage()
		return fmt.Errorf("expected exactly one XGID, OGID or ArkID argument")
	}
	if *format != "text" && *format != "json" {
		return fmt.Errorf("unknown format %q (text, json)", *format)
	}

	s, ok := rollout.Preset(*preset)
	if !ok {
		return fmt.Errorf("unknown preset %q (fast, standard)", *preset)
	}
	if *games > 0 {
		s.MaxGames = *games
		s.MinGames = min(s.MinGames, s.MaxGames)
	}
	if *minGames >= 0 {
		s.MinGames = *minGames
	}
	if *truncation >= 0 {
		s.Truncation = *truncation
	}
	if *jsd >= 0 {
		s.JSDLimit = *jsd
	}
	if *ply >= 0 {
		s.Ply = *ply
	}
	if *candidates > 0 {
		s.Candidates = *candidates
	}
	s.Seed = *seed
	s.Workers = *jobs
	engineSetting, err := rollout.EngineSetting(*engineName)
	if err != nil {
		return err
	}
	s.Engine = engineSetting
	if err := s.Validate(); err != nil {
		return err
	}
	var pos domain.Position
	if fromDB {
		if err := cli.initDatabase(*dbPath); err != nil {
			return err
		}
		if *listStored {
			return cli.printStoredRollouts(*positionID, *format == "json")
		}
	} else {
		var err error
		pos, err = domain.DecodePositionID(cmd.Arg(0))
		if err != nil {
			return fmt.Errorf("invalid XGID, OGID or ArkID: %w", err)
		}
	}

	opt := rollout.Options{Moves: moves}
	if *format == "text" {
		opt.Progress = func(p rollout.Progress) {
			fmt.Fprintf(os.Stderr, "\r%d/%d games", p.Games, p.MaxGames)
		}
	}

	var res *rollout.Result
	runErr := withInterruptibleContext(nil, func(ctx context.Context) error {
		var err error
		if fromDB {
			res, err = cli.db.RolloutPosition(ctx, *positionID, s, moves, *store, opt.Progress)
		} else {
			res, err = rollout.Run(ctx, pos, s, opt)
		}
		return err
	})
	if opt.Progress != nil {
		fmt.Fprintln(os.Stderr)
	}
	return cli.reportRollout(res, runErr, *store, *positionID, *format)
}

// reportRollout prints what runErr left of a rollout. An interrupted one
// prints the games finished so far and succeeds; a finished one whose write
// failed is printed too (the games took minutes) and then fails the command.
func (cli *CLI) reportRollout(res *rollout.Result, runErr error, store bool, positionID int64, format string) error {
	interrupted := errors.Is(runErr, context.Canceled)
	if res == nil || (runErr != nil && !interrupted && res.Stop == rollout.StopCancelled) {
		return runErr
	}
	var storeErr error
	if runErr != nil && !interrupted {
		storeErr = fmt.Errorf("rollout finished but not stored: %w", runErr)
	}

	if format == "json" {
		enc := json.NewEncoder(cli.stdout())
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return err
		}
		return storeErr
	}
	cli.printRollout(res)
	switch {
	case storeErr != nil:
	case store && runErr == nil:
		fmt.Fprintf(cli.stdout(), "\nStored on position %d.\n", positionID)
	case store:
		fmt.Fprintln(cli.stdout(), "\nInterrupted: not stored.")
	}
	return storeErr
}

// printRollout renders a rollout as XG does: equity, its 95 % interval, the
// games played, and how many standard deviations separate it from the best.
func (cli *CLI) printRollout(r *rollout.Result) {
	fmt.Fprintf(cli.stdout(), "Rollout, %d games, stopped on %s\n", r.Games, r.Stop)
	fmt.Fprintln(cli.stdout(), r.Signature)
	fmt.Fprintln(cli.stdout())
	fmt.Fprintf(cli.stdout(), "  %-24s %9s %9s %7s %7s\n", "Candidate", "Equity", "±95%", "Games", "JSD")
	if r.Cube != nil {
		row := func(name string, e rollout.Estimate) {
			fmt.Fprintf(cli.stdout(), "  %-24s %+9.4f %9.4f %7d %7.2f\n", name, e.Equity, e.CI95, e.Games, e.JSD)
		}
		row(rollout.NoDouble, r.Cube.NoDouble)
		row(rollout.DoubleTake, r.Cube.DoubleTake)
		row(rollout.DoublePass, r.Cube.DoublePass)
		fmt.Fprintln(cli.stdout())
		fmt.Fprintf(cli.stdout(), "Best cube action: %s\n", r.Cube.Action)
	} else {
		for _, c := range r.Candidates {
			fmt.Fprintf(cli.stdout(), "  %-24s %+9.4f %9.4f %7d %7.2f\n", c.Move, c.Equity, c.CI95, c.Games, c.JSD)
		}
	}
	if r.CubefulBias {
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Cubeful: the cube model plays inside the games — the ranking is more")
		fmt.Fprintln(cli.stdout(), "reliable than the absolute equity.")
	}
}

// printStoredRollouts lists the rollouts written on a position, newest first.
func (cli *CLI) printStoredRollouts(positionID int64, asJSON bool) error {
	list, err := cli.db.LoadRollouts(positionID)
	if err != nil {
		return err
	}
	if asJSON {
		enc := json.NewEncoder(cli.stdout())
		enc.SetIndent("", "  ")
		return enc.Encode(list)
	}
	if len(list) == 0 {
		fmt.Fprintf(cli.stdout(), "No rollout stored on position %d.\n", positionID)
		return nil
	}
	for i, r := range list {
		if i > 0 {
			fmt.Fprintln(cli.stdout())
		}
		fmt.Fprintf(cli.stdout(), "%s — %d games, stopped on %s, %s\n", r.AnalysisDepth, r.Games, r.Stop, r.Date.Format("2006-01-02 15:04"))
		fmt.Fprintln(cli.stdout(), r.Signature)
		fmt.Fprintf(cli.stdout(), "  %-24s %9s %9s %7s %7s\n", "Candidate", "Equity", "±95%", "Games", "JSD")
		for _, c := range r.Candidates {
			fmt.Fprintf(cli.stdout(), "  %-24s %+9.4f %9.4f %7d %7.2f\n", c.Move, c.Equity, c.CI95, c.Games, c.JSD)
		}
		if r.BestCubeAction != "" {
			fmt.Fprintf(cli.stdout(), "Best cube action: %s\n", r.BestCubeAction)
		}
	}
	return nil
}
