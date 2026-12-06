package storage

import (
	"strconv"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// The rows of the library's spaced-repetition defaults (ADR-0123), beside the
// thresholds of LibrarySettings in the same key/value table. They stay outside
// issuance.CarriedMetadataKeys: the recipient of an export schedules with
// their own defaults.
const (
	AnkiDefaultNewPerDayKey        = "anki.new_per_day"
	AnkiDefaultSessionLimitKey     = "anki.session_limit"
	AnkiDefaultDayStartHourKey     = "anki.day_start_hour"
	AnkiDefaultRequestRetentionKey = "anki.request_retention"
	AnkiDefaultMaximumIntervalKey  = "anki.maximum_interval"
	AnkiDefaultEnableFuzzKey       = "anki.enable_fuzz"

	// ankiNoLimit is how a nil cap is written: a missing row is the default
	// (50 new cards a day), which is not "no cap".
	ankiNoLimit = "none"
)

// AnkiDefaultKeys lists the rows ParseAnkiDefaults reads.
var AnkiDefaultKeys = []string{
	AnkiDefaultNewPerDayKey, AnkiDefaultSessionLimitKey, AnkiDefaultDayStartHourKey,
	AnkiDefaultRequestRetentionKey, AnkiDefaultMaximumIntervalKey, AnkiDefaultEnableFuzzKey,
}

// ParseAnkiDefaults reads the defaults out of the key/value rows. A missing or
// unreadable value falls back to domain.DefaultAnkiSettings key by key, and a
// set that fails Validate as a whole falls back entirely: a hand-edited row
// never stops a deck from being scheduled.
func ParseAnkiDefaults(kv map[string]string) domain.AnkiSettings {
	out := domain.DefaultAnkiSettings()
	readCap := func(key string, dflt *int) *int {
		v, ok := kv[key]
		if !ok {
			return dflt
		}
		if v == ankiNoLimit {
			return nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return dflt
		}
		return &n
	}
	readFloat := func(key string, dflt float64) float64 {
		if f, err := strconv.ParseFloat(kv[key], 64); err == nil {
			return f
		}
		return dflt
	}
	out.NewPerDay = readCap(AnkiDefaultNewPerDayKey, out.NewPerDay)
	out.SessionLimit = readCap(AnkiDefaultSessionLimitKey, out.SessionLimit)
	if n, err := strconv.Atoi(kv[AnkiDefaultDayStartHourKey]); err == nil {
		out.DayStartHour = n
	}
	out.RequestRetention = readFloat(AnkiDefaultRequestRetentionKey, out.RequestRetention)
	out.MaximumInterval = readFloat(AnkiDefaultMaximumIntervalKey, out.MaximumInterval)
	if b, err := strconv.ParseBool(kv[AnkiDefaultEnableFuzzKey]); err == nil {
		out.EnableFuzz = b
	}
	if out.Validate() != nil {
		return domain.DefaultAnkiSettings()
	}
	return out
}

// AnkiDefaultsRows renders the defaults as the key/value rows a backend writes.
func AnkiDefaultsRows(s domain.AnkiSettings) map[string]string {
	writeCap := func(p *int) string {
		if p == nil {
			return ankiNoLimit
		}
		return strconv.Itoa(*p)
	}
	return map[string]string{
		AnkiDefaultNewPerDayKey:        writeCap(s.NewPerDay),
		AnkiDefaultSessionLimitKey:     writeCap(s.SessionLimit),
		AnkiDefaultDayStartHourKey:     strconv.Itoa(s.DayStartHour),
		AnkiDefaultRequestRetentionKey: strconv.FormatFloat(s.RequestRetention, 'g', -1, 64),
		AnkiDefaultMaximumIntervalKey:  strconv.FormatFloat(s.MaximumInterval, 'g', -1, 64),
		AnkiDefaultEnableFuzzKey:       strconv.FormatBool(s.EnableFuzz),
	}
}
