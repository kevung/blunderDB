package database

import "testing"

func TestLoadCommentsOf(t *testing.T) {
	db := newTestDB(t)
	pos := Position{}
	pos.Dice = [2]int{6, 5}
	with, err := db.SavePosition(&pos)
	if err != nil {
		t.Fatal(err)
	}
	pos2 := Position{}
	pos2.Dice = [2]int{4, 3}
	without, err := db.SavePosition(&pos2)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveComment(with, "Livre — p. 3, Problem 4"); err != nil {
		t.Fatal(err)
	}
	got, err := db.LoadCommentsOf([]int64{with, without})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %v, want the one position with a comment", got)
	}
	if got[with] != "Livre — p. 3, Problem 4" {
		t.Errorf("comment of %d: %q", with, got[with])
	}
}
