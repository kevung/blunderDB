package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// AnkiSettings are the six scheduling settings that have a library default
// and a per-deck override (ADR-0123): the library holds one AnkiSettings, a
// deck holds its own values for the settings it names in AnkiDeckSettings.Own.
type AnkiSettings struct {
	// NewPerDay caps the new cards a deck introduces per day. Nil is no cap;
	// zero introduces none — the two are distinct, as for SessionLimit.
	NewPerDay *int `json:"newPerDay"`
	// SessionLimit caps how many cards one sitting serves (ADR-0026 rule 3).
	SessionLimit *int `json:"sessionLimit"`
	// DayStartHour is the local hour (0-23) at which a new day begins.
	DayStartHour     int     `json:"dayStartHour"`
	RequestRetention float64 `json:"requestRetention"`
	MaximumInterval  float64 `json:"maximumInterval"`
	EnableFuzz       bool    `json:"enableFuzz"`
}

// The names a deck lists in AnkiDeckSettings.Own; they are the JSON keys of
// AnkiSettings, and what anki_deck.own_settings stores, comma-separated.
const (
	AnkiSettingNewPerDay        = "newPerDay"
	AnkiSettingSessionLimit     = "sessionLimit"
	AnkiSettingDayStartHour     = "dayStartHour"
	AnkiSettingRequestRetention = "requestRetention"
	AnkiSettingMaximumInterval  = "maximumInterval"
	AnkiSettingEnableFuzz       = "enableFuzz"
)

// AnkiSettingNames lists every overridable setting, in display order.
var AnkiSettingNames = []string{
	AnkiSettingNewPerDay, AnkiSettingSessionLimit, AnkiSettingDayStartHour,
	AnkiSettingRequestRetention, AnkiSettingMaximumInterval, AnkiSettingEnableFuzz,
}

// Library defaults a library that never set them reads as.
const (
	AnkiDefaultNewPerDay        = 50
	AnkiDefaultDayStartHour     = 4
	AnkiDefaultRequestRetention = 0.9
)

// DefaultAnkiSettings is what a library that never configured spaced
// repetition schedules with.
func DefaultAnkiSettings() AnkiSettings {
	n := AnkiDefaultNewPerDay
	return AnkiSettings{
		NewPerDay:        &n,
		DayStartHour:     AnkiDefaultDayStartHour,
		RequestRetention: AnkiDefaultRequestRetention,
		MaximumInterval:  AnkiDefaultMaximumInterval,
		EnableFuzz:       true,
	}
}

// Validate reports why a set of settings cannot be stored, or nil.
func (s AnkiSettings) Validate() error {
	if s.NewPerDay != nil && *s.NewPerDay < 0 {
		return fmt.Errorf("new cards per day %d is negative", *s.NewPerDay)
	}
	if s.SessionLimit != nil && *s.SessionLimit < 0 {
		return fmt.Errorf("session limit %d is negative", *s.SessionLimit)
	}
	if s.DayStartHour < 0 || s.DayStartHour > 23 {
		return fmt.Errorf("day start hour %d outside [0, 23]", s.DayStartHour)
	}
	if s.RequestRetention <= 0 || s.RequestRetention >= 1 {
		return fmt.Errorf("retention %g outside ]0, 1[", s.RequestRetention)
	}
	if s.MaximumInterval < 1 {
		return fmt.Errorf("maximum interval %g below one day", s.MaximumInterval)
	}
	return nil
}

// AnkiDeckSettings is what a deck stores: values for every setting, and the
// names of those that are its own. A setting it does not own follows the
// library default (Resolve).
type AnkiDeckSettings struct {
	AnkiSettings
	Own []string `json:"own"`
}

// Owns reports whether the deck overrides the named setting.
func (d AnkiDeckSettings) Owns(name string) bool { return slices.Contains(d.Own, name) }

// Resolve returns the settings in force: the deck's value for a setting it
// owns, the library default for the others.
func (d AnkiDeckSettings) Resolve(def AnkiSettings) AnkiSettings {
	out := def
	if d.Owns(AnkiSettingNewPerDay) {
		out.NewPerDay = d.NewPerDay
	}
	if d.Owns(AnkiSettingSessionLimit) {
		out.SessionLimit = d.SessionLimit
	}
	if d.Owns(AnkiSettingDayStartHour) {
		out.DayStartHour = d.DayStartHour
	}
	if d.Owns(AnkiSettingRequestRetention) {
		out.RequestRetention = d.RequestRetention
	}
	if d.Owns(AnkiSettingMaximumInterval) {
		out.MaximumInterval = d.MaximumInterval
	}
	if d.Owns(AnkiSettingEnableFuzz) {
		out.EnableFuzz = d.EnableFuzz
	}
	return out
}

// FormatAnkiOwn renders the owned names as anki_deck.own_settings stores
// them: known names only, in AnkiSettingNames order, comma-separated.
func FormatAnkiOwn(own []string) string {
	out := make([]string, 0, len(own))
	for _, name := range AnkiSettingNames {
		if slices.Contains(own, name) {
			out = append(out, name)
		}
	}
	return strings.Join(out, ",")
}

// ParseAnkiOwn reads anki_deck.own_settings. Unknown names are dropped, so a
// column written by a newer binary still opens.
func ParseAnkiOwn(s string) []string {
	out := []string{}
	for _, name := range strings.Split(s, ",") {
		name = strings.TrimSpace(name)
		if slices.Contains(AnkiSettingNames, name) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// AnkiDayStart is the instant the current review day began at now: hour
// o'clock in now's location, today or — before that hour — yesterday.
func AnkiDayStart(now time.Time, hour int) time.Time {
	start := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	if now.Before(start) {
		start = start.AddDate(0, 0, -1)
	}
	return start
}

// AnkiNewQuota is how many new cards may still be introduced today: the cap
// minus those introduced since the day began, never below zero, or -1 when
// there is no cap.
func AnkiNewQuota(newPerDay *int, introducedToday int) int {
	if newPerDay == nil {
		return -1
	}
	return max(0, *newPerDay-introducedToday)
}

// Settings returns the deck's settings as stored for a copy: its values and
// the names it owns.
func (d AnkiDeck) Settings() AnkiDeckSettings {
	return AnkiDeckSettings{
		AnkiSettings: AnkiSettings{
			NewPerDay: d.NewPerDay, SessionLimit: d.SessionLimit, DayStartHour: d.DayStartHour,
			RequestRetention: d.RequestRetention, MaximumInterval: d.MaximumInterval, EnableFuzz: d.EnableFuzz,
		},
		Own: slices.Clone(d.Own),
	}
}

// ApplySettings writes resolved settings onto the deck.
func (d *AnkiDeck) ApplySettings(s AnkiSettings) {
	d.NewPerDay, d.SessionLimit, d.DayStartHour = s.NewPerDay, s.SessionLimit, s.DayStartHour
	d.RequestRetention, d.MaximumInterval, d.EnableFuzz = s.RequestRetention, s.MaximumInterval, s.EnableFuzz
}
