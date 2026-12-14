package sqlshared

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// SourceViewStore implements storage.SourceViewStore over position_source_view.
type SourceViewStore struct{ DB Execer }

var _ storage.SourceViewStore = (*SourceViewStore)(nil)

func (s *SourceViewStore) SourceMoverSide(ctx context.Context, scope string, positionID int64) (string, error) {
	if err := requirePositionIn(ctx, s.DB, scope, positionID, "source orientation"); err != nil {
		return "", err
	}
	tenant, targs := s.DB.TenantFilter("", scope)
	var side string
	err := s.DB.QueryRow(ctx, `SELECT mover_side FROM position_source_view WHERE position_id = ? AND `+tenant,
		append([]any{positionID}, targs...)...).Scan(&side)
	if errors.Is(err, ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", errf(s.DB, "source orientation", err)
	}
	return side, nil
}

func (s *SourceViewStore) SetSourceMoverSide(ctx context.Context, scope string, positionID int64, side string) error {
	if side != "" && !domain.ValidSourceMoverSide(side) {
		return fmt.Errorf("%w: source orientation %q is neither bottom nor top", storage.ErrInvalid, side)
	}
	if err := requirePositionIn(ctx, s.DB, scope, positionID, "source orientation"); err != nil {
		return err
	}
	return s.DB.Transact(ctx, func(tx Execer) error {
		tenant, targs := tx.TenantFilter("", scope)
		if _, err := tx.Exec(ctx, `DELETE FROM position_source_view WHERE position_id = ? AND `+tenant,
			append([]any{positionID}, targs...)...); err != nil {
			return errf(tx, "clear source orientation", err)
		}
		if side == "" {
			return nil
		}
		cols, args := tx.TenantColumns(scope)
		cols = append(cols, "position_id", "mover_side")
		args = append(args, positionID, side)
		if _, err := tx.Exec(ctx, `INSERT INTO position_source_view (`+strings.Join(cols, ", ")+`) VALUES (`+
			Placeholders(len(cols))+`)`, args...); err != nil {
			return errf(tx, "record source orientation", err)
		}
		return nil
	})
}
