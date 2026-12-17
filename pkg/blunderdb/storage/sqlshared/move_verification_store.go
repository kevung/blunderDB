package sqlshared

import (
	"context"
	"errors"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// MoveVerificationStore implements storage.MoveVerificationStore over
// move_verification.
type MoveVerificationStore struct{ DB Execer }

var _ storage.MoveVerificationStore = (*MoveVerificationStore)(nil)

func requireMatchIn(ctx context.Context, db Execer, scope string, id int64, what string) error {
	tenant, targs := db.TenantFilter("", scope)
	var one int
	err := db.QueryRow(ctx, `SELECT 1 FROM match WHERE `+tenant+` AND id = ?`, append(targs, id)...).Scan(&one)
	if errors.Is(err, ErrNoRows) {
		return errf(db, what, storage.ErrNotFound)
	}
	if err != nil {
		return errf(db, what, err)
	}
	return nil
}

func (s *MoveVerificationStore) SetMatchVerification(ctx context.Context, scope string, matchID int64, moves []storage.MoveVerification) error {
	if err := requireMatchIn(ctx, s.DB, scope, matchID, "move verification"); err != nil {
		return err
	}
	return s.DB.Transact(ctx, func(tx Execer) error {
		gt, gargs := tx.TenantFilter("g", scope)
		vt, vargs := tx.TenantFilter("", scope)
		if _, err := tx.Exec(ctx, `DELETE FROM move_verification WHERE `+vt+` AND move_id IN (
			SELECT m.id FROM move m JOIN game g ON g.id = m.game_id WHERE g.match_id = ? AND `+gt+`)`,
			append(append(vargs, matchID), gargs...)...); err != nil {
			return errf(tx, "clear move verification", err)
		}
		cols, cargs := tx.TenantColumns(scope)
		cols = append(cols, "move_id", "verified")
		sel := make([]string, 0, len(cols))
		for range cargs {
			sel = append(sel, "?")
		}
		sel = append(sel, "m.id", "?")
		q := `INSERT INTO move_verification (` + strings.Join(cols, ", ") + `) SELECT ` + strings.Join(sel, ", ") +
			` FROM move m JOIN game g ON g.id = m.game_id
			WHERE g.match_id = ? AND g.game_number = ? AND m.move_number = ? AND ` + gt
		for _, mv := range moves {
			verified := 0
			if mv.Verified {
				verified = 1
			}
			args := append(append([]any{}, cargs...), verified, matchID, mv.GameNumber, mv.MoveNumber)
			if _, err := tx.Exec(ctx, q, append(args, gargs...)...); err != nil {
				return errf(tx, "record move verification", err)
			}
		}
		return nil
	})
}

func (s *MoveVerificationStore) MatchVerification(ctx context.Context, scope string, matchID int64) ([]storage.MoveVerification, error) {
	if err := requireMatchIn(ctx, s.DB, scope, matchID, "move verification"); err != nil {
		return nil, err
	}
	gt, gargs := s.DB.TenantFilter("g", scope)
	rows, err := s.DB.Query(ctx, `SELECT g.game_number, m.move_number, v.verified
		FROM move_verification v JOIN move m ON m.id = v.move_id JOIN game g ON g.id = m.game_id
		WHERE g.match_id = ? AND `+gt+` ORDER BY g.game_number, m.move_number`,
		append([]any{matchID}, gargs...)...)
	if err != nil {
		return nil, errf(s.DB, "move verification", err)
	}
	defer rows.Close()
	out := []storage.MoveVerification{}
	for rows.Next() {
		var mv storage.MoveVerification
		var verified int
		if err := rows.Scan(&mv.GameNumber, &mv.MoveNumber, &verified); err != nil {
			return nil, errf(s.DB, "move verification", err)
		}
		mv.Verified = verified != 0
		out = append(out, mv)
	}
	if err := rows.Err(); err != nil {
		return nil, errf(s.DB, "move verification", err)
	}
	return out, nil
}
