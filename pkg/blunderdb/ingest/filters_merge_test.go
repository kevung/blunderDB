package ingest

import (
	"context"
	"testing"
)

// A transfer merges the source's saved filters only when its options take
// the filter library; then a filter whose command names rows by id stays in
// the source, counted, and a namesake held keeps its own command.
func TestTransfer_FiltersOnlyWhenAsked(t *testing.T) {
	ctx := context.Background()
	src := emptyLibrary(t)
	for name, command := range map[string]string{"Primes": "s p>4", "Mine": "s cube", "Liked": "like2"} {
		if _, err := src.Filters().Save(ctx, "", name, command); err != nil {
			t.Fatal(err)
		}
	}
	without := emptyLibrary(t)
	opts := WholeLibraryOptions()
	opts.IncludeFilterLibrary = false
	rep, err := Transfer(ctx, TransferEnd{S: src}, TransferEnd{S: without}, opts, nil)
	if err != nil {
		t.Fatalf("Transfer: %v", err)
	}
	if rep.Imported.Filters != 0 || rep.Imported.FiltersLeftInFile != 0 {
		t.Errorf("filters merged without being asked: %+v", rep.Imported)
	}
	for f, err := range without.Filters().List(ctx, "") {
		t.Errorf("filter %v arrived (%v)", f, err)
	}

	with := emptyLibrary(t)
	if _, err := with.Filters().Save(ctx, "", "Mine", "s race"); err != nil {
		t.Fatal(err)
	}
	opts.IncludeFilterLibrary = true
	if rep, err = Transfer(ctx, TransferEnd{S: src}, TransferEnd{S: with}, opts, nil); err != nil {
		t.Fatalf("Transfer: %v", err)
	}
	if rep.Imported.Filters != 1 || rep.Imported.FiltersLeftInFile != 1 {
		t.Errorf("filters %d added, %d left; want 1 and 1", rep.Imported.Filters, rep.Imported.FiltersLeftInFile)
	}
	got := map[string]string{}
	for f, err := range with.Filters().List(ctx, "") {
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name] = f.Command
	}
	if len(got) != 2 || got["Primes"] != "s p>4" || got["Mine"] != "s race" {
		t.Errorf("filters %v", got)
	}
}
