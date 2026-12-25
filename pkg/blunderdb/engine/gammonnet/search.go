// SPDX-License-Identifier: MIT

package gammonnet

import (
	_ "embed"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/board"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/neural"
)

// Expectiminimax over dice, 0 to 4 ply, ported from gammonNet's gn_search.
//
// # The perspective rule, which is where this goes wrong silently
//
// Evaluate answers from the position's own Turn, and Play.Result already has
// the turn switched. So the value of a play TO THE PLAYER WHO MADE IT is the
// NEGATION of the network's answer on the result. Backwards, the engine
// confidently plays its opponent's best move. Every negation below is this.
//
// # The recursion
//
//	V(pos, 0) = cubeless money equity of pos, from pos.Turn's point of view
//	V(pos, k) = SUM over the 21 distinct rolls of
//	                w(roll) * max over plays of ( -V(play.Result, k-1) )
//
// A decision with known dice at depth k scores each play at -V(play.Result, k)
// — depth k, NOT k-1: the play itself is not one of the opponent rolls.
//
// # What the leaves are worth
//
// With UseMatch every node is valued through the match equity table
// (2×MWC−1, state swapped at every ply — ADR-0016); with UseCube every leaf
// goes through the cube model at the cube its mover sees, mirrored at every
// ply alongside the state (ADR-0023). Both keep the value negating between
// sides.
const (
	// MaxPly is the deepest search this engine will build — not a claim that
	// four plies are useful (upstream: +0.00022 equity per extra ply).
	MaxPly = 4
)

// DefaultPly, DefaultPruneK, DefaultPruneEquityLoss and its CI are the
// canonical "normal" level's fields (search_levels.go), read from the
// embedded export so they cannot drift from gammonNet's `gn_search_level`.
var (
	DefaultPly                   = mustLevel("normal").Ply
	DefaultPruneK                = mustLevel("normal").PruneK
	DefaultPruneEquityLoss       = mustLevel("normal").PruneEquityLoss
	DefaultPruneEquityLossCILow  = mustLevel("normal").PruneEquityLossCILow
	DefaultPruneEquityLossCIHigh = mustLevel("normal").PruneEquityLossCIHigh
)

//go:embed strehl-prune-32_v1.9.0_2026-11-07.bin16
var embeddedPruneWeights []byte

var (
	pruneOnce sync.Once
	pruneNet  *neural.Network
	pruneErr  error
)

// embeddedPruneNetwork returns the pruning network (196→32→5, distilled from
// the big one), which sorts candidates so the big network scores only the
// survivors.
func embeddedPruneNetwork() (*neural.Network, error) {
	pruneOnce.Do(func() { pruneNet, pruneErr = neural.Load(embeddedPruneWeights) })
	return pruneNet, pruneErr
}

// SearchConfig is what a decision is searched with.
type SearchConfig struct {
	// Ply is the search depth of the decision. 0 evaluates each resulting
	// position directly; each further ply enumerates one more opponent roll.
	Ply int

	// The move filter, one triplet (accept, extra, threshold) per depth d —
	// gn_search.h's filter/filter_extra/filter_threshold. The best Filter[d]
	// candidates of the shallow ranking are searched deeper, then up to
	// FilterExtra[d] more, in ranking order, while their shallow equity stays
	// within FilterThreshold[d] of the best one's (the first that does not
	// stops the walk). Filter[d] == FilterExtra[d] == 0 means no filtering.
	// With FilterExtra[d] == 0 the threshold is never read and the filter is
	// a plain count. The threshold is in the search's own scale at that node,
	// the one the shallow ranking sorts on. Index 0 is never read: a decision
	// at depth k reads index k. SetFilter refuses an incoherent triplet.
	Filter          [MaxPly + 1]int
	FilterExtra     [MaxPly + 1]int
	FilterThreshold [MaxPly + 1]float64

	// PruneK is how many candidates the small network lets through, 0 turning
	// it off. It is raised to Filter[depth]+FilterExtra[depth] where that is
	// larger: pruning below the filter would silently search fewer candidates
	// than asked.
	PruneK int

	// The staged root of a move decision (gn_search.h's root_stage_*,
	// filtre-de-coups-spec §8): the triplet (RootStageFilter,
	// RootStageFilterExtra, RootStageFilterThreshold) picks, on the 0-ply
	// ranking, the plays scored at RootStagePly plies; Filter[Ply] then reads
	// THAT ranking. Active only when 1 <= RootStagePly < Ply; 0 is the
	// unstaged search, bit for bit. Only the root of Plays reads it: the
	// searches before the roll (cube decisions, probsAt) never do.
	// SetRootStage refuses an incoherent stage.
	RootStagePly             int
	RootStageFilter          int
	RootStageFilterExtra     int
	RootStageFilterThreshold float64

	// UseMatch and Match select the referential every node is valued in
	// (ADR-0016, gn_search.c's use_match/match): cubeless money equity, or
	// 2×MWC−1 through Match. Match is the state as the caller sees it; the
	// search swaps it at every ply itself (swap_sides). One Searcher per
	// score, as per Ply (or Reconfigure).
	UseMatch bool
	Match    board.MatchState

	// UseCube, CubeOwner and CubeX value every LEAF through the cube model
	// (gn_search.c's use_cube, t34-videau-spec §8 step 2, ADR-0023): Value at
	// efficiency CubeX, money or match recursion. CubeOwner is the cube as the
	// caller sees it; the search mirrors it at every ply exactly where it
	// swaps the match state — state and owner always travel together. No
	// double/take/pass branches in the tree; terminalValue ignores the cube,
	// as in the C.
	//
	// CubeX is fixed at the root while CubeOwner is mirrored: a mirrored leaf
	// is priced with the root's coefficient, exactly as gn_search.c does, and
	// "correcting" it here would turn the cube gold red. Per-leaf efficiency
	// was measured negligible; the model keeps the root's (ADR-0029).
	UseCube   bool
	CubeOwner board.CubeOwner
	CubeX     float64
}

// defaultLevel is the "normal" level, whose filter triplet DefaultConfig
// copies, read from the same embedded export as DefaultPruneK, never retyped.
var defaultLevel = mustLevel("normal")

// deepLevels are the published 3- and 4-ply levels DefaultConfig copies.
var deepLevels = map[int]SearchLevel{3: mustLevel("ply3"), 4: mustLevel("ply4")}

// DefaultConfig returns the canonical configuration for a given depth: pruning
// at DefaultPruneK and the published move filter (defaultLevel's triplet).
//
// The filter is what makes the depth reachable at all: a 2-ply opening
// decision costs ~13 400 evaluations with it, over 760 000 without.
//
// At 3 and 4 ply it is the published "ply3"/"ply4" level, copied whole:
// every interior node deepens one reply (gnubg's rule), and the root is
// staged — the triplet (0, 8, 0.16) over the 0-ply ranking, those scored at
// 2 plies, then (0, 2, 0.04) of that ranking scored at the full depth.
// Filter[d] is read both at a depth-d root and at a depth-d interior node,
// so this is a per-ply vector; 0 to 2 ply keep the "normal" filter untouched.
func DefaultConfig(ply int) SearchConfig {
	if ply < 0 {
		ply = 0
	}
	if ply > MaxPly {
		ply = MaxPly
	}
	if level, ok := deepLevels[ply]; ok {
		cfg := SearchConfig{Ply: ply, PruneK: level.PruneK}
		copy(cfg.Filter[:], level.Filter)
		copy(cfg.FilterExtra[:], level.FilterExtra)
		copy(cfg.FilterThreshold[:], level.FilterThreshold)
		cfg.RootStagePly = level.RootStagePly
		cfg.RootStageFilter = level.RootStageFilter
		cfg.RootStageFilterExtra = level.RootStageFilterExtra
		cfg.RootStageFilterThreshold = level.RootStageFilterThreshold
		return cfg
	}
	cfg := SearchConfig{Ply: ply, PruneK: DefaultPruneK}
	copy(cfg.Filter[:], defaultLevel.Filter)
	copy(cfg.FilterExtra[:], defaultLevel.FilterExtra)
	copy(cfg.FilterThreshold[:], defaultLevel.FilterThreshold)
	root := len(defaultLevel.Filter) - 1
	for d := len(defaultLevel.Filter); d < len(cfg.Filter); d++ {
		cfg.copyFilter(d, root)
	}
	return cfg
}

// copyFilter sets the filter at depth to the published triplet at from.
func (c *SearchConfig) copyFilter(depth, from int) {
	c.Filter[depth] = defaultLevel.Filter[from]
	c.FilterExtra[depth] = defaultLevel.FilterExtra[from]
	c.FilterThreshold[depth] = defaultLevel.FilterThreshold[from]
}

// SetFilter sets the move filter at depth to the triplet (accept, extra,
// threshold), as gn_search_set_filter does: a depth outside [0, MaxPly], a
// negative count, or a negative or non-finite threshold is refused and the
// config left untouched — never clamped into something the caller did not ask.
func (c *SearchConfig) SetFilter(depth, accept, extra int, threshold float64) error {
	if depth < 0 || depth > MaxPly || accept < 0 || extra < 0 ||
		math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 {
		return fmt.Errorf("gammonnet: filtre refusé à la profondeur %d : (%d, %d, %v)", depth, accept, extra, threshold)
	}
	c.Filter[depth] = accept
	c.FilterExtra[depth] = extra
	c.FilterThreshold[depth] = threshold
	return nil
}

// SetRootStage stages the root of a move decision through ply plies with the
// triplet (accept, extra, threshold), as gn_search_set_root_stage does: a ply
// outside [0, MaxPly-1], a negative count, or a negative or non-finite
// threshold is refused and the config left untouched. ply == 0 turns the
// stage off and zeroes all four fields.
func (c *SearchConfig) SetRootStage(ply, accept, extra int, threshold float64) error {
	if ply < 0 || ply >= MaxPly || accept < 0 || extra < 0 ||
		math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 {
		return fmt.Errorf("gammonnet: étage de racine refusé : %d plis, (%d, %d, %v)", ply, accept, extra, threshold)
	}
	if ply == 0 {
		accept, extra, threshold = 0, 0, 0
	}
	c.RootStagePly = ply
	c.RootStageFilter = accept
	c.RootStageFilterExtra = extra
	c.RootStageFilterThreshold = threshold
	return nil
}

// rootStageActive reports whether a decision at depth goes through its
// stage: only a stage strictly shallower than the decision means anything.
func (c *SearchConfig) rootStageActive(depth int) bool {
	return c.RootStagePly >= 1 && c.RootStagePly < depth
}

// filterWidest is the most candidates the move filter can deepen at depth:
// accept + extra, 0 meaning no ceiling. Negative counts read as zero.
func (c *SearchConfig) filterWidest(depth int) int {
	return max(c.Filter[depth], 0) + max(c.FilterExtra[depth], 0)
}

// filterSurvivors is how many of the n shallow-ranked candidates (best
// first) the move filter deepens at depth — gn_search.c's filter_survivors,
// n when the filter is off. With extra == 0 the band loop never runs and the
// threshold is never read: the plain count, bit for bit.
func (c *SearchConfig) filterSurvivors(depth int, ranked []Candidate, n int) int {
	return bandSurvivors(c.Filter[depth], c.FilterExtra[depth], c.FilterThreshold[depth], ranked, n)
}

// bandSurvivors is the triplet's rule itself — gn_search.c's band_survivors,
// shared by the move filter and the root stage.
func bandSurvivors(accept, extra int, threshold float64, ranked []Candidate, n int) int {
	accept = max(accept, 0)
	extra = max(extra, 0)
	if accept == 0 && extra == 0 {
		return n
	}
	keep := min(accept, n)
	if extra > 0 {
		limit := min(accept+extra, n)
		floor := ranked[0].Equity - threshold
		for keep < limit && ranked[keep].Equity >= floor {
			keep++
		}
	}
	return keep
}

// DepthLabel is the exact AnalysisDepth string a search at ply produces,
// after DefaultConfig's clamp to [0, MaxPly]. Staleness checks
// (database/db_gammonnet_batch.go) must compare against this, not the raw
// ply, or a clamped request reads as stale forever.
func DepthLabel(ply int) string {
	if ply < 0 {
		ply = 0
	}
	if ply > MaxPly {
		ply = MaxPly
	}
	return fmt.Sprintf("%d-ply", ply)
}

// Candidate is one legal play with what the search concluded about it.
type Candidate struct {
	Play board.Play
	// Probs is the distribution of the RESULTING position, from the opponent's
	// point of view — the network's raw answer, before the negation.
	Probs [board.NumOutputs]float32
	// Equity is the play's value to the player who made it.
	Equity float64
}

// Searcher owns everything one search needs. A Network is read-only and shared;
// a Searcher is not, and each goroutine takes its own.
type Searcher struct {
	cfg   SearchConfig
	net   *neural.Network
	prune *neural.Network

	ev      *neural.Evaluator
	pruneEv *neural.Evaluator
	cache   *evalCache
	rolls   [NumRolls]diceRoll

	lent       time.Duration // helper time spent on this searcher's forks (LentTime)
	evals      uint64        // big-network evaluations that actually ran
	pruneEvals uint64        // small-network evaluations
	cacheHits  uint64

	// batchFilled and batchSlotted: positions a fill pass evaluated, against
	// the lanes they occupy at EvalBatchWidth. Their ratio is the batch fill.
	batchFilled  uint64
	batchSlotted uint64

	// cubeValuations compte les distributions réellement valuées par le
	// modèle de videau (là où nodeValue appelle Value : jamais un nœud
	// terminal, jamais sous UseCube éteint) — le pendant de
	// gn_search_cube_valuations. Un nœud évalué ne porte pas toujours une
	// valuation : le dénominateur se compte, il ne se suppose pas.
	cubeValuations uint64

	// nestedForks counts the forks opened inside another fork's task, the
	// nesting that keeps cores busy once a node's own subtrees run out. It
	// depends on the tree alone, not on which tokens were free; inTask is set
	// while s runs such a task.
	nestedForks uint64
	inTask      bool

	// team is nil for a serial searcher; otherwise the budget and helpers its
	// forks hand subtrees to (parallel.go). A helper shares its lender's team.
	team *team

	// stop is shared with the helpers: one context interrupts the whole
	// search (cancel.go).
	stop *stopSwitch
	// yieldTo is the budget whose claims this search parks behind at each
	// roll (YieldsTo); nil for a search that never yields.
	yieldTo *cores.Cores

	// La file aplatie de deepenGroups et ses résultats, gardées avec le
	// brouillon pour ne pas allouer par décision.
	// frontierBest[(groupOffset+i)*NumRolls+r] est la valeur du lancer r pour
	// le candidat i d'un groupe : un emplacement par tâche, fixé avant que la
	// file ne démarre, jamais partagé.
	frontier     []rollTask
	frontierBest []float64

	// Brouillon de la racine de probsAt (search_probs.go) : un groupe de
	// candidats par lancer racine, pour que les 21 lancers passent ensemble
	// par deepenGroups. probeGroups est la sous-tranche soumise ;
	// probePassed/probeDanced tiennent la position d'un lancer qui danse,
	// résolu hors groupe.
	probeCands  [NumRolls][]Candidate
	probeGroups [][]Candidate
	probePassed [NumRolls]board.Position
	probeDanced [NumRolls]bool

	// matchStates holds the only two match states a decision's recursion
	// needs: even levels see [0], odd levels [1] (Swap only exchanges the
	// away scores). seedMatchState fixes both at level 0; deeper levels index
	// them (childMatchState) instead of allocating a swapped copy per step.
	// hasMatchState is false for money; a helper is lent a copy of the pair.
	matchStates   [2]board.MatchState
	hasMatchState bool

	gen   [MaxPly + 2]*board.Generator
	plays [MaxPly + 2][]board.Play
	cands [MaxPly + 2][]Candidate
	feat  [neural.NumFeatures]float32

	// best is the candidate buffer (164 Ko) for the entry points that do not
	// take one: BestPlay and evaluateMoves. Allocated on first use, since a
	// helper never touches it.
	best []Candidate

	// Le brouillon du lot de shallowFill, le chemin le plus chaud du moteur,
	// alloué une fois. batchOf[l] est le candidat de la voie l : le lot ne
	// contient que les survivants (ni terminaux ni hits de cache), donc les
	// voies ne suivent pas les indices des candidats.
	batchFeat  [neural.EvalBatchWidth][neural.NumFeatures]float32
	batchProbs [neural.EvalBatchWidth][board.NumOutputs]float32
	batchOf    [neural.EvalBatchWidth]int
}

// NewSearcher builds a searcher over the embedded networks. A UseMatch config
// whose Match is not IsValid() is an error, never a silent fall-back to money
// (ADR-0016).
func NewSearcher(cfg SearchConfig) (*Searcher, error) {
	if cfg.UseMatch && !cfg.Match.IsValid() {
		return nil, fmt.Errorf("%w: match state %+v", errNotEvaluable, cfg.Match)
	}
	net, err := embeddedNetwork()
	if err != nil {
		return nil, err
	}
	var pn *neural.Network
	if cfg.PruneK > 0 {
		if pn, err = embeddedPruneNetwork(); err != nil {
			return nil, err
		}
	}
	return newSearcherWith(cfg, net, pn), nil
}

// newSearcherWith builds a searcher over explicit networks. prune may be nil,
// which turns pruning off whatever PruneK says.
func newSearcherWith(cfg SearchConfig, net, prune *neural.Network) *Searcher {
	return newSearcherWithCache(cfg, net, prune, defaultCacheLog2)
}

// newSearcherWithCache is newSearcherWith with the cache size broken out.
func newSearcherWithCache(cfg SearchConfig, net, prune *neural.Network, cacheLog2 uint) *Searcher {
	if cfg.Ply < 0 {
		cfg.Ply = 0
	}
	if cfg.Ply > MaxPly {
		cfg.Ply = MaxPly
	}
	s := &Searcher{
		cfg:   cfg,
		net:   net,
		prune: prune,
		ev:    neural.NewEvaluator(net),
		cache: newEvalCache(cacheLog2),
		rolls: buildRolls(),
		stop:  new(stopSwitch),
	}
	if prune != nil {
		s.pruneEv = neural.NewEvaluator(prune)
	}
	return s
}

// playsAt et candsAt sont les brouillons du niveau level, alloués au premier
// usage : un auxiliaire par cœur les multiplie, et une décision à 2 ply ne
// descend que trois niveaux sur six. Aucun verrou : un Searcher appartient à
// une goroutine.
func (s *Searcher) playsAt(level int) []board.Play {
	if s.plays[level] == nil {
		s.plays[level] = make([]board.Play, board.MaxPlays)
	}
	return s.plays[level]
}

func (s *Searcher) candsAt(level int) []Candidate {
	if s.cands[level] == nil {
		s.cands[level] = make([]Candidate, board.MaxPlays)
	}
	return s.cands[level]
}

// genAt est le générateur de coups du niveau level, alloué au premier usage
// (166 Ko chacun, la moitié du coût de construction d'un chercheur).
func (s *Searcher) genAt(level int) *board.Generator {
	if s.gen[level] == nil {
		s.gen[level] = &board.Generator{}
	}
	return s.gen[level]
}

// pruneKeep is how many candidates survive the small network at a given depth.
func (s *Searcher) pruneKeep(depth int) int {
	if s.prune == nil || s.cfg.PruneK <= 0 {
		return 0
	}
	keep := s.cfg.PruneK
	if depth >= 0 && depth <= MaxPly {
		keep = max(keep, s.cfg.filterWidest(depth))
	}
	return keep
}

// matchState is s.cfg.Match as a pointer, or nil under money valuation.
func (s *Searcher) matchState() *board.MatchState {
	if !s.cfg.UseMatch {
		return nil
	}
	m := s.cfg.Match
	return &m
}

// Plays scores every legal play for the given dice and writes them into out,
// best first. It returns how many there are; 0 means a dance.
func (s *Searcher) Plays(pos *board.Position, d1, d2 int, out []Candidate) (int, error) {
	if !pos.Valid() {
		return 0, fmt.Errorf("gammonnet: position is not structurally valid")
	}
	if d1 < 1 || d1 > 6 || d2 < 1 || d2 > 6 {
		return 0, fmt.Errorf("gammonnet: dice %d-%d out of range", d1, d2)
	}
	n := s.rankRoot(pos, d1, d2, out)
	if n < 0 {
		if s.stopped() {
			return 0, cores.ErrCanceled
		}
		return 0, fmt.Errorf("gammonnet: play generation refused or overflowed")
	}
	return n, nil
}

// ScorePlays values only the plays of pos for d1-d2 whose resulting position
// keep accepts, at s's depth, and writes them into out best first; it returns
// how many there are. Each kept play carries the equity a full search at that
// depth gives it when it reaches the last pass — deepen is that very pass —
// whatever the filters would have done with it. Nothing is pruned: a play the
// pruning network would cut can be asked for.
func (s *Searcher) ScorePlays(pos *board.Position, d1, d2 int, keep func(result *board.Position) bool, out []Candidate) (int, error) {
	if !pos.Valid() {
		return 0, fmt.Errorf("gammonnet: position is not structurally valid")
	}
	if d1 < 1 || d1 > 6 || d2 < 1 || d2 > 6 {
		return 0, fmt.Errorf("gammonnet: dice %d-%d out of range", d1, d2)
	}
	owner := s.cfg.CubeOwner
	n := s.rankPlaysShallowKeep(pos, d1, d2, 0, 0, s.matchState(), owner, out)
	if n < 0 {
		if s.stopped() {
			return 0, cores.ErrCanceled
		}
		return 0, fmt.Errorf("gammonnet: play generation refused or overflowed")
	}
	kept := 0
	for i := 0; i < n; i++ {
		if keep(&out[i].Play.Result) {
			out[kept], out[i] = out[i], out[kept]
			kept++
		}
	}
	if kept > 0 && s.cfg.Ply > 0 && !s.deepen(out, kept, s.cfg.Ply, 0, owner) {
		if s.stopped() {
			return 0, cores.ErrCanceled
		}
		return 0, fmt.Errorf("gammonnet: deep search refused")
	}
	sortByEquity(out[:kept])
	return kept, nil
}

// rankPlaysShallow fait les phases une et deux de rankPlays — générer,
// élaguer, valoriser, trier — sans approfondir, pour que la racine de probsAt
// assemble plusieurs groupes avant d'approfondir.
func (s *Searcher) rankPlaysShallow(pos *board.Position, d1, d2, depth, level int, state *board.MatchState, owner board.CubeOwner, out []Candidate) int {
	return s.rankPlaysShallowKeep(pos, d1, d2, s.pruneKeep(depth), level, state, owner, out)
}

// rankPlaysShallowKeep is rankPlaysShallow with the pruning pass keeping an
// explicit keep (0: no pruning) — gn_search.c's rank_plays_prune_to followed
// by rank_plays_shallow, so the staged root can widen it.
func (s *Searcher) rankPlaysShallowKeep(pos *board.Position, d1, d2, keep, level int, state *board.MatchState, owner board.CubeOwner, out []Candidate) int {
	if level >= len(s.plays) {
		return -1
	}
	if level == 0 {
		s.seedMatchState(state) // fixes matchStates[0]/[1] for this whole chain
	}
	plays := s.playsAt(level)
	count := s.genAt(level).LegalPlays(pos, d1, d2, plays)
	if count <= 0 {
		return count // 0 is a dance, -1 a refusal
	}
	written := count
	if written > len(out) {
		return -1
	}
	for i := 0; i < written; i++ {
		out[i].Play = plays[i]
	}

	theirs := s.childMatchState(level)
	theirOwner := owner.Mirror()

	if keep > 0 && written > keep {
		s.shallowFill(s.pruneEv, out[:written], false)
		s.valueSweep(out[:written], theirs, theirOwner)
		sortByEquity(out[:written])
		written = keep
	}

	s.shallowFill(s.ev, out[:written], true)
	s.valueSweep(out[:written], theirs, theirOwner)
	sortByEquity(out[:written])
	return written
}

// BestPlay returns the highest-valued play. It reports false on a dance.
func (s *Searcher) BestPlay(pos *board.Position, d1, d2 int) (Candidate, bool, error) {
	n, err := s.Plays(pos, d1, d2, s.scratch())
	if err != nil || n == 0 {
		return Candidate{}, false, err
	}
	return s.best[0], true, nil
}

// scratch is the ranking buffer, allocated on first use. Not goroutine-safe,
// like every other piece of a Searcher's scratch.
func (s *Searcher) scratch() []Candidate {
	if s.best == nil {
		s.best = make([]Candidate, board.MaxPlays)
	}
	return s.best
}

// rankPlays generates, scores and orders the plays at one node.
//
// level indexes the scratch buffers (the nesting, not the search depth).
// state and owner are as pos's own mover sees them (nil state for money).
// theirs and theirOwner (swapped/mirrored once) value the results and go to
// the deep pass, both derived from the same unswapped pair, as in
// gn_search.c's rank_plays_finish/rank_plays_deepen.
func (s *Searcher) rankPlays(pos *board.Position, d1, d2, depth, level int, state *board.MatchState, owner board.CubeOwner, out []Candidate) int {
	// Phases one et deux : générer, élaguer, valoriser, trier.
	written := s.rankPlaysShallow(pos, d1, d2, depth, level, state, owner, out)
	if written <= 0 {
		return written // 0 est une danse, -1 un refus
	}

	// Phase trois : approfondir les meilleurs.
	if depth <= 0 {
		return written
	}
	if !s.deepen(out, s.cfg.filterSurvivors(depth, out, written), depth, level, owner) {
		return -1
	}
	return written
}

// deepen scores out[:searched] at depth plies and re-sorts them among
// themselves — phase three of rankPlays, and each pass of the staged root.
// out ranks pos's plays at level; owner is pos's mover's. A finished game
// keeps the exact value of the shallow sweep.
func (s *Searcher) deepen(out []Candidate, searched, depth, level int, owner board.CubeOwner) bool {
	theirs := s.childMatchState(level)
	theirOwner := owner.Mirror()
	// À la racine, tous les candidats partent dans une seule file
	// (deepenGroups) : une barrière par décision. Plus bas, à partir de
	// splitDepth, un candidat par tâche (parallel.go) ; ailleurs la boucle
	// sérielle, comme sous splitDepth à la racine. Chaque tâche n'écrit que
	// l'équité de son candidat, et le tri suit la barrière : terme pour terme
	// identique.
	switch {
	case level == 0 && depth >= splitDepth && s.parallel():
		if !s.deepenGroups([][]Candidate{out[:searched]}, depth, theirs, theirOwner) {
			return false
		}
	case depth >= splitDepth && searched > 1 && s.parallel():
		ok := s.fork(searched, func(w *Searcher, i int) bool {
			if out[i].Play.Result.IsOver() {
				return true // keeps the exact terminal value from the sweep
			}
			v, ok := w.positionEquity(&out[i].Play.Result, depth, level+1, theirs, theirOwner)
			out[i].Equity = -v
			return ok
		})
		if !ok {
			return false
		}
	default:
		for i := 0; i < searched; i++ {
			if out[i].Play.Result.IsOver() {
				continue // keeps the exact terminal value from the sweep
			}
			v, ok := s.positionEquity(&out[i].Play.Result, depth, level+1, theirs, theirOwner)
			if !ok {
				return false
			}
			out[i].Equity = -v
		}
	}
	sortByEquity(out[:searched])
	return true
}

// rankRoot ranks the root of a move decision — gn_search.c's rank_root.
// Unstaged, it is rankPlays at s.cfg.Ply, untouched. Staged
// (SearchConfig.RootStagePly), one pass sits between the shallow ranking and
// the deep one:
//
//  1. the shallow ranking, its pruning pass keeping at least as many as the
//     stage can deepen;
//  2. the stage's triplet over that 0-ply ranking; its survivors scored at
//     RootStagePly plies and re-sorted among themselves;
//  3. Filter[Ply] over the STAGE's survivors only, scored at Ply plies.
//
// Every candidate keeps the equity of the deepest pass it reached: plays at
// Ply plies first, then the stage's other survivors, then the 0-ply rest.
func (s *Searcher) rankRoot(pos *board.Position, d1, d2 int, out []Candidate) int {
	depth, state, owner := s.cfg.Ply, s.matchState(), s.cfg.CubeOwner
	if !s.cfg.rootStageActive(depth) {
		return s.rankPlays(pos, d1, d2, depth, 0, state, owner, out)
	}
	keep := s.pruneKeep(depth)
	if keep > 0 {
		keep = max(keep, max(s.cfg.RootStageFilter, 0)+max(s.cfg.RootStageFilterExtra, 0))
	}
	written := s.rankPlaysShallowKeep(pos, d1, d2, keep, 0, state, owner, out)
	if written <= 0 {
		return written
	}
	staged := bandSurvivors(s.cfg.RootStageFilter, s.cfg.RootStageFilterExtra,
		s.cfg.RootStageFilterThreshold, out, written)
	if !s.deepen(out, staged, s.cfg.RootStagePly, 0, owner) {
		return -1
	}
	if !s.deepen(out, s.cfg.filterSurvivors(depth, out, staged), depth, 0, owner) {
		return -1
	}
	return written
}

// seedMatchState fixes matchStates[0]/[1] from state as pos's mover sees it
// at level 0. Called wherever a chain begins at level 0; idempotent.
func (s *Searcher) seedMatchState(state *board.MatchState) {
	if state == nil {
		s.hasMatchState = false
		return
	}
	s.hasMatchState = true
	s.matchStates[0] = *state
	s.matchStates[1] = state.Swap()
}

// childMatchState is the state seen from the other side at level+1 —
// gn_search.c's swap_sides, as an index into matchStates. nil for money.
func (s *Searcher) childMatchState(level int) *board.MatchState {
	if !s.hasMatchState {
		return nil
	}
	return &s.matchStates[(level+1)&1]
}

// shallowFill writes each candidate's resulting distribution. useCache is false
// for the pruning pass: the small network's ordering must not depend on
// evaluation history.
//
// Elle alimente le noyau groupé (ADR-0024) : les candidats d'un appel sont
// des frères, dont l'union des entrées actives est petite, le lot où le noyau
// est au mieux. Terminaux, hits de cache et encodages refusés sortent du lot ;
// les survivants partent par tranches de EvalBatchWidth (la queue partielle
// est l'affaire du noyau). Le lot cherche en cache avant de ranger, ce qui
// peut rendre quelques hits de plus : seuls les compteurs bougent, un hit
// rend les bits d'un calcul (cache.go).
func (s *Searcher) shallowFill(ev *neural.Evaluator, cands []Candidate, useCache bool) {
	filled, lanes := 0, 0
	for i := range cands {
		res := &cands[i].Play.Result
		if res.IsOver() {
			cands[i].Probs = [board.NumOutputs]float32{}
			continue
		}
		if useCache && s.cache.lookup(res, &cands[i].Probs) {
			s.cacheHits++
			continue
		}
		// EncodeLegal : une position générée est légale par construction, et
		// les points d'entrée publics valident une fois, à l'entrée.
		neural.EncodeLegal(res, &s.batchFeat[lanes])
		s.batchOf[lanes] = i
		lanes++
		if lanes == neural.EvalBatchWidth {
			s.flushBatch(ev, cands, lanes, useCache)
			filled += lanes
			lanes = 0
		}
	}
	if lanes > 0 {
		s.flushBatch(ev, cands, lanes, useCache)
		filled += lanes
	}
	// Les tranches sont pleines sauf la dernière : les voies occupées sont
	// exactement BatchSlots(filled).
	s.batchFilled += uint64(filled)
	s.batchSlotted += uint64(neural.BatchSlots(filled))
}

// flushBatch évalue les n premières voies du brouillon et redistribue les
// résultats aux candidats de batchOf, avec les mêmes compteurs qu'une
// évaluation unitaire. Le petit réseau ne touche jamais le cache.
//
// Le repli scalaire est inatteignable en pratique (EvaluateBatch ne refuse
// que ce qu'Evaluate refuse) ; il reproduit l'évaluation unitaire plutôt que
// d'inventer une valeur.
func (s *Searcher) flushBatch(ev *neural.Evaluator, cands []Candidate, n int, useCache bool) {
	err := ev.EvaluateBatch(&s.batchFeat, n, &s.batchProbs)
	for l := 0; l < n; l++ {
		i := s.batchOf[l]
		if err == nil {
			cands[i].Probs = s.batchProbs[l]
		} else {
			_ = ev.Evaluate(s.batchFeat[l][:], &cands[i].Probs)
		}
		if useCache {
			s.evals++
			s.cache.store(&cands[i].Play.Result, &cands[i].Probs)
		} else {
			s.pruneEvals++
		}
	}
}

// valueSweep turns each candidate's distribution into its value to the player
// who made the play — hence the negation. state and owner are as the
// RESULTING position's mover sees them.
func (s *Searcher) valueSweep(cands []Candidate, state *board.MatchState, owner board.CubeOwner) {
	for i := range cands {
		res := &cands[i].Play.Result
		if res.IsOver() {
			cands[i].Equity = -terminalValue(res, state)
			continue
		}
		cands[i].Equity = -s.nodeValue(&cands[i].Probs, state, owner)
	}
}

// nodeValue is the value of one evaluated node from its own mover's view:
// CubelessValue, or under UseCube Value at owner, on the same scale. A
// failure values as 0.
//
// gn_search.c's node_value also reads the exact two-sided table for money
// leaves; this port never does, and the search gold is produced with no
// table loaded — a documented divergence.
func (s *Searcher) nodeValue(probs *[board.NumOutputs]float32, state *board.MatchState, owner board.CubeOwner) float64 {
	if !s.cfg.UseCube {
		return board.CubelessValue(probs, state)
	}
	s.cubeValuations++
	v, ok := Value(probs, owner, state, s.cfg.CubeX)
	if !ok {
		return 0
	}
	return v
}

// positionEquity is the value of a position to the player on turn, at depth.
// state is the match state as pos's OWN mover sees it, or nil under money
// valuation; owner the cube as that mover sees it.
//
// From splitDepth on a parallel searcher, the 21 rolls are handed out longest
// first (rollsByCost), each into its own slot, and summed after the barrier in
// ascending roll index — the order of the serial loop.
func (s *Searcher) positionEquity(pos *board.Position, depth, level int, state *board.MatchState, owner board.CubeOwner) (float64, bool) {
	if level == 0 {
		s.seedMatchState(state) // only a direct test entry point takes this in production
	}
	if pos.IsOver() {
		return terminalValue(pos, state), true
	}
	if depth <= 0 {
		return s.leafValue(pos, state, owner), true
	}
	if level >= len(s.cands) {
		return 0, false
	}
	var best [NumRolls]float64
	if depth >= splitDepth && s.parallel() {
		ok := s.fork(NumRolls, func(w *Searcher, k int) bool {
			r := rollsByCost[k]
			v, ok := w.oneRoll(pos, depth, level, r, state, owner, w.candsAt(level))
			best[r] = v
			return ok
		})
		if !ok {
			return 0, false
		}
	} else {
		cands := s.candsAt(level)
		for r := 0; r < NumRolls; r++ {
			v, ok := s.oneRoll(pos, depth, level, r, state, owner, cands)
			if !ok {
				return 0, false
			}
			best[r] = v
		}
	}

	var sum float64
	for r := 0; r < NumRolls; r++ {
		sum += float64(s.rolls[r].weight * best[r])
	}
	return sum, true
}

// oneRoll is the value of the best reply to one roll. state and owner are
// pos's own — unswapped, since pos and its mover are unchanged by which dice
// came up.
func (s *Searcher) oneRoll(pos *board.Position, depth, level, r int, state *board.MatchState, owner board.CubeOwner, cands []Candidate) (float64, bool) {
	if s.yieldTo != nil && s.yieldTo.Yield(s.stopDone()) != nil {
		// Woken by the context before its hook set the flag: set it here,
		// so not one evaluation runs on the forfeited token and the search
		// still reports ErrCanceled.
		s.markStopped()
	}
	if s.stopped() {
		return 0, false
	}
	roll := s.rolls[r]
	n := s.rankPlays(pos, int(roll.d1), int(roll.d2), depth-1, level, state, owner, cands)
	if n < 0 {
		return 0, false
	}
	if n > 0 {
		return cands[0].Equity, true
	}
	// No legal play: the turn passes, so state is swapped and owner mirrored.
	passed := *pos
	passed.SwapTurn()
	v, ok := s.positionEquity(&passed, depth-1, level+1, s.childMatchState(level), owner.Mirror())
	if !ok {
		return 0, false
	}
	return -v, true
}

// rollTask est un lancer à évaluer et l'emplacement où ranger sa valeur,
// fixé avant que la file ne démarre : l'ordonnancement choisit qui calcule,
// jamais l'ordre d'addition.
type rollTask struct {
	pos  *board.Position
	roll int // index du lancer dans s.rolls, 0..20
	slot int // index dans le tableau de résultats du niveau
}

// rollsByCost est l'ordre LPT (Longest Processing Time first) des 21 lancers :
// coût décroissant, ce qui borne le makespan à 4/3 − 1/(3m) de l'optimum
// (Graham 1969) au lieu de laisser la tâche la plus longue tomber en dernier.
//
// Le coût est mesuré (TestProbeRollCost, évaluations par sous-arbre, 24
// positions à 2 ply) et contredit le proxy « les doubles d'abord » :
//
//	2-6 17 256   3-6 17 256   2-3 17 184   3-4 17 160   1-4 16 920
//	2-5 16 896   4-5 16 704   5-6 16 584   1-5 16 536   1-2 14 928
//	2-2 14 400   2-4 13 056   4-4 12 960   4-6 12 888   1-3 12 672
//	1-6 12 456   3-5 12 120   5-5 11 976   3-3 11 928   1-1 11 736
//	6-6 11 232
//
// Les doubles sont parmi les moins chers : l'élagage ne garde que douze de
// leurs nombreux coups, et leur sous-arbre est plus étroit. Les évaluations
// sont retenues plutôt que le temps parce qu'elles sont déterministes.
var rollsByCost = [NumRolls]int{10, 14, 7, 12, 3, 9, 16, 19, 4, 1, 6, 8, 15, 17, 2, 5, 13, 18, 11, 0, 20}

// deepenGroups approfondit tous les candidats d'un ou plusieurs groupes (un
// niveau de rankPlays, ou un lancer racine de probsAt) dans une seule file et
// derrière une seule barrière : une file de 63 tâches se répartit bien mieux
// sur les cœurs que trois de 21.
//
// Le résultat ne bouge pas d'un bit : la somme pondérée reste sérielle, par
// candidat, en index de lancer croissant, en float64 (l'équivalent aplati de
// positionEquity) ; un groupe n'écrit jamais l'emplacement d'un autre.
//
// state et owner sont ceux de la position résultante, déjà échangés et
// miroités, les mêmes pour tous les groupes.
func (s *Searcher) deepenGroups(groups [][]Candidate, depth int, state *board.MatchState, owner board.CubeOwner) bool {
	need := 0
	for _, g := range groups {
		need += len(g) * NumRolls
	}
	if need == 0 {
		return true
	}
	if cap(s.frontierBest) < need {
		s.frontierBest = make([]float64, need)
		s.frontier = make([]rollTask, 0, need)
	}
	best := s.frontierBest[:need]
	tasks := s.frontier[:0]

	// groupOffset[g] est le nombre de candidats des groupes avant g : le
	// candidat i du groupe g occupe (groupOffset[g]+i)*NumRolls+r.
	// len(groups) <= NumRolls.
	var groupOffset [NumRolls]int
	off := 0
	for g, cands := range groups {
		groupOffset[g] = off
		off += len(cands)
	}

	// Ordre LPT sur la file entière, tous groupes confondus.
	for _, r := range rollsByCost {
		for g, cands := range groups {
			base := groupOffset[g] * NumRolls
			for i := range cands {
				if cands[i].Play.Result.IsOver() {
					continue // la valeur terminale du sweep est déjà la bonne
				}
				tasks = append(tasks, rollTask{pos: &cands[i].Play.Result, roll: r, slot: base + i*NumRolls + r})
			}
		}
	}
	s.frontier = tasks
	if !s.runRollTasks(tasks, depth, state, owner, best) {
		return false
	}

	for g, cands := range groups {
		base := groupOffset[g] * NumRolls
		for i := range cands {
			if cands[i].Play.Result.IsOver() {
				continue
			}
			var sum float64
			b := base + i*NumRolls
			for r := 0; r < NumRolls; r++ {
				sum += float64(s.rolls[r].weight * best[b+r])
			}
			cands[i].Equity = -sum
		}
	}
	return true
}

// runRollTasks vide la file par fork (parallel.go) : l'appelant et les
// auxiliaires qu'il recrute piochent la tâche suivante dans l'ordre LPT ;
// chaque résultat va dans son emplacement fixé d'avance.
//
// Une tâche tourne au niveau 1 : le niveau 0 est celui de la racine, dont
// le brouillon et la paire d'états de match doivent survivre à la file
// quand l'appelant exécute lui-même une tâche. state (déjà échangé) est
// matchStates[1], ce que childMatchState(0) rend : le niveau 1 lit la même
// paire que la récursion sérielle.
func (s *Searcher) runRollTasks(tasks []rollTask, depth int, state *board.MatchState, owner board.CubeOwner, out []float64) bool {
	return s.fork(len(tasks), func(w *Searcher, k int) bool {
		t := tasks[k]
		v, ok := w.oneRoll(t.pos, depth, 1, t.roll, state, owner, w.candsAt(1))
		out[t.slot] = v
		return ok
	})
}

// leafValue is the value of a position from its own turn's point of view:
// evaluate once, then nodeValue — cubeless money equity with no match state,
// 2×MWC−1 otherwise, either one through the cube model under UseCube.
func (s *Searcher) leafValue(pos *board.Position, state *board.MatchState, owner board.CubeOwner) float64 {
	var probs [board.NumOutputs]float32
	if !s.cache.lookup(pos, &probs) {
		neural.EncodeLegal(pos, &s.feat)
		_ = s.ev.Evaluate(s.feat[:], &probs)
		s.evals++
		s.cache.store(pos, &probs)
	} else {
		s.cacheHits++
	}
	return s.nodeValue(&probs, state, owner)
}

// sortByEquity orders candidates best first.
//
// Stable: on an exact tie generation order is kept, the rule gammonNet also
// follows since v1.3.0.
//
// Typed (sort.SliceStable allocates per call). Under sortInsertionMax a
// stable insertion sort; above it (a pruning pass on a double) the typed
// stable sort. A stable permutation is unique, so which ran never changes
// the order.
func sortByEquity(c []Candidate) {
	if len(c) < 2 {
		return
	}
	if len(c) <= sortInsertionMax {
		for i := 1; i < len(c); i++ {
			for j := i; j > 0 && c[j].Equity > c[j-1].Equity; j-- {
				c[j], c[j-1] = c[j-1], c[j]
			}
		}
		return
	}
	slices.SortStableFunc(c, func(a, b Candidate) int {
		switch {
		case a.Equity > b.Equity:
			return -1
		case b.Equity > a.Equity:
			return 1
		default:
			return 0
		}
	})
}

// sortInsertionMax is where sortByEquity stops inserting and starts merging;
// most real candidate lists hold fewer than thirty plays.
const sortInsertionMax = 48

// Counters reports what the last searches cost: big-network evaluations that
// actually ran, small-network (pruning) evaluations, and cache hits. A cache
// hit is an evaluation that did not happen.
//
// Helpers are counted in: a fork carries their counters back to the searcher
// that opened it (a root-only figure would shrink as cores are added). Call
// between searches, never during one.
func (s *Searcher) Counters() (evals, pruneEvals, cacheHits uint64) {
	return s.evals, s.pruneEvals, s.cacheHits
}

// BatchFill reports how many positions the fill passes evaluated, and how many
// lanes those positions would occupy at EvalBatchWidth. filled/slotted is the
// batch fill ratio; the shortfall is the work a batched kernel computes and
// discards. Helpers are counted in, as in Counters.
func (s *Searcher) BatchFill() (filled, slotted uint64) {
	return s.batchFilled, s.batchSlotted
}

// CubeValuations reports how many distributions the cube model actually
// valued, helpers counted in.
func (s *Searcher) CubeValuations() uint64 {
	return s.cubeValuations
}

// ResetCounters zeroes them (not LentTime).
func (s *Searcher) ResetCounters() {
	lent := s.lent
	s.takeCounts()
	s.lent = lent
}

// WithWorkers lets the searcher's search spread over at most n goroutines of
// its own (its own budget, n-1 helpers beside the caller): the measurement
// and test entry point. A search that runs beside others takes WithCores
// (cores.Process()) instead, so that nothing stacked asks for more than the
// machine.
//
// The answer is unchanged, bit for bit (parallel.go).
func (s *Searcher) WithWorkers(n int) *Searcher {
	if n <= 1 {
		return s.WithCores(nil)
	}
	return s.WithCores(cores.New(n - 1))
}

// WithCores lets the searcher hand subtrees out to helpers whenever c has a
// free token; nil makes it serial again. Its cache becomes shared with the
// helpers (one lock per slice of slots).
func (s *Searcher) WithCores(c *cores.Cores) *Searcher {
	if c == nil {
		s.team = nil
		return s
	}
	s.cache.share()
	s.team = &team{cores: c}
	return s
}

// YieldsTo makes the searcher a background one: at each roll, while c is
// claimed (Cores.Claim), the goroutine running it parks and lends its token to
// the claimant, then goes on where it stopped. The goroutine that starts a
// search must hold a token of c (Cores.HoldBackground). A parked search wakes
// when its BindContext context ends, and unwinds as cancelled. nil never yields. The
// answer is unchanged, bit for bit: parking only delays the next roll.
func (s *Searcher) YieldsTo(c *cores.Cores) *Searcher {
	s.yieldTo = c
	return s
}

// CoresFor is the budget a search at ply should fork into: the process's
// (cores.Process) from 2 ply, nil (serial) below, where the hand-offs cost more
// than they return (ADR-0011). The 2-ply floor is measured:
//
//	0 ply  286 µs serial, 352 µs with eight goroutines — there is no roll
//	       queue to spread at all, only barriers to pay for. This is the tier
//	       the board refreshes synchronously on every edit.
//	1 ply  3,5 ms serial, 1,8 ms with eight goroutines — a real speedup, and
//	       still a net loss once the pool's start-up is on the hook.
//	2 ply  250 ms serial, 55 ms with eight goroutines. Nothing to weigh.
//
// Every search shares the one budget, the live panel's and a batch's alike:
// a batch goroutine holds a token per position (Cores.Hold), so a batch that
// fills the machine leaves no token to fork into, and one that does not —
// its tail, a match of five positions — lends the idle cores to the searches
// still running. Nothing stacked ever asks for more than GOMAXPROCS.
func CoresFor(ply int) *cores.Cores {
	if ply < 2 {
		return nil
	}
	return cores.Process()
}

// Reconfigure points an existing searcher at a new configuration — same
// networks, scratch and cache — so a batch job reuses one searcher per
// goroutine instead of allocating 5.5 MB per position.
//
// The cache is deliberately kept: a hit returns exactly what a miss would
// compute, whatever the score, cube or depth (cache.go). The networks are
// never swapped: pruning stays on iff the searcher was built with a prune
// network. An invalid match state is refused, like NewSearcher.
func (s *Searcher) Reconfigure(cfg SearchConfig) error {
	if cfg.UseMatch && !cfg.Match.IsValid() {
		return fmt.Errorf("%w: match state %+v", errNotEvaluable, cfg.Match)
	}
	if cfg.Ply < 0 {
		cfg.Ply = 0
	}
	if cfg.Ply > MaxPly {
		cfg.Ply = MaxPly
	}
	s.cfg = cfg
	return nil
}
