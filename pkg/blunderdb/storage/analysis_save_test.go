package storage

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

type playedStores struct {
	Stores
	mu   sync.Mutex
	most int
}

func (s *playedStores) Matches() MatchStore     { return playedMatches{s: s} }
func (s *playedStores) Analyses() AnalysisStore { return playedAnalyses{s: s} }

type playedMatches struct {
	MatchStore
	s *playedStores
}

type playedAnalyses struct {
	AnalysisStore
	s *playedStores
}

func (s *playedStores) read(ids []int64) error {
	if s.mu.TryLock() {
		s.mu.Unlock()
		return fmt.Errorf("read without the lock")
	}
	s.most = max(s.most, len(ids))
	return nil
}

func (m playedMatches) MovesByPositions(_ context.Context, _ string, ids []int64) (map[int64][]*domain.Move, error) {
	out := map[int64][]*domain.Move{}
	for _, id := range ids {
		out[id] = []*domain.Move{{CheckerMove: "8/5 6/5"}}
	}
	return out, m.s.read(ids)
}

func (a playedAnalyses) LoadMany(_ context.Context, _ string, ids []int64) (map[int64]*domain.PositionAnalysis, error) {
	out := map[int64]*domain.PositionAnalysis{}
	for _, id := range ids {
		out[id] = &domain.PositionAnalysis{PlayedMoves: []string{"8/5 6/5", "24/20"}}
	}
	return out, a.s.read(ids)
}

func TestPlayedCheckerMovesReadsBySlices(t *testing.T) {
	ids := make([]int64, 2*playedMovesSlice+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	s := &playedStores{}
	played, err := PlayedCheckerMoves(context.Background(), s, "", ids, &s.mu)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if got := played[id]; len(got) != 2 {
			t.Fatalf("position %d: %v", id, got)
		}
	}
	if s.most != playedMovesSlice {
		t.Errorf("read %d positions at once", s.most)
	}
	if !s.mu.TryLock() {
		t.Error("the lock is still held")
	}
}
