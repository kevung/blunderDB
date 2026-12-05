package database

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// jsonShape lists every JSON path a type can carry, with the kind found
// there, descending into structs, slices, arrays, maps and pointers.
func jsonShape(t reflect.Type, prefix string, out map[string]reflect.Kind, seen map[reflect.Type]bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		jsonShape(t.Elem(), prefix+"[]", out, seen)
		return
	case reflect.Struct:
	default:
		out[prefix] = t.Kind()
		return
	}
	if t.PkgPath() == "time" || seen[t] {
		out[prefix] = t.Kind()
		return
	}
	seen[t] = true
	defer delete(seen, t)
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		if f.Anonymous && f.Tag.Get("json") == "" {
			jsonShape(f.Type, prefix, out, seen)
			continue
		}
		jsonShape(f.Type, prefix+"."+name, out, seen)
	}
}

// TestStatsDTOsShareTheirJSONShape: the database and storage stats types are
// bridged by a JSON round-trip (stats_convert.go), which drops in silence a
// field one side has and the other lacks. Both sides must carry the same
// JSON paths with the same kinds.
func TestStatsDTOsShareTheirJSONShape(t *testing.T) {
	t.Parallel()
	pairs := []struct {
		name     string
		db, stor any
	}{
		{"StatsFilter", StatsFilter{}, storage.StatsFilter{}},
		{"SelectionSpec", SelectionSpec{}, storage.SelectionSpec{}},
		{"StatsResult", StatsResult{}, storage.StatsResult{}},
		{"StatsDateRange", StatsDateRange{}, storage.StatsDateRange{}},
		{"MatchDetailStats", MatchDetailStats{}, storage.MatchDetailStats{}},
		{"PlayerFrequency", PlayerFrequency{}, storage.PlayerFrequency{}},
	}
	for _, p := range pairs {
		a, b := map[string]reflect.Kind{}, map[string]reflect.Kind{}
		jsonShape(reflect.TypeOf(p.db), "", a, map[reflect.Type]bool{})
		jsonShape(reflect.TypeOf(p.stor), "", b, map[reflect.Type]bool{})
		for _, k := range slices.Sorted(maps.Keys(a)) {
			if bk, ok := b[k]; !ok {
				t.Errorf("%s: %s is in database only", p.name, k)
			} else if bk != a[k] {
				t.Errorf("%s: %s is %s in database, %s in storage", p.name, k, a[k], bk)
			}
		}
		for k := range b {
			if _, ok := a[k]; !ok {
				t.Errorf("%s: %s is in storage only", p.name, k)
			}
		}
	}
}
