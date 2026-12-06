package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// ── settings ─────────────────────────────────────────────────────────────────

// runAnkiSettings shows or changes the spaced-repetition settings (ADR-0123):
// the library defaults, or with --deck one deck's settings. A value given for
// a deck becomes its own; --inherit hands settings back to the library.
func (cli *CLI) runAnkiSettings(args []string) error {
	fs, dbPath := cli.ankiFlagSet("settings",
		"Show or change the library's spaced-repetition defaults, or with --deck the settings\n"+
			"one deck owns. A value set on a deck overrides the default; --inherit gives it back.",
		"blunderdb anki settings --db database.db",
		"blunderdb anki settings --db database.db --new-per-day 30 --day-start 5",
		"blunderdb anki settings --db database.db --deck 2 --session-limit 20",
		"blunderdb anki settings --db database.db --deck 2 --inherit newPerDay,sessionLimit")
	deckID := fs.Int64("deck", 0, "Deck ID (default: the library defaults)")
	format := fs.String("format", "text", "Output format: text or json")
	newPerDay := fs.String("new-per-day", "", "New cards introduced per day, or 'none' for no cap")
	sessionLimit := fs.String("session-limit", "", "Cards served per session, or 'none' for no limit")
	dayStart := fs.String("day-start", "", "Local hour (0-23) at which a day begins")
	retention := fs.String("retention", "", "Target retention (0.70-0.99)")
	maxInterval := fs.String("max-interval", "", "Maximum interval in days")
	fuzz := fs.String("fuzz", "", "Interval fuzz: true or false")
	inherit := fs.String("inherit", "", "With --deck: comma-separated settings to hand back to the library ("+
		strings.Join(domain.AnkiSettingNames, ", ")+")")
	if err := cli.collectionOpen(fs, dbPath, args); err != nil {
		return err
	}

	defaults, err := cli.db.GetAnkiDefaults()
	if err != nil {
		return fmt.Errorf("failed to read the defaults: %w", err)
	}
	var deck *AnkiDeck
	current := domain.AnkiDeckSettings{AnkiSettings: defaults}
	if *deckID != 0 {
		if deck, err = cli.ankiDeck(*deckID); err != nil {
			return err
		}
		current = deck.Settings()
	} else if *inherit != "" {
		return fmt.Errorf("--inherit needs --deck")
	}

	changed, err := applyAnkiFlags(&current, map[string]string{
		domain.AnkiSettingNewPerDay: *newPerDay, domain.AnkiSettingSessionLimit: *sessionLimit,
		domain.AnkiSettingDayStartHour: *dayStart, domain.AnkiSettingRequestRetention: *retention,
		domain.AnkiSettingMaximumInterval: *maxInterval, domain.AnkiSettingEnableFuzz: *fuzz,
	})
	if err != nil {
		return err
	}
	for _, name := range strings.Split(*inherit, ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if !slices.Contains(domain.AnkiSettingNames, name) {
			return fmt.Errorf("unknown setting %q (one of %s)", name, strings.Join(domain.AnkiSettingNames, ", "))
		}
		current.Own = slices.DeleteFunc(current.Own, func(n string) bool { return n == name })
		changed = true
	}
	if changed {
		if deck != nil {
			err = cli.db.UpdateAnkiDeckParams(deck.ID, current)
		} else {
			err = cli.db.SaveAnkiDefaults(current.AnkiSettings)
		}
		if err != nil {
			return fmt.Errorf("failed to save the settings: %w", err)
		}
		if deck != nil {
			if deck, err = cli.ankiDeck(deck.ID); err != nil {
				return err
			}
			current = deck.Settings()
		}
	}

	if strings.ToLower(*format) == "json" {
		if deck != nil {
			return cli.printJSON(current)
		}
		return cli.printJSON(current.AnkiSettings)
	}
	w := tabwriter.NewWriter(cli.stdout(), 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "Setting\tValue\tFrom")
	for _, name := range domain.AnkiSettingNames {
		from := "library"
		if current.Owns(name) {
			from = "deck"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", name, ankiSettingText(current.AnkiSettings, name), from)
	}
	return w.Flush()
}

// applyAnkiFlags writes every non-empty flag value onto s; on a deck, a value
// set becomes its own.
func applyAnkiFlags(s *domain.AnkiDeckSettings, values map[string]string) (bool, error) {
	changed := false
	for _, name := range domain.AnkiSettingNames {
		v := strings.TrimSpace(values[name])
		if v == "" {
			continue
		}
		if err := setAnkiSetting(&s.AnkiSettings, name, v); err != nil {
			return false, err
		}
		if !s.Owns(name) {
			s.Own = append(s.Own, name)
		}
		changed = true
	}
	return changed, nil
}

func setAnkiSetting(s *domain.AnkiSettings, name, v string) error {
	limit := func() (*int, error) {
		if strings.EqualFold(v, "none") {
			return nil, nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%s: %q is neither a count nor 'none'", name, v)
		}
		return &n, nil
	}
	var err error
	switch name {
	case domain.AnkiSettingNewPerDay:
		s.NewPerDay, err = limit()
	case domain.AnkiSettingSessionLimit:
		s.SessionLimit, err = limit()
	case domain.AnkiSettingDayStartHour:
		s.DayStartHour, err = strconv.Atoi(v)
	case domain.AnkiSettingRequestRetention:
		s.RequestRetention, err = strconv.ParseFloat(v, 64)
	case domain.AnkiSettingMaximumInterval:
		s.MaximumInterval, err = strconv.ParseFloat(v, 64)
	case domain.AnkiSettingEnableFuzz:
		s.EnableFuzz, err = strconv.ParseBool(v)
	}
	if err != nil {
		return fmt.Errorf("%s: %q: %w", name, v, err)
	}
	return nil
}

func ankiSettingText(s domain.AnkiSettings, name string) string {
	limit := func(p *int) string {
		if p == nil {
			return "none"
		}
		return strconv.Itoa(*p)
	}
	switch name {
	case domain.AnkiSettingNewPerDay:
		return limit(s.NewPerDay)
	case domain.AnkiSettingSessionLimit:
		return limit(s.SessionLimit)
	case domain.AnkiSettingDayStartHour:
		return fmt.Sprintf("%d:00", s.DayStartHour)
	case domain.AnkiSettingRequestRetention:
		return strconv.FormatFloat(s.RequestRetention, 'f', 2, 64)
	case domain.AnkiSettingMaximumInterval:
		return strconv.FormatFloat(s.MaximumInterval, 'f', 0, 64)
	case domain.AnkiSettingEnableFuzz:
		return strconv.FormatBool(s.EnableFuzz)
	}
	return ""
}
