package cli

// cli_search_flags.go — the flags of `blunderdb search`, and what they mean.
//
// Holds the non-logic parts of parsing: flag declarations, help text, and the
// construction of a SearchFilters from what was parsed. What stays in
// cli_search.go is the decision-making — which of --query and the filter
// flags the user chose, and what to refuse.

import (
	"flag"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

type searchFlags struct {
	dbPath   *string
	outputDB *string
	limit    *int
	offset   *int
	cursor   *string
	format   *string

	decisionType      *string
	pipMin            *int
	pipMax            *int
	winRateMin        *float64
	winRateMax        *float64
	cubeValue         *int
	score1            *int
	score2            *int
	matchLength       *int
	errorMin          *float64
	moveErrorMin      *float64
	moveErrorMax      *float64
	hasAnalysis       *bool
	checkerOff1Min    *int
	checkerOff2Min    *int
	matchIDsFlag      *string
	tournamentIDsFlag *string
	positionIDsFlag   *string
	diceFlag          *string
	individual        *bool
	flagged           *bool
	hasComment        *bool
	noComment         *bool
	phase             *string
	gameType          *string
	commentOrigin     *string
	commentAuthor     *string
	player            *string
	seatOnly          *bool
	opponent          *string
	tournamentName    *string
	round             *string
	matchLengths      *string
	away              *string
	opponentAway      *string
	crawford          *string
	margin            *string
	matchDate         *string
	playerPR          *string
	analysis          *string
	cubeResponse      *string
	query             *string
	queryHelp         *bool
}

// defineSearchFlags declares every flag of `blunderdb search` on fs and returns
// them in one place. Splitting the declarations out of parseSearchFlags is what
// lets the rest of that function be read: thirty flags and their help strings
// are a table, not logic.
func defineSearchFlags(fs *flag.FlagSet) *searchFlags {
	return &searchFlags{
		dbPath:   fs.String("db", "", "Path to the database file (required)"),
		outputDB: fs.String("export", "", "Export results to a new database file"),
		limit:    fs.Int("limit", 0, "Maximum number of results (0 = no limit)"),
		offset:   fs.Int("offset", 0, "Skip this many results before the first one returned (paging, with --limit)"),
		cursor:   fs.String("cursor", "", "Read one page of --limit results after this cursor (empty: the first page); the next page's cursor is printed with the count"),
		format:   fs.String("format", "table", "Output format: table, json, xgid, arkid"),

		// Filter flags
		decisionType:      fs.String("decision", "", "Filter by decision type: checker, cube"),
		pipMin:            fs.Int("pip-min", 0, "Minimum pip count difference"),
		pipMax:            fs.Int("pip-max", 0, "Maximum pip count difference"),
		winRateMin:        fs.Float64("winrate-min", 0, "Minimum win rate (%)"),
		winRateMax:        fs.Float64("winrate-max", 0, "Maximum win rate (%)"),
		cubeValue:         fs.Int("cube", 0, "Filter by cube value"),
		score1:            fs.Int("score1", -1, "Filter by player 1 score"),
		score2:            fs.Int("score2", -1, "Filter by player 2 score"),
		matchLength:       fs.Int("match-length", 0, "Filter by match length"),
		errorMin:          fs.Float64("error-min", 0, "Minimum equity error (blunders)"),
		moveErrorMin:      fs.Float64("move-error-min", 0, "Minimum played move error (millipoints)"),
		moveErrorMax:      fs.Float64("move-error-max", 0, "Maximum played move error (millipoints)"),
		hasAnalysis:       fs.Bool("has-analysis", false, "Only positions with analysis"),
		checkerOff1Min:    fs.Int("off1-min", 0, "Minimum checkers off for player 1"),
		checkerOff2Min:    fs.Int("off2-min", 0, "Minimum checkers off for player 2"),
		matchIDsFlag:      fs.String("match-ids", "", "Filter by match IDs: comma-separated list e.g. '1,3,5', OR a two-value range e.g. '2,7' (2 through 7), OR a semicolon list e.g. '2;7'"),
		tournamentIDsFlag: fs.String("tournament-ids", "", "Filter by tournament IDs: comma-separated list e.g. '1,3,5', OR a two-value range e.g. '2,7' (2 through 7), OR a semicolon list e.g. '2;7'"),
		positionIDsFlag:   fs.String("position-ids", "", "Filter by position IDs (range '2,7' or explicit list '5;10;15')"),
		diceFlag:          fs.String("dice", "", "Filter by dice roll: '5,3' matches both dice (any order); '5' matches positions where 5 was rolled on either die"),
		individual:        fs.Bool("individual", false, "Only positions imported on their own, not as part of a match"),
		flagged:           fs.Bool("flagged", false, "Only positions you marked for study in the source tool (eXtreme Gammon flags)"),
		hasComment:        fs.Bool("has-comment", false, "Only positions carrying a comment (whatever its origin — yours or an imported note)"),
		noComment:         fs.Bool("no-comment", false, "Only positions carrying no comment"),
		phase:             fs.String("phase", "", "Only positions in these game phases, comma-separated: opening, middlegame, race, bearoff (derived label, see `blunderdb repair`)"),
		gameType:          fs.String("game-type", "", "Only positions in these plans of play, comma-separated: race, bearin, crunch, backgame, mutualholding, holding, contact (derived label, see `blunderdb repair`; acepoint, blitz and primevprime are still accepted but no longer computed)"),
		commentAuthor:     fs.String("comment-author", "", "Only positions carrying a comment signed by this author (whole name, any case)"),
		commentOrigin:     fs.String("comment-origin", "", "Only positions carrying a comment from these origins, comma-separated: user, xg, gnubg, bgf, unknown"),
		player:            fs.String("player", "", "Only matches this player sat in (case-insensitive, '*' as a wildcard); same as the pl\"…\" token"),
		seatOnly:          fs.Bool("seat-only", false, "With --player: only the decisions that player took (pl!\"…\")"),
		opponent:          fs.String("opponent", "", "With --player, only the matches against this opponent; alone, a name at either seat (op\"…\")"),
		tournamentName:    fs.String("tournament-name", "", "Only matches of tournaments with this name (case-insensitive, '*' as a wildcard; tn\"…\")"),
		round:             fs.String("round", "", "Only matches of these rounds, comma-separated ('*' as a wildcard; rd:)"),
		matchLengths:      fs.String("match-lengths", "", "Length of the match the position was met in: '7', '5,9' (5 to 9), '>5', '<9' (ml)"),
		away:              fs.String("away", "", "Points the player on roll still needs, whatever the match length: '4', '2,5' (2 to 5), '>3', '<5'; Crawford and post-Crawford both count 1, money never matches (aw)"),
		opponentAway:      fs.String("opponent-away", "", "Points the opponent still needs, as --away (AW)"),
		margin:            fs.String("margin", "", "Margin between the best choice and the next in the stored analysis, millipoints: '<20' (close), '>100' (obvious), '20,60'; no analysis or a single candidate never matches (mg)"),
		crawford:          fs.String("crawford", "", "Game state: 'game' (the Crawford game, cube dead, cr) or 'post' (the games after it, pcr)"),
		matchDate:         fs.String("match-date", "", "Date of the match: '2024', '2024-01..2024-12', '>2024-06', '<2024-06' (md; not the analysis date)"),
		playerPR:          fs.String("pr", "", "PR of the whole match for the player who took the decision: '>8', '<5', '4,9' (pr)"),
		analysis:          fs.String("analysis", "", "Engines and depths of the main stored analysis (not of the other sources kept beside it), comma-separated: xg, gnubg, bgblitz, hedgehog, grebe, gammonnet, 3ply, 3ply+, book, rollout (ad:)"),
		cubeResponse:      fs.String("cube-response", "", "Only one kind of cube decision: double (double/no double) or takepass (take/pass)"),
		query:             fs.String("query", "", "Search with the interface's own query language, e.g. 's cube p>30 E>0.05' (see --query-help); exclusive with the filter flags"),
		queryHelp:         fs.Bool("query-help", false, "List the tokens --query understands, and exit"),
	}
}

// printSearchUsage prints `blunderdb search --help`: the option list flag.FlagSet
// generates, then the worked examples. Prose, not logic — kept out of
// parseSearchFlags for the same reason as the declarations above.
func (cli *CLI) printSearchUsage(fs *flag.FlagSet) {
	fmt.Fprintln(cli.stdout(), "Usage: blunderdb search [options]")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Search for positions in the database using filters.")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Options:")
	fs.PrintDefaults()
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "Examples:")
	fmt.Fprintln(cli.stdout(), "  # List all positions")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Search cube decisions")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --decision cube")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Search positions with errors >= 0.1")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --error-min 0.1")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Search and export to new database")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --decision cube --export cubes.db")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Search bearoff positions")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --off1-min 1 --off2-min 1")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Output as JSON")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --format json --limit 10")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Search in specific matches (2, 5, and 9)")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --match-ids 2,5,9")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Search in a tournament")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --tournament-ids 1")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Search positions where dice were 6-5")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --dice 6,5")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Find the positions you imported yourself, not the ones matches brought in")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --individual")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Search positions where a 6 was rolled on either die")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --dice 6")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Positions flagged for study in XG")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --flagged")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Find every commented position")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --has-comment")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Blunders still waiting to be annotated")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --no-comment --error-min 0.1")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # The interface's own query language: cube decisions, 30+ pips behind, 50 millipoints of error")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --query 's cube p>30 E>50'")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # One player's own decisions in 7-point matches of 2024, analysed at 3 plies or more")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --player Alice --seat-only --match-lengths 7 --match-date 2024 --analysis 3ply+")
	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "  # Filters no flag exposes: a move pattern, a comment tag, an analysis date")
	fmt.Fprintln(cli.stdout(), "  blunderdb search --db database.db --query 's m\"13/11\" t\"blunder\" pl\"Alice\" T>2026/01/01'")
}

// toFilters turns the parsed flags into the SearchFilters the storage layer
// takes. It is the whole of what `blunderdb search` means by its flags: an
// empty board narrowed by whatever was asked for.
func (f *searchFlags) toFilters() (SearchFilters, error) {
	// Build filter parameters for LoadPositionsByFilters
	// Create a base filter position with EMPTY board (no checker position filtering)
	// This is different from InitializePosition() which sets up starting position
	filter := Position{
		Board:        Board{Points: [26]Point{}}, // Empty board - matches any position
		Cube:         Cube{Owner: None, Value: 0},
		Dice:         [2]int{0, 0},
		Score:        [2]int{-1, -1}, // -1 means no score filter
		PlayerOnRoll: 0,
		DecisionType: CheckerAction,
	}

	// Set decision type filter
	decisionTypeFilter := false
	if *f.decisionType != "" {
		decisionTypeFilter = true
		switch strings.ToLower(*f.decisionType) {
		case "checker":
			filter.DecisionType = CheckerAction
		case "cube":
			filter.DecisionType = CubeAction
		default:
			return SearchFilters{}, fmt.Errorf("invalid decision type: %s (must be 'checker' or 'cube')", *f.decisionType)
		}
	}

	// Set dice roll filter
	diceRollFilter := false
	diceRollMode := ""
	if *f.diceFlag != "" {
		diceRollFilter = true
		parts := strings.Split(*f.diceFlag, ",")
		switch len(parts) {
		case 1:
			d1, err := strconv.Atoi(strings.TrimSpace(parts[0]))
			if err != nil || d1 < 1 || d1 > 6 {
				return SearchFilters{}, fmt.Errorf("invalid --dice value %q: die must be 1-6", *f.diceFlag)
			}
			diceRollMode = "first"
			filter.Dice[0] = d1
		case 2:
			d1, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
			d2, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err1 != nil || err2 != nil || d1 < 1 || d1 > 6 || d2 < 1 || d2 > 6 {
				return SearchFilters{}, fmt.Errorf("invalid --dice value %q: each die must be 1-6", *f.diceFlag)
			}
			diceRollMode = "both"
			filter.Dice[0] = d1
			filter.Dice[1] = d2
		default:
			return SearchFilters{}, fmt.Errorf("invalid --dice value %q: expected '5' or '5,3'", *f.diceFlag)
		}
		// The dice filter also constrains decision_type; default to CheckerAction
		// when --decision was not given (cube actions do not have a roll).
		if !decisionTypeFilter {
			decisionTypeFilter = true
			filter.DecisionType = CheckerAction
		}
	}

	// Build filter strings for the search function
	var pipCountFilter string
	if *f.pipMin > 0 || *f.pipMax > 0 {
		if *f.pipMin > 0 && *f.pipMax > 0 {
			pipCountFilter = fmt.Sprintf("p%d,%d", *f.pipMin, *f.pipMax)
		} else if *f.pipMin > 0 {
			pipCountFilter = fmt.Sprintf("p>%d", *f.pipMin)
		} else {
			pipCountFilter = fmt.Sprintf("p<%d", *f.pipMax)
		}
	}

	var winRateFilter string
	if *f.winRateMin > 0 || *f.winRateMax > 0 {
		if *f.winRateMin > 0 && *f.winRateMax > 0 {
			winRateFilter = fmt.Sprintf("w%f,%f", *f.winRateMin, *f.winRateMax)
		} else if *f.winRateMin > 0 {
			winRateFilter = fmt.Sprintf("w>%f", *f.winRateMin)
		} else {
			winRateFilter = fmt.Sprintf("w<%f", *f.winRateMax)
		}
	}

	var moveErrorFilter string
	if *f.moveErrorMin > 0 || *f.moveErrorMax > 0 {
		if *f.moveErrorMin > 0 && *f.moveErrorMax > 0 {
			moveErrorFilter = fmt.Sprintf("E%f,%f", *f.moveErrorMin, *f.moveErrorMax)
		} else if *f.moveErrorMin > 0 {
			moveErrorFilter = fmt.Sprintf("E>%f", *f.moveErrorMin)
		} else {
			moveErrorFilter = fmt.Sprintf("E<%f", *f.moveErrorMax)
		}
	}

	var player1CheckerOffFilter string
	if *f.checkerOff1Min > 0 {
		player1CheckerOffFilter = fmt.Sprintf("o>%d", *f.checkerOff1Min-1)
	}

	var player2CheckerOffFilter string
	if *f.checkerOff2Min > 0 {
		player2CheckerOffFilter = fmt.Sprintf("O>%d", *f.checkerOff2Min-1)
	}

	// Set cube value filter
	includeCube := false
	if *f.cubeValue > 0 {
		includeCube = true
		filter.Cube.Value = *f.cubeValue
	}

	// Set score filter
	includeScore := false
	if *f.score1 >= 0 || *f.score2 >= 0 || *f.matchLength > 0 {
		includeScore = true
		if *f.score1 >= 0 {
			filter.Score[0] = *f.score1
		}
		if *f.score2 >= 0 {
			filter.Score[1] = *f.score2
		}
	}

	// Comment-presence filter. The two flags are the CLI spelling of one
	// tri-state, so asking for both at once is a user error worth naming rather
	// than an empty result set to puzzle over.
	commentFilter := ""
	switch {
	case *f.hasComment && *f.noComment:
		return SearchFilters{}, fmt.Errorf("--has-comment and --no-comment are mutually exclusive")
	case *f.hasComment:
		commentFilter = "has"
	case *f.noComment:
		commentFilter = "none"
	}

	// A closed vocabulary is worth refusing on rather than filtering silently:
	// `--phase raceing` would otherwise return nothing and look like an answer.
	phaseFilter, err := normaliseClosedList(*f.phase, "--phase", func(v string) bool {
		_, ok := domain.ParseGamePhase(v)
		return ok
	})
	if err != nil {
		return SearchFilters{}, err
	}
	typeFilter, err := normaliseClosedList(*f.gameType, "--game-type", func(v string) bool {
		_, ok := domain.ParseGameType(v)
		return ok
	})
	if err != nil {
		return SearchFilters{}, err
	}
	originFilter, err := normaliseClosedList(*f.commentOrigin, "--comment-origin", func(v string) bool {
		return string(domain.ParseCommentOrigin(v)) == strings.ToLower(strings.TrimSpace(v))
	})
	if err != nil {
		return SearchFilters{}, err
	}

	corpus, err := f.corpusFilters()
	if err != nil {
		return SearchFilters{}, err
	}

	return SearchFilters{
		PlayerFilter:             corpus.PlayerFilter,
		OpponentFilter:           corpus.OpponentFilter,
		TournamentNameFilter:     corpus.TournamentNameFilter,
		RoundFilter:              corpus.RoundFilter,
		MatchLengthFilter:        corpus.MatchLengthFilter,
		AwayFilter:               corpus.AwayFilter,
		OpponentAwayFilter:       corpus.OpponentAwayFilter,
		CrawfordFilter:           corpus.CrawfordFilter,
		MarginFilter:             corpus.MarginFilter,
		MatchDateFilter:          corpus.MatchDateFilter,
		PlayerPRFilter:           corpus.PlayerPRFilter,
		AnalysisProvenanceFilter: corpus.AnalysisProvenanceFilter,
		CubeResponseFilter:       corpus.CubeResponseFilter,
		Filter:                   filter,
		GamePhaseFilter:          phaseFilter,
		GameTypeFilter:           typeFilter,
		CommentOriginFilter:      originFilter,
		CommentAuthorFilter:      quotedToken("au", *f.commentAuthor),
		IncludeCube:              includeCube,
		IncludeScore:             includeScore,
		PipCountFilter:           pipCountFilter,
		WinRateFilter:            winRateFilter,
		MoveErrorFilter:          moveErrorFilter,
		Player1CheckerOffFilter:  player1CheckerOffFilter,
		Player2CheckerOffFilter:  player2CheckerOffFilter,
		DecisionTypeFilter:       decisionTypeFilter,
		DiceRollFilter:           diceRollFilter,
		DiceRollMode:             diceRollMode,
		MatchIDsFilter:           *f.matchIDsFlag,
		TournamentIDsFilter:      *f.tournamentIDsFlag,
		PositionIDsFilter:        *f.positionIDsFlag,

		IndividuallyImportedFilter: *f.individual,
		FlaggedFilter:              *f.flagged,
		CommentFilter:              commentFilter,
	}, nil
}

// corpusFilters renders the corpus flags as the tokens the query language
// would have produced, so a flag and its token are one filter, not two.
func (f *searchFlags) corpusFilters() (SearchFilters, error) {
	var out SearchFilters
	name := strings.TrimSpace(*f.player)
	switch {
	case *f.seatOnly && name == "":
		return out, fmt.Errorf("--seat-only needs --player")
	case *f.seatOnly:
		out.PlayerFilter = quotedToken("pl!", name)
	default:
		out.PlayerFilter = quotedToken("pl", name)
	}
	out.OpponentFilter = quotedToken("op", *f.opponent)
	out.TournamentNameFilter = quotedToken("tn", *f.tournamentName)
	out.RoundFilter = joinList(*f.round)
	out.MatchLengthFilter = comparisonToken("ml", *f.matchLengths, ":")
	out.AwayFilter = comparisonToken("aw", *f.away, ":")
	out.OpponentAwayFilter = comparisonToken("AW", *f.opponentAway, ":")
	out.MarginFilter = comparisonToken("mg", *f.margin, "")
	switch c := strings.ToLower(strings.TrimSpace(*f.crawford)); c {
	case "", domain.CrawfordGame, domain.CrawfordAfter:
		out.CrawfordFilter = c
	default:
		return out, fmt.Errorf("--crawford: unknown value %q (game, post)", *f.crawford)
	}
	out.MatchDateFilter = comparisonToken("md", *f.matchDate, ":")
	out.PlayerPRFilter = comparisonToken("pr", *f.playerPR, "")
	analysis, err := normaliseClosedList(*f.analysis, "--analysis", provenanceValue.MatchString)
	if err != nil {
		return out, err
	}
	out.AnalysisProvenanceFilter = analysis
	switch cr := strings.ToLower(strings.TrimSpace(*f.cubeResponse)); cr {
	case "", "double", "takepass":
		out.CubeResponseFilter = cr
	default:
		return out, fmt.Errorf("--cube-response: unknown value %q (double, takepass)", *f.cubeResponse)
	}
	return out, nil
}

// quotedToken renders a name as its `prefix"name"` token, or nothing.
func quotedToken(prefix, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return prefix + `"` + name + `"`
}

// comparisonToken prefixes a flag value with its token: a bound ('>5', '<9')
// follows the prefix directly, anything else after sep ('ml:7', 'pr4,9').
func comparisonToken(prefix, value, sep string) string {
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}
	if v[0] == '>' || v[0] == '<' {
		return prefix + v
	}
	return prefix + sep + v
}

// provenanceValue is the shape of an `ad:` value: an engine name or a depth.
var provenanceValue = regexp.MustCompile(`^(?:[a-z][a-z0-9]*|\d+ply\+?)$`)

// joinList turns a comma-separated flag value into the ";"-separated form of
// the filter fields.
func joinList(value string) string {
	var out []string
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return strings.Join(out, ";")
}

// normaliseClosedList turns a comma-separated flag value into the
// ";"-separated form the filter fields hold, refusing any item the vocabulary
// does not contain. Refusing matters more here than elsewhere: an unknown
// value in a closed list filters everything out, so a typo would come back as
// an empty result set that looks like an answer.
func normaliseClosedList(value, flagName string, valid func(string) bool) (string, error) {
	var out []string
	for _, item := range strings.Split(value, ",") {
		item = strings.ToLower(strings.TrimSpace(item))
		if item == "" {
			continue
		}
		if !valid(item) {
			return "", fmt.Errorf("%s: unknown value %q", flagName, item)
		}
		out = append(out, item)
	}
	return strings.Join(out, ";"), nil
}
