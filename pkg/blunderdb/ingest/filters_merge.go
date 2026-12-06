package ingest

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// MergeFilters adds the source's saved filters the destination lacks, with
// their edit and exclusion positions. A filter is known by its name: one the
// destination already holds under that name keeps its own command, as a
// collection keeps its own members' order. It reports how many it added.
func MergeFilters(ctx context.Context, tx storage.Stores, scope string, source storage.Stores) (int, error) {
	held := map[string]bool{}
	for f, err := range tx.Filters().List(ctx, scope) {
		if err != nil {
			return 0, fmt.Errorf("ingest: read the destination's filters: %w", err)
		}
		held[f.Name] = true
	}
	var src []*storage.Filter
	for f, err := range source.Filters().List(ctx, scope) {
		if err != nil {
			return 0, fmt.Errorf("ingest: read the source's filters: %w", err)
		}
		src = append(src, f)
	}
	added := 0
	for _, f := range src {
		if held[f.Name] {
			continue
		}
		held[f.Name] = true
		if _, err := tx.Filters().Save(ctx, scope, f.Name, f.Command); err != nil {
			return added, fmt.Errorf("ingest: save filter %q: %w", f.Name, err)
		}
		added++
		edit, err := source.Filters().LoadEditPosition(ctx, scope, f.Name)
		if err != nil {
			return added, err
		}
		if edit != "" {
			if err := tx.Filters().SaveEditPosition(ctx, scope, f.Name, edit); err != nil {
				return added, err
			}
		}
		exclude, err := source.Filters().LoadExcludePosition(ctx, scope, f.Name)
		if err != nil {
			return added, err
		}
		if exclude != "" {
			if err := tx.Filters().SaveExcludePosition(ctx, scope, f.Name, exclude); err != nil {
				return added, err
			}
		}
	}
	return added, nil
}
