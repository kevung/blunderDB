package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
)

// NumCPU is the core count a flag defaults to. cmd/cli-doc-gen replaces it,
// so the generated reference does not depend on the machine it ran on.
var NumCPU = runtime.NumCPU

// runAnalyze handles the analyze command: the catch-up sweep of the engine chosen
// (ADR-0013/ADR-0015) for a library — write an analysis for every position
// that has none — or, with --stale, its re-analysis sweep: every position
// whose stored analysis by the engine was written at an
// older EngineVersion or a different depth than --level now asks for. The same
// query/evaluate/write loop the GUI's auto-after-import trigger, its
// "analyze now" button, and its "re-analyse stale positions" button use
// (database.Analyze, over the batch.Scope the flags describe); a
// CLI run has no interactive evaluation to yield to, so it passes no yield
// func and simply runs at full speed, on --jobs cores at once.
func (cli *CLI) runAnalyze(args []string) error {
	analyzeCmd := flag.NewFlagSet("analyze", flag.ContinueOnError)

	dbPath := analyzeCmd.String("db", "", "Path to the database file (required)")
	engineName := analyzeCmd.String("engine", "", "Analysis engine: "+strings.Join(analyst.EngineNames(), " or ")+" (default "+analyst.Default().Identity().Name+"; --compare runs on gammonNet)")
	level := analyzeCmd.String("level", "", "Level of the engine: 1-ply (Quick) or 2-ply (Smart, the default); with --compare, gammonNet's depth")
	// Read back by analyzeSettings, which must know whether they were given.
	analyzeCmd.Int("ply", 2, "Depth of the level, in place of --level; with --compare, gammonNet's search depth")
	analyzeCmd.Int("prune-k", 12, "With --compare only: gammonNet's pruning width")
	candidates := analyzeCmd.Int("candidates", 10, "Candidate moves kept per checker decision")
	jobs := analyzeCmd.Int("jobs", NumCPU(), "Positions analysed in parallel (one CPU each)")
	stale := analyzeCmd.Bool("stale", false, "Re-analyse positions whose analysis by the engine is outdated, instead of filling gaps")
	matchIDs := analyzeCmd.String("match", "", "Restrict the sweep to the positions of these matches, comma-separated ids (none = the whole library)")
	tournamentIDs := analyzeCmd.String("tournament", "", "Restrict the sweep to the positions of these tournaments' matches, comma-separated ids")
	positionIDs := analyzeCmd.String("position", "", "Restrict the sweep to these positions, comma-separated ids")
	others := analyzeCmd.Bool("others", false, "Also analyse the positions another source analysed and the engine did not; its analysis stays")
	compare := analyzeCmd.Bool("compare", false, "Compare gammonNet against the imported analyses instead of writing anything")
	limit := analyzeCmd.Int("limit", 0, "With --compare: stop after this many positions (0 = all)")
	format := analyzeCmd.String("format", "text", "Output format: text or json")
	rolloutSpec := analyzeCmd.String("rollout", "", "Roll out the positions --query selects instead: a preset (fast, standard) or custom settings, e.g. 'standard' or 'games=648,truncation=0,ply=1'")
	query := analyzeCmd.String("query", "", "Restrict the sweep, or --rollout, to the positions this search finds, in the search query language (see search --query-help); absent, every position")

	analyzeCmd.Usage = func() { cli.printAnalyzeUsage(analyzeCmd) }

	if err := analyzeCmd.Parse(args); err != nil {
		return err
	}

	if *dbPath == "" {
		analyzeCmd.Usage()
		return fmt.Errorf("missing required flag: --db")
	}

	formatLower := strings.ToLower(*format)
	if formatLower != "text" && formatLower != "json" {
		return fmt.Errorf("unknown format: %s (must be 'text' or 'json')", *format)
	}
	text := formatLower != "json"

	rolloutEngine := *engineName
	if *rolloutSpec != "" {
		// Read by the rollout alone, whose players are its own.
		*engineName = ""
	}
	settings, err := analyzeSettings(analyzeCmd, *engineName, *level, *candidates)
	comparePly, comparePruneK := 0, 0
	if *compare {
		if *engineName != "" && !strings.EqualFold(*engineName, gammonnet.Identity.Name) {
			return fmt.Errorf("--compare runs on gammonNet only: it does not combine with --engine %s", *engineName)
		}
		comparePly, comparePruneK, err = compareDepth(analyzeCmd, *level)
	}
	if err != nil {
		return err
	}
	if *rolloutSpec != "" && *level != "" {
		return fmt.Errorf("--rollout takes no --level: the depth of its games is ply= in its settings")
	}

	given := map[string]bool{}
	analyzeCmd.Visit(func(f *flag.Flag) { given[f.Name] = true })
	// Given empty, by a script whose list or query came out empty, it would
	// sweep the whole library.
	if given["query"] && strings.TrimSpace(*query) == "" {
		return fmt.Errorf("--query is empty; without it the sweep is of the whole library")
	}

	if *rolloutSpec != "" {
		if *stale || *compare || *others || given["match"] || given["tournament"] || given["position"] {
			return fmt.Errorf("--rollout is its own sweep, narrowed by --query: it does not combine with --stale, --compare, --others, --match, --tournament or --position")
		}
		s, err := rollout.ParseSpec(*rolloutSpec)
		if err == nil {
			s, err = s.PlayedBy(rolloutEngine)
		}
		if err != nil {
			return err
		}
		if err := cli.initDatabase(*dbPath); err != nil {
			return err
		}
		return cli.runAnalyzeRollout(s, *query, *jobs, text)
	}

	if *compare && *stale {
		return fmt.Errorf("--compare and --stale ask different questions: --compare writes nothing, --stale rewrites; pick one")
	}
	scope := batch.Scope{Cover: batch.Missing}
	if given["query"] {
		scope.Query = query
	}
	for _, l := range []struct {
		name string
		text string
		ids  *[]int64
	}{{"match", *matchIDs, &scope.Matches}, {"tournament", *tournamentIDs, &scope.Tournaments}, {"position", *positionIDs, &scope.Positions}} {
		if *l.ids, err = parseIDList(l.text); err != nil {
			return fmt.Errorf("--%s: %w", l.name, err)
		}
		if given[l.name] && len(*l.ids) == 0 {
			return fmt.Errorf("--%s names no id", l.name)
		}
	}
	switch {
	case *stale && *others:
		return fmt.Errorf("--stale refreshes the engine's own analyses, --others adds the engine beside other sources; pick one")
	case *stale:
		scope.Cover = batch.Stale
	case *others:
		scope.Cover = batch.Other
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	// Refused rather than silently ignored: --compare would answer for the
	// whole library.
	if *compare && (*others || !scope.Library()) {
		return fmt.Errorf("--compare reads the whole library: it combines with no --match, --tournament, --position, --query or --others")
	}

	if err := cli.initDatabase(*dbPath); err != nil {
		return err
	}

	if *compare {
		return cli.runAnalyzeCompare(comparePly, comparePruneK, *candidates, *jobs, *limit, text)
	}

	todo, err := database.GatherAnalysis(context.Background(), cli.db, scope, settings)
	if err != nil {
		return fmt.Errorf("counting positions to analyze: %w", err)
	}
	total := len(todo)
	if total == 0 {
		if text {
			if *stale {
				fmt.Fprintln(cli.stdout(), "Nothing to do: no "+settings.Engine+" analysis is stale at this depth.")
			} else {
				fmt.Fprintf(cli.stdout(), "Nothing to do: every position%s already has an analysis%s.\n", describeReach(scope), describeCover(scope, settings))
			}
			return nil
		}
		return cli.printJSON(analyzeResult{Jobs: *jobs}.with(settings, scope))
	}
	if *jobs < 1 {
		*jobs = 1
	}
	verb := "Analyzing"
	if *stale {
		verb = "Re-analyzing stale"
	}
	if text {
		fmt.Fprintf(cli.stdout(), "%s %d position(s)%s with %s (%s, %d job(s))...\n", verb, total, describeReach(scope), settings.Engine, describeLevel(settings), *jobs)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	go func() {
		if _, ok := <-sig; ok {
			if text {
				fmt.Fprintln(cli.stdout(), "\nCancelling...")
			}
			cancel()
		}
	}()

	lastReported := -1
	analyzed := 0
	onProgress := func(done, total int) {
		analyzed = done
		if !text {
			return
		}
		// A line per position would flood a large library's output; report
		// on the first, the last, and every 5% in between.
		pct := done * 100 / total
		if done == total || done == 1 || pct/5 != lastReported/5 {
			fmt.Fprintf(cli.stdout(), "  %d/%d (%d%%)\n", done, total, pct)
		}
		lastReported = pct
	}

	var record batch.Record
	summary, err := database.Analyze(ctx, cli.db, database.AnalysisRun{
		Scope: scope, Settings: settings, Jobs: *jobs, Progress: onProgress, Record: &record,
	})
	cancelled := ctx.Err() != nil && err != nil
	if err != nil && !cancelled {
		return fmt.Errorf("analyze failed: %w", err)
	}

	// Of an interrupted run too: what it wrote is there to be read.
	found, err := database.ErrorsAmong(context.Background(), cli.db, record.IDs(batch.PartEvaluated))
	if err != nil {
		return fmt.Errorf("reading the errors found: %w", err)
	}

	if !text {
		return cli.printJSON(analyzeResult{
			BuiltInMET: summary.BuiltInMET, BuiltInMETNotice: builtInMETNotice(summary.BuiltInMET),
			Total: total, Analyzed: analyzed, Cancelled: cancelled, Errors: len(found), ErrorPositionIDs: found,
			Evaluated: summary.Evaluated, Refused: summary.Refused, Failed: summary.Failed, NoMove: summary.NoMove, FailedReason: record.Tally().FailedReason,
			RefusedBeaver: summary.RefusedBeaver,
			RefusedTable:  summary.RefusedTable, RefusedRange: summary.RefusedRange, RefusedMixed: record.Tally().RefusedMixed, Jobs: *jobs,
		}.with(settings, scope))
	}
	cli.printAnalyzeSummary(summary, &record, len(found), settings.Engine, cancelled)
	return nil
}

// printAnalyzeSummary is the text output of an ended sweep.
func (cli *CLI) printAnalyzeSummary(summary database.GammonNetBatchSummary, record *batch.Record, errorsPlayed int, engineName string, cancelled bool) {
	if cancelled {
		fmt.Fprintln(cli.stdout(), "Cancelled.")
	} else {
		fmt.Fprintln(cli.stdout(), "Done.")
	}
	fmt.Fprintf(cli.stdout(), "evaluated: %d, refused: %d, failed: %d\n", summary.Evaluated, summary.Refused, summary.Failed)
	if summary.NoMove > 0 {
		fmt.Fprintf(cli.stdout(), "no legal move: %d\n", summary.NoMove)
	}
	if why := record.Tally().FailedReason; why != "" {
		fmt.Fprintf(cli.stdout(), "last failure: %s\n", why)
	}
	if errorsPlayed > 0 {
		fmt.Fprintf(cli.stdout(), "errors played: %d\n", errorsPlayed)
	}
	if n := summary.BuiltInMET; n > 0 {
		fmt.Fprintf(cli.stdout(), "%d position(s) %s\n", n, builtInMETNotice(n))
	}
	if n := record.Tally().RefusedMixed; n > 0 {
		fmt.Fprintf(cli.stdout(), "%d position(s) left as they are: their analyses mix several engines without saying which said what.\n", n)
	}
	if summary.Total() > 0 {
		for _, r := range []struct {
			n   int
			why string
		}{
			{summary.RefusedBeaver, "where the opponent would beaver a double"},
			{summary.RefusedTable, "at a match score, which it cannot value with this library's match equity table"},
			{summary.RefusedRange, "at a score where the match is all but decided"},
		} {
			if r.n > 0 {
				fmt.Fprintf(cli.stdout(), "%s refused %d position(s) %s.\n", engineName, r.n, r.why)
			}
		}
	}
}

// builtInMETNotice says what n positions valued without the current table mean,
// and what to do; "" when there is none.
func builtInMETNotice(n int) string {
	if n == 0 {
		return ""
	}
	return batch.BuiltInMETNotice + " Make the built-in table current (met --use 0), then run analyze --others."
}

// analyzeResult is the --format json shape for `analyze`.
type analyzeResult struct {
	Total     int  `json:"total"`
	Analyzed  int  `json:"analyzed"`
	Cancelled bool `json:"cancelled,omitempty"`
	// Stale says which sweep ran: filling gaps, or re-analysing what is
	// outdated. Evaluated/Refused/Failed are the same three counters the text
	// output prints — a position gammonNet declines to judge is not a
	// failure, and the JSON must not flatten the two either.
	Stale bool `json:"stale,omitempty"`
	// Scope names what the sweep was restricted to, absent for the gaps of the
	// whole library — so a caller reading the JSON back can tell a library
	// figure from a narrower one. MatchID repeats a single match.
	Scope     *batch.Scope `json:"scope,omitempty"`
	MatchID   int64        `json:"match_id,omitempty"`
	Evaluated int          `json:"evaluated"`
	Refused   int          `json:"refused"`
	Failed    int          `json:"failed"`
	// NoMove is the rolls without a legal play: nothing to evaluate.
	NoMove int `json:"no_move,omitempty"`
	// BuiltInMET is the part of Evaluated valued with the built-in match equity
	// table in the place of the current one, and BuiltInMETNotice what follows.
	BuiltInMET       int    `json:"built_in_met,omitempty"`
	BuiltInMETNotice string `json:"built_in_met_notice,omitempty"`
	// FailedReason is what the last failure said.
	FailedReason string `json:"failed_reason,omitempty"`
	// Errors is the part of Evaluated where a decision played costs at least
	// the library's Error threshold; ErrorPositionIDs lists them.
	Errors           int     `json:"errors"`
	ErrorPositionIDs []int64 `json:"error_position_ids,omitempty"`
	// RefusedBeaver, RefusedTable and RefusedRange are the part of Refused with
	// a reason.
	RefusedBeaver int `json:"refused_beaver,omitempty"`
	RefusedTable  int `json:"refused_table,omitempty"`
	RefusedRange  int `json:"refused_range,omitempty"`
	// RefusedMixed is the part of Refused whose analyses mix engines, their
	// sources not kept: no engine's verdict joins them.
	RefusedMixed int `json:"refused_mixed,omitempty"`
	// Ply and PruneK are gammonNet's; another engine names itself and its
	// level instead.
	Engine     string `json:"engine,omitempty"`
	Level      string `json:"level,omitempty"`
	Ply        *int   `json:"ply,omitempty"`
	PruneK     *int   `json:"prune_k,omitempty"`
	Candidates int    `json:"candidates"`
	Jobs       int    `json:"jobs"`
}

// with is r naming what it was computed with, and on what.
func (r analyzeResult) with(s analyst.Settings, scope batch.Scope) analyzeResult {
	r.Stale = scope.Cover == batch.Stale
	if !scope.Library() || scope.Cover == batch.Other {
		r.Scope = &scope
	}
	if len(scope.Matches) == 1 {
		r.MatchID = scope.Matches[0]
	}
	r.Candidates = s.Candidates
	if ply, ok := s.Ply(); ok {
		r.Ply, r.PruneK = &ply, &s.PruneK
	} else {
		r.Engine, r.Level = s.Engine, s.Level
	}
	return r
}

// describeReach is " of ..." for a scope narrower than the library, else "".
func describeReach(s batch.Scope) string {
	join := func(one, many string, ids []int64) string {
		if len(ids) == 1 {
			return fmt.Sprintf(" of %s %d", one, ids[0])
		}
		return fmt.Sprintf(" of %d %s", len(ids), many)
	}
	switch {
	case len(s.Matches) > 0:
		return join("match", "matches", s.Matches)
	case len(s.Tournaments) > 0:
		return join("tournament", "tournaments", s.Tournaments)
	case len(s.Positions) > 0:
		return " of the list"
	case !s.Library():
		return " found"
	}
	return ""
}

func describeCover(s batch.Scope, settings analyst.Settings) string {
	if s.Cover == batch.Other {
		return " by " + settings.Engine + ", or one valued with another match equity table"
	}
	return ""
}

func describeLevel(s analyst.Settings) string {
	if _, l, err := s.Resolve(); err == nil {
		return l.Text()
	}
	return s.Level
}

// analyzeSettings reads --engine, --level, --ply and --prune-k: the last two
// count as given only when they are on the command line, so that another engine
// refuses them rather than ignores them.
func analyzeSettings(fs *flag.FlagSet, engine, level string, candidates int) (analyst.Settings, error) {
	c := analyst.Choice{Engine: engine, Level: level, Candidates: candidates, Batch: true}
	fs.Visit(func(f *flag.Flag) {
		if g, ok := f.Value.(flag.Getter); ok {
			n, _ := g.Get().(int)
			switch f.Name {
			case "ply":
				c.Ply = &n
			case "prune-k":
				c.PruneK = &n
			}
		}
	})
	return c.Choose()
}

// compareDepth is the depth and the pruning width of gammonNet's --compare.
func compareDepth(fs *flag.FlagSet, level string) (ply, pruneK int, err error) {
	number := func(name string) int {
		n, _ := fs.Lookup(name).Value.(flag.Getter).Get().(int)
		return n
	}
	ply = number("ply")
	if level != "" {
		if _, err := fmt.Sscanf(level, "%d-ply", &ply); err != nil {
			return 0, 0, fmt.Errorf("--compare: gammonNet has no level %q; give a depth such as 2-ply", level)
		}
	}
	return ply, number("prune-k"), nil
}

// runAnalyzeCompare is `blunderdb analyze --compare`: how does the embedded
// engine differ from the analyses that came in with the
// user's files, on the user's own positions?
//
// It writes nothing. That is not a precaution but the point: ADR-0013
// protects an imported analysis unconditionally, and the value of this command
// is precisely that it can be run on a library one is not willing to have
// rewritten.
func (cli *CLI) runAnalyzeCompare(ply, pruneK, candidates, jobs, limit int, text bool) error {
	total, err := cli.db.CountPositionsWithForeignAnalysis()
	if err != nil {
		return fmt.Errorf("counting positions to compare: %w", err)
	}
	if total == 0 {
		if text {
			fmt.Fprintln(cli.stdout(), "Nothing to compare: no position carries an analysis written by another engine.")
			return nil
		}
		return cli.printJSON(gammonnet.Aggregate(nil))
	}
	if limit > 0 && limit < total {
		total = limit
	}
	if jobs < 1 {
		jobs = 1
	}
	if text {
		fmt.Fprintf(cli.stdout(), "Comparing gammonNet with the imported analyses of %d position(s) (%d-ply, k=%d, %d job(s))...\n",
			total, ply, pruneK, jobs)
		fmt.Fprintln(cli.stdout(), "Nothing is written.")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	go func() {
		if _, ok := <-sig; ok {
			if text {
				fmt.Fprintln(cli.stdout(), "\nCancelling...")
			}
			cancel()
		}
	}()

	lastReported := -1
	onProgress := func(done, total int) {
		if !text {
			return
		}
		pct := done * 100 / total
		if done == total || done == 1 || pct/5 != lastReported/5 {
			fmt.Fprintf(cli.stdout(), "  %d/%d (%d%%)\n", done, total, pct)
		}
		lastReported = pct
	}

	cmp, err := cli.db.CompareWithGammonNet(ctx, ply, pruneK, candidates, jobs, limit, onProgress)
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("comparison failed: %w", err)
	}
	if !text {
		return cli.printJSON(cmp)
	}
	if ctx.Err() != nil {
		fmt.Fprintln(cli.stdout(), "Cancelled; reporting what was compared.")
	}
	fmt.Fprintln(cli.stdout())
	fmt.Fprint(cli.stdout(), cmp.String())
	return nil
}

// printAnalyzeUsage is `analyze --help`, kept out of runAnalyze: fifty print
// statements of prose say nothing about the command's control flow, and
// leaving them inline buried it (and tripped funlen).
func (cli *CLI) printAnalyzeUsage(analyzeCmd *flag.FlagSet) {
	fmt.Fprintln(cli.stdout(), "Usage: blunderdb analyze [options]")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Write an engine's analysis for every position that has none —")
	fmt.Fprintln(cli.stdout(), "catching up a library built before this feature existed. A")
	fmt.Fprintln(cli.stdout(), "Position already carrying any analysis (XG, GNUbg, BGBlitz, or a")
	fmt.Fprintln(cli.stdout(), "prior run of an embedded engine) is left untouched: this only ever fills a")
	fmt.Fprintln(cli.stdout(), "gap (ADR-0013). Interrupted with Ctrl-C, the run is cancelled")
	fmt.Fprintln(cli.stdout(), "cleanly — nothing is lost, and re-running picks up exactly where")
	fmt.Fprintln(cli.stdout(), "it left off, with no journal needed.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Grebe analyses, at --level 1-ply (Quick) or 2-ply (Smart), deeper,")
	fmt.Fprintln(cli.stdout(), "slower and the default; --ply 1 or 2 says the same. Both levels go to 2")
	fmt.Fprintln(cli.stdout(), "plies in a race and for the cube. It values a match score with")
	fmt.Fprintln(cli.stdout(), "Kazaross-XG2, whatever table is current, and says how many positions")
	fmt.Fprintln(cli.stdout(), "that concerns; it declines a match all but decided. gammonNet makes no")
	fmt.Fprintln(cli.stdout(), "analysis any more: those it wrote stay, and Grebe takes the first place")
	fmt.Fprintln(cli.stdout(), "over them when --others analyses their positions.")
	fmt.Fprintln(cli.stdout(), "--compare stays on gammonNet, alone in reading --prune-k, and so does")
	fmt.Fprintln(cli.stdout(), "--rollout unless --engine names Grebe.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "--match, --tournament, --position or --query, one of them, restricts")
	fmt.Fprintln(cli.stdout(), "the sweep, --stale included, to the positions of matches, of the")
	fmt.Fprintln(cli.stdout(), "matches of tournaments, to a list of positions, or to what a search")
	fmt.Fprintln(cli.stdout(), "finds. The ids are those `blunderdb list` prints. Same gap rule and")
	fmt.Fprintln(cli.stdout(), "same guarantees, narrower scope: a match just imported or")
	fmt.Fprintln(cli.stdout(), "transcribed is analysed without sweeping the whole library, and")
	fmt.Fprintln(cli.stdout(), "a correction re-analysed a second time costs only the positions")
	fmt.Fprintln(cli.stdout(), "the correction created.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "--others adds the positions another source analysed and the engine")
	fmt.Fprintln(cli.stdout(), "did not. The engine's analysis is stored beside the other, which stays")
	fmt.Fprintln(cli.stdout(), "and keeps scoring the plays unless it is gammonNet's.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "--stale switches to the other sweep: every position whose stored")
	fmt.Fprintln(cli.stdout(), "analysis by the chosen engine (never an XG/GNUbg/BGBlitz one —")
	fmt.Fprintln(cli.stdout(), "ADR-0013 protects those unconditionally) was written at an older")
	fmt.Fprintln(cli.stdout(), "engine version or a different depth than --ply or --level now asks")
	fmt.Fprintln(cli.stdout(), "for. Use it after an engine upgrade, or with a deeper --level for a")
	fmt.Fprintln(cli.stdout(), "library already analysed at a shallower depth.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Positions are analysed --jobs at a time, on that many cores: the")
	fmt.Fprintln(cli.stdout(), "positions of a batch are independent, so the result is the same")
	fmt.Fprintln(cli.stdout(), "whatever --jobs says. Use --jobs 1 to leave the machine free.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "--compare answers a different question and WRITES NOTHING: on the")
	fmt.Fprintln(cli.stdout(), "positions carrying an analysis somebody else wrote (XG, GNUbg,")
	fmt.Fprintln(cli.stdout(), "BGBlitz), how often does gammonNet name the same best move or the")
	fmt.Fprintln(cli.stdout(), "same cube action, and what would following it have cost on the")
	fmt.Fprintln(cli.stdout(), "imported analysis's own scale? The answer is broken down by game")
	fmt.Fprintln(cli.stdout(), "phase, which is what says where the disagreements sit. Use --limit")
	fmt.Fprintln(cli.stdout(), "to ask the question of a sample rather than of a whole library.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "--rollout switches to rollouts: every position --query selects is")
	fmt.Fprintln(cli.stdout(), "rolled out, one after the other on every core, and the rollout is")
	fmt.Fprintln(cli.stdout(), "written beside its analysis — never in its place. The value is a")
	fmt.Fprintln(cli.stdout(), "preset (fast: 216 games truncated at 7; standard: 1296 games")
	fmt.Fprintln(cli.stdout(), "truncated at 11) or custom settings: an optional preset first, then")
	fmt.Fprintln(cli.stdout(), "engine=, games=, min-games=, truncation=, jsd=, ply=, candidates=, seed=,")
	fmt.Fprintln(cli.stdout(), "comma-separated. A position already carrying a rollout with the")
	fmt.Fprintln(cli.stdout(), "same settings is skipped, so an interrupted run resumes; the")
	fmt.Fprintln(cli.stdout(), "position in hand when Ctrl-C arrives is dropped whole.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "A position the engine declines to evaluate (a match")
	fmt.Fprintln(cli.stdout(), "all but decided) is reported separately at the")
	fmt.Fprintln(cli.stdout(), "end, as \"refused\": not a failure, and not retried to no effect.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "\"errors played\" counts, among the positions just evaluated, those where")
	fmt.Fprintln(cli.stdout(), "a decision played costs at least the library's error threshold; --format")
	fmt.Fprintln(cli.stdout(), "json lists them.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Options:")
	analyzeCmd.PrintDefaults()
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Examples:")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --jobs 1")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --engine Grebe --level 1-ply")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --match 12")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --tournament 3 --others")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --query '#prime'")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --stale --level 2-ply")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --format json")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --compare --limit 500")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --rollout fast --query 'E>80'")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --rollout 'standard,ply=1' --query 'c'")
	fmt.Fprintln(cli.stdout(), "  blunderdb analyze --db database.db --rollout standard --engine Grebe --query 'c'")
}
