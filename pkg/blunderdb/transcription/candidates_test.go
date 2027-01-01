package transcription

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// rollPosition is the opening position with dice d1-d2 on roll.
func rollPosition(t *testing.T, d1, d2 int) domain.Position {
	t.Helper()
	doc := transcript.Document{Header: transcript.Header{MatchLength: 7}}
	doc.Entry = &transcript.Entry{Side: 0, Dice: [2]int{d1, d2}}
	pos := transcript.CandidatePosition(doc)
	if len(domain.LegalMoves(&pos)) < 3 {
		t.Fatalf("roll %d-%d: too few plays for the test", d1, d2)
	}
	return pos
}

func TestRankCandidatesJoinsByNotationAndKeepsEveryPlay(t *testing.T) {
	pos := rollPosition(t, 4, 2)
	plays := domain.LegalMoves(&pos)
	// The engine ranks the last two plays only, last first.
	n := len(plays)
	rank := func(context.Context, domain.Position, int) ([]domain.CheckerMove, error) {
		return []domain.CheckerMove{{Move: plays[n-1].Notation, Equity: 0.1}, {Move: "not a play"}, {Move: plays[n-2].Notation, Equity: 0.05}}, nil
	}
	got := RankCandidates(context.Background(), pos, 0, rank)
	if got.Unranked || len(got.Candidates) != n {
		t.Fatalf("unranked=%v, %d candidates, want ranked and %d", got.Unranked, len(got.Candidates), n)
	}
	if c := got.Candidates[0]; c.Index != n-1 || c.Rank != 1 || c.Analysis == nil || c.Notation != plays[n-1].Notation {
		t.Fatalf("first = %+v, want play %d ranked 1", c, n-1)
	}
	if c := got.Candidates[1]; c.Index != n-2 || c.Rank != 2 {
		t.Fatalf("second = %+v, want play %d ranked 2", c, n-2)
	}
	for i, c := range got.Candidates[2:] {
		if c.Index != i || c.Rank != 0 || c.Analysis != nil {
			t.Fatalf("leftover %d = %+v, want play %d unranked in generator order", i, c, i)
		}
	}
	// The board each play leaves travels with it, ranked or not: the panel knows a written
	// Action by it whatever notation it was written in.
	for _, c := range got.Candidates {
		if c.After != plays[c.Index].Result.Board {
			t.Fatalf("play %d leaves another board than its own", c.Index)
		}
	}
}

func TestRankCandidatesUnrankedOnEngineFailure(t *testing.T) {
	pos := rollPosition(t, 6, 5)
	n := len(domain.LegalMoves(&pos))
	for name, rank := range map[string]Ranker{
		"error": func(context.Context, domain.Position, int) ([]domain.CheckerMove, error) {
			return nil, errors.New("beyond the MET")
		},
		"none": func(context.Context, domain.Position, int) ([]domain.CheckerMove, error) { return nil, nil },
		"nil":  nil,
	} {
		got := RankCandidates(context.Background(), pos, 0, rank)
		if !got.Unranked || len(got.Candidates) != n {
			t.Fatalf("%s: unranked=%v, %d candidates, want unranked and %d", name, got.Unranked, len(got.Candidates), n)
		}
		for i, c := range got.Candidates {
			if c.Index != i || c.Rank != 0 {
				t.Fatalf("%s: candidate %d = %+v, want generator order, unranked", name, i, c)
			}
		}
	}
}

func TestRankCandidatesPassesPlyToTheRanker(t *testing.T) {
	pos := rollPosition(t, 4, 2)
	got := -1
	rank := func(_ context.Context, _ domain.Position, ply int) ([]domain.CheckerMove, error) {
		got = ply
		return nil, nil
	}
	RankCandidates(context.Background(), pos, 2, rank)
	if got != 2 {
		t.Fatalf("ranker asked for ply %d, want 2", got)
	}
}

// TestRankPlaysRanksTheLegalPlays holds the ranking to the legal move generator
// over random games: every play once, none besides, all with an evaluation. A play
// missing would be offered without a rank, and the one played may be it.
func TestRankPlaysRanksTheLegalPlays(t *testing.T) {
	t.Parallel()
	stakes := []struct {
		score [2]int
		cube  domain.Cube
	}{
		{[2]int{7, 7}, domain.Cube{Owner: domain.None}},
		{[2]int{1, 4}, domain.Cube{Owner: domain.None}}, // Crawford
		{[2]int{5, 0}, domain.Cube{Owner: domain.White, Value: 1}},
		{[2]int{-1, -1}, domain.Cube{Owner: domain.Black, Value: 2}},
	}
	for _, c := range []struct{ ply, games int }{{0, 8}, {1, 1}} {
		games := c.games
		if testing.Short() {
			games = max(1, games/4)
		}
		settings, err := CandidateSettings(c.ply)
		if err != nil {
			t.Fatal(err)
		}
		ev, err := settings.NewEvaluator(analyst.Budget{Cores: cores.New(1)})
		if err != nil {
			t.Fatal(err)
		}
		rng := rand.New(rand.NewPCG(11, uint64(c.ply)))
		rolls, all, most := 0, 0, 0
		for g := range games {
			pos := domain.InitializePosition()
			pos.DecisionType, pos.PlayerOnRoll = domain.CheckerAction, g%2
			pos.Score, pos.Cube = stakes[g%len(stakes)].score, stakes[g%len(stakes)].cube
			for !gameOver(&pos.Board) {
				pos.Dice = [2]int{1 + rng.IntN(6), 1 + rng.IntN(6)}
				legal := domain.LegalMoves(&pos)
				if len(legal) > 0 {
					rolls, all, most = rolls+1, all+len(legal), max(most, len(legal))
					ranksEveryPlay(t, ev, pos, settings, len(legal))
					pos.Board = legal[rng.IntN(len(legal))].Result.Board
				}
				pos.PlayerOnRoll = 1 - pos.PlayerOnRoll
			}
		}
		t.Logf("%d-ply: %d rolls, %d plays, %d at most for one roll", c.ply, rolls, all, most)
	}
}

func ranksEveryPlay(t *testing.T, ev analyst.Evaluator, pos domain.Position, s analyst.Settings, legal int) {
	t.Helper()
	moves, err := RankPlays(context.Background(), ev, pos, nil, s)
	if err != nil {
		t.Fatalf("%s: %v", domain.EncodeXGID(&pos), err)
	}
	got := RankCandidates(context.Background(), pos, 0, func(context.Context, domain.Position, int) ([]domain.CheckerMove, error) { return moves, nil })
	if len(moves) != legal || len(got.Candidates) != legal {
		t.Fatalf("%s: %d plays ranked, %d offered, %d legal", domain.EncodeXGID(&pos), len(moves), len(got.Candidates), legal)
	}
	seen := make([]bool, legal)
	for i, c := range got.Candidates {
		if c.Rank != i+1 || c.Analysis == nil || seen[c.Index] {
			t.Fatalf("%s: candidate %d is %+v", domain.EncodeXGID(&pos), i, c)
		}
		seen[c.Index] = true
	}
}

func gameOver(b *domain.Board) bool {
	var left [2]int
	for _, p := range b.Points {
		if p.Checkers > 0 {
			left[p.Color] += p.Checkers
		}
	}
	return left[0] == 0 || left[1] == 0
}

// The typing aid never fills an exact bear-off table, which takes seconds at each
// new score: beyond 0 ply its plays are searched, where another ranking reads one.
func TestCandidateSettingsFillNoTable(t *testing.T) {
	pos, err := domain.DecodeXGID("XGID=-BBAA---------------aabb--:0:0:1:21:2:3:0:7:10")
	if err != nil {
		t.Fatal(err)
	}
	for ply := 1; ply <= MaxCandidatePly; ply++ {
		s, err := CandidateSettings(ply)
		if err != nil {
			t.Fatal(err)
		}
		ev, err := s.NewEvaluator(analyst.Budget{Cores: cores.New(1)})
		if err != nil {
			t.Fatal(err)
		}
		best := func(s analyst.Settings) float64 {
			t.Helper()
			moves, err := RankPlays(t.Context(), ev, pos, nil, s)
			if err != nil {
				t.Fatal(err)
			}
			return moves[0].Equity
		}
		exact := s
		exact.Searched = false
		if got := best(s); got == best(exact) {
			t.Errorf("%d-ply: %v is the exact table's", ply, got)
		}
	}
}
