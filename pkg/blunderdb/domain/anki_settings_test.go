package domain

import (
	"slices"
	"testing"
	"time"
	_ "time/tzdata"
)

// The review day turns at its hour, not at midnight: a review just before
// that hour still belongs to the day before, and a change of clock does not
// move the hour the day starts at.
func TestAnkiDayStart(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	at := func(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, paris) }
	for _, c := range []struct {
		name string
		now  time.Time
		hour int
		want time.Time
	}{
		{"at the hour the day turns", at(2026, 12, 6, 4, 0), 4, at(2026, 12, 6, 4, 0)},
		{"after the hour", at(2026, 12, 6, 23, 59), 4, at(2026, 12, 6, 4, 0)},
		{"a review before the hour is the eve's", at(2026, 12, 6, 3, 59), 4, at(2026, 12, 5, 4, 0)},
		{"just past midnight is still the eve", at(2026, 12, 6, 0, 30), 4, at(2026, 12, 5, 4, 0)},
		{"midnight as the hour", at(2026, 12, 6, 0, 0), 0, at(2026, 12, 6, 0, 0)},
		// Clocks go forward at 2 h on 29 March 2026: the eve is 23 hours back.
		{"the night clocks go forward", at(2026, 3, 29, 3, 30), 4, at(2026, 3, 28, 4, 0)},
		// Clocks go back at 3 h on 25 October 2026: the eve is 25 hours back.
		{"the night clocks go back", at(2026, 10, 25, 3, 30), 4, at(2026, 10, 24, 4, 0)},
	} {
		got := AnkiDayStart(c.now, c.hour)
		if !got.Equal(c.want) || got.Hour() != c.want.Hour() {
			t.Errorf("%s: AnkiDayStart(%v, %d) = %v, want %v", c.name, c.now, c.hour, got, c.want)
		}
	}
}

// No cap is -1, distinct from a cap of zero, which introduces nothing; the
// quota never goes below zero when more were introduced than the cap allows
// (a cap lowered during the day).
func TestAnkiNewQuota(t *testing.T) {
	n := func(v int) *int { return &v }
	for _, c := range []struct {
		name       string
		cap        *int
		introduced int
		want       int
	}{
		{"no cap", nil, 120, -1},
		{"zero cap", n(0), 0, 0},
		{"fresh day", n(50), 0, 50},
		{"partly used", n(50), 20, 30},
		{"used up", n(50), 50, 0},
		{"cap lowered below what was introduced", n(10), 30, 0},
	} {
		if got := AnkiNewQuota(c.cap, c.introduced); got != c.want {
			t.Errorf("%s: AnkiNewQuota = %d, want %d", c.name, got, c.want)
		}
	}
}

// own_settings as the migration writes it ends with a comma and names the
// settings in its own order: the reader keeps the known names, once each.
func TestParseAnkiOwnReadsTheMigratedColumn(t *testing.T) {
	got := ParseAnkiOwn("sessionLimit,requestRetention,maximumInterval,enableFuzz,")
	want := []string{AnkiSettingSessionLimit, AnkiSettingRequestRetention, AnkiSettingMaximumInterval, AnkiSettingEnableFuzz}
	if !slices.Equal(got, want) {
		t.Errorf("ParseAnkiOwn = %v, want %v", got, want)
	}
	if got := ParseAnkiOwn("enableFuzz,unknown,enableFuzz"); !slices.Equal(got, []string{AnkiSettingEnableFuzz}) {
		t.Errorf("unknown or repeated names: %v", got)
	}
	if got := ParseAnkiOwn(""); len(got) != 0 {
		t.Errorf("empty column owns %v", got)
	}
}
