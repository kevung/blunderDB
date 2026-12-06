package storagetest

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testAnkiDefaultsResolve covers the library defaults and their per-deck
// override (ADR-0123 rules 4-5): a library that never set them reads the
// built-in defaults, a saved set reads back whole (nil caps included), an
// invalid one is refused, and a deck reports its own value for what it owns
// and the library's for the rest — changing the library changes the rest.
func testAnkiDefaultsResolve(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	got, err := s.Anki().AnkiDefaults(ctx, "")
	if err != nil {
		t.Fatalf("AnkiDefaults: %v", err)
	}
	if !reflect.DeepEqual(got, domain.DefaultAnkiSettings()) {
		t.Errorf("fresh defaults = %+v, want %+v", got, domain.DefaultAnkiSettings())
	}

	five := 5
	lib := domain.AnkiSettings{SessionLimit: &five, DayStartHour: 6, RequestRetention: 0.85, MaximumInterval: 200}
	if err := s.Anki().SaveAnkiDefaults(ctx, "", lib); err != nil {
		t.Fatalf("SaveAnkiDefaults: %v", err)
	}
	if got, _ = s.Anki().AnkiDefaults(ctx, ""); !reflect.DeepEqual(got, lib) {
		t.Errorf("saved defaults read back as %+v, want %+v", got, lib)
	}
	bad := lib
	bad.DayStartHour = 24
	if err := s.Anki().SaveAnkiDefaults(ctx, "", bad); !errors.Is(err, storage.ErrInvalid) {
		t.Errorf("a day starting at 24 h: got %v, want ErrInvalid", err)
	}

	id, _ := s.Anki().CreateDeck(ctx, "", "deck", "", domain.AnkiSourceSearch, 0, "")
	own := domain.AnkiDeckSettings{AnkiSettings: domain.DefaultAnkiSettings(), Own: []string{domain.AnkiSettingMaximumInterval}}
	own.MaximumInterval = 30
	if err := s.Anki().UpdateDeckParams(ctx, "", id, own); err != nil {
		t.Fatalf("UpdateDeckParams: %v", err)
	}
	deck := func() *domain.AnkiDeck {
		for d, err := range s.Anki().ListDecks(ctx, "") {
			if err != nil {
				t.Fatalf("ListDecks: %v", err)
			}
			if d.ID == id {
				return d
			}
		}
		t.Fatal("deck not listed")
		return nil
	}
	d := deck()
	if d.MaximumInterval != 30 || d.RequestRetention != 0.85 || d.EnableFuzz || d.NewPerDay != nil ||
		d.SessionLimit == nil || *d.SessionLimit != 5 || d.DayStartHour != 6 {
		t.Errorf("deck in force = %+v; want its own interval and the library's other settings", d)
	}
	if !reflect.DeepEqual(d.Own, []string{domain.AnkiSettingMaximumInterval}) {
		t.Errorf("deck owns %v, want [maximumInterval]", d.Own)
	}
	lib.RequestRetention = 0.95
	if err := s.Anki().SaveAnkiDefaults(ctx, "", lib); err != nil {
		t.Fatal(err)
	}
	if d = deck(); d.RequestRetention != 0.95 || d.MaximumInterval != 30 {
		t.Errorf("after the library changed: retention %g interval %g, want 0.95 and 30", d.RequestRetention, d.MaximumInterval)
	}
}

// testAnkiNewPerDay covers the daily cap on new cards (ADR-0123 rule 1): the
// queue serves no new card past the quota, the counters say how many remain
// today, and undoing a first grade gives its card back.
func testAnkiNewPerDay(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	id, _ := s.Anki().CreateDeck(ctx, "", "deck", "", domain.AnkiSourceSearch, 0, "")
	pos := []int64{saveDecisionPos(t, s, domain.CheckerAction), saveDecisionPos(t, s, domain.CubeAction)}
	if err := s.Anki().SyncWithPositions(ctx, "", id, pos); err != nil {
		t.Fatalf("SyncWithPositions: %v", err)
	}
	one := 1
	settings := domain.AnkiDeckSettings{AnkiSettings: domain.DefaultAnkiSettings(), Own: []string{domain.AnkiSettingNewPerDay}}
	settings.NewPerDay = &one
	if err := s.Anki().UpdateDeckParams(ctx, "", id, settings); err != nil {
		t.Fatalf("UpdateDeckParams: %v", err)
	}
	newToday := func(want int) {
		t.Helper()
		st, err := s.Anki().DeckStats(ctx, "", id)
		if err != nil {
			t.Fatalf("DeckStats: %v", err)
		}
		if st.NewToday != want {
			t.Errorf("NewToday = %d (of %d new), want %d", st.NewToday, st.NewCount, want)
		}
		for d, err := range s.Anki().ListDecks(ctx, "") {
			if err == nil && d.ID == id && (d.NewToday != st.NewToday || d.NewAvailable != st.NewCount ||
				d.LearningCount != st.LearningCount || d.ReviewCount != st.ReviewCount) {
				t.Errorf("deck list counters %+v disagree with DeckStats %+v", d, st)
			}
		}
	}
	newToday(1)
	next, err := s.Anki().NextCard(ctx, "", id)
	if err != nil {
		t.Fatalf("NextCard: %v", err)
	}
	if _, err := s.Anki().ReviewCard(ctx, "", next.Card.ID, 3); err != nil {
		t.Fatalf("ReviewCard: %v", err)
	}
	newToday(0)
	if c, err := s.Anki().NextCard(ctx, "", id); err == nil && c.Card.State == 0 {
		t.Errorf("the queue served a new card past the day's quota")
	}
	if _, err := s.Anki().UndoReview(ctx, "", next.Card.ID); err != nil {
		t.Fatalf("UndoReview: %v", err)
	}
	newToday(1)
}
