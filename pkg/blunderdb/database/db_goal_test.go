package database

import "testing"

func TestGoal_SaveThenLoad(t *testing.T) {
	t.Parallel()
	d := NewDatabase()
	if err := d.SetupDatabase(":memory:"); err != nil {
		t.Fatal(err)
	}
	if g, err := d.LoadGoal(); err != nil || g != nil {
		t.Fatalf("fresh library: goal %v, err %v; want none", g, err)
	}
	saved, err := d.SaveGoal(4.5, 12)
	if err != nil {
		t.Fatalf("SaveGoal: %v", err)
	}
	got, err := d.LoadGoal()
	if err != nil || got == nil {
		t.Fatalf("LoadGoal = %v, %v", got, err)
	}
	if *got != *saved || got.Target != 4.5 || got.Weeks != 12 || got.SetAt == "" {
		t.Errorf("LoadGoal = %+v, saved %+v", got, saved)
	}
	meta, _ := d.LoadMetadata()
	if _, ok := meta[goalKeyTarget]; ok {
		t.Error("the goal leaked into the header metadata")
	}
	if err := d.ClearGoal(); err != nil {
		t.Fatalf("ClearGoal: %v", err)
	}
	if g, _ := d.LoadGoal(); g != nil {
		t.Errorf("goal after ClearGoal = %+v", g)
	}
	if _, err := d.SaveGoal(0, 12); err == nil {
		t.Error("SaveGoal accepted a zero target")
	}
}
