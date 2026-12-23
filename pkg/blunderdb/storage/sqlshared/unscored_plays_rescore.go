package sqlshared

import "context"

// unscoredPlaysRescore reads the analyses of checker positions with a play
// left without an error: their column is NULL, or a move played there has
// none. Such a play was not found among the candidates; it is looked for
// again once more spellings are read (a .mat file's "2/0", "8/off(2)"). The
// other analyses hold no missing error and are not read.
var unscoredPlaysRescore = checkerRescore{
	where: func(d Dialect) string {
		return `(a.best_move_equity_error IS NULL OR EXISTS (SELECT 1 FROM move un
			WHERE un.position_id = a.position_id` + andSameTenant(d, "un", "a") + `
			  AND un.decision_error_mp IS NULL AND COALESCE(un.checker_move, '') <> ''))`
	},
}

// RescoreUnscoredPlaysPage scores the plays of unscoredPlaysRescore from the
// analysis already stored, one page past analysis id after; it returns what
// RescoreCheckerSourcesPage returns. A play its analysis does not hold (cut
// from the candidates, or never recorded: "???") stays without an error.
func RescoreUnscoredPlaysPage(ctx context.Context, db Execer, scope string, after int64) (changed int, last int64, err error) {
	return unscoredPlaysRescore.page(ctx, db, scope, after)
}

// RescoreUnscoredPlays runs RescoreUnscoredPlaysPage over every analysis of
// scope.
func RescoreUnscoredPlays(ctx context.Context, db Execer, scope string) (int, error) {
	return unscoredPlaysRescore.all(ctx, db, scope)
}
