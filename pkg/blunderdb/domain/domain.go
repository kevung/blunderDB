// Package domain holds the core backgammon domain types shared across the
// blunderDB engine, persistence layer, CLI and GUI. It has no dependencies
// beyond the standard library so it can be imported by any other package.
package domain

import (
	"fmt"
	"strings"
	"time"
)

const (
	NumPoints = 24
	BlackBar  = 25
	WhiteBar  = 0
	None      = -1
	Black     = 0
	White     = 1
	// ExcludeEmpty marks, in an exclusion ("Sauf") structure only, a point that must
	// contain NO checker of any colour. Stored as a board Point{Checkers:1, Color:ExcludeEmpty}.
	ExcludeEmpty = 2
)

const (
	Unlimited    = -1
	PostCrawford = 0
	Crawford     = 1
)

const (
	CheckerAction = iota
	CubeAction
)

const (
	NoDouble = iota
	Double
	ReDouble
	TooGood
	Take
	Pass
	Beaver
)

const (
	DatabaseVersion = "2.70.0"

	// MinReaderVersion is the oldest schema version a binary must speak to
	// open a database this binary has opened for writing. Raised only when a
	// binary of an older schema would write rows the newer one cannot trust:
	// from 2.50.0 on, an analysis written without the per-move columns of
	// 2.50 is never re-derived.
	//
	// 2.70's video pieces (match_videos) do not raise it. A 2.50-2.69 binary
	// reads and writes match.video_source alone, which 2.70 keeps as a copy
	// of the first piece's source; when such a binary attaches another
	// video, the piece no longer matches that column and a 2.70 reader
	// drops its link and interval rather than apply them to the other video
	// (storage.FirstVideoOf). No row the newer one cannot read, and refusing
	// every older binary for a rare gesture would cost more than it spares.
	MinReaderVersion = "2.50.0"

	// CheckerSourcesReaderVersion is the floor a database is raised to when
	// it first stores an analysis blob carrying per-source checker
	// evaluations (binary format version 2): a binary of an older schema
	// refuses that blob, and rewriting the analysis would drop the sources.
	// Raised by the write itself, never at open, so a library that holds no
	// such blob stays readable by 2.50 to 2.57 (ADR-0113).
	CheckerSourcesReaderVersion = "2.58.0"

	// CheckerScoringReaderVersion is the floor a database holding per-source
	// checker evaluations is raised to, by the 2.64.0 step and by every write
	// of such a blob: a binary of 2.58 to 2.63 reads the blob but would score
	// its plays across engines from the merged view, and nothing would score
	// them again (ADR-0124). A library without sources stays readable by
	// 2.50 on.
	CheckerScoringReaderVersion = "2.64.0"

	// XGLevelsReaderVersion is the floor a database is raised to by the first
	// analysis labelled "XG Roller+" it stores: an older binary does not rank
	// that label, so its merges let any ply replace such an analysis, and it
	// writes XG's levels under wrong names, which nothing renames once the
	// 2.68.0 step has run.
	XGLevelsReaderVersion = "2.68.0"

	// CubelessReaderVersion is the floor a database is raised to by the first
	// cube analysis it stores: an older binary writes the cubeless equities of
	// one wrong (zero, on the doubler's side, or with the double unpriced),
	// which nothing repairs once the 2.69.0 step has run.
	CubelessReaderVersion = "2.69.0"

	// MatchResultReaderVersion is the floor a database is raised to when it
	// first stores a match with a known result (final score and winner): a
	// binary of an older schema would add matches whose result stays unknown
	// for good, since nothing derives it after the migration. Raised by the
	// write itself, never at open nor by the migration's backfill, so a
	// library this schema has added no result to stays readable by older
	// binaries (ADR-0114).
	MatchResultReaderVersion = "2.59.0"
)

// Anki deck source types
const (
	AnkiSourceCollection = "collection"
	AnkiSourceSearch     = "search"
	// AnkiSourceScores is the deck of score cards (ADR-0042 rule 2), filled by
	// the application with the 36 unordered scores of 2-9 away. Never created
	// on its own: 36 cards due on day one is a debt nobody contracted.
	AnkiSourceScores = "scores"
)

// What an Anki card asks about (ADR-0042 rule 1). The kind decides what Key
// names: a position's id, or an unordered score such as "3:5".
const (
	AnkiKindPosition = "position"
	AnkiKindScore    = "score"
)

// AnkiDeck represents a spaced repetition deck
type AnkiDeck struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	SourceType    string `json:"sourceType"`    // "collection" or "search"
	SourceID      int64  `json:"sourceId"`      // collection ID (if source is collection)
	SourceCommand string `json:"sourceCommand"` // search command (if source is search)
	// The scheduling settings are those in force (ADR-0123): the deck's own
	// value for a setting Own names, the library default for the others.
	RequestRetention float64 `json:"requestRetention"` // target retention rate (0.7-0.99)
	MaximumInterval  float64 `json:"maximumInterval"`  // max days between reviews
	EnableFuzz       bool    `json:"enableFuzz"`       // add randomness to intervals
	// SessionLimit caps how many cards one sitting serves (ADR-0026 rule 3).
	// Nil is no limit; zero serves no card at all, which freezes a deck.
	SessionLimit *int `json:"sessionLimit"`
	// NewPerDay caps the new cards introduced per day; nil is no cap.
	NewPerDay *int `json:"newPerDay"`
	// DayStartHour is the local hour at which the deck's day begins.
	DayStartHour int `json:"dayStartHour"`
	// Own names the settings that are the deck's own (AnkiSettingNames).
	Own       []string `json:"own"`
	CardCount int      `json:"cardCount"` // total cards
	DueCount  int      `json:"dueCount"`  // cards due for review
	NewCount  int      `json:"newCount"`  // new cards not yet reviewed
	// The three queue counters (AnkiFilterNew, AnkiFilterLearning,
	// AnkiFilterReview) and NewToday, the new cards the day's quota still
	// lets the queue serve: min(NewAvailable, quota).
	NewAvailable  int    `json:"newAvailable"`
	NewToday      int    `json:"newToday"`
	LearningCount int    `json:"learningCount"`
	ReviewCount   int    `json:"reviewCount"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// AnkiCard represents a single FSRS card: what it asks about is its Kind and
// Key (ADR-0042 rule 1), the rest is scheduling state.
//
// PositionID is 0 for a card that is not a position — the column is NULL in
// the database, which is what keeps the foreign key honest. Read Kind, never
// "PositionID != 0", when deciding what a card is.
type AnkiCard struct {
	ID     int64 `json:"id"`
	DeckID int64 `json:"deckId"`
	// Kind is AnkiKindPosition or AnkiKindScore; Key is the position id as
	// text, or the unordered score ("3:5").
	Kind          string  `json:"kind"`
	Key           string  `json:"key"`
	PositionID    int64   `json:"positionId"`
	Due           string  `json:"due"`
	Stability     float64 `json:"stability"`
	Difficulty    float64 `json:"difficulty"`
	ElapsedDays   int     `json:"elapsedDays"`
	ScheduledDays int     `json:"scheduledDays"`
	Reps          int     `json:"reps"`
	Lapses        int     `json:"lapses"`
	State         int     `json:"state"` // 0=New, 1=Learning, 2=Review, 3=Relearning
	LastReview    string  `json:"lastReview"`
	// Suspended keeps the card out of every session until lifted; BuriedUntil,
	// when set, keeps it out until that moment.
	Suspended   bool   `json:"suspended"`
	BuriedUntil string `json:"buriedUntil,omitempty"`
}

// AnkiReviewCard is the card plus, for a position card, the position it asks
// about. A score card carries the zero Position: its whole question is the
// card's Key, and the review view builds the score sheet from it.
type AnkiReviewCard struct {
	Card     AnkiCard `json:"card"`
	Position Position `json:"position"`
}

// AnkiReviewLog is one recorded review event: the rating given to a card and
// the FSRS scheduling outcome. It is append-only and powers retention/streak
// statistics, the review heatmap and a faithful undo of the last review.
type AnkiReviewLog struct {
	ID     int64 `json:"id"`
	CardID int64 `json:"cardId"`
	DeckID int64 `json:"deckId"`
	// The reviewed card's kind and key, copied at review time so the journal
	// stays readable after the card is gone. PositionID is 0 (NULL in the
	// database) for anything that is not a position.
	Kind          string  `json:"kind"`
	Key           string  `json:"key"`
	PositionID    int64   `json:"positionId"`
	Rating        int     `json:"rating"`        // 1=Again, 2=Hard, 3=Good, 4=Easy
	State         int     `json:"state"`         // FSRS state recorded at review time
	Stability     float64 `json:"stability"`     // stability after the review
	Difficulty    float64 `json:"difficulty"`    // difficulty after the review
	ElapsedDays   int     `json:"elapsedDays"`   // days since the previous review
	ScheduledDays int     `json:"scheduledDays"` // interval granted by this review
	ReviewedAt    string  `json:"reviewedAt"`
}

// AnkiForecastDay is one day of the due-cards forecast: how many cards come due
// on that calendar day. The first day (offset 0) also absorbs every overdue
// card, so a study planner can show the immediate backlog plus the load ahead.
type AnkiForecastDay struct {
	Day string `json:"day"` // calendar day in UTC, formatted YYYY-MM-DD
	Due int    `json:"due"` // cards due on that day
}

// AnkiRetention is what a deck's review log says about retention: the pass rate
// actually measured, read against the target the user chose.
//
// It is an observation and never a control (ADR-0026 rule 5): steering the
// target to chase the outcome is the one mechanism FSRS's authors reject, and
// go-fsrs ships no weight trainer to close the gap the documented way.
type AnkiRetention struct {
	SampleSize        int     `json:"sampleSize"`        // review-state reviews considered
	ObservedRetention float64 `json:"observedRetention"` // measured pass rate (rating >= Hard)
	TargetRetention   float64 `json:"targetRetention"`   // the deck's request_retention
}

// AnkiRetentionMinSample is the smallest review-state sample worth reporting a
// measured retention for. Below it, a pass rate over three reviews would read
// as fact while being noise, so callers name the absence instead of printing a
// number.
const AnkiRetentionMinSample = 20

// AnkiDefaultMaximumInterval is the maximum interval, in days, a newly created
// deck starts with (ADR-0026 rule 7).
//
// One year, not Anki's 36500 days: a position deferred by a decade has left the
// deck without anyone deciding so. The schema keeps 36500 as its column default
// so existing decks are untouched.
const AnkiDefaultMaximumInterval = 365

// AnkiDeckStats holds review statistics
type AnkiDeckStats struct {
	NewCount int `json:"newCount"`
	// NewToday is how many of NewCount the day's quota still lets the queue
	// serve (ADR-0123).
	NewToday      int `json:"newToday"`
	LearningCount int `json:"learningCount"`
	ReviewCount   int `json:"reviewCount"`
	DueCount      int `json:"dueCount"`
	TotalCount    int `json:"totalCount"`
}

// AnkiCardFilter names one of a deck's counters — AnkiDeckStats's or AnkiDeck's
// — so the positions behind a number are listed by the predicate that counted
// them, and the number and the list cannot disagree.
type AnkiCardFilter string

const (
	// AnkiFilterAll is every card: AnkiDeck.CardCount, AnkiDeckStats.TotalCount.
	AnkiFilterAll AnkiCardFilter = ""
	// AnkiFilterNew is AnkiDeckStats.NewCount: never studied, available now.
	AnkiFilterNew AnkiCardFilter = "new"
	// AnkiFilterLearning is AnkiDeckStats.LearningCount: learning or
	// relearning, available now.
	AnkiFilterLearning AnkiCardFilter = "learning"
	// AnkiFilterReview is AnkiDeckStats.ReviewCount: in review and due,
	// available now.
	AnkiFilterReview AnkiCardFilter = "review"
	// AnkiFilterDue is AnkiDeckStats.DueCount: due, available now — what a
	// study session serves.
	AnkiFilterDue AnkiCardFilter = "due"
	// AnkiFilterUnseen is AnkiDeck.NewCount: never studied, suspended or
	// buried included.
	AnkiFilterUnseen AnkiCardFilter = "unseen"
	// AnkiFilterPastDue is AnkiDeck.DueCount: due date passed, suspended or
	// buried included.
	AnkiFilterPastDue AnkiCardFilter = "pastDue"
)

// Tournament represents a tournament that organizes matches
type Tournament struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Date is the date the user entered; empty when none was.
	Date string `json:"date"`
	// EffectiveDate is Date, else the day of the tournament's earliest match
	// (YYYY-MM-DD), derived on read and never stored. Empty when neither
	// exists. The date is derived exactly when Date is empty and this is not.
	EffectiveDate string `json:"effectiveDate"`
	Location      string `json:"location"`
	// Origin says where the tournament was played, as free text the user or
	// the producing application chooses ("imported", "platform", "club"…).
	// Empty when unknown, which every tournament stored before it was.
	Origin     string  `json:"origin"`
	SortOrder  int     `json:"sortOrder"`
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
	MatchCount int     `json:"matchCount"`
	Comment    string  `json:"comment"`
	PR         float64 `json:"pr"`
	MWCLoss    float64 `json:"mwc_loss"`
	// RefPlayer is the player whose PR/MWCLoss the badge reports: the person
	// present in the most of the tournament's matches. Empty when unknown.
	RefPlayer string `json:"ref_player"`
	// MWC7 is RefPlayer's 7-point MWC loss over the tournament's matches
	// (ADR-0075).
	MWC7 MWC7 `json:"mwc7"`
}

// CommentEntry represents a comment for display in the comment wall
type CommentEntry struct {
	ID         int64  `json:"id"`
	PositionID int64  `json:"positionId"`
	Text       string `json:"text"`
	CreatedAt  string `json:"createdAt"`
	ModifiedAt string `json:"modifiedAt"`
	// Origin says who wrote this comment; it lets a match deletion spare the
	// user's notes while discarding the source file's remarks.
	Origin CommentOrigin `json:"origin"`
	// Author is the person behind the comment, free text, "" when unknown.
	// Origin says which program carried the text; Author tells a coach from
	// a student when both write in blunderDB.
	Author string `json:"author"`
	// Signature is the producer's sealed statement about Text and Author,
	// written at export and kept verbatim by an import (ADR-0099); "" when
	// the comment is not signed. Signer is what checking it found.
	Signature string         `json:"signature,omitempty"`
	Signer    *CommentSigner `json:"signer,omitempty"`
}

// CommentSigner is the issuer a signed Comment names, and whether its
// signature still covers the comment's text and author. An unverified signer
// is shown as such: a note altered in the file is flagged, never dropped.
type CommentSigner struct {
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	Verified    bool   `json:"verified"`
}

// CommentOrigin names who wrote the text a comment row currently holds.
// Re-importing the same match does not turn an imported note into the user's;
// EDITING one does, because after the edit the sentence is theirs — and that
// is what decides whether the purge spares the position (positionIsHeldSQL).
type CommentOrigin string

const (
	// CommentOriginUser — typed in blunderDB by the user.
	CommentOriginUser CommentOrigin = "user"
	// CommentOriginXG — carried by an eXtreme Gammon file.
	CommentOriginXG CommentOrigin = "xg"
	// CommentOriginGnuBG — carried by a GNU Backgammon file.
	CommentOriginGnuBG CommentOrigin = "gnubg"
	// CommentOriginBGF — carried by a Backgammon Files (.bgf) file.
	CommentOriginBGF CommentOrigin = "bgf"
	// CommentOriginUnknown — a comment from before 2.19.0, or from a source
	// that does not say. NOT treated as the user's by positionIsHeldSQL.
	CommentOriginUnknown CommentOrigin = "unknown"
)

// CommentOrigins lists every valid origin, in the order the interface shows
// them.
var CommentOrigins = []CommentOrigin{
	CommentOriginUser, CommentOriginXG, CommentOriginGnuBG,
	CommentOriginBGF, CommentOriginUnknown,
}

// ParseCommentOrigin reads an origin from its token, falling back to unknown
// for anything it does not recognise — a value written by a newer version must
// not make an older one refuse the row.
func ParseCommentOrigin(s string) CommentOrigin {
	o := CommentOrigin(strings.ToLower(strings.TrimSpace(s)))
	for _, known := range CommentOrigins {
		if o == known {
			return o
		}
	}
	return CommentOriginUnknown
}

type Point struct {
	Checkers int `json:"checkers"`
	Color    int `json:"color"`
}

type Cube struct {
	Owner int `json:"owner"`
	Value int `json:"value"`
}

type Board struct {
	Points  [NumPoints + 2]Point `json:"points"`
	Bearoff [2]int               `json:"bearoff"`
}

type Position struct {
	ID           int64  `json:"id"` // Add ID field
	Board        Board  `json:"board"`
	Cube         Cube   `json:"cube"`
	Dice         [2]int `json:"dice"`
	Score        [2]int `json:"score"`
	PlayerOnRoll int    `json:"player_on_roll"`
	DecisionType int    `json:"decision_type"`
	HasJacoby    int    `json:"has_jacoby"`
	// HasBeaver is stored beside HasJacoby (neither is hashed, ADR-0028). At
	// money an engine that takes beavers reads it (analyst.Capabilities): the
	// opponent's answer to a double may then be a beaver, and the doubler's a
	// raccoon.
	HasBeaver int `json:"has_beaver"`

	// MaxCube is the session's cube ceiling, as the log2 exponent the XGID's
	// tenth field carries (3 → the cube may not pass 8); zero means none stated.
	// Not part of the Zobrist hash, for the reason ADR-0028 gives for
	// HasJacoby. The evaluator does not model a ceiling: the field is reported
	// next to the verdict, as the visible reason blunderDB and eXtreme Gammon
	// can differ on a capped cube.
	MaxCube int `json:"max_cube"`

	// IndividuallyImported records that the position entered the database on
	// its own rather than as part of a match (ADR-0001). It is NOT part of the
	// position's identity: it must never be folded into the Zobrist hash, and
	// PositionStore.Save ORs it into the stored value, so a match import can
	// never clear it. See CONTEXT.md.
	IndividuallyImported bool `json:"individually_imported"`

	// Flagged records that the user marked this position in the source tool
	// (eXtreme Gammon stores the mark per move). Like IndividuallyImported it
	// is not hashed and is ORed in by PositionStore.Save, so a later unmarked
	// import cannot clear it; nothing in blunderDB sets or clears it. See
	// CONTEXT.md and ADR-0006.
	Flagged bool `json:"flagged"`
}

// IsMoney reports whether the position is played for money rather than at a
// match score: both away scores sit at the -1 sentinel CONTEXT.md describes.
//
// This is the one spelling of the question, so a malformed score cannot get
// two answers.
func (p *Position) IsMoney() bool {
	return p.Score[0] < 0 && p.Score[1] < 0
}

// SearchFilters bundles all filter parameters for LoadPositionsByFilters.
type SearchFilters struct {
	Filter                      Position `json:"filter"`
	ExcludeFilter               Position `json:"excludeFilter"`
	IncludeCube                 bool     `json:"includeCube"`
	IncludeScore                bool     `json:"includeScore"`
	PipCountFilter              string   `json:"pipCountFilter"`
	WinRateFilter               string   `json:"winRateFilter"`
	GammonRateFilter            string   `json:"gammonRateFilter"`
	BackgammonRateFilter        string   `json:"backgammonRateFilter"`
	Player2WinRateFilter        string   `json:"player2WinRateFilter"`
	Player2GammonRateFilter     string   `json:"player2GammonRateFilter"`
	Player2BackgammonRateFilter string   `json:"player2BackgammonRateFilter"`
	Player1CheckerOffFilter     string   `json:"player1CheckerOffFilter"`
	Player2CheckerOffFilter     string   `json:"player2CheckerOffFilter"`
	Player1BackCheckerFilter    string   `json:"player1BackCheckerFilter"`
	Player2BackCheckerFilter    string   `json:"player2BackCheckerFilter"`
	Player1CheckerInZoneFilter  string   `json:"player1CheckerInZoneFilter"`
	Player2CheckerInZoneFilter  string   `json:"player2CheckerInZoneFilter"`
	SearchText                  string   `json:"searchText"`

	// CommentFilter keeps only positions that carry a comment ("has") or none
	// ("none"); "" applies no filter. Presence only, of any origin; it is an
	// independent AND clause with SearchText, so `xco t"blot"` yields nothing
	// rather than being rejected. Match and tournament comments are never
	// consulted. See CONTEXT.md.
	CommentFilter string `json:"commentFilter"`

	// CommentOriginFilter keeps only positions carrying a comment written by
	// one of the named origins: a ";"-separated list of domain.CommentOrigin
	// values, e.g. "user" or "xg;gnubg" (the co:user token). Empty applies no
	// origin filter. It implies presence and is independent of CommentFilter,
	// so `xco co:user` returns nothing.
	CommentOriginFilter string `json:"commentOriginFilter"`

	// CommentAuthorFilter is the `au"…"` token whole (or a bare name from the
	// CLI): keeps only positions carrying a comment signed by that author,
	// compared whole and without regard to case. Empty applies no filter. It
	// implies presence and is independent of CommentFilter, like
	// CommentOriginFilter.
	CommentAuthorFilter string `json:"commentAuthorFilter"`

	// TagFilter keeps only positions whose comments carry EVERY tag named: a
	// ";"-separated list, e.g. "#prime" or "#prime;#backgame" (the #prime
	// token). Empty applies no tag filter.
	//
	// AND, where the phase and origin filters are OR: a position has one phase
	// but many tags, so naming two tags means "both". Matching is delimited
	// (#prime does not match #priming), which is why this is not a spelling of
	// the substring SearchText.
	TagFilter string `json:"tagFilter"`

	// GamePhaseFilter keeps only positions in one of the named phases: a
	// ";"-separated list of domain.GamePhase tokens, e.g. "race" or
	// "race;bearoff" (the ph:race token). Empty applies no phase filter.
	//
	// It reads the stored, derived game_phase column (ADR-0035) so it is
	// indexable; until `blunderdb repair` has computed it every row is
	// "unknown" and a phase search returns nothing.
	GamePhaseFilter string `json:"gamePhaseFilter"`

	// GameTypeFilter keeps only positions whose derived plan of play is one of
	// the named types: a ";"-separated list of domain.GameType tokens, e.g.
	// "holding" or "holding;mutualholding" (the gt:holding token). Empty
	// applies no type filter. Like GamePhaseFilter it reads a stored, derived
	// column and returns nothing until `blunderdb repair` has computed it.
	GameTypeFilter string `json:"gameTypeFilter"`

	// EncounterFilter keeps only positions met a given number of times: a
	// range expression on the number of MOVES that reached this position,
	// across every match in the library (the n>3 token). It counts move rows,
	// not matches: twice in one match is two decisions.
	EncounterFilter string `json:"encounterFilter"`

	// LikeFilter marks the query as RANKED instead of merely filtered: the
	// positions within a few plays of the target come back nearest first, the
	// distance being the fewest legal rolls, played by alternating sides, that
	// turn one checker structure into the other (engine/reach, ADR-0112).
	//
	// It is the one token that orders rather than narrows, so it composes with
	// the others (`like42 E>80`).
	LikeFilter bool `json:"likeFilter"`

	// LikeTargetID is the position the ranking is taken against — the `42` of
	// `like42`. Zero means the token was written bare and the CALLER resolves
	// it (the position browsed, or the board drawn); an unresolved bare token
	// reaching storage is an error, not an empty result.
	LikeTargetID int64 `json:"likeTargetId"`

	// LikeTargetBoard is the board a ranking compares against when no id names
	// one: the position the user has DRAWN. Not Filter, which would also make
	// the drawing a pattern every candidate must contain. Read as a position,
	// not a pattern: a point left empty means checkers borne off.
	LikeTargetBoard Position `json:"likeTargetBoard"`

	// LikeMaxDistance is the most plays a neighbour may stand from the target
	// (0 = reach.DefaultOrder). Nothing farther is ever returned, so a ranking
	// can come back EMPTY; an order beyond reach.MaxOrder is refused.
	LikeMaxDistance int `json:"likeMaxDistance"`

	Player1AbsolutePipCountFilter string `json:"player1AbsolutePipCountFilter"`
	EquityFilter                  string `json:"equityFilter"`
	DecisionTypeFilter            bool   `json:"decisionTypeFilter"`
	CubeResponseFilter            string `json:"cubeResponseFilter"` // "" = all cube decisions, "double" = double/no-double only (`dd`), "takepass" = take/pass only (`dr`); either one implies a cube decision
	DiceRollFilter                bool   `json:"diceRollFilter"`
	DiceRollMode                  string `json:"diceRollMode"`
	ExceptDiceFilter              string `json:"exceptDiceFilter"` // ";"-separated rolls to exclude, e.g. "65;54" (xD65 token)
	MovePatternFilter             string `json:"movePatternFilter"`
	DateFilter                    string `json:"dateFilter"`
	Player1OutfieldBlotFilter     string `json:"player1OutfieldBlotFilter"`
	Player2OutfieldBlotFilter     string `json:"player2OutfieldBlotFilter"`
	Player1JanBlotFilter          string `json:"player1JanBlotFilter"`
	Player2JanBlotFilter          string `json:"player2JanBlotFilter"`
	NoContactFilter               bool   `json:"noContactFilter"`
	MirrorFilter                  bool   `json:"mirrorFilter"`

	// IndividuallyImportedFilter keeps only positions the user brought into the
	// database on their own rather than inside a match (ADR-0001). A property
	// of the stored row, not of the board, so mirror search does not
	// re-evaluate it.
	IndividuallyImportedFilter bool `json:"individuallyImportedFilter"`

	// FlaggedFilter keeps only positions the user marked in the source tool.
	// Like IndividuallyImportedFilter it is a property of the stored row rather
	// than of the board, so mirror search does not re-evaluate it.
	FlaggedFilter bool `json:"flaggedFilter"`

	MoveErrorFilter string `json:"moveErrorFilter"`
	// MarginFilter is the `mg` token whole (`mg>100`, `mg<20`, `mg20,60`): how
	// far, in millipoints, the best choice stands from the next one in the
	// stored analysis — how hard the decision is, whoever played it, where
	// MoveErrorFilter scores the play. A checker play compares the two best
	// candidates; a double/no-double, no double against the double; a
	// take/pass, take against pass. A position with no analysis or a single
	// candidate has no margin and never matches.
	MarginFilter string `json:"marginFilter"`

	// DecisionTimeFilter is the `tm` token whole (`tm>30`, `tm<5`, `tm5,20`):
	// how long the player on roll took over the decision, in seconds. It keeps
	// the positions where a recorded play took that long, checker or cube
	// decision alike; a play whose duration is unknown never matches.
	DecisionTimeFilter  string `json:"decisionTimeFilter"`
	MatchIDsFilter      string `json:"matchIDsFilter"`
	TournamentIDsFilter string `json:"tournamentIDsFilter"`
	// PlayerFilter is the `pl"…"` token whole (or a bare name from the CLI and
	// the server): a player name, case-insensitive, `*` matching any run of
	// characters. `pl"…"` keeps the positions of matches where that player sat
	// at either seat; `pl!"…"` only the decisions that player took.
	PlayerFilter string `json:"playerFilter"`

	// OpponentFilter is the `op"…"` token whole: with PlayerFilter, the matches
	// where the player faced that opponent; alone, a name at either seat.
	OpponentFilter string `json:"opponentFilter"`

	// TournamentNameFilter is the `tn"…"` token whole: the tournament's name,
	// case-insensitive, `*` as a wildcard. TournamentIDsFilter is the same
	// question asked by id.
	TournamentNameFilter string `json:"tournamentNameFilter"`

	// RoundFilter lists the `rd:` values, ";"-separated, each compared with the
	// match's round text (case-insensitive, `*` as a wildcard); a match
	// satisfies one of them.
	RoundFilter string `json:"roundFilter"`

	// MatchLengthFilter is the `ml:` token whole (`ml:7`, `ml:5,9`, `ml>5`,
	// `ml<9`): the length of the match the position was met in, bounds
	// inclusive. Read on the match, as position.match_length is never written.
	MatchLengthFilter string `json:"matchLengthFilter"`

	// AwayFilter is the `aw` token whole (`aw:4`, `aw:2,5`, `aw<5`, `aw>3`):
	// how many points the player still needs (player 1, the side on roll as
	// stored), bounds inclusive — who leads and by how much, whatever the
	// match length, which MatchLengthFilter cannot say. OpponentAwayFilter is
	// the `AW` token, the same for the opponent. Read as a distance
	// (PointsAway): the sentinels 0 and 1 both count one point, and money
	// play, having no distance, never matches. In mirror search the two swap,
	// as `o` and `O` do.
	AwayFilter         string `json:"awayFilter"`
	OpponentAwayFilter string `json:"opponentAwayFilter"`

	// CrawfordFilter is the game state the `cr` (the Crawford game, cube dead)
	// and `pcr` (the games after it) tokens ask for: CrawfordGame,
	// CrawfordAfter, or CrawfordNone for both at once. Kept apart from the
	// distances so `aw:1` still says "one point to go" in either state.
	CrawfordFilter string `json:"crawfordFilter"`

	// MatchDateFilter is the `md:` token whole (`md:YYYY-MM..YYYY-MM`,
	// `md:YYYY`, `md>YYYY-MM`, `md<YYYY-MM`): the DATE OF THE MATCH, from
	// position.match_date, bounds inclusive and a month or a year covering its
	// whole span. DateFilter (`T`) is another date: when the analysis was made.
	MatchDateFilter string `json:"matchDateFilter"`

	// PlayerPRFilter is the `pr` token whole (`pr>8`, `pr<5`, `pr4,9`): the PR
	// of the whole match for the player who took the decision, read in
	// match_stats at that player's seat. A match with no PR is excluded.
	PlayerPRFilter string `json:"playerPRFilter"`

	// AnalysisProvenanceFilter lists the `ad:` values, ";"-separated and
	// lower-case: engines (`xg`, `gnubg`, `bgblitz`, `hedgehog`, `gammonnet`)
	// and depths (`3ply`, `3ply+`, `book`, `rollout`) of the verdict stored for
	// the position: the entry the provenance columns name
	// (engine.AnalysisProvenance), not the other sources kept beside it, which
	// the blob alone holds. Engines are alternatives, depths are alternatives, and one
	// of each kind must hold.
	AnalysisProvenanceFilter string `json:"analysisProvenanceFilter"`

	PositionIDsFilter     string `json:"positionIDsFilter"`
	RestrictToPositionIDs string `json:"restrictToPositionIDs"`
	// ExcludePositionIDs is the opposite narrowing, comma-separated: these rows leave the result
	// before the window, so a page stays full and a count stays true. A blank list excludes nothing.
	ExcludePositionIDs string `json:"excludePositionIDs,omitempty"`

	// Sort orders the result set. "" keeps the stable engine order (position id).
	// Analysis-backed keys ("error", "winrate", "close") order by the denormalised
	// analysis columns; positions without an analysis sort last (NULLS LAST), so
	// they are relegated, never hidden. "pip_asc"/"pip_desc" order by the pip
	// count of the side on roll, "date_asc"/"date_desc" by the date of the
	// earliest match reaching the position (none: last). See SearchOrderByClause.
	Sort string `json:"sort"`
}

// SearchOrderByClause returns the ORDER BY body (column list, without the
// "ORDER BY" keyword) for a search sort key. The search query aliases the
// position as `p` and LEFT JOINs the analysis as `a`. An unknown/empty key keeps
// the stable engine order. Used by every storage backend so the order cannot
// drift between SQLite (Desktop) and Postgres (server).
func SearchOrderByClause(sort string) string {
	switch sort {
	case "error": // biggest blunders first (largest played-move equity error)
		return "a.best_move_equity_error DESC NULLS LAST, p.id"
	case "winrate": // strongest for the player on roll
		return "a.player1_win_rate DESC NULLS LAST, p.id"
	case "close": // close cube decisions first
		return "a.is_close_cube DESC NULLS LAST, p.id"
	case "pip_asc": // positions are stored from the side on roll: pip_1 is its pip count
		return "p.pip_1 ASC NULLS LAST, p.id"
	case "pip_desc":
		return "p.pip_1 DESC NULLS LAST, p.id"
	case "date_asc": // date of the earliest match reaching the position; none sorts last
		return "p.match_date ASC NULLS LAST, p.id"
	case "date_desc":
		return "p.match_date DESC NULLS LAST, p.id"
	default:
		return "p.id"
	}
}

// MatchOrderByClause returns the ORDER BY body for a match list query, using the
// match alias `m`. Shared by every storage backend so the order cannot drift
// between SQLite (Desktop) and Postgres (server). An unknown/empty key keeps the
// default most-recent-first order (play date, falling back to import date);
// m.id is the stable tiebreaker so pagination is deterministic.
func MatchOrderByClause(sort string) string {
	return MatchOrderByClauseWithDate(sort, "COALESCE(m.match_date, m.import_date)")
}

// MatchUndatedSQLite is the SQLite predicate "col holds no date of play". A
// match without a date is stored as NULL; rows written before that rule may
// still hold an empty string or the zero time in any of the text forms the driver has
// written (RFC 3339, time.String, ...), all of which begin with the year-1 day.
func MatchUndatedSQLite(col string) string {
	return "(" + col + " IS NULL OR " + col + " = '' OR substr(" + col + ", 1, 10) = '0001-01-01')"
}

// MatchSortDateSQLite is the date expression of a match order for SQLite: an
// undated match (MatchUndatedSQLite) falls back to its import date.
// PostgreSQL stores the zero time as NULL in a TIMESTAMPTZ column, which the
// default expression already covers.
var MatchSortDateSQLite = "CASE WHEN " + MatchUndatedSQLite("m.match_date") + " THEN m.import_date ELSE m.match_date END"

// MatchOrderByClauseWithDate is MatchOrderByClause with the date expression
// of the "date" sorts chosen by the dialect.
func MatchOrderByClauseWithDate(sort, dateExpr string) string {
	switch sort {
	case "date_asc": // oldest first
		return dateExpr + " ASC, m.id ASC"
	case "length_desc": // longest matches first
		return "m.match_length DESC, m.id DESC"
	case "length_asc":
		return "m.match_length ASC, m.id ASC"
	case "player1", "player1_asc":
		return "LOWER(m.player1_name) ASC, m.id ASC"
	case "player1_desc":
		return "LOWER(m.player1_name) DESC, m.id DESC"
	case "player2", "player2_asc":
		return "LOWER(m.player2_name) ASC, m.id ASC"
	case "player2_desc":
		return "LOWER(m.player2_name) DESC, m.id DESC"
	case "tournament", "tournament_asc": // tournament name, else the event; needs the alias `t`
		return "LOWER(COALESCE(NULLIF(t.name, ''), m.event, '')) ASC, m.id ASC"
	case "tournament_desc":
		return "LOWER(COALESCE(NULLIF(t.name, ''), m.event, '')) DESC, m.id DESC"
	case "opponent": // by player names, case-insensitive
		return "LOWER(m.player1_name) ASC, LOWER(m.player2_name) ASC, m.id ASC"
	default: // "date" / "" — most recent first
		return dateExpr + " DESC, m.id DESC"
	}
}

// ExportOptions bundles all parameters for ExportDatabase.
type ExportOptions struct {
	ExportPath string     `json:"exportPath"`
	Positions  []Position `json:"positions"`
	// PositionIDs is the preferred way to say *which* positions to export: the exporter
	// reads them from the source database, in the order given, instead of the GUI
	// shipping every Position as JSON across the IPC. Positions wins when set, for
	// callers holding positions that are not in the database.
	PositionIDs []int64 `json:"positionIDs"`
	// Search is a query of the search bar whose result is the positions to
	// export: the same scope as PositionIDs, named by what the positions are
	// instead of by id. It is read once, against the source, and refused with
	// PositionIDs, Positions or AllPositions. Like PositionIDs it makes the
	// export a pick: WholeLibrary is dropped, and a family leaves only when
	// its own ids are named.
	Search string `json:"search,omitempty"`
	// AllPositions exports every position of the database without listing
	// them. Positions and PositionIDs win over it when set.
	AllPositions bool `json:"allPositions"`
	// WholeLibrary exports the whole library, as the daemon's export does
	// (ingest.WholeTenant): every family that carries no flag of its own goes
	// with it. Positions, PositionIDs and AllPositions are then ignored; each
	// Include… flag still drops its family and each …IDs list narrows it, an
	// empty list keeping all of it.
	WholeLibrary         bool              `json:"wholeLibrary"`
	Metadata             map[string]string `json:"metadata"`
	IncludeAnalysis      bool              `json:"includeAnalysis"`
	IncludeComments      bool              `json:"includeComments"`
	IncludeFilterLibrary bool              `json:"includeFilterLibrary"`
	IncludePlayedMoves   bool              `json:"includePlayedMoves"`
	IncludeMatches       bool              `json:"includeMatches"`
	// IncludeTranscriptions sends each exported match's transcription draft
	// with it; the drafts that never became a match leave only in a
	// WholeLibrary export.
	IncludeTranscriptions bool `json:"includeTranscriptions"`
	// IncludeAliases sends the player and event aliases whose spelling or
	// canonical name an exported match writes.
	IncludeAliases     bool    `json:"includeAliases"`
	IncludeCollections bool    `json:"includeCollections"`
	CollectionIDs      []int64 `json:"collectionIDs"`
	// IncludeCollectionPositions adds the positions the exported collections
	// show — a hand-made list's members, what a LIVING one's query selects —
	// to a list of positions, so that no collection arrives truncated. A
	// WholeLibrary export holds them already.
	IncludeCollectionPositions bool    `json:"includeCollectionPositions"`
	MatchIDs                   []int64 `json:"matchIDs"`
	TournamentIDs              []int64 `json:"tournamentIDs"`
	// IncludeTournaments and IncludeAnkiDecks drop those families from a
	// WholeLibrary export when false. Outside it, TournamentIDs and DeckIDs
	// alone say which leave.
	IncludeTournaments bool `json:"includeTournaments"`
	IncludeAnkiDecks   bool `json:"includeAnkiDecks"`
	// IncludeLessons exports the Lessons named by LessonIDs — every Lesson
	// when it is empty — with the collections and positions their steps show
	// (ADR-0066).
	IncludeLessons bool    `json:"includeLessons"`
	LessonIDs      []int64 `json:"lessonIDs"`
	// DeckIDs exports these Anki decks with their positions; empty exports no
	// deck, or every deck in a WholeLibrary export.
	DeckIDs []int64 `json:"deckIDs"`
	// IncludeAnkiHistory carries the exported decks' review history: each
	// card's schedule and its review events. Off, the decks leave as fresh
	// study copies.
	IncludeAnkiHistory bool `json:"includeAnkiHistory"`
	// OmitProvenance sends the positions without what names the match they
	// were played in: each analysis leaves without its players and its played
	// moves and cube actions, and no match, tournament, transcription or alias
	// leaves. Naming a match or a tournament by id is then refused. A stored
	// query never leaves as written: it leaves rewritten by the parser, or
	// not at all — when it reads what stays behind (the match, a free text,
	// the played move, the matches a ranking on a stored position sets aside,
	// a comment when comments stay, a tag no comment that leaves bears), or
	// holds a token or a value the parser does not understand. A living collection then leaves
	// frozen, its members evaluated at the source; a saved filter does not
	// leave; a search deck keeps its positions without its query. The file
	// does not carry the producer's "user" and "description" metadata.
	// Comments are free text and leave as IncludeComments says: the daemon
	// and the CLI turn them off under OmitProvenance unless the caller asks
	// for them by name. The name and description of a collection, a filter
	// or a deck are free text too and leave as they are.
	// Off, the zero value, the export carries them as the other options say.
	OmitProvenance bool `json:"omitProvenance"`

	// Incremental exports only what entered the library since the last
	// incremental export under the same SyncCursor, then advances that cursor
	// in the PRODUCER's metadata (ADR-0096). The selection fields above are
	// ignored; each Include… flag still drops its family. Filters and Anki
	// decks never leave in an incremental export: they are not additions.
	Incremental bool `json:"incremental"`
	// SyncCursor names the cursor an incremental export reads and advances:
	// one per destination. The desktop and the CLI default it to the
	// destination folder; the daemon to "default".
	SyncCursor string `json:"syncCursor"`

	// Watermark, WatermarkNote and Password are the two optional mechanisms an export can
	// carry: a signed statement of where the file comes from, and an encrypted container
	// around it. Both are chosen by the producer, both are independent, and the recipient's
	// side writes nothing for either. Empty Watermark = no watermark; empty Password = an
	// ordinary .db file.
	Watermark     string `json:"watermark"`
	WatermarkNote string `json:"watermarkNote"`
	Password      string `json:"password"`
}

// WatermarkInfo is a Watermark as displayed, with what verification concluded about it.
// SignatureValid says the document was not altered and was not forged; IssuedByYou says it
// was signed by this machine's own identity.
type WatermarkInfo struct {
	Origin            string `json:"origin"`
	IssuerName        string `json:"issuerName"`
	IssuerFingerprint string `json:"issuerFingerprint"`
	Note              string `json:"note,omitempty"`
	IssuedAt          string `json:"issuedAt"`
	SignatureValid    bool   `json:"signatureValid"`
	IssuedByYou       bool   `json:"issuedByYou"`
}

// IssuanceInfo is everything a database says about where it came from. There is nothing
// else to report: no recipient, no holder, no history — the recipient's side records
// nothing, by design (ADR-0007).
type IssuanceInfo struct {
	Watermarked bool           `json:"watermarked"`
	Watermark   *WatermarkInfo `json:"watermark,omitempty"`
	// IssuerFingerprint and IssuerName describe this machine's own identity, shown so a
	// producer can read their fingerprint off and publish it. Empty until they first
	// watermark something.
	IssuerFingerprint string `json:"issuerFingerprint,omitempty"`
	IssuerName        string `json:"issuerName,omitempty"`
}

type DoublingCubeAnalysis struct {
	AnalysisDepth             string  `json:"analysisDepth"`
	AnalysisEngine            string  `json:"analysisEngine,omitempty"`
	PlayerWinChances          float64 `json:"playerWinChances"`
	PlayerGammonChances       float64 `json:"playerGammonChances"`
	PlayerBackgammonChances   float64 `json:"playerBackgammonChances"`
	OpponentWinChances        float64 `json:"opponentWinChances"`
	OpponentGammonChances     float64 `json:"opponentGammonChances"`
	OpponentBackgammonChances float64 `json:"opponentBackgammonChances"`
	CubelessNoDoubleEquity    float64 `json:"cubelessNoDoubleEquity"`
	CubelessDoubleEquity      float64 `json:"cubelessDoubleEquity"`
	CubefulNoDoubleEquity     float64 `json:"cubefulNoDoubleEquity"`
	CubefulNoDoubleError      float64 `json:"cubefulNoDoubleError"`
	CubefulDoubleTakeEquity   float64 `json:"cubefulDoubleTakeEquity"`
	CubefulDoubleTakeError    float64 `json:"cubefulDoubleTakeError"`
	CubefulDoublePassEquity   float64 `json:"cubefulDoublePassEquity"`
	CubefulDoublePassError    float64 `json:"cubefulDoublePassError"`
	BestCubeAction            string  `json:"bestCubeAction"`
	WrongPassPercentage       float64 `json:"wrongPassPercentage"`
	WrongTakePercentage       float64 `json:"wrongTakePercentage"`
}

type CheckerMove struct {
	Index                    int      `json:"index"`
	AnalysisDepth            string   `json:"analysisDepth"`
	AnalysisEngine           string   `json:"analysisEngine,omitempty"`
	Move                     string   `json:"move"`
	Equity                   float64  `json:"equity"`
	EquityError              *float64 `json:"equityError,omitempty"`
	PlayerWinChance          float64  `json:"playerWinChance"`
	PlayerGammonChance       float64  `json:"playerGammonChance"`
	PlayerBackgammonChance   float64  `json:"playerBackgammonChance"`
	OpponentWinChance        float64  `json:"opponentWinChance"`
	OpponentGammonChance     float64  `json:"opponentGammonChance"`
	OpponentBackgammonChance float64  `json:"opponentBackgammonChance"`
}

type CheckerAnalysis struct {
	Moves []CheckerMove `json:"moves"`
}

// CheckerSourceAnalysis is one source's evaluation of a position's candidate
// moves: one engine at one depth, a rollout being a depth of its own. Depth is
// the label of the deepest move the source evaluated, the one an engine such
// as XG ranks every other candidate against.
type CheckerSourceAnalysis struct {
	AnalysisEngine string        `json:"analysisEngine"`
	AnalysisDepth  string        `json:"analysisDepth"`
	Moves          []CheckerMove `json:"moves"`
}

type PositionAnalysis struct {
	PositionID            int                    `json:"positionId"`
	XGID                  string                 `json:"xgid"`
	Player1               string                 `json:"player1"`
	Player2               string                 `json:"player2"`
	AnalysisType          string                 `json:"analysisType"`
	AnalysisEngineVersion string                 `json:"analysisEngineVersion"`
	DoublingCubeAnalysis  *DoublingCubeAnalysis  `json:"doublingCubeAnalysis,omitempty"`
	AllCubeAnalyses       []DoublingCubeAnalysis `json:"allCubeAnalyses,omitempty"`
	CheckerAnalysis       *CheckerAnalysis       `json:"checkerAnalysis,omitempty"`
	// AllCheckerAnalyses keeps every source's evaluation of the candidate
	// moves when more than one source evaluated them; CheckerAnalysis stays
	// the merged view, where the deepest evaluation of each move wins. Nil
	// when a single source did, as AllCubeAnalyses is for one engine: the
	// merged view is then that source, at whatever depths its moves carry
	// (engine.CheckerSources). Nil too under a merged view that mixes
	// engines, written before the sources were kept: what each engine alone
	// said is lost, and such a view gives no source.
	AllCheckerAnalyses []CheckerSourceAnalysis `json:"allCheckerAnalyses,omitempty"`
	PlayedMove         string                  `json:"playedMove,omitempty"`        // Deprecated: Use PlayedMoves instead
	PlayedCubeAction   string                  `json:"playedCubeAction,omitempty"`  // Deprecated: Use PlayedCubeActions instead
	PlayedMoves        []string                `json:"playedMoves,omitempty"`       // All moves played in this position across different matches
	PlayedCubeActions  []string                `json:"playedCubeActions,omitempty"` // All cube actions taken in this position across different matches
	// Rollouts are the rollouts written down on this position, each its own
	// Configuration, beside the analysis above and never in its place.
	Rollouts         []RolloutAnalysis `json:"rollouts,omitempty"`
	CreationDate     time.Time         `json:"creationDate"`
	LastModifiedDate time.Time         `json:"lastModifiedDate"`
}

func initializeBoard() Board {
	var board Board

	board.Points[1] = Point{2, White}
	board.Points[12] = Point{5, White}
	board.Points[17] = Point{3, White}
	board.Points[19] = Point{5, White}

	board.Points[24] = Point{2, Black}
	board.Points[13] = Point{5, Black}
	board.Points[8] = Point{3, Black}
	board.Points[6] = Point{5, Black}
	return board
}

func InitializePosition() Position {
	var position Position

	position.Board = initializeBoard()
	position.Cube = Cube{None, 0}
	position.Dice = [2]int{3, 1}
	position.Score = [2]int{7, 7}
	position.PlayerOnRoll = Black
	position.DecisionType = CheckerAction

	return position
}

func (p *Position) MatchesCheckerPosition(filter Position) bool {
	for i := 0; i < len(p.Board.Points); i++ {
		if filter.Board.Points[i].Checkers > 0 {
			if p.Board.Points[i].Color != filter.Board.Points[i].Color || p.Board.Points[i].Checkers < filter.Board.Points[i].Checkers {
				return false
			}
		}
	}
	return true
}

// EffectiveIncludeFilter returns a copy of the include ("At least") filter with
// board points cleared where the exclude ("Sauf") filter contradicts the include.
//
// On a shared point with the same color, the include requires ≥I checkers and the
// exclude rejects ≥E checkers (i.e. keeps ≤E-1). These are compatible when I < E
// (the result is the range [I, E-1] — e.g. include 2, exclude 3 ⇒ exactly 2, a
// made point with no spare) and the include is kept. They contradict when I ≥ E
// (e.g. include 2, exclude 1 ⇒ no position has ≥2 and ≤0); there the exclusion
// wins and the include constraint on that point is dropped, so a closed board on
// 1-6 with a checker excepted on 1 searches 2-6 with point 1 free.
func EffectiveIncludeFilter(include, exclude Position) Position {
	result := include // [26]Point array → value copy, safe to mutate
	for i := range result.Board.Points {
		ep := exclude.Board.Points[i]
		ip := include.Board.Points[i]
		if ep.Checkers <= 0 || ep.Color < 0 || ip.Checkers <= 0 {
			continue
		}
		// A "must be empty" marker always wins; otherwise the exclude wins only when
		// its count is ≤ the include count (same colour) — a genuine contradiction.
		if ep.Color == ExcludeEmpty || (ip.Color == ep.Color && ip.Checkers >= ep.Checkers) {
			result.Board.Points[i] = Point{}
		}
	}
	return result
}

// ContainsAnyCheckerOf reports whether the position contains ANY of the checker
// elements described by filter — i.e. for at least one occupied filter point, the
// position has the same color and at least as many checkers. This is the
// "Sauf"/exclusion predicate: a position is rejected from search results when it
// contains any one of the excluded elements (OR semantics across points).
func (p *Position) ContainsAnyCheckerOf(filter Position) bool {
	for i := 0; i < len(p.Board.Points); i++ {
		fp := filter.Board.Points[i]
		if fp.Checkers <= 0 || fp.Color < 0 {
			continue
		}
		pp := p.Board.Points[i]
		if fp.Color == ExcludeEmpty {
			// "Must be empty" marker: reject if the point holds any checker.
			if pp.Checkers > 0 {
				return true
			}
			continue
		}
		if pp.Color == fp.Color && pp.Checkers >= fp.Checkers {
			return true
		}
	}
	return false
}

// Match-related structures for XG import

type Match struct {
	ID                  int64     `json:"id"`
	Player1Name         string    `json:"player1_name"`
	Player2Name         string    `json:"player2_name"`
	Event               string    `json:"event"`
	Location            string    `json:"location"`
	Round               string    `json:"round"`
	MatchLength         int32     `json:"match_length"`
	MatchDate           time.Time `json:"match_date"`
	ImportDate          time.Time `json:"import_date"`
	FilePath            string    `json:"file_path"`
	GameCount           int       `json:"game_count"`
	TournamentID        *int64    `json:"tournament_id,omitempty"`
	TournamentName      string    `json:"tournament_name"`
	LastVisitedPosition int       `json:"last_visited_position"`
	Comment             string    `json:"comment"`
	// CommentAuthor signs Comment: whoever last wrote it, or for a comment
	// carried by the imported file, its transcriber ("XG" when the file
	// names none). '' when unknown.
	CommentAuthor       string  `json:"comment_author,omitempty"`
	TournamentSortOrder int     `json:"tournament_sort_order"`
	PR                  float64 `json:"pr"`
	MWCLoss             float64 `json:"mwc_loss"`
	PR2                 float64 `json:"pr2"`
	MWCLoss2            float64 `json:"mwc_loss2"`
	// MWC7/MWC7P2 are players 1 and 2's 7-point MWC loss over
	// the match (ADR-0075), filled with the PR badge.
	MWC7   MWC7 `json:"mwc7"`
	MWC7P2 MWC7 `json:"mwc7_p2"`
	// MatchHash is the format-specific content hash; CanonicalHash is the
	// format-independent hash used for cross-format duplicate detection. Both
	// are set at import time and used by MatchStore dedup. Empty when unknown.
	MatchHash     string `json:"match_hash,omitempty"`
	CanonicalHash string `json:"canonical_hash,omitempty"`
	// DiceHash covers the length, the initial score and the dice of every
	// game, never the names: the same match stored under other player names
	// shares it (ingest.DiceMatchHash). Empty until computed.
	DiceHash string `json:"dice_hash,omitempty"`

	// ImportBatchID names the import this match came in with, zero when
	// written outside an import. Set by the importer only; deleting the batch
	// clears it (ON DELETE SET NULL) and leaves the match alone.
	ImportBatchID int64 `json:"import_batch_id,omitempty"`

	// The source metadata: what the file says about the match beyond its
	// header, which only some formats carry (eXtreme Gammon's above all).
	// None of it is hashed. A nil pointer is "the file does not say", never
	// zero: an Elo of 0 and an unrated player are not the same fact.
	Player1Elo        *float64 `json:"player1_elo,omitempty"`
	Player2Elo        *float64 `json:"player2_elo,omitempty"`
	Player1Experience *int     `json:"player1_experience,omitempty"`
	Player2Experience *int     `json:"player2_experience,omitempty"`
	// Transcriber is who typed the match in: read from an XG file, set by
	// the transcription engine (ADR-0045), written in RenderMAT's
	// [Transcriber] header.
	Transcriber string `json:"transcriber,omitempty"`
	// HasJacoby and HasBeaver are the session's rules and the authority on
	// them; a money position's has_jacoby/has_beaver columns are a copy kept
	// for the position search, written from these at import (ADR-0067).
	HasJacoby *bool `json:"has_jacoby,omitempty"`
	HasBeaver *bool `json:"has_beaver,omitempty"`
	// EngineVersion names the program that wrote the file, as it states it
	// ("eXtreme Gammon 2.19.211").
	EngineVersion string `json:"engine_version,omitempty"`

	// VideoSource is the video the Match was transcribed from (ADR-0082): an
	// http(s) URL or a local path, nil when none is attached. A local path is
	// a hint the Repères keep their meaning without; only a URL leaves the
	// library in an export.
	VideoSource *string `json:"video_source,omitempty"`
	// VideoURL, VideoStartMS and VideoEndMS are, with VideoSource, the first
	// piece of the Match's video (match_videos, rank 0): the piece a Match is
	// read and written with. VideoURL is the internet link of the same video,
	// read when VideoSource is a local file this machine cannot find; nil
	// when none. It is the one the recipient of an export can open,
	// VideoSource travelling as a file name only.
	VideoURL *string `json:"video_url,omitempty"`
	// VideoStartMS and VideoEndMS bound the Match within that video, in
	// milliseconds from the start of the media; nil for its start and its
	// end, so the piece covers its whole video until a bound is set. The
	// assistant reads that interval only and the player keeps to it.
	VideoStartMS *int64 `json:"video_start_ms,omitempty"`
	VideoEndMS   *int64 `json:"video_end_ms,omitempty"`

	// PostCrawford says the first game comes after the Crawford game although a
	// player is one point away there: a match taken up mid-way. A .mat reader
	// infers the Crawford game from the scores alone and cannot tell, so
	// RenderMAT states it in a MATPostCrawfordHeader line. It has no column:
	// the first game's Positions carry it (the PostCrawford away score).
	PostCrawford bool `json:"post_crawford,omitempty"`

	// FinalScore and Winner are the match's result (MatchResultOf), computed
	// at import from its games and stored, so a list of matches reads it
	// without its games. FinalScore is player 1's then player 2's score after
	// the last game, nil for a match stored without games; Winner is
	// WinnerPlayer1 or WinnerPlayer2 once a player reached the match length,
	// WinnerUnfinished otherwise (an abandoned match, a money session).
	FinalScore *[2]int32 `json:"final_score"`
	Winner     int32     `json:"winner"`
}

// MatchVideo is one piece of a Match's video, as it is attached and detached
// in one gesture: the local file or the source ("" for none), the internet
// link read when that file is missing ("" for none), and the Match's interval
// in the media (nil for its start, its end). A Match filmed in several videos
// has one piece per video, in order.
type MatchVideo struct {
	Source  string `json:"source,omitempty"`
	URL     string `json:"url,omitempty"`
	StartMS *int64 `json:"start_ms,omitempty"`
	EndMS   *int64 `json:"end_ms,omitempty"`
}

// Trimmed is v with its source and link trimmed of surrounding space.
func (v MatchVideo) Trimmed() MatchVideo {
	v.Source, v.URL = strings.TrimSpace(v.Source), strings.TrimSpace(v.URL)
	return v
}

// Validate refuses a link that is not an http(s) address, a negative bound,
// and an end that does not come after the start: an interval holds at least
// one instant of the media.
func (v MatchVideo) Validate() error {
	if (v.StartMS != nil && *v.StartMS < 0) || (v.EndMS != nil && *v.EndMS < 0) {
		return fmt.Errorf("video interval: a bound is negative")
	}
	if lower := strings.ToLower(v.URL); v.URL != "" && !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return fmt.Errorf("video link %q: not an http(s) address", v.URL)
	}
	if v.StartMS != nil && v.EndMS != nil && *v.EndMS <= *v.StartMS {
		return fmt.Errorf("video interval: the end (%d ms) does not come after the start (%d ms)", *v.EndMS, *v.StartMS)
	}
	return nil
}

// Video is the first piece of the Match's video.
func (m *Match) Video() MatchVideo {
	var v MatchVideo
	if m.VideoSource != nil {
		v.Source = *m.VideoSource
	}
	if m.VideoURL != nil {
		v.URL = *m.VideoURL
	}
	v.StartMS, v.EndMS = m.VideoStartMS, m.VideoEndMS
	return v
}

// HasVideo reports whether the Match carries any part of a video.
func (m *Match) HasVideo() bool {
	return (m.VideoSource != nil && *m.VideoSource != "") || (m.VideoURL != nil && *m.VideoURL != "") ||
		m.VideoStartMS != nil || m.VideoEndMS != nil
}

// MATPostCrawfordHeader is the .mat header line stating [Match.PostCrawford].
// gnubg discards a "[Crawford" header, so the file stays readable there.
const MATPostCrawfordHeader = `; [Crawford "PostCrawford"]`

// CopySourceMetadata sets dst's source metadata to src's.
func CopySourceMetadata(dst *Match, src *Match) {
	dst.Player1Elo, dst.Player2Elo = src.Player1Elo, src.Player2Elo
	dst.Player1Experience, dst.Player2Experience = src.Player1Experience, src.Player2Experience
	dst.Transcriber = src.Transcriber
	dst.HasJacoby, dst.HasBeaver = src.HasJacoby, src.HasBeaver
	dst.EngineVersion = src.EngineVersion
}

// FillSourceMetadata copies into dst each source-metadata field dst does not
// know and src does, and reports whether it changed anything. What dst
// already states is never overwritten.
func FillSourceMetadata(dst *Match, src *Match) bool {
	changed := false
	fillF := func(d **float64, s *float64) {
		if *d == nil && s != nil {
			*d, changed = s, true
		}
	}
	fillI := func(d **int, s *int) {
		if *d == nil && s != nil {
			*d, changed = s, true
		}
	}
	fillB := func(d **bool, s *bool) {
		if *d == nil && s != nil {
			*d, changed = s, true
		}
	}
	fillS := func(d *string, s string) {
		if *d == "" && s != "" {
			*d, changed = s, true
		}
	}
	fillF(&dst.Player1Elo, src.Player1Elo)
	fillF(&dst.Player2Elo, src.Player2Elo)
	fillI(&dst.Player1Experience, src.Player1Experience)
	fillI(&dst.Player2Experience, src.Player2Experience)
	fillS(&dst.Transcriber, src.Transcriber)
	fillB(&dst.HasJacoby, src.HasJacoby)
	fillB(&dst.HasBeaver, src.HasBeaver)
	fillS(&dst.EngineVersion, src.EngineVersion)
	return changed
}

// Game.Winner has one encoding in storage, whatever the source of the match:
// XG's, as eXtreme Gammon writes it in its files, which is also Move.Player's.
// Every importer converts to it and every reader assumes it; gnubg's 0/1/-1
// (player 1 / player 2 / unfinished) never reaches a column.
const (
	WinnerUnfinished int32 = 0
	WinnerPlayer1    int32 = 1
	WinnerPlayer2    int32 = -1
)

// WinnerFromSide converts a side — Black (player 1) or White (player 2), which
// is also gnubg's game-winner encoding — to Game.Winner. Any other value is an
// unfinished game.
func WinnerFromSide(side int) int32 {
	switch side {
	case Black:
		return WinnerPlayer1
	case White:
		return WinnerPlayer2
	}
	return WinnerUnfinished
}

// WinnerSide is WinnerFromSide's inverse: Black, White, or None for a game
// with no winner.
func WinnerSide(winner int32) int {
	switch winner {
	case WinnerPlayer1:
		return Black
	case WinnerPlayer2:
		return White
	}
	return None
}

type Game struct {
	ID           int64    `json:"id"`
	MatchID      int64    `json:"match_id"`
	GameNumber   int32    `json:"game_number"`
	InitialScore [2]int32 `json:"initial_score"`
	// Winner is WinnerPlayer1, WinnerPlayer2 or WinnerUnfinished.
	Winner    int32 `json:"winner"`
	PointsWon int32 `json:"points_won"`
	MoveCount int   `json:"move_count"`
}

type Move struct {
	ID          int64    `json:"id"`
	GameID      int64    `json:"game_id"`
	MoveNumber  int32    `json:"move_number"`
	MoveType    string   `json:"move_type"` // "checker" or "cube"
	PositionID  int64    `json:"position_id"`
	Player      int32    `json:"player"`
	Dice        [2]int32 `json:"dice"`
	CheckerMove string   `json:"checker_move,omitempty"`
	CubeAction  string   `json:"cube_action,omitempty"`

	// LuckMP is the luck of this roll, in signed millipoints of equity
	// (positive = lucky): the equity of the best play with the dice actually
	// rolled, minus its expectation over all 36 rolls, as written by the
	// analysing tool in the source file.
	//
	// nil means unknown, not zero (a neutral roll): formats without luck (BGF,
	// .mat) and unanalysed rolls are nil, and every luck average must leave
	// them out of its denominator. It belongs to the Move because Positions
	// are deduplicated across matches. See ADR-0010.
	LuckMP *int32 `json:"luck_mp,omitempty"`

	// ErrorMP is the equity this play gave up against the best one, in
	// non-negative millipoints, scored from its Position's analysis the way
	// the search's E filter scores a play. It is read per Move, not from the
	// Position: a Position reached twice and played two ways has two costs.
	// nil means unscored (no analysis, or a play absent from the candidates).
	// The match stores' move reads score it from the analysis; it is not
	// stored (the statistics read move.decision_error_mp).
	ErrorMP *int32 `json:"error_mp,omitempty"`

	// BestMove and BestCubeAction are the play the same analysis ranks first
	// for this Move's decision, read beside ErrorMP and never computed by an
	// engine on read. BestMove, on a checker Move, is the first candidate in
	// the analysis's own notation, from the side of the player on roll — the
	// Move's player — and stays set when the played move is not among the
	// candidates. BestCubeAction, on a cube Move, answers the decision this
	// Move's player faced, in the vocabulary of CubeAction: "Double" or
	// "No Double" for the player holding the cube decision (too good to
	// double is "No Double"), "Take" or "Pass" for the player the cube was
	// offered to. It is the cheaper of the two choices by the very errors
	// ErrorMP is drawn from, never the analysis's recorded best-action label,
	// which an import can bring in contradicting its equities; at equal cost,
	// the action played. Empty means no analysis of that kind. Not stored.
	// A client shows "better" only when ErrorMP is set and non-zero, rather
	// than comparing strings: two notations of one play can differ.
	BestMove       string `json:"best_move,omitempty"`
	BestCubeAction string `json:"best_cube_action,omitempty"`

	// DecisionMS is how long the player took over this Move's decision, in
	// milliseconds from the moment they had the trait, delay included: the
	// checker play from the roll, the double, the take or the pass on its own
	// (ADR-0073). CubeDecisionMS, on a checker Move only, is the cube decision
	// before its roll — from the trait to the roll — when the cube was
	// offered and not turned. Only a Duel measures them. nil is unknown, never
	// zero: every Match imported or transcribed, and a decision the Arbiter
	// played alone (a forced roll, a dance, the only play).
	DecisionMS     *int64 `json:"decision_ms,omitempty"`
	CubeDecisionMS *int64 `json:"cube_decision_ms,omitempty"`

	// RollTickMS and TickMS are the Move's Repères in the Match's video
	// (ADR-0082), in milliseconds from the start of the media: the instant
	// the dice fell and the instant the action was done. A cube action, a
	// resignation has only TickMS. nil is unknown, never zero.
	RollTickMS *int64 `json:"roll_tick_ms,omitempty"`
	TickMS     *int64 `json:"tick_ms,omitempty"`
}

type MoveAnalysis struct {
	ID                     int64   `json:"id"`
	MoveID                 int64   `json:"move_id"`
	AnalysisType           string  `json:"analysis_type"` // "checker" or "cube"
	Depth                  string  `json:"depth"`
	Equity                 float64 `json:"equity"`
	EquityError            float64 `json:"equity_error"`
	WinRate                float64 `json:"win_rate"`
	GammonRate             float64 `json:"gammon_rate"`
	BackgammonRate         float64 `json:"backgammon_rate"`
	OpponentWinRate        float64 `json:"opponent_win_rate"`
	OpponentGammonRate     float64 `json:"opponent_gammon_rate"`
	OpponentBackgammonRate float64 `json:"opponent_backgammon_rate"`
}

// LibraryMove is a recorded Move with the game and match it was played in:
// the row of a walk over every move of a library, which reads the match and
// the game number in the same pass instead of once per game.
type LibraryMove struct {
	Move
	MatchID    int64 `json:"match_id"`
	GameNumber int32 `json:"game_number"`
}

// MatchMovePosition combines position data with match context
type MatchMovePosition struct {
	Position     Position `json:"position"`       // The position (stored from player on roll POV)
	MoveID       int64    `json:"move_id"`        // Move ID
	GameID       int64    `json:"game_id"`        // Game ID
	GameNumber   int32    `json:"game_number"`    // Game number in match
	MoveNumber   int32    `json:"move_number"`    // Move number in game
	MoveType     string   `json:"move_type"`      // Move type: "checker" or "cube"
	PlayerOnRoll int32    `json:"player_on_roll"` // Player who rolled (0=Player1, 1=Player2)
	Player1Name  string   `json:"player1_name"`   // Player 1 name for reference
	Player2Name  string   `json:"player2_name"`   // Player 2 name for reference
	CheckerMove  string   `json:"checker_move"`   // The checker move played in this specific position
	CubeAction   string   `json:"cube_action"`    // The cube action taken in this specific position
	// DecisionMS and CubeDecisionMS are the Move's decision times in
	// milliseconds, nil when unknown (see Move).
	DecisionMS     *int64 `json:"decision_ms,omitempty"`
	CubeDecisionMS *int64 `json:"cube_decision_ms,omitempty"`
	// RollTickMS and TickMS are the Move's Repères in the Match's video, nil
	// when unknown (see Move).
	RollTickMS *int64 `json:"roll_tick_ms,omitempty"`
	TickMS     *int64 `json:"tick_ms,omitempty"`
}

// PositionMove is one move of a match played on a position: where the match
// shows it, so that a caller can open the match at that move.
type PositionMove struct {
	MatchID    int64 `json:"match_id"`
	GameID     int64 `json:"game_id"`
	GameNumber int32 `json:"game_number"`
	MoveNumber int32 `json:"move_number"`
	MoveID     int64 `json:"move_id"`
}

// IssuerIdentityInfo describes this machine's signing identity, as displayed in the
// settings. Present is false until the identity exists — it is created on the first
// watermarked export, or when the user explicitly asks to save it.
type IssuerIdentityInfo struct {
	Present     bool   `json:"present"`
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	Path        string `json:"path"`
}

// IdentityFilePick is the outcome of choosing an identity file to import: its path, and
// whether it is protected, so the caller asks for a passphrase only when one is needed.
type IdentityFilePick struct {
	Path            string `json:"path"`
	NeedsPassphrase bool   `json:"needsPassphrase"`
	Cancelled       bool   `json:"cancelled"`
}

// GamePhase is the phase of the game a position stands in — a DERIVED label,
// computed from the board by engine.ClassifyGamePhase, stored in an indexed
// column, recomputed on import and by `blunderdb repair`, and never editable
// by the user. See engine/gamephase.go for the rules and their sourcing.
// The zero value is PhaseUnknown, until a repair pass reaches the row.
type GamePhase int

const (
	// PhaseUnknown — not classified yet.
	PhaseUnknown GamePhase = iota
	// PhaseOpening — contact, nothing borne off, nothing on the bar, and
	// neither side has moved more than engine.OpeningDisplacementMax checkers
	// off its starting points.
	PhaseOpening
	// PhaseMiddlegame — contact, past the opening.
	PhaseMiddlegame
	// PhaseRace — the two rearmost checkers have crossed, so no contact is
	// possible any more, and at least one checker is still outside its home
	// board. This is gnubg's CLASS_RACE boundary.
	PhaseRace
	// PhaseBearoff — no contact, and every checker still on the board stands
	// in its own home board.
	PhaseBearoff
)

// GameType is the PLAN OF PLAY a position stands in — a second derived label,
// beside GamePhase, computed by engine.ClassifyGameType, stored in an indexed
// column, recomputed by `blunderdb repair`, and never editable.
//
// It is NOT gnubg's position class, whose single CONTACT class covers blitz,
// holding, backgame and prime-vs-prime
// (docs/recherche/P5-classification-type-de-jeu.md, §A). The boundaries shared
// with gnubg (race, crunched) are marked below; the rest is convention, with
// every unsourced threshold a named parameter.
//
// One label is stored: the PLAYER ON ROLL's, since the decision is theirs.
// The zero value is TypeUnknown, until a repair pass reaches the row.
type GameType int

const (
	// TypeUnknown — not classified yet.
	TypeUnknown GameType = iota
	// TypeOver — one side has borne every checker off. gnubg's CLASS_OVER.
	TypeOver
	// TypeRace — no contact is possible any more. gnubg's CLASS_RACE boundary.
	TypeRace
	// TypeBearIn — the mover is bearing in, or off, while the opponent still
	// holds an anchor in the mover's home board.
	TypeBearIn
	// TypeCrunch — the mover has at most engine.CrunchActiveCheckersMax
	// checkers outside its own points 1 and 2. gnubg's CLASS_CRASHED rule,
	// sourced verbatim from its author.
	TypeCrunch
	// TypeBackgame — the mover holds two or more anchors in the opponent's
	// home board.
	TypeBackgame
	// TypeAcePoint, TypeBlitz and TypePrimeVsPrime are no longer produced:
	// their rules named the wrong plan too often to be kept (the classifier
	// says why). They keep their values and tokens so a stored row or a saved
	// filter still reads, until the relabelling pass rewrites the rows: when a
	// library labelled by older rules is opened or served, or by `blunderdb
	// repair`.
	TypeAcePoint
	TypeBlitz
	TypePrimeVsPrime
	// TypeMutualHolding — both sides hold a high anchor.
	TypeMutualHolding
	// TypeHolding — the mover holds one high anchor, waiting for a shot.
	TypeHolding
	// TypeContact — contact, and none of the plans above fits (the early game
	// included): better than naming a plan it is not.
	TypeContact
)

// GameTypeNames maps each type to the stable token used in the search grammar,
// in the CLI and on the wire. The GUI translates these; the tokens themselves
// never change, since a saved filter holds them verbatim.
var GameTypeNames = map[GameType]string{
	TypeUnknown:       "unknown",
	TypeOver:          "over",
	TypeRace:          "race",
	TypeBearIn:        "bearin",
	TypeCrunch:        "crunch",
	TypeBackgame:      "backgame",
	TypeAcePoint:      "acepoint",
	TypeBlitz:         "blitz",
	TypePrimeVsPrime:  "primevprime",
	TypeMutualHolding: "mutualholding",
	TypeHolding:       "holding",
	TypeContact:       "contact",
}

// String returns the stable token of a game type.
func (g GameType) String() string {
	if name, ok := GameTypeNames[g]; ok {
		return name
	}
	return "unknown"
}

// ParseGameType reads a game type from its stable token. French spellings are
// accepted too, so a French-speaking user typing what the interface shows is
// understood — the same courtesy ParseGamePhase extends.
func ParseGameType(s string) (GameType, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "over", "terminee", "terminée":
		return TypeOver, true
	case "race", "course":
		return TypeRace, true
	case "bearin", "bear-in", "rentree", "rentrée":
		return TypeBearIn, true
	case "crunch", "crashed", "effondrement":
		return TypeCrunch, true
	case "backgame", "back-game", "arriere", "arrière":
		return TypeBackgame, true
	case "acepoint", "ace-point", "as":
		return TypeAcePoint, true
	case "blitz", "attaque":
		return TypeBlitz, true
	case "primevprime", "prime-vs-prime", "amorces":
		return TypePrimeVsPrime, true
	case "mutualholding", "mutual", "holding-mutuel":
		return TypeMutualHolding, true
	case "holding", "tenue":
		return TypeHolding, true
	case "contact":
		return TypeContact, true
	case "unknown", "inconnu":
		return TypeUnknown, true
	}
	return TypeUnknown, false
}

// GamePhaseNames maps each phase to the stable token used in the search
// grammar, in the CLI and on the wire. The GUI translates these; the tokens
// themselves never change, since a saved filter holds them verbatim.
var GamePhaseNames = map[GamePhase]string{
	PhaseUnknown:    "unknown",
	PhaseOpening:    "opening",
	PhaseMiddlegame: "middlegame",
	PhaseRace:       "race",
	PhaseBearoff:    "bearoff",
}

// String returns the stable token of a phase.
func (g GamePhase) String() string {
	if name, ok := GamePhaseNames[g]; ok {
		return name
	}
	return "unknown"
}

// ParseGamePhase reads a phase from its stable token. French spellings of the
// two phases whose English token is not the obvious one are accepted too, so a
// French-speaking user typing what the interface shows is understood.
func ParseGamePhase(s string) (GamePhase, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "opening", "ouverture":
		return PhaseOpening, true
	case "middlegame", "middle", "milieu":
		return PhaseMiddlegame, true
	case "race", "course":
		return PhaseRace, true
	case "bearoff", "jan", "sortie":
		return PhaseBearoff, true
	case "unknown", "inconnu":
		return PhaseUnknown, true
	}
	return PhaseUnknown, false
}
