package database

import (
	"context"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// A roll that enters no checker from the bar has nothing to analyse: no count
// shows it as lacking an analysis and no batch meets it, whatever the reach.
func TestNothingToPlay_IsNotWithoutAnalysis(t *testing.T) {
	d := NewDatabase()
	if err := d.SetupDatabase(":memory:"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	dance := domain.Position{PlayerOnRoll: domain.Black, DecisionType: domain.CheckerAction, Dice: [2]int{6, 6}, Score: [2]int{-1, -1}}
	for i := range dance.Board.Points {
		dance.Board.Points[i].Color = domain.None
	}
	dance.Board.Points[domain.BlackBar] = domain.Point{Checkers: 1, Color: domain.Black}
	dance.Board.Points[6] = domain.Point{Checkers: 14, Color: domain.Black}
	dance.Board.Points[19] = domain.Point{Checkers: 15, Color: domain.White}
	enters := dance
	enters.Dice = [2]int{6, 5}
	idle, err := d.SavePosition(&dance)
	if err != nil {
		t.Fatal(err)
	}
	lacking, err := d.SavePosition(&enters)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := d.CountPositionsWithoutAnalysis(); err != nil || n != 1 {
		t.Errorf("%d positions without analysis (%v), want 1", n, err)
	}
	ids, err := batch.Unanalysed(context.Background(), d.store, "")
	if err != nil || len(ids) != 1 || ids[0] != lacking {
		t.Errorf("a batch would take %v (%v), want %d without %d", ids, err, lacking, idle)
	}
}
