package database

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/report"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// StatsDateRange holds the earliest and latest match dates in the database.
type StatsDateRange struct {
	DateFrom string `json:"DateFrom"` // ISO "YYYY-MM-DD", empty if no matches
	DateTo   string `json:"DateTo"`   // ISO "YYYY-MM-DD", empty if no matches
}

// GetStatsDateRange returns the minimum and maximum match dates present in the
// database, both empty when no match has a date. legacyGetStatsDateRange is
// the parity-test reference.
func (d *Database) GetStatsDateRange() StatsDateRange {
	d.mu.RLock()
	defer d.mu.RUnlock()
	r, _ := d.store.Stats().DateRange(context.Background(), "")
	return fromStorageDateRange(r)
}

// StatsFilter defines the filtering criteria for ComputeStats.
type StatsFilter struct {
	PlayerName string
	// PlayerAliases: other spellings the same person signed under. Additive with
	// PlayerName (the filter keeps the decisions of ANY of them). See
	// storage.StatsFilter for why a single string is not enough.
	PlayerAliases []string
	// OpponentName and OpponentAliases: see storage.StatsFilter.
	OpponentName    string   `json:"OpponentName,omitempty"`
	OpponentAliases []string `json:"OpponentAliases,omitempty"`
	TournamentIDs   []int64
	DateFrom        string // ISO "YYYY-MM-DD"
	DateTo          string // ISO "YYYY-MM-DD"
	DecisionType    int    // -1=all, 0=checker, 1=cube
	MatchLength     []int
	// Provenance: see storage.StatsFilter.
	AnalysisEngine   string `json:"AnalysisEngine,omitempty"`
	MinAnalysisDepth int    `json:"MinAnalysisDepth,omitempty"`
}

// StatsTotals holds high-level counts for a stats result.
type StatsTotals struct {
	NumPositions   int `json:"NumPositions"`
	NumMatches     int `json:"NumMatches"`
	NumTournaments int `json:"NumTournaments"`
	NumDecisions   int `json:"NumDecisions"`
}

// TournamentStats holds aggregated stats for a single tournament.
type TournamentStats struct {
	ID           int64   `json:"ID"`
	Name         string  `json:"Name"`
	Date         string  `json:"Date"`
	PR           float64 `json:"PR"`
	MWC          float64 `json:"MWC"`
	NumDecisions int     `json:"NumDecisions"`
	// MWC7 pools the row's (match, player) units (ADR-0075).
	MWC7 domain.MWC7 `json:"MWC7"`
}

// MatchStats holds aggregated stats for a single match.
type MatchStats struct {
	ID           int64   `json:"ID"`
	Date         string  `json:"Date"`
	PlayerName   string  `json:"PlayerName"`
	PR           float64 `json:"PR"`
	MWC          float64 `json:"MWC"`
	NumDecisions int     `json:"NumDecisions"`
	// MWC7 pools the row's (match, player) units (ADR-0075).
	MWC7 domain.MWC7 `json:"MWC7"`
}

// CubeActionStats holds aggregated stats grouped by cube action.
type CubeActionStats struct {
	Action       string  `json:"Action"`
	PR           float64 `json:"PR"`
	MWC          float64 `json:"MWC"`
	NumDecisions int     `json:"NumDecisions"`
	BlunderCount int     `json:"BlunderCount"`
}

// ErrorBucket groups decisions by magnitude of error.
type ErrorBucket struct {
	MinMP int `json:"MinMP"`
	MaxMP int `json:"MaxMP"`
	Count int `json:"Count"`
}

// BlunderEntry identifies a single bad decision.
type BlunderEntry struct {
	PositionID   int64   `json:"PositionID"`
	MatchID      int64   `json:"MatchID"`
	TournamentID int64   `json:"TournamentID"`
	ErrorMP      int64   `json:"ErrorMP"`
	MWCLoss      float64 `json:"MWCLoss"`
	Description  string  `json:"Description"`
	DecisionType int     `json:"DecisionType"` // 0=checker, 1=cube
	MatchDate    string  `json:"MatchDate"`    // ISO date string, may be empty
	PlayerNames  string  `json:"PlayerNames"`  // "Player1 vs Player2"
	// PlayedMove is the checker play ErrorMP scores, "" for a cube decision
	// (ADR-0124: the best move shown beside it comes from the same source).
	PlayedMove string `json:"PlayedMove,omitempty"`
}

// StatsResult contains all computed statistics for the given filter.
type StatsResult struct {
	Totals       StatsTotals     `json:"Totals"`
	PRGlobal     float64         `json:"PRGlobal"`
	PRInterval   domain.Interval `json:"PRInterval"` // over the selection's matches (ADR-0078)
	PRChecker    float64         `json:"PRChecker"`
	PRCube       float64         `json:"PRCube"`
	PRRolling    map[int]float64 `json:"PRRolling"`    // keyed by N: 5,10,50,100,250,500,1000
	MWCGlobal    float64         `json:"MWCGlobal"`    // sum of MWC losses across all match-play decisions
	MWCChecker   float64         `json:"MWCChecker"`   // MWC loss from checker play errors
	MWCCube      float64         `json:"MWCCube"`      // MWC loss from cube action errors
	MWCRolling   map[int]float64 `json:"MWCRolling"`   // rolling MWC loss over N most-recent decisions (same keys as PRRolling)
	MWCAvailable bool            `json:"MWCAvailable"` // true if at least one match-play decision contributed
	// MWC7 pools every (match, player) unit of the selection
	// (ADR-0075); unavailable when the selection holds no match play.
	MWC7 domain.MWC7 `json:"MWC7"`
	// MWC7Checker and MWC7Cube split MWC7 by decision type; they add up to it.
	MWC7Checker         domain.MWC7       `json:"MWC7Checker"`
	MWC7Cube            domain.MWC7       `json:"MWC7Cube"`
	SnowieGlobal        float64           `json:"SnowieGlobal"` // Snowie ER: 500×Σerr / (total checker moves, both players, forced included)
	PerTournament       []TournamentStats `json:"PerTournament"`
	PerMatch            []MatchStats      `json:"PerMatch"`
	CubeActionBreakdown []CubeActionStats `json:"CubeActionBreakdown"`
	// CubeDirections says in WHICH direction cube decisions went wrong, where
	// CubeActionBreakdown says how much they cost. Mirrors
	// storage.CubeDirections field for field (the conversion is by json tag).
	CubeDirections CubeDirections `json:"CubeDirections"`
	ErrorHistogram []ErrorBucket  `json:"ErrorHistogram"`
	TopBlunders    []BlunderEntry `json:"TopBlunders"`

	// The same decisions as above, sliced by derived phase, comment tag and
	// away × away score; mirrors storage field for field (converted by json tag).
	PerPhase []PhaseStats     `json:"PerPhase"`
	PerTag   []TagStats       `json:"PerTag"`
	PerScore []ScoreCellStats `json:"PerScore"`
	// PerGameType slices the same decisions by derived plan of play.
	PerGameType []GameTypeStats `json:"PerGameType"`
}

// GameTypeStats is one row of the per-game-type breakdown. GameType carries
// the stable token of domain.GameType ("holding", "blitz", …).
type GameTypeStats struct {
	GameType     string          `json:"GameType"`
	PR           float64         `json:"PR"`
	PRInterval   domain.Interval `json:"PRInterval"`
	NumDecisions int             `json:"NumDecisions"`
	BlunderCount int             `json:"BlunderCount"`
}

// PhaseStats is one row of the per-phase breakdown. Phase carries the stable
// token of domain.GamePhase ("opening", "middlegame", "race", "bearoff",
// "unknown").
type PhaseStats struct {
	Phase        string          `json:"Phase"`
	PR           float64         `json:"PR"`
	PRInterval   domain.Interval `json:"PRInterval"`
	NumDecisions int             `json:"NumDecisions"`
	BlunderCount int             `json:"BlunderCount"`
}

// TagStats is one row of the per-tag breakdown; Tag carries the "#". A
// position may hold several tags, so these rows do NOT sum to the total: a tag
// labels, it does not partition.
type TagStats struct {
	Tag          string          `json:"Tag"`
	PR           float64         `json:"PR"`
	PRInterval   domain.Interval `json:"PRInterval"`
	NumDecisions int             `json:"NumDecisions"`
	BlunderCount int             `json:"BlunderCount"`
}

// ScoreCellStats is one cell of the away × away matrix, read from the side of
// the player on roll — the one taking the decision. Money is money play, with
// both aways at 0; post-Crawford reads as 1-away.
type ScoreCellStats struct {
	Money        bool            `json:"Money"`
	MoverAway    int             `json:"MoverAway"`
	OpponentAway int             `json:"OpponentAway"`
	PR           float64         `json:"PR"`
	PRInterval   domain.Interval `json:"PRInterval"`
	NumDecisions int             `json:"NumDecisions"`
	BlunderCount int             `json:"BlunderCount"`
}

// CubeOfferCounts tallies the decision of the player holding the cube: Missed,
// the cube should have been offered and was not; Premature, it was offered and
// should not have been.
type CubeOfferCounts struct {
	Right       int   `json:"Right"`
	Missed      int   `json:"Missed"`
	MissedMP    int64 `json:"MissedMP"`
	Premature   int   `json:"Premature"`
	PrematureMP int64 `json:"PrematureMP"`
}

// CubeAnswerCounts tallies the decision of the player receiving the cube:
// WrongPass, a correct take was passed; WrongTake, a correct pass was taken.
type CubeAnswerCounts struct {
	Right       int   `json:"Right"`
	WrongPass   int   `json:"WrongPass"`
	WrongPassMP int64 `json:"WrongPassMP"`
	WrongTake   int   `json:"WrongTake"`
	WrongTakeMP int64 `json:"WrongTakeMP"`
}

// CubeDirections is the per-axis breakdown of cube decisions. Offering and
// answering are two decisions taken by two different players, and one can be
// late to double while taking too wide — a single aggregate would call that
// "balanced" and lose both halves.
type CubeDirections struct {
	Offer  CubeOfferCounts  `json:"Offer"`
	Answer CubeAnswerCounts `json:"Answer"`
}

// ComputeStats aggregates performance metrics for the given filter through
// the storage StatsStore, with context.Background(); prefer ComputeStatsCtx
// when the caller can cancel.
func (d *Database) ComputeStats(filter StatsFilter) (*StatsResult, error) {
	return d.ComputeStatsCtx(context.Background(), filter)
}

// StatsSummary is the public part of ComputeStats (storage.StatsSummary):
// the level of the filter's decisions without a position, match, tournament,
// opponent or tag in it.
func (d *Database) StatsSummary(filter StatsFilter) (*storage.StatsSummary, error) {
	return d.StatsSummaryCtx(context.Background(), filter)
}

// StatsSummaryCtx is StatsSummary with a caller-supplied context.
func (d *Database) StatsSummaryCtx(ctx context.Context, filter StatsFilter) (*storage.StatsSummary, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	r, err := d.store.Stats().Compute(ctx, "", toStorageStatsFilter(filter))
	if err != nil {
		return nil, err
	}
	return storage.SummaryOf(r), nil
}

// ComputeStatsCtx is ComputeStats with a caller-supplied context that aborts
// the in-flight aggregation queries.
func (d *Database) ComputeStatsCtx(ctx context.Context, filter StatsFilter) (*StatsResult, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	r, err := d.store.Stats().Compute(ctx, "", toStorageStatsFilter(filter))
	if err != nil {
		return nil, err
	}
	return fromStorageStatsResult(r), nil
}

// SelectionSpec describes what the user selected in the stats panel (a click on
// a bar, point, or row). The frontend passes this to GetPositionIDsByStatsSelection
// to obtain the matching position IDs for navigation.
type SelectionSpec struct {
	Kind string // "all", "checker", "cube", "cube_action", "cube_direction",
	// "error_bucket", "tournament", "match",
	// "last_n", "position", "top_blunders", "breakdown", "blunders",
	// "bias", "family_window", "time_band"
	// ("blunders": the decisions at or above the library's blunder threshold)
	CubeAction string // matches analysis.best_cube_action verbatim ("No Double", "Double, Take"…)
	// CubeCell, for Kind "cube_direction", names one cell of the cube matrix:
	// "offer_right" | "offer_missed" | "offer_premature" |
	// "answer_right" | "answer_wrong_pass" | "answer_wrong_take".
	CubeCell      string
	BucketMinMP   int // inclusive
	BucketMaxMP   int // exclusive; -1 = +∞
	TournamentID  int64
	MatchID       int64
	LastN         int
	PositionID    int64
	OnlyWithError bool // for "cube_action", "checker", "cube" → error > 0
	// Breakdown ("phase", "game_type", "tag", "score") and BreakdownKey name
	// one breakdown row for Kind "breakdown"; OnlyBlunders keeps its
	// positions holding a blunder (storage.SelectionSpec).
	Breakdown    string
	BreakdownKey string
	OnlyBlunders bool
	// One count of the directional biases, for Kind "bias"
	// (storage.SelectionSpec).
	Bias      string
	BiasScore string
	BiasSide  string
	// One window of a studied family, for Kind "family_window".
	GameType   string
	FamilyKind string
	StudiedOn  string
	Window     string
	// One row of the time errors, for Kind "time_band"; the filter is not
	// read, MatchIDs narrows the row to those matches as the table was.
	Player     string
	TimeBucket int
	MatchIDs   []int64
}

// BreakdownPositionCount mirrors storage.BreakdownPositionCount.
type BreakdownPositionCount struct {
	Positions int `json:"Positions"`
	Blunders  int `json:"Blunders"`
}

// GetStatsBreakdownPositionCounts counts the positions behind each breakdown
// row: dimension → row key → counts. Each figure is the length of the list a
// "breakdown" selection of that row loads.
func (d *Database) GetStatsBreakdownPositionCounts(filter StatsFilter) (map[string]map[string]BreakdownPositionCount, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	r, err := d.store.Stats().BreakdownPositionCounts(context.Background(), "", toStorageStatsFilter(filter))
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]BreakdownPositionCount, len(r))
	for dim, rows := range r {
		m := make(map[string]BreakdownPositionCount, len(rows))
		for k, c := range rows {
			m[k] = BreakdownPositionCount(c)
		}
		out[dim] = m
	}
	return out, nil
}

// GetPositionIDsByStatsSelection resolves a user selection made in the Stats
// panel into a deduplicated list of position IDs. The StatsFilter is always
// applied so that the IDs correspond exactly to what is displayed in the panel
// (invariant: "ce qu'on clique = ce qu'on voit").
func (d *Database) GetPositionIDsByStatsSelection(filter StatsFilter, sel SelectionSpec) ([]int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().PositionIDsBySelection(context.Background(), "", toStorageStatsFilter(filter), toStorageSelectionSpec(sel))
}

// GetPositionIDsByTournament returns all position IDs belonging to the given
// tournament, regardless of any stats filter. Used when the user explicitly
// reopens a tournament.
func (d *Database) GetPositionIDsByTournament(tournamentID int64) ([]int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().PositionIDsByTournament(context.Background(), "", tournamentID)
}

// GetPositionIDsByMatch returns all position IDs belonging to the given match,
// regardless of any stats filter. Used when the user explicitly reopens a match.
// GetPositionIDsByMatch delegates to the storage StatsStore.
func (d *Database) GetPositionIDsByMatch(matchID int64) ([]int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().PositionIDsByMatch(context.Background(), "", matchID)
}

// PlayerFrequency pairs a player name with the number of matches in which they appear.
type PlayerFrequency struct {
	Name  string
	Count int
}

// PlayerRow is one line of the players table. Mirrors storage.PlayerRow; see
// its doc for what each figure means and why a row is a name rather than a
// person.
type PlayerRow struct {
	Name string `json:"name"`

	Matches int `json:"matches"`
	Wins    int `json:"wins"`
	Losses  int `json:"losses"`

	Decisions        int `json:"decisions"`
	CheckerDecisions int `json:"checker_decisions"`
	CubeDecisions    int `json:"cube_decisions"`

	PR        float64 `json:"pr"`
	PRChecker float64 `json:"pr_checker"`
	PRCube    float64 `json:"pr_cube"`

	SnowieER float64 `json:"snowie_er"`

	Errors   int `json:"errors"`
	Blunders int `json:"blunders"`

	// LuckRateMP is the average luck per MEASURED roll, in signed millipoints,
	// and LuckKnown says whether anything was measured at all. Callers must
	// test LuckKnown rather than the rate: a player whose matches carry no luck
	// would otherwise be shown with a perfectly average luck nobody measured
	// (ADR-0010).
	LuckRateMP float64 `json:"luck_rate_mp"`
	LuckKnown  bool    `json:"luck_known"`
	LuckRolls  int     `json:"luck_rolls"`
	// MWC7 is the player's 7-point MWC loss over their matches (ADR-0075).
	MWC7 domain.MWC7 `json:"mwc7"`
}

// GetPlayerTable returns one statistics row per player over the matches the
// filter retains, for the Players tab of the Stats panel. It delegates to the
// storage StatsStore, whose contract also states what the filter honours
// (dates, tournaments, match lengths) and what it ignores by design (the player
// selection and the decision type).
func (d *Database) GetPlayerTable(filter StatsFilter) ([]PlayerRow, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	rows, err := d.store.Stats().PlayerTable(context.Background(), "", toStorageStatsFilter(filter))
	if err != nil {
		return nil, err
	}
	out := make([]PlayerRow, 0, len(rows))
	for _, r := range rows {
		y := PlayerRow{
			Name:             r.Name,
			Matches:          r.Matches,
			Wins:             r.Wins,
			Losses:           r.Losses,
			Decisions:        r.Decisions,
			CheckerDecisions: r.CheckerDecisions,
			CubeDecisions:    r.CubeDecisions,
			PR:               r.PR,
			PRChecker:        r.PRChecker,
			PRCube:           r.PRCube,
			SnowieER:         r.SnowieER,
			Errors:           r.Errors,
			Blunders:         r.Blunders,
			LuckRolls:        r.LuckRolls,
			MWC7:             r.MWC7,
		}
		y.LuckRateMP, y.LuckKnown = r.LuckRateMP()
		out = append(out, y)
	}
	return out, nil
}

// GetStatsAnalysisEngines returns the engine labels present in the analyses,
// the options of the Stats engine filter.
func (d *Database) GetStatsAnalysisEngines() ([]string, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().AnalysisEngines(context.Background(), "")
}

// GetAllPlayerNames returns all player names found in the match table, ranked by
// the total number of matches (player1 + player2 appearances) descending.
// Ties are sorted alphabetically.
func (d *Database) GetAllPlayerNames() ([]PlayerFrequency, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	p, err := d.store.Stats().PlayerNames(context.Background(), "")
	if err != nil {
		return nil, err
	}
	return fromStoragePlayerFreq(p), nil
}

// GetMatchTextValues returns the distinct event names ("event") or locations
// ("location") of the matches, most frequent first, ties alphabetical: the
// suggestions of the transcription metadata pane.
func (d *Database) GetMatchTextValues(field string) ([]string, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	rows, err := d.store.Stats().MatchTextValues(context.Background(), "", storage.MatchTextField(field))
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return out, nil
}

// applyMatchBadges fills the per-player PR/MWC badge fields of every match in
// the slice. Callers hold the read lock. Scoped to these matches, so the cost
// follows the page shown, not the database.
func (d *Database) applyMatchBadges(matches []Match) error {
	if len(matches) == 0 {
		return nil
	}
	ids := make([]int64, len(matches))
	for i := range matches {
		ids[i] = matches[i].ID
	}
	badges, err := d.store.Stats().MatchBadges(context.Background(), "", ids)
	if err != nil {
		return err
	}
	for i := range matches {
		if b, ok := badges[matches[i].ID]; ok {
			matches[i].PR = b.PR
			matches[i].MWCLoss = b.MWCLoss
			matches[i].PR2 = b.PR2
			matches[i].MWCLoss2 = b.MWCLoss2
			matches[i].MWC7 = b.MWC7
			matches[i].MWC7P2 = b.MWC7P2
		}
	}
	return nil
}

// applyTournamentBadges fills the aggregate PR/MWC badge fields of every
// tournament in the slice from the storage backend.
func (d *Database) applyTournamentBadges(tournaments []Tournament) error {
	if len(tournaments) == 0 {
		return nil
	}
	badges, err := d.store.Stats().TournamentBadges(context.Background(), "")
	if err != nil {
		return err
	}
	for i := range tournaments {
		if b, ok := badges[tournaments[i].ID]; ok {
			tournaments[i].PR = b.PR
			tournaments[i].MWCLoss = b.MWCLoss
			tournaments[i].RefPlayer = b.RefPlayer
			tournaments[i].MWC7 = b.MWC7
		}
	}
	return nil
}

// MatchPlayerDetailStats holds per-player statistics for a single match.
type MatchPlayerDetailStats struct {
	// Overall
	TotalDecisions   int     `json:"total_decisions"`
	TotalErrors      int     `json:"total_errors"`
	TotalBlunders    int     `json:"total_blunders"`
	TotalEquityError float64 `json:"total_equity_error"` // sum of errors in EMG
	PR               float64 `json:"pr"`
	MWCLoss          float64 `json:"mwc_loss"`
	// MWC7 is MWCLoss rescaled to seven points (ADR-0075).
	MWC7 domain.MWC7 `json:"mwc7"`

	// Checker play
	CheckerDecisions   int     `json:"checker_decisions"`
	CheckerErrors      int     `json:"checker_errors"`
	CheckerBlunders    int     `json:"checker_blunders"`
	CheckerEquityError float64 `json:"checker_equity_error"` // in EMG
	PRChecker          float64 `json:"pr_checker"`
	CheckerMWCLoss     float64 `json:"checker_mwc_loss"`

	// Cube play: doubling decisions
	DoubleDecisions   int     `json:"double_decisions"`
	DoubleErrors      int     `json:"double_errors"`
	DoubleBlunders    int     `json:"double_blunders"`
	DoubleEquityError float64 `json:"double_equity_error"` // in EMG
	DoubleMWCLoss     float64 `json:"double_mwc_loss"`

	// Cube play: take/pass decisions
	TakeDecisions   int     `json:"take_decisions"`
	TakeErrors      int     `json:"take_errors"`
	TakeBlunders    int     `json:"take_blunders"`
	TakeEquityError float64 `json:"take_equity_error"` // in EMG
	TakeMWCLoss     float64 `json:"take_mwc_loss"`

	// Combined cube PR
	PRCube      float64 `json:"pr_cube"`
	CubeMWCLoss float64 `json:"cube_mwc_loss"`

	// Snowie Error Rate: 500 × Σerr(player) / (anTotalMoves[P1]+anTotalMoves[P2]).
	// Denominator = total checker moves for both players (forced included, cube excluded).
	// This is asymmetric per player (gnuBG formatgs.c:415-424 convention).
	SnowieER float64 `json:"snowie_er"`
}

// MatchDetailStats holds per-player statistics for a single match.
type MatchDetailStats struct {
	MatchID int64                  `json:"match_id"`
	Player1 MatchPlayerDetailStats `json:"player1"`
	Player2 MatchPlayerDetailStats `json:"player2"`
}

// GetMatchMoveGrades scores every Move of a match by its own play and grades
// it at the library's error and blunder thresholds (ADR-0046), for the Match
// panel's Transcript.
func (d *Database) GetMatchMoveGrades(matchID int64) ([]storage.MoveGrade, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().MatchMoveGrades(context.Background(), "", matchID)
}

// GetMatchDecisionLosses lists every Move of a match with the winning chances
// its play cost (a fraction, nil when unscored), for the Match panel's
// per-decision chart and `match --format summary`.
func (d *Database) GetMatchDecisionLosses(matchID int64) ([]storage.DecisionLoss, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().MatchDecisionLosses(context.Background(), "", matchID)
}

// GetMatchWinTrace is player 1's match winning chances before and after
// every decision of a match, for the Match sheet's curve and `match`.
func (d *Database) GetMatchWinTrace(matchID int64) (storage.MatchWinTrace, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().MatchWinTrace(context.Background(), "", matchID)
}

// GetMatchReview is a match's study summary (ADR-0078), for the Match panel's
// review and `match --format summary`.
func (d *Database) GetMatchReview(matchID int64) (storage.MatchReview, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().MatchReview(context.Background(), "", matchID)
}

// GetTournamentReview is one player's review of a tournament (ADR-0081),
// for the Tournaments panel; an empty player is the one who played the most
// of its matches.
func (d *Database) GetTournamentReview(tournamentID int64, player string) (storage.TournamentReview, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().TournamentReview(context.Background(), "", tournamentID, player)
}

// GetTournamentReviews is GetTournamentReview for several players in one
// call, in the order asked; no player is the default one.
func (d *Database) GetTournamentReviews(tournamentID int64, players []string) ([]storage.TournamentReview, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().TournamentReviews(context.Background(), "", tournamentID, players)
}

// GetMatchTimeSummary adds up the decision times of a match per player and
// counts the turns played past the reserve of the Cadence it was played under,
// for the Match panel's time summary.
func (d *Database) GetMatchTimeSummary(matchID int64) (storage.MatchTimeSummary, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().MatchTimeSummary(context.Background(), "", matchID)
}

// GetTimeErrors crosses the time taken over decisions with the error they
// cost, per player and duration band, for the Statistics tab: over the whole
// database, or over matchIDs alone when it is non-empty.
func (d *Database) GetTimeErrors(matchIDs []int64) ([]storage.TimeErrorRow, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.store.Stats().TimeErrors(context.Background(), "", matchIDs)
}

// GetMatchDetailStats computes per-player statistics for the given match.
// legacyGetMatchDetailStats is the parity-test reference, pinned against
// eXtreme Gammon values in TestStatsParity.
func (d *Database) GetMatchDetailStats(matchID int64) (*MatchDetailStats, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	m, err := d.store.Stats().MatchDetail(context.Background(), "", matchID)
	if err != nil {
		return nil, err
	}
	return fromStorageMatchDetail(m), nil
}

// StatsReportHTML is StatsReportHTMLCtx with context.Background(), the shape
// the desktop bindings call.
func (d *Database) StatsReportHTML(filter StatsFilter, lang string, diagrams map[int64]string) (string, error) {
	return d.StatsReportHTMLCtx(context.Background(), filter, lang, diagrams)
}

// StatsReportHTMLCtx renders the self-contained HTML report of filter (package
// report), written in lang (English when it has no catalogue). diagrams maps a
// position id to a ready SVG the caller drew itself, as the desktop app does in
// the board palette on screen; a position it does not cover gets the built-in
// diagram, and nil leaves every diagram to it.
func (d *Database) StatsReportHTMLCtx(ctx context.Context, filter StatsFilter, lang string, diagrams map[int64]string) (string, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	var draw report.Diagrammer
	if len(diagrams) > 0 {
		draw = func(p *domain.Position) string {
			if svg, ok := diagrams[p.ID]; ok && svg != "" {
				return svg
			}
			return report.Diagram(p)
		}
	}
	return report.Build(ctx, d.store, "", toStorageStatsFilter(filter), lang, draw)
}
