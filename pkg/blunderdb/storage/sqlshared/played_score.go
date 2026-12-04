package sqlshared

import (
	"context"
	"errors"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// GuardPlayedScore refuses, with storage.ErrScoreOfPlayedPosition, an edit
// that would give a position played in a match other distances to victory
// than the game it was played in: the search reads the away filters on the
// score each game starts on (awayGameCond), and would no longer find such a
// position by its own score. The two sides swapped, or one Crawford sentinel
// for the other, are the same distances. A position nothing was played in,
// or not stored, is left to the caller.
func GuardPlayedScore(ctx context.Context, db Execer, scope string, id int64, score [2]int) error {
	tenant, args := db.TenantFilter("p", scope)
	var stored [2]int
	var unknown int
	err := db.QueryRow(ctx, `SELECT CASE WHEN p.score_1 IS NULL OR p.score_2 IS NULL THEN 1 ELSE 0 END,
		COALESCE(p.score_1, 0), COALESCE(p.score_2, 0) FROM position p WHERE p.id = ? AND `+tenant,
		append([]any{id}, args...)...).Scan(&unknown, &stored[0], &stored[1])
	if errors.Is(err, ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// A row an older version left without its columns gets them from its own
	// board: that writes the score it always had.
	if unknown == 1 || sameDistances(stored, score) {
		return nil
	}
	mvTenant, mvArgs := db.TenantFilter("mv", scope)
	var one int
	err = db.QueryRow(ctx, `SELECT 1 FROM move mv WHERE mv.position_id = ? AND `+mvTenant+` LIMIT 1`,
		append([]any{id}, mvArgs...)...).Scan(&one)
	if errors.Is(err, ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return storage.ErrScoreOfPlayedPosition
}

// sameDistances tells two pairs of stored away scores that name the same two
// distances, in either order.
func sameDistances(a, b [2]int) bool {
	a0, a1, b0, b1 := distance(a[0]), distance(a[1]), distance(b[0]), distance(b[1])
	return a0 == b0 && a1 == b1 || a0 == b1 && a1 == b0
}

// distance folds the post-Crawford sentinel onto the Crawford one: both are one
// point away. Money play (-1) stays apart.
func distance(stored int) int {
	if stored == 0 {
		return 1
	}
	return stored
}
