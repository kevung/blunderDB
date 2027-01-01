package transcription

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// Ranker evaluates a checker Position and returns EVERY legal play, best first, at
// ply, 0 unless the typist asked for more: RankPlays, on the evaluator the desktop
// (Database.TranscriptionCandidates) or the daemon (transcriptions.candidates)
// lends. An error, or no play recognised, leaves the candidates unranked.
type Ranker func(ctx context.Context, pos domain.Position, ply int) ([]domain.CheckerMove, error)

// MaxCandidatePly is the deepest ranking a typing aid may ask for.
const MaxCandidatePly = 2

// CandidateSettings is the ranking at ply, a depth out of range brought back into
// it. 0 ply is the engine's instant level: one evaluation a play, no search.
//
// No exact bear-off table answers: a session meets a new score, and so a new table,
// at every game, and one takes seconds to fill between two keystrokes.
func CandidateSettings(ply int) (analyst.Settings, error) {
	ply = min(max(ply, 0), MaxCandidatePly)
	s, err := analyst.Choice{Ply: &ply}.Choose()
	s.Searched = true
	return s, err
}

// RankPlays ranks every legal play of pos on ev, an evaluator made for s. Beyond
// 0 ply, the plays the search leaves out follow the others, under their own depth
// label and without an error.
func RankPlays(ctx context.Context, ev analyst.Evaluator, pos domain.Position, met *engine.MET, s analyst.Settings) ([]domain.CheckerMove, error) {
	r, ok := ev.(analyst.PlayRanker)
	if !ok {
		return nil, fmt.Errorf("transcription: %s does not rank every play", s.Engine)
	}
	defer ev.Bind(ctx)()
	return r.RankPlays(pos, met, s)
}

// Candidate is one legal play of the roll being entered.
type Candidate struct {
	// Index is the play's place in transcript.Candidates, the one
	// GestureSelectCandidate names.
	Index    int                  `json:"index"`
	Notation string               `json:"notation"`
	Steps    []domain.CheckerStep `json:"steps"`
	// After is the board the play leaves: the one a written Action is recognised by,
	// since the same play has several notations ("14/12 12/6" and "14/6").
	After domain.Board `json:"after"`
	// Rank is 1 for the best play; 0 for a play the engine did not rank, which
	// comes after every ranked one.
	Rank int `json:"rank"`
	// Analysis is the play's Evaluation at the requested ply (equity, equityError from the
	// best, chances), nil when unranked.
	Analysis *domain.CheckerMove `json:"analysis,omitempty"`
}

// Candidates is the roll being entered and its plays: best first when ranked,
// else in the generator's order, which is an order and not a ranking. An
// empty list is a dance.
type Candidates struct {
	Side       int         `json:"side"`
	Dice       [2]int      `json:"dice"`
	Candidates []Candidate `json:"candidates"`
	Unranked   bool        `json:"unranked"`
}

// Candidates lists the plays of the roll being entered in the draft's session,
// both dice typed, ranked by rank. The session is acquired like a gesture's
// (sessionID "" opens one) but nothing is written: the ranking runs outside
// the session's lock, so a slow engine never holds the draft's gestures.
func (s *Service) Candidates(ctx context.Context, scope string, id int64, sessionID string, ply int, rank Ranker) (*Candidates, error) {
	pos, err := s.CandidatePosition(ctx, scope, id, sessionID)
	if err != nil {
		return nil, err
	}
	return RankCandidates(ctx, pos, ply, rank), nil
}

// CandidatePosition is the position Candidates ranks the plays of, for a caller
// that ranks them once it has let the library go.
func (s *Service) CandidatePosition(ctx context.Context, scope string, id int64, sessionID string) (domain.Position, error) {
	ss, err := s.acquire(ctx, scope, id, sessionID)
	if err != nil {
		return domain.Position{}, err
	}
	pos := transcript.CandidatePosition(ss.ed.Doc)
	ss.mu.Unlock()
	if pos.Dice[0] == 0 || pos.Dice[1] == 0 {
		return domain.Position{}, fmt.Errorf("%w: %w", storage.ErrInvalid, transcript.ErrNoDice)
	}
	return pos, nil
}

// RankCandidates lists the legal plays of pos and ranks them by rank. The
// join is exact: domain.LegalMoves dedups by resulting board and the engine
// names each play by that same list.
func RankCandidates(ctx context.Context, pos domain.Position, ply int, rank Ranker) *Candidates {
	plays := domain.LegalMoves(&pos)
	out := &Candidates{Side: pos.PlayerOnRoll, Dice: pos.Dice, Candidates: make([]Candidate, 0, len(plays))}
	if len(plays) == 0 {
		return out
	}
	if rank != nil {
		byNotation := make(map[string]int, len(plays))
		for i, p := range plays {
			if _, dup := byNotation[p.Notation]; !dup {
				byNotation[p.Notation] = i
			}
		}
		if moves, err := rank(ctx, pos, ply); err == nil {
			for _, m := range moves {
				i, ok := byNotation[m.Move]
				if !ok {
					continue
				}
				out.Candidates = append(out.Candidates, Candidate{
					Index: i, Notation: plays[i].Notation, Steps: plays[i].Steps, After: plays[i].Result.Board,
					Rank: len(out.Candidates) + 1, Analysis: &m,
				})
			}
			if len(out.Candidates) > 0 {
				// A play the engine left out still belongs to the roll: it
				// follows the ranked ones, unranked, so none is lost.
				ranked := make([]bool, len(plays))
				for _, c := range out.Candidates {
					ranked[c.Index] = true
				}
				for i, p := range plays {
					if !ranked[i] {
						out.Candidates = append(out.Candidates, Candidate{Index: i, Notation: p.Notation, Steps: p.Steps, After: p.Result.Board})
					}
				}
				return out
			}
		}
	}
	out.Candidates = out.Candidates[:0]
	for i, p := range plays {
		out.Candidates = append(out.Candidates, Candidate{Index: i, Notation: p.Notation, Steps: p.Steps, After: p.Result.Board})
	}
	out.Unranked = true
	return out
}
