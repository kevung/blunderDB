package ingest

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/searchquery"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// MergeFilters adds the source's saved filters the destination lacks, with
// their edit and exclusion positions. A filter is known by its name: one the
// destination already holds under that name keeps its own command, as a
// collection keeps its own members' order. A filter whose command names rows
// by their id (searchquery.NamesRows) stays in the source: those ids are the
// source's, and would select other rows here. It reports how many it added
// and how many it left for that reason.
func MergeFilters(ctx context.Context, tx storage.Stores, scope string, source storage.Stores) (added, left int, err error) {
	held := map[string]bool{}
	for f, err := range tx.Filters().List(ctx, scope) {
		if err != nil {
			return 0, 0, fmt.Errorf("ingest: read the destination's filters: %w", err)
		}
		held[f.Name] = true
	}
	var src []*storage.Filter
	for f, err := range source.Filters().List(ctx, scope) {
		if err != nil {
			return 0, 0, fmt.Errorf("ingest: read the source's filters: %w", err)
		}
		src = append(src, f)
	}
	for _, f := range src {
		if held[f.Name] {
			continue
		}
		if searchquery.NamesRows(f.Command) {
			left++
			continue
		}
		held[f.Name] = true
		if _, err := tx.Filters().Save(ctx, scope, f.Name, f.Command); err != nil {
			return added, left, fmt.Errorf("ingest: save filter %q: %w", f.Name, err)
		}
		added++
		edit, err := source.Filters().LoadEditPosition(ctx, scope, f.Name)
		if err != nil {
			return added, left, err
		}
		if edit != "" {
			if err := tx.Filters().SaveEditPosition(ctx, scope, f.Name, edit); err != nil {
				return added, left, err
			}
		}
		exclude, err := source.Filters().LoadExcludePosition(ctx, scope, f.Name)
		if err != nil {
			return added, left, err
		}
		if exclude != "" {
			if err := tx.Filters().SaveExcludePosition(ctx, scope, f.Name, exclude); err != nil {
				return added, left, err
			}
		}
	}
	return added, left, nil
}
