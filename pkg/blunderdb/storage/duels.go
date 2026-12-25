package storage

import (
	"context"
	"iter"
)

// Duel is the DRAFT of a match played here, under blunderDB's arbitration
// (ADR-0072 rule 10): written after every Action, resumed where it stopped,
// and gone once it has become a Match or been thrown away. Like a
// Transcription, the play itself is one opaque Document the store never looks
// inside, versioned by its own FormatVersion.
//
// DiceSeed is a column of its own, not part of the Document: every roll of the
// Duel is computed from it, and keeping it apart is what lets the Document be
// shown while the seed stays with the Arbiter until the Match reveals it
// (ADR-0072 rule 8).
type Duel struct {
	ID int64 `json:"id"`
	// CreatedAt and UpdatedAt are the backend's timestamps, as text.
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	FormatVersion string `json:"format_version"`
	// Label is what a list of Duels in suspense shows: the players.
	Label    string `json:"label"`
	Document string `json:"document"`
	DiceSeed string `json:"-"`
	// Revision counts the row's writes, as Transcription.Revision does, and is
	// the caller's expectation on Save: non-zero and stale reports ErrConflict.
	Revision int64 `json:"revision"`
	// Open says the Duel is being played, its clocks running; false, it is in
	// suspense. It lives in the row so that every process on the library sees
	// the same Duels open, and a restart keeps them.
	Open bool `json:"open"`
}

// DuelEntry is a Duel in suspense as a list shows it. It has no seed, and no
// Document either, by construction: List is what a copy of the whole scope
// walks, and the seed of an unfinished Duel is every roll to come, which
// leaves by no route before the end (ADR-0072 rule 11). Whoever needs the
// draft itself — the Arbiter resuming it, a migration carrying the library to
// another backend — names it to Get.
type DuelEntry struct {
	ID            int64  `json:"id"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	FormatVersion string `json:"format_version"`
	Label         string `json:"label"`
	Revision      int64  `json:"revision"`
	Open          bool   `json:"open"`
}

// MatchOrigin is how a Match came to be when it was played here rather than
// imported or transcribed (ADR-0072 rule 10). A Match without one was not
// played here. Nothing in it is invented: StoppedEarly says the match was
// stopped before its end, never who would have won it.
type MatchOrigin struct {
	MatchID int64 `json:"match_id"`
	// Start is the XGID of the Position the first game began at, "" for the
	// default: the opening position at the start of the match. A Match with a
	// Start cannot be written as a .mat (ADR-0072 rule 12).
	Start string `json:"start"`
	// DiceSeed is the revealed seed every roll was computed from.
	DiceSeed string `json:"dice_seed"`
	// StoppedEarly marks a match in points written short of its length. A
	// Duel no longer writes one — it writes a match won or nothing — but a
	// Match already stored keeps the mark it was written with.
	StoppedEarly bool `json:"stopped_early"`
	// OverTime, BotLevel and Cadence are the parts of the origin a Bot and
	// a Cadence give (ADR-0072 rule 10, ADR-0073); empty when the Duel had
	// neither. OverTime is the player (1 or 2) whose reserve ran out first,
	// 0 for none: a fact, whether the Cadence then lost them the match or
	// let them play on. Cadence is the Cadence as the Duel
	// was set, in JSON.
	OverTime int    `json:"over_time"`
	BotLevel string `json:"bot_level"`
	Cadence  string `json:"cadence"`
	// BotEngine names the engine that played the Bot and its version, empty
	// when no Bot played: "gammonNet v1.9.0", or a bare tag from the first
	// builds; two, "A → B", when the Duel was begun with A and finished with B.
	BotEngine string `json:"bot_engine"`
	// DeclaredBots are the Bots external Sides declared playing behind them,
	// in player order: what a client said, which the Arbiter neither saw nor
	// checked (ADR-0005), unlike BotLevel and BotEngine, which name what the
	// Arbiter played itself. Nil when no Side declared one.
	DeclaredBots []DeclaredBot `json:"declared_bots,omitempty"`
	// Contributions are what each Side contributed to a combined seed, in
	// the order of the seats as played ("" for a delegated Side); the rolls
	// were computed from duel.CombinedSeed over DiceSeed and them. Nil when
	// the Duel rolled from DiceSeed alone.
	Contributions []string `json:"contributions,omitempty"`
}

// DeclaredBot is a Bot an external Side declared at the Duel's creation: the
// Configuration it plays with and the gammonNet tag it was built from, as the
// client wrote them.
type DeclaredBot struct {
	// Player is 1 or 2.
	Player        int    `json:"player"`
	Configuration string `json:"configuration"`
	Engine        string `json:"engine"`
}

// DuelStore persists the drafts of Duels and the origin of the Matches they
// became.
type DuelStore interface {
	// List streams the scope's Duels in suspense, most recently updated first,
	// without their seed or document.
	List(ctx context.Context, scope string) iter.Seq2[*DuelEntry, error]

	// Get returns one Duel, seed included, or ErrNotFound.
	Get(ctx context.Context, scope string, id int64) (*Duel, error)

	// Save inserts d when it carries no id — d.DiceSeed is written then and
	// never again — and otherwise rewrites the row's document and label under
	// d.Revision's expectation: ErrNotFound when the row is gone, ErrConflict
	// when d.Revision is non-zero and no longer the row's. d.Revision holds the
	// row's new revision on success.
	Save(ctx context.Context, scope string, d *Duel) (int64, error)

	// Delete removes a Duel, or reports ErrNotFound.
	Delete(ctx context.Context, scope string, id int64) error

	// SetOrigin writes the origin of a Match played here, replacing any. A
	// MatchID that names no match of the scope reports ErrNotFound.
	SetOrigin(ctx context.Context, scope string, o *MatchOrigin) error

	// Origin returns a Match's origin, or ErrNotFound when it was not played
	// here. Deleting the Match deletes its origin.
	Origin(ctx context.Context, scope string, matchID int64) (*MatchOrigin, error)
}
