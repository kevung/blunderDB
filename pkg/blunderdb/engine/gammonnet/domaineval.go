package gammonnet

import (
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// EngineVersion is the AnalysisEngine string every gammonNet-produced
// analysis carries, as gammonGo writes it (ADR-0011). It names a real
// upstream tag — the version this port implements — and is the staleness key
// of a stored analysis (AnalyzeStaleGammonNet): any change re-runs every
// stored row as a whole. Depth belongs in AnalysisDepth, never here.
//
// The tag fixes the weights (NetworkName, the tag's default network, in
// float16, embedded by network.go) together with the search, the "normal" level's filter triplet,
// the cube model and the MET this file ports; a change to any of them moves
// stored results, so every row analysed under an earlier label is stale
// (analyze --stale). The gold files are built from the same tag.
const EngineVersion = "gammonNet v1.9.0"

// ErrNotEvaluable marks a position this build declines to answer for (a
// score beyond the MET's horizon, a cube decision the model refuses), as
// opposed to a malformed position or an engine failure: ADR-0019 rule 4 has
// the panel name a refusal.
var ErrNotEvaluable = errors.New("gammonnet: not evaluable")

// EvalResult is what evaluating a domain.Position through gammonNet
// produces: candidate moves when dice are set, a cube decision otherwise,
// never both. Shared by the live Eval panel and the batch analysis job so
// the two never drift apart.
type EvalResult struct {
	Moves []domain.CheckerMove
	Cube  *domain.DoublingCubeAnalysis
	// PreRoll is the position's fact vector before any dice are rolled —
	// chances and the CUBELESS equity, in the position's own referential
	// (ADR-0017, ADR-0019). Populated only on the no-dice branch, where it
	// reads the probs already computed; with dice it would cost a second
	// search, which the live panel pays for itself
	// (analyst.PanelEvaluator.PreRollFacts).
	PreRoll *PreRollFacts
	// CubeAction is the cube verdict as a VALUE, alongside the storage string
	// Cube.BestCubeAction (ADR-0019 rule 6), so a reader gets it in their own
	// language. It never reaches a domain type. Meaningful only when Cube is
	// non-nil.
	CubeAction CubeAction
}

// PreRollFacts is EvalResult's pre-roll fact vector — see its doc comment.
type PreRollFacts struct {
	PlayerWinChance          float64
	PlayerGammonChance       float64
	PlayerBackgammonChance   float64
	OpponentWinChance        float64
	OpponentGammonChance     float64
	OpponentBackgammonChance float64
	CubelessEquity           float64
}

// CubeOwnerOf is pos's cube as the player on roll sees it — the one
// translation from domain.Cube.Owner to CubeOwner.
func CubeOwnerOf(pos *domain.Position) CubeOwner {
	switch pos.Cube.Owner {
	case pos.PlayerOnRoll:
		return CubeOwned
	case domain.None:
		return CubeCentred
	default:
		return CubeOpponent
	}
}

// IsMoneyPosition reports whether pos is unscored — both away scores at the
// -1 sentinel (CONTEXT.md). It is the one "money or match" predicate; a
// single -1 is malformed, which ConfigForPosition names.
func IsMoneyPosition(pos *domain.Position) bool {
	return pos.IsMoney()
}

// ConfigForPosition is THE search configuration gammonNet runs for pos: the
// canonical depth and pruning (pruneK overriding when > 0), the position's
// referential (ADR-0016: refused, never degraded to money, beyond the MET)
// and its cube (ADR-0023). The match state comes back alongside (nil at
// money) for the caller's EquityScale. Every caller goes through it, so a
// panel never mixes differently configured searches.
func ConfigForPosition(pos *domain.Position, ply, pruneK int) (SearchConfig, *MatchState, error) {
	return ConfigForPositionMET(pos, nil, ply, pruneK)
}

// ConfigForPositionMET is ConfigForPosition valued with the library's match
// equity table met (nil: the built-in Kazaross-XG2). Money ignores it.
func ConfigForPositionMET(pos *domain.Position, met *engine.MET, ply, pruneK int) (SearchConfig, *MatchState, error) {
	cfg := DefaultConfig(ply)
	if pruneK > 0 {
		cfg.PruneK = pruneK
	}

	var state *MatchState
	if !IsMoneyPosition(pos) {
		// One -1 sentinel alone is malformed data, not a score past the
		// MET's horizon: named apart.
		if pos.Score[0] < 0 || pos.Score[1] < 0 {
			return SearchConfig{}, nil, fmt.Errorf("%w: mixed money/match score %v (one side carries the -1 money sentinel, the other a real away score)", ErrNotEvaluable, pos.Score)
		}
		m, ok := MatchStateFromPosition(pos)
		if !ok {
			return SearchConfig{}, nil, fmt.Errorf("%w: match score %v is beyond this build's MET horizon", ErrNotEvaluable, pos.Score)
		}
		m.MET = met
		cfg.UseMatch = true
		cfg.Match = m
		state = &m
	}

	owner := CubeOwnerOf(pos)
	cfg.UseCube = true
	cfg.CubeOwner = owner
	cfg.CubeX = DefaultEfficiency(owner)
	return cfg, state, nil
}

// EvaluatePosition runs a gammonNet search at the given ply (canonical
// parameters when pruneK/candidates are 0) and returns the moves-or-cube
// verdict for pos, cubeful, in pos's own referential (ADR-0016, ADR-0019):
// money points, or normalised equity at a score. The depth label reports the
// depth that actually ran. An unevaluable score is an error naming the
// score, never a fall to money. A take/pass position (IsResponsePosition)
// gets the doubler's cube decision it answers (evaluateResponse).
func EvaluatePosition(pos domain.Position, ply, pruneK, candidates int) (EvalResult, error) {
	if IsResponsePosition(&pos) {
		return evaluateResponse(nil, pos, nil, ply, pruneK)
	}
	gnPos, err := FromDomain(&pos)
	if err != nil {
		return EvalResult{}, err
	}

	cfg, state, err := ConfigForPosition(&pos, ply, pruneK)
	if err != nil {
		return EvalResult{}, err
	}

	searcher, err := NewSearcher(cfg)
	if err != nil {
		return EvalResult{}, err
	}
	// Les cœurs que le budget du processus laisse libres (CoresFor).
	searcher = searcher.WithCores(CoresFor(cfg.Ply))

	return evaluateConfigured(&gnPos, &pos, searcher, cfg, state, candidates)
}

// NewBatchSearcher builds the searcher a batch job keeps for the whole run:
// the canonical configuration at the given depth and pruning width, with no
// position aimed at it yet. EvaluatePositionWith re-aims it position by
// position (Searcher.Reconfigure).
//
// A Searcher costs about 5.5 MB; one per goroutine, reused, pays it once and
// keeps the cache warm, which is licit (cache.go).
//
// It forks into the process's idle cores (CoresFor): the goroutine that runs
// it holds a token of ProcessCores while it searches (HoldCore), so the
// searchers of a batch only lend each other the cores the batch leaves idle.
func NewBatchSearcher(ply, pruneK int) (*Searcher, error) {
	cfg := DefaultConfig(ply)
	if pruneK > 0 {
		cfg.PruneK = pruneK
	}
	s, err := NewSearcher(cfg)
	if err != nil {
		return nil, err
	}
	return s.WithCores(CoresFor(ply)), nil
}

// HoldCore takes a token of the process budget for a goroutine that is about
// to search on its own — one position of a batch, one server request —
// blocking while every core is busy. Call release once the search returns.
// A serial, interactive 0/1-ply search does not take one — the live panel
// (EvaluatePosition), the transcription candidates: it overruns the budget by
// one goroutine for a few milliseconds, where waiting behind a batch would
// stall the gesture for a whole deep position.
func HoldCore() (release func()) { return ProcessCores().Hold() }

// EvaluatePositionWith is EvaluatePosition on a searcher the caller owns and
// reuses — same result, bit for bit: the searcher is re-pointed at pos's
// configuration first, and only the cache survives. searcher must not be
// shared between goroutines.
func EvaluatePositionWith(searcher *Searcher, pos domain.Position, ply, pruneK, candidates int) (EvalResult, error) {
	return EvaluatePositionWithMET(searcher, pos, nil, ply, pruneK, candidates)
}

// EvaluatePositionWithMET is EvaluatePositionWith valued with the match
// equity table met (nil: the built-in Kazaross-XG2), the table a library
// records on the analysis it stores (ADR-0068).
func EvaluatePositionWithMET(searcher *Searcher, pos domain.Position, met *engine.MET, ply, pruneK, candidates int) (EvalResult, error) {
	if IsResponsePosition(&pos) {
		return evaluateResponse(searcher, pos, met, ply, pruneK)
	}
	if searcher == nil {
		if met == nil {
			return EvaluatePosition(pos, ply, pruneK, candidates)
		}
		fresh, err := NewSearcher(DefaultConfig(ply))
		if err != nil {
			return EvalResult{}, err
		}
		searcher = fresh.WithCores(CoresFor(fresh.cfg.Ply))
	}

	gnPos, err := FromDomain(&pos)
	if err != nil {
		return EvalResult{}, err
	}

	cfg, state, err := ConfigForPositionMET(&pos, met, ply, pruneK)
	if err != nil {
		return EvalResult{}, err
	}

	if err := searcher.Reconfigure(cfg); err != nil {
		return EvalResult{}, err
	}

	return evaluateConfigured(&gnPos, &pos, searcher, cfg, state, candidates)
}

// EvaluatePlaysWithMET values only the named plays of pos, dice set, at ply,
// best first, in pos's referential as EvaluatePositionWithMET reports it: a
// play gets the equity the full search at that depth gives it when it reaches
// the deepest pass (Searcher.ScorePlays), so a targeted re-run and a full one
// agree on every play they share. EquityError is measured against the best of
// these plays only. A name that is not a legal play here is an error. searcher
// may be nil; otherwise it is re-aimed like EvaluatePositionWith's.
func EvaluatePlaysWithMET(searcher *Searcher, pos domain.Position, met *engine.MET, ply, pruneK int, plays []string) ([]domain.CheckerMove, error) {
	if pos.Dice[0] < 1 || pos.Dice[0] > 6 || pos.Dice[1] < 1 || pos.Dice[1] > 6 {
		return nil, fmt.Errorf("gammonnet: plays need dice, got %v", pos.Dice)
	}
	if len(plays) == 0 {
		return nil, fmt.Errorf("gammonnet: no play to evaluate")
	}
	gnPos, err := FromDomain(&pos)
	if err != nil {
		return nil, err
	}
	cfg, state, err := ConfigForPositionMET(&pos, met, ply, pruneK)
	if err != nil {
		return nil, err
	}
	if searcher == nil {
		fresh, err := NewSearcher(cfg)
		if err != nil {
			return nil, err
		}
		searcher = fresh.WithCores(CoresFor(cfg.Ply))
	} else if err := searcher.Reconfigure(cfg); err != nil {
		return nil, err
	}
	scale, ok := NewEquityScale(state)
	if !ok {
		return nil, fmt.Errorf("gammonnet: no equity referential at score %v", pos.Score)
	}

	notations := notationIndex(domain.LegalMoves(&pos), pos.PlayerOnRoll)
	known := make(map[string]bool, len(notations))
	for _, n := range notations {
		known[n] = true
	}
	wanted := make(map[string]bool, len(plays))
	for _, p := range plays {
		if !known[p] {
			return nil, fmt.Errorf("gammonnet: %q is not a legal play here", p)
		}
		wanted[p] = true
	}

	out := searcher.scratch()
	n, err := searcher.ScorePlays(&gnPos, pos.Dice[0], pos.Dice[1], func(r *Position) bool { return wanted[notations[*r]] }, out)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil
	}
	return candidateRows(out[:n], notations, DepthLabel(cfg.Ply), scale), nil
}

// RankAllPlaysWithMET values EVERY legal play of pos, dice set, at 0-ply with
// the pruning pass off, best first, in pos's referential as
// EvaluatePositionWithMET reports it. A transcriber picks the play that was
// made, often one the pruning network would have cut. searcher may be nil: one
// is taken from rankSearchers, so a keystroke does not pay a Searcher's
// allocation and finds its cache warm. It is re-aimed like
// EvaluatePositionWith's.
func RankAllPlaysWithMET(searcher *Searcher, pos domain.Position, met *engine.MET) ([]domain.CheckerMove, error) {
	return RankAllPlaysAtPlyWithMET(searcher, pos, met, 0)
}

// RankAllPlaysAtPlyWithMET is RankAllPlaysWithMET at the given search depth
// (0 is the instant ranking; each ply multiplies the cost of every play).
func RankAllPlaysAtPlyWithMET(searcher *Searcher, pos domain.Position, met *engine.MET, ply int) ([]domain.CheckerMove, error) {
	if pos.Dice[0] < 1 || pos.Dice[0] > 6 || pos.Dice[1] < 1 || pos.Dice[1] > 6 {
		return nil, fmt.Errorf("gammonnet: dice %v out of range", pos.Dice)
	}
	gnPos, err := FromDomain(&pos)
	if err != nil {
		return nil, err
	}
	searcher, scale, release, err := aimToRank(searcher, &pos, met, ply)
	if err != nil {
		return nil, err
	}
	defer release()
	return evaluateMoves(&gnPos, &pos, searcher, DepthLabel(max(ply, 0)), 0, scale)
}

// aimToRank points searcher, or a pooled one when nil, at ranking every play of
// pos at ply, the pruning pass off. Call release once done with it.
func aimToRank(searcher *Searcher, pos *domain.Position, met *engine.MET, ply int) (*Searcher, EquityScale, func(), error) {
	cfg, state, err := ConfigForPositionMET(pos, met, ply, 0)
	if err != nil {
		return nil, EquityScale{}, nil, err
	}
	cfg.PruneK = 0
	scale, ok := NewEquityScale(state)
	if !ok {
		return nil, EquityScale{}, nil, fmt.Errorf("gammonnet: no equity referential at score %v", pos.Score)
	}
	release := func() {}
	if searcher == nil {
		if pooled, ok := rankSearchers.Get().(*Searcher); ok {
			searcher = pooled
		} else if searcher, err = NewSearcher(cfg); err != nil {
			return nil, EquityScale{}, nil, err
		}
		release = func() { rankSearchers.Put(searcher) }
	}
	if err := searcher.Reconfigure(cfg); err != nil {
		release()
		return nil, EquityScale{}, nil, err
	}
	return searcher, scale, release, nil
}

// rankSearchers keeps the serial searchers RankAllPlaysWithMET was called
// without: one per concurrent caller, reused (a reused cache is licit,
// cache.go).
var rankSearchers sync.Pool

// evaluateConfigured is the body the two entry points share, with the
// searcher already aimed at cfg.
func evaluateConfigured(gnPos *Position, pos *domain.Position, searcher *Searcher, cfg SearchConfig, state *MatchState, candidates int) (EvalResult, error) {
	depthLabel := DepthLabel(cfg.Ply)

	// The one referential conversion (ADR-0019): everything that leaves is
	// normalised equity. Refused rather than emitted unconverted — an
	// unscaled match number looks plausible and is wrong by a factor of five.
	scale, ok := NewEquityScale(state)
	if !ok {
		return EvalResult{}, fmt.Errorf("gammonnet: no equity referential at score %v", pos.Score)
	}

	hasDice := pos.Dice[0] >= 1 && pos.Dice[0] <= 6 && pos.Dice[1] >= 1 && pos.Dice[1] <= 6
	if hasDice {
		moves, err := evaluateMoves(gnPos, pos, searcher, depthLabel, candidates, scale)
		if err != nil {
			return EvalResult{}, err
		}
		return EvalResult{Moves: moves}, nil
	}

	cube, preRoll, action, err := evaluateCube(gnPos, pos, searcher, depthLabel, state, cfg.CubeOwner, scale)
	if err != nil {
		return EvalResult{}, err
	}
	return EvalResult{Cube: cube, PreRoll: preRoll, CubeAction: action}, nil
}

// MatchStateFromScores builds a MatchState from raw away scores as the
// on-roll player sees them, the cube (blunderDB's log2 exponent convention,
// not a literal value — see the XGID contract), and an explicit Crawford
// flag — decoding the away=0 sentinel (CONTEXT.md's Away score entry:
// "1-away, post-Crawford") into the away=1 the MET expects. ok is false when
// the resulting state cannot be evaluated at all (MatchState.IsValid):
// refused, never silently degraded to money (ADR-0016).
//
// Split from MatchStateFromPosition for callers with a better Crawford
// source than the score sentinel, such as a parsed match's game history
// (integration_gate_test.go): the importers never write the sentinel.
func MatchStateFromScores(awayOnRoll, awayOpponent, cubeExponent int, crawford bool) (MatchState, bool) {
	decode := func(raw int) int {
		if raw == 0 {
			return 1
		}
		return raw
	}
	state := MatchState{
		AwayOnRoll:   decode(awayOnRoll),
		AwayOpponent: decode(awayOpponent),
		Cube:         1 << uint(cubeExponent),
		Crawford:     crawford,
	}
	if !state.IsValid() {
		return MatchState{}, false
	}
	return state, true
}

// MatchStateFromPosition is MatchStateFromScores for a lone domain.Position:
// Crawford comes from the score sentinel (either raw away score equal to 1),
// as positionService.js reads it. ok is false for money play or a state
// MatchStateFromScores refuses.
func MatchStateFromPosition(pos *domain.Position) (MatchState, bool) {
	if pos.Score[0] < 0 || pos.Score[1] < 0 {
		return MatchState{}, false
	}
	mover := pos.PlayerOnRoll
	opponent := domain.White
	if mover == domain.White {
		opponent = domain.Black
	}
	crawford := pos.Score[0] == 1 || pos.Score[1] == 1
	return MatchStateFromScores(pos.Score[mover], pos.Score[opponent], pos.Cube.Value, crawford)
}

// evaluateMoves ranks every legal play for the position's dice and attaches
// each candidate's notation by matching its resulting board against
// domain.LegalMoves — at the edge, never inside the search (ADR-0011).
func evaluateMoves(gnPos *Position, pos *domain.Position, searcher *Searcher, depthLabel string, maxCandidates int, scale EquityScale) ([]domain.CheckerMove, error) {
	// The searcher's own buffer: every candidate is copied out below.
	out := searcher.scratch()
	n, err := searcher.Plays(gnPos, pos.Dice[0], pos.Dice[1], out)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil // a dance: no legal play
	}
	out = out[:n]
	if maxCandidates > 0 && len(out) > maxCandidates {
		out = out[:maxCandidates]
	}

	notations := notationIndex(domain.LegalMoves(pos), pos.PlayerOnRoll)
	return candidateRows(out, notations, depthLabel, scale), nil
}

// candidateRows renders out, best first, as domain rows in pos's referential.
func candidateRows(out []Candidate, notations map[Position]string, depthLabel string, scale EquityScale) []domain.CheckerMove {
	// out is best-first, so each loss is bestEquity-equity (nil for the
	// best), as ingest/merge.go does. Both sides are converted first
	// (ADR-0019): the map is increasing and affine, so the ranking holds and
	// the error is in the unit imported analyses use.
	bestEquity := scale.FromSearch(out[0].Equity)

	moves := make([]domain.CheckerMove, 0, len(out))
	for i, c := range out {
		notation := notationForCandidate(&c, notations)
		equity := scale.FromSearch(c.Equity)

		var equityError *float64
		if i > 0 {
			diff := bestEquity - equity
			equityError = &diff
		}

		mine := invertProbs(&c.Probs) // Candidate.Probs is the RESULTING position's distribution, opponent's POV
		// Chance fields are percentages [0,100], like every importer's; not
		// the fraction PreRollFacts uses.
		moves = append(moves, domain.CheckerMove{
			Index:                    i,
			AnalysisDepth:            depthLabel,
			AnalysisEngine:           EngineVersion,
			Move:                     notation,
			Equity:                   equity,
			EquityError:              equityError,
			PlayerWinChance:          100 * float64(mine[PWin]),
			PlayerGammonChance:       100 * float64(mine[PWinGammon]),
			PlayerBackgammonChance:   100 * float64(mine[PWinBackgammon]),
			OpponentWinChance:        100 * (1 - float64(mine[PWin])),
			OpponentGammonChance:     100 * float64(mine[PLoseGammon]),
			OpponentBackgammonChance: 100 * float64(mine[PLoseBackgammon]),
		})
	}
	return moves
}

// notationIndex maps each legal play's resulting board (a comparable
// Position) to its blunderDB notation, built once per position. mover is the
// player on roll: Play.Result already has the turn switched, so the domain
// boards get that same turn before conversion, or nothing matches. First
// writer wins on a duplicate board.
func notationIndex(legal []domain.LegalPlay, mover int) map[Position]string {
	opponent := domain.White
	if mover == domain.White {
		opponent = domain.Black
	}
	index := make(map[Position]string, len(legal))
	for _, play := range legal {
		res := play.Result
		res.PlayerOnRoll = opponent
		gresult, err := FromDomain(&res)
		if err != nil {
			continue
		}
		if _, seen := index[gresult]; !seen {
			index[gresult] = play.Notation
		}
	}
	return index
}

// notationForCandidate reads c's notation out of that index; an unmatched
// candidate (moves_diff_test.go says never) renders as "".
func notationForCandidate(c *Candidate, index map[Position]string) string {
	return index[c.Play.Result]
}

// evaluateCube runs the pre-roll distribution (Searcher.Probs) through the
// Janowski cube decision, with the search's own state (nil at money). It also
// returns the same probs as PreRollFacts and the verdict as a value.
func evaluateCube(gnPos *Position, pos *domain.Position, searcher *Searcher, depthLabel string, state *MatchState, owner CubeOwner, scale EquityScale) (*domain.DoublingCubeAnalysis, *PreRollFacts, CubeAction, error) {
	probs, ok := searcher.Probs(gnPos)
	if !ok {
		if searcher.stopped() {
			return nil, nil, NoDouble, ErrCanceled
		}
		return nil, nil, NoDouble, fmt.Errorf("gammonnet: could not evaluate the position for a cube decision")
	}
	cubelessNoDouble, cubelessDouble := scale.CubelessEquities(&probs, state)
	preRoll := &PreRollFacts{
		PlayerWinChance:          float64(probs[PWin]),
		PlayerGammonChance:       float64(probs[PWinGammon]),
		PlayerBackgammonChance:   float64(probs[PWinBackgammon]),
		OpponentWinChance:        1 - float64(probs[PWin]),
		OpponentGammonChance:     float64(probs[PLoseGammon]),
		OpponentBackgammonChance: float64(probs[PLoseBackgammon]),
		// pos's own referential, like Cubeful*Equity (ADR-0016, ADR-0019).
		CubelessEquity: cubelessNoDouble,
	}

	// owner is the searcher's root cube state: decision and leaves share it.
	efficiency := DefaultEfficiency(owner)
	dec, ok := DecideForSession(&probs, owner, state, efficiency, pos)
	if !ok {
		return nil, nil, NoDouble, fmt.Errorf("%w: cube decision at this score", ErrNotEvaluable)
	}

	// Into blunderDB's scale (ADR-0019) before anything is compared.
	noDouble := scale.FromDecision(dec.EquityNoDouble)
	doubleTake := scale.FromDecision(dec.EquityDoubleTake)
	doublePass := scale.FromDecision(dec.EquityDoublePass)

	// As ingest/xgmap.go's computeBestCubeAction: double is worth the cheaper
	// of take/pass, best the higher of that and no-double.
	best := noDouble
	if effectiveDouble := math.Min(doubleTake, doublePass); effectiveDouble > best {
		best = effectiveDouble
	}

	// Percentages [0,100] here; preRoll stays a fraction.
	return &domain.DoublingCubeAnalysis{
		AnalysisDepth:             depthLabel,
		AnalysisEngine:            EngineVersion,
		PlayerWinChances:          100 * float64(probs[PWin]),
		PlayerGammonChances:       100 * float64(probs[PWinGammon]),
		PlayerBackgammonChances:   100 * float64(probs[PWinBackgammon]),
		OpponentWinChances:        100 * (1 - float64(probs[PWin])),
		OpponentGammonChances:     100 * float64(probs[PLoseGammon]),
		OpponentBackgammonChances: 100 * float64(probs[PLoseBackgammon]),
		CubelessNoDoubleEquity:    cubelessNoDouble,
		CubelessDoubleEquity:      cubelessDouble,
		CubefulNoDoubleEquity:     noDouble,
		CubefulNoDoubleError:      noDouble - best,
		CubefulDoubleTakeEquity:   doubleTake,
		CubefulDoubleTakeError:    doubleTake - best,
		CubefulDoublePassEquity:   doublePass,
		CubefulDoublePassError:    doublePass - best,
		BestCubeAction:            cubeActionLabel(dec),
	}, preRoll, dec.Action, nil
}

// DecideForSession is the cube decision under the session rules a position
// carries: Jacoby from HasJacoby, and at money the beaver rule from
// HasBeaver, its answer folded into the take branch (UnderBeaver). The one
// place the analysis, the live panel and the batch read those flags from.
func DecideForSession(probs *[NumOutputs]float32, owner CubeOwner, state *MatchState, efficiency float64, pos *domain.Position) (Decision, bool) {
	beaver := state == nil && pos.HasBeaver == 1
	dec, ok := DecideEx(probs, owner, state, efficiency, pos.HasJacoby == 1, beaver)
	if !ok {
		return dec, false
	}
	return dec.UnderBeaver(), true
}

// cubeActionLabel renders the decision in BestCubeAction's vocabulary: the
// labels the XG/gnubg imports write plus the "too good" spelling
// engine.BestCubeVerdict decodes. TooGood's take/pass suffix names what the
// opponent would do if the cube came anyway, as XG writes it.
func cubeActionLabel(dec Decision) string {
	switch dec.Action {
	case DoubleTake:
		return "Double, Take"
	case DoublePass:
		return "Double, Pass"
	case TooGood:
		if dec.EquityDoubleTake <= dec.EquityDoublePass {
			return "Too good to double, take"
		}
		return "Too good to double, pass"
	default: // NoDouble
		return "No Double"
	}
}

// PlayEquity is a legal play named by the position it leaves, the opponent to
// play, and its equity in the referential of the position it is played from.
type PlayEquity struct {
	Result Position
	Equity float64
}

// PlayEquities is RankAllPlaysWithMET without the notations, which cost it more
// than the plays: for a caller that asks for hundreds of thousands of rolls. Same
// plays, same equities, same order; none for a dance. pos's dice must be set;
// searcher is re-aimed, nil takes a pooled one.
func PlayEquities(searcher *Searcher, pos *domain.Position, met *engine.MET) ([]PlayEquity, error) {
	gnPos, err := FromDomain(pos)
	if err != nil {
		return nil, err
	}
	searcher, scale, release, err := aimToRank(searcher, pos, met, 0)
	if err != nil {
		return nil, err
	}
	defer release()
	out := searcher.scratch()
	n, err := searcher.Plays(&gnPos, pos.Dice[0], pos.Dice[1], out)
	if err != nil || n == 0 {
		return nil, err
	}
	plays := make([]PlayEquity, n)
	for i, c := range out[:n] {
		plays[i] = PlayEquity{Result: c.Play.Result, Equity: scale.FromSearch(c.Equity)}
	}
	return plays, nil
}
