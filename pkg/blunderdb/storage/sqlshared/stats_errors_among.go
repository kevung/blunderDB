package sqlshared

import (
	"context"
	"slices"
)

// errorsAmongChunk keeps a list of ids under the bound-variable limit.
const errorsAmongChunk = 900

// ErrorsAmong — see storage.StatsStore.
func (s *StatsStore) ErrorsAmong(ctx context.Context, scope string, ids []int64) ([]int64, error) {
	settings, err := librarySettings(ctx, s.DB, scope)
	if err != nil {
		return nil, errf(s.DB, "ErrorsAmong settings", err)
	}
	tenant, targs := s.DB.TenantFilter("p", scope)
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	var out []int64
	for chunk := range slices.Chunk(slices.Compact(sorted), errorsAmongChunk) {
		args := append(append([]any{}, targs...), int64Args(chunk)...)
		err := scanEach(ctx, s.DB,
			`SELECT DISTINCT p.id `+statsBaseJoin(s.DB)+` WHERE `+tenant+
				` AND p.id IN (`+Placeholders(len(chunk))+`) AND `+countedExpr(s.DB)+
				` AND `+statsErrExpr+` >= ? ORDER BY p.id`,
			append(args, settings.ErrorThresholdMP), func(r Rows) error {
				var id int64
				if err := r.Scan(&id); err != nil {
					return err
				}
				out = append(out, id)
				return nil
			})
		if err != nil {
			return nil, errf(s.DB, "ErrorsAmong", err)
		}
	}
	return out, nil
}
